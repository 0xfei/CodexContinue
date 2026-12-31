//go:build localtest && queuev5 && macoverlay

package main

import (
	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
	"strings"
	"testing"
	"time"
)

func TestCompletedBusyHasQueryableUnsentReceipt(t *testing.T) {
	sent := 0
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			sent++
			return ownerReply{Status: "started"}
		}
		row := w.Row{Target: g.Target{ThreadRef: strings.Repeat("a", 32), TurnRef: strings.Repeat("b", 32), Revision: "r"}, CanEdit: true, ActionRef: "action"}
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "r", Identity: strings.Repeat("c", 64), Done: true}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{row}}}
	})
	access := 15
	f.s.durable.Access = &access
	req := f.completedCommand("not a business instruction")
	q := f.s.next.(*nextTurns)
	q.started = "other-operation"
	q.receipts[q.started] = "started"
	for _, r := range []w.Response{f.request(req), f.request(w.Request{Op: "receipt", ID: req.Command.CommandID})} {
		if r.Status != "notSent" || r.Code != "queueBusy" || r.Body != "" {
			t.Fatalf("missing definitive rejection: %+v", r)
		}
	}
	q.started = ""
	if f.request(req).Status != "expired" || sent != 0 {
		t.Fatal("old command retried after busy cleared")
	}
}

func TestPausedReasonCheckpoint(t *testing.T) {
	for _, reason := range []string{"readFailed", "targetChanged", "expired", "storageUnavailable", "accessRequired", "untrusted /private/path"} {
		t.Run(reason, func(t *testing.T) {
			f := fixtureNext(t, func(e event) ownerReply {
				return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "r", Identity: strings.Repeat("a", 64)}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: true, Target: g.Target{Revision: "r"}}}}}
			})
			req := f.signed(f.read(), g.Queue, "keep receipt", nil)
			if f.request(req).Status != "queued" {
				t.Fatal("fixture")
			}
			f.s.mu.Lock()
			defer f.s.mu.Unlock()
			q := f.s.next.(*nextTurns)
			q.timer.Stop()
			q.pauseWithReason(f.s, false, reason)
			expected := deliveryReason(reason)
			r := q.completionResponse(req.Command.CommandID, q.receipt(req.Command.CommandID))
			if r.Status != "paused" || r.Code != expected || r.Body != "" {
				t.Fatal("unsafe reason", r.Status, r.Code)
			}
			restored := loadFixture(t, f.s)
			q2 := restored.next.(*nextTurns)
			defer func() {
				restored.stopped = true
				if q2.timer != nil {
					q2.timer.Stop()
				}
			}()
			r = q2.completionResponse(req.Command.CommandID, q2.receipt(req.Command.CommandID))
			if r.Status != "paused" || r.Code != expected {
				t.Fatal("reason lost on restart", r.Status, r.Code)
			}
		})
	}
}

func TestQueueWaitsThroughOtherOwnerApproval(t *testing.T) {
	phase := "running"
	done := false
	sent := 0
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			sent++
			return ownerReply{Status: "completed"}
		}
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "r", Identity: strings.Repeat("a", 64), Done: done}}, View: &w.View{Phase: phase, Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: !done, Target: g.Target{Revision: "r"}}}}}
	})
	req := f.signed(f.read(), g.Queue, "wait for the owner", nil)
	if f.request(req).Status != "queued" {
		t.Fatal("fixture")
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	done = true
	for _, p := range []string{"running", "approval"} {
		phase = p
		q.poll(f.s)
		if q.receipt(req.Command.CommandID) != "queued" || sent != 0 {
			t.Fatal("busy owner erased waiting item", p)
		}
	}
	phase = "feed"
	q.poll(f.s)
	q.poll(f.s)
	if sent != 1 || q.receipt(req.Command.CommandID) != "completed" {
		t.Fatal("waiting item not delivered exactly once")
	}
}

func TestOwnerPauseReasonSurvivesReceiptTransition(t *testing.T) {
	done := false
	sent := 0
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			sent++
			return ownerReply{Status: "queued"}
		}
		if e.Op == "receipt" {
			return ownerReply{Status: "paused", Body: "expired"}
		}
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "r", Identity: strings.Repeat("a", 64), Done: done}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: !done, Target: g.Target{Revision: "r"}}}}}
	})
	req := f.signed(f.read(), g.Queue, "synthetic follow-up", nil)
	if f.request(req).Status != "queued" {
		t.Fatal("fixture")
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	done = true
	q.poll(f.s)
	q.poll(f.s)
	reply := q.completionResponse(req.Command.CommandID, q.receipt(req.Command.CommandID))
	if sent != 1 || reply.Status != "paused" || reply.Code != "expired" || q.started != "" {
		t.Fatal("lost owner reason", reply.Status, reply.Code)
	}
	restored := loadFixture(t, f.s)
	q2 := restored.next.(*nextTurns)
	defer func() {
		restored.stopped = true
		if q2.timer != nil {
			q2.timer.Stop()
		}
	}()
	reply = q2.completionResponse(req.Command.CommandID, q2.receipt(req.Command.CommandID))
	if reply.Status != "paused" || reply.Code != "expired" {
		t.Fatal("lost stored owner reason")
	}
}
