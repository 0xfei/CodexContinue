package tasks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunning(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rollout")
	start := `{"type":"event_msg","payload":{"type":"task_started","started_at":123}}` + "\n"
	for _, test := range []struct {
		log  string
		want bool
	}{
		{start, true}, {start + strings.Repeat("x", 90000) + "\n", true}, {start + `{"type":"event_msg","payload":{"type":"turn_aborted"}}`, false}, {start + `{"type":"event_msg","payload":{"type":"task_complete"}}`, false}, {"", false},
	} {
		if err := os.WriteFile(p, []byte(test.log), 0600); err != nil {
			t.Fatal(err)
		}
		if ok := inspect(p, progress{}).active; ok != test.want {
			t.Fatal(test.want)
		}
	}
	os.WriteFile(p, []byte(start), 0600)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(p, old, old)
	if ok := inspect(p, progress{}).active; !ok {
		t.Fatal("quiet but unfinished task")
	}
}
func TestNoPromptFallback(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "sessions"), 0700)
	id := "12345678-1234-1234-1234-123456789abc"
	p := filepath.Join(dir, "sessions", id+".jsonl")
	os.WriteFile(p, []byte(`{"type":"event_msg","payload":{"type":"task_started","started_at":123}}`), 0600)
	q := fmt.Sprintf("CREATE TABLE threads(id,rollout_path,name,title,first_user_message,source,updated_at,archived); INSERT INTO threads VALUES('%s','%s','PRIVATE','PRIVATE','PRIVATE','vscode',1,0)", id, p)
	if e := exec.Command("/usr/bin/sqlite3", filepath.Join(dir, "state_5.sqlite"), q).Run(); e != nil {
		t.Fatal(e)
	}
	a, e := new(Tracker).List(dir)
	if e != nil || len(a) != 1 || a[0].Name != "任务 56789abc\n正在处理" {
		t.Fatal(a, e)
	}
}

func TestLongPaginatedSessionAndProgress(t *testing.T) {
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions")
	if err := os.Mkdir(sessions, 0700); err != nil {
		t.Fatal(err)
	}
	id := "12345678-1234-1234-1234-123456789abc"
	p := filepath.Join(sessions, "rollout-2026-01-01T00-00-00-"+id+"_abcdef12-3333-4444-5555-abcdef123456.jsonl")
	stmt := fmt.Sprintf(`CREATE TABLE threads(id,rollout_path,name,title,first_user_message,source,updated_at,archived);
 INSERT INTO threads VALUES('%s','%s','测试会话','PRIVATE','PRIVATE','vscode',1,0);
 WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<101)
 INSERT INTO threads SELECT printf('%%036d',n),'invalid','inactive','','','vscode',n+1,0 FROM seq;`, id, p)
	if err := exec.Command("/usr/bin/sqlite3", filepath.Join(dir, "state_5.sqlite"), stmt).Run(); err != nil {
		t.Fatal(err)
	}
	appendText := func(s string) {
		t.Helper()
		f, e := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if _, e = f.WriteString(s); e != nil {
			t.Fatal(e)
		}
	}
	var tracker Tracker
	check := func(want string) {
		t.Helper()
		rows, e := tracker.List(dir)
		if e != nil {
			t.Fatal(e)
		}
		if want == "" && len(rows) == 0 {
			return
		}
		if len(rows) != 1 || rows[0].Name != "测试会话\n"+want {
			t.Fatalf("want %q got %#v", want, rows)
		}
	}
	start := `{"type":"event_msg","payload":{"type":"task_started","started_at":123}}` + "\n"
	comment := func(text string) string {
		return `{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"` + text + `"}]}}` + "\n"
	}
	appendText(start + comment("第一条") + comment("最新进展"))
	appendText(strings.Repeat("x", 10<<20) + "\n")
	check("最新进展")
	check("最新进展")
	appendText(`{"type":"response_item","payload":{"type":"message","role":"user","phase":"commentary","content":[{"type":"output_text","text":"PRIVATE"}]}}` + "\n")
	check("最新进展")
	appendText(comment("新记录"))
	check("新记录")
	appendText(`{"type":"event_msg","payload":{"type":"task_complete"}}` + "\n" + start)
	check("正在处理")
	appendText(`{"type":"event_msg","payload":{"type":"turn_aborted"}}` + "\n")
	check("")
	appendText(start + comment("重新开始"))
	check("重新开始")
	if err := os.WriteFile(p, []byte(start), 0600); err != nil {
		t.Fatal(err)
	}
	check("正在处理")
}
