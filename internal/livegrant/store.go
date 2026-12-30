// Package livegrant owns a single, user-scoped authorization outside the app.
// The owning process holds a directory lock for its entire lifetime.
package livegrant

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

type Scope struct {
	Project    string
	Dev, Inode uint64
	Send, Exec bool
}

func (s Scope) Name() string {
	if s.Project == "" {
		return "mac-v1"
	}
	name := "linux-v1"
	if s.Send {
		name += "+send"
	}
	if s.Exec {
		name += "+exec"
	}
	return name
}
func (s Scope) Valid() bool {
	if s.Project == "" {
		return runtime.GOOS == "darwin" && s == (Scope{})
	}
	if runtime.GOOS != "linux" || !filepath.IsAbs(s.Project) || s.Project == "/" {
		return false
	}
	path, e := filepath.EvalSymlinks(s.Project)
	if e != nil || path != s.Project {
		return false
	}
	info, e := os.Stat(path)
	if e != nil || !info.IsDir() {
		return false
	}
	st := info.Sys().(*syscall.Stat_t)
	return uint64(st.Dev) == s.Dev && uint64(st.Ino) == s.Inode
}

type Record struct {
	Version int
	ID      string
	Scope   Scope
	Payload []byte
}
type Store struct{ dir *os.File }

var ErrStore = errors.New("authorization storage unavailable")

func private(i os.FileInfo, mode os.FileMode) bool {
	return i.Mode() == mode && int(i.Sys().(*syscall.Stat_t).Uid) == os.Geteuid()
}

// Inspect takes an atomic snapshot for status and startup. Never compete
// with the exclusive lock while a new owner is starting.
func Inspect() (Record, error) {
	s, e := openDir(false)
	if e != nil {
		return Record{}, e
	}
	defer s.Close()
	r, e := s.Info()
	r.Payload = nil
	return r, e
}
func Open() (*Store, error) { return openDir(true) }
func openDir(exclusive bool) (*Store, error) {
	home, e := os.UserHomeDir()
	if e != nil || !filepath.IsAbs(home) {
		return nil, ErrStore
	}
	root := filepath.Join(home, "Library", "Application Support", "local.codetinue.live")
	if runtime.GOOS == "linux" {
		root = os.Getenv("XDG_STATE_HOME")
		if root == "" {
			root = filepath.Join(home, ".local", "state")
		}
		if !filepath.IsAbs(root) {
			return nil, ErrStore
		}
		root = filepath.Join(root, "codetinue")
	}
	if os.MkdirAll(root, 0700) != nil {
		return nil, ErrStore
	}
	fd, e := syscall.Open(root, syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if e != nil {
		return nil, ErrStore
	}
	dir := os.NewFile(uintptr(fd), root)
	i, e := dir.Stat()
	if e != nil || !private(i, os.ModeDir|0700) || exclusive && syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		dir.Close()
		return nil, ErrStore
	}
	return &Store{dir}, nil
}
func (s *Store) Close()       { s.dir.Close() }
func (s *Store) path() string { return filepath.Join(s.dir.Name(), "binding-v1") }

// A revoked record must stay unusable if a subsequent install restores
// just an old binding file. Tombstones contain no key or device identity.
func (s *Store) revoked(id string) string { return filepath.Join(s.dir.Name(), ".revoked-"+id) }
func (s *Store) Info() (Record, error) {
	r, e := s.read()
	if e != nil {
		return Record{}, e
	}
	if _, e = os.Lstat(s.revoked(r.ID)); !os.IsNotExist(e) {
		return Record{}, ErrStore
	}
	return r, nil
}
func (s *Store) read() (Record, error) {
	var r Record
	f, e := os.OpenFile(s.path(), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return r, e
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !private(i, 0600) || i.Size() > 16384 || i.Sys().(*syscall.Stat_t).Nlink != 1 {
		return r, ErrStore
	}
	data, e := io.ReadAll(io.LimitReader(f, 16385))
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if e != nil || dec.Decode(&r) != nil || dec.Decode(new(any)) != io.EOF || r.Version != 1 || len(r.ID) != 32 {
		return Record{}, ErrStore
	}
	if _, e := hex.DecodeString(r.ID); e != nil {
		return Record{}, ErrStore
	}
	return r, nil
}
func (s *Store) Load() (Record, error) {
	r, e := s.Info()
	if e != nil {
		return Record{}, e
	}
	if !r.Scope.Valid() {
		return Record{}, ErrStore
	}
	payload, e := unseal(r.ID, r.Payload)
	if e != nil || len(payload) == 0 {
		return Record{}, ErrStore
	}
	r.Payload = payload
	return r, nil
}
func (s *Store) Create(scope Scope, payload []byte) (Record, error) {
	var r Record
	if _, e := s.Info(); !os.IsNotExist(e) || !scope.Valid() || len(payload) == 0 {
		return r, ErrStore
	}
	var id [16]byte
	rand.Read(id[:])
	r = Record{Version: 1, ID: hex.EncodeToString(id[:]), Scope: scope}
	f, e := os.CreateTemp(s.dir.Name(), ".saving-")
	if e != nil {
		return r, ErrStore
	}
	defer os.Remove(f.Name())
	defer f.Close()
	r.Payload, e = seal(r.ID, payload)
	if e != nil {
		return Record{}, ErrStore
	}
	if json.NewEncoder(f).Encode(r) != nil || f.Sync() != nil || f.Close() != nil || os.Rename(f.Name(), s.path()) != nil {
		erase(r.ID)
		return Record{}, ErrStore
	}
	if s.dir.Sync() != nil {
		return Record{}, ErrStore
	}
	return r, nil
}
func (s *Store) Revoke() error {
	r, e := s.read()
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return ErrStore
	}
	// Fail closed across crashes and prevent an old record being re-imported.
	marker, e := os.OpenFile(s.revoked(r.ID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil && !os.IsExist(e) {
		return ErrStore
	}
	if e == nil && marker.Close() != nil {
		return ErrStore
	}
	if s.dir.Sync() != nil {
		return ErrStore
	}
	// Destroy the keychain item before removing its non-secret installation marker.
	if erase(r.ID) != nil || os.Remove(s.path()) != nil || s.dir.Sync() != nil {
		return ErrStore
	}
	return nil
}
