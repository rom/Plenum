package live

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func words(r *Results) string {
	var parts []string
	for _, w := range r.Words {
		s := fmt.Sprintf("%s:%d", w.Text, w.Count)
		if len(w.Variants) > 0 {
			var vs []string
			for _, v := range w.Variants {
				vs = append(vs, v.Text)
			}
			s += "[" + strings.Join(vs, ",") + "]"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func TestMergeWords_Live(t *testing.T) {
	p := deck()
	p.Slides[1].MaxEntries = 10
	_, s, _, _ := started(t, p)
	goTo(t, s, "wc")
	pids := join(t, s, 3)
	s.Respond(pids[0], "wc", model.Answer{Words: []string{"Climate", "cities"}})
	s.Respond(pids[1], "wc", model.Answer{Words: []string{"climates", "city"}})
	s.Respond(pids[2], "wc", model.Answer{Words: []string{"climate", "café"}})
	r, _ := s.ResultsFor("wc")
	if r.Merged || len(r.Words) != 5 {
		t.Fatalf("merging must be off by default: %s", words(r))
	}
	if err := s.Control(Control{Action: "merge_words", Status: "on"}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.ResultsFor("wc")
	if !r.Merged || words(r) != "climate:3[climate,climates] city:2[cities,city] café:1" {
		t.Fatalf("%s", words(r))
	}
	// The presenter frame reports the toggle; audiences get no variants.
	fr := decodePr(t, s.frame(AudiencePresenter))
	if !fr.MergeWords || fr.State.MergeWords != nil {
		t.Fatalf("%+v", fr)
	}
	s.mu.Lock()
	ar := s.results(&s.pres.Slides[1], true)
	s.mu.Unlock()
	if words(ar) != "climate:3 city:2 café:1" {
		t.Fatalf("audience: %s", words(ar))
	}
	// Undo one merge.
	if err := s.Control(Control{Action: "split_word", Word: "Climates"}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.ResultsFor("wc")
	if words(r) != "city:2[cities,city] climate:2 café:1 climates:1" {
		t.Fatalf("%s", words(r))
	}
	if fr := decodePr(t, s.frame(AudiencePresenter)); len(fr.UnmergedWords) != 1 || fr.UnmergedWords[0] != "climates" {
		t.Fatalf("%+v", fr.UnmergedWords)
	}
	// Splitting twice is idempotent; join restores the merge.
	s.Control(Control{Action: "split_word", Word: "climates"})
	if len(s.state.Unmerged["wc"]) != 1 {
		t.Fatal(s.state.Unmerged)
	}
	s.Control(Control{Action: "join_word", Word: "climates"})
	if _, ok := s.state.Unmerged["wc"]; ok {
		t.Fatal("join_word left an empty list")
	}
	// Hiding the merged word hides every spelling of it.
	s.Control(Control{Action: "hide_word", Word: "climate"})
	r, _ = s.ResultsFor("wc")
	if words(r) != "city:2[cities,city] café:1" {
		t.Fatalf("%s", words(r))
	}
	// ... except spellings split off.
	s.Control(Control{Action: "split_word", Word: "climates"})
	r, _ = s.ResultsFor("wc")
	if words(r) != "city:2[cities,city] café:1 climates:1" {
		t.Fatalf("%s", words(r))
	}
	// Turning it off returns raw counts.
	s.Control(Control{Action: "merge_words", Status: "off"})
	r, _ = s.ResultsFor("wc")
	if r.Merged || len(r.Words) != 4 {
		t.Fatalf("%s", words(r))
	}
	// Reset clears split words but keeps the toggle.
	s.Control(Control{Action: "merge_words", Status: "on"})
	s.Control(Control{Action: "reset"})
	if len(s.state.Unmerged) != 0 || !s.state.MergeWords["wc"] {
		t.Fatalf("%+v", s.state)
	}
	s.Control(Control{Action: "split_word", Word: "x"})
	s.Control(Control{Action: "reset_all"})
	if len(s.state.Unmerged) != 0 {
		t.Fatal("reset_all")
	}
}

func TestMergeWords_SlideDefault(t *testing.T) {
	p := deck()
	p.Slides[1].MergeWords = true
	p.Slides[1].MaxEntries = 10
	_, s, _, _ := started(t, p)
	goTo(t, s, "wc")
	pid := join(t, s, 1)[0]
	s.Respond(pid, "wc", model.Answer{Words: []string{"trees", "tree"}})
	r, _ := s.ResultsFor("wc")
	if words(r) != "tree:2[tree,trees]" {
		t.Fatal(words(r))
	}
	s.Control(Control{Action: "merge_words", Status: "off"})
	if r, _ = s.ResultsFor("wc"); r.Merged {
		t.Fatal("live toggle must override slide default")
	}
}

func TestMergeWords_Negative(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "mc")
	for _, c := range []Control{{Action: "merge_words", Status: "on"}, {Action: "split_word", Word: "x"}, {Action: "join_word", Word: "x"}} {
		if err := s.Control(c); !errors.Is(err, ErrBadAction) {
			t.Errorf("%+v on non-cloud: %v", c, err)
		}
	}
	goTo(t, s, "wc")
	for _, c := range []Control{{Action: "merge_words"}, {Action: "merge_words", Status: "yes"}, {Action: "split_word", Word: "  "}, {Action: "join_word"}} {
		if err := s.Control(c); !errors.Is(err, ErrBadAction) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	for i := 0; i < MaxUnmerged; i++ {
		if err := s.Control(Control{Action: "split_word", Word: fmt.Sprintf("w%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Control(Control{Action: "split_word", Word: "one-too-many"}); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	// Re-splitting an existing word at the limit is fine.
	if err := s.Control(Control{Action: "split_word", Word: "w1"}); err != nil {
		t.Fatal(err)
	}
}

func TestThemes_Live(t *testing.T) {
	p := deck()
	p.Slides[2].MaxEntries = 5
	_, s, _, _ := started(t, p)
	goTo(t, s, "ot")
	pids := join(t, s, 4)
	s.Respond(pids[0], "ot", model.Answer{Text: "More climate action"})
	s.Respond(pids[1], "ot", model.Answer{Text: "Climate first"})
	s.Respond(pids[2], "ot", model.Answer{Text: "Better coffee"})
	s.Respond(pids[3], "ot", model.Answer{Text: "climate and coffee"})
	r, _ := s.ResultsFor("ot")
	if len(r.Themes) != 1 || r.Themes[0].Label != "climate" || r.Themes[0].Count != 3 {
		t.Fatalf("%+v", r.Themes)
	}
	s.mu.Lock()
	ar := s.results(&s.pres.Slides[2], true)
	s.mu.Unlock()
	if ar.Themes != nil {
		t.Fatal("themes leaked to audience view")
	}
	// Hidden answers are left out of themes.
	s.Control(Control{Action: "entry_status", Target: r.Entries[0].ID, Status: "hidden"})
	r, _ = s.ResultsFor("ot")
	if len(r.Themes) != 1 || r.Themes[0].Count != 2 {
		t.Fatalf("%+v", r.Themes)
	}
}
