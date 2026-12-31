//go:build localtest && queuev5 && macoverlay

package main

import (
	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
	"strings"
	"testing"
	"time"
)

func TestFIFO(t *testing.T) {
	for _, mode := range []string{"normal", "ambiguous", "revoke", "external", "submitFailed"} {
		t.Run(mode, func(t *testing.T) {
			phase := "running"
			index := 0
			sent := []string{}
			f := fixtureNext(t, func(e event) ownerReply {
				key := strings.Repeat(string(rune('a'+index)), 64)
				c := queueTarget{Revision: "ref", Identity: key, Done: phase == "done"}
				if e.Op == "submit" {
					sent = append(sent, e.Text)
					if mode == "submitFailed" {
						return ownerReply{Status: "paused"}
					}
					index++
					phase = "own"
					return ownerReply{Status: "started"}
				}
				if e.Op == "receipt" {
					if phase != "done" {
						return ownerReply{Status: "started"}
					}
					if mode == "ambiguous" {
						return ownerReply{Status: "unverified"}
					}
					if mode == "external" {
						return ownerReply{Status: "completed"}
					}
					return ownerReply{Status: "completed", Candidates: []queueTarget{{Revision: "ref", Identity: key, Done: true}}}
				}
				return ownerReply{Status: "ok", Candidates: []queueTarget{c}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: phase != "done", Conversation: "conversation", Target: g.Target{Revision: "ref"}}}}}
			})
			access := 15
			f.s.durable.Access = &access
			f.s.compose = true
			read := func() *w.FIFO {
				r := f.request(w.Request{Op: "read", ID: questionFeed})
				if r.View == nil || r.View.Rows[0].FIFO == nil {
					t.Fatal("no FIFO")
				}
				return r.View.Rows[0].FIFO
			}
			for _, text := range []string{"one", "two", "three"} {
				offer := read().Append
				if offer == nil {
					t.Fatal("no append")
				}
				if got := f.request(f.signed(offer, g.Enqueue, text, nil)).Status; got != "queued" {
					t.Fatal(got)
				}
			}
			if len(read().Items) != 3 {
				t.Fatal("overwritten")
			}
			f.s.mu.Lock()
			defer f.s.mu.Unlock()
			q := f.s.next.(*nextTurns)
			q.timer.Stop()
			q.poll(f.s)
			if len(sent) != 0 {
				t.Fatal("early")
			}
			phase = "done"
			q.poll(f.s)
			if len(sent) != 1 || sent[0] != "one" {
				t.Fatal(sent)
			}
			if mode == "revoke" {
				access = 1
			}
			if mode == "external" {
				index += 2
			}
			phase = "done"
			if mode == "submitFailed" {
				for _, st := range q.receipts {
					if st == "queued" {
						t.Fatal("stale pending after failed handoff")
					}
				}
			}
			for n := 0; n < 5; n++ {
				q.poll(f.s)
				phase = "done"
			}
			if mode == "normal" {
				if strings.Join(sent, ",") != "one,two,three" {
					t.Fatal(sent)
				}
			} else if mode == "ambiguous" || mode == "revoke" || mode == "external" || mode == "submitFailed" {
				if len(sent) != 1 {
					t.Fatal("unsafe repeat", sent)
				}
			}
		})
	}
}

func TestFIFOCheckpointAndCancel(t *testing.T) {
	f := fixtureNext(t, func(e event) ownerReply {
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "ref", Identity: strings.Repeat("a", 64)}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: true, Conversation: "conversation", Target: g.Target{Revision: "ref"}}}}}
	})
	n := 15
	f.s.durable.Access = &n
	read := func() *w.FIFO {
		r := f.request(w.Request{Op: "read", ID: questionFeed})
		return r.View.Rows[0].FIFO
	}
	if read() != nil {
		t.Fatal("legacy opt in")
	}
	f.s.compose = true
	for _, txt := range []string{"one", "two", "three"} {
		p := read().Append
		if f.request(f.signed(p, g.Enqueue, txt, nil)).Status != "queued" {
			t.Fatal("enqueue")
		}
	}
	items := read().Items
	if f.request(f.signed(&items[1], g.Cancel, "", nil)).Status != "cancelled" {
		t.Fatal("cancel")
	}
	items = read().Items
	if len(items) != 2 || items[1].Text != "three" {
		t.Fatal("wrong item removed")
	}
	if f.request(f.signed(&items[1], g.Replace, "third edited", nil)).Status != "queued" {
		t.Fatal("replace")
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	q := f.s.next.(*nextTurns)
	q.timer.Stop()
	restored := loadFixture(t, f.s)
	q2 := restored.next.(*nextTurns)
	defer func() {
		restored.stopped = true
		if q2.timer != nil {
			q2.timer.Stop()
		}
	}()
	tr := q2.trains[strings.Repeat("a", 64)]
	if len(q2.entries) != 1 || tr == nil || len(tr.Waiting) != 1 || tr.Waiting[0].public.Text != "third edited" {
		t.Fatal("restore failed")
	}
	if q2.receipt(items[1].CommandID) != "replaced" {
		t.Fatal("lost receipt")
	}
}

func TestFIFOLimitAndRootCancellation(t *testing.T) {
	f := fixtureNext(t, func(e event) ownerReply {
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "ref", Identity: strings.Repeat("a", 64)}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: true, Conversation: "conversation", Target: g.Target{Revision: "ref"}}}}}
	})
	rights := 15
	f.s.durable.Access = &rights
	f.s.compose = true
	read := func() *w.FIFO { return f.request(w.Request{Op: "read", ID: questionFeed}).View.Rows[0].FIFO }
	var first w.Queue
	for i := 0; i < 8; i++ {
		p := read().Append
		if p == nil {
			t.Fatal("capacity")
		}
		if f.request(f.signed(p, g.Enqueue, string(rune('a'+i)), nil)).Status != "queued" {
			t.Fatal("enqueue")
		}
		if i == 0 {
			first = read().Items[0]
		}
	}
	if read().Append != nil || len(read().Items) != 8 {
		t.Fatal("unbounded")
	}
	if f.request(f.signed(&first, g.Cancel, "", nil)).Status != "cancelled" {
		t.Fatal("cancel root")
	}
	after := read()
	if len(after.Items) != 7 || after.Items[0].Text != "b" || after.Append == nil {
		t.Fatal("promotion")
	}
}
