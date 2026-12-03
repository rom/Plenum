package live

import (
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestSession_SetCode(t *testing.T) {
	p := deck()
	m, s, _, _ := started(t, p)
	if m.LoadedByCode("123456") != s {
		t.Fatal("not indexed by its code")
	}
	pid := join(t, s, 1)[0]
	s.SetCode("MATH101")
	if m.LoadedByCode("123456") != nil {
		t.Fatal("old code still finds the session")
	}
	if m.LoadedByCode("MATH101") != s || s.Code() != "MATH101" || s.Presentation().Code != "MATH101" {
		t.Fatal("new code not in use")
	}
	if f := decodePr(t, s.frame(AudiencePresenter)); f.Code != "MATH101" {
		t.Fatalf("presenter frame code %q", f.Code)
	}
	if f := decodeP(t, s.frame(AudienceParticipant)); f.Code != "MATH101" {
		t.Fatalf("participant frame code %q", f.Code)
	}
	// Connected participants are unaffected.
	if _, err := s.Mine(pid); err != nil {
		t.Fatal(err)
	}
	// An edit saved from an older copy keeps the new code.
	cp := *p
	cp.Title = "Renamed"
	s.UpdatePresentation(&cp)
	if s.Code() != "MATH101" || m.LoadedByCode("MATH101") != s {
		t.Fatal("edit brought back the old code")
	}
	// A session that is no longer loaded is not re-indexed.
	m.Unload(p.ID)
	s.SetCode("OTHER1")
	if m.LoadedByCode("OTHER1") != nil {
		t.Fatal("unloaded session indexed")
	}
}

func TestSession_JoinView(t *testing.T) {
	p := deck()
	p.Settings.JoinQROnly = true
	st := newFake(p)
	m, _ := newMgr(t, st, cfg())
	var calls int
	m.SetJoinLinker(func(_ context.Context, p *model.Presentation) string {
		calls++
		return "https://live.example.org/q#" + strings.ToLower(p.Code)
	})
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	f := decodePr(t, s.frame(AudiencePresenter))
	if calls != 1 || f.Join == nil || !f.Join.QROnly || f.Join.URL != "https://live.example.org/q#123456" {
		t.Fatalf("join view %+v (calls %d)", f.Join, calls)
	}
	// The screen (embed) frame carries it too, participants never.
	if sf := s.ScreenSnapshot(); sf.Join == nil || sf.Join.URL == "" {
		t.Fatal("screen frame without join view")
	}
	if strings.Contains(string(s.frame(AudienceParticipant)), "/q#") {
		t.Fatal("join link in a participant frame")
	}
	v := s.version
	s.SetJoinURL("https://live.example.org/q#rotated")
	s.SetJoinURL("https://live.example.org/q#rotated") // no change, no new version
	if s.version != v+1 {
		t.Fatalf("version %d -> %d", v, s.version)
	}
	// Show the QR code full screen.
	if err := s.Control(Control{Action: "show_join_qr"}); err != nil || !s.State().JoinQR {
		t.Fatal("show_join_qr", err)
	}
	if f := decodePr(t, s.frame(AudiencePresenter)); !f.State.JoinQR {
		t.Fatal("state not in frame")
	}
	if err := s.Control(Control{Action: "hide_join_qr"}); err != nil || s.State().JoinQR {
		t.Fatal("hide_join_qr", err)
	}
	// Without a linker or QR-only, there is no join view.
	m2, s2, _, _ := started(t, deck())
	if f := decodePr(t, s2.frame(AudiencePresenter)); f.Join != nil {
		t.Fatalf("join view without linker: %+v", f.Join)
	}
	if !m2.Offensive("fuck") || m2.Offensive("MATH") {
		t.Fatal("Offensive")
	}
}
