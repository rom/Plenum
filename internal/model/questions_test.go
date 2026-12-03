package model

import (
	"strings"
	"testing"
)

func TestQuestions_YesNo(t *testing.T) {
	s := Slide{Type: YesNo, Title: "Q", DontKnow: true, Options: []Option{{ID: NoID, Label: "Nope"}, {ID: "x", Label: "junk"}}}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if len(s.Options) != 3 || s.Options[0].Label != "Yes" || s.Options[1].Label != "Nope" || s.Options[2].ID != UnsureID || s.MaxChoices != 1 {
		t.Fatalf("yes/no options: %+v", s)
	}
	p := &Presentation{Title: "T", Settings: Settings{Language: "fi"}, Slides: []Slide{{Type: YesNo, Title: "Q"}}}
	if err := Normalize(p); err != nil || p.Slides[0].Options[0].Label != "Kyllä" || len(p.Slides[0].Options) != 2 {
		t.Fatalf("finnish labels: %v %+v", err, p.Slides[0].Options)
	}
	if _, err := NormalizeAnswer(&p.Slides[0], Answer{Choices: []string{UnsureID}}); err == nil {
		t.Fatal("don't know accepted although not offered")
	}
	if a, err := NormalizeAnswer(&s, Answer{Choices: []string{UnsureID}}); err != nil || a.Choices[0] != UnsureID {
		t.Fatal(err)
	}
	if _, err := NormalizeAnswer(&s, Answer{Choices: []string{YesID, NoID}}); err == nil {
		t.Fatal("two answers")
	}
	o := Slide{Type: MultipleChoice, Title: "Q", Options: []Option{{Label: "A"}}, DontKnow: true}
	if err := NormalizeSlide(&o, 0); err != nil || o.DontKnow {
		t.Fatal("dont_know only on yes/no")
	}
}

func TestQuestions_NPS(t *testing.T) {
	s := Slide{Type: NPS, Title: "Recommend?", Options: []Option{{Label: "x"}}, MaxLength: 5}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if s.Options != nil || s.MinLabel == "" || s.MaxLabel == "" || s.MaxLength != 0 {
		t.Fatalf("nps: %+v", s)
	}
	for _, v := range []float64{0, 7, 10} {
		if _, err := NormalizeAnswer(&s, Answer{Number: fp(v)}); err != nil {
			t.Fatalf("%v: %v", v, err)
		}
	}
	for _, a := range []Answer{{}, {Number: fp(-1)}, {Number: fp(11)}, {Number: fp(7.5)}} {
		if _, err := NormalizeAnswer(&s, a); err == nil {
			t.Errorf("accepted %+v", a)
		}
	}
	s2 := Slide{Type: NPS, Title: "Q", MinLabel: "Never", MaxLabel: "Always"}
	if err := NormalizeSlide(&s2, 0); err != nil || s2.MinLabel != "Never" {
		t.Fatal("custom labels kept")
	}
}

func TestQuestions_FillBlanks(t *testing.T) {
	s := Slide{Type: FillBlanks, Title: "Complete", Cloze: "The best ___ is ______ and ___.", CloudLayout: "mixed"}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if CountBlanks(s.Cloze) != 3 || s.MaxLength != 40 || s.CloudLayout != "" {
		t.Fatalf("fill blanks: %+v", s)
	}
	a, err := NormalizeAnswer(&s, Answer{Blanks: []string{" coffee ", ""}})
	if err != nil || len(a.Blanks) != 3 || a.Blanks[0] != "coffee" || a.Blanks[2] != "" {
		t.Fatalf("blanks: %+v %v", a, err)
	}
	for _, bad := range []Answer{{}, {Blanks: []string{"", " "}}, {Blanks: []string{"a", "b", "c", "d"}}, {Blanks: []string{strings.Repeat("x", 500)}}} {
		if _, err := NormalizeAnswer(&s, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if got := ClozeText(s.Cloze, a.Blanks); got != "The best [coffee] is [___] and [___]." {
		t.Fatalf("cloze text %q", got)
	}
	if got := ClozeText("a ___ b", nil); got != "a [___] b" {
		t.Fatal(got)
	}
	for _, c := range []string{"no blanks here", strings.Repeat("x ___ ", MaxBlanks+1)} {
		b := Slide{Type: FillBlanks, Title: "Q", Cloze: c}
		if err := NormalizeSlide(&b, 0); err == nil {
			t.Errorf("cloze %q accepted", c)
		}
	}
	bad := Slide{Type: FillBlanks, Title: "Q", Cloze: "a ___", CloudLayout: "diagonal"}
	if err := NormalizeSlide(&bad, 0); err == nil {
		t.Fatal("bad cloud layout")
	}
	if BlankKey("  Coffee! ") != "coffee" {
		t.Fatal("blank key")
	}
}

func TestQuestions_Categorize(t *testing.T) {
	s := Slide{Type: Categorize, Title: "Sort", Categories: []Option{{ID: "f", Label: "Fruit"}, {ID: "v", Label: "Vegetable"}},
		Options: []Option{{ID: "t", Label: "Tomato", Match: "f"}, {ID: "c", Label: "Carrot"}}}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if s.Options[0].Match != "" {
		t.Fatal("polls carry no correct category")
	}
	if a, err := NormalizeAnswer(&s, Answer{Buckets: map[string]string{"t": "f"}}); err != nil || a.Buckets["t"] != "f" {
		t.Fatal(err)
	}
	for _, bad := range []Answer{{}, {Buckets: map[string]string{"t": "x"}}, {Buckets: map[string]string{"q": "f"}}} {
		if _, err := NormalizeAnswer(&s, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	for _, mod := range []func(*Slide){
		func(s *Slide) { s.Categories = s.Categories[:1] },
		func(s *Slide) { s.Options = s.Options[:1] },
		func(s *Slide) { s.Categories = manyOptions(MaxCategories + 1) },
	} {
		c := s
		c.Categories = append([]Option(nil), s.Categories...)
		c.Options = append([]Option(nil), s.Options...)
		mod(&c)
		if err := NormalizeSlide(&c, 0); err == nil {
			t.Error("invalid categorize accepted")
		}
	}
	mc := Slide{Type: MultipleChoice, Title: "Q", Options: []Option{{Label: "A"}}, Categories: []Option{{Label: "x"}}, Cloze: "a ___", CloudLayout: "vertical"}
	if err := NormalizeSlide(&mc, 0); err != nil || mc.Categories != nil || mc.Cloze != "" || mc.CloudLayout != "" {
		t.Fatalf("cleanup: %+v", mc)
	}
}

func TestQuestions_WordCloudLayout(t *testing.T) {
	for _, l := range []string{"", "horizontal", "vertical"} {
		s := Slide{Type: WordCloud, Title: "Q", CloudLayout: l}
		if err := NormalizeSlide(&s, 0); err != nil || s.CloudLayout != l {
			t.Fatalf("%q: %v", l, err)
		}
	}
	s := Slide{Type: WordCloud, Title: "Q", CloudLayout: "upside-down"}
	if err := NormalizeSlide(&s, 0); err == nil {
		t.Fatal("unknown layout accepted")
	}
}

func TestQuestions_Branching(t *testing.T) {
	p := &Presentation{Title: "T", Settings: Settings{Pace: "audience"}, Slides: []Slide{
		{ID: "yn", Type: YesNo, Title: "Q", Branching: &Branching{Rules: []BranchRule{{Option: YesID, Goto: "end"}}}},
		{ID: "np", Type: NPS, Title: "Q", Branching: &Branching{Rules: []BranchRule{{Min: fp(0), Max: fp(6), Goto: "end"}}}},
		{ID: "end", Type: OpenText, Title: "Why?"},
	}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	if !p.Slides[0].Branching.Rules[0].Matches(&p.Slides[0], &Answer{Choices: []string{YesID}}) {
		t.Fatal("yes/no rule")
	}
	if !p.Slides[1].Branching.Rules[0].Matches(&p.Slides[1], &Answer{Number: fp(3)}) || p.Slides[1].Branching.Rules[0].Matches(&p.Slides[1], &Answer{Number: fp(9)}) {
		t.Fatal("nps rule")
	}
}
