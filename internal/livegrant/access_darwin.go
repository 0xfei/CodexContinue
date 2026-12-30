package livegrant

// ReplacePayload updates only the locked installation that supplied this
// record. Never delete/recreate the identity or change the revocation marker.
func (s *Store) ReplacePayload(id string, payload []byte) error {
	r, err := s.Info()
	if err != nil || r.ID != id || len(payload) == 0 || len(payload) > 8192 {
		return ErrStore
	}
	return s.replace(r, payload)
}
