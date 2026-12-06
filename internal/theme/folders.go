package theme

import (
	"fmt"
	"strings"
)

// Folder colours: a fixed palette users can give their dashboard folders.
// Each colour has one base hue; for every theme (and its projector
// variant) the hue is moved towards the theme's text colour until it has
// at least FolderGraphic contrast against every background a folder symbol
// is drawn on, so the palette meets WCAG 2.1 AA (non-text contrast) in
// every application theme. Colour is never the only cue: the folder name
// is always shown next to the symbol.

// FolderGraphic is the minimum contrast of a folder symbol (WCAG 1.4.11).
const FolderGraphic = 3.0

// FolderColor is one colour of the folder palette.
type FolderColor struct {
	Name string
	Base string
}

// folderColors is the palette in display order.
var folderColors = []FolderColor{
	{"red", "#D64545"},
	{"orange", "#D9822B"},
	{"yellow", "#C9A227"},
	{"green", "#2F9E44"},
	{"teal", "#0C9488"},
	{"blue", "#2F6FDB"},
	{"purple", "#7E57C2"},
	{"pink", "#D6409F"},
	{"gray", "#6B7280"},
}

// FolderColorNames returns the names of the palette in display order.
func FolderColorNames() []string {
	out := make([]string, len(folderColors))
	for i, c := range folderColors {
		out[i] = c.Name
	}
	return out
}

// ValidFolderColor reports whether name is a palette colour or "" (none).
func ValidFolderColor(name string) bool {
	if name == "" {
		return true
	}
	for _, c := range folderColors {
		if c.Name == name {
			return true
		}
	}
	return false
}

// folderBackgrounds are the colours a folder symbol is drawn on in theme
// t: the page, cards, pills (--surface-3) and selected buttons
// (--primary-soft), mixed like the CSS color-mix() in app.css.
func folderBackgrounds(t Theme) []string {
	return []string{t.BG, t.Surface, mixHex(t.Surface, t.Text, 0.10), mixHex(t.Surface, t.Primary, 0.14)}
}

// FolderColorIn returns the colour of a palette entry in theme t.
func FolderColorIn(t Theme, name string) string {
	for _, c := range folderColors {
		if c.Name == name {
			return ensure(c.Base, t.Text, folderBackgrounds(t), FolderGraphic)
		}
	}
	return t.Muted
}

// writeFolderVars writes --folder-<name> for every palette colour.
func writeFolderVars(b *strings.Builder, t Theme) {
	for _, c := range folderColors {
		fmt.Fprintf(b, "--folder-%s:%s;", c.Name, FolderColorIn(t, c.Name))
	}
}

// mixHex mixes f of b into a (sRGB, like color-mix(in srgb, b f, a)).
func mixHex(a, b string, f float64) string {
	ar, ag, ab, err := ParseHex(a)
	if err != nil {
		return a
	}
	br, bg, bb, err := ParseHex(b)
	if err != nil {
		return a
	}
	return hexOf(ar+(br-ar)*f, ag+(bg-ag)*f, ab+(bb-ab)*f)
}
