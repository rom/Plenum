package model

import (
	"strings"
	"testing"
)

func TestValidImageRef(t *testing.T) {
	ok := []string{"", "/media/abc", "https://example.com/a.png", "icon:rocket", "icon:rocket?color=accent&size=l",
		"icon:heart?color=a1b2c3", "clipart:team-highfive", "clipart:rocket-launch?size=s"}
	bad := []string{"icon:", "icon:no-such-icon", "clipart:rocket", "icon:Rocket", "icon:rocket?color=primary",
		"icon:rocket?size=l&color=accent", "clipart:team-highfive?color=accent", "icon:rocket?color=red",
		"icon:rocket?x=1", "icon:rocket?", "emoji:smile", "javascript:alert(1)", "icon:rocket#x"}
	for _, s := range ok {
		if !ValidImageRef(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range bad {
		if ValidImageRef(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestNormalize_LibraryPictures(t *testing.T) {
	p := Presentation{Title: "Art", Settings: Settings{Logo: "clipart:rocket-launch"}, Slides: []Slide{
		{Type: Content, Title: "Hello", Image: "icon:rocket?color=accent", ImageAlt: "  A  rocket\n"},
		{Type: Content, Title: "Decorative", Image: "clipart:confetti"},
		{Type: Content, Title: "No picture", ImageAlt: "orphan"},
		{Type: ImageChoice, Title: "Pick", Options: []Option{{Image: "clipart:sun", Alt: "Sun"}, {Image: "icon:moon", Alt: "Moon"}}},
	}}
	if err := Normalize(&p); err != nil {
		t.Fatal(err)
	}
	if p.Slides[0].ImageAlt != "A rocket" || p.Slides[1].ImageAlt != "" || p.Slides[2].ImageAlt != "" {
		t.Errorf("alt texts %q %q %q", p.Slides[0].ImageAlt, p.Slides[1].ImageAlt, p.Slides[2].ImageAlt)
	}
	if p.Slides[0].Image != "icon:rocket?color=accent" || p.Slides[3].Options[0].Image != "clipart:sun" {
		t.Error("references changed")
	}
	long := Slide{Type: Content, Title: "x", Image: "icon:star", ImageAlt: strings.Repeat("a", MaxImageAltRunes+5)}
	if err := NormalizeSlide(&long, 0); err != nil || len([]rune(long.ImageAlt)) != MaxImageAltRunes {
		t.Errorf("alt not clipped: %v %d", err, len(long.ImageAlt))
	}

	cases := []struct {
		name, field string
		edit        func(*Presentation)
	}{
		{"slide", "slides[0].image", func(p *Presentation) { p.Slides[0].Image = "icon:nope" }},
		{"option", "options[0].image", func(p *Presentation) { p.Slides[3].Options[0].Image = "clipart:nope" }},
		{"match", "match_image", func(p *Presentation) { p.Slides[3].Options[0].MatchImage = "icon:rocket?size=m" }},
		{"logo", "settings.logo", func(p *Presentation) { p.Settings.Logo = "icon:rocket?color=#fff" }},
		// The background stays an uploaded image or URL.
		{"background", "settings.background", func(p *Presentation) { p.Settings.Background = "clipart:forest" }},
	}
	for _, c := range cases {
		q := Presentation{Title: "Art", Slides: []Slide{
			{Type: Content, Title: "a", Image: "icon:rocket"}, {Type: Content, Title: "b"}, {Type: Content, Title: "c"},
			{Type: ImageChoice, Title: "Pick", Options: []Option{{Image: "clipart:sun", Alt: "Sun"}, {Image: "icon:moon", Alt: "Moon"}}},
		}}
		c.edit(&q)
		err := Normalize(&q)
		if !IsValidation(err) || !strings.Contains(err.Error(), c.field) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestValidImageRefIn_Places(t *testing.T) {
	cases := []struct {
		ref                        string
		slide, board, option, logo bool
	}{
		{"/media/abc", true, true, true, true},
		{"icon:rocket", true, true, true, true},
		{"avatar:person-short-hair?size=l", true, true, true, true},
		{"anim:hourglass-flip", true, false, false, false},
		{"emoji:1f600", true, true, true, false},
		{"emoji:1f600?size=s", true, true, true, false},
		{"emoji:1f600-1f600", false, false, false, false},
		{"emoji:1F600", false, false, false, false},
		{"avatar:no-such-avatar", false, false, false, false},
		{"anim:hourglass-flip?color=accent", false, false, false, false},
	}
	for _, c := range cases {
		got := []bool{ValidImageRefIn(c.ref, "slide"), ValidImageRefIn(c.ref, "board"), ValidImageRefIn(c.ref, "option"), ValidImageRefIn(c.ref, "logo")}
		want := []bool{c.slide, c.board, c.option, c.logo}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s in place %d: got %v", c.ref, i, got[i])
			}
		}
	}
	if ValidImageRefIn("icon:rocket", "background") {
		t.Error("unknown place accepted")
	}
}

func TestNormalize_PicturePlaces(t *testing.T) {
	ok := Presentation{Title: "Art", Settings: Settings{Logo: "avatar:person-short-hair"}, Slides: []Slide{
		{Type: Content, Title: "Break", Image: "anim:hourglass-flip", ImageAlt: "Hourglass"},
		{Type: Content, Title: "Hi", Image: "emoji:1f600"},
		{Type: ImageChoice, Title: "Pick", Options: []Option{{Image: "emoji:1f600", Alt: "Smile"}, {Image: "avatar:person-long-hair", Alt: "Person"}}},
	}}
	if err := Normalize(&ok); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, field string
		edit        func(*Presentation)
	}{
		{"anim option", "options[0].image", func(p *Presentation) { p.Slides[2].Options[0].Image = "anim:hourglass-flip" }},
		{"anim match", "match_image", func(p *Presentation) { p.Slides[2].Options[0].MatchImage = "anim:hourglass-flip" }},
		{"anim logo", "settings.logo", func(p *Presentation) { p.Settings.Logo = "anim:hourglass-flip" }},
		{"emoji logo", "settings.logo", func(p *Presentation) { p.Settings.Logo = "emoji:1f600" }},
		{"anim pin board", "slides[0].image", func(p *Presentation) {
			p.Slides[0] = Slide{Type: Pin, Title: "Where?", Image: "anim:hourglass-flip", ImageAlt: "Board"}
		}},
		{"anim jigsaw", "slides[0].image", func(p *Presentation) {
			p.Slides[0] = Slide{Type: Jigsaw, Title: "Puzzle", Image: "anim:hourglass-flip", ImageAlt: "Board"}
		}},
		{"anim pin quiz", "slides[0].image", func(p *Presentation) {
			p.Slides[0] = Slide{Type: Quiz, QuizKind: QuizPin, Title: "Where?", Image: "anim:hourglass-flip", ImageAlt: "Board"}
		}},
	}
	for _, c := range cases {
		q := Presentation{Title: "Art", Slides: []Slide{
			{Type: Content, Title: "a"}, {Type: Content, Title: "b"},
			{Type: ImageChoice, Title: "Pick", Options: []Option{{Image: "clipart:sun", Alt: "Sun"}, {Image: "icon:moon", Alt: "Moon"}}},
		}}
		c.edit(&q)
		err := Normalize(&q)
		if !IsValidation(err) || !strings.Contains(err.Error(), c.field) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}
