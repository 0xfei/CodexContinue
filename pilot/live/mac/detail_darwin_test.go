//go:build localtest && queuev5 && macoverlay

package main

import (
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
)

func TestDetailProjectionAndRefresh(t *testing.T) {
	f := fixtureNext(t, func(e event) ownerReply {
		row := w.Row{Job: true, Conversation: "session", Round: "turn", History: "log", Target: g.Target{Revision: "active"}}
		return ownerReply{Status: "ok", View: &w.View{Current: &row, Rows: []w.Row{row}, Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Target: g.Target{Revision: "snapshot"}}}
	})
	read := func(id string) w.Response { return f.request(w.Request{Op: "read", ID: "feed:" + id}) }
	legacy := read("queue-1")
	if legacy.View == nil || legacy.View.Rows[0].Round != "" || legacy.View.Current.Conversation != "" {
		t.Fatal("legacy projection")
	}
	for _, id := range []string{"detail-1:" + legacy.View.Revision, "detail-1:input", "question-1:detail-1:queue-1"} {
		reply := read(id)
		if reply.Status != "ok" || reply.View == nil || reply.View.Revision == legacy.View.Revision {
			t.Fatalf("missing opt-in snapshot: %s", reply.Status)
		}
		if id == "question-1:detail-1:queue-1" && reply.Code != "queue-1" {
			t.Fatal("queue negotiation")
		}
		for _, row := range []w.Row{*reply.View.Current, reply.View.Rows[0]} {
			if row.Conversation != "session" || row.Round != "turn" || row.History != "log" {
				t.Fatal("missing identifiers")
			}
		}
		if read("detail-1:"+reply.View.Revision).Status != "unchanged" {
			t.Fatal("unstable revision")
		}
	}
}
