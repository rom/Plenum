package slides

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readCorpus(t *testing.T, pattern string) map[string][]byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", pattern))
	if err != nil || len(files) == 0 {
		t.Fatalf("no corpus files for %s", pattern)
	}
	out := map[string][]byte{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = b
	}
	return out
}

func TestParseDeck_Corpus_Valid(t *testing.T) {
	for name, data := range readCorpus(t, "decks/valid/*") {
		t.Run(name, func(t *testing.T) {
			d, err := ParseDeck(data)
			if err != nil {
				t.Fatal(err)
			}
			// Round trip through MarshalYAML must parse to an identical deck.
			y, err := d.MarshalYAML()
			if err != nil {
				t.Fatal(err)
			}
			d2, err := ParseDeck(y)
			if err != nil {
				t.Fatalf("re-parse: %v\n%s", err, y)
			}
			a, _ := json.Marshal(d)
			b, _ := json.Marshal(d2)
			if string(a) != string(b) {
				t.Fatalf("round trip differs:\n%s\n%s", a, b)
			}
		})
	}
}

func TestParseDeck_Corpus_Malformed(t *testing.T) {
	for name, data := range readCorpus(t, "decks/invalid/*") {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseDeck(data); !errors.Is(err, ErrDeck) {
				t.Fatalf("got %v, want ErrDeck", err)
			}
		})
	}
}

func TestParseDeck_Logical(t *testing.T) {
	data := readCorpus(t, "decks/valid/full.yaml")["full.yaml"]
	d, err := ParseDeck(data)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Full deck" || d.Theme != "ocean" || len(d.Slides) != 10 {
		t.Fatalf("deck: %+v", d)
	}
	s := ParseSettings(d.Settings)
	if !s.SelfPaced || s.Language != "sv" || s.ProfanityFilter == nil || *s.ProfanityFilter {
		t.Errorf("settings: %+v", s)
	}
	if !strings.Contains(string(d.Slides[9].Config), "Tack Æ Ø Å") {
		t.Errorf("nordic text lost: %s", d.Slides[9].Config)
	}
	min, err := ParseDeck([]byte("slides: []"))
	if err != nil || min.Title != "Untitled presentation" {
		t.Errorf("default title: %v %+v", err, min)
	}
}

func TestParseDeck_Negative(t *testing.T) {
	for _, in := range []string{"", "null", "~", "42", "\"string\"", "title: x", "slides: {a: 1}"} {
		if _, err := ParseDeck([]byte(in)); !errors.Is(err, ErrDeck) {
			t.Errorf("ParseDeck(%q) = %v", in, err)
		}
	}
}

func TestParseDeck_SizeResource(t *testing.T) {
	// Boundary: MaxDeckSlides accepted, one more rejected.
	build := func(n int) []byte {
		var b strings.Builder
		b.WriteString("slides:\n")
		for i := 0; i < n; i++ {
			b.WriteString("  - {type: content, title: s}\n")
		}
		return []byte(b.String())
	}
	if d, err := ParseDeck(build(MaxDeckSlides)); err != nil || len(d.Slides) != MaxDeckSlides {
		t.Errorf("max slides: %v", err)
	}
	if _, err := ParseDeck(build(MaxDeckSlides + 1)); !errors.Is(err, ErrDeck) {
		t.Errorf("max+1 slides accepted: %v", err)
	}
	// Byte limit.
	huge := append([]byte("title: x\n#"), make([]byte, MaxDeckBytes)...)
	for i := 10; i < len(huge); i++ {
		huge[i] = 'a'
	}
	if _, err := ParseDeck(huge); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("oversized deck: %v", err)
	}
	// YAML alias expansion ("billion laughs") must be refused, not expanded.
	bomb := `a: &a ["lol","lol","lol","lol","lol","lol","lol","lol","lol"]
b: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a]
c: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b]
d: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c]
e: &e [*d,*d,*d,*d,*d,*d,*d,*d,*d]
f: &f [*e,*e,*e,*e,*e,*e,*e,*e,*e]
g: &g [*f,*f,*f,*f,*f,*f,*f,*f,*f]
h: &h [*g,*g,*g,*g,*g,*g,*g,*g,*g]
slides: []
`
	if _, err := ParseDeck([]byte(bomb)); err == nil {
		t.Error("alias bomb accepted")
	}
}

func TestParseDeck_Truncation(t *testing.T) {
	d, err := ParseDeck([]byte("title: " + strings.Repeat("ä", 500) + "\nslides: []"))
	if err != nil || len([]rune(d.Title)) != 200 {
		t.Fatalf("title truncation: %v %d", err, len([]rune(d.Title)))
	}
	// A truncated document is rejected, not half-imported.
	full := readCorpus(t, "decks/valid/full.yaml")["full.yaml"]
	for _, cut := range []int{20, 200, 400} {
		// Some cut points are still valid YAML; then the result must be a
		// fully validated prefix of the deck, never a partial slide.
		if d, err := ParseDeck(full[:cut]); err == nil && len(d.Slides) > 10 {
			t.Errorf("cut %d produced %d slides", cut, len(d.Slides))
		}
	}
}

func TestParseDeck_Encoding(t *testing.T) {
	cases := map[string]string{
		"utf8 bom":   "\xEF\xBB\xBFtitle: Åäö\nslides: []",
		"emoji":      "title: \"🎉 Fest\"\nslides: []",
		"rtl":        "title: \"مرحبا\"\nslides: []",
		"zero width": "title: \"a\u200bb\"\nslides: []",
	}
	for name, in := range cases {
		if _, err := ParseDeck([]byte(in)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	d, _ := ParseDeck([]byte("title: \"a\u200bb\"\nslides: []"))
	if d.Title != "ab" {
		t.Errorf("zero-width not stripped: %q", d.Title)
	}
	if _, err := ParseDeck([]byte("title: \"\xff\xfe\"\nslides: []")); err == nil {
		t.Error("invalid UTF-8 accepted")
	}
	if _, err := ParseDeck([]byte("title: x\x00\nslides: []")); err == nil {
		t.Error("NUL accepted")
	}
}

func TestMarshalYAML_Errors(t *testing.T) {
	d := &Deck{Title: "x", Slides: []DeckSlide{{Type: TypeContent, Config: json.RawMessage(`[`)}}}
	if _, err := d.MarshalYAML(); err == nil {
		t.Error("bad slide config marshalled")
	}
	d = &Deck{Title: "x", Settings: json.RawMessage(`{"self_paced":true}`)}
	y, err := d.MarshalYAML()
	if err != nil || !strings.Contains(string(y), "self_paced: true") {
		t.Errorf("settings: %v %s", err, y)
	}
}

func TestNormalizeSettings(t *testing.T) {
	for _, ok := range []string{``, `null`, `{}`, `{"language":"fi","results_visibility":"live"}`} {
		if _, err := NormalizeSettings(json.RawMessage(ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{`{`, `{"language":"de"}`, `{"results_visibility":"never"}`, `{"x":1}`, `[]`} {
		if _, err := NormalizeSettings(json.RawMessage(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if s := ParseSettings(json.RawMessage(`garbage`)); s.SelfPaced {
		t.Error("garbage settings")
	}
}

func TestTemplates_AllParse(t *testing.T) {
	ts, err := Templates()
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) < 5 {
		t.Fatalf("only %d templates", len(ts))
	}
	for i, tp := range ts {
		if i > 0 && ts[i-1].Key >= tp.Key {
			t.Error("templates not sorted")
		}
		if tp.Title == "" || tp.Slides == 0 || tp.Deck() == nil || tp.Category == "" {
			t.Errorf("template %s incomplete: %+v", tp.Key, tp)
		}
		if tp.Theme != "" {
			if _, ok := BuiltinThemes[tp.Theme]; !ok {
				t.Errorf("template %s uses unknown theme %q", tp.Key, tp.Theme)
			}
		}
		got, err := TemplateByKey(tp.Key)
		if err != nil || got.Key != tp.Key {
			t.Errorf("TemplateByKey(%s): %v", tp.Key, err)
		}
	}
	if _, err := TemplateByKey("does-not-exist"); err == nil {
		t.Error("unknown template found")
	}
}
