package model

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalize_AllThemesAndFonts(t *testing.T) {
	for _, th := range Themes {
		for _, f := range Fonts {
			p := &Presentation{Title: "x", Settings: Settings{Theme: th, Font: f}}
			if err := Normalize(p); err != nil {
				t.Fatalf("theme %s font %s: %v", th, f, err)
			}
		}
	}
	// Ids stored by earlier versions must keep working.
	for _, f := range []string{"inter", "atkinson", "fraunces", "space", "system", "mono", "lora", "playfair", "orbitron", "caveat", "lexend", "plexmono"} {
		if !oneOf(f, Fonts) {
			t.Errorf("font %s missing", f)
		}
	}
	for _, th := range []string{"professional", "executive", "corporate", "minimal", "academic", "technical", "artisan", "studio",
		"gallery", "playful", "bold", "elegant", "classic", "retro", "futuristic", "cinematic", "organic"} {
		if !oneOf(th, Themes) {
			t.Errorf("theme %s missing", th)
		}
	}
	if len(Fonts) < 18 {
		t.Fatalf("want at least 18 fonts, have %d", len(Fonts))
	}
}

func opts(labels ...string) []Option {
	out := make([]Option, len(labels))
	for i, l := range labels {
		out[i] = Option{ID: fmt.Sprintf("o%d", i), Label: l}
	}
	return out
}

func valid() *Presentation {
	return &Presentation{Title: "Deck", Slides: []Slide{
		{Type: MultipleChoice, Title: "Q?", Options: opts("A", "B")},
		{Type: WordCloud, Title: "Words"},
		{Type: OpenText, Title: "Open"},
		{Type: Scale, Title: "Scale", Options: opts("S1")},
		{Type: Ranking, Title: "Rank", Options: opts("A", "B", "C")},
		{Type: Quiz, Title: "Quiz", Options: opts("A", "B"), Correct: []string{"o1"}},
		{Type: Leaderboard},
		{Type: QA},
		{Type: Content, Title: "Hi"},
	}}
}

func TestSlideType(t *testing.T) {
	inter := map[SlideType]bool{MultipleChoice: true, WordCloud: true, OpenText: true, Scale: true, Ranking: true, Quiz: true,
		Points: true, Number: true, Matrix: true, Pin: true, Form: true, ImageChoice: true, Slider: true,
		YesNo: true, NPS: true, FillBlanks: true, Categorize: true,
		QuadrantNotes: true, Prediction: true, BeforeAfter: true, BestWorst: true, Pairwise: true,
		Crossword: true, Bingo: true, WordSearch: true, Jigsaw: true, Sudoku: true, Nonogram: true}
	for _, st := range SlideTypes {
		if !st.Valid() {
			t.Errorf("%s invalid", st)
		}
		if st.Interactive() != inter[st] {
			t.Errorf("%s interactive=%v", st, st.Interactive())
		}
	}
	if SlideType("nope").Valid() || SlideType("").Interactive() {
		t.Fatal("unknown type")
	}
}

func TestNormalize_Defaults(t *testing.T) {
	p := valid()
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	s := p.Settings
	if s.Theme != "light" || s.Font != "inter" || s.Frame != "none" || s.Layout != "classic" || s.Pace != "presenter" || s.Language != "en" || s.Profanity != "inherit" {
		t.Fatalf("settings defaults: %+v", s)
	}
	mc, wc, ot, sc, qz := p.Slides[0], p.Slides[1], p.Slides[2], p.Slides[3], p.Slides[5]
	if mc.Chart != "bars" || mc.MaxChoices != 1 {
		t.Error("mc defaults")
	}
	if wc.MaxEntries != 3 || wc.MaxLength != 25 {
		t.Error("wc defaults")
	}
	if ot.MaxEntries != 3 || ot.MaxLength != 280 {
		t.Error("open defaults")
	}
	if sc.ScaleMin != 1 || sc.ScaleMax != 5 {
		t.Error("scale defaults")
	}
	if qz.TimeLimit != 20 || qz.Points != 1000 || qz.MaxChoices != 1 {
		t.Error("quiz defaults")
	}
	for _, sl := range p.Slides {
		if !ValidID(sl.ID) {
			t.Errorf("slide id %q", sl.ID)
		}
	}
	if s, i := p.SlideByID(p.Slides[2].ID); s == nil || i != 2 {
		t.Error("SlideByID")
	}
	if s, i := p.SlideByID("missing"); s != nil || i != -1 {
		t.Error("SlideByID missing")
	}
}

func TestNormalize_ClearsIrrelevantFields(t *testing.T) {
	p := &Presentation{Title: "x", Slides: []Slide{{Type: WordCloud, Title: "w", Options: opts("a"), Correct: []string{"o0"},
		TimeLimit: 5, Points: 9, ScaleMin: 1, ScaleMax: 3, MultiSelect: true, MaxChoices: 3}}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	s := p.Slides[0]
	if s.Options != nil || s.Correct != nil || s.TimeLimit != 0 || s.Points != 0 || s.ScaleMax != 0 || s.MultiSelect || s.MaxChoices != 0 {
		t.Fatalf("not cleared: %+v", s)
	}
}

func TestNormalize_MultiSelect(t *testing.T) {
	s := Slide{Type: MultipleChoice, Title: "q", Options: opts("a", "b", "c"), MultiSelect: true}
	if err := NormalizeSlide(&s, 0); err != nil || s.MaxChoices != 3 {
		t.Fatalf("%v %d", err, s.MaxChoices)
	}
	s = Slide{Type: MultipleChoice, Title: "q", Options: opts("a", "b", "c"), MultiSelect: true, MaxChoices: 99}
	if err := NormalizeSlide(&s, 0); err != nil || s.MaxChoices != 3 {
		t.Fatalf("clamp hi %d", s.MaxChoices)
	}
	s = Slide{Type: MultipleChoice, Title: "q", Options: opts("a", "b", "c"), MultiSelect: true, MaxChoices: -4}
	if err := NormalizeSlide(&s, 0); err != nil || s.MaxChoices != 1 {
		t.Fatalf("clamp lo %d", s.MaxChoices)
	}
}

func TestNormalize_BoundaryValue(t *testing.T) {
	// Quiz time limit clamps to [5,300]; points to [10,10000].
	for in, want := range map[int]int{1: 5, 5: 5, 300: 300, 301: 300, 0: 20} {
		s := Slide{Type: Quiz, Title: "q", Options: opts("a", "b"), Correct: []string{"o0"}, TimeLimit: in}
		if err := NormalizeSlide(&s, 0); err != nil || s.TimeLimit != want {
			t.Errorf("time %d -> %d want %d", in, s.TimeLimit, want)
		}
	}
	// Slide count limit.
	p := &Presentation{Title: "x", Slides: make([]Slide, MaxSlides)}
	for i := range p.Slides {
		p.Slides[i] = Slide{Type: Content}
	}
	if err := Normalize(p); err != nil {
		t.Fatalf("max slides rejected: %v", err)
	}
	p.Slides = append(p.Slides, Slide{Type: Content})
	if err := Normalize(p); err == nil {
		t.Fatal("too many slides accepted")
	}
	// Option count limit.
	s := Slide{Type: MultipleChoice, Title: "q", Options: opts(strings.Split(strings.Repeat("x,", MaxOptions), ",")[:MaxOptions]...)}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
	s.Options = append(s.Options, Option{Label: "extra"})
	if err := NormalizeSlide(&s, 0); err == nil {
		t.Fatal("too many options accepted")
	}
	// Scale ranges.
	for _, r := range [][2]int{{0, 10}, {1, 2}} {
		s := Slide{Type: Scale, Title: "s", Options: opts("a"), ScaleMin: r[0], ScaleMax: r[1]}
		if err := NormalizeSlide(&s, 0); err != nil {
			t.Errorf("scale %v: %v", r, err)
		}
	}
	for _, r := range [][2]int{{2, 5}, {1, 11}, {1, 1}, {-1, 5}, {0, 1}} {
		s := Slide{Type: Scale, Title: "s", Options: opts("a"), ScaleMin: r[0], ScaleMax: r[1]}
		if err := NormalizeSlide(&s, 0); err == nil {
			t.Errorf("scale %v accepted", r)
		}
	}
}

func TestNormalize_Negative(t *testing.T) {
	cases := map[string]*Presentation{
		"no title":       {Title: "  "},
		"theme":          {Title: "x", Settings: Settings{Theme: "neon"}},
		"font":           {Title: "x", Settings: Settings{Font: "comic"}},
		"frame":          {Title: "x", Settings: Settings{Frame: "gold"}},
		"layout":         {Title: "x", Settings: Settings{Layout: "diagonal"}},
		"pace":           {Title: "x", Settings: Settings{Pace: "fast"}},
		"lang":           {Title: "x", Settings: Settings{Language: "de"}},
		"profanity":      {Title: "x", Settings: Settings{Profanity: "loud"}},
		"color":          {Title: "x", Settings: Settings{PrimaryColor: "blue"}},
		"accent":         {Title: "x", Settings: Settings{AccentColor: "#12345"}},
		"bg":             {Title: "x", Settings: Settings{Background: "javascript:alert(1)"}},
		"logo":           {Title: "x", Settings: Settings{Logo: "http://insecure/x.png"}},
		"type":           {Title: "x", Slides: []Slide{{Type: "poll"}}},
		"bad id":         {Title: "x", Slides: []Slide{{ID: "has space", Type: Content}}},
		"dup slide":      {Title: "x", Slides: []Slide{{ID: "a", Type: Content}, {ID: "a", Type: Content}}},
		"image":          {Title: "x", Slides: []Slide{{Type: Content, Image: "data:image/png;base64,AAA"}}},
		"chart":          {Title: "x", Slides: []Slide{{Type: MultipleChoice, Title: "q", Options: opts("a"), Chart: "radar"}}},
		"no options":     {Title: "x", Slides: []Slide{{Type: MultipleChoice, Title: "q"}}},
		"empty label":    {Title: "x", Slides: []Slide{{Type: MultipleChoice, Title: "q", Options: []Option{{Label: " "}}}}},
		"dup option":     {Title: "x", Slides: []Slide{{Type: MultipleChoice, Title: "q", Options: []Option{{ID: "a", Label: "1"}, {ID: "a", Label: "2"}}}}},
		"opt id":         {Title: "x", Slides: []Slide{{Type: MultipleChoice, Title: "q", Options: []Option{{ID: "../", Label: "1"}}}}},
		"opt image":      {Title: "x", Slides: []Slide{{Type: MultipleChoice, Title: "q", Options: []Option{{Label: "1", Image: "ftp://x"}}}}},
		"no question":    {Title: "x", Slides: []Slide{{Type: OpenText, Title: ""}}},
		"quiz 1 option":  {Title: "x", Slides: []Slide{{Type: Quiz, Title: "q", Options: opts("a"), Correct: []string{"o0"}}}},
		"quiz no answer": {Title: "x", Slides: []Slide{{Type: Quiz, Title: "q", Options: opts("a", "b")}}},
		"quiz bad ans":   {Title: "x", Slides: []Slide{{Type: Quiz, Title: "q", Options: opts("a", "b"), Correct: []string{"zz"}}}},
		"quiz dup ans":   {Title: "x", Slides: []Slide{{Type: Quiz, Title: "q", Options: opts("a", "b"), Correct: []string{"o0", "o0"}}}},
		"ranking 1":      {Title: "x", Slides: []Slide{{Type: Ranking, Title: "q", Options: opts("a")}}},
		"scale none":     {Title: "x", Slides: []Slide{{Type: Scale, Title: "q"}}},
	}
	for name, p := range cases {
		err := Normalize(p)
		if err == nil {
			t.Errorf("%s: expected error", name)
			continue
		}
		if !IsValidation(err) {
			t.Errorf("%s: not a validation error: %v", name, err)
		}
		var ve *ValidationError
		if errors.As(err, &ve) && (ve.Field == "" || ve.Error() == "") {
			t.Errorf("%s: empty field", name)
		}
	}
	if IsValidation(errors.New("x")) {
		t.Fatal("plain error is not validation")
	}
}

func TestNormalize_ImageOnlyOption(t *testing.T) {
	s := Slide{Type: MultipleChoice, Title: "q", Options: []Option{{Image: "/media/abc"}, {Image: "https://img.example/x.png"}}}
	if err := NormalizeSlide(&s, 0); err != nil {
		t.Fatal(err)
	}
}

func TestValidMediaRef(t *testing.T) {
	ok := []string{"", "/media/abc_DEF-1", "https://example.com/a.png", "/static/bg/forest.jpg"}
	bad := []string{"/media/", "/media/../etc", "http://x/a", "https://", "https://user:pw@x/a", "javascript:alert(1)",
		"/static/", "/static/../x", "https://x/a b", "https://x/\"onerror", strings.Repeat("a", MaxURLLength+1), "relative.png", "//evil.com/x"}
	for _, s := range ok {
		if !ValidMediaRef(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range bad {
		if ValidMediaRef(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestNewID_Determinism(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 5000; i++ {
		id := NewID()
		if len(id) != 16 || !ValidID(id) || seen[id] {
			t.Fatalf("bad or duplicate id %q", id)
		}
		seen[id] = true
	}
}

func TestNormalize_Truncation(t *testing.T) {
	p := &Presentation{Title: strings.Repeat("T", 500), Slides: []Slide{{Type: Content, Title: strings.Repeat("å", 1000),
		Body: strings.Repeat("b", 9000), Notes: strings.Repeat("n", 9000)}}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	if utf8.RuneCountInString(p.Title) != MaxPresTitle || utf8.RuneCountInString(p.Slides[0].Title) != MaxTitleRunes ||
		len(p.Slides[0].Body) != MaxBodyRunes || len(p.Slides[0].Notes) != MaxNotesRunes {
		t.Fatal("truncation not applied")
	}
}

func TestNormalize_Encoding(t *testing.T) {
	p := &Presentation{Title: "Hej‮ då", Slides: []Slide{{Type: Content, Title: "a\xffb"}}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	if p.Title != "Hej då" || p.Slides[0].Title != "ab" {
		t.Fatalf("%q %q", p.Title, p.Slides[0].Title)
	}
}

func normalized(t *testing.T) *Presentation {
	p := valid()
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNormalizeAnswer_Logical(t *testing.T) {
	p := normalized(t)
	mc, wc, ot, sc, rk, qz, lb := &p.Slides[0], &p.Slides[1], &p.Slides[2], &p.Slides[3], &p.Slides[4], &p.Slides[5], &p.Slides[6]
	if a, err := NormalizeAnswer(mc, Answer{Choices: []string{"o1"}, Text: "ignored"}); err != nil || a.Text != "" || a.Choices[0] != "o1" {
		t.Errorf("mc %v %+v", err, a)
	}
	if a, err := NormalizeAnswer(wc, Answer{Words: []string{" Fika! ", "fika", "Kaffe"}}); err != nil || len(a.Words) != 2 || a.Words[0] != "fika" {
		t.Errorf("wc dedupe %v %+v", err, a)
	}
	if a, err := NormalizeAnswer(ot, Answer{Text: "  hello\n\n\n\nworld "}); err != nil || a.Text != "hello\n\nworld" {
		t.Errorf("open %v %q", err, a.Text)
	}
	if a, err := NormalizeAnswer(sc, Answer{Scores: map[string]int{"o0": 5}}); err != nil || a.Scores["o0"] != 5 {
		t.Errorf("scale %v", err)
	}
	if a, err := NormalizeAnswer(rk, Answer{Order: []string{"o2", "o0"}}); err != nil || len(a.Order) != 2 {
		t.Errorf("ranking partial %v", err)
	}
	if _, err := NormalizeAnswer(qz, Answer{Choices: []string{"o0"}}); err != nil {
		t.Errorf("quiz %v", err)
	}
	if _, err := NormalizeAnswer(lb, Answer{}); err == nil {
		t.Error("leaderboard accepts answers")
	}
}

func TestNormalizeAnswer_Negative(t *testing.T) {
	p := normalized(t)
	mc, wc, ot, sc, rk := &p.Slides[0], &p.Slides[1], &p.Slides[2], &p.Slides[3], &p.Slides[4]
	bad := []struct {
		s *Slide
		a Answer
	}{
		{mc, Answer{}},
		{mc, Answer{Choices: []string{"o0", "o1"}}},
		{mc, Answer{Choices: []string{"zz"}}},
		{rk, Answer{Order: []string{"o0", "o0"}}},
		{rk, Answer{Order: []string{"o0", "o1", "o2", "o3"}}},
		{sc, Answer{}},
		{sc, Answer{Scores: map[string]int{"zz": 3}}},
		{sc, Answer{Scores: map[string]int{"o0": 0}}},
		{sc, Answer{Scores: map[string]int{"o0": 6}}},
		{wc, Answer{}},
		{wc, Answer{Words: []string{"a", "b", "c", "d"}}},
		{wc, Answer{Words: []string{strings.Repeat("x", 26)}}},
		{wc, Answer{Words: []string{"!!!", "   "}}},
		{ot, Answer{Text: "   "}},
		{ot, Answer{Text: strings.Repeat("x", 280*4+65)}},
	}
	for i, c := range bad {
		if _, err := NormalizeAnswer(c.s, c.a); err == nil {
			t.Errorf("case %d accepted: %+v", i, c.a)
		}
	}
}

func TestNormalizeAnswer_Truncation(t *testing.T) {
	p := normalized(t)
	a, err := NormalizeAnswer(&p.Slides[2], Answer{Text: strings.Repeat("y", 500)})
	if err != nil || utf8.RuneCountInString(a.Text) != 280 {
		t.Fatalf("%v %d", err, len(a.Text))
	}
}

func FuzzNormalizeAnswer(f *testing.F) {
	f.Add("o0", "word", "text", 3)
	f.Add("", "", "", 0)
	f.Add("\xff", "‮", "a\nb", -1)
	f.Fuzz(func(t *testing.T, choice, word, text string, score int) {
		p := valid()
		if err := Normalize(p); err != nil {
			t.Fatal(err)
		}
		a := Answer{Choices: []string{choice}, Words: []string{word}, Text: text, Scores: map[string]int{choice: score}, Order: []string{choice}}
		for i := range p.Slides {
			out, err := NormalizeAnswer(&p.Slides[i], a)
			if err != nil {
				continue
			}
			for _, w := range out.Words {
				if !utf8.ValidString(w) || utf8.RuneCountInString(w) > p.Slides[i].MaxLength {
					t.Fatalf("bad word %q", w)
				}
			}
			if utf8.RuneCountInString(out.Text) > p.Slides[i].MaxLength && p.Slides[i].Type == OpenText {
				t.Fatal("text too long")
			}
		}
	})
}
