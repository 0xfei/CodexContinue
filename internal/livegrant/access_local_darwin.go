//go:build localtest

package livegrant

import (
	"encoding/json"
	"os"
)

func (s *Store) replace(r Record, b []byte) error {
	r.Payload = b
	f, err := os.CreateTemp(s.dir.Name(), ".fixture-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if json.NewEncoder(f).Encode(r) != nil || f.Sync() != nil || f.Close() != nil || os.Rename(f.Name(), s.path()) != nil {
		return ErrStore
	}
	return s.dir.Sync()
}
