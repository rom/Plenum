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

func TestTimer_UnexpectedOnQuiz(t *testing.T) {
	// Quiz keeps its own time limit, whatever the timer fields say.
	s := timerSlide(Quiz, 99999)
	s.TimerStart, s.TimerEnd, s.TimerShow = "bogus", "bogus", "bogus"
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatalf("quiz: %v", err)
	}
	if s.Timer != 0 || s.TimerStart != "" || s.TimerEnd != "" || s.TimerShow != "" {
		t.Fatalf("quiz kept countdown fields: %+v", s)
	}
	q := timerSlide(Quiz, 30)
	q.TimeLimit = 42
	if err := NormalizeSlide(&q, 0); err != nil || q.TimeLimit != 42 {
		t.Fatalf("quiz time limit changed: %d %v", q.TimeLimit, err)
	}
}

func TestCountdown_BoundaryContentSlides(t *testing.T) {
	// Content, leaderboard and Q&A slides can carry a countdown now.
	for _, ty := range []SlideType{Content, Leaderboard, QA} {
		for _, v := range []int{0, MinTimer, MaxTimer} {
			s := timerSlide(ty, v)
			if err := NormalizeSlide(&s, 0); err != nil || s.Timer != v {
				t.Fatalf("%s timer %d: %v (got %d)", ty, v, err, s.Timer)
			}
		}
		for _, v := range []int{-5, MinTimer - 1, MaxTimer + 1} {
			s := timerSlide(ty, v)
			if err := NormalizeSlide(&s, 1); !IsValidation(err) || !strings.Contains(err.Error(), "slides[1].timer") {
				t.Fatalf("%s timer %d accepted: %v", ty, v, err)
			}
		}
	}
}

func TestCountdown_LogicOptionsAndDefaults(t *testing.T) {
	cases := []struct {
		ty                 SlideType
		start, end, show   string
		wStart, wEnd, wShw string
		locks, auto        bool
		screen, phones     bool
	}{
		{MultipleChoice, "", "", "", "", "", "", true, false, true, true},
		{MultipleChoice, "manual", "lock", "both", "", "", "", true, false, true, true},
		{MultipleChoice, "auto", "show", "screen", "auto", "show", "screen", false, true, true, false},
		{WordCloud, "auto", "lock", "phones", "auto", "", "phones", true, true, false, true},
		// Content slides only show the clock: lock and show both store "".
		{Content, "auto", "lock", "", "auto", "", "", false, true, true, true},
		{Content, "", "show", "phones", "", "", "phones", false, false, false, true},
	}
	for i, c := range cases {
		s := timerSlide(c.ty, 60)
		s.TimerStart, s.TimerEnd, s.TimerShow = c.start, c.end, c.show
		if err := NormalizeSlide(&s, 0); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if s.TimerStart != c.wStart || s.TimerEnd != c.wEnd || s.TimerShow != c.wShw {
			t.Fatalf("case %d: stored %q %q %q", i, s.TimerStart, s.TimerEnd, s.TimerShow)
		}
		if s.TimerLocks() != c.locks || s.TimerAuto() != c.auto || s.TimerOnScreen() != c.screen || s.TimerOnPhones() != c.phones {
			t.Fatalf("case %d: locks=%v auto=%v screen=%v phones=%v", i, s.TimerLocks(), s.TimerAuto(), s.TimerOnScreen(), s.TimerOnPhones())
		}
	}
	// Without a countdown the options are dropped.
	s := timerSlide(OpenText, 0)
	s.TimerStart, s.TimerEnd, s.TimerShow = "auto", "show", "phones"
	if err := NormalizeSlide(&s, 0); err != nil || s.TimerStart != "" || s.TimerEnd != "" || s.TimerShow != "" {
		t.Fatalf("options without a countdown: %+v %v", s, err)
	}
	if s.HasTimer() || s.TimerLocks() || s.TimerOnScreen() || s.TimerOnPhones() || s.TimerAuto() {
		t.Fatal("a slide without a countdown has none")
	}
}

func TestCountdown_SecurityRejectsUnknownOptions(t *testing.T) {
	for _, c := range []struct{ field, start, end, show string }{
		{"timer_start", "later", "", ""},
		{"timer_start", "AUTO", "", ""},
		{"timer_end", "", "explode", ""},
		{"timer_end", "", "<script>", ""},
		{"timer_show", "", "", "everywhere"},
		{"timer_show", "", "", " both"},
	} {
		for _, ty := range []SlideType{MultipleChoice, Content} {
			s := timerSlide(ty, 60)
			s.TimerStart, s.TimerEnd, s.TimerShow = c.start, c.end, c.show
			err := NormalizeSlide(&s, 2)
			if !IsValidation(err) || !strings.Contains(err.Error(), "slides[2]."+c.field) {
				t.Fatalf("%s %+v accepted: %v", ty, c, err)
			}
		}
	}
}

func TestCountdown_LogicOldDecksLoadUnchanged(t *testing.T) {
	// A deck saved before the options existed loads and saves byte for byte.
	in := `{"type":"word_cloud","title":"Q","timer":30}`
	var s Slide
	if err := json.Unmarshal([]byte(in), &s); err != nil {
		t.Fatal(err)
	}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(s)
	for _, k := range []string{"timer_start", "timer_end", "timer_show"} {
		if strings.Contains(string(j), k) {
			t.Fatalf("defaults must be omitted: %s", j)
		}
	}
	if !s.TimerLocks() || s.TimerAuto() || !s.TimerOnScreen() || !s.TimerOnPhones() {
		t.Fatalf("old timer semantics changed: %+v", s)
	}
}

func TestHiddenTimer_LogicYAMLAndJSONRoundTrip(t *testing.T) {
	p := Presentation{Title: "Deck", Slides: []Slide{
		{Type: WordCloud, Title: "Words", Hidden: true, Timer: 45, TimerStart: "auto", TimerEnd: "show", TimerShow: "phones"},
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
	if b := back.Slides[0]; b.TimerStart != "auto" || b.TimerEnd != "show" || b.TimerShow != "phones" {
		t.Fatalf("countdown options lost: %+v", b)
	}
	if !back.Slides[0].Hidden || back.Slides[0].Timer != 45 || !back.Slides[1].Hidden || back.Slides[2].Hidden {
		t.Fatalf("round trip = %+v", back.Slides)
	}
	j, _ := json.Marshal(p.Slides[2])
	if strings.Contains(string(j), "hidden") || strings.Contains(string(j), "timer") {
		t.Fatalf("defaults must be omitted: %s", j)
	}
}
