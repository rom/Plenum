package art

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// TestContactSheet renders every item onto contact sheets when
// PLENUM_ART_SHEETS names a directory (a review aid for artwork changes;
// otherwise it only checks that everything renders).
func TestContactSheet(t *testing.T) {
	dir := os.Getenv("PLENUM_ART_SHEETS")
	pal := Palette{Primary: "#3b5bdb", Accent: "#e8590c", Text: "#14142b", Muted: "#4e4b66", Surface: "#ffffff", Chart3: "#2f9e44", Chart4: "#f59f00"}
	for _, set := range []struct {
		name  string
		items []*Item
		px    int
	}{{"icons", Icons(), 72}, {"clipart", Clipart(), 160}, {"avatars", Avatars(), 120}, {"animations", Anims(), 120}} {
		const cols = 12
		rows := (len(set.items) + cols - 1) / cols
		sheet := image.NewRGBA(image.Rect(0, 0, cols*(set.px+8), rows*(set.px+8)))
		draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		for i, it := range set.items {
			img, err := Render(Ref{Kind: it.Kind, ID: it.ID, Color: DefaultColor, Size: DefaultSize}, pal, set.px)
			if err != nil {
				t.Fatalf("%s: %v", it.ID, err)
			}
			at := image.Pt((i%cols)*(set.px+8)+4, (i/cols)*(set.px+8)+4)
			draw.Draw(sheet, img.Bounds().Add(at), img, image.Point{}, draw.Over)
		}
		if dir == "" {
			continue
		}
		f, err := os.Create(filepath.Join(dir, set.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, sheet); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
