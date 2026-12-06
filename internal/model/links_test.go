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

func TestChain_Normalize(t *testing.T) {
	p := linkDeck()
	p.Settings.Next = &ChainNext{}
	if err := Normalize(p); err != nil || p.Settings.Next != nil {
		t.Fatalf("empty next: %v %+v", err, p.Settings.Next)
	}
	p.Settings.Next = &ChainNext{Presentation: "abc123", Start: ChainAuto, Title: " Part 2 "}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	if n := p.Settings.Next; n.Delay != DefaultChainDelay || n.Title != "Part 2" {
		t.Fatalf("defaults: %+v", n)
	}
	p.Settings.Next = &ChainNext{Presentation: "abc123", Delay: 40}
	if err := Normalize(p); err != nil || p.Settings.Next.Delay != 0 {
		t.Fatalf("button mode drops the delay: %v %+v", err, p.Settings.Next)
	}
	refs, fields := p.Refs()
	if len(refs) != 1 || refs[0] != (LinkRef{Presentation: "abc123"}) || fields[0] != "settings.next" {
		t.Fatalf("refs: %+v %v", refs, fields)
	}
	for name, c := range map[string]struct {
		next  ChainNext
		field string
	}{
		"no target":  {ChainNext{Title: "Gone"}, "settings.next.presentation"},
		"bad target": {ChainNext{Presentation: "a b"}, "settings.next.presentation"},
		"bad start":  {ChainNext{Presentation: "abc", Start: "later"}, "settings.next.start"},
		"too short":  {ChainNext{Presentation: "abc", Start: ChainAuto, Delay: 1}, "settings.next.delay"},
		"too long":   {ChainNext{Presentation: "abc", Start: ChainAuto, Delay: MaxChainDelay + 1}, "settings.next.delay"},
	} {
		q := linkDeck()
		n := c.next
		q.Settings.Next = &n
		ve, ok := Normalize(q).(*ValidationError)
		if !ok || ve.Field != c.field {
			t.Errorf("%s: %v, want field %s", name, ve, c.field)
		}
	}
}
