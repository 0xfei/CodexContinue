//go:build localtest && macoverlay

package main

import (
	"strings"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
)

func (f fixtureQueue) completedCommand(text string) w.Request {
	f.t.Helper()
	feed := f.request(w.Request{Op: "read", ID: "feed:queue-1"})
	if feed.Code != "queue-1" || feed.View == nil || len(feed.View.Rows) != 1 {
		f.t.Fatal("fixture feed", feed.Status)
	}
	row := feed.View.Rows[0]
	if row.Job || !row.CanEdit || row.Blocked != "" {
		f.t.Fatal("expected a writable completed result")
	}
	return f.signed(&w.Queue{ThreadRef: row.ThreadRef, TurnRef: row.TurnRef, Revision: row.Revision, ActionRef: row.ActionRef}, g.Text, text, nil)
}

func TestCompletedHandoff(t *testing.T) {
	for _, mode := range []string{"normal", "changed", "notSent", "unverified", "revoke", "access", "withdrawn"} {
		t.Run(mode, func(t *testing.T) {
			key := strings.Repeat("a", 64)
			sent := 0
			observed := "queued"
			f := fixtureNext(t, func(e event) ownerReply {
				switch e.Op {
				case "submit":
					if e.QueueKey != key || e.QueueAccess != 15 || e.Value != "completed-1" || e.Kind != g.Text || e.Text != "next" {
						t.Fatal("wrong destination")
					}
					sent++
					if mode == "notSent" || mode == "unverified" {
						return ownerReply{Status: mode}
					}
					return ownerReply{Status: "queued"}
				case "receipt":
					return ownerReply{Status: observed}
				case "queueAbort":
					return ownerReply{Status: "notSent"}
				}
				row := w.Row{Target: g.Target{ThreadRef: strings.Repeat("a", 32), TurnRef: strings.Repeat("b", 32), Revision: "ref"}, CanEdit: true, ActionRef: "act"}
				r := ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{row}}}
				if e.QueueScan {
					r.Candidates = []queueTarget{{Revision: row.Revision, Identity: key, Done: true}}
				}
				return r
			})
			access := 15
			f.s.durable.Access = &access
			req := f.completedCommand("next")
			if mode == "changed" {
				key = strings.Repeat("b", 64)
			}
			if mode == "access" {
				access = 1
			}
			result := f.request(req).Status
			if mode == "changed" || mode == "access" {
				if sent != 0 || result != "expired" && result != "denied" {
					t.Fatal(result)
				}
				return
			}
			if sent != 1 || f.request(req).Status != "expired" {
				t.Fatal("replay", result)
			}
			receipt := func() string { return f.request(w.Request{Op: "receipt", ID: req.Command.CommandID}).Status }
			if mode == "notSent" || mode == "unverified" {
				if result != mode || receipt() != mode {
					t.Fatal(result)
				}
				return
			}
			if result != "accepted" || receipt() != result {
				t.Fatal(result)
			}
			f.s.mu.Lock()
			defer f.s.mu.Unlock()
			q := f.s.next.(*nextTurns)
			if mode == "revoke" {
				q.pause(f.s, false)
				if q.receipt(req.Command.CommandID) != "notSent" {
					t.Fatal("withdrawal")
				}
				return
			}
			for _, want := range []string{"accepted", "started", "completed"} {
				if want != "accepted" {
					observed = want
				}
				if mode == "withdrawn" {
					observed = "notSent"
					want = observed
				}
				q.poll(f.s)
				if q.receipt(req.Command.CommandID) != want || sent != 1 {
					t.Fatal(want)
				}
				if mode == "withdrawn" {
					break
				}
			}
		})
	}
}
