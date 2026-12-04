package model

import (
	"math"
	"strings"
	"testing"
)

func pinQuiz(areas ...Area) Slide {
	s := quizOf(QuizPin)
	if len(areas) > 0 {
		s.Areas = areas
	}
	return s
}

func pinAt(x, y float64) Answer { return Answer{Pins: []Point{{X: x, Y: y}}} }

func TestPinQuiz_Normalize(t *testing.T) {
	s := pinQuiz(Area{X: 0.123456, Y: 0.5, W: 0.2, H: 0.1}, Area{Shape: AreaRect, X: 0.8, Y: 0.8, W: 0.2, H: 0.2})
	s.Options = []Option{{ID: "a", Label: "A"}}
	s.MaxPins, s.PartialCredit = 3, true
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	if s.Areas[0].Shape != AreaCircle || s.Areas[0].X != 0.1235 || s.Options != nil || s.MaxPins != 0 || !s.PartialCredit || s.TimeLimit != 20 {
		t.Fatalf("normalised %+v", s)
	}

	bad := []struct {
		name  string
		edit  func(*Slide)
		field string
	}{
		{"no image", func(s *Slide) { s.Image = "" }, "image"},
		{"no alt", func(s *Slide) { s.ImageAlt = "  " }, "image_alt"},
		{"no areas", func(s *Slide) { s.Areas = nil }, "areas"},
		{"too many areas", func(s *Slide) { s.Areas = make([]Area, MaxPinAreas+1) }, "areas"},
		{"shape", func(s *Slide) { s.Areas[0].Shape = "star" }, "areas[0].shape"},
		{"nan", func(s *Slide) { s.Areas[0].X = math.NaN() }, "areas[0]"},
		{"tiny", func(s *Slide) { s.Areas[0].W = 0.001 }, "areas[0]"},
		{"too big", func(s *Slide) { s.Areas[0].H = 1.5 }, "areas[0]"},
		{"outside", func(s *Slide) { s.Areas[0].X = 0.95 }, "areas[0]"},
		{"above", func(s *Slide) { s.Areas[0].Y = 0.05 }, "areas[0]"},
	}
	for _, c := range bad {
		s := pinQuiz()
		c.edit(&s)
		err := NormalizeSlide(&s, 0)
		if !IsValidation(err) || !strings.Contains(err.Error(), c.field) {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	// Areas and the alt text are dropped from other kinds and types.
	o := quizOf(QuizChoice)
	o.Areas, o.ImageAlt, o.PartialCredit = []Area{{X: 0.5, Y: 0.5, W: 0.1, H: 0.1}}, "x", true
	if err := NormalizeSlide(&o, 0); err != nil || o.Areas != nil || o.ImageAlt != "" || o.PartialCredit {
		t.Fatalf("other kind keeps pin settings: %v %+v", err, o)
	}
	pin := Slide{Type: Pin, Title: "Where?", Areas: []Area{{X: 0.5, Y: 0.5, W: 0.1, H: 0.1}}}
	if err := NormalizeSlide(&pin, 0); err != nil || pin.Areas != nil {
		t.Fatalf("pin poll keeps areas: %v %+v", err, pin)
	}
}

func TestPinQuiz_Answer(t *testing.T) {
	s := pinQuiz()
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	a, err := NormalizeAnswer(&s, Answer{Pins: []Point{{X: 0.123456, Y: 1}}, Text: "ignored", Choices: []string{"a"}})
	if err != nil || len(a.Pins) != 1 || a.Pins[0].X != 0.1235 || a.Text != "" || a.Choices != nil {
		t.Fatalf("answer %+v %v", a, err)
	}
	for name, bad := range map[string]Answer{
		"none":     {},
		"two pins": {Pins: []Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}},
		"negative": pinAt(-0.01, 0.5),
		"over one": pinAt(0.5, 1.0001),
		"nan":      pinAt(math.NaN(), 0.5),
		"inf":      pinAt(0.5, math.Inf(1)),
	} {
		if _, err := NormalizeAnswer(&s, bad); !IsValidation(err) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
}

func TestPinQuiz_Scoring(t *testing.T) {
	circle := Area{Shape: AreaCircle, X: 0.3, Y: 0.3, W: 0.2, H: 0.4}
	rect := Area{Shape: AreaRect, X: 0.75, Y: 0.75, W: 0.2, H: 0.1}
	s := pinQuiz(circle, rect)
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		p    Answer
		want float64
	}{
		{"circle centre", pinAt(0.3, 0.3), 1},
		{"circle edge x", pinAt(0.4, 0.3), 1},
		{"circle edge y", pinAt(0.3, 0.5), 1},
		{"outside the ellipse, inside its box", pinAt(0.39, 0.48), 0},
		{"rect corner", pinAt(0.85, 0.8), 1},
		{"rect edge", pinAt(0.65, 0.7), 1},
		{"just outside the rect", pinAt(0.8501, 0.75), 0},
		{"far away", pinAt(0, 1), 0},
		{"no pin", Answer{}, 0},
		{"two pins", Answer{Pins: []Point{{X: 0.3, Y: 0.3}, {X: 0.3, Y: 0.3}}}, 0},
	}
	for _, c := range cases {
		if got := QuizCredit(&s, c.p); got != c.want {
			t.Errorf("%s: credit %v, want %v", c.name, got, c.want)
		}
		if QuizCorrect(&s, c.p) != (c.want == 1) {
			t.Errorf("%s: correct mismatch", c.name)
		}
	}
	if s.PinArea(Point{X: 0.75, Y: 0.75}) != 1 || s.PinArea(Point{X: 0.3, Y: 0.3}) != 0 || s.PinArea(Point{}) != -1 {
		t.Fatal("PinArea")
	}

	// Partial credit falls off linearly over a quarter of the image.
	s.PartialCredit = true
	if got := QuizCredit(&s, pinAt(0.9750, 0.75)); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("half way: %v", got)
	}
	if got := QuizCredit(&s, pinAt(0.3, 0.6)); math.Abs(got-0.6) > 1e-9 {
		t.Errorf("below the circle: %v", got)
	}
	if got := QuizCredit(&s, pinAt(0, 1)); got != 0 {
		t.Errorf("far away with partial credit: %v", got)
	}
	if got := QuizCredit(&s, pinAt(0.75, 0.75)); got != 1 {
		t.Errorf("inside with partial credit: %v", got)
	}
	// Without areas nothing is correct.
	empty := Slide{Type: Quiz, QuizKind: QuizPin}
	if QuizCredit(&empty, pinAt(0.5, 0.5)) != 0 {
		t.Fatal("credit without areas")
	}
}

func TestPinQuiz_Geometry(t *testing.T) {
	r := Area{Shape: AreaRect, X: 0.5, Y: 0.5, W: 0.2, H: 0.2}
	if d := r.Distance(Point{X: 0.9, Y: 0.9}); math.Abs(d-math.Hypot(0.3, 0.3)) > 1e-9 {
		t.Errorf("rect corner distance %v", d)
	}
	if d := r.Distance(Point{X: 0.5, Y: 0.5}); d != 0 {
		t.Errorf("inside distance %v", d)
	}
	c := Area{Shape: AreaCircle, X: 0.5, Y: 0.5, W: 0.2, H: 0.2}
	if d := c.Distance(Point{X: 0.8, Y: 0.5}); math.Abs(d-0.2) > 1e-9 {
		t.Errorf("circle distance %v", d)
	}
	flat := Area{Shape: AreaCircle, X: 0.5, Y: 0.5}
	if flat.Contains(Point{X: 0.5, Y: 0.5}) || math.Abs(flat.Distance(Point{X: 0.8, Y: 0.9})-0.5) > 1e-9 {
		t.Error("degenerate circle")
	}
}

func TestPinQuiz_Text(t *testing.T) {
	s := pinQuiz()
	if got := QuizAnswerText(&s, pinAt(0.4213, 0.17)); got != "x 42.1 %, y 17 %" {
		t.Fatalf("answer text %q", got)
	}
	if got := AreaText(Area{Shape: AreaRect, X: 0.5, Y: 0.25, W: 0.1, H: 0.2}); got != "rect at x 50 %, y 25 % (10 × 20 %)" {
		t.Fatalf("area text %q", got)
	}
}
