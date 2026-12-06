package export

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestLibraryLogo(t *testing.T) {
	set := model.Settings{Theme: "light", PrimaryColor: "#aa0000"}
	for _, ref := range []string{"icon:rocket", "icon:star?color=accent&size=l", "clipart:team-highfive", "avatar:person-short-hair", "anim:hourglass-flip"} {
		l := LibraryLogo(set, ref)
		if l == nil || l.MIME != "image/png" {
			t.Fatalf("%s: no logo", ref)
		}
		img, err := png.Decode(bytes.NewReader(l.Data))
		if err != nil || img.Bounds().Dx() != libraryLogoPixels || img.Bounds().Dy() != libraryLogoPixels {
			t.Fatalf("%s: %v %v", ref, err, img)
		}
	}
	// The default icon colour is the presentation's primary colour.
	img, _ := png.Decode(bytes.NewReader(LibraryLogo(set, "icon:square").Data))
	found := false
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y && !found; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, g, bl, a := img.At(x, y).RGBA(); a == 0xffff && r>>8 == 0xaa && g == 0 && bl == 0 {
				found = true
				break
			}
		}
	}
	if !found {
		t.Error("icon not drawn in the primary colour")
	}
	for _, bad := range []string{"emoji:1f600", "", "/media/abc", "icon:", "icon:no-such-icon", "clipart:rocket?color=accent"} {
		if LibraryLogo(set, bad) != nil {
			t.Errorf("%q drawn", bad)
		}
	}
	// Themes without four chart colours fall back to the library's own.
	if p := ArtPalette(model.Settings{Theme: "no-such-theme"}); p.Primary == "" || p.Surface == "" {
		t.Errorf("palette %+v", p)
	}
}

// A library logo appears where an uploaded one does: on the title page of
// the PDF and PowerPoint exports (pictures have no title page).
func TestLibraryLogo_InExports(t *testing.T) {
	in := reportFixture()
	in.Presentation.Settings.Logo = "clipart:rocket-launch"
	rep := BuildReport(in)
	rep.Logo = LibraryLogo(in.Presentation.Settings, in.Presentation.Settings.Logo)
	if rep.Logo == nil {
		t.Fatal("no logo")
	}
	for f, want := range map[string]string{"pdf": "/Subtype /Image", "pptx": "ppt/media/"} {
		out, err := RenderDocument(rep, f)
		if err != nil || !bytes.Contains(out.Data, []byte(want)) {
			t.Errorf("%s: logo missing (%v)", f, err)
		}
	}
}
