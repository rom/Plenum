package model

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The editor saves an agenda already cleaned (web/src/lib/special.ts,
// agendaOf) so the copy the server sends back is the same; a difference
// made the editor rebuild its rows and lose a new, empty agenda item. Both
// sides check the same cases.
func TestSpecial_AgendaCleaningMatchesEditor(t *testing.T) {
	raw, err := os.ReadFile("testdata/agenda_clean.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct{ In, Out string }
	}
	if err := json.Unmarshal(raw, &f); err != nil || len(f.Cases) < 10 {
		t.Fatal(err, len(f.Cases))
	}
	for _, c := range f.Cases {
		s := Slide{Type: Start, Agenda: []string{c.In, "Next"}}
		if err := NormalizeSlide(&s, 0); err != nil {
			t.Fatal(err)
		}
		want := []string{c.Out, "Next"}
		if c.Out == "" {
			want = want[1:]
		}
		if strings.Join(s.Agenda, "|") != strings.Join(want, "|") {
			t.Errorf("%q: got %q, want %q", c.In, s.Agenda, want)
		}
	}
}

func TestSpecial_NormalizeAndValidate(t *testing.T) {
	start := Slide{Type: Start, Agenda: []string{" Intro ", "", "Lunch"}, Timer: 300, TimerStart: TimerStartAuto, Options: []Option{{Label: "x"}},
		BreakMinutes: 5, FeedbackURL: "https://x.org"}
	if err := NormalizeSlide(&start, 0); err != nil {
		t.Fatal(err)
	}
	if len(start.Agenda) != 2 || start.Agenda[0] != "Intro" || start.Timer != 300 || start.Options != nil || start.BreakMinutes != 0 || start.FeedbackURL != "" {
		t.Fatalf("start %+v", start)
	}
	pause := Slide{Type: Pause, Timer: 60, Agenda: []string{"x"}, BreakSound: " library:gong "}
	if err := NormalizeSlide(&pause, 1); err != nil {
		t.Fatal(err)
	}
	if pause.BreakMinutes != DefaultBreakMinutes || pause.Timer != 0 || pause.Agenda != nil || pause.BreakSound != "library:gong" || pause.Title != "" {
		t.Fatalf("pause %+v", pause)
	}
	end := Slide{Type: End, FeedbackURL: " https://example.org/f?a=1 ", Contact: strings.Repeat("c", MaxContactRunes+10), ShowSummary: true, Timer: 30}
	if err := NormalizeSlide(&end, 2); err != nil {
		t.Fatal(err)
	}
	if end.FeedbackURL != "https://example.org/f?a=1" || len([]rune(end.Contact)) != MaxContactRunes || !end.ShowSummary || end.Timer != 0 {
		t.Fatalf("end %+v", end)
	}
	// Fields of special slides are dropped on other types.
	mc := Slide{Type: Content, Title: "c", Agenda: []string{"a"}, BreakMinutes: 3, BreakSound: "library:gong", FeedbackURL: "https://x.org", Contact: "c", ShowSummary: true}
	if err := NormalizeSlide(&mc, 3); err != nil {
		t.Fatal(err)
	}
	if mc.Agenda != nil || mc.BreakMinutes != 0 || mc.BreakSound != "" || mc.FeedbackURL != "" || mc.Contact != "" || mc.ShowSummary {
		t.Fatalf("content %+v", mc)
	}
	many := make([]string, MaxAgendaItems+1)
	for i := range many {
		many[i] = "item"
	}
	for name, s := range map[string]Slide{
		"agenda":        {Type: Start, Agenda: many},
		"long break":    {Type: Pause, BreakMinutes: MaxBreakMinutes + 1},
		"negative":      {Type: Pause, BreakMinutes: -1},
		"sound":         {Type: Pause, BreakSound: "https://evil.example/x.mp3"},
		"script link":   {Type: End, FeedbackURL: "javascript:alert(1)"},
		"relative link": {Type: End, FeedbackURL: "/feedback"},
		"credentials":   {Type: End, FeedbackURL: "https://user:pw@example.org/"},
		"long link":     {Type: End, FeedbackURL: "https://example.org/" + strings.Repeat("a", MaxFeedbackURL)},
		"quote":         {Type: End, FeedbackURL: "https://example.org/\"x"},
	} {
		if err := NormalizeSlide(&s, 0); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if !Start.IsSpecial() || !Pause.IsSpecial() || !End.IsSpecial() || Content.IsSpecial() || Start.Interactive() {
		t.Fatal("kinds")
	}
	if u, err := FeedbackLink(""); u != "" || err != nil {
		t.Fatal("empty link")
	}
}

func TestSpecial_Facets(t *testing.T) {
	p := &Presentation{Slides: []Slide{{Type: Start}, {Type: Pause, BreakMinutes: 15}, {Type: End}}}
	if f := Facets(p, 0); f.Minutes != 17 {
		t.Fatalf("minutes %d", f.Minutes)
	}
}

func TestSettings_SpecialOnPhones(t *testing.T) {
	var s Settings
	for _, k := range []SlideType{Start, Pause, End, Content} {
		if !s.SpecialOnPhones(k) {
			t.Fatalf("%s hidden by default", k)
		}
	}
	s.HideStartOnPhones = true
	if s.SpecialOnPhones(Start) || !s.SpecialOnPhones(End) || !s.SpecialOnPhones(Pause) {
		t.Fatal("start only")
	}
	s.HideStartOnPhones, s.HideEndOnPhones = false, true
	if !s.SpecialOnPhones(Start) || s.SpecialOnPhones(End) {
		t.Fatal("end only")
	}
}
