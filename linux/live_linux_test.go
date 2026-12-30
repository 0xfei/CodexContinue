//go:build localtest

package main

import (
	"context"
	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/link"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	tc "github.com/tailscale/tailcat"
	"os"
	"os/exec"
	"strings"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"testing"
	"time"
)

type fixture struct {
	qr      chan string
	approve chan string
}

func (f fixture) invite(s string) error { f.qr <- s; return nil }
func (f fixture) confirm(ctx context.Context, s string) bool {
	select {
	case correct := <-f.approve:
		return correct == s
	case <-ctx.Done():
		return false
	}
}
func (fixture) active() {}

func TestLive(t *testing.T) {
	if os.Getenv("CT_ISOLATED_FIXTURE") != "1" {
		t.Skip("requires tests/lab.py")
	}
	link.PrivateLogs()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	dir, _ := os.Getwd()
	f := fixture{make(chan string, 1), make(chan string, 1)}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, options{Dir: dir, Send: true, Exec: true}, f) }()
	var raw string
	select {
	case raw = <-f.qr:
	case e := <-done:
		t.Fatal("start", e)
	case <-ctx.Done():
		t.Fatal("qr")
	}
	v, ok := w.Parse(raw)
	if !ok {
		t.Fatal("invalid invitation")
	}
	sk, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := sk.PublicKey.Bytes()
	client := &tc.Client{Key: key.NewNode(), Server: v.Address, Logf: logger.Discard}
	defer client.Close()
	f.approve <- v.Code(client.Key.Public(), pub)
	call := func(q w.Request) w.Response {
		t.Helper()
		c, e := client.DialTCPPort(ctx, w.Port)
		if e != nil {
			t.Fatal(q.Op, "connect")
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		var r w.Response
		if json.NewEncoder(c).Encode(q) != nil || pair.ReadFrame(c, 2<<20, &r) != nil {
			t.Fatal(q.Op, "frame")
		}
		return r
	}
	claim := w.Request{Op: "claim", ID: "feed:quota", Token: v.Token, Public: pub}
	r := call(claim)
	if r.Status != "waiting" {
		t.Fatal("must wait for comparison", r.Status)
	}
	for i := 0; i < 20 && r.Status == "waiting"; i++ {
		time.Sleep(50 * time.Millisecond)
		r = call(claim)
	}
	if r.Status != "paired" || r.View == nil {
		t.Fatal("claim", r.Status)
	}
	t.Log("cc-live-4 paired via local relay")
	status := func(locale string, parts ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "/run/ctbin/codetinue", "status")
		cmd.Env = append(os.Environ(), "LC_ALL="+locale)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range parts {
			if !strings.Contains(string(out), part) {
				t.Fatal("missing status field", part)
			}
		}
	}
	status("zh_CN.UTF-8", "已授权设备  1 台", "iPhone · ", "近期活跃", "上次通信", "授权至", "权限      可发送文字，含只读批处理")
	status("en_US.UTF-8", "Authorized devices  1", "Recently active", "Last contact", "Expires", "Can send messages, including read-only batch results")
	t.Log("second terminal sees active grant and scoped permissions")
	v1 := r.View
	if len(v1.Rows) != 2 {
		t.Fatal("rows", len(v1.Rows))
	}
	var row1 w.Row
	for _, x := range v1.Rows {
		switch x.Summary {
		case "EXEC RESULT":
			if x.CanEdit {
				t.Fatal("batch writable")
			}
		case "LINUX READY":
			row1 = x
		default:
			t.Fatal("unexpected result")
		}
	}
	if !row1.CanEdit {
		t.Fatal("not editable")
	}
	if r = call(w.Request{Op: "result", ID: row1.Revision}); r.Status != "ok" || r.Body != "LINUX READY" {
		t.Fatal("result", r.Status)
	}
	if r = call(w.Request{Op: "read", ID: "feed:" + v1.Revision}); r.Status != "unchanged" {
		t.Fatal("delta", r.Status)
	}
	a := g.Action{Target: row1.Target, CommandID: "11111111-1111-4111-8111-111111111111", ActionRef: row1.ActionRef, Kind: g.Text, Text: "FOLLOWUP_LINUX"}
	a.BindingID = v1.BindingID
	a.Generation = v1.Generation
	r = call(w.Request{Op: "prepare", Command: &a})
	if r.Status != "sign" || r.Proof == nil || r.Proof.Preview != a.Text {
		t.Fatal("proof", r.Status)
	}
	p := r.Proof
	digest := g.Digest(g.Offer{Host: p.Host, Challenge: p.Nonce, Expires: time.UnixMilli(p.Expires), Preview: p.Preview}, a)
	sig, _ := ecdsa.SignASN1(rand.Reader, sk, digest[:])
	commit := w.Request{Op: "commit", Command: &a, Signature: sig}
	if r = call(commit); r.Status != "started" {
		t.Fatal("submit", r.Status)
	}
	t.Log("signed original thread turn started")
	if r = call(commit); r.Status != "expired" {
		t.Fatal("duplicate", r.Status)
	}
	var seen []string
	revision := v1.Revision
	for i := 0; i < 75; i++ {
		time.Sleep(100 * time.Millisecond)
		update := call(w.Request{Op: "read", ID: "feed:" + revision})
		if update.Status != "unchanged" {
			v2 := update.View
			if update.Status != "ok" || v2 == nil || v2.BindingID != v1.BindingID || v2.Revision == revision {
				t.Fatal("feed update", update.Status)
			}
			revision = v2.Revision
			if j := v2.Current; j != nil && j.History != "" {
				if j.ThreadRef != row1.ThreadRef || j.TurnRef == row1.TurnRef || !j.Job {
					t.Fatal("wrong active thread")
				}
				h := call(w.Request{Op: "history", ID: j.History + ":0"})
				var page struct{ Entries []entry }
				if h.Status == "ok" && json.Unmarshal([]byte(h.Body), &page) == nil && len(page.Entries) > 0 {
					text := page.Entries[0].Text
					if text != j.Summary || j.Updated == 0 {
						t.Fatal("progress mismatch")
					}
					if len(seen) == 0 || seen[len(seen)-1] != text {
						seen = append(seen, text)
						t.Log("progress", text)
					}
					if text == "CHECKING" && (len(page.Entries) < 2 || page.Entries[1].Text != "WORKING") {
						t.Fatal("previous progress missing")
					}
				}
			}
		}
		r = call(w.Request{Op: "receipt", ID: a.CommandID})
		if r.Status == "completed" {
			break
		}
	}
	if r.Status != "completed" {
		t.Fatal("receipt", r.Status)
	}
	if len(seen) != 2 || seen[0] != "WORKING" || seen[1] != "CHECKING" {
		t.Error("missing sequential progress")
	}
	final := call(w.Request{Op: "read", ID: "feed:"}).View
	found := false
	if final != nil {
		for _, x := range final.Rows {
			if x.Summary == "LINUX DONE" && x.ThreadRef == row1.ThreadRef && x.TurnRef != row1.TurnRef {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("missing latest result")
	}
	if r = call(w.Request{Op: "revoke"}); r.Status != "revoked" {
		t.Fatal("revoke")
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("revocation timeout")
	}
	status("zh_CN.UTF-8", "已授权设备  0 台", "没有共享")
	status("C", "Authorized devices  0", "No active sharing.")
	t.Log("result, batch read-only, replay rejection, completion receipt, revocation")
}

func TestDefaultFeed(t *testing.T) {
	if os.Getenv("CT_ISOLATED_FIXTURE") != "1" {
		t.Skip("requires tests/lab.py")
	}
	dir, _ := os.Getwd()
	client, e := startRPC(t.Context(), dir)
	if e != nil {
		t.Fatal(e)
	}
	defer client.close()
	a := newGrant(options{Dir: dir}, client, t.TempDir())
	v, e := a.snapshot()
	if e != nil || len(v.Rows) != 1 || v.Rows[0].CanEdit || v.Rows[0].Job {
		t.Fatal("default read-only query")
	}
}
