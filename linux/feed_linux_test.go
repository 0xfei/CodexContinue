package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestScope(t *testing.T) {
	a := newGrant(options{Dir: "/projects/a"}, &rpc{ctx: context.Background()}, t.TempDir())
	th := thread{ID: "t", Cwd: a.Dir, Source: json.RawMessage(`"cli"`), UpdatedAt: time.Now().Unix()}
	th.Status.Type = "idle"
	last := turn{ID: "latest", Status: "completed", Items: []item{{Type: "userMessage", Text: "private"}, {Type: "commandExecution", Text: "private"}, {Type: "agentMessage", Phase: "final_answer", Text: "ready"}}}
	r, ok := a.project(th, last)
	if !ok || r.row.CanEdit || r.text != "ready" {
		t.Fatal("defaults")
	}
	if a.submit(event{Op: "submit", ID: "a", Revision: r.row.Revision, Text: "x"}) != "expired" {
		t.Fatal("read only")
	}
	th.Source = json.RawMessage(`"exec"`)
	if _, ok = a.project(th, last); ok {
		t.Fatal("exec visible")
	}
	a.Exec = true
	a.Send = true
	if r, ok = a.project(th, last); !ok || r.row.CanEdit {
		t.Fatal("exec write")
	}
	th.Source = json.RawMessage(`"cli"`)
	th.Cwd += "/child"
	if _, ok = a.project(th, last); ok {
		t.Fatal("nested project")
	}
	th.Cwd = a.Dir
	th.UpdatedAt -= 90000
	if _, ok = a.project(th, last); ok {
		t.Fatal("old")
	}
	th.UpdatedAt = time.Now().Unix()
	th.Status.Type = "active"
	if r, ok = a.project(th, last); !ok || !r.row.Job || r.row.CanEdit || r.text != "" {
		t.Fatal("active writer")
	}
	a.end = time.Now().Add(-time.Minute)
	if a.handle(event{Op: "read"}).Status != "offline" {
		t.Fatal("expired grant")
	}
}
func TestDisclosure(t *testing.T) {
	if !matches("ABCDEF 01CD", "01cd\n") || matches("ABCDEF 01CD", "yes\n") || matches("ABCDEF 01CD", "") || matches("ABCDEF 01CD", "01cc") {
		t.Fatal("confirmation")
	}
	s := clean("task-1 token=PRIVATE /home/PRIVATE https://PRIVATE ```PRIVATE```", 256)
	if strings.Contains(s, "PRIVATE") || !strings.Contains(s, "task-1") || !utf8.ValidString(cut("进度", 4)) {
		t.Fatal("redaction")
	}
}
