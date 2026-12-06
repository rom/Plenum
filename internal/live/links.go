package live

import "github.com/rom/plenum/internal/textutil"

// Links between presentations (see model/links.go and docs/ARCHITECTURE.md).
//
// Every presentation keeps its own session, join code, participants and
// results: following a link does not move answers between presentations.
// Instead the presentation the presenter leaves stops and remembers where
// its audience went (State.Forward). Its participant frames then carry
// that target, and phones move on by themselves, so the code the audience
// typed keeps working and nobody types a new one. The presentation the
// presenter arrives at starts (or jumps to the linked slide) and keeps the
// way back (State.LinkStack), like a call stack.
//
// The two halves are separate requests, each served by the node that owns
// its presentation (cluster mode): first the target is entered, then the
// origin hands over. Both need the present permission on both
// presentations; the server checks that, not this package.

// MaxLinkDepth bounds the way back kept by a session: following a link
// from a session that already has this many entries forgets the oldest.
const MaxLinkDepth = 16

// Ways a session is entered (LinkFrame.Via).
const (
	ViaLink  = "link"  // a slide link
	ViaChain = "chain" // the next presentation, chosen by the presenter
	ViaAuto  = "auto"  // the next presentation, started automatically
)

// LinkTarget is where the audience of a presentation went.
type LinkTarget struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Code is the target's join code; empty for QR-only presentations,
	// whose phones must scan the code on the big screen.
	Code   string `json:"code,omitempty"`
	QROnly bool   `json:"qr_only,omitempty"`
	// At is when the audience was handed over (Unix ms).
	At int64 `json:"at"`
}

// LinkFrame is one step of the way back: a presentation and the slide the
// presenter left it at.
type LinkFrame struct {
	ID    string `json:"id"`
	Slide string `json:"slide,omitempty"`
	Title string `json:"title"`
	Via   string `json:"via,omitempty"`
}

// FollowView tells phones that the session continues in another
// presentation (participant frames of a presentation that handed over).
type FollowView struct {
	Code   string `json:"code,omitempty"`
	Title  string `json:"title"`
	QROnly bool   `json:"qr_only,omitempty"`
}

// ValidVia reports whether v names a way of entering a session.
func ValidVia(v string) bool { return v == ViaLink || v == ViaChain || v == ViaAuto }

// TrimStack keeps the newest MaxLinkDepth entries of a way back.
func TrimStack(st []LinkFrame) []LinkFrame {
	if len(st) > MaxLinkDepth {
		st = st[len(st)-MaxLinkDepth:]
	}
	out := make([]LinkFrame, len(st))
	for i, f := range st {
		f.Title = textutil.Line(f.Title, 200)
		out[i] = f
	}
	return out
}

// AutoHops counts the automatic hand-overs at the end of a way back: how
// many presentations in a row were started without the presenter.
func AutoHops(st []LinkFrame) int {
	n := 0
	for i := len(st) - 1; i >= 0 && st[i].Via == ViaAuto; i-- {
		n++
	}
	return n
}

// EnterLinked makes this presentation the live one after a link, a chained
// next presentation or a step back: it starts (if it is not running yet),
// goes to slideID (the first visible slide when empty or no longer there)
// and keeps stack as its way back. It reports whether slideID was found.
func (s *Session) EnterLinked(slideID string, stack []LinkFrame) (bool, error) {
	s.mu.Lock()
	if s.rehearsal != nil {
		s.mu.Unlock()
		return false, ErrBadAction
	}
	idx, found := -1, false
	if slideID != "" {
		if _, i := s.pres.SlideByID(slideID); i >= 0 {
			idx, found = i, true
		}
	}
	if idx < 0 {
		idx = s.visibleStep(-1, 1)
	}
	if idx < 0 {
		idx = 0
	}
	s.state.Forward = nil
	s.state.LinkStack = TrimStack(stack)
	if !s.state.Active {
		s.state.Active = true
		s.state.StartedAt = s.m.now().UnixMilli()
	}
	s.enterSlide(idx)
	s.touch(true)
	s.mu.Unlock()
	// Other nodes and a restart must see the way back at once.
	s.persistState(true)
	return found || slideID == "", nil
}

// LeaveTo hands the audience over to another presentation: this one stops
// and its phones are sent to t. Its slide position is kept for the way
// back.
func (s *Session) LeaveTo(t LinkTarget) error {
	s.mu.Lock()
	if s.rehearsal != nil || t.ID == "" || t.ID == s.pres.ID {
		s.mu.Unlock()
		return ErrBadAction
	}
	t.At = s.m.now().UnixMilli()
	s.state.Active = false
	s.state.Forward = &t
	s.touch(true)
	s.mu.Unlock()
	s.persistState(true)
	return nil
}

// followView is the hand-over shown to phones. Caller holds s.mu.
func (s *Session) followView() *FollowView {
	f := s.state.Forward
	if f == nil || s.state.Active {
		return nil
	}
	v := &FollowView{Title: f.Title, QROnly: f.QROnly}
	if !f.QROnly {
		v.Code = f.Code
	}
	return v
}
