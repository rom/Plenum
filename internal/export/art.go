package export

// Pictures from the built-in library (package art) in exports: a library
// logo is drawn in the presentation's theme colours and embedded as a PNG
// like an uploaded logo. Slide and option pictures are not part of the
// exports (uploaded ones neither); options are listed by their text
// alternative.

import (
	"github.com/rom/plenum/internal/art"
	"github.com/rom/plenum/internal/model"
)

// libraryLogoPixels is the edge of a rasterised library logo; reports draw
// logos at most 48 points high, so this is sharp at 4× zoom.
const libraryLogoPixels = 256

// ArtPalette returns the library colours of a presentation's theme.
func ArtPalette(set model.Settings) art.Palette {
	c := colorsFor(set)
	p := art.Palette{Primary: c.Primary, Accent: c.Accent, Text: c.Text, Muted: c.Muted, Surface: c.Surface}
	if len(c.Chart) > 2 {
		p.Chart3 = c.Chart[2]
	}
	if len(c.Chart) > 3 {
		p.Chart4 = c.Chart[3]
	}
	return p
}

// LibraryLogo renders a library reference ("icon:rocket") as a logo in the
// presentation's colours, or returns nil when ref is not a valid one.
func LibraryLogo(set model.Settings, ref string) *Logo {
	r, ok := art.ParseRef(ref)
	if !ok {
		return nil
	}
	b, err := art.PNG(r, ArtPalette(set), libraryLogoPixels)
	if err != nil {
		return nil
	}
	return &Logo{Data: b, MIME: "image/png"}
}
