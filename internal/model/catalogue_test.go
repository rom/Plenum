package model

import (
	"strings"
	"testing"
)

func TestCatalogue_SourceAndDraw(t *testing.T) {
	ok := []*Slide{
		{Source: nil},
		{Source: &SlideSource{Item: "abcdefgh12345678", Version: 1}},
		{Source: &SlideSource{Item: "abcdefgh12345678", Version: MaxItemVersions, Index: MaxSlides - 1, Draw: true}},
	}
	f := func(s string) string { return "slides[0]." + s }
	for _, s := range ok {
		if err := normalizeSource(s, f); err != nil {
			t.Errorf("%+v: %v", s.Source, err)
		}
	}
	for _, src := range []SlideSource{
		{Item: "../etc", Version: 1}, {Item: "", Version: 1},
		{Item: "abcdefgh12345678", Version: 0}, {Item: "abcdefgh12345678", Version: MaxItemVersions + 1},
		{Item: "abcdefgh12345678", Version: 1, Index: -1}, {Item: "abcdefgh12345678", Version: 1, Index: MaxSlides},
	} {
		src := src
		if err := normalizeSource(&Slide{Source: &src}, f); !IsValidation(err) {
			t.Errorf("%+v: %v", src, err)
		}
	}

	st := &Settings{Draw: &Draw{Enabled: true, Tags: []string{" Geo ", "geo"}}}
	if err := normalizeDraw(st); err != nil || st.Draw.Count != 5 || len(st.Draw.Tags) != 1 || st.Draw.Tags[0] != "geo" {
		t.Fatalf("%+v %v", st.Draw, err)
	}
	empty := &Settings{Draw: &Draw{Tags: []string{}}}
	if err := normalizeDraw(empty); err != nil || empty.Draw.Tags != nil {
		t.Fatalf("%+v %v", empty.Draw, err)
	}
	if err := normalizeDraw(&Settings{}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []Draw{
		{Source: "bad id!"}, {Count: -1}, {Count: MaxDrawCount + 1}, {Difficulty: -1}, {Difficulty: MaxDifficulty + 1},
		{Tags: []string{"a", "b", "c", "d", "e", "f"}}, {Tags: []string{strings.Repeat("x", 500)}},
	} {
		d := d
		if err := normalizeDraw(&Settings{Draw: &d}); !IsValidation(err) {
			t.Errorf("%+v: %v", d, err)
		}
	}
	if DrawnSlideID("abc", 2) != "dr_abc_2" || !ValidID(DrawnSlideID("abcdefgh12345678", 49)) {
		t.Fatal(DrawnSlideID("abc", 2))
	}
}
