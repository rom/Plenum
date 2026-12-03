package model

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func timerSlide(t SlideType, timer int) Slide {
	s := Slide{Type: t, Title: "Q", Timer: timer}
	switch t {
	case MultipleChoice, Ranking, Scale, Points, Matrix:
		s.Options = []Option{{Label: "A"}, {Label: "B"}}
	case Quiz:
		s.Options = []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}
		s.Correct = []string{"a"}
	case Form:
		s.Fields = []FormField{{Kind: "short_text", Label: "Name"}}
	case Pin:
		s.Image = "/media/abc"
	}
	return s
}

func TestTimer_BoundaryEveryInteractiveType(t *testing.T) {
	for _, ty := range []SlideType{MultipleChoice, WordCloud, OpenText, Scale, Ranking, Points, Number, Matrix, Pin, Form} {
		for _, v := range []int{0, MinTimer, 60, MaxTimer} {
			s := timerSlide(ty, v)
			if err := NormalizeSlide(&s, 0); err != nil || s.Timer != v {
				t.Fatalf("%s timer %d: %v (got %d)", ty, v, err, s.Timer)
			}
		}
		for _, v := range []int{-1, 1, MinTimer - 1, MaxTimer + 1, 1 << 40} {
			s := timerSlide(ty, v)
			err := NormalizeSlide(&s, 3)
			if !IsValidation(err) || !strings.Contains(err.Error(), "slides[3].timer") {
				t.Fatalf("%s timer %d accepted: %v", ty, v, err)
			}
		}
	}
}

func TestTimer_UnexpectedOnOtherTypes(t *testing.T) {
	// Quiz keeps its own time limit; content-like slides have no voting.
	for _, ty := range []SlideType{Quiz, Content, Leaderboard, QA} {
		s := timerSlide(ty, 99999)
		if err := NormalizeSlide(&s, 0); err != nil {
			t.Fatalf("%s: %v", ty, err)
		}
		if s.Timer != 0 {
			t.Fatalf("%s kept timer %d", ty, s.Timer)
		}
	}
	q := timerSlide(Quiz, 30)
	q.TimeLimit = 42
	if err := NormalizeSlide(&q, 0); err != nil || q.TimeLimit != 42 {
		t.Fatalf("quiz time limit changed: %d %v", q.TimeLimit, err)
	}
}

func TestHiddenTimer_LogicYAMLAndJSONRoundTrip(t *testing.T) {
	p := Presentation{Title: "Deck", Slides: []Slide{
		{Type: WordCloud, Title: "Words", Hidden: true, Timer: 45},
		{Type: Content, Title: "Intro", Hidden: true},
		{Type: OpenText, Title: "Visible"},
	}}
	if err := Normalize(&p); err != nil {
		t.Fatal(err)
	}
	y, err := yaml.Marshal(&p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(y), "hidden: true") || !strings.Contains(string(y), "timer: 45") {
		t.Fatalf("yaml lacks fields:\n%s", y)
	}
	var back Presentation
	if err := yaml.Unmarshal(y, &back); err != nil {
		t.Fatal(err)
	}
	if err := Normalize(&back); err != nil {
		t.Fatal(err)
	}
	if !back.Slides[0].Hidden || back.Slides[0].Timer != 45 || !back.Slides[1].Hidden || back.Slides[2].Hidden {
		t.Fatalf("round trip = %+v", back.Slides)
	}
	j, _ := json.Marshal(p.Slides[2])
	if strings.Contains(string(j), "hidden") || strings.Contains(string(j), "timer") {
		t.Fatalf("defaults must be omitted: %s", j)
	}
}
