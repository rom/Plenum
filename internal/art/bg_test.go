package art

import (
	"bytes"
	"errors"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/image/webp"
)

// TestBackgrounds checks the manifest of the background pictures against
// the embedded WebP files (written by scripts/backgrounds.py).
func TestBackgrounds(t *testing.T) {
	if err := Err(); err != nil {
		t.Fatal(err)
	}
	bgs := Backgrounds()
	if len(bgs) < 200 {
		t.Fatalf("%d background pictures, want at least 200", len(bgs))
	}
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	used := map[string]bool{}
	groups := map[string]int{}
	seen := map[string]bool{}
	for _, it := range bgs {
		ref := KindBg + ":" + it.ID
		if it.Kind != KindBg || seen[it.ID] || !idRe.MatchString(it.ID) || len(it.ID) > maxBgID || !ValidRef(ref) {
			t.Errorf("bad or duplicate id %q", it.ID)
		}
		seen[it.ID] = true
		if !oneOf(it.Category, BgCategories) {
			t.Errorf("%s: unknown category %q", it.ID, it.Category)
		}
		used[it.Category] = true
		groups[it.Group]++
		if (it.Group == BgAbstract) != strings.HasPrefix(it.Category, "abstract-") {
			t.Errorf("%s: group %s and category %s disagree", it.ID, it.Group, it.Category)
		}
		for _, l := range Langs {
			if strings.TrimSpace(it.Names[l]) == "" || strings.TrimSpace(it.Keywords[l]) == "" {
				t.Errorf("bg:%s has no name or keywords in %s", it.ID, l)
			}
		}
		if it.W < 100 || it.W > 1920 || it.H < 100 || !hex.MatchString(it.Color) || (it.Tone != ToneLight && it.Tone != ToneDark) ||
			it.Lo < 0 || it.Lo > it.Hi || it.Hi > 1 {
			t.Errorf("bg:%s: bad picture data %+v", it.ID, it)
		}
		for _, thumb := range []bool{false, true} {
			data, ok := Background(it.ID, thumb)
			if !ok {
				t.Fatalf("bg:%s has no file (thumb %v)", it.ID, thumb)
			}
			cfg, err := webp.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("bg:%s: %v", it.ID, err)
			}
			if thumb && (cfg.Width != 400 || len(data) > 60_000) {
				t.Errorf("bg:%s thumbnail is %d px, %d bytes", it.ID, cfg.Width, len(data))
			}
			if !thumb && (cfg.Width != it.W || cfg.Height != it.H || len(data) > 1_000_000) {
				t.Errorf("bg:%s is %d×%d, %d bytes; the manifest says %d×%d", it.ID, cfg.Width, cfg.Height, len(data), it.W, it.H)
			}
		}
	}
	for _, c := range BgCategories {
		if !used[c] {
			t.Errorf("no background pictures in category %s", c)
		}
	}
	if groups[BgAbstract] < 50 || groups[BgPhoto] < 150 || len(groups) != 2 {
		t.Errorf("groups %v", groups)
	}
	// Every embedded file belongs to a picture of the manifest.
	for _, dir := range []string{"backgrounds-web/full", "backgrounds-web/thumb"} {
		ents, err := fs.ReadDir(bgFiles, dir)
		if err != nil || len(ents) != len(bgs) {
			t.Fatalf("%s: %d files, %v", dir, len(ents), err)
		}
		for _, e := range ents {
			if !seen[strings.TrimSuffix(e.Name(), ".webp")] {
				t.Errorf("%s/%s is not in the manifest", dir, e.Name())
			}
		}
	}
	if _, ok := Background("no-such-picture", false); ok {
		t.Error("unknown picture served")
	}
	if _, ok := Background("../backgrounds", true); ok {
		t.Error("path served")
	}
	if len(IDs(KindBg)) != len(bgs) || CategoriesOf(KindBg)[0] != BgCategories[0] {
		t.Error("IDs or CategoriesOf")
	}
}

func TestBackgroundRefs(t *testing.T) {
	id := Backgrounds()[0].ID
	long := Backgrounds()[0]
	for _, it := range Backgrounds() {
		if len(it.ID) > len(long.ID) {
			long = it
		}
	}
	if len(long.ID) <= maxID {
		t.Fatalf("expected an id longer than %d", maxID)
	}
	for _, c := range []struct {
		ref string
		ok  bool
	}{
		{"bg:" + id, true},
		{"bg:" + long.ID, true},
		{"bg:" + id + "?size=l", false},
		{"bg:" + id + "?color=accent", false},
		{"bg:" + strings.Repeat("a", maxBgID+1), false},
		{"icon:" + strings.Repeat("a", maxID+1), false},
		{"bg:Alpine", false},
		{"bg:", false},
	} {
		if _, ok := ParseRef(c.ref); ok != c.ok {
			t.Errorf("ParseRef(%q) = %v", c.ref, ok)
		}
	}
	if (Ref{Kind: KindBg, ID: id, Size: "l"}).String() != "bg:"+id {
		t.Error("a background has no size")
	}
	ref := "bg:" + id
	for place, want := range map[string]bool{PlaceSlide: true, PlaceBoard: true, PlaceOption: true, PlaceLogo: false, PlaceBackground: true} {
		if ValidRefIn(ref, place) != want {
			t.Errorf("ValidRefIn(%q, %s) = %v", ref, place, !want)
		}
	}
	for _, other := range []string{"icon:rocket", "clipart:sauna", "emoji:1f389", "anim:confetti", "bg:no-such-picture"} {
		if ValidRefIn(other, PlaceBackground) {
			t.Errorf("%s accepted as a background", other)
		}
	}
	r, _ := ParseRef(ref)
	if _, err := SVG(r, testPalette); !errors.Is(err, ErrNoRaster) {
		t.Errorf("svg: %v", err)
	}
	if _, err := PNG(r, testPalette, 32); !errors.Is(err, ErrNoRaster) {
		t.Errorf("png: %v", err)
	}
}
