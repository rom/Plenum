package live

import (
	"errors"
	"strings"
	"testing"
)

func TestOverlay_LogicShownUntilSlideChanges(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	v := s.Snapshot().Version
	if err := s.SetOverlay("breakdown", []byte(`{"rows":[]}`)); err != nil {
		t.Fatal(err)
	}
	snap := s.ScreenSnapshot()
	if snap.Overlay == nil || snap.Overlay.Kind != "breakdown" || string(snap.Overlay.Data) != `{"rows":[]}` || snap.Version == v {
		t.Fatalf("overlay %+v", snap.Overlay)
	}
	if s.Snapshot().Overlay == nil {
		t.Fatal("presenter must see the overlay")
	}
	if err := s.Control(Control{Action: "next"}); err != nil {
		t.Fatal(err)
	}
	if s.ScreenSnapshot().Overlay != nil {
		t.Fatal("overlay must hide when the slide changes")
	}
	if err := s.Control(Control{Action: "prev"}); err != nil {
		t.Fatal(err)
	}
	s.ClearOverlay()
	s.ClearOverlay() // idempotent
	if s.ScreenSnapshot().Overlay != nil {
		t.Fatal("cleared overlay shown")
	}
}

func TestOverlay_BoundaryTooLarge(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	big := []byte(`"` + strings.Repeat("x", MaxOverlayBytes) + `"`)
	if err := s.SetOverlay("breakdown", big); !errors.Is(err, ErrOverlayTooLarge) {
		t.Fatalf("too large: %v", err)
	}
}
