// Package tasks reads only local Codex activity. Never use the title, preview or a
// message as a display fallback: those fields can contain the user's full input.
package tasks

import (
	"bytes"
	"context"
	"continue.local/readout/internal/link"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type row struct {
	ID   string
	Path string
	Name string
}

// Paginated logs can have an additional UUID after the thread ID.
var sessionFile = regexp.MustCompile(`(?:^|-)([a-fA-F0-9-]{36})(?:_[a-fA-F0-9-]{36})?\.jsonl$`)

const query = `SELECT id,rollout_path AS path,CASE WHEN name<>first_user_message AND name<>title THEN substr(name,1,64) ELSE '' END AS name FROM threads WHERE archived=0 AND source IN ('vscode','cli','exec','appServer') ORDER BY updated_at DESC`

// Tracker is owned by the host and used under its snapshot lock. Only keep
// file identity, lifecycle state and one short progress excerpt between polls.
type Tracker struct {
	files map[string]progress
}
type progress struct {
	info    os.FileInfo
	started int64
	active  bool
	update  string
}

func (t *Tracker) List(root string) ([]link.Task, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "/usr/bin/sqlite3", "-safe", "-readonly", "-json", filepath.Join(root, "state_5.sqlite"), query).Output()
	if e != nil {
		return nil, errors.New("Codex 索引暂时不可读")
	}
	var rows []row
	if len(out) > 0 && json.Unmarshal(out, &rows) != nil {
		return nil, errors.New("无法读取任务列表")
	}
	tasks := []link.Task{}
	sessions, e := filepath.EvalSymlinks(filepath.Join(root, "sessions"))
	if e != nil && len(rows) > 0 {
		return nil, errors.New("找不到 Codex 会话目录")
	}
	next := make(map[string]progress)
	for _, r := range rows {
		match := sessionFile.FindStringSubmatch(filepath.Base(r.Path))
		if len(match) != 2 || match[1] != r.ID {
			continue
		}
		path, e := filepath.EvalSymlinks(r.Path)
		if e != nil || !strings.HasPrefix(path, sessions+"/") {
			continue
		}
		state := inspect(path, t.files[path])
		if state.info != nil {
			next[path] = state
		}
		if !state.active {
			continue
		}
		name := strings.TrimSpace(strings.Map(func(c rune) rune {
			if unicode.IsControl(c) {
				return ' '
			}
			return c
		}, r.Name))
		short := r.ID[len(r.ID)-8:]
		if name == "" {
			name = fmt.Sprintf("任务 %s", short)
		}
		// Build 2 displays Name as multiline text. Keep its wire layout.
		detail := state.update
		if detail == "" {
			detail = "正在处理"
		}
		tasks = append(tasks, link.Task{ID: short, Name: name + "\n" + detail, Started: state.started})
	}
	t.files = next
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Started > tasks[j].Started })
	return tasks, nil
}

// On first use, search as far back as the latest lifecycle event. Later
// polls need only the appended bytes of an unchanged, newline-aligned log.
func inspect(path string, prev progress) progress {
	f, err := os.Open(path)
	if err != nil {
		return progress{}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return progress{}
	}
	var lower int64
	result := progress{info: st}
	if prev.info != nil && os.SameFile(st, prev.info) {
		if st.Size() == prev.info.Size() && st.ModTime().Equal(prev.info.ModTime()) {
			return prev
		}
		if st.Size() > prev.info.Size() {
			lower = prev.info.Size()
			result.started, result.active = prev.started, prev.active
		}
	}

	// Read backwards in fixed-size blocks. Keep only the first bytes of
	// each line for filtering. A single tool/image row can be many MiB.
	const block = 256 << 10
	const prefix = 512
	pos, end := st.Size(), st.Size()
	buf := make([]byte, min(int64(block+prefix), pos-lower))
	for pos > lower {
		left := max(lower, pos-block)
		b := buf[:min(st.Size(), pos+prefix)-left]
		if _, err = f.ReadAt(b, left); err != nil {
			return progress{}
		}
		if pos == st.Size() && b[len(b)-1] != '\n' {
			// A writer may still be appending the final record. Do not
			// use this snapshot as a checkpoint for the next read.
			result.info = nil
		}
		for n := int(pos - left); ; {
			split := bytes.LastIndexByte(b[:n], '\n')
			if split < 0 && left > lower {
				break
			}
			start := left + int64(split+1)
			head := b[split+1 : min(int64(split+1+prefix), end-left)]
			event := bytes.Contains(head, []byte(`"event_msg"`))
			marker := event && (bytes.Contains(head, []byte(`"task_`)) || bytes.Contains(head, []byte(`"turn_aborted"`)))
			message := result.update == "" && end-start <= 128<<10 &&
				((event && bytes.Contains(head, []byte(`"agent_message"`))) ||
					(bytes.Contains(head, []byte(`"response_item"`)) && bytes.Contains(head, []byte(`"assistant"`))))
			if marker || message {
				line := head
				if int64(len(head)) < end-start {
					line = make([]byte, end-start)
					if _, err = f.ReadAt(line, start); err != nil {
						return progress{}
					}
				}
				if marker {
					if started, active, found := lifecycle(line); found {
						result.started, result.active = started, active
						if !active {
							result.update = ""
						}
						return result
					}
				}
				if message {
					result.update = commentary(line)
				}
			}
			if split < 0 {
				break
			}
			end = start - 1
			n = split
		}
		pos = left
	}
	// No newer boundary. Carry over the last excerpt only for the same turn.
	if !result.active {
		result.update = ""
	} else if result.update == "" && lower > 0 {
		result.update = prev.update
	}
	return result
}

func lifecycle(line []byte) (started int64, active, found bool) {
	var ev struct {
		Type      string
		Timestamp time.Time
		Payload   struct {
			Type    string
			Started int64 `json:"started_at"`
		}
	}
	if json.Unmarshal(line, &ev) != nil || ev.Type != "event_msg" {
		return 0, false, false
	}
	switch ev.Payload.Type {
	case "task_started":
		ts := ev.Payload.Started
		if ts == 0 && !ev.Timestamp.IsZero() {
			ts = ev.Timestamp.Unix()
		}
		return ts, true, true
	case "task_complete", "task_failed", "turn_aborted", "task_cancelled":
		return 0, false, true
	}
	return 0, false, false
}

// Only assistant progress is eligible. Do not synthesize updates from tool
// output, user prompts, reasoning, previous answers or hidden messages.
func commentary(line []byte) string {
	var record struct {
		Type    string
		Payload struct {
			Type, Role, Phase, Message string
			Content                    []struct{ Type, Text string }
		}
	}
	if json.Unmarshal(line, &record) != nil {
		return ""
	}
	p := record.Payload
	if p.Phase != "commentary" {
		return ""
	}
	var text string
	switch {
	case record.Type == "response_item" && p.Type == "message" && p.Role == "assistant":
		for _, piece := range p.Content {
			if piece.Type == "output_text" && piece.Text != "" {
				text = piece.Text
				break
			}
		}
	case record.Type == "event_msg" && p.Type == "agent_message":
		text = p.Message
	}
	// Do not copy fenced code blocks to the phone.
	text, _, _ = strings.Cut(text, "```")
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 160 {
		text = string(runes[:159]) + "…"
	}
	return text
}
