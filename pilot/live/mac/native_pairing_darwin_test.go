//go:build localtest && macoverlay

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"os"
	"testing"
	"time"

	store "continue.local/readout/internal/livegrant"
	w "continue.local/readout/pilot/live/wire"
	"tailscale.com/types/key"
)

func TestNativePairing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CT_LOOP_PORT", "")
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := region()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := signer.PublicKey.Bytes()
	phone := key.NewNode().Public()
	deadline := time.Now().Add(time.Minute)
	e := &enrollment{db: db, region: r}
	gate := &Gate{enrollment: e, grantID: "0123456789abcdef0123456789abcdef", until: deadline,
		invite: w.Invite{Remember: w.Remember, Token: "fixture", Expires: deadline.Unix()},
		call: func(ev event) ownerReply {
			if ev.Op == "compare" && ev.Value != "" {
				return ownerReply{Status: "approvedNative"}
			}
			if ev.Op == "lease" {
				return ownerReply{Status: "ok"}
			}
			return ownerReply{Status: "denied"}
		}}
	req := w.Request{Op: "claim", Token: "fixture", Remember: w.Remember, ID: "feed:quota", Public: pub}
	if gate.handle(phone, req).Status != "waiting" {
		t.Fatal("confirmation required")
	}
	var result w.Response
	for i := 0; i < 250; i++ {
		result = gate.handle(phone, req)
		if result.Status != "waiting" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if result.Status != "offered" || result.Grant == nil {
		t.Fatal(result.Status)
	}
	defer e.server.Close()
	if _, err := db.Info(); !os.IsNotExist(err) {
		t.Fatal("stored before signed activation")
	}
	g := e.next
	q := w.Request{Op: "activate", Remember: w.Remember, ID: g.grantID}
	if g.handle(key.NewNode().Public(), q).Status != "denied" {
		t.Fatal("wrong phone")
	}
	proof := g.handle(phone, q).Proof
	if proof == nil {
		t.Fatal("challenge")
	}
	digest := w.ResumeDigest(q.Op, *result.Grant, phone, *proof)
	q.Signature, _ = ecdsa.SignASN1(rand.Reader, signer, digest[:])
	active := g.handle(phone, q)
	if active.Status != "active" || g.rights() != 15 {
		t.Fatal("missing native access", active.Status)
	}
	rec, err := db.Load()
	var saved identity
	if err != nil || json.Unmarshal(rec.Payload, &saved) != nil || saved.Access == nil || *saved.Access != 15 || saved.Phone != phone {
		t.Fatal("stored authorization")
	}
	restored := (&durable{identity: saved}).gate(nil, "fixture")
	if restored.rights() != 15 {
		t.Fatal("reloaded authorization")
	}
	if g.handle(phone, w.Request{Op: "revoke", Session: active.Session}).Status != "revoked" {
		t.Fatal("revoke")
	}
	if _, err := db.Info(); !os.IsNotExist(err) {
		t.Fatal("grant retained")
	}
}

func TestNativePairingScope(t *testing.T) {
	var temporary *enrollment
	if temporary.approve("approvedNative") || !temporary.approve("approved") {
		t.Fatal("temporary")
	}
	e := &enrollment{}
	if e.approve("denied") || e.approve("15") || !e.approve("approved") || e.access != nil {
		t.Fatal("legacy confirmation")
	}
	if (&Gate{durable: &durable{}}).rights() != 3 {
		t.Fatal("legacy default")
	}
	for _, n := range []int{0, 1, 3, 7, 15} {
		if (&Gate{durable: &durable{identity: identity{Access: &n}}}).rights() != n {
			t.Fatal("existing access changed")
		}
	}
}
