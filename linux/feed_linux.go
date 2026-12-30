package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	g "continue.local/readout/internal/guidance"
)

// Only the subset of the owner-to-gate JSON that Linux may publish.
// Keeping Tailcat in the separate gate avoids linking the network stack twice.
type row struct {
	g.Target
	ActionRef                                                     string `json:"actionRef"`
	History, Title, Project, Summary, Detail, Suggestion, Blocked string
	Ended, Updated                                                int64
	CanEdit, Job                                                  bool
}
type view struct {
	g.Target
	Rows                []row
	Current             *row
	Mode, Phase, Detail string
	Until               int64
}
type options struct {
	Dir        string
	Send, Exec bool
}
type thread struct {
	ID, Cwd, Name string
	Source        json.RawMessage
	UpdatedAt     int64
	Status        struct{ Type string }
}
type item struct{ Type, Phase, Text string }
type turn struct {
	ID, Status             string
	StartedAt, CompletedAt int64
	Items                  []item
}
type entry struct {
	Time   int64
	Text   string
	Images []string
}
type ref struct {
	thread, turn, source string
	row                  row
	text                 string
	history              []entry
}
type grant struct {
	options
	rpc                  *rpc
	secret, dir          string
	end                  time.Time
	refs                 map[string]ref
	readEpoch            uint64
	receipts, consumed   map[string]string
	pending, tid, turnID string
	progress             []entry
	last                 string
}

func newGrant(opts options, client *rpc, dir string) *grant {
	a := &grant{options: opts, rpc: client, secret: rand.Text(), dir: dir, end: time.Now().Add(30 * time.Minute), receipts: map[string]string{}, consumed: map[string]string{}}
	client.notify = a.notification
	return a
}
func (a *grant) key(items ...any) string {
	b, _ := json.Marshal(items)
	h := sha256.New()
	h.Write([]byte(a.secret))
	h.Write(b)
	return fmt.Sprintf("%x", h.Sum(nil)[:16])
}

var sensitive = regexp.MustCompile("(?i)(?:https?://|/home/|/root/|/tmp/|/Users/|\\bsk-|ghp_|github_pat_|bearer[ ]+|(?:password|token|api_key)[ ]*[:=][ ]*)[^\\s]+")
var code = regexp.MustCompile("(?s)\x60\x60\x60.*?(?:\x60\x60\x60|\\z)")

func clean(s string, n int) string {
	s = code.ReplaceAllString(s, "〔代码〕")
	s = sensitive.ReplaceAllString(s, "〔已隐藏〕")
	s = strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, s)
	return cut(strings.TrimSpace(s), n)
}
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
func suggestion(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"下一步：", "建议：", "Next step:", "Next steps:"} {
			if strings.HasPrefix(line, prefix) {
				v := strings.TrimSpace(strings.TrimPrefix(line, prefix))
				if len(v) <= 600 && !strings.Contains(v, "〔") {
					return v
				}
			}
		}
	}
	return ""
}
func (a *grant) source(t thread) string {
	if t.Cwd != a.Dir || t.ID == "" {
		return ""
	}
	var kind string
	if json.Unmarshal(t.Source, &kind) != nil {
		return ""
	}
	switch kind {
	case "cli", "vscode", "appServer":
		return kind
	case "exec":
		if a.Exec {
			return kind
		}
	}
	return ""
}
func (a *grant) latest(id string) (turn, error) {
	var page struct{ Data []turn }
	e := a.rpc.call("thread/turns/list", object{"threadId": id, "limit": 1, "sortDirection": "desc"}, &page)
	if e == nil && page.Data != nil && len(page.Data) == 0 {
		return turn{}, nil
	}
	if e != nil || len(page.Data) != 1 || page.Data[0].ID == "" {
		return turn{}, errRPC
	}
	return page.Data[0], nil
}
func (a *grant) project(t thread, last turn) (ref, bool) {
	src := a.source(t)
	if src == "" || last.ID == "" || t.UpdatedAt < time.Now().Add(-24*time.Hour).Unix() {
		return ref{}, false
	}
	active := last.Status == "inProgress" || t.Status.Type == "active"
	if !active && last.Status != "completed" {
		return ref{}, false
	}
	if active && last.Status != "inProgress" {
		last.Items = nil
	}
	title := clean(t.Name, 120)
	if title == "" {
		title = "Codex · " + src + " " + a.key("label", t.ID)[:5]
	}
	r := row{Title: title, Project: clean(filepath.Base(a.Dir), 100), Ended: t.UpdatedAt * 1000, Job: active}
	r.ThreadRef = a.key("thread", t.ID)
	r.TurnRef = a.key("turn", t.ID, last.ID)
	var text string
	var lines []entry
	for _, v := range last.Items {
		if v.Type != "agentMessage" {
			continue
		}
		if active && v.Phase == "commentary" {
			if s := clean(v.Text, 1200); s != "" {
				lines = append(lines, entry{t.UpdatedAt * 1000, s, []string{}})
			}
		} else if !active && (v.Phase == "final_answer" || v.Phase == "") {
			text = clean(v.Text, 128<<10)
		}
	}
	if active {
		r.Revision = a.key("job", r.TurnRef)
		if t.ID == a.tid && last.ID == a.turnID && len(a.progress) > len(lines) {
			lines = append([]entry(nil), a.progress...)
		}
		if len(lines) > 40 {
			lines = lines[len(lines)-40:]
		}
		for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
			lines[i], lines[j] = lines[j], lines[i]
		}
		if len(lines) > 0 {
			r.Summary = cut(lines[0].Text, 360)
			r.History = a.key("history", r.TurnRef, lines)
			r.Updated = lines[0].Time
		}
		if last.StartedAt > 0 {
			r.Ended = last.StartedAt * 1000
		}
	} else {
		if last.CompletedAt > 0 {
			r.Ended = last.CompletedAt * 1000
		}
		if r.Ended < time.Now().Add(-24*time.Hour).UnixMilli() {
			return ref{}, false
		}
		r.Revision = a.key("result", a.readEpoch, r.TurnRef, text)
		r.ActionRef = a.key("action", r.Revision)
		r.Summary = cut(text, 300)
		r.Detail = cut(text[len(r.Summary):], 2600)
		if text == "" {
			r.Summary = "已完成"
		}
		r.CanEdit = a.Send && src != "exec" && text != "" && a.consumed[r.TurnRef] == "" && a.pending == "" && (t.Status.Type == "idle" || t.Status.Type == "notLoaded")
		if r.CanEdit {
			r.Suggestion = suggestion(text)
		} else {
			r.Blocked = "仅查看"
		}
	}
	return ref{t.ID, last.ID, src, r, text, lines}, true
}
func (a *grant) snapshot() (*view, error) {
	v, err := a.readFeed()
	if err != nil {
		// A later read of exactly the same content must still refresh the phone.
		// Invalidate old result/action references. Receipts remain queryable.
		if a.refs != nil {
			a.readEpoch++
		}
		a.refs = nil
	}
	return v, err
}

func (a *grant) readFeed() (*view, error) {
	a.rpc.drain()
	kinds := []string{"cli", "vscode", "appServer"}
	if a.Exec {
		kinds = append(kinds, "exec")
	}
	var data struct{ Data []json.RawMessage }
	params := object{"sourceKinds": kinds, "cwd": a.Dir, "limit": 32, "archived": false, "sortKey": "updated_at"}
	// Only retry a rejected read, never a resume, submission or closed transport.
	err := a.rpc.call("thread/list", params, &data)
	if err == errRPC && a.rpc.ctx.Err() == nil {
		select {
		case <-a.rpc.ctx.Done():
			return nil, a.rpc.ctx.Err()
		case <-time.After(80 * time.Millisecond):
		}
		err = a.rpc.call("thread/list", params, &data)
	}
	if err != nil || data.Data == nil {
		return nil, errRPC
	}
	refs := make(map[string]ref)
	rows := make([]row, 0, 16)
	unreadable := false
	for _, raw := range data.Data {
		var t thread
		if json.Unmarshal(raw, &t) != nil || t.ID == "" || t.Cwd == "" || t.UpdatedAt <= 0 || strings.ContainsRune(t.Cwd, 0) || strings.ContainsRune(t.ID, 0) || len(t.Source) == 0 || string(t.Source) == "null" {
			unreadable = true
			continue
		}
		if a.source(t) == "" || t.UpdatedAt < time.Now().Add(-24*time.Hour).Unix() {
			continue
		}
		last, e := a.latest(t.ID)
		if e != nil {
			unreadable = true
			continue
		}
		info, ok := a.project(t, last)
		if !ok {
			continue
		}
		refs[info.row.Revision] = info
		rows = append(rows, info.row)
		if len(rows) >= 16 {
			break
		}
	}
	if unreadable && len(rows) == 0 {
		return nil, errRPC
	}
	a.refs = refs
	v := &view{Rows: rows, Phase: "feed", Until: a.end.UnixMilli(), Mode: a.last}
	if unreadable {
		v.Mode = "partial"
	}
	if a.pending != "" {
		v.Phase = "running"
		v.Detail = "正在继续工作"
		for i, r := range rows {
			if r.ThreadRef == a.key("thread", a.tid) {
				if r.Job {
					v.Current = &r
				}
				v.Rows = append(rows[:i:i], rows[i+1:]...)
				break
			}
		}
	}
	v.Revision = a.key("feed", a.readEpoch, v)
	return v, nil
}
func (a *grant) notification(p packet) {
	if a.pending == "" {
		return
	}
	var msg struct {
		ThreadID, TurnID string
		Turn             turn
		Item             item
	}
	if json.Unmarshal(p.Params, &msg) != nil || msg.ThreadID != a.tid {
		return
	}
	switch p.Method {
	case "item/completed":
		if msg.TurnID == a.turnID && msg.Item.Type == "agentMessage" && msg.Item.Phase == "commentary" {
			a.progress = append(a.progress, entry{time.Now().UnixMilli(), clean(msg.Item.Text, 1200), []string{}})
			if len(a.progress) > 40 {
				a.progress = a.progress[1:]
			}
		}
	case "turn/completed":
		if msg.Turn.ID != a.turnID {
			return
		}
		state := "failed"
		a.last = "本轮未完成，请回服务器核对"
		if msg.Turn.Status == "completed" {
			state = "completed"
			a.last = "原会话已完成"
		}
		a.receipts[a.pending] = state
		a.pending = ""
		a.progress = nil
	}
}

type event struct {
	Op, Value, ID, Revision, Text string
	Kind                          g.Kind
	Expires                       int64
}
type reply struct {
	Status, Body string
	View         *view
}

func (a *grant) submit(q event) string {
	info, ok := a.refs[q.Revision]
	if !ok || !a.Send || a.pending != "" || !info.row.CanEdit || info.source == "exec" || q.ID == "" || q.Text == "" || len(q.Text) > 4096 || q.Expires <= time.Now().UnixMilli() {
		return "expired"
	}
	if q.Kind != g.Text && (q.Kind != g.Continue || q.Text != info.row.Suggestion) {
		return "denied"
	}
	if a.receipts[q.ID] != "" || a.consumed[info.row.TurnRef] != "" {
		return "expired"
	}
	var resumed struct {
		Thread              thread
		Cwd, ApprovalPolicy string
		Sandbox             struct {
			Type          string
			NetworkAccess *bool
		}
	}
	if a.rpc.call("thread/resume", object{"threadId": info.thread, "excludeTurns": true, "sandbox": "read-only", "approvalPolicy": "on-request"}, &resumed) != nil {
		return "failed"
	}
	t := resumed.Thread
	if t.ID != info.thread || a.source(t) != info.source || resumed.Cwd != a.Dir || t.Status.Type != "idle" || resumed.ApprovalPolicy != "on-request" || resumed.Sandbox.Type != "readOnly" || resumed.Sandbox.NetworkAccess == nil || *resumed.Sandbox.NetworkAccess {
		return "denied"
	}
	last, e := a.latest(info.thread)
	now, valid := a.project(t, last)
	if e != nil || !valid || !now.row.CanEdit || last.ID != info.turn || now.row.Revision != q.Revision {
		return "expired"
	}
	// Persist consumption before sending. This grant cannot survive a restart.
	path := filepath.Join(a.dir, "used-"+info.row.TurnRef)
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "expired"
	}
	_, e = f.WriteString(a.key("command", q.ID))
	e2 := f.Sync()
	e3 := f.Close()
	if e != nil || e2 != nil || e3 != nil {
		return "failed"
	}
	a.consumed[info.row.TurnRef] = q.ID
	a.receipts[q.ID] = "unverified"
	if time.Now().UnixMilli() >= q.Expires || time.Now().After(a.end) || a.rpc.ctx.Err() != nil {
		a.receipts[q.ID] = "expired"
		return "expired"
	}
	var result struct{ Turn turn }
	if a.rpc.call("turn/start", object{"threadId": t.ID, "input": []object{{"type": "text", "text": q.Text}}}, &result) != nil || result.Turn.ID == "" || result.Turn.ID == info.turn {
		return "unverified"
	}
	a.pending = q.ID
	a.tid = t.ID
	a.turnID = result.Turn.ID
	a.receipts[q.ID] = "started"
	a.last = "已提交到原会话"
	return "started"
}
func (a *grant) readFailure(initial bool) reply {
	if a.rpc.ctx.Err() != nil || !time.Now().Before(a.end) {
		return reply{Status: "offline"}
	}
	if initial {
		return reply{Status: "ok", View: &view{
			Target: g.Target{Revision: a.key("unavailable", a.readEpoch)},
			Mode:   "readFailed", Phase: "feed", Rows: []row{}, Until: a.end.UnixMilli(),
		}}
	}
	return reply{Status: "readFailed"}
}

func (a *grant) handle(q event) reply {
	if time.Now().After(a.end) || a.rpc.ctx.Err() != nil {
		return reply{Status: "offline"}
	}
	a.rpc.drain()
	switch q.Op {
	case "initial", "read":
		v, e := a.snapshot()
		if e != nil {
			return a.readFailure(q.Op == "initial")
		}
		return reply{Status: "ok", View: v}
	case "result", "history":
		if _, e := a.snapshot(); e != nil {
			return a.readFailure(false)
		}
		if q.Op == "result" {
			if r, ok := a.refs[q.ID]; ok && !r.row.Job && r.text != "" {
				return reply{Status: "ok", Body: r.text}
			}
			break
		}
		key, offset, ok := strings.Cut(q.ID, ":")
		start, e := strconv.Atoi(offset)
		if !ok || e != nil || start < 0 || len(key) != 32 {
			break
		}
		for _, r := range a.refs {
			if r.row.History == key && start < len(r.history) {
				end := min(start+5, len(r.history))
				b, _ := json.Marshal(object{"Entries": r.history[start:end], "More": end < len(r.history)})
				return reply{Status: "ok", Body: string(b)}
			}
		}
	case "submit":
		return reply{Status: a.submit(q)}
	case "receipt":
		if v := a.receipts[q.ID]; v != "" {
			return reply{Status: v}
		}
		return reply{Status: "unverified"}
	}
	return reply{Status: "expired"}
}
