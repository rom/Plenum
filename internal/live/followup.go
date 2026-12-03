package live

// Follow-up questions inserted from the presenter console. The insert
// itself is a presentation save (see the server's followup handler); the
// session only remembers which request created which slide, so a retry or
// a double click inserts once even after an editor deleted the slide, and
// activates the new slide by id, so a concurrent reorder cannot make it
// open voting on the wrong slide.

const followUpPrefix = "followup\x00"

// FollowUpFor returns the slide a keyed follow-up insert created, if this
// session remembers the key.
func (s *Session) FollowUpFor(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.idem.get(followUpPrefix + key)
	if !ok || r.slide == "" {
		return "", false
	}
	return r.slide, true
}

// RememberFollowUp records that the keyed follow-up insert created slideID.
func (s *Session) RememberFollowUp(key, slideID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idem.put(followUpPrefix+key, idemResult{slide: slideID})
}

// Activate goes to the slide with the given id and opens voting on it: the
// session is started when it is not running, and the slide is entered
// unlocked (as "goto" does). It reports whether the session was started.
// ErrBadAction means the slide is not part of the presentation (any more).
func (s *Session) Activate(slideID string) (started bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, idx := s.pres.SlideByID(slideID)
	if idx < 0 {
		return false, ErrBadAction
	}
	if !s.state.Active {
		s.state.Active = true
		s.state.StartedAt = s.m.now().UnixMilli()
		started = true
	}
	s.enterSlide(idx)
	s.touch(true)
	return started, nil
}
