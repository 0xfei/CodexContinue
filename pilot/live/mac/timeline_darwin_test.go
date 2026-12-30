//go:build localtest && macoverlay

package main

import (
	"strings"
	"testing"
	"time"

	w "continue.local/readout/pilot/live/wire"
)

func TestTimelineGate(t *testing.T) {
	calls := 0
	var scope string
	f := fixtureNext(t, func(ev event) ownerReply {
		calls++
		scope = ev.Value
		if ev.Op == "read" {
			return ownerReply{Status: "ok", View: &w.View{
				Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{},
			}}
		}
		return ownerReply{Status: "ok", Body: `{"ok":true}`}
	})
	key := strings.Repeat("a", 32)
	ask := func(id string) w.Response { return f.request(w.Request{Op: "history", ID: id}) }
	if ask("t1:"+key).Status != "reconnect" || calls != 0 {
		t.Fatal("missing fresh feed")
	}
	if f.request(w.Request{Op: "read", ID: "feed:detail-1:input"}).Status != "ok" {
		t.Fatal("initial feed")
	}
	res := ask("t1:" + key)
	if res.Code != "timeline-1" || res.Status != "ok" || len(scope) != 64 || res.View != nil {
		t.Fatal("invalid page", res.Status, res.Code)
	}
	old := scope
	if ask("p1:"+key).Code != "timeline-1" || scope != old {
		t.Fatal("invalid previous")
	}
	for _, op := range []string{"tiny", "preview"} {
		if f.request(w.Request{Op: op, ID: "tm" + key[:30]}).Status != "ok" || scope != old {
			t.Fatal(op)
		}
	}
	if ask(key+":0").Code != "" || scope != "" {
		t.Fatal("legacy history changed")
	}
	f.s.durable.Grant.Generation++
	if ask("t1:"+key).Code != "timeline-1" || scope == old {
		t.Fatal("generation shared")
	}
	count := calls
	for _, bad := range []string{"t1:", "p1:" + key + "1", "t1:" + strings.Repeat("z", 32)} {
		if ask(bad).Status != "denied" {
			t.Fatal("bad token")
		}
	}
	deny := 0
	f.s.durable.Access = &deny
	if ask("t1:"+key).Status != "denied" || calls != count {
		t.Fatal("unauthorized read")
	}
}
