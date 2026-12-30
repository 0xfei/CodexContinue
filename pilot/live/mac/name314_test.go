package main

import (
	w "continue.local/readout/pilot/live/wire"
	"encoding/json"
	"tailscale.com/types/key"
	"testing"
	"time"
)

func Test314NameRead(t *testing.T) {
	phone := key.NewNode().Public()
	state := "ok"
	g := Gate{paired: true, candidate: phone, quota: true, displayName: "示例 Mac", grantID: "fixture", until: time.Now().Add(time.Minute),
		call: func(e event) ownerReply {
			if e.Op != "read" {
				t.Fatalf("wrong event")
			}
			v := &w.View{Phase: "feed", Quota: &w.Quota{}, Rows: []w.Row{{}}}
			v.Revision = "r1"
			return ownerReply{Status: state, View: v}
		}}
	q := w.Request{Op: "read", ID: "feed:name"}
	read := func() w.Response {
		b, err := json.Marshal(g.handle(phone, q))
		var r w.Response
		if err != nil || json.Unmarshal(b, &r) != nil {
			t.Fatal("wire")
		}
		return r
	}
	ok := func(name string) {
		r := read()
		if r.Status != "ok" || r.Body != name || r.View == nil || r.View.BindingID != "fixture" || r.View.Generation != 1 || r.View.Revision != "r1" || len(r.View.Rows) != 1 || r.View.Quota == nil {
			t.Fatal("full view")
		}
	}
	ok("示例 Mac")
	q.ID = "feed:r1"
	if r := read(); r.Status != "unchanged" || r.Body != "" {
		t.Fatal("incremental")
	}
	q.ID = "feed:name"
	state = "readFailed"
	if r := read(); r.Status != "readFailed" || r.Body != "" || r.View != nil {
		t.Fatal("read failure")
	}
	state = "ok"
	ok("示例 Mac")
	g.displayName = ""
	ok("")
	g.displayName = "示例 Mac"
	g.until = time.Now().Add(-time.Minute)
	if r := read(); r.Status != "denied" || r.Body != "" {
		t.Fatal("expired")
	}
}
