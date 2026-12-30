//go:build localtest && macoverlay

package main

import (
	"strings"
	"testing"
	"time"

	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
)

func TestCompletedNotSentReason(t *testing.T) {
	for _, reason := range []string{"profileUnavailable", "accessRequired", "queueBusy", "", "private details"} {
		f := fixtureNext(t, func(e event) ownerReply {
			if e.Op == "submit" {
				return ownerReply{Status: "notSent", Body: reason}
			}
			row := w.Row{Target: g.Target{ThreadRef: strings.Repeat("a", 32), TurnRef: strings.Repeat("b", 32), Revision: "ref"}, CanEdit: true, ActionRef: "act"}
			return ownerReply{Status: "ok", View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{row}},
				Candidates: []queueTarget{{Revision: "ref", Identity: strings.Repeat("b", 64), Done: true}}}
		})
		access := 15
		f.s.durable.Access = &access
		req := f.completedCommand("next")
		want := reason
		if reason == "private details" {
			want = ""
		}
		for _, r := range []w.Response{f.request(req), f.request(w.Request{Op: "receipt", ID: req.Command.CommandID})} {
			if r.Status != "notSent" || r.Code != want || r.Body != "" {
				t.Fatalf("unexpected notSent response %q %q", r.Status, r.Code)
			}
		}
		if f.request(req).Status != "expired" {
			t.Fatal("replay allowed")
		}
	}
}
