//go:build localtest

package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	store "continue.local/readout/internal/livegrant"
	w "continue.local/readout/pilot/live/wire"
	"strconv"
	"tailscale.com/types/key"
)

// Only run under the synthetic owner harness, with its private stdin/stdout.
func TestDesktopPipe(t *testing.T) {
	mode := os.Getenv("CT_TEST_DESKTOP")
	if mode == "" {
		t.Skip()
	}
	home := os.Getenv("HOME")
	if filepath.Dir(home) != "/private/tmp" || !strings.HasPrefix(filepath.Base(home), "ct-owner-") || filepath.Join(home, ".codex") != os.Getenv("CODEX_HOME") {
		t.Fatal("fixture only")
	}
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := signer.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	phone := key.NewNode().Public()
	gate := &Gate{grantID: "fixture", candidate: phone, pub: pub, until: time.Now().Add(time.Minute), paired: true, quota: true}
	send, receive := json.NewEncoder(os.Stdout), json.NewDecoder(os.Stdin)
	gate.call = func(ev event) ownerReply {
		var reply ownerReply
		if send.Encode(ev) != nil || receive.Decode(&reply) != nil {
			t.Fatal("bridge disconnected")
		}
		if ev.Op == "submit" {
			t.Fatal("must never start or resume")
		}
		return reply
	}
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	d := &durable{db: db, identity: identity{Phone: phone, Public: pub, Grant: w.Grant{BindingID: "fixture", Generation: 1}}, session: "lab"}
	raw, _ := json.Marshal(d.identity)
	record, err := db.Create(d.Scope, raw)
	if err != nil {
		t.Fatal(err)
	}
	d.recordID = record.ID
	d.active.Store(true)
	gate.durable = d
	read := func(id string) w.Response {
		return gate.handle(phone, w.Request{Op: "read", ID: "feed:" + id, Session: d.session})
	}
	if v := read("quota").View; v == nil || v.Current != nil || len(v.Rows) != 1 {
		t.Fatal("opt-in required")
	}
	oldCode := "desktopAccessRequired"
	if os.Getenv("CT_TEST_PROFILE") == "unsupported" {
		oldCode = ""
	}
	if old := read("input").View; old == nil || old.Current != nil || len(old.Rows) != 1 || old.Rows[0].Blocked != oldCode {
		t.Fatal("old binding must stay locked")
	}
	if gate.setAccess(11) || !gate.setAccess(0) {
		t.Fatal("permission dependencies")
	}
	if v := read("input").View; v == nil || v.Mode != "accessPaused" || len(v.Rows) != 0 || v.Current != nil || v.Quota != nil {
		t.Fatal("paused feed")
	}
	if gate.handle(phone, w.Request{Op: "files", ID: strings.Repeat("x", 32), Session: d.session}).Status != "denied" {
		t.Fatal("paused media")
	}
	mask, err := strconv.Atoi(os.Getenv("CT_TEST_ACCESS"))
	if err != nil || !gate.setAccess(mask) {
		t.Fatal("permission update")
	}
	stored, err := db.Load()
	var snapshot identity
	if err != nil || stored.ID != record.ID || json.Unmarshal(stored.Payload, &snapshot) != nil || snapshot.Phone != phone || snapshot.Access == nil || *snapshot.Access != mask {
		t.Fatal("persistence")
	}
	response := read("input")
	v := response.View
	if v == nil || response.Code != "input-1" {
		t.Fatal("input")
	}
	if mode == "locked" {
		if v.Rows[0].Blocked != os.Getenv("CT_TEST_BLOCK") {
			t.Fatal("reason", v.Rows[0].Blocked)
		}
		if v.Current != nil || len(v.Rows) != 1 || v.Rows[0].CanEdit {
			t.Fatal("unexpected access")
		}
		return
	}
	if v.Current == nil || !v.Current.Job || !v.Current.CanEdit || len(v.Rows) != 0 || v.Phase != "running" {
		t.Fatal("missing live turn")
	}
	data, _ := json.Marshal(response)
	for _, raw := range []string{home, gate.slot.target.Thread, gate.slot.target.Turn} {
		if raw == "" || bytes.Contains(data, []byte(raw)) {
			t.Fatal("physical metadata in response")
		}
	}
	if read(v.Revision).Status != "unchanged" {
		t.Fatal("unstable view")
	}
	r := v.Current
	a := g.Action{Target: r.Target, ActionRef: r.ActionRef, Kind: g.Steer, CommandID: "4421F286-934B-4025-BCD2-67D12623D774", Text: "CT_ONCE Include a test for zero and explain the result."}
	a.BindingID, a.Generation = v.BindingID, v.Generation
	request := w.Request{Op: "prepare", Command: &a, Session: d.session}
	a.TurnRef = "wrong"
	if gate.handle(phone, request).Status != "expired" {
		t.Fatal("turn mixup")
	}
	a.TurnRef = r.TurnRef
	if gate.handle(phone, request).Status != "sign" {
		t.Fatal("prepare")
	}
	h := g.Digest(gate.offer, a)
	request.Op = "commit"
	if gate.handle(phone, request).Status != "expired" {
		t.Fatal("unsigned commit")
	}
	request.Signature, err = ecdsa.SignASN1(rand.Reader, signer, h[:])
	if err != nil {
		t.Fatal(err)
	}
	if gate.handle(key.NewNode().Public(), request).Status != "denied" {
		t.Fatal("other peer")
	}
	if mode == "revoke" {
		if !gate.setAccess(7) || read("input").View.Current != nil || !gate.setAccess(15) || gate.handle(phone, request).Status != "expired" {
			t.Fatal("revoked signature")
		}
		return
	}
	if mode == "expiry" {
		gate.until = time.Now()
		if gate.handle(phone, request).Status != "reconnect" {
			t.Fatal("expired session")
		}
		return
	}
	if mode == "disconnect" {
		gate.call(event{Op: "disconnectFixture"})
		if gate.handle(phone, request).Status != "expired" {
			t.Fatal("lost owner")
		}
		gate.call(event{Op: "restoreFixture"})
		if gate.handle(phone, request).Status != "expired" {
			t.Fatal("old challenge after reconnect")
		}
		if view := read("input").View; view == nil || view.Current == nil || view.Current.ActionRef == a.ActionRef {
			t.Fatal("no fresh action after reconnect")
		}
		return
	}
	if mode == "stale" {
		gate.call(event{Op: "finishFixture"})
		if gate.handle(phone, request).Status != "expired" {
			t.Fatal("completed turn reused")
		}
		return
	}
	if got := gate.handle(phone, request).Status; got != "accepted" {
		t.Fatal("commit", got)
	}
	if gate.handle(phone, request).Status != "expired" {
		t.Fatal("replayed signature")
	}
	if gate.handle(phone, w.Request{Op: "receipt", ID: a.CommandID, Session: d.session}).Status != "accepted" {
		t.Fatal("receipt")
	}
	// Even a fresh signature cannot reuse the command ID.
	v = read("input").View
	if v == nil || v.Current == nil || v.Current.ActionRef == a.ActionRef {
		t.Fatal("consumed action still live")
	}
	a.Target, a.ActionRef = v.Current.Target, v.Current.ActionRef
	a.BindingID, a.Generation = v.BindingID, v.Generation
	request = w.Request{Op: "prepare", Command: &a, Session: d.session}
	if gate.handle(phone, request).Status != "sign" {
		t.Fatal("fresh prepare")
	}
	h = g.Digest(gate.offer, a)
	request.Op = "commit"
	request.Signature, err = ecdsa.SignASN1(rand.Reader, signer, h[:])
	if err != nil || gate.handle(phone, request).Status != "expired" {
		t.Fatal("replayed command")
	}
}

func TestAccessScopeAndContinue(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	phone := key.NewNode().Public()
	signing, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := signing.PublicKey.Bytes()
	d := &durable{db: db, identity: identity{Phone: phone, Public: pub, Grant: w.Grant{BindingID: "fixture", Generation: 7}}, session: "test"}
	data, _ := json.Marshal(d.identity)
	rec, err := db.Create(d.Scope, data)
	if err != nil {
		t.Fatal(err)
	}
	d.recordID = rec.ID
	d.active.Store(true)
	sent := 0
	gate := d.gate(func(ev event) ownerReply {
		if ev.Op == "submit" {
			sent++
			return ownerReply{Status: "started"}
		}
		if ev.Op != "read" {
			t.Fatalf("unexpected owner operation %s", ev.Op)
		}
		r := w.Row{Target: g.Target{ThreadRef: "session", TurnRef: "turn", Revision: "row"}, CanEdit: true, ActionRef: "go", Suggestion: "try this"}
		return ownerReply{Status: "ok", View: &w.View{Phase: "feed", Target: g.Target{Revision: "feed"}, Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{r}}}
	}, "fixture")
	gate.paired = true
	gate.until = time.Now().Add(time.Minute)
	ask := func(q w.Request) w.Response { q.Session = "test"; return gate.handle(phone, q) }
	read := func() *w.View { return ask(w.Request{Op: "read", ID: "feed:input"}).View }
	first := read()
	r := first.Rows[0]
	a := g.Action{Kind: g.Continue, Target: r.Target, ActionRef: r.ActionRef, CommandID: "4421F286-934B-4025-BCD2-67D12623D774"}
	a.BindingID, a.Generation = first.BindingID, first.Generation
	prepare := w.Request{Op: "prepare", Command: &a}
	if ask(prepare).Status != "sign" {
		t.Fatal("initial continue")
	}
	sign := func() w.Request {
		h := g.Digest(gate.offer, a)
		sig, _ := ecdsa.SignASN1(rand.Reader, signing, h[:])
		return w.Request{Op: "commit", Command: &a, Signature: sig}
	}
	stale := sign()
	if !gate.setAccess(1) {
		t.Fatal("read only")
	}
	v := read()
	if v.Rows[0].CanEdit || v.Rows[0].ActionRef != "" || v.Rows[0].Suggestion != "" || v.Revision == first.Revision || ask(prepare).Status != "denied" || ask(stale).Status != "denied" {
		t.Fatal("read only scope")
	}
	if ask(w.Request{Op: "access", ID: "15"}).Status != "denied" || gate.rights() != 1 {
		t.Fatal("phone cannot change access")
	}
	if !gate.setAccess(3) || !read().Rows[0].CanEdit || ask(stale).Status != "expired" || ask(prepare).Status != "sign" || ask(sign()).Status != "started" || sent != 1 {
		t.Fatal("fresh continue required")
	}
	if err = db.Revoke(); err != nil {
		t.Fatal(err)
	}
	if gate.setAccess(15) {
		t.Fatal("revoked grant modified")
	}
}
