package main

import (
	"context"
	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/link"
	w "continue.local/readout/pilot/live/wire"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	tc "github.com/tailscale/tailcat"
	"os"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"testing"
	"time"
)

func TestGate(t *testing.T) {
	phone, other := key.NewNode().Public(), key.NewNode().Public()
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := signer.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	grant := &Gate{grantID: "grant", until: time.Now().Add(time.Minute), invite: w.Invite{Token: "token", Expires: time.Now().Unix() + 60}}
	count := 0
	confirmed := make(chan struct{})
	grant.call = func(e event) ownerReply {
		switch e.Op {
		case "compare":
			<-confirmed
			return ownerReply{Status: "approved"}
		case "result", "history", "tiny", "cover", "clip", "files", "block", "piece", "prefix", "source":
			return ownerReply{Status: "ok", Body: "last output"}
		case "submit":
			count++
			return ownerReply{Status: "started"}
		case "initial", "read":
			return ownerReply{Status: "ok", View: &w.View{Quota: &w.Quota{Weekly: &w.Window{Remaining: 46}}, Target: g.Target{ThreadRef: "thread", TurnRef: "turn", Revision: "rev"}, ActionRef: "act", Phase: "ready", Suggestion: "next", Until: grant.until.UnixMilli()}}
		}
		return ownerReply{}
	}
	read := w.Request{Op: "read"}
	output := w.Request{Op: "result", ID: "0123456789abcdef0123456789abcdef"}
	if grant.handle(phone, output).Body != "" {
		t.Fatal("output before pairing")
	}
	claim := w.Request{Op: "claim", Public: pub, Token: "token"}
	if grant.handle(phone, claim).Status != "waiting" || grant.handle(phone, read).View != nil || grant.handle(other, claim).Status != "denied" {
		t.Fatal("pairing isolation")
	}
	close(confirmed)
	for i := 0; i < 100 && grant.handle(phone, claim).Status != "paired"; i++ {
		time.Sleep(time.Millisecond)
	}
	v := grant.handle(phone, read).View
	if v == nil || grant.handle(other, read).View != nil || grant.allowed(other) {
		t.Fatal("peer pinning")
	}
	if v.Quota != nil || grant.handle(phone, w.Request{Op: "read", ID: "feed:quota"}).View.Quota != nil {
		t.Fatal("legacy grant received quota")
	}
	if grant.handle(phone, output).Body != "last output" || grant.handle(other, output).Body != "" {
		t.Fatal("output scope")
	}
	if reply := grant.handle(phone, w.Request{Op: "read", ID: "feed:rev"}); reply.Status != "unchanged" || reply.View != nil {
		t.Fatal("unchanged feed sent again")
	}
	for _, op := range []string{"history", "tiny", "cover", "clip", "files", "block", "piece", "prefix", "source"} {
		q := w.Request{Op: op, ID: output.ID}
		if grant.handle(other, q).Status != "denied" || grant.handle(phone, q).Status != "ok" {
			t.Fatal("media scope", op)
		}
	}
	a := g.Action{Target: v.Target, ActionRef: "act", Kind: g.Continue, CommandID: "4421F286-934B-4025-BCD2-67D12623D774"}
	req := w.Request{Op: "prepare", Command: &a}
	if grant.handle(phone, req).Status != "sign" {
		t.Fatal("prepare")
	}
	h := g.Digest(grant.offer, a)
	sig, err := ecdsa.SignASN1(rand.Reader, signer, h[:])
	if err != nil {
		t.Fatal(err)
	}
	req.Op = "commit"
	if grant.handle(phone, req).Status != "expired" {
		t.Fatal("missing signature")
	}
	req.Signature = sig
	a.Revision = "new"
	if grant.handle(phone, req).Status != "expired" {
		t.Fatal("wrong revision")
	}
	a.Revision = "rev"
	if grant.handle(other, req).Status != "denied" || count != 0 {
		t.Fatal("unauthorized")
	}
	if grant.handle(phone, req).Status != "started" || grant.handle(phone, req).Status != "expired" || count != 1 {
		t.Fatal("consume once")
	}
	grant.until = time.Now()
	if grant.handle(phone, read).View != nil || grant.handle(phone, output).Body != "" {
		t.Fatal("expired grant")
	}
}

// Opt in explicitly. Two disposable test nodes, no interactive grant or user data.
func TestRelay(t *testing.T) {
	if os.Getenv("PILOT_TEST_RELAY") != "1" {
		t.Skip()
	}
	link.PrivateLogs()
	r, err := region()
	if err != nil {
		t.Fatal("region directory unavailable")
	}
	srv := &tc.Server{Key: key.NewNode(), Region: r, Logf: logger.Discard, AllowClient: func(k key.NodePublic) bool { return !k.IsZero() }}
	if srv.Start() != nil {
		t.Fatal("start")
	}
	defer srv.Close()
	addr := compact(srv, r)
	if !link.ValidAddr(addr) {
		t.Fatal("invalid region")
	}
	cl := &tc.Client{Key: key.NewNode(), Server: addr, Logf: logger.Discard}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := cl.Ping(ctx); err != nil {
		t.Fatal("encrypted ping failed")
	}
	if _, err := json.Marshal(addr); err != nil {
		t.Fatal("encoding")
	}
}

func TestIndexRetryKeepsPinnedGrant(t *testing.T) {
	phone := key.NewNode().Public()
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := signer.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s := Gate{candidate: phone, paired: true, pub: pub, grantID: "fixed", until: time.Now().Add(time.Minute), invite: w.Invite{Token: "ticket", Expires: time.Now().Unix() + 30}}
	q := w.Request{Op: "claim", Token: "ticket", Public: pub}
	result := ownerReply{Status: "ok", View: &w.View{Phase: "feed", Mode: "readFailed", Until: s.until.UnixMilli(), Target: g.Target{Revision: "shell"}}}
	s.call = func(event) ownerReply { return result }
	if r := s.handle(phone, q); r.Status != "paired" || r.View == nil || r.View.Mode != "readFailed" || r.View.BindingID != "fixed" || r.View.CanEdit || len(r.View.Rows) > 0 {
		t.Fatal("invalid shell")
	}
	if s.handle(key.NewNode().Public(), q).Status != "denied" {
		t.Fatal("pin lost")
	}
	result = ownerReply{Status: "ok", View: &w.View{Phase: "feed"}}
	if r := s.handle(phone, q); r.Status != "paired" || r.View.BindingID != "fixed" {
		t.Fatal("grant changed")
	}
	result = ownerReply{Status: "readFailed"}
	if r := s.handle(phone, w.Request{Op: "read"}); r.Status != "readFailed" || r.View != nil {
		t.Fatal("stale result")
	}
	result = ownerReply{Status: "ok", View: &w.View{Phase: "feed"}}
	if r := s.handle(phone, w.Request{Op: "read"}); r.Status != "ok" || r.View.BindingID != "fixed" {
		t.Fatal("same connection did not recover")
	}
	s.invite.Expires = 0
	if s.handle(phone, q).Status != "expired" {
		t.Fatal("extended QR lifetime")
	}
}

func TestComputerNameRequiresPairedFeed(t *testing.T) {
	phone := key.NewNode().Public()
	gate := Gate{candidate: phone, displayName: "Fixture Mac", until: time.Now().Add(time.Minute),
		call: func(event) ownerReply { return ownerReply{Status: "ok", View: &w.View{}} }}
	q := w.Request{Op: "read", ID: "feed:name"}
	if gate.handle(phone, q).Body != "" {
		t.Fatal("unpaired")
	}
	gate.paired = true
	if gate.handle(phone, q).Body != "" {
		t.Fatal("legacy")
	}
	gate.quota = true
	if gate.handle(phone, q).Body != "Fixture Mac" {
		t.Fatal("missing display name")
	}
	if gate.handle(key.NewNode().Public(), q).Body != "" || gate.handle(phone, w.Request{Op: "read", ID: "feed:"}).Body != "" {
		t.Fatal("wrong peer or unrequested")
	}
}
