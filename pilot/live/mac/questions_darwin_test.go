//go:build localtest && macoverlay

package main

import (
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
)

const questionFeed = "feed:question-1:detail-1:queue-1"

func targetOf(q w.Question) *w.Queue {
	return &w.Queue{ThreadRef: q.ThreadRef, TurnRef: q.TurnRef, Revision: q.Revision, ActionRef: q.ActionRef}
}

func TestQuestionScope(t *testing.T) {
	for _, mode := range []string{"ok", "ownerGone", "readOnly", "answered", "expired", "partial", "permission", "generation", "modified", "another", "offline", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			sent := 0
			q := w.Question{Title: "Q", Options: []string{"a", "b"}, Revision: "qid", ThreadRef: "t", TurnRef: "r", ActionRef: "i", CanAnswer: true, Until: time.Now().Add(time.Minute).UnixMilli()}
			var state string
			f := fixtureNext(t, func(ev event) ownerReply {
				if ev.Op == "submit" {
					sent++
					if ev.QueueAccess != 15 || ev.Kind != g.Answer || ev.Text != "hello" || ev.ActionRef != "i" || ev.Revision != "qid" {
						t.Fatal("wrong answer")
					}
					return ownerReply{Status: "accepted"}
				}
				if state == "offline" {
					return ownerReply{Status: "readFailed"}
				}
				row := w.Row{Job: true, Questions: []w.Question{q}, Target: g.Target{Revision: "task"}}
				if state == "answered" {
					row.Questions = nil
				}
				if state == "duplicate" {
					row.Questions = append(row.Questions, q)
				}
				v := &w.View{Rows: []w.Row{row}, Phase: "feed", Until: q.Until, Target: g.Target{Revision: "orig"}}
				out := ownerReply{Status: "ok", View: v}
				if state == "partial" {
					v.Mode = "partial"
				}
				if state == "ownerGone" {
					out.QuestionRows = []string{"task"}
				}
				return out
			})
			mask := 15
			f.s.durable.Access = &mask
			if old := f.request(w.Request{Op: "read", ID: "feed:detail-1:queue-1"}); old.View.Rows[0].Questions != nil {
				t.Fatal("legacy")
			}
			feed := f.request(w.Request{Op: "read", ID: questionFeed})
			if !feed.View.Rows[0].Questions[0].CanAnswer || feed.Code != "queue-1" {
				t.Fatal("not ready")
			}
			if next := f.request(w.Request{Op: "read", ID: "feed:question-1:detail-1:" + feed.View.Revision}); next.Status != "unchanged" {
				t.Fatal(next.Status)
			}
			req := f.signed(targetOf(q), g.Answer, "hello", nil)
			state = mode
			switch mode {
			case "generation":
				f.s.durable.Grant.Generation++
			case "permission":
				mask = 3
			case "readOnly":
				q.CanAnswer = false
			case "another":
				q.TurnRef = "different"
			case "modified":
				req.Command.Text = "other"
			case "expired":
				q.Until = 1
			}
			r := f.request(req)
			if mode == "ok" {
				if r.Status != "accepted" || sent != 1 || f.request(req).Status == "accepted" || sent != 1 {
					t.Fatal("duplicate dispatch")
				}
			} else if r.Status == "accepted" || sent != 0 {
				t.Fatal(mode, r.Status)
			}
		})
	}
}
