//go:build localtest && queuev5 && macoverlay

package main

import (
	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestConcurrentLimitAndConversationAliases(t *testing.T) {
	q := &nextTurns{parallel: true, active: map[string]activeTurn{}, destinations: map[string]string{
		"first": "conversation-a", "alias": "conversation-a", "second": "conversation-b",
	}}
	q.track("command-a", "first")
	if !q.dispatchBusy("first") || !q.dispatchBusy("alias") || q.dispatchBusy("second") {
		t.Fatal("physical conversation isolation lost")
	}
	for i := 1; i < maxConcurrentTurns; i++ {
		key := fmt.Sprint("key", i)
		q.destinations[key] = fmt.Sprint("conversation", i)
		q.track(fmt.Sprint("command", i), key)
	}
	if !q.dispatchBusy("second") {
		t.Fatal("concurrency cap exceeded")
	}
	delete(q.active, "command1")
	if q.dispatchBusy("second") {
		t.Fatal("free slot not released")
	}
	q.parallel, q.started = false, "legacy-inflight"
	if !q.dispatchBusy("second") {
		t.Fatal("unnegotiated owner became concurrent")
	}
}

func TestConcurrentPreparedCommandsAndReceipts(t *testing.T) {
	sent := make(map[string]int)
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			sent[e.QueueKey]++
			return ownerReply{Status: "started"}
		}
		out := ownerReply{Concurrent: true, Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli()}}
		for i := 0; i < 2; i++ {
			ref := fmt.Sprintf("row%d", i)
			out.View.Rows = append(out.View.Rows, w.Row{Target: g.Target{ThreadRef: strings.Repeat("t", 32), TurnRef: strings.Repeat("u", 32), Revision: ref}, CanEdit: true, ActionRef: ref, Conversation: ref})
			out.Candidates = append(out.Candidates, queueTarget{Revision: ref, Identity: strings.Repeat(string(rune('a'+i)), 64), Conversation: ref, Done: true})
		}
		return out
	})
	access := 15
	f.s.durable.Access = &access
	view := f.request(w.Request{Op: "read", ID: "feed:queue-1"}).View
	requests := make([]w.Request, 0, 2)
	for _, row := range view.Rows {
		requests = append(requests, f.signed(&w.Queue{ThreadRef: row.ThreadRef, TurnRef: row.TurnRef, Revision: row.Revision, ActionRef: row.ActionRef}, g.Text, "independent task", nil))
	}
	// Two prepare/sign steps completed before either commit. Reverse commit order.
	for i := len(requests) - 1; i >= 0; i-- {
		if got := f.request(requests[i]); got.Status != "started" {
			t.Fatal("unrelated offer overwritten", i, got.Status, got.Code)
		}
	}
	for _, request := range requests {
		if f.request(w.Request{Op: "receipt", ID: request.Command.CommandID}).Status != "started" {
			t.Fatal("receipt mixed")
		}
		if f.request(request).Status != "expired" {
			t.Fatal("replay accepted")
		}
	}
	if len(sent) != 2 {
		t.Fatal("different conversation did not start")
	}
	for _, count := range sent {
		if count != 1 {
			t.Fatal("duplicate")
		}
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	if len(q.active) != 2 || q.started != "" {
		t.Fatal("global slot retained")
	}
}

func TestConcurrentFIFOPromotesIndependently(t *testing.T) {
	generations := [2]int{}
	done := [2]bool{}
	owners := make(map[string]int)
	texts := [2][]string{}
	key := func(i int) string { return strings.Repeat(string(rune('a'+i*5+generations[i])), 64) }
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			for i := 0; i < 2; i++ {
				if e.QueueKey == key(i) {
					owners[e.ID] = i
					texts[i] = append(texts[i], e.Text)
					generations[i]++
					done[i] = false
					return ownerReply{Status: "queued"}
				}
			}
			t.Fatal("wrong destination")
		}
		if e.Op == "receipt" {
			i := owners[e.ID]
			if done[i] {
				return ownerReply{Status: "completed", Candidates: []queueTarget{{Identity: key(i), Revision: fmt.Sprint("r", i), Conversation: fmt.Sprint("c", i), Done: true}}}
			}
			return ownerReply{Status: "queued"}
		}
		out := ownerReply{Concurrent: true, Status: "ok", View: &w.View{Phase: "running", Until: time.Now().Add(time.Minute).UnixMilli()}}
		for i := 0; i < 2; i++ {
			ref := fmt.Sprint("r", i)
			conv := fmt.Sprint("c", i)
			out.View.Rows = append(out.View.Rows, w.Row{Job: !done[i], Conversation: conv, Target: g.Target{Revision: ref}})
			out.Candidates = append(out.Candidates, queueTarget{Revision: ref, Identity: key(i), Conversation: conv, Done: done[i]})
		}
		return out
	})
	access := 15
	f.s.durable.Access = &access
	f.s.compose = true
	for i := 0; i < 2; i++ {
		for n := 0; n < 2; n++ {
			row := f.request(w.Request{Op: "read", ID: questionFeed}).View.Rows[i]
			if row.FIFO == nil || row.FIFO.Append == nil {
				t.Fatal("missing append")
			}
			if f.request(f.signed(row.FIFO.Append, g.Enqueue, fmt.Sprint(i, "-", n), nil)).Status != "queued" {
				t.Fatal("enqueue")
			}
		}
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	done[0] = true
	done[1] = true
	q.poll(f.s)
	if len(q.active) != 2 {
		t.Fatal("independent first turns did not overlap")
	}
	done[0] = true
	done[1] = true
	q.poll(f.s)
	for i := 0; i < 2; i++ {
		if strings.Join(texts[i], ",") != fmt.Sprint(i, "-0,", i, "-1") {
			t.Fatal("FIFO crossed/lost", texts)
		}
	}
	if len(q.active) != 2 {
		t.Fatal("independent next turns not active")
	}
	q.poll(f.s)
	for i := 0; i < 2; i++ {
		if len(texts[i]) != 2 {
			t.Fatal("replayed")
		}
	}
}
