//go:build localtest && macoverlay && queuev5

package main

import (
	"strings"
	"sync"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
)

func TestCompletedConcurrentCommitAndRestart(t *testing.T) {
	var gate *Gate
	count := 0
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "queueAbort" {
			return ownerReply{Status: "notSent"}
		}
		if e.Op == "receipt" {
			return ownerReply{Status: "queued"}
		}
		if e.Op == "submit" {
			count++
			restart := loadFixture(t, gate)
			if restart.next.receipt(e.ID) != "unverified" || len(restart.next.(*nextTurns).entries) != 0 {
				t.Fatal("no pre-write fence")
			}
			return ownerReply{Status: "queued"}
		}
		row := w.Row{Target: g.Target{ThreadRef: "thread", TurnRef: "turn", Revision: "ref"}, CanEdit: true, ActionRef: "action"}
		return ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{row}}, Candidates: []queueTarget{{Revision: "ref", Identity: strings.Repeat("a", 64), Done: true}}}
	})
	gate = f.s
	access := 15
	gate.durable.Access = &access
	req := f.completedCommand("unique")
	results := make(chan string, 8)
	var wg sync.WaitGroup
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- f.request(req).Status }()
	}
	wg.Wait()
	close(results)
	accepted := 0
	for state := range results {
		if state == "accepted" {
			accepted++
		} else if state != "expired" {
			t.Fatal(state)
		}
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	restart := loadFixture(t, gate)
	q := restart.next.(*nextTurns)
	if accepted != 1 || count != 1 || q.receipt(req.Command.CommandID) != "unverified" || len(q.entries) != 0 || q.started != "" || q.timer != nil {
		t.Fatal("ambiguous operation can be replayed")
	}
}
