//go:build localtest || (queuev5 && cgo)

package main

import (
	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

func (q *nextTurns) pauseTrain(key string, reason ...string) {
	tr := q.trains[key]
	if tr == nil {
		return
	}
	for _, t := range tr.Waiting {
		q.suspend(t, reason...)
	}
	delete(q.trains, key)
	q.dirty = true
}
func (q *nextTurns) advance(s *Gate, r ownerReply) {
	key := q.inflight
	q.inflight = ""
	q.advanceFor(s, r, key)
}
func (q *nextTurns) advanceFor(s *Gate, r ownerReply, key string) {
	tr := q.trains[key]
	if tr == nil {
		return
	}
	// Only a private receipt from the original writer can attest the exact next
	// completed turn. A phone-provided conversation ID is never a destination.
	if len(r.Candidates) != 1 || !r.Candidates[0].Done || len(r.Candidates[0].Identity) != 64 {
		q.pauseTrain(key, "targetChanged")
		return
	}
	c := r.Candidates[0]
	if q.destinations == nil {
		q.destinations = make(map[string]string)
	}
	conversation := c.Conversation
	if conversation == "" {
		conversation = tr.Conversation
	}
	q.destinations[c.Identity] = conversation
	if c.Identity == key || q.entries[c.Identity] != nil {
		q.pauseTrain(key, "targetChanged")
		return
	}
	for len(tr.Waiting) > 0 && tr.Waiting[0].public.State == "empty" {
		tr.Waiting = tr.Waiting[1:]
	}
	if len(tr.Waiting) == 0 {
		delete(q.trains, key)
		return
	}
	t := tr.Waiting[0]
	tr.Waiting = tr.Waiting[1:]
	if !t.matches(s) || t.access&^s.rights() != 0 || !time.Now().Before(t.deadline) {
		q.pauseTrain(key, "targetChanged")
		q.suspend(t, "accessRequired")
		return
	}
	t.live = false
	q.entries[c.Identity] = t
	delete(q.trains, key)
	q.trains[c.Identity] = tr
	tr.Append = w.Queue{}
	q.dirty = true
}
func (q *nextTurns) projectFIFO(s *Gate, rows map[string]*w.Row) {
	if !s.compose {
		return
	}
	for key, tr := range q.trains {
		keep := tr.Waiting[:0]
		for _, t := range tr.Waiting {
			if t.public.State != "empty" {
				keep = append(keep, t)
			}
		}
		tr.Waiting = keep
		root := q.entries[key]
		if root == nil && !q.inflightKey(key) {
			q.pauseTrain(key)
			continue
		}
		for _, row := range rows {
			if row.Conversation == "" || row.Conversation != tr.Conversation || row.Blocked != "" && row.Blocked != "ownerUnavailable" {
				continue
			}
			f := &w.FIFO{MaxCount: 8, Items: []w.Queue{}}
			if root != nil && root.public.State == "queued" {
				f.Items = append(f.Items, root.public)
			}
			for _, t := range tr.Waiting {
				if t.public.State != "empty" {
					t.live = true
					f.Items = append(f.Items, t.public)
				}
			}
			count := len(f.Items)
			if q.inflightKey(key) {
				count++
			}
			if count < 8 {
				if root != nil && root.public.State == "empty" {
					tr.Append = root.public
				} else if tr.Append.Revision == "" {
					tr.Append = w.Queue{ThreadRef: pair.Random(16), TurnRef: pair.Random(16), Revision: pair.Random(16), ActionRef: pair.Random(16), State: "empty"}
				}
				p := tr.Append
				f.Append = &p
			}
			row.FIFO = f
		}
	}
}

var _ = g.Enqueue

func fifoRevision(v *w.View) {
	data, _ := json.Marshal([]any{v.Rows, v.Current})
	sum := sha256.Sum256(append([]byte(v.Revision), data...))
	v.Revision = hex.EncodeToString(sum[:])
}

func (q *nextTurns) bufferedBytes() int {
	n := 0
	for _, t := range q.entries {
		n += len(t.photo) + photoBytes(t.photos)
	}
	for _, tr := range q.trains {
		for _, t := range tr.Waiting {
			n += len(t.photo) + photoBytes(t.photos)
		}
	}
	return n
}
