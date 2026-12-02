package examples

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/theme"
)

func TestLoad_AllExamplesValid(t *testing.T) {
	ex, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(ex) < 6 {
		t.Fatalf("expected several examples, got %d", len(ex))
	}
	types := map[model.SlideType]bool{}
	langs := map[string]bool{}
	ids := map[string]bool{}
	for _, e := range ex {
		if ids[e.ID] || e.ID == "" {
			t.Fatalf("bad id %q", e.ID)
		}
		ids[e.ID] = true
		langs[e.Presentation.Settings.Language] = true
		for _, s := range e.Presentation.Slides {
			types[s.Type] = true
		}
	}
	for _, st := range model.SlideTypes {
		if !types[st] {
			t.Errorf("no example uses slide type %s", st)
		}
	}
	for _, l := range []string{"en", "sv"} {
		if !langs[l] {
			t.Errorf("no example in %s", l)
		}
	}
}

// TestLoad_StyleTemplates checks that every style theme has a matching
// template (file name prefixed with the theme) that uses the theme's
// suggested font, frame and layout and has a useful length.
func TestLoad_StyleTemplates(t *testing.T) {
	ex, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	byTheme := map[string]Example{}
	for _, e := range ex {
		if !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(e.ID) {
			t.Errorf("%s: template ids are kebab-case", e.ID)
		}
		prefix, _, _ := strings.Cut(e.ID, "-")
		if prefix == e.Presentation.Settings.Theme {
			byTheme[prefix] = e
		}
	}
	for _, name := range []string{"professional", "executive", "corporate", "minimal", "academic", "technical", "artisan", "studio",
		"gallery", "playful", "bold", "elegant", "classic", "retro", "futuristic", "cinematic", "organic"} {
		e, ok := byTheme[name]
		if !ok {
			t.Errorf("no template for style %s", name)
			continue
		}
		th, ok := theme.Get(name)
		if !ok {
			t.Fatalf("unknown theme %s", name)
		}
		s := e.Presentation.Settings
		if s.Font != th.Font || s.Frame != th.Frame || (th.Layout != "" && s.Layout != th.Layout) {
			t.Errorf("%s: uses %s/%s/%s, theme suggests %s/%s/%s", e.ID, s.Font, s.Frame, s.Layout, th.Font, th.Frame, th.Layout)
		}
		if n := len(e.Presentation.Slides); n < 5 || n > 8 {
			t.Errorf("%s: %d slides, want 5–8", e.ID, n)
		}
	}
	if len(ex) < 25 {
		t.Errorf("want at least 25 templates, have %d", len(ex))
	}
}

func TestLoad_Determinism(t *testing.T) {
	a, _ := Load()
	b, _ := Load()
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Presentation.Title != b[i].Presentation.Title {
			t.Fatal("order not deterministic")
		}
	}
}

func TestLoad_Malformed(t *testing.T) {
	cases := map[string]string{
		"unknown field": "title: x\ncolour: red\n",
		"syntax":        "title: [\n",
		"invalid":       "title: x\nslides:\n  - type: nope\n",
		"no title":      "slides: []\n",
	}
	for name, body := range cases {
		fsys := fstest.MapFS{"presentations/a.yaml": {Data: []byte(body)}}
		if _, err := load(fsys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if ex, err := load(fstest.MapFS{}); err != nil || len(ex) != 0 {
		t.Fatal("empty fs")
	}
	// Unreadable entry (a directory matching the glob).
	if _, err := load(fstest.MapFS{"presentations/d.yaml/x": {Data: []byte("x")}}); err == nil {
		t.Fatal("directory accepted")
	}
}
