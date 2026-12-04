package live

import (
	"context"

	"github.com/rom/plenum/internal/model"
)

// Join information on the big screen: the presenter may change the join
// code while the session runs (the server stores it first, then calls
// SetCode on the node that runs the session), and presentations that admit
// participants only through the QR code show a QR join link instead of the
// code. The link carries a secret token, so it is only in presenter and
// screen frames, never in participant frames.

// JoinView tells the big screen how people join.
type JoinView struct {
	// QROnly hides the code: people join only through the QR code / link.
	QROnly bool `json:"qr_only,omitempty"`
	// URL is what the QR code encodes: the QR join link (QR-only), else
	// the code's join URL. Empty when the server has no join links.
	URL string `json:"url,omitempty"`
}

// JoinLinker returns the URL a presentation's QR code encodes (see
// JoinView.URL). The server installs it with SetJoinLinker; sessions call
// it when they load.
type JoinLinker func(ctx context.Context, p *model.Presentation) string

// SetJoinLinker installs the function that computes join URLs.
func (m *Manager) SetJoinLinker(fn JoinLinker) {
	m.mu.Lock()
	m.joinLinker = fn
	m.mu.Unlock()
}

// initJoin computes the join URL of a freshly loaded session.
func (m *Manager) initJoin(ctx context.Context, s *Session) {
	m.mu.Lock()
	fn := m.joinLinker
	m.mu.Unlock()
	if fn == nil {
		return
	}
	s.mu.Lock()
	p := *s.pres
	s.mu.Unlock()
	s.SetJoinURL(fn(ctx, &p))
}

// SetJoinURL replaces the URL behind the big screen's QR code (after a
// QR link rotation or a code or settings change).
func (s *Session) SetJoinURL(url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.joinURL == url {
		return
	}
	s.joinURL = url
	s.touch(false)
}

// SetCode switches a loaded session to a new join code. The old code stops
// finding the session at once; participants who joined with it keep their
// tokens (they are bound to the presentation, not to the code).
func (s *Session) SetCode(code string) {
	m := s.m
	s.mu.Lock()
	id := s.pres.ID
	s.mu.Unlock()
	m.mu.Lock()
	old := s.code
	s.code = code
	if m.codes[old] == id {
		delete(m.codes, old)
	}
	if m.sessions[id] == s {
		m.codes[code] = id
	}
	m.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	p := *s.pres
	p.Code = code
	s.pres = &p
	s.touch(false)
}

// Code returns the session's current join code.
func (s *Session) Code() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pres.Code
}

// Offensive reports whether the profanity filter flags s (used to vet
// join codes that presenters choose).
func (m *Manager) Offensive(s string) bool {
	f := m.mod.Load().filter
	return f != nil && f.Contains(s)
}

// joinView is the frame's join information. Caller holds s.mu.
func (s *Session) joinView() *JoinView {
	if !s.pres.Settings.JoinQROnly && s.joinURL == "" {
		return nil
	}
	return &JoinView{QROnly: s.pres.Settings.JoinQROnly, URL: s.joinURL}
}
