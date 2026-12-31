package main

import (
	"bufio"
	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/pair"
	"encoding/json"
	"os"
	"strconv"
)

func init() { localControl = controlAccess }

// One inherited, local-only pipe per remembered device. No network op can
// change access. Serialize with commit so a confirmed change fences old offers.
func controlAccess(s *Gate) {
	fd, err := strconv.Atoi(os.Getenv("CT_ACCESS_FD"))
	if err != nil || fd < 3 {
		return
	}
	file := os.NewFile(uintptr(fd), "device-access")
	if file == nil {
		return
	}
	defer file.Close()
	st, e := file.Stat()
	if e != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return
	}
	s.mu.Lock()
	if s.stopped || s.durable == nil || !s.durable.active.Load() {
		s.mu.Unlock()
		return
	}
	s.call(event{Op: "access", Value: strconv.Itoa(s.rights())})
	s.mu.Unlock()
	scan := bufio.NewScanner(file)
	scan.Buffer(make([]byte, 32), 32)
	for scan.Scan() {
		n, err := strconv.Atoi(scan.Text())
		s.mu.Lock()
		if s.stopped {
			s.mu.Unlock()
			return
		}
		value := "failed"
		if err == nil && s.setAccess(n) {
			value = strconv.Itoa(n)
		}
		s.call(event{Op: "access", Value: value})
		s.mu.Unlock()
	}
}
func (s *Gate) setAccess(mask int) bool {
	d := s.durable
	if d == nil || !d.active.Load() || d.db == nil || s.stopped || !validAccess(mask) {
		return false
	}
	next := d.identity
	next.Access = &mask
	data, err := json.Marshal(next)
	if err != nil || d.db.ReplacePayload(d.recordID, data) != nil {
		return false
	}
	prior := s.rights()
	d.identity = next
	if s.next != nil && prior&^mask != 0 {
		s.next.pause(s, false)
	}
	s.slot = desktopSlot{}
	s.offer = g.Offer{}
	s.pending = g.Action{}
	s.pendingOffers = nil
	s.accessEpoch = pair.Random(16)
	return true
}
