package examples

import (
	"os"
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
	langs := map[string]int{}
	ids := map[string]bool{}
	for _, e := range ex {
		if ids[e.ID] || e.ID == "" {
			t.Fatalf("bad id %q", e.ID)
		}
		ids[e.ID] = true
		langs[e.Presentation.Settings.Language]++
		for _, s := range e.Presentation.Slides {
			types[s.Type] = true
		}
	}
	for _, st := range model.SlideTypes {
		if !types[st] {
			t.Errorf("no example uses slide type %s", st)
		}
	}
	// Every audience language has at least two templates of its own.
	for _, l := range model.Langs {
		if langs[l] < 2 {
			t.Errorf("%d examples in %s, want at least 2", langs[l], l)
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
	if len(ex) < 48 {
		t.Errorf("want at least 48 templates, have %d", len(ex))
	}
}

// TestLoad_EveryThemeUsed checks that every theme is shown off by at least
// one template, so the gallery previews them all.
func TestLoad_EveryThemeUsed(t *testing.T) {
	ex, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, e := range ex {
		used[e.Presentation.Settings.Theme] = true
	}
	for _, name := range model.Themes {
		if !used[name] {
			t.Errorf("no template uses theme %s", name)
		}
	}
}

// TestLoad_DocumentedTemplates checks that the template lists in
// docs/USAGE.md and examples/README.md name every built-in template, and
// nothing else.
func TestLoad_DocumentedTemplates(t *testing.T) {
	ex, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	usage, err := os.ReadFile("../docs/USAGE.md")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, e := range ex {
		ids[e.ID] = true
		if !strings.Contains(string(usage), "| `"+e.ID+"` |") {
			t.Errorf("docs/USAGE.md does not list template %s", e.ID)
		}
		if !strings.Contains(string(readme), "(presentations/"+e.ID+".yaml)") {
			t.Errorf("examples/README.md does not list template %s", e.ID)
		}
	}
	for _, m := range regexp.MustCompile(`presentations/([a-z0-9-]+)\.yaml\)`).FindAllStringSubmatch(string(readme), -1) {
		if !ids[m[1]] {
			t.Errorf("examples/README.md links to unknown template %s", m[1])
		}
	}
}

// TestLoad_TemplateMeta checks every template's declared metadata and that
// the templates dialog's filters have something to offer.
func TestLoad_TemplateMeta(t *testing.T) {
	ex, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cats := map[string]int{}
	for _, e := range ex {
		if !model.ValidTemplateCategory(e.Meta.Category) {
			t.Errorf("%s: category %q", e.ID, e.Meta.Category)
		}
		if len(e.Meta.Tags) == 0 {
			t.Errorf("%s: no tags", e.ID)
		}
		cats[e.Meta.Category]++
	}
	for _, c := range model.TemplateCategories {
		if c != "other" && cats[c] == 0 {
			t.Errorf("no built-in template in category %s", c)
		}
	}
	good := "template: {category: quiz, tags: [a, b-c], minutes: 12}\ntitle: x\nslides: []\n"
	got, err := load(fstest.MapFS{"presentations/a.yaml": {Data: []byte(good)}})
	if err != nil || len(got) != 1 || got[0].Meta.Minutes != 12 || len(got[0].Meta.Tags) != 2 || got[0].Meta.Category != "quiz" {
		t.Fatalf("got %+v, %v", got, err)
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
	const tpl = "template: {category: quiz}\n"
	cases := map[string]string{
		"unknown field":    tpl + "title: x\ncolour: red\n",
		"syntax":           tpl + "title: [\n",
		"invalid":          tpl + "title: x\nslides:\n  - type: nope\n",
		"no title":         tpl + "slides: []\n",
		"no template":      "title: x\nslides: []\n",
		"bad category":     "template: {category: party}\ntitle: x\nslides: []\n",
		"bad tag":          "template: {category: quiz, tags: [Big Tag]}\ntitle: x\nslides: []\n",
		"bad minutes":      "template: {category: quiz, minutes: 9999}\ntitle: x\nslides: []\n",
		"unknown template": "template: {category: quiz, colour: red}\ntitle: x\nslides: []\n",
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
