//go:build queuev5 && (localtest || cgo)

package livegrant

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// Only encrypted data ever reaches these files. The exclusive binding lock
// serializes writers. Publish a new file before committing its key in the grant.
const maxQueue = 20 << 20

func (s *Store) queuePath(id string) string { return filepath.Join(s.dir.Name(), ".next-turn-"+id) }
func (s *Store) QueueWrite(id string, sealed []byte) error {
	if r, e := s.Info(); e != nil || r.ID != id || len(sealed) == 0 || len(sealed) > maxQueue {
		return ErrStore
	}
	f, e := os.CreateTemp(s.dir.Name(), ".saving-queue-")
	if e != nil {
		return ErrStore
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(sealed); e != nil || f.Sync() != nil || f.Close() != nil ||
		os.Rename(f.Name(), s.queuePath(id)) != nil || s.dir.Sync() != nil {
		return ErrStore
	}
	return nil
}
func (s *Store) QueueRead(id string) ([]byte, error) {
	if r, e := s.Info(); e != nil || r.ID != id {
		return nil, ErrStore
	}
	f, e := os.OpenFile(s.queuePath(id), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, ErrStore
	}
	defer f.Close()
	i, e := f.Stat()
	if e != nil || !private(i, 0600) || i.Size() > maxQueue || i.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, ErrStore
	}
	b, e := io.ReadAll(io.LimitReader(f, maxQueue+1))
	if e != nil || len(b) > maxQueue {
		return nil, ErrStore
	}
	return b, nil
}
func (s *Store) QueueRemove(id string) error {
	if r, e := s.Info(); e != nil || r.ID != id {
		return ErrStore
	}
	if e := os.Remove(s.queuePath(id)); e != nil && !os.IsNotExist(e) {
		return ErrStore
	}
	return s.dir.Sync()
}
