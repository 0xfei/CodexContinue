package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"continue.local/readout/internal/pair"
	"github.com/coder/websocket"
	"golang.org/x/sys/unix"
)

// Only an already running, same-user App Server. Never start a daemon, resume
// a thread, subscribe to approvals or fall back to a separate writer.
func init() { attachDesktop = findDesktop }

type desktopRPC struct {
	conn  *websocket.Conn
	pid   int
	inode uint64
	seq   int
}

func (d *desktopRPC) close() { _ = d.conn.CloseNow() }

// Codex on macOS can shorten long socket paths through a per-user
// private directory. Only accept the single observed layout, never an
// arbitrary symlink or a chain. Dial the checked target, not the link.
func userEntry(path string) os.FileInfo {
	f, err := os.Lstat(path)
	if err != nil || f.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil
	}
	return f
}

func desktopEndpoint() (string, uint64) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", 0
	}
	dir := filepath.Join(home, ".codex", "app-server-control")
	for _, path := range []string{filepath.Dir(dir), dir} {
		f := userEntry(path)
		if f == nil || !f.IsDir() || f.Mode().Perm()&0022 != 0 {
			return "", 0
		}
	}
	path := filepath.Join(dir, "app-server-control.sock")
	f := userEntry(path)
	if f != nil && f.Mode()&os.ModeSymlink != 0 {
		path, err = os.Readlink(path)
		base := "/private/tmp/codex-daemon-" + strconv.Itoa(os.Geteuid())
		name := filepath.Base(path)
		if err != nil || path != filepath.Join(base, name) || len(name) != 64 {
			return "", 0
		}
		if _, err = hex.DecodeString(name); err != nil {
			return "", 0
		}
		parent := userEntry(base)
		if parent == nil || !parent.IsDir() || parent.Mode().Perm() != 0700 {
			return "", 0
		}
		f = userEntry(path)
	}
	if f == nil || f.Mode()&os.ModeSocket == 0 || f.Mode().Perm()&0077 != 0 {
		return "", 0
	}
	return path, f.Sys().(*syscall.Stat_t).Ino
}

func dialDesktop(ctx context.Context) *desktopRPC {
	endpoint, inode := desktopEndpoint()
	if endpoint == "" {
		return nil
	}
	d := &desktopRPC{inode: inode}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, "unix", endpoint)
		if err != nil {
			return nil, err
		}
		raw, err := c.(*net.UnixConn).SyscallConn()
		if err == nil {
			err = raw.Control(func(fd uintptr) {
				peer, e := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
				if e == nil && peer.Uid == uint32(os.Geteuid()) {
					d.pid, _ = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
				}
			})
		}
		if err != nil || d.pid <= 0 {
			c.Close()
			return nil, os.ErrPermission
		}
		return c, nil
	}}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var err error
	d.conn, _, err = websocket.Dial(ctx, "ws://localhost/rpc", &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return nil
	}
	d.conn.SetReadLimit(512 << 10)
	var init json.RawMessage
	if !d.call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "codetinue", "version": "1"}, "capabilities": map[string]bool{"experimentalApi": true}}, &init) ||
		d.conn.Write(ctx, websocket.MessageText, []byte(`{"method":"initialized","params":{}}`)) != nil {
		d.close()
		return nil
	}
	return d
}

// No replay. A connection failure after dispatch leaves the receipt unverified.
func (d *desktopRPC) call(ctx context.Context, method string, params, out any) bool {
	d.seq++
	data, err := json.Marshal(map[string]any{"id": d.seq, "method": method, "params": params})
	if err != nil || ctx.Err() != nil || d.conn.Write(ctx, websocket.MessageText, data) != nil {
		return false
	}
	for i := 0; i < 16; i++ {
		kind, b, err := d.conn.Read(ctx)
		var msg struct {
			ID            *int
			Method        string
			Result, Error json.RawMessage
		}
		if err != nil || kind != websocket.MessageText || json.Unmarshal(b, &msg) != nil {
			return false
		}
		if msg.ID == nil && msg.Method != "" {
			continue
		}
		return msg.ID != nil && *msg.ID == d.seq && msg.Method == "" && len(msg.Error) == 0 && json.Unmarshal(msg.Result, out) == nil
	}
	return false
}

func (d *desktopRPC) active(ctx context.Context, t desktopTarget) bool {
	var read struct {
		Thread struct {
			ID, Path, Cwd        string
			CanAcceptDirectInput bool
			Status               struct {
				Type        string
				ActiveFlags []string
			}
		}
	}
	if !d.call(ctx, "thread/read", map[string]any{"threadId": t.Thread, "includeTurns": false}, &read) {
		return false
	}
	h := read.Thread
	if h.ID != t.Thread || h.Path != t.Path || h.Cwd != t.Cwd || !h.CanAcceptDirectInput ||
		h.Status.Type != "active" || h.Status.ActiveFlags == nil || len(h.Status.ActiveFlags) != 0 {
		return false
	}
	var turns struct{ Data []struct{ ID, Status string } }
	return d.call(ctx, "thread/turns/list", map[string]any{"threadId": t.Thread, "limit": 1, "sortDirection": "desc", "itemsView": "notLoaded"}, &turns) &&
		len(turns.Data) == 1 && turns.Data[0].ID == t.Turn && turns.Data[0].Status == "inProgress"
}

func blockJob(reply ownerReply, t desktopTarget, reason string) {
	for i, r := range reply.View.Rows {
		if r.Job && r.Revision == t.Revision && !r.CanEdit && r.Blocked == "" {
			reply.View.Rows[i].Blocked = reason
		}
	}
}

func findDesktop(s *Gate, reply ownerReply) desktopConnection {
	v := reply.View
	if len(reply.Live) == 0 || v.Current != nil || v.Phase != "feed" || v.Mode == "partial" || v.Mode == "readFailed" {
		return nil
	}
	eligible := make([]desktopTarget, 0, len(reply.Live))
	for _, t := range reply.Live {
		if (t.Sandbox != "read-only" && t.Sandbox != "workspace-write") || (t.Reviewer != "auto_review" && t.Reviewer != "user") {
			continue
		}
		reason := ""
		if s.rights()&accessDesktop == 0 {
			reason = "desktopAccessRequired"
		} else if t.Reviewer == "auto_review" && s.rights()&accessAuto == 0 {
			reason = "autoReviewRequired"
		}
		if reason == "" {
			eligible = append(eligible, t)
			continue
		}
		blockJob(reply, t, reason)
	}
	if len(eligible) == 0 {
		return nil
	}
	reply.Live = eligible
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()
	d := dialDesktop(ctx)
	if d == nil {
		for _, t := range eligible {
			blockJob(reply, t, "ownerUnavailable")
		}
		return nil
	}
	var loaded struct{ Data []string }
	if !d.call(ctx, "thread/loaded/list", map[string]any{}, &loaded) {
		d.close()
		return nil
	}
	// Keep one Current stable across progress updates and changes in index order.
	for i, t := range reply.Live {
		if t == s.slot.target {
			reply.Live[0], reply.Live[i] = t, reply.Live[0]
			break
		}
	}
	for _, t := range reply.Live {
		present := false
		for _, id := range loaded.Data {
			if id == t.Thread {
				present = true
				break
			}
		}
		if !present {
			blockJob(reply, t, "ownerUnavailable")
			continue
		}
		if t.Turn == "" || t.Revision == "" || !d.active(ctx, t) {
			continue
		}
		for i, r := range v.Rows {
			if r.Revision != t.Revision || !r.Job || r.Blocked != "" {
				continue
			}
			if s.slot.target != t || s.slot.inode != d.inode || s.slot.pid != d.pid {
				s.slot = desktopSlot{target: t, inode: d.inode, pid: d.pid, threadRef: pair.Random(16), actionRef: pair.Random(16)}
			}
			r.CanEdit, r.ThreadRef, r.TurnRef, r.ActionRef = true, s.slot.threadRef, r.Revision, s.slot.actionRef
			v.Current, v.Phase, v.Detail = &r, "running", r.Summary
			v.Rows = append(v.Rows[:i], v.Rows[i+1:]...)
			sum := sha256.Sum256([]byte(v.Revision + ":" + r.ActionRef))
			v.Revision = hex.EncodeToString(sum[:])
			return d
		}
	}
	d.close()
	return nil
}

func (d *desktopRPC) submit(s *Gate, ev event) string {
	slot := s.slot
	s.slot = desktopSlot{}
	t := slot.target
	if slot.actionRef != ev.ActionRef || t.Revision != ev.Revision || ev.Expires <= time.Now().UnixMilli() {
		return "expired"
	}
	reservation := event{Op: "reserveSteer", ID: ev.ID, Selected: &t, ActionRef: ev.ActionRef, Expires: ev.Expires}
	if s.call(reservation).Status != "reserved" {
		return "expired"
	}
	input := []map[string]string{}
	if ev.Text != "" {
		input = append(input, map[string]string{"type": "text", "text": ev.Text})
	}
	if len(ev.Photo) > 0 {
		input = append(input, map[string]string{"type": "image", "url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(ev.Photo)})
	}
	deadline := time.Now().Add(3 * time.Second)
	if exp := time.UnixMilli(ev.Expires); exp.Before(deadline) {
		deadline = exp
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	result := "failed"
	if d.active(ctx, t) && time.Now().Before(deadline) {
		var ack struct{ TurnID string }
		if !d.call(ctx, "turn/steer", map[string]any{"threadId": t.Thread, "expectedTurnId": t.Turn, "input": input}, &ack) || ack.TurnID != t.Turn {
			return "unverified"
		}
		result = "accepted"
	}
	return s.call(event{Op: "steerReceipt", ID: ev.ID, ActionRef: ev.ActionRef, Value: result}).Status
}
