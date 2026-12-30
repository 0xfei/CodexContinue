//go:build localtest

package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	store "continue.local/readout/internal/livegrant"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	"tailscale.com/types/key"
)

type fixtureQueue struct {
	t    *testing.T
	s    *Gate
	priv *ecdsa.PrivateKey
}

func fixtureNext(t *testing.T, call func(event) ownerReply) fixtureQueue {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := priv.PublicKey.Bytes()
	d := &durable{identity: identity{Phone: key.NewNode().Public(), Public: pub, Grant: w.Grant{BindingID: "test", Generation: 7}}, session: "lab"}
	if writeOutbox != nil {
		t.Setenv("HOME", t.TempDir())
		db, err := store.Open()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		data, _ := json.Marshal(d.identity)
		rec, err := db.Create(d.Scope, data)
		if err != nil {
			t.Fatal(err)
		}
		d.db, d.recordID = db, rec.ID
	}
	d.active.Store(true)
	s := d.gate(call, "Fixture")
	s.until = time.Now().Add(4 * time.Minute)
	s.paired = true
	t.Cleanup(func() { s.mu.Lock(); defer s.mu.Unlock(); s.stopped = true; s.resetSession() })
	return fixtureQueue{t, s, priv}
}
func (f fixtureQueue) request(r w.Request) w.Response {
	r.Session = "lab"
	return f.s.handle(f.s.candidate, r)
}
func (f fixtureQueue) read() *w.Queue {
	f.t.Helper()
	r := f.request(w.Request{Op: "read", ID: "feed:queue-1"})
	if r.Code != "queue-1" || r.Body != "Fixture" || r.View == nil || len(r.View.Rows) != 1 || r.View.Rows[0].Queue == nil {
		f.t.Fatal("missing offer", r.Status, r.Code)
	}
	return r.View.Rows[0].Queue
}
func (f fixtureQueue) signed(q *w.Queue, k g.Kind, txt string, photo []byte) w.Request {
	a := g.Action{Kind: k, Text: txt, CommandID: pair.Random(18), ActionRef: q.ActionRef, Target: g.Target{ThreadRef: q.ThreadRef, TurnRef: q.TurnRef, Revision: q.Revision, BindingID: "test", Generation: 7}}
	if len(photo) > 0 {
		h := sha256.Sum256(photo)
		a.ImageSHA256 = hex.EncodeToString(h[:])
	}
	p := f.request(w.Request{Op: "prepare", Command: &a})
	if p.Status != "sign" {
		f.t.Fatal(k, "prepare", p.Status)
	}
	digest := g.Digest(g.Offer{Host: p.Proof.Host, Challenge: p.Proof.Nonce, Expires: time.UnixMilli(p.Proof.Expires), Preview: p.Proof.Preview}, a)
	sig, _ := ecdsa.SignASN1(rand.Reader, f.priv, digest[:])
	return w.Request{Op: "commit", Command: &a, Photo: photo, Signature: sig}
}
func TestQueueSigned(t *testing.T) {
	for _, mode := range []string{"complete", "changed", "readFailed", "access", "revoke", "unknown", "expire", "newBinding", "failed", "upgraded"} {
		t.Run(mode, func(t *testing.T) {
			done := false
			sent := 0
			f := fixtureNext(t, func(e event) ownerReply {
				id := strings.Repeat("a", 64)
				if done && mode == "changed" {
					id = strings.Repeat("b", 64)
				}
				if e.Op == "receipt" {
					return ownerReply{Status: "completed"}
				}
				if e.Op == "submit" {
					sent++
					if e.Text != "final" || len(e.Photo) != 0 || e.Kind != g.Text || e.QueueKey != id || !done || !e.Background || e.QueueAccess != 3 {
						t.Fatal("unexpected dispatch")
					}
					if mode == "unknown" {
						return ownerReply{Status: "offline"}
					}
					if mode == "failed" {
						return ownerReply{Status: "failed"}
					}
					return ownerReply{Status: "started"}
				}
				if done && mode == "readFailed" {
					return ownerReply{Status: "readFailed"}
				}
				r := ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Job: !done, Target: g.Target{Revision: "ref"}}}}}
				if e.QueueScan {
					r.Candidates = []queueTarget{{Revision: "ref", Identity: id, Done: done}}
				}
				return r
			})
			if f.request(w.Request{Op: "read", ID: "feed:input"}).View.Rows[0].Queue != nil {
				t.Fatal("old phone")
			}
			a := f.read()
			if a.State != "empty" || a.Revision != f.read().Revision {
				t.Fatal("unstable")
			}
			var buf bytes.Buffer
			jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 20, 20)), nil)
			r := f.signed(a, g.Queue, "", buf.Bytes())
			bad := r
			bad.Signature = nil
			if f.request(bad).Status != "expired" {
				t.Fatal("unsigned")
			}
			bad = r
			bad.Photo = nil
			if f.request(bad).Status != "denied" || f.request(r).Status != "queued" || f.request(r).Status != "expired" {
				t.Fatal("photo or replay")
			}
			b := f.read()
			if !b.HasPhoto || b.ThreadRef != a.ThreadRef || b.TurnRef != a.TurnRef || a.Revision == b.Revision {
				t.Fatal("version")
			}
			replace := f.signed(b, g.Replace, "edit", nil)
			if f.request(replace).Status != "queued" || f.request(w.Request{Op: "receipt", ID: b.CommandID}).Status != "replaced" {
				t.Fatal("replace")
			}
			c := f.read()
			if c.HasPhoto || c.Text != "edit" || f.request(f.signed(c, g.Cancel, "", nil)).Status != "cancelled" || f.request(replace).Status != "expired" {
				t.Fatal("cancel")
			}
			r = f.signed(f.read(), g.Queue, "final", nil)
			if f.request(r).Status != "queued" {
				t.Fatal("requeue")
			}
			if f.s.handle(key.NewNode().Public(), w.Request{Op: "receipt", ID: r.Command.CommandID, Session: "lab"}).Status != "denied" {
				t.Fatal("wrong peer")
			}
			f.s.mu.Lock()
			defer f.s.mu.Unlock()
			q := f.s.next.(*nextTurns)
			q.timer.Stop()
			done = true
			if mode == "upgraded" {
				n := 15
				f.s.durable.Access = &n
			}
			if mode == "access" {
				n := 1
				f.s.durable.Access = &n
			}
			if mode == "revoke" {
				f.s.stopped = true
				f.s.resetSession()
			}
			if mode == "expire" {
				f.s.until = time.Now().Add(-time.Second)
			}
			if mode == "newBinding" {
				f.s.durable.Grant.Generation++
			}
			for i := 0; i < 3; i++ {
				q.poll(f.s)
			}
			state := q.receipt(r.Command.CommandID)
			switch mode {
			case "complete", "upgraded":
				if sent != 1 || state != "completed" || len(q.entries) > 0 {
					t.Fatal(sent, state)
				}
			case "unknown", "failed":
				if sent != 1 || state != map[string]string{"unknown": "unverified", "failed": "failed"}[mode] {
					t.Fatal(sent, state)
				}
			case "revoke":
				if sent != 0 || state != "" || len(q.entries) > 0 {
					t.Fatal("data retained")
				}
			default:
				if sent != 0 || state != "paused" {
					t.Fatal(mode, sent, state)
				}
			}
		})
	}
}
