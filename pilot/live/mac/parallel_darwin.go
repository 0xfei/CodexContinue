//go:build localtest || (queuev5 && cgo)

package main

const maxConcurrentTurns = 4

type activeTurn struct{ Key, Conversation string }

func (q *nextTurns) inflightKey(key string) bool {
	if q.inflight == key {
		return true
	}
	for _, work := range q.active {
		if work.Key == key {
			return true
		}
	}
	return false
}
func (q *nextTurns) ownedConversation(conversation string) bool {
	if conversation == "" {
		return false
	}
	if tr := q.trains[q.inflight]; tr != nil && tr.Conversation == conversation {
		return true
	}
	for _, work := range q.active {
		if work.Conversation == conversation {
			return true
		}
	}
	return false
}
func (q *nextTurns) dispatchBusy(key string) bool {
	if !q.parallel {
		return q.started != ""
	}
	if len(q.active) >= maxConcurrentTurns {
		return true
	}
	conversation := q.destinations[key]
	for _, work := range q.active {
		if work.Key == key || conversation != "" && work.Conversation == conversation {
			return true
		}
	}
	return false
}
func (q *nextTurns) track(id, key string) {
	if !q.parallel {
		q.started = id
		return
	}
	if q.active == nil {
		q.active = make(map[string]activeTurn)
	}
	q.active[id] = activeTurn{key, q.destinations[key]}
}
func (q *nextTurns) hasActive() bool { return q.started != "" || len(q.active) > 0 }
func (q *nextTurns) observeParallel(s *Gate) bool {
	changed := false
	for id, work := range q.active {
		reply := s.call(event{Background: true, Op: "receipt", ID: id})
		state := reply.Status
		if state == "queued" || state == "started" {
			if state == "queued" && q.receipts[id] == "accepted" {
				state = "accepted"
			}
			q.receipts[id] = state
			continue
		}
		if state == "paused" || state == "notSent" {
			q.setReason(id, reply.Body)
		}
		if state == "completed" && q.trains[work.Key] != nil {
			q.advanceFor(s, reply, work.Key)
			changed = true
		} else {
			q.pauseTrain(work.Key, q.reasons[id])
		}
		switch state {
		case "completed", "failed", "paused", "notSent":
		default:
			state = "unverified"
		}
		q.receipts[id] = state
		delete(q.active, id)
		q.dirty = true
	}
	return changed
}
func (q *nextTurns) pauseParallel(s *Gate, revoke bool, reason ...string) {
	for id := range q.active {
		state := q.receipts[id]
		if state == "queued" || state == "accepted" {
			state = s.call(event{Background: true, Op: "queueAbort", ID: id}).Status
			if state != "paused" && state != "notSent" {
				state = "unverified"
			}
			q.receipts[id] = state
			if len(reason) > 0 && (state == "paused" || state == "notSent") {
				q.setReason(id, reason[0])
			}
			delete(q.active, id)
			q.dirty = true
		} else if revoke {
			delete(q.active, id)
		}
	}
}
