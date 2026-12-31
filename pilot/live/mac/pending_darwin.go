package main

import (
	g "continue.local/readout/internal/guidance"
	"reflect"
	"time"
)

// Offers belong to a command, never to whichever conversation prepared last.
// All access stays under Gate.mu; reset them on access or connection changes.
type pendingOffer struct {
	action g.Action
	offer  g.Offer
	done   string
}

func (s *Gate) prepareOffer(action g.Action, offer g.Offer, done string) (g.Offer, bool) {
	now := time.Now()
	for id, p := range s.pendingOffers {
		if !now.Before(p.offer.Expires) {
			delete(s.pendingOffers, id)
		}
	}
	if old, ok := s.pendingOffers[action.CommandID]; ok {
		if old.done != done || old.offer.Preview != offer.Preview || !reflect.DeepEqual(old.action, action) {
			return g.Offer{}, false
		}
		return old.offer, true
	}
	if len(s.pendingOffers) >= 32 {
		return g.Offer{}, false
	}
	if s.pendingOffers == nil {
		s.pendingOffers = make(map[string]pendingOffer)
	}
	action.ImageSHA256s = append([]string(nil), action.ImageSHA256s...)
	s.pendingOffers[action.CommandID] = pendingOffer{action, offer, done}
	// Retain legacy diagnostic fields; commits use the command-scoped entry.
	s.pending, s.offer, s.pendingDone = action, offer, done
	return offer, true
}
