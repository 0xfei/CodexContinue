//go:build queuev5 && (localtest || cgo)

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"time"

	store "continue.local/readout/internal/livegrant"
	w "continue.local/readout/pilot/live/wire"
)

// The checkpoint contains only undelivered payloads. Started/ambiguous IDs
// survive as receipt-only records without recoverable text or pictures.
type savedTurn struct {
	Offer  w.Queue
	Photo  []byte
	Photos [][]byte
	Until  int64
	Access int
}
type outbox struct {
	At            int64
	Pending       map[string]savedTurn
	Receipts      map[string]string
	Reasons       map[string]string `json:",omitempty"`
	Waiting       map[string][]savedTurn
	Conversations map[string]string
}

func init() {
	writeOutbox = saveOutbox
	wipeOutbox = func(s *Gate) {
		if d := s.durable; d != nil && d.db != nil {
			_ = d.db.QueueRemove(d.recordID)
		}
	}
	forgetOutbox = func(db *store.Store) {
		if rec, e := db.Info(); e == nil {
			_ = db.QueueRemove(rec.ID)
		}
	}
	loadOutbox = restoreOutbox
}
func associated(s *Gate) []byte {
	b, _ := json.Marshal([]any{"codetinue-outbox-v5", s.durable.recordID, s.grantID, s.generation(), s.durable.Public, s.durable.Phone})
	return b
}
func outboxCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, store.ErrStore
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func saveOutbox(s *Gate, q *nextTurns) error {
	d := s.durable
	if d == nil || d.db == nil {
		return store.ErrStore
	}
	now := time.Now()
	data := outbox{At: now.UnixMilli(), Pending: make(map[string]savedTurn), Receipts: make(map[string]string), Reasons: make(map[string]string)}
	for id, state := range q.receipts {
		if state == "accepted" || state == "started" || state == "queued" {
			state = "unverified"
		}
		data.Receipts[id] = state
		if code := deliveryReason(q.reasons[id]); code != "" && (state == "notSent" || state == "paused") {
			data.Reasons[id] = code
		}
	}
	for ref, t := range q.entries {
		if t.public.State != "queued" {
			continue
		}
		id := t.public.CommandID
		if !t.matches(s) || t.access&^s.rights() != 0 || !now.Before(t.deadline) {
			data.Receipts[id] = "paused"
			continue
		}
		data.Pending[ref] = savedTurn{Offer: t.public, Photo: t.photo, Photos: t.photos, Until: t.deadline.UnixMilli(), Access: t.access}
		data.Receipts[id] = "queued"
	}
	data.Waiting = make(map[string][]savedTurn)
	data.Conversations = make(map[string]string)
	for key, tr := range q.trains {
		if _, ok := data.Pending[key]; !ok {
			for _, t := range tr.Waiting {
				data.Receipts[t.public.CommandID] = "paused"
			}
			continue
		}
		data.Conversations[key] = tr.Conversation
		for _, t := range tr.Waiting {
			if t.public.State != "queued" {
				continue
			}
			data.Waiting[key] = append(data.Waiting[key], savedTurn{Offer: t.public, Photo: t.photo, Photos: t.photos, Until: t.deadline.UnixMilli(), Access: t.access})
			data.Receipts[t.public.CommandID] = "queued"
		}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	defer clear(raw)
	next := d.identity
	next.QueueSecret = make([]byte, 32)
	rand.Read(next.QueueSecret)
	aead, err := outboxCipher(next.QueueSecret)
	if err != nil {
		return err
	}
	record, err := json.Marshal(next)
	if err != nil {
		return err
	}
	defer clear(record)
	// Fresh key per checkpoint. A crash between file publication and grant
	// replacement invalidates the checkpoint. Never fall back to an older copy.
	if err = d.db.QueueWrite(d.recordID, aead.Seal(nil, nil, raw, associated(s))); err != nil {
		return err
	}
	if err = d.db.ReplacePayload(d.recordID, record); err != nil {
		return err
	}
	clear(d.QueueSecret)
	d.identity = next
	return nil
}
func restoreOutbox(s *Gate) {
	d := s.durable
	if len(d.QueueSecret) == 0 {
		return
	}
	q := newNextTurn().(*nextTurns)
	s.next = q
	q.frozen = true
	sealed, err := d.db.QueueRead(d.recordID)
	if err != nil {
		return
	}
	aead, err := outboxCipher(d.QueueSecret)
	if err != nil {
		return
	}
	raw, err := aead.Open(nil, nil, sealed, associated(s))
	if err != nil {
		return
	}
	defer clear(raw)
	var data outbox
	if json.Unmarshal(raw, &data) != nil || data.Receipts == nil || len(data.Pending) > 32 {
		return
	}
	now := time.Now()
	q.receipts = data.Receipts
	for id, code := range data.Reasons {
		if q.receipts[id] == "notSent" || q.receipts[id] == "paused" {
			q.setReason(id, code)
		}
	}
	for key, saved := range data.Pending {
		p := saved.Offer
		until := time.UnixMilli(saved.Until)
		if len(key) != 64 || p.State != "queued" || q.receipts[p.CommandID] != "queued" ||
			data.At > now.UnixMilli() || !now.Before(until) || until.Sub(now) > 30*time.Minute ||
			!validAccess(saved.Access) || saved.Access&accessContinue == 0 || saved.Access&^s.rights() != 0 ||
			len(saved.Photo) > maxPhoto || !storedPhotos(saved.Photos) || len(saved.Photo) > 0 && len(saved.Photos) > 0 || p.HasPhoto != (len(saved.Photo) > 0 || len(saved.Photos) > 0) {
			q.receipts[p.CommandID] = "paused"
			q.dirty = true
			continue
		}
		if until.After(s.until) {
			s.until = until
		}
		q.entries[key] = &queuedTurn{public: p, photo: saved.Photo, photos: saved.Photos, access: saved.Access, deadline: until, binding: s.grantID, generation: s.generation()}
	}
	q.trains = make(map[string]*train)
	for key, items := range data.Waiting {
		if q.entries[key] == nil || len(items) > 7 {
			for _, item := range items {
				q.receipts[item.Offer.CommandID] = "paused"
			}
			continue
		}
		tr := &train{Conversation: data.Conversations[key]}
		for _, item := range items {
			until := time.UnixMilli(item.Until)
			if item.Offer.State != "queued" || q.receipts[item.Offer.CommandID] != "queued" || !now.Before(until) || until.Sub(now) > 30*time.Minute || !validAccess(item.Access) || item.Access&accessContinue == 0 || item.Access&^s.rights() != 0 || !storedPhotos(item.Photos) || len(item.Photo) > maxPhoto || len(item.Photo) > 0 && len(item.Photos) > 0 {
				q.receipts[item.Offer.CommandID] = "paused"
				continue
			}
			tr.Waiting = append(tr.Waiting, &queuedTurn{public: item.Offer, photo: item.Photo, photos: item.Photos, deadline: until, access: item.Access, binding: s.grantID, generation: s.generation()})
		}
		q.trains[key] = tr
	}
	q.frozen = false
	q.checkpoint(s)
}
func (q *nextTurns) resume(s *Gate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(q.entries) > 0 && queueAllowed(s) && !q.frozen {
		q.arm(s)
	}
}
