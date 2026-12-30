//go:build localtest

package livegrant

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestPrivateBinding(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", home)
	var scope Scope
	if runtime.GOOS == "linux" {
		path := filepath.Join(home, "project")
		if e := os.Mkdir(path, 0700); e != nil {
			t.Fatal(e)
		}
		fi, _ := os.Stat(path)
		st := fi.Sys().(*syscall.Stat_t)
		scope = Scope{Project: path, Dev: uint64(st.Dev), Inode: uint64(st.Ino), Send: true}
	}
	db, e := Open()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if other, e := Open(); e == nil {
		other.Close()
		t.Fatal("second owner")
	}
	if _, e := db.Create(scope, []byte("fixture")); e != nil {
		t.Fatal(e)
	}
	if r, e := Inspect(); e != nil || r.ID == "" || r.Payload != nil {
		t.Fatal("nonblocking status during ownership")
	}
	if _, e = db.Create(scope, []byte("replacement")); e == nil {
		t.Fatal("silent replacement")
	}
	if r, e := db.Load(); e != nil || string(r.Payload) != "fixture" {
		t.Fatal("load")
	}
	if os.Chmod(db.path(), 0644) != nil {
		t.Fatal("chmod")
	}
	if _, e = db.Load(); e == nil {
		t.Fatal("permissive record")
	}
	if os.Chmod(db.path(), 0600) != nil {
		t.Fatal("chmod")
	}
	old, e := os.ReadFile(db.path())
	if e != nil {
		t.Fatal(e)
	}
	if scope.Project != "" {
		if os.Rename(scope.Project, scope.Project+"-old") != nil || os.Mkdir(scope.Project, 0700) != nil {
			t.Fatal("replace directory")
		}
		if _, e = db.Load(); e == nil {
			t.Fatal("replaced project")
		}
	}
	if db.Revoke() != nil {
		t.Fatal("revoke")
	}
	if os.WriteFile(db.path(), old, 0600) != nil {
		t.Fatal("restore test file")
	}
	if _, e = db.Load(); e == nil {
		t.Fatal("old grant reactivated")
	}
	if db.Revoke() != nil {
		t.Fatal("retry revoke")
	}
	if os.Symlink(filepath.Join(home, "absent"), db.path()) != nil {
		t.Fatal("symlink fixture")
	}
	if _, e = db.Info(); e == nil || os.IsNotExist(e) {
		t.Fatal("followed symlink")
	}
}
