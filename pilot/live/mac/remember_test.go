//go:build localtest

package main

import (
	g "continue.local/readout/internal/guidance"
	store "continue.local/readout/internal/livegrant"
	w "continue.local/readout/pilot/live/wire"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"os"
	"runtime"
	"syscall"
	"tailscale.com/types/key"
	"testing"
	"time"
)

func TestExpiredSessionRenewsOnlyWithPinnedProof(t *testing.T) {
	k := key.NewNode().Public()
	signing, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := signing.PublicKey.Bytes()
	scope := store.Scope{}
	if runtime.GOOS == "linux" {
		dir := t.TempDir()
		info, _ := os.Stat(dir)
		st := info.Sys().(*syscall.Stat_t)
		scope = store.Scope{Project: dir, Dev: uint64(st.Dev), Inode: uint64(st.Ino)}
	}
	d := &durable{identity: identity{Phone: k, Public: pub, Scope: scope, Grant: w.Grant{BindingID: "fixture", Generation: 42, Scope: scope.Name()}}}
	d.active.Store(true)
	count := 0
	s := d.gate(func(e event) ownerReply {
		count++
		switch e.Op {
		case "lease":
			return ownerReply{Status: "ok"}
		case "read":
			return ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli()}}
		default:
			t.Fatal("unexpected operation")
		}
		return ownerReply{}
	}, "fixture")
	s.paired = true
	d.session = "old"
	s.until = time.Now().Add(-time.Minute)
	s.offer = g.Offer{Challenge: "stale"}
	s.pending = g.Action{Text: "stale"}
	for _, op := range []string{"read", "prepare", "commit", "revoke", "files"} {
		if s.handle(k, w.Request{Op: op, Session: "old"}).Status != "reconnect" || count != 0 {
			t.Fatal("expired", op)
		}
	}
	q := w.Request{Op: "resume", Remember: w.Remember, ID: s.grantID}
	if s.handle(key.NewNode().Public(), q).Status != "denied" {
		t.Fatal("unapproved peer")
	}
	proof := s.handle(k, q).Proof
	if proof == nil {
		t.Fatal("challenge")
	}
	digest := w.ResumeDigest("resume", d.Grant, k, *proof)
	q.Signature, _ = ecdsa.SignASN1(rand.Reader, signing, digest[:])
	r := s.handle(k, q)
	if r.Status != "active" || r.Session == "old" || r.Session == "" || count != 1 || s.offer.Challenge != "" || s.pending.Text != "" {
		t.Fatal("renewal")
	}
	if s.handle(k, q).Status != "denied" {
		t.Fatal("replayed proof")
	}
	if s.handle(k, w.Request{Op: "commit", Session: r.Session}).Status != "reconnect" || count != 1 {
		t.Fatal("stale action")
	}
	if s.handle(k, w.Request{Op: "read", Session: "old"}).Status != "reconnect" {
		t.Fatal("old session")
	}
	v := s.handle(k, w.Request{Op: "read", ID: "feed:", Session: r.Session}).View
	if v == nil || v.BindingID != d.Grant.BindingID || v.Generation != 42 || count != 2 {
		t.Fatal("identity")
	}
}
