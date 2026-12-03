package live

// Big-screen overlays: an aggregate (a "Break down by…" table) that the
// presenter explicitly puts on the big screen over the current slide. The
// server computes and suppresses the data before it gets here; this file
// only holds it. An overlay is a snapshot: it does not update by itself
// (which would make it easier to see one more person's answer), it is
// hidden again when the presenter leaves the slide or removes it, and it
// is never persisted.

import (
	"encoding/json"
	"errors"
)

// MaxOverlayBytes bounds the data of an overlay.
const MaxOverlayBytes = 256 << 10

// ErrOverlayTooLarge is returned for an overlay above MaxOverlayBytes.
var ErrOverlayTooLarge = errors.New("live: overlay too large")

// Overlay is shown on the big screen while Slide is the current slide.
type Overlay struct {
	Kind  string          `json:"kind"`
	Slide int             `json:"slide"`
	Data  json.RawMessage `json:"data"`
}

// SetOverlay shows data (already aggregated and suppressed JSON) on the
// big screen over the current slide.
func (s *Session) SetOverlay(kind string, data []byte) error {
	if len(data) > MaxOverlayBytes {
		return ErrOverlayTooLarge
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.overlay = &Overlay{Kind: kind, Slide: s.state.SlideIndex, Data: append(json.RawMessage(nil), data...)}
	s.touch(false)
	return nil
}

// ClearOverlay removes the overlay from the big screen.
func (s *Session) ClearOverlay() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.overlay != nil {
		s.overlay = nil
		s.touch(false)
	}
}

// overlayView returns the overlay while its slide is current. Caller holds
// s.mu.
func (s *Session) overlayView() *Overlay {
	if s.overlay == nil || s.overlay.Slide != s.state.SlideIndex {
		return nil
	}
	return s.overlay
}
