//go:build localtest || (queuev5 && cgo)

package main

import (
	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/pair"
	w "continue.local/readout/pilot/live/wire"
	"time"
)

// One owner per durable Gate. Mutations and timer callbacks run under Gate.mu.
// The queuev5 target registers a durable checkpoint implementation.
var writeOutbox func(*Gate, *nextTurns) error
var wipeOutbox func(*Gate)

type train struct {
	Conversation string
	Waiting      []*queuedTurn
	Append       w.Queue
}
type nextTurns struct {
	parallel     bool
	active       map[string]activeTurn
	destinations map[string]string
	trains       map[string]*train
	inflight     string
	frozen       bool
	dirty        bool
	entries      map[string]*queuedTurn
	receipts     map[string]string
	reasons      map[string]string
	timer        *time.Timer
	started      string
	until        int64
}
type queuedTurn struct {
	public     w.Queue
	photo      []byte
	photos     [][]byte
	binding    string
	generation uint64
	deadline   time.Time
	access     int
	live       bool
}

func init() {
	newNextTurn = func() nextTurnOwner {
		return &nextTurns{entries: make(map[string]*queuedTurn), receipts: make(map[string]string)}
	}
}
func (q *nextTurns) checkpoint(s *Gate) bool {
	if writeOutbox == nil || !q.dirty {
		return !q.frozen
	}
	if q.frozen || writeOutbox(s, q) != nil {
		q.frozen = true
		for _, t := range q.entries {
			q.suspend(t, "storageUnavailable")
		}
		if wipeOutbox != nil {
			wipeOutbox(s)
		}
		return false
	}
	q.dirty = false
	return true
}
func (q *nextTurns) receipt(id string) string { return q.receipts[id] }

func deliveryReason(code string) string {
	switch code {
	case "profileUnavailable", "accessRequired", "queueBusy", "readFailed", "targetChanged", "expired", "storageUnavailable", "receiptLimit":
		return code
	}
	return ""
}
func (q *nextTurns) setReason(id, code string) {
	if q.reasons == nil {
		q.reasons = make(map[string]string)
	}
	if code = deliveryReason(code); code != "" {
		q.reasons[id] = code
	} else {
		delete(q.reasons, id)
	}
}
func (q *nextTurns) completionResponse(id, state string) w.Response {
	r := status(state)
	if state == "notSent" || state == "paused" {
		r.Code = deliveryReason(q.reasons[id])
	}
	if state == "notSent" && q.receipts[id] == "" {
		if q.frozen {
			r.Code = "storageUnavailable"
		} else if len(q.receipts) >= 4096 {
			r.Code = "receiptLimit"
		}
	}
	return r
}
func (q *nextTurns) rejectCompleted(s *Gate, id, code string) string {
	// This branch has not entered IPC. Keep its definite outcome queryable;
	// never overwrite an earlier accepted/ambiguous operation with notSent.
	q.receipts[id] = "notSent"
	q.setReason(id, code)
	q.dirty = true
	q.checkpoint(s)
	return "notSent"
}

// A signed direct continuation has no retryable payload. Persist only its
// operation fence before IPC. On restart, an interrupted observation is unknown.
func (q *nextTurns) submitCompleted(s *Gate, ev event) string {
	if previous := q.receipts[ev.ID]; previous != "" {
		return previous
	}
	if len(q.receipts) >= 4096 {
		return "notSent"
	}
	if q.frozen {
		return q.rejectCompleted(s, ev.ID, "storageUnavailable")
	}
	if ev.Expires <= time.Now().UnixMilli() {
		return q.rejectCompleted(s, ev.ID, "expired")
	}
	if !queueAllowed(s) || ev.QueueAccess != s.rights() {
		return q.rejectCompleted(s, ev.ID, "accessRequired")
	}
	if q.dispatchBusy(ev.QueueKey) {
		return q.rejectCompleted(s, ev.ID, "queueBusy")
	}
	if t := q.entries[ev.QueueKey]; t != nil && t.public.State == "queued" {
		return q.rejectCompleted(s, ev.ID, "queueBusy")
	}
	q.receipts[ev.ID] = "unverified"
	q.dirty = true
	if !q.checkpoint(s) {
		return q.rejectCompleted(s, ev.ID, "storageUnavailable")
	}
	reply := s.call(ev)
	state := reply.Status
	if state == "notSent" || state == "paused" {
		q.setReason(ev.ID, reply.Body)
	}

	switch state {
	case "queued", "started":
		if state == "queued" {
			state = "accepted"
		}
		q.track(ev.ID, ev.QueueKey)
		q.arm(s)
	case "notSent", "expired", "failed", "completed", "paused":
	default:
		state = "unverified"
	}
	q.receipts[ev.ID] = state
	q.dirty = true
	q.checkpoint(s)
	return state
}
func (t *queuedTurn) rotate(state string) {
	t.public.State = state
	t.public.Revision = pair.Random(16)
	t.public.ActionRef = pair.Random(16)
}
func (t *queuedTurn) erase() {
	for _, p := range t.photos {
		clear(p)
	}
	t.photos = nil
	clear(t.photo)
	t.photo = nil
	t.public.Text = ""
	t.public.HasPhoto = false
}
func (q *nextTurns) suspend(t *queuedTurn, reason ...string) {
	if t.public.State == "queued" {
		q.dirty = true
		q.receipts[t.public.CommandID] = "paused"
		if len(reason) > 0 {
			q.setReason(t.public.CommandID, reason[0])
		}
		t.erase()
		t.rotate("paused")
	}
}
func (q *nextTurns) pause(s *Gate, revoke bool) { q.pauseWithReason(s, revoke) }
func (q *nextTurns) pauseWithReason(s *Gate, revoke bool, reason ...string) {
	q.pauseParallel(s, revoke, reason...)
	for key := range q.trains {
		q.pauseTrain(key, reason...)
	}
	q.inflight = ""
	// Only a confirmed native handoff may still have an unconsumed submission.
	if q.started != "" && (q.receipts[q.started] == "queued" || q.receipts[q.started] == "accepted") {
		state := s.call(event{Background: true, Op: "queueAbort", ID: q.started}).Status
		if state != "paused" && state != "notSent" {
			state = "unverified"
		}
		q.dirty = true
		q.receipts[q.started] = state
		if (state == "paused" || state == "notSent") && len(reason) > 0 {
			q.setReason(q.started, reason[0])
		}
		q.started = ""
	}
	for key, t := range q.entries {
		if revoke {
			t.erase()
			delete(q.entries, key)
		} else {
			q.suspend(t, reason...)
		}
	}
	if revoke {
		if q.timer != nil {
			q.timer.Stop()
			q.timer = nil
		}
		clear(q.receipts)
		clear(q.reasons)
		clear(q.reasons)
		q.started = ""
		if wipeOutbox != nil {
			wipeOutbox(s)
		}
	} else {
		q.checkpoint(s)
	}
}
func queueAllowed(s *Gate) bool {
	return !s.stopped && s.durable != nil && s.durable.active.Load() &&
		s.rights()&(accessView|accessContinue) == accessView|accessContinue && time.Now().Before(s.until)
}
func (t *queuedTurn) matches(s *Gate) bool {
	return t.binding == s.grantID && t.generation == s.generation()
}

func (q *nextTurns) project(s *Gate, r ownerReply) {
	q.parallel = r.Concurrent
	q.destinations = make(map[string]string)
	for _, candidate := range r.Candidates {
		q.destinations[candidate.Identity] = candidate.Conversation
	}
	v := r.View
	for _, tr := range q.trains {
		for _, t := range tr.Waiting {
			t.live = false
		}
	}
	for _, t := range q.entries {
		t.live = false
	}
	if q.frozen || !queueAllowed(s) || r.Status != "ok" || v == nil || v.Mode == "partial" || v.Mode == "readFailed" || v.Until <= time.Now().UnixMilli() {
		code := "readFailed"
		if q.frozen {
			code = "storageUnavailable"
		} else if !queueAllowed(s) {
			code = "accessRequired"
		} else if v != nil && v.Until <= time.Now().UnixMilli() {
			code = "expired"
		}
		q.pauseWithReason(s, false, code)
		return
	}
	q.until = v.Until
	if q.trains == nil {
		q.trains = make(map[string]*train)
	}
	if v.Phase == "approval" && !q.parallel {
		return
	}
	rows := map[string]*w.Row{}
	for i := range v.Rows {
		row := &v.Rows[i]
		if row.Job {
			rows[row.Revision] = row
		}
	}
	if v.Current != nil && v.Current.Job {
		rows[v.Current.Revision] = v.Current
	}
	for _, c := range r.Candidates {
		row := rows[c.Revision]
		if row == nil || c.Done || len(c.Identity) != 64 || row.Blocked != "" {
			continue
		}
		t := q.entries[c.Identity]
		if t == nil {
			if q.ownedConversation(row.Conversation) {
				continue
			}
			if len(q.entries) >= 32 {
				continue
			}
			t = &queuedTurn{binding: s.grantID, generation: s.generation()}
			t.public.ThreadRef = pair.Random(16)
			t.public.TurnRef = pair.Random(16)
			t.rotate("empty")
			q.entries[c.Identity] = t
		}
		if !t.matches(s) {
			continue
		}
		t.live = true
		copy := t.public
		row.Queue = &copy
		if tr := q.trains[c.Identity]; tr != nil {
			tr.Conversation = row.Conversation
		}
		if s.compose {
			tr := q.trains[c.Identity]
			if tr == nil {
				tr = &train{Conversation: row.Conversation}
				q.trains[c.Identity] = tr
			}
		}
	}
	for k, t := range q.entries {
		if !t.live && t.public.State != "queued" {
			t.erase()
			delete(q.entries, k)
		}
	}
	q.projectFIFO(s, rows)
	if s.compose {
		fifoRevision(v)
	}
}
func (q *nextTurns) find(a g.Action) *queuedTurn {
	for _, tr := range q.trains {
		for _, t := range tr.Waiting {
			if t.live && t.public.Revision == a.Revision {
				return t
			}
		}
	}
	for _, t := range q.entries {
		if t.live && t.public.Revision == a.Revision {
			return t
		}
	}
	return nil
}
func (q *nextTurns) target(s *Gate, a g.Action) *w.View {
	if a.Kind == g.Enqueue {
		if !s.compose || q.frozen || !queueAllowed(s) || q.receipts[a.CommandID] != "" || len(q.receipts) >= 4096 {
			return nil
		}
		for key, tr := range q.trains {
			if tr.Append.Revision != a.Revision || len(tr.Waiting) >= 7 {
				continue
			}
			t := q.entries[key]
			if t == nil && !q.inflightKey(key) || t != nil && (!t.live || !t.matches(s)) {
				return nil
			}
			p := tr.Append
			return &w.View{Target: g.Target{BindingID: s.grantID, Generation: s.generation(), ThreadRef: p.ThreadRef, TurnRef: p.TurnRef, Revision: p.Revision}, ActionRef: p.ActionRef, Phase: "next-turn", Until: q.until}
		}
		return nil
	}
	t := q.find(a)
	if q.frozen || t == nil || !t.matches(s) || !queueAllowed(s) || q.receipts[a.CommandID] != "" || (len(q.receipts) >= 4096 && a.Kind != g.Cancel) {
		return nil
	}
	p := t.public
	if !(a.Kind == g.Queue && p.State == "empty" || a.Kind == g.Replace && p.State == "queued" || a.Kind == g.Cancel && (p.State == "paused" || p.State == "queued")) {
		return nil
	}
	return &w.View{Target: g.Target{BindingID: t.binding, Generation: t.generation, ThreadRef: p.ThreadRef, TurnRef: p.TurnRef, Revision: p.Revision}, ActionRef: p.ActionRef, Phase: "next-turn", Until: q.until}
}
func (q *nextTurns) apply(s *Gate, a g.Action, photo []byte, photos ...[]byte) string {
	if q.target(s, a) == nil || time.Now().UnixMilli() >= q.until {
		return "expired"
	}
	t := q.find(a)
	if a.Kind != g.Cancel {
		previous := 0
		if t != nil {
			previous = len(t.photo) + photoBytes(t.photos)
		}
		if q.bufferedBytes()-previous+len(photo)+photoBytes(photos) > 8<<20 {
			return "denied"
		}
	}
	if a.Kind == g.Enqueue {
		for key, tr := range q.trains {
			if tr.Append.Revision == a.Revision {
				if root := q.entries[key]; root != nil && root.public.State == "empty" {
					t = root
					tr.Append = w.Queue{}
					break
				}
				t = &queuedTurn{binding: s.grantID, generation: s.generation(), live: true}
				t.public.ThreadRef = pair.Random(16)
				t.public.TurnRef = pair.Random(16)
				tr.Waiting = append(tr.Waiting, t)
				tr.Append = w.Queue{}
				break
			}
		}
		if t == nil {
			return "expired"
		}
	}
	q.dirty = true
	if a.Kind == g.Cancel {
		q.receipts[t.public.CommandID] = "cancelled"
		q.receipts[a.CommandID] = "cancelled"
		t.erase()
		t.public.CommandID = ""
		t.rotate("empty")
		for key, root := range q.entries {
			if root == t {
				if tr := q.trains[key]; tr != nil && len(tr.Waiting) > 0 {
					q.entries[key] = tr.Waiting[0]
					tr.Waiting = tr.Waiting[1:]
					tr.Append = w.Queue{}
				}
			}
		}
		if !q.checkpoint(s) {
			return "unverified"
		}
		return "cancelled"
	}
	if a.Kind == g.Replace {
		q.receipts[t.public.CommandID] = "replaced"
	}
	t.erase()
	t.public.Text = a.Text
	t.photo = append([]byte(nil), photo...)
	for _, p := range photos {
		t.photos = append(t.photos, append([]byte(nil), p...))
	}
	t.public.HasPhoto = len(photo) > 0 || len(photos) > 0
	t.public.CommandID = a.CommandID
	t.deadline = s.until
	t.access = s.rights() // Later permission grants cannot elevate an existing item.
	t.rotate("queued")
	q.receipts[a.CommandID] = "queued"
	if !q.checkpoint(s) {
		return "unverified"
	}
	q.arm(s)
	return "queued"
}
func (q *nextTurns) arm(s *Gate) {
	if q.timer != nil {
		return
	}
	q.timer = time.AfterFunc(time.Second, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		q.timer = nil
		if s.stopped {
			q.pause(s, true)
			return
		}
		if q.poll(s) {
			q.arm(s)
		}
	})
}
func (q *nextTurns) poll(s *Gate) bool {
	if q.frozen {
		q.pauseWithReason(s, false, "storageUnavailable")
		return false
	}
	if !queueAllowed(s) {
		q.pauseWithReason(s, false, "accessRequired")
		return false
	}
	// A read also pumps the existing App Server client when the phone is offline.
	r := s.call(event{Background: true, Op: "read", QueueScan: true})
	if q.observeParallel(s) {
		r = s.call(event{Background: true, Op: "read", QueueScan: true})
	}
	if q.started != "" {
		receipt := s.call(event{Background: true, Op: "receipt", ID: q.started})
		state := receipt.Status
		if state == "paused" || state == "notSent" {
			q.setReason(q.started, receipt.Body)
		}
		advanced := state == "completed" && q.inflight != ""
		if advanced {
			q.advance(s, receipt)
		}
		if state == "queued" || state == "started" {
			if state == "queued" && q.receipts[q.started] == "accepted" {
				state = "accepted"
			}
			q.receipts[q.started] = state
		} else {
			if state != "completed" && state != "failed" && state != "paused" && state != "notSent" {
				state = "unverified"
			}
			q.dirty = true
			q.receipts[q.started] = state
			code := q.reasons[q.started]
			q.started = ""
			if q.inflight != "" {
				q.pauseTrain(q.inflight, code)
				q.inflight = ""
			}
		}
		if advanced {
			// The completed receipt can be newer than the first read. Validate
			// promoted FIFO entries against a fresh snapshot of the new turn.
			r = s.call(event{Background: true, Op: "read", QueueScan: true})
		}
	}
	v := r.View
	if r.Status != "ok" || v == nil || v.Mode == "partial" || v.Mode == "readFailed" || v.Until <= time.Now().UnixMilli() {
		q.pauseWithReason(s, false, "readFailed")
		return q.hasActive()
	}
	pending := false
	for k, t := range q.entries {
		if t.public.State != "queued" {
			continue
		}
		var match queueTarget
		count := 0
		for _, c := range r.Candidates {
			if c.Identity == k {
				match = c
				count++
			}
		}
		if count != 1 || !t.matches(s) || t.access&^s.rights() != 0 || !time.Now().Before(t.deadline) {
			code := "targetChanged"
			if count == 1 {
				code = "accessRequired"
				if !time.Now().Before(t.deadline) {
					code = "expired"
				}
			}
			q.suspend(t, code)
			if count != 1 {
				t.erase()
				delete(q.entries, k)
			}
			continue
		}
		if !match.Done {
			pending = true
			continue
		}
		if q.dispatchBusy(k) || !q.parallel && (v.Phase == "running" || v.Phase == "approval") {
			// Another conversation owns the serial bridge. Keep this valid
			// payload pending; being busy is not a revocation or target change.
			pending = true
			continue
		}
		if v.Phase != "feed" && !q.parallel {
			q.suspend(t, "targetChanged")
			continue
		}
		id := t.public.CommandID
		if q.trains[k] != nil && !q.parallel {
			q.inflight = k
		}
		// Consume before IPC. A failed or ambiguous submit can never be replayed.
		delete(q.entries, k)
		q.receipts[id] = "unverified"
		// Persist the no-replay fence before entering the bridge, including for
		// commands whose outcome might be lost on the next instruction.
		q.dirty = true
		if !q.checkpoint(s) {
			t.erase()
			return false
		}
		ev := event{Background: true, Op: "submit", Kind: g.Text, ID: id, Revision: match.Revision, QueueKey: k, QueueAccess: t.access,
			Text: t.public.Text, Photo: t.photo, Photos: t.photos, Expires: min(t.deadline.UnixMilli(), v.Until, time.Now().Add(20*time.Second).UnixMilli())}
		reply := s.call(ev)
		result := reply.Status
		if result == "paused" || result == "notSent" {
			q.setReason(id, reply.Body)
		}
		t.erase()
		q.dirty = true
		switch result {
		case "started", "queued":
			q.track(id, k)
			q.receipts[id] = result
		case "failed", "completed", "notSent":
			q.receipts[id] = result
		case "expired", "paused":
			q.receipts[id] = "paused"
			if result == "expired" {
				q.setReason(id, "expired")
			}
		}
		if result != "started" && result != "queued" && q.inflight == k {
			q.pauseTrain(k)
			q.inflight = ""
		}
	}
	return q.checkpoint(s) && (pending || q.hasActive())
}
