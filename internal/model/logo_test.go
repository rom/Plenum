package model

import (
	"strings"
	"testing"
)

func TestLogoStyle_DefaultsAndValidation(t *testing.T) {
	p := &Presentation{Title: "L", Settings: Settings{Logo: "/media/abc", LogoStyle: &LogoStyle{}}, Slides: []Slide{{Type: Content, Title: "x", HideLogo: true}}}
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
	want := LogoStyle{Position: LogoBottomRight, Size: "medium", Opacity: 100, Plate: "surface"}
	if *p.Settings.LogoStyle != want || !p.Slides[0].HideLogo {
		t.Fatalf("%+v", p.Settings.LogoStyle)
	}
	for _, pos := range LogoPositions {
		l := LogoStyle{Position: pos, Size: "large", Opacity: 10, Plate: "black", PlateOpacity: 100}
		if err := normalizeLogoStyle(&l); err != nil || l.Position != pos {
			t.Errorf("%s: %v", pos, err)
		}
	}
	for field, bad := range map[string]LogoStyle{
		"position":      {Position: "center"},
		"size":          {Size: "huge"},
		"opacity":       {Opacity: 5},
		"plate":         {Plate: "red"},
		"plate_opacity": {PlateOpacity: 101},
	} {
		l := bad
		err := normalizeLogoStyle(&l)
		if err == nil || !strings.Contains(err.Error(), "settings.logo_style."+field) {
			t.Errorf("%s: %v", field, err)
		}
	}
	for _, l := range []LogoStyle{{Opacity: 101}, {Opacity: -1}, {PlateOpacity: -1}} {
		if err := normalizeLogoStyle(&l); err == nil {
			t.Errorf("%+v accepted", l)
		}
	}
	bad := &Presentation{Title: "L", Settings: Settings{LogoStyle: &LogoStyle{Size: "xl"}}}
	if err := Normalize(bad); err == nil {
		t.Fatal("bad logo style accepted")
	}
}
