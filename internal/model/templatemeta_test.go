package model

import (
	"reflect"
	"strings"
	"testing"
)

func TestTemplateMetaValidate(t *testing.T) {
	ok := TemplateMeta{Category: "workshop", Tags: []string{"agile", "two-words"}, Minutes: 30}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	empty := TemplateMeta{Category: "quiz"}
	if err := empty.Validate(); err != nil || empty.Tags == nil {
		t.Fatalf("nil tags become empty: %v %v", err, empty.Tags)
	}
	many := make([]string, MaxTemplateTags+1)
	for i := range many {
		many[i] = strings.Repeat("a", i+1)
	}
	for name, m := range map[string]TemplateMeta{
		"no category":    {},
		"bad category":   {Category: "party"},
		"too many tags":  {Category: "quiz", Tags: many},
		"upper-case tag": {Category: "quiz", Tags: []string{"Agile"}},
		"spaces":         {Category: "quiz", Tags: []string{"two words"}},
		"duplicate":      {Category: "quiz", Tags: []string{"a", "a"}},
		"long tag":       {Category: "quiz", Tags: []string{strings.Repeat("a", 31)}},
		"negative":       {Category: "quiz", Minutes: -1},
		"too long":       {Category: "quiz", Minutes: MaxTemplateMinutes + 1},
	} {
		if err := m.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFacets(t *testing.T) {
	p := &Presentation{Settings: Settings{Pace: "audience"}, Slides: []Slide{
		{Type: Content},                       // 60
		{Type: WordCloud},                     // 120
		{Type: MultipleChoice, Timer: 60},     // 90
		{Type: Scale},                         // 90
		{Type: QA},                            // 300
		{Type: Content, Timer: 300},           // 330
		{Type: MultipleChoice},                // 90 (type listed once)
		{Type: Crossword},                     // 300
		{Type: Leaderboard},                   // 30
		{Type: Form},                          // 120
		{Type: Quiz, TimeLimit: 0, Timer: 99}, // 60 (quiz ignores Timer)
	}}
	f := Facets(p, 0)
	want := []string{"content", "word_cloud", "multiple_choice", "scale", "qa", "crossword", "leaderboard", "form", "quiz"}
	if !reflect.DeepEqual(f.Types, want) {
		t.Fatalf("types %v", f.Types)
	}
	if f.Slides != 11 || f.Minutes != 27 || !f.Scored || f.Anonymous || !f.SelfPaced || f.Teams {
		t.Fatalf("facets %+v", f)
	}
	if Facets(p, 45).Minutes != 45 {
		t.Fatal("declared minutes win")
	}
	anon := Facets(&Presentation{Slides: []Slide{{Type: Scale}}}, 0)
	if !anon.Anonymous || anon.Scored || anon.Minutes != 2 || anon.SelfPaced {
		t.Fatalf("anonymous survey %+v", anon)
	}
	if Facets(&Presentation{Settings: Settings{Nicknames: true}}, 0).Anonymous {
		t.Fatal("nicknames are not anonymous")
	}
	teams := Facets(&Presentation{Settings: Settings{Teams: &TeamSettings{}}}, 0)
	if !teams.Teams || teams.Anonymous || teams.Minutes != 1 || teams.Types == nil {
		t.Fatalf("teams %+v", teams)
	}
	if !ValidTemplateCategory("icebreaker") || ValidTemplateCategory("") {
		t.Fatal("categories")
	}
}
