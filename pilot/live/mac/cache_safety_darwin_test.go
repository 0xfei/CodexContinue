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

func TestFIFORefreshAfterCompletedReceipt(t *testing.T) {
	phase := 0
	advanced := false
	sent := 0
	until := time.Now().Add(time.Minute).UnixMilli()
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			sent++
			return ownerReply{Status: "started"}
		}
		if e.Op == "receipt" {
			advanced = true
			return ownerReply{Status: "completed", Candidates: []queueTarget{{Revision: "new", Identity: b, Done: true}}}
		}
		if advanced {
			return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "new", Identity: b, Done: true}}, View: &w.View{Phase: "feed", Until: until, Rows: []w.Row{{Conversation: "one", Target: g.Target{Revision: "new"}}}}}
		}
		row := w.Row{Job: phase == 0, Conversation: "one", Target: g.Target{Revision: "old"}}
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "old", Identity: a, Done: phase != 0}}, View: &w.View{Phase: "feed", Until: until, Rows: []w.Row{row}}}
	})
	access := 15
	f.s.durable.Access = &access
	f.s.compose = true
	var second string
	for _, text := range []string{"first", "second"} {
		r := f.request(w.Request{Op: "read", ID: questionFeed})
		req := f.signed(r.View.Rows[0].FIFO.Append, g.Enqueue, text, nil)
		if f.request(req).Status != "queued" {
			t.Fatal("fixture")
		}
		second = req.Command.CommandID
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	phase = 1
	q.poll(f.s)
	if sent != 1 {
		t.Fatal("first")
	}
	q.poll(f.s)
	if q.receipt(second) != "started" || sent != 2 {
		t.Fatal("valid follower lost", q.receipt(second), sent)
	}
	q.poll(f.s)
	if sent != 2 {
		t.Fatal("duplicate submit")
	}
}
func TestQueueBusyKeepsOtherConversations(t *testing.T) {
	done := false
	sent := 0
	until := time.Now().Add(time.Minute).UnixMilli()
	f := fixtureNext(t, func(e event) ownerReply {
		if e.Op == "submit" {
			sent++
			return ownerReply{Status: "started"}
		}
		if e.Op == "receipt" {
			return ownerReply{Status: "started"}
		}
		v := &w.View{Phase: "feed", Until: until}
		out := ownerReply{Status: "ok", View: v}
		for i := 0; i < 2; i++ {
			ref := fmt.Sprintf("row%d", i)
			v.Rows = append(v.Rows, w.Row{Job: !done, Conversation: ref, Target: g.Target{Revision: ref}})
			out.Candidates = append(out.Candidates, queueTarget{Revision: ref, Identity: strings.Repeat(string(rune('a'+i)), 64), Done: done})
		}
		return out
	})
	access := 15
	f.s.durable.Access = &access
	f.s.compose = true
	var ids []string
	for i := 0; i < 2; i++ {
		r := f.request(w.Request{Op: "read", ID: questionFeed})
		req := f.signed(r.View.Rows[i].FIFO.Append, g.Enqueue, "normal follow-up", nil)
		if f.request(req).Status != "queued" {
			t.Fatal("fixture")
		}
		ids = append(ids, req.Command.CommandID)
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	done = true
	q.poll(f.s)
	paused := 0
	for _, id := range ids {
		if q.receipt(id) == "paused" {
			paused++
		}
	}
	if sent != 1 || paused != 0 {
		t.Fatal("unrelated payload paused", sent, paused)
	}
	retained := 0
	for _, entry := range q.entries {
		if entry.public.State == "queued" && entry.public.Text == "normal follow-up" {
			retained++
		}
	}
	if retained != 1 {
		t.Fatal("waiting payload erased")
	}
	q.poll(f.s)
	if sent != 1 {
		t.Fatal("submitted while owner busy")
	}
}

func TestQueueImageBudgetForAllMutations(t *testing.T) {
	for _, kind := range []g.Kind{g.Queue, g.Enqueue, g.Replace} {
		t.Run(string(kind), func(t *testing.T) {
			f := fixtureNext(t, func(e event) ownerReply {
				return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "r", Identity: strings.Repeat("a", 64)}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: true, Conversation: "one", Target: g.Target{Revision: "r"}}}}}
			})
			access := 15
			f.s.durable.Access = &access
			f.s.compose = true
			f.request(w.Request{Op: "read", ID: questionFeed})
			f.s.mu.Lock()
			defer f.s.mu.Unlock()
			q := f.s.next.(*nextTurns)
			root := q.entries[strings.Repeat("a", 64)]
			if kind == g.Replace {
				root.public.State = "queued"
				root.public.Text = "keep original"
				root.photo = []byte("original")
			}
			// Resource-accounting fixture only; not a wire image or a disk pressure test.
			q.entries["budget"] = &queuedTurn{photo: make([]byte, (8<<20)-len(root.photo))}
			action := g.Action{Kind: kind, CommandID: "budget-command", Text: "replacement", Target: g.Target{Revision: root.public.Revision}}
			before := q.bufferedBytes()
			if got := q.apply(f.s, action, []byte("larger-than-original")); got != "denied" {
				t.Fatal("accepted over budget", got)
			}
			if q.frozen || q.bufferedBytes() != before || root.public.Text == "replacement" {
				t.Fatal("rejection mutated pending payload")
			}
			if kind == g.Replace {
				if got := q.apply(f.s, action, root.photo); got != "queued" {
					t.Fatal("same-size replacement double counted", got)
				}
			}
		})
	}
}
