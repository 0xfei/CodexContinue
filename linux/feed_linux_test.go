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

// A synchronous fixture for the private stdio RPC, with no filesystem or account.
type feedFixture struct {
	t               *testing.T
	client          *rpc
	rows            []any
	rejected, calls int
}

func (f *feedFixture) Write(data []byte) (int, error) {
	var q struct {
		ID     json.RawMessage
		Method string
		Params struct{ ThreadID string }
	}
	if json.Unmarshal(data, &q) != nil {
		f.t.Fatal("invalid call")
	}
	p := packet{ID: q.ID}
	var out any
	switch q.Method {
	case "thread/list":
		f.calls++
		if f.rejected > 0 {
			f.rejected--
			p.Error = json.RawMessage(`{"message":"private"}`)
		}
		out = f.rows
	case "thread/turns/list":
		if q.Params.ThreadID == "broken" {
			p.Error = json.RawMessage(`{"message":"private"}`)
		}
		out = []turn{{ID: "turn", Status: "completed", Items: []item{{Type: "agentMessage", Phase: "final_answer", Text: "GOOD"}}}}
	default:
		f.t.Fatal("unexpected write or RPC", q.Method)
	}
	p.Result, _ = json.Marshal(object{"data": out})
	f.client.events <- p
	return len(data), nil
}

func TestReadRecovery(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := &rpc{ctx: ctx, cancel: cancel, events: make(chan packet, 1)}
	fixture := &feedFixture{t: t, client: client, rejected: 2}
	client.send = json.NewEncoder(fixture)
	a := newGrant(options{Dir: "/fixture", Send: true}, client, t.TempDir())
	shell := a.handle(event{Op: "initial"})
	if shell.Status != "ok" || shell.View == nil || shell.View.Mode != "readFailed" || shell.View.Phase != "feed" || shell.View.Revision == "" || shell.View.Until != a.end.UnixMilli() || len(shell.View.Rows) != 0 || fixture.calls != 2 {
		t.Fatal("missing initial readFailed grant")
	}
	read := func() reply { return a.handle(event{Op: "read"}) }
	if r := read(); r.Status != "readFailed" || r.View != nil {
		t.Fatal("null data must not clear feed")
	}
	good := thread{ID: "good", Cwd: a.Dir, Source: json.RawMessage(`"cli"`), UpdatedAt: time.Now().Unix()}
	good.Status.Type = "idle"
	broken := good
	broken.ID = "broken"
	fixture.rows = []any{good}
	fixture.rejected = 1
	before := fixture.calls
	healthy := read().View
	if healthy == nil || len(healthy.Rows) != 1 || healthy.Rows[0].Summary != "GOOD" || !healthy.Rows[0].CanEdit || fixture.calls != before+2 {
		t.Fatal("read retry")
	}
	fixture.rows = []any{broken, nil, object{"id": false}, good}
	mixed := read().View
	if mixed == nil || mixed.Mode != "partial" || len(mixed.Rows) != 1 || !mixed.Rows[0].CanEdit || mixed.Revision == healthy.Revision || read().View.Revision != mixed.Revision {
		t.Fatal("partial or unchanged")
	}
	fixture.rows = []any{good}
	restored := read().View
	if restored.Mode == "partial" || restored.Revision == mixed.Revision {
		t.Fatal("partial recovery")
	}
	fixture.rows = []any{broken}
	if r := read(); r.Status != "readFailed" || r.View != nil || a.refs != nil {
		t.Fatal("bad rows became empty feed")
	}
	old := restored.Rows[0].Revision
	if r := a.handle(event{Op: "result", ID: old}); r.Status != "readFailed" || r.Body != "" {
		t.Fatal("stale result")
	}
	if r := a.handle(event{Op: "submit", ID: "blocked", Kind: "text", Text: "test", Revision: old, Expires: a.end.UnixMilli()}); r.Status != "expired" {
		t.Fatal("stale submission")
	}
	fixture.rows = []any{good}
	recovered := read().View
	if recovered == nil || recovered.Revision == restored.Revision || recovered.Rows[0].Revision == old || recovered.Until != a.end.UnixMilli() {
		t.Fatal("recovery reused stale revision or changed expiry")
	}
	fixture.rows = []any{}
	if r := read(); r.Status != "ok" || r.View == nil || len(r.View.Rows) != 0 {
		t.Fatal("genuine empty feed")
	}
	cancel()
	if read().Status != "offline" {
		t.Fatal("dead transport")
	}
}
