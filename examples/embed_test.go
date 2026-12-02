package examples

import (
	"testing"
	"testing/fstest"

	"github.com/rom/plenum/internal/model"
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
