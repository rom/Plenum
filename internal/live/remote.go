package live

import (
	"crypto/rand"
	"encoding/base64"
)

// RemoteKey returns the current generation key of phone remote links,
// creating one when none exists yet. The key is persisted with the live
// state so revocation survives restarts.
func (s *Session) RemoteKey() string {
	s.mu.Lock()
	created := s.state.RemoteKey == ""
	if created {
		s.state.RemoteKey = newRemoteKey()
		s.stateDirty = true
	}
	key := s.state.RemoteKey
	s.mu.Unlock()
	if created {
		s.persistState(true)
	}
	return key
}

func newRemoteKey() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// CheckRemoteKey reports whether key is the current, non-empty generation.
func (s *Session) CheckRemoteKey(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return key != "" && s.state.RemoteKey == key
}

// RotateRemoteKey replaces the remote key, invalidating every remote link
// issued so far, and persists the change before returning.
func (s *Session) RotateRemoteKey() string {
	key := newRemoteKey()
	s.mu.Lock()
	s.state.RemoteKey = key
	s.stateDirty = true
	s.mu.Unlock()
	s.persistState(true)
	return key
}
