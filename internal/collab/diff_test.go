package collab

import (
	"reflect"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func diffDeck(ids ...string) *model.Presentation {
	p := &model.Presentation{Title: "Deck", Settings: model.Settings{Theme: "light"}}
	for _, id := range ids {
		p.Slides = append(p.Slides, model.Slide{ID: id, Type: model.Content, Title: "Slide " + id})
	}
	return p
}

func TestCompare_LogicNoChange(t *testing.T) {
	a := diffDeck("a", "b", "c")
	d := Compare(a, Clone(a))
	if d.Summary.Any() || len(d.Slides) != 0 || len(d.SettingKeys) != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestCompare_LogicAddRemoveChangeMove(t *testing.T) {
	old := diffDeck("a", "b", "c", "d")
	cur := diffDeck("d", "a", "c", "e")
	cur.Slides[2].Title = "Changed"
	cur.Title = "New title"
	cur.Settings.Theme = "dark"
	d := Compare(old, cur)
	want := DiffSummary{Added: 1, Removed: 1, Changed: 1, Moved: 1, Settings: true, Title: true}
	if d.Summary != want {
		t.Fatalf("summary %+v", d.Summary)
	}
	if !reflect.DeepEqual(d.SettingKeys, []string{"theme"}) || d.OldTitle != "Deck" || d.NewTitle != "New title" {
		t.Fatalf("%+v", d)
	}
	got := map[string]SlideDiff{}
	for _, s := range d.Slides {
		got[s.ID] = s
	}
	if s := got["d"]; s.Kind != DiffMoved || s.From != 4 || s.To != 1 {
		t.Fatalf("moved %+v", s)
	}
	if s := got["c"]; s.Kind != DiffChanged || s.From != 3 || s.To != 3 || s.Moved || s.Title != "Changed" {
		t.Fatalf("changed %+v", s)
	}
	if s := got["e"]; s.Kind != DiffAdded || s.From != 0 || s.To != 4 {
		t.Fatalf("added %+v", s)
	}
	if s := got["b"]; s.Kind != DiffRemoved || s.From != 2 || s.To != 0 {
		t.Fatalf("removed %+v", s)
	}
	if _, ok := got["a"]; ok || len(d.Slides) != 4 {
		t.Fatalf("unchanged slide listed: %+v", d.Slides)
	}
	// Removed slides come last.
	if d.Slides[len(d.Slides)-1].Kind != DiffRemoved {
		t.Fatalf("order %+v", d.Slides)
	}
}

func TestCompare_LogicChangedAndMoved(t *testing.T) {
	old := diffDeck("a", "b", "c")
	cur := diffDeck("c", "a", "b")
	cur.Slides[0].Body = "more"
	d := Compare(old, cur)
	if d.Summary.Changed != 1 || d.Summary.Moved != 1 || len(d.Slides) != 1 || !d.Slides[0].Moved {
		t.Fatalf("%+v", d)
	}
}

func TestCompare_EdgeEmptyDecks(t *testing.T) {
	empty := &model.Presentation{}
	d := Compare(empty, diffDeck("a", "b"))
	if d.Summary.Added != 2 || d.Summary.Moved != 0 {
		t.Fatalf("%+v", d.Summary)
	}
	d = Compare(diffDeck("a"), empty)
	if d.Summary.Removed != 1 || d.Slides[0].From != 1 {
		t.Fatalf("%+v", d)
	}
	if d.Slides == nil || d.SettingKeys == nil {
		t.Fatal("lists must be non-nil for JSON")
	}
}

func TestCompare_EdgeReverseOrder(t *testing.T) {
	d := Compare(diffDeck("a", "b", "c", "d"), diffDeck("d", "c", "b", "a"))
	// The longest kept order is one slide: three moves explain it.
	if d.Summary.Moved != 3 || d.Summary.Changed != 0 {
		t.Fatalf("%+v", d.Summary)
	}
}

func TestSettingKeys_EdgeAddedKey(t *testing.T) {
	a := model.Settings{}
	b := model.Settings{QAEnabled: true}
	keys := settingKeys(a, b)
	if len(keys) != 1 {
		t.Fatalf("%v", keys)
	}
	if len(settingKeys(b, a)) != 1 {
		t.Fatal("reverse")
	}
}
