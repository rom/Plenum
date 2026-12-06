package model

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/art"
)

func TestBackgroundRefs(t *testing.T) {
	bg := "bg:" + art.Backgrounds()[0].ID
	for s, want := range map[string]bool{
		"": true, bg: true, "/media/abcdefgh": true, "https://cdn.example/a.jpg": true,
		"none": false, "bg:no-such-picture": false, bg + "?size=l": false, "clipart:forest": false, "icon:rocket": false,
		"javascript:alert(1)": false, "http://x.example/a.jpg": false,
	} {
		if ValidBackgroundRef(s) != want {
			t.Errorf("ValidBackgroundRef(%q) = %v", s, !want)
		}
	}
	set := Settings{Background: bg}
	own := "/media/abcdefgh"
	if SlideBackground(set, nil) != bg || SlideBackground(set, &Slide{}) != bg || SlideBackground(set, &Slide{Background: own}) != own ||
		SlideBackground(set, &Slide{Background: BackgroundNone}) != "" {
		t.Error("SlideBackground")
	}
	for s, ok := range map[string]bool{bg: true, BackgroundNone: true, "": true, "emoji:1f389": false, "bg:x?y": false} {
		sl := Slide{Type: Content, Title: "x", Background: s}
		err := NormalizeSlide(&sl, 0)
		if (err == nil) != ok || (!ok && !strings.Contains(err.Error(), "background")) {
			t.Errorf("slide background %q: %v", s, err)
		}
	}
	p := Presentation{Title: "x", Settings: Settings{Background: BackgroundNone}}
	if err := Normalize(&p); !IsValidation(err) {
		t.Errorf("none as the presentation background: %v", err)
	}
}
