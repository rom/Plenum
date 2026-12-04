package model

import (
	"strings"
	"testing"
)

func quizOf(kind string) Slide {
	s := Slide{Type: Quiz, Title: "Q", QuizKind: kind}
	switch kind {
	case QuizChoice:
		s.Options = []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}
		s.Correct = []string{"a"}
	case QuizTrueFalse:
		s.Correct = []string{TrueID}
	case QuizTypeAnswer:
		s.Accepted = []string{"Stockholm", " stockholm ", "Sthlm"}
	case QuizGraded:
		s.Accepted = []string{"Photosynthesis"}
	case QuizOrder:
		s.Options = []Option{{ID: "a", Label: "1"}, {ID: "b", Label: "2"}, {ID: "c", Label: "3"}, {ID: "d", Label: "4"}}
	case QuizNumber:
		s.MinValue, s.MaxValue, s.Step, s.CorrectValue = 0, 100, 1, fp(40)
	case QuizMatch:
		s.Options = []Option{{ID: "a", Label: "Sweden", Match: "Stockholm"}, {ID: "b", Label: "Norway", Match: "Oslo"}, {ID: "c", Label: "Finland", Match: "Helsinki"}}
	case QuizCategorize:
		s.Categories = []Option{{ID: "m", Label: "Mammal"}, {ID: "b", Label: "Bird"}}
		s.Options = []Option{{ID: "x", Label: "Cat", Match: "m"}, {ID: "y", Label: "Owl", Match: "b"}, {ID: "z", Label: "Dog", Match: "m"}}
	case QuizPin:
		s.Image, s.ImageAlt = "/media/abcdefgh", "A map of the Nordic countries"
		s.Areas = []Area{{Shape: AreaCircle, X: 0.5, Y: 0.4, W: 0.2, H: 0.2}}
	}
	return s
}

func TestQuizKinds_Normalize(t *testing.T) {
	for _, k := range QuizKinds {
		if k == "choice" {
			k = QuizChoice
		}
		s := quizOf(k)
		if err := NormalizeSlide(&s, 0); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		if s.TimeLimit == 0 || s.Points != 1000 {
			t.Errorf("%s: defaults not applied: %+v", k, s)
		}
	}
	s := Slide{Type: Quiz, Title: "Q", QuizKind: "choice", Options: []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"b"}}
	if err := NormalizeSlide(&s, 0); err != nil || s.QuizKind != "" {
		t.Fatalf("choice alias: %v %q", err, s.QuizKind)
	}
}

func TestQuizKinds_NormalizeDetails(t *testing.T) {
	tf := quizOf(QuizTrueFalse)
	p := &Presentation{Title: "T", Settings: Settings{Language: "sv"}, Slides: []Slide{tf}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	if got := p.Slides[0].Options; len(got) != 2 || got[0].Label != "Sant" || got[1].Label != "Falskt" {
		t.Fatalf("true/false labels: %+v", got)
	}
	ta := quizOf(QuizTypeAnswer)
	ta.Options = []Option{{ID: "x", Label: "junk"}}
	ta.PartialCredit = true
	ta.Explanation = "  Because\x00 it is.  "
	if err := NormalizeSlide(&ta, 0); err != nil {
		t.Fatal(err)
	}
	if len(ta.Accepted) != 2 || ta.Options != nil || ta.PartialCredit || ta.MaxLength != 100 || ta.Explanation != "Because it is." {
		t.Fatalf("type answer: %+v", ta)
	}
	g := quizOf(QuizGraded)
	g.Accepted = nil
	if err := NormalizeSlide(&g, 0); err != nil || g.TimeLimit != 60 || g.MaxLength != 500 {
		t.Fatalf("graded without accepted answers: %v %+v", err, g)
	}
	n := quizOf(QuizNumber)
	n.Tolerance = fp(2)
	if err := NormalizeSlide(&n, 0); err != nil || n.Tolerance == nil || n.CorrectValue == nil {
		t.Fatalf("number quiz keeps range and tolerance: %v %+v", err, n)
	}
	// Options of other kinds lose Match; other slide types lose quiz fields.
	c := quizOf(QuizChoice)
	c.Options[0].Match = "secret"
	c.Accepted = []string{"x"}
	if err := NormalizeSlide(&c, 0); err != nil || c.Options[0].Match != "" || c.Accepted != nil {
		t.Fatalf("choice cleanup: %+v", c)
	}
	mc := Slide{Type: MultipleChoice, Title: "Q", Options: []Option{{ID: "a", Label: "A", Match: "x"}}, QuizKind: QuizOrder, Explanation: "e", Shuffle: true}
	if err := NormalizeSlide(&mc, 0); err != nil || mc.QuizKind != "" || mc.Explanation != "" || mc.Options[0].Match != "" || !mc.Shuffle {
		t.Fatalf("mc cleanup: %+v", mc)
	}
	r := Slide{Type: Ranking, Title: "Q", Options: []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Shuffle: true}
	if err := NormalizeSlide(&r, 0); err != nil || r.Shuffle {
		t.Fatalf("shuffle only on choice slides: %+v", r)
	}
}

func TestQuizKinds_NormalizeInvalid(t *testing.T) {
	bad := map[string]func(*Slide){
		"unknown kind":        func(s *Slide) { s.QuizKind = "pin" },
		"tf two correct":      func(s *Slide) { s.QuizKind = QuizTrueFalse; s.Correct = []string{TrueID, FalseID} },
		"tf bogus correct":    func(s *Slide) { s.QuizKind = QuizTrueFalse; s.Correct = []string{"maybe"} },
		"type answer empty":   func(s *Slide) { s.QuizKind = QuizTypeAnswer; s.Accepted = []string{" ", "!!"} },
		"too many accepted":   func(s *Slide) { s.QuizKind = QuizTypeAnswer; s.Accepted = make([]string, MaxAccepted+1) },
		"order one item":      func(s *Slide) { *s = quizOf(QuizOrder); s.Options = s.Options[:1] },
		"order too many":      func(s *Slide) { *s = quizOf(QuizOrder); s.Options = manyOptions(MaxOrderItems + 1) },
		"number no correct":   func(s *Slide) { *s = quizOf(QuizNumber); s.CorrectValue = nil },
		"number out of range": func(s *Slide) { *s = quizOf(QuizNumber); s.CorrectValue = fp(500) },
		"match missing":       func(s *Slide) { *s = quizOf(QuizMatch); s.Options[1].Match = "" },
		"match duplicate":     func(s *Slide) { *s = quizOf(QuizMatch); s.Options[1].Match = "STOCKHOLM!" },
		"match bad options":   func(s *Slide) { *s = quizOf(QuizMatch); s.Options = s.Options[:1] },
		"cat unknown":         func(s *Slide) { *s = quizOf(QuizCategorize); s.Options[0].Match = "fish" },
		"cat one category":    func(s *Slide) { *s = quizOf(QuizCategorize); s.Categories = s.Categories[:1] },
		"cat one item":        func(s *Slide) { *s = quizOf(QuizCategorize); s.Options = s.Options[:1] },
		"choice no correct":   func(s *Slide) { *s = quizOf(QuizChoice); s.Correct = nil },
		"choice bad options":  func(s *Slide) { *s = quizOf(QuizChoice); s.Options = s.Options[:1] },
	}
	for name, mod := range bad {
		s := Slide{Type: Quiz, Title: "Q"}
		mod(&s)
		if err := NormalizeSlide(&s, 0); err == nil || !IsValidation(err) {
			t.Errorf("%s: expected validation error, got %v", name, err)
		}
	}
}

func manyOptions(n int) []Option {
	out := make([]Option, n)
	for i := range out {
		out[i] = Option{Label: strings.Repeat("x", i+1)}
	}
	return out
}

func norm(t *testing.T, s Slide) Slide {
	t.Helper()
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestQuizKinds_Answers(t *testing.T) {
	ta := norm(t, quizOf(QuizTypeAnswer))
	if a, err := NormalizeAnswer(&ta, Answer{Text: "  stockholm\n", Choices: []string{"x"}, Grade: &Grade{Status: GradeCorrect}}); err != nil || a.Text != "stockholm" || a.Choices != nil || a.Grade != nil {
		t.Fatalf("type answer: %+v %v", a, err)
	}
	for _, bad := range []Answer{{}, {Text: "   "}, {Text: strings.Repeat("x", 1000)}} {
		if _, err := NormalizeAnswer(&ta, bad); err == nil {
			t.Errorf("type answer accepted %+v", bad)
		}
	}
	g := norm(t, quizOf(QuizGraded))
	if a, err := NormalizeAnswer(&g, Answer{Text: "line one\nline two"}); err != nil || a.Text != "line one\nline two" {
		t.Fatalf("graded keeps lines: %+v %v", a, err)
	}
	o := norm(t, quizOf(QuizOrder))
	if _, err := NormalizeAnswer(&o, Answer{Order: []string{"a", "b"}}); err == nil {
		t.Fatal("partial order accepted")
	}
	if _, err := NormalizeAnswer(&o, Answer{Order: []string{"a", "b", "c", "c"}}); err == nil {
		t.Fatal("duplicate order accepted")
	}
	if a, err := NormalizeAnswer(&o, Answer{Order: []string{"d", "c", "b", "a"}}); err != nil || len(a.Order) != 4 {
		t.Fatal(err)
	}
	n := norm(t, quizOf(QuizNumber))
	if _, err := NormalizeAnswer(&n, Answer{Number: fp(101)}); err == nil {
		t.Fatal("out of range accepted")
	}
	m := norm(t, quizOf(QuizMatch))
	if _, err := NormalizeAnswer(&m, Answer{Buckets: map[string]string{"a": "b", "c": "b"}}); err == nil {
		t.Fatal("a right-hand item used twice")
	}
	if _, err := NormalizeAnswer(&m, Answer{Buckets: map[string]string{"zz": "b"}}); err == nil {
		t.Fatal("unknown left item")
	}
	if _, err := NormalizeAnswer(&m, Answer{Buckets: map[string]string{"a": "zz"}}); err == nil {
		t.Fatal("unknown right item")
	}
	if _, err := NormalizeAnswer(&m, Answer{}); err == nil {
		t.Fatal("empty match")
	}
	c := norm(t, quizOf(QuizCategorize))
	if a, err := NormalizeAnswer(&c, Answer{Buckets: map[string]string{"x": "m", "z": "m"}}); err != nil || len(a.Buckets) != 2 {
		t.Fatalf("categorize allows shared buckets: %v", err)
	}
	tf := norm(t, quizOf(QuizTrueFalse))
	if _, err := NormalizeAnswer(&tf, Answer{Choices: []string{TrueID, FalseID}}); err == nil {
		t.Fatal("two answers to true/false")
	}
}

func TestQuizCredit(t *testing.T) {
	ta := norm(t, quizOf(QuizTypeAnswer))
	cases := []struct {
		name string
		s    Slide
		a    Answer
		want float64
	}{
		{"choice right", norm(t, quizOf(QuizChoice)), Answer{Choices: []string{"a"}}, 1},
		{"choice wrong", norm(t, quizOf(QuizChoice)), Answer{Choices: []string{"b"}}, 0},
		{"choice none", norm(t, quizOf(QuizChoice)), Answer{}, 0},
		{"tf", norm(t, quizOf(QuizTrueFalse)), Answer{Choices: []string{TrueID}}, 1},
		{"typed exact", ta, Answer{Text: "STOCKHOLM"}, 1},
		{"typed alias", ta, Answer{Text: "sthlm."}, 1},
		{"typed typo strict", ta, Answer{Text: "Stokholm"}, 0},
		{"order exact", norm(t, quizOf(QuizOrder)), Answer{Order: []string{"a", "b", "c", "d"}}, 1},
		{"order wrong", norm(t, quizOf(QuizOrder)), Answer{Order: []string{"a", "b", "d", "c"}}, 0},
		{"order short", norm(t, quizOf(QuizOrder)), Answer{Order: []string{"a"}}, 0},
		{"number exact", norm(t, quizOf(QuizNumber)), Answer{Number: fp(40)}, 1},
		{"number near", norm(t, quizOf(QuizNumber)), Answer{Number: fp(50)}, 0.6},
		{"number far", norm(t, quizOf(QuizNumber)), Answer{Number: fp(90)}, 0},
		{"number none", norm(t, quizOf(QuizNumber)), Answer{}, 0},
		{"match all", norm(t, quizOf(QuizMatch)), Answer{Buckets: map[string]string{"a": "a", "b": "b", "c": "c"}}, 1},
		{"match some strict", norm(t, quizOf(QuizMatch)), Answer{Buckets: map[string]string{"a": "a", "b": "c", "c": "b"}}, 0},
		{"categorize per item", norm(t, quizOf(QuizCategorize)), Answer{Buckets: map[string]string{"x": "m", "y": "m"}}, 1.0 / 3},
		{"graded auto", norm(t, quizOf(QuizGraded)), Answer{Text: "photosynthesis"}, 1},
		{"graded other", norm(t, quizOf(QuizGraded)), Answer{Text: "light"}, 0},
	}
	for _, c := range cases {
		if got := QuizCredit(&c.s, c.a); got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("%s: credit %v, want %v", c.name, got, c.want)
		}
	}
	ta.Fuzzy = true
	if QuizCredit(&ta, Answer{Text: "Stokholm"}) != 1 || QuizCredit(&ta, Answer{Text: "Gothenburg"}) != 0 || QuizCredit(&ta, Answer{Text: ""}) != 0 {
		t.Fatal("typo tolerance")
	}
	o := norm(t, quizOf(QuizOrder))
	o.PartialCredit = true
	if got := QuizCredit(&o, Answer{Order: []string{"a", "b", "d", "c"}}); got != 0.5 {
		t.Fatalf("partial order credit %v", got)
	}
	m := norm(t, quizOf(QuizMatch))
	m.PartialCredit = true
	if got := QuizCredit(&m, Answer{Buckets: map[string]string{"a": "a", "b": "c", "c": "b"}}); got < 0.33 || got > 0.34 {
		t.Fatalf("partial match credit %v", got)
	}
	n := norm(t, quizOf(QuizNumber))
	n.Tolerance = fp(5)
	if QuizCredit(&n, Answer{Number: fp(45)}) != 1 {
		t.Fatal("tolerance gives full credit")
	}
	n.MaxValue = n.MinValue
	if QuizCredit(&n, Answer{Number: fp(90)}) != 0 {
		t.Fatal("degenerate window")
	}
	if share(0, 0, true) != 0 {
		t.Fatal("share of nothing")
	}
	if QuizCredit(&Slide{Type: Quiz, QuizKind: "bogus"}, Answer{}) != 0 {
		t.Fatal("unknown kind")
	}
}

func TestQuizCorrectAndGrades(t *testing.T) {
	g := norm(t, quizOf(QuizGraded))
	if QuizCorrect(&g, Answer{Text: "photosynthesis"}) {
		t.Fatal("graded answers are correct only once graded")
	}
	if !QuizCorrect(&g, Answer{Grade: &Grade{Status: GradeCorrect}}) {
		t.Fatal("graded correct")
	}
	c := norm(t, quizOf(QuizChoice))
	if !QuizCorrect(&c, Answer{Choices: []string{"a"}}) {
		t.Fatal("choice correct")
	}
	if gr, err := NormalizeGrade(&g, GradeCorrect, 0, ""); err != nil || gr.Points != 1000 {
		t.Fatal(gr, err)
	}
	if gr, err := NormalizeGrade(&g, GradeIncorrect, 500, " try\x00 again "); err != nil || gr.Points != 0 || gr.Comment != "try again" {
		t.Fatal(gr, err)
	}
	if gr, err := NormalizeGrade(&g, GradePartial, 400, ""); err != nil || gr.Points != 400 {
		t.Fatal(gr, err)
	}
	for _, bad := range []struct {
		st string
		p  int
	}{{GradePartial, 0}, {GradePartial, 1000}, {GradePartial, -5}, {"great", 10}, {"", 0}} {
		if _, err := NormalizeGrade(&g, bad.st, bad.p, ""); err == nil {
			t.Errorf("grade %v accepted", bad)
		}
	}
	long, _ := NormalizeGrade(&g, GradeCorrect, 0, strings.Repeat("é", 2*MaxGradeComment))
	if len([]rune(long.Comment)) != MaxGradeComment {
		t.Fatal("comment not bounded")
	}
}

func TestQuizAnswerText(t *testing.T) {
	cases := []struct {
		s    Slide
		a    Answer
		want string
	}{
		{norm(t, quizOf(QuizChoice)), Answer{Choices: []string{"b"}}, "B"},
		{norm(t, quizOf(QuizTypeAnswer)), Answer{Text: "Oslo"}, "Oslo"},
		{norm(t, quizOf(QuizOrder)), Answer{Order: []string{"b", "a", "c", "d"}}, "1. 2; 2. 1; 3. 3; 4. 4"},
		{func() Slide { s := norm(t, quizOf(QuizNumber)); s.Unit = "kg"; return s }(), Answer{Number: fp(41)}, "41 kg"},
		{norm(t, quizOf(QuizNumber)), Answer{}, ""},
		{norm(t, quizOf(QuizMatch)), Answer{Buckets: map[string]string{"a": "b"}}, "Sweden → Oslo"},
		{norm(t, quizOf(QuizCategorize)), Answer{Buckets: map[string]string{"y": "b"}}, "Owl → Bird"},
	}
	for _, c := range cases {
		if got := QuizAnswerText(&c.s, c.a); got != c.want {
			t.Errorf("%s: %q, want %q", c.s.QuizKind, got, c.want)
		}
	}
}

func TestSlideKindHelpers(t *testing.T) {
	s := Slide{Type: MultipleChoice, QuizKind: QuizOrder}
	if s.Kind() != "" || s.IsQuiz(QuizOrder) {
		t.Fatal("kind of a non-quiz slide")
	}
	if (&Slide{Type: Quiz, QuizKind: QuizNumber, MinValue: 0, MaxValue: 8}).NumberWindow() != 2 {
		t.Fatal("window")
	}
	if (&Slide{}).QuizTolerance() != 0 {
		t.Fatal("tolerance")
	}
}
