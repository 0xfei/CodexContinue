//go:build localtest && queuev5 && macoverlay

package main

import (
	"strings"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
)

// A follow-up is a user-authored next turn. The native question remains
// read-only even after the signed queue item has been accepted.
func TestQuestionFollowUp(t *testing.T) {
	for _, mode := range []string{"exclusive", "project", "approval", "viewOnly", "partial", "endedDuringSend", "changedTurn", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			access := 15
			if mode == "viewOnly" {
				access = 1
			}
			const text = "请用口语化的语气。"
			until := time.Now().Add(time.Minute).UnixMilli()
			done, sent := false, 0
			original := strings.Repeat("a", 64)
			key := original
			f := fixtureNext(t, func(e event) ownerReply {
				if e.Op == "submit" {
					sent++
					if !done || e.Kind != g.Text || e.Text != text || e.Revision != "end" || e.QueueKey != original || !e.Background || e.ActionRef != "" || e.QueueAccess != 15 {
						t.Fatal("incorrect follow-up", e.Kind)
					}
					return ownerReply{Status: "started"}
				}
				if e.Op == "receipt" {
					return ownerReply{Status: "completed"}
				}
				row := w.Row{Job: !done, Conversation: "conversation", Round: "round", Target: g.Target{Revision: "running"}}
				if done {
					row.Revision = "end"
					row.CanEdit = true
				}
				v := &w.View{Phase: "feed", Until: until, Target: g.Target{Revision: "feed"}}
				if mode == "approval" {
					v.Phase = "approval"
				}
				if mode == "partial" {
					v.Mode = "partial"
				}
				r := ownerReply{Status: "ok", View: v}
				if e.QueueScan {
					r.Candidates = []queueTarget{{Revision: row.Revision, Identity: key, Done: done}}
				}
				if !done && e.QuestionScan {
					question := w.Question{Title: "选择语气", Options: []string{"正式", "口语化"}, Until: until, ThreadRef: "tt", TurnRef: "tr", Revision: "question"}
					if mode == "exclusive" {
						question.CanAnswer = true
						question.ActionRef = "native"
						r.QuestionRows = []string{row.Revision}
						r.Live = []desktopTarget{{Revision: row.Revision, Reviewer: "user", Sandbox: "read-only"}}
					}
					row.Questions = []w.Question{question}
				}
				v.Rows = []w.Row{row}
				return r
			})
			f.s.durable.Access = &access
			read := func() w.Row {
				t.Helper()
				r := f.request(w.Request{Op: "read", ID: questionFeed})
				if r.View == nil || len(r.View.Rows) != 1 {
					t.Fatal("missing row", r.Status)
				}
				return r.View.Rows[0]
			}
			row := read()
			if mode == "approval" || mode == "partial" || mode == "viewOnly" {
				if row.Queue != nil || mode == "approval" && len(row.Questions) > 0 {
					t.Fatal("unexpected offer")
				}
				return
			}
			if row.Queue == nil || row.Queue.State != "empty" || len(row.Questions) != 1 || row.Questions[0].CanAnswer || row.Questions[0].ActionRef != "" || row.Queue.ActionRef == "" || row.Queue.Revision == row.Questions[0].Revision {
				t.Fatal("mis-scoped offer")
			}
			if mode == "exclusive" && row.Blocked != "ownerUnavailable" {
				t.Fatal(row.Blocked)
			}
			req := f.signed(row.Queue, g.Queue, text, nil)
			if mode == "endedDuringSend" {
				done = true
				if f.request(req).Status != "expired" || sent != 0 {
					t.Fatal("retargeted after completion")
				}
				return
			}
			if f.request(req).Status != "queued" || f.request(req).Status != "expired" {
				t.Fatal("queue or replay")
			}
			current := read()
			if current.Queue == nil || current.Queue.State != "queued" || len(current.Questions) != 1 || current.Questions[0].Revision != row.Questions[0].Revision || current.Questions[0].CanAnswer {
				t.Fatal("queue consumed question")
			}
			f.s.mu.Lock()
			defer f.s.mu.Unlock()
			q := f.s.next.(*nextTurns)
			q.timer.Stop()
			if !q.poll(f.s) || sent != 0 {
				t.Fatal("sent before completion")
			}
			done = true
			if mode == "changedTurn" {
				key = strings.Repeat("b", 64)
			}
			if mode == "revoked" {
				access = 1
			}
			q.poll(f.s)
			q.poll(f.s)
			q.poll(f.s)
			if mode == "changedTurn" || mode == "revoked" {
				if sent != 0 {
					t.Fatal("sent despite invalidation")
				}
			} else if sent != 1 || q.receipt(req.Command.CommandID) != "completed" {
				t.Fatal("missing or duplicate follow-up")
			}
		})
	}
}
