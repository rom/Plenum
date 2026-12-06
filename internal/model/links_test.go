package model

import (
	"strings"
	"testing"
)

func linkDeck(links ...SlideLink) *Presentation {
	return &Presentation{Title: "Deck", Slides: []Slide{
		{Type: Content, Title: "One", Links: links},
		{Type: Content, Title: "Two"},
	}}
}

func TestLinks_Normalize(t *testing.T) {
	p := linkDeck(SlideLink{Presentation: "abc123", Slide: "s1", Label: "  Go​ there  ", Title: strings.Repeat("t", 400)},
		SlideLink{Presentation: "def456"})
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	ls := p.Slides[0].Links
	if len(ls) != 2 || ls[0].ID == "" || ls[1].ID == "" || ls[0].ID == ls[1].ID {
		t.Fatalf("ids: %+v", ls)
	}
	if ls[0].Label != "Go there" || len([]rune(ls[0].Title)) != MaxPresTitle {
		t.Fatalf("cleaned: %q %d", ls[0].Label, len([]rune(ls[0].Title)))
	}
	if p.Slides[1].Links != nil {
		t.Fatal("empty links should stay nil")
	}
	p.Slides[1].Links = []SlideLink{}
	if err := Normalize(p); err != nil || p.Slides[1].Links != nil {
		t.Fatalf("empty list: %v", err)
	}
	refs, fields := p.Refs()
	if len(refs) != 2 || refs[0] != (LinkRef{Presentation: "abc123", Slide: "s1"}) || fields[1] != "slides[0].links[1]" {
		t.Fatalf("refs: %+v %v", refs, fields)
	}
}

func TestLinks_Invalid(t *testing.T) {
	many := make([]SlideLink, MaxSlideLinks+1)
	for i := range many {
		many[i] = SlideLink{Presentation: "abc"}
	}
	for name, c := range map[string]struct {
		links []SlideLink
		field string
	}{
		"too many":      {many, "slides[0].links"},
		"no target":     {[]SlideLink{{}}, "slides[0].links[0].presentation"},
		"bad target":    {[]SlideLink{{Presentation: "a/b"}}, "slides[0].links[0].presentation"},
		"bad slide":     {[]SlideLink{{Presentation: "abc", Slide: "x y"}}, "slides[0].links[0].slide"},
		"bad id":        {[]SlideLink{{ID: "?", Presentation: "abc"}}, "slides[0].links[0].id"},
		"duplicate ids": {[]SlideLink{{ID: "l1", Presentation: "abc"}, {ID: "l1", Presentation: "def"}}, "slides[0].links[1].id"},
	} {
		err := Normalize(linkDeck(c.links...))
		ve, ok := err.(*ValidationError)
		if !ok || ve.Field != c.field {
			t.Errorf("%s: %v, want field %s", name, err, c.field)
		}
	}
}
