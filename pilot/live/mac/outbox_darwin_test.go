//go:build localtest && queuev5

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"sync"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	store "continue.local/readout/internal/livegrant"
	w "continue.local/readout/pilot/live/wire"
)

func loadFixture(t *testing.T, s *Gate) *Gate {
	t.Helper()
	rec, err := s.durable.db.Load()
	if err != nil {
		t.Fatal("load", err)
	}
	d := &durable{db: s.durable.db, recordID: rec.ID}
	if json.Unmarshal(rec.Payload, &d.identity) != nil {
		t.Fatal("decode")
	}
	d.active.Store(true)
	next := d.gate(s.call, "Fixture")
	restoreOutbox(next)
	return next
}

func TestV5Checkpoint(t *testing.T) {
	for _, mode := range []string{"restart", "changed", "cancelled", "corrupt", "oldFile", "revoked", "expired", "scope", "lateLoss"} {
		t.Run(mode, func(t *testing.T) {
			done := false
			id := strings.Repeat("a", 64)
			sent := 0
			var pending string
			var during *Gate
			var photo bytes.Buffer
			jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 120, 120)), nil)
			f := fixtureNext(t, func(e event) ownerReply {
				if e.Op == "submit" {
					sent++
					if !done || e.Text != "only-new" || !bytes.Equal(e.Photo, photo.Bytes()) {
						t.Fatal("wrong payload")
					}
					crash := loadFixture(t, during)
					if len(crash.next.(*nextTurns).entries) != 0 || crash.next.receipt(pending) != "unverified" {
						t.Fatal("unsafe dispatch window")
					}
					if mode == "lateLoss" {
						return ownerReply{Status: "offline"}
					}
					return ownerReply{Status: "completed"}
				}
				if mode == "changed" && done {
					id = strings.Repeat("b", 64)
				}
				return ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: !done, Target: g.Target{Revision: "r"}}}}, Candidates: []queueTarget{{Revision: "r", Identity: id, Done: done}}}
			})
			s := f.s
			if other, err := store.Open(); err == nil {
				other.Close()
				t.Fatal("second writer")
			}
			first := f.signed(f.read(), g.Queue, "only-old", nil)
			if f.request(first).Status != "queued" {
				t.Fatal("first")
			}
			db := s.durable.db
			key := s.durable.recordID
			prior, err := db.QueueRead(key)
			if err != nil {
				t.Fatal(err)
			}
			latest := f.signed(f.read(), g.Replace, "only-new", photo.Bytes())
			if f.request(latest).Status != "queued" {
				t.Fatal("edit")
			}
			pending = latest.Command.CommandID
			data, err := db.QueueRead(key)
			if err != nil || bytes.Contains(data, []byte("only-new")) || bytes.Contains(data, photo.Bytes()) || bytes.Contains(data, []byte(pending)) {
				t.Fatal("plaintext")
			}
			if mode == "cancelled" && f.request(f.signed(f.read(), g.Cancel, "", nil)).Status != "cancelled" {
				t.Fatal("cancel")
			}
			if mode == "scope" && !s.setAccess(1) {
				t.Fatal("scope")
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			q := s.next.(*nextTurns)
			q.timer.Stop()
			switch mode {
			case "oldFile":
				if db.QueueWrite(key, prior) != nil {
					t.Fatal("old file")
				}
			case "corrupt":
				data[0] ^= 1
				if db.QueueWrite(key, data) != nil {
					t.Fatal("corrupt")
				}
			case "expired":
				q.entries[id].deadline = time.Now().Add(-time.Second)
				if saveOutbox(s, q) != nil {
					t.Fatal("expiry")
				}
			case "revoked":
				q.pause(s, true)
				if db.Revoke() != nil {
					t.Fatal("revoke")
				}
				if _, err = db.Load(); err == nil {
					t.Fatal("grant retained")
				}
				return
			}
			done = true
			during = loadFixture(t, s)
			if during.paired || during.durable.session != "" {
				t.Fatal("phone session synthesized")
			}
			q = during.next.(*nextTurns)
			for i := 0; i < 3; i++ {
				q.poll(during)
			}
			if mode == "restart" || mode == "lateLoss" {
				want := "completed"
				if mode == "lateLoss" {
					want = "unverified"
				}
				if sent != 1 || q.receipt(pending) != want {
					t.Fatal(sent, q.receipt(pending))
				}
				again := loadFixture(t, during)
				if again.next.receipt(pending) != want || len(again.next.(*nextTurns).entries) != 0 {
					t.Fatal("replay after restart")
				}
			} else if sent != 0 {
				t.Fatal("unexpected submit")
			}
		})
	}
}
func TestV5ConcurrentCommit(t *testing.T) {
	f := fixtureNext(t, func(event) ownerReply {
		return ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: true, Target: g.Target{Revision: "r"}}}}, Candidates: []queueTarget{{Revision: "r", Identity: strings.Repeat("a", 64)}}}
	})
	req := f.signed(f.read(), g.Queue, "race", nil)
	var wg sync.WaitGroup
	results := make(chan string, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- f.request(req).Status }()
	}
	wg.Wait()
	close(results)
	n := 0
	for r := range results {
		if r == "queued" {
			n++
		} else if r != "expired" {
			t.Fatal(r)
		}
	}
	if n != 1 {
		t.Fatal("duplicate", n)
	}
}
