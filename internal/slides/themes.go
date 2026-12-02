package slides

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Background describes a slide background.
type Background struct {
	Type     string   `json:"type"` // solid | gradient | image | mesh
	Color    string   `json:"color,omitempty"`
	Gradient []string `json:"gradient,omitempty"`
	Angle    int      `json:"angle,omitempty"`
	Image    string   `json:"image,omitempty"`
	Overlay  float64  `json:"overlay,omitempty"` // 0..0.9 darkening for readability
	Pattern  string   `json:"pattern,omitempty"` // none | dots | grid | waves | confetti
	Blur     int      `json:"blur,omitempty"`
}

// ThemeConfig is the full branding description applied to presentations.
type ThemeConfig struct {
	Background   Background `json:"background"`
	TextColor    string     `json:"text_color"`
	MutedColor   string     `json:"muted_color,omitempty"`
	Primary      string     `json:"primary"`
	Accent       string     `json:"accent"`
	Palette      []string   `json:"palette"`
	FontHeading  string     `json:"font_heading"`
	FontBody     string     `json:"font_body"`
	FontURL      string     `json:"font_url,omitempty"`      // uploaded custom font (woff2/ttf)
	FontURLBody  string     `json:"font_url_body,omitempty"` // optional second custom font
	Frame        string     `json:"frame"`                   // none | card | glass | outline | polaroid | neon | rounded
	Layout       string     `json:"layout"`                  // center | left | split
	Radius       int        `json:"radius"`
	Logo         string     `json:"logo,omitempty"`
	LogoPosition string     `json:"logo_position,omitempty"` // top-left | top-right | bottom-left | bottom-right
	Animation    string     `json:"animation"`               // smooth | lively | calm | none
	JoinBar      string     `json:"join_bar"`                // top | bottom | hidden
	CardColor    string     `json:"card_color,omitempty"`
	Dark         bool       `json:"dark"`
}

var (
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)
	fontRe  = regexp.MustCompile(`^[A-Za-z0-9 \-]{0,48}$`)
	bgTypes = set("solid", "gradient", "image", "mesh")
	patts   = set("", "none", "dots", "grid", "waves", "confetti", "noise")
	frames  = set("none", "card", "glass", "outline", "polaroid", "neon", "rounded")
	tlay    = set("center", "left", "split")
	anims   = set("smooth", "lively", "calm", "none")
	joinBar = set("top", "bottom", "hidden")
	logoPos = set("", "top-left", "top-right", "bottom-left", "bottom-right")
)

// ValidateTheme decodes, defaults and validates a theme. All values end up
// in CSS custom properties, so every string is checked against a strict
// allow-list to rule out CSS injection.
func ValidateTheme(raw json.RawMessage) (json.RawMessage, error) {
	t := BuiltinThemes["aurora"].Config
	// Copy the default's slices: decoding into them would otherwise reuse
	// (and overwrite) the shared backing arrays of the built-in themes.
	t.Palette = append([]string(nil), t.Palette...)
	t.Background.Gradient = append([]string(nil), t.Background.Gradient...)
	if len(raw) > 0 {
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&t); err != nil {
			return nil, fmt.Errorf("invalid theme: %w", err)
		}
	}
	var errs []error
	bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	col := func(name, v string, required bool) {
		if (v != "" || required) && !colorRe.MatchString(v) {
			bad("%s must be a #RRGGBB colour", name)
		}
	}
	if !bgTypes[t.Background.Type] || !patts[t.Background.Pattern] {
		bad("background.type/pattern invalid")
	}
	col("background.color", t.Background.Color, false)
	if len(t.Background.Gradient) > 4 {
		bad("background.gradient: max 4 colours")
	}
	for _, g := range t.Background.Gradient {
		col("background.gradient", g, true)
	}
	if t.Background.Angle < 0 || t.Background.Angle > 360 || t.Background.Blur < 0 || t.Background.Blur > 40 {
		bad("background angle/blur out of range")
	}
	if t.Background.Overlay < 0 || t.Background.Overlay > 0.9 {
		bad("background.overlay must be 0..0.9")
	}
	for name, u := range map[string]string{"background.image": t.Background.Image, "font_url": t.FontURL, "font_url_body": t.FontURLBody, "logo": t.Logo} {
		if !SafeURL(u) {
			bad("%s must be an uploaded asset or https URL", name)
		}
	}
	col("text_color", t.TextColor, true)
	col("muted_color", t.MutedColor, false)
	col("primary", t.Primary, true)
	col("accent", t.Accent, true)
	col("card_color", t.CardColor, false)
	if len(t.Palette) < 2 || len(t.Palette) > 12 {
		bad("palette needs 2..12 colours")
	}
	for _, p := range t.Palette {
		col("palette", p, true)
	}
	if !fontRe.MatchString(t.FontHeading) || !fontRe.MatchString(t.FontBody) {
		bad("font names may contain letters, digits, spaces and dashes only")
	}
	if !frames[t.Frame] || !tlay[t.Layout] || !anims[t.Animation] || !joinBar[t.JoinBar] || !logoPos[t.LogoPosition] {
		bad("frame/layout/animation/join_bar/logo_position invalid")
	}
	if t.Radius < 0 || t.Radius > 48 {
		bad("radius must be 0..48")
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return json.Marshal(t)
}

// BuiltinTheme is a theme shipped with the binary.
type BuiltinTheme struct {
	Name   string
	Config ThemeConfig
}

func th(bgType string, stops []string, pattern, text, muted, primary, accent, card string, palette []string,
	heading, body, frame, layout string, radius int, anim string, dark bool) ThemeConfig {
	bg := Background{Type: bgType, Pattern: pattern, Angle: 140}
	if bgType == "solid" {
		bg.Color = stops[0]
		bg.Angle = 0
	} else {
		bg.Gradient = stops
	}
	return ThemeConfig{Background: bg, TextColor: text, MutedColor: muted, Primary: primary, Accent: accent,
		CardColor: card, Palette: palette, FontHeading: heading, FontBody: body, Frame: frame, Layout: layout,
		Radius: radius, Animation: anim, JoinBar: "top", Dark: dark}
}

var (
	vivid   = []string{"#7C5CFF", "#FF5C8A", "#22C3A6", "#FFB443", "#3BA5FF", "#B86BFF", "#FF7A45", "#5AD17A"}
	deep    = []string{"#5B3DF5", "#E0336E", "#0F8C76", "#C77800", "#1F6FD1", "#8A3FD1", "#D2541B", "#2E8B4A"}
	neonPal = []string{"#4DD8FF", "#B6FF5C", "#FF5CF0", "#FFD25C", "#5C7CFF", "#FF7B5C"}
	rainbow = []string{"#E8453C", "#F28C28", "#F6C915", "#3BB273", "#2D8CF0", "#7B4DFF", "#D94BC1"}
)

// BuiltinThemes are always available; their IDs are "builtin-<key>".
// Every theme keeps body text at WCAG 2.1 AA contrast (>= 4.5:1) against
// each background stop — enforced by TestBuiltinThemeContrast.
var BuiltinThemes = map[string]BuiltinTheme{
	"aurora":     {"Aurora", th("mesh", []string{"#1B1446", "#3B22A8", "#8E2A5E"}, "none", "#FFFFFF", "#D9D4FF", "#A897FF", "#FF8AB3", "", vivid, "Inter", "Inter", "glass", "center", 20, "lively", true)},
	"light":      {"Light", th("solid", []string{"#F7F7FB"}, "dots", "#16133A", "#55527A", "#5B3DF5", "#D6336C", "#FFFFFF", deep, "Inter", "Inter", "card", "center", 18, "smooth", false)},
	"dark":       {"Dark", th("gradient", []string{"#0B0C14", "#171A2B"}, "grid", "#EEF1FF", "#A3A9CC", "#8C7BFF", "#FF6FA0", "#1E2236", vivid, "Inter", "Inter", "card", "center", 18, "smooth", true)},
	"spring":     {"Spring", th("gradient", []string{"#F3FBEF", "#FDEFF4"}, "confetti", "#1F3A1A", "#4D6B47", "#2F8F4E", "#C2417A", "#FFFFFF", []string{"#2F8F4E", "#C2417A", "#D98E04", "#3A7BD5", "#8E5BD9", "#0F8C8C"}, "Inter", "Inter", "rounded", "center", 26, "lively", false)},
	"summer":     {"Summer", th("gradient", []string{"#FFF4D6", "#FFE0C2"}, "waves", "#3A2200", "#6E4A1A", "#D35400", "#0077B6", "#FFFFFF", []string{"#D35400", "#0077B6", "#2A9D8F", "#C9184A", "#7B2CBF", "#B08900"}, "Inter", "Inter", "card", "center", 22, "lively", false)},
	"autumn":     {"Autumn", th("gradient", []string{"#2B140A", "#5A2712"}, "none", "#FFF3E6", "#E8C3A0", "#F28C38", "#F2C14E", "#3A1D10", []string{"#F28C38", "#F2C14E", "#D9534F", "#A3B84C", "#C97B4A", "#E6A57E"}, "Georgia", "Inter", "polaroid", "center", 14, "calm", true)},
	"winter":     {"Winter", th("gradient", []string{"#EAF4FB", "#D6E6F5"}, "dots", "#0D2238", "#3D5670", "#1D5FA8", "#6A3FB5", "#FFFFFF", []string{"#1D5FA8", "#6A3FB5", "#0F8C8C", "#B3305B", "#41627E", "#2E7D32"}, "Inter", "Inter", "glass", "center", 20, "calm", false)},
	"sky":        {"Sky", th("gradient", []string{"#0B4F8A", "#1B78C2"}, "none", "#FFFFFF", "#D4E9FF", "#FFE066", "#FFFFFF", "", []string{"#FFE066", "#FFFFFF", "#9BE7FF", "#FFB4A2", "#B9F18C", "#E3C8FF"}, "Inter", "Inter", "glass", "center", 28, "smooth", true)},
	"rainbow":    {"Rainbow", th("solid", []string{"#FFFFFF"}, "confetti", "#1A1A2E", "#4A4A68", "#7B4DFF", "#E8453C", "#FFFFFF", rainbow, "Inter", "Inter", "rounded", "center", 24, "lively", false)},
	"camouflage": {"Camouflage", th("mesh", []string{"#2F3A22", "#3E4A2C", "#232B19"}, "noise", "#F1F3E6", "#C5CBA8", "#C2B97F", "#E0A458", "#3A4429", []string{"#C2B97F", "#E0A458", "#8FA36B", "#D9D2B0", "#A67C52", "#7E9C8A"}, "Inter", "Inter", "outline", "left", 6, "calm", true)},
	"ocean":      {"Ocean", th("gradient", []string{"#032B43", "#0A5C73"}, "waves", "#E8FBFF", "#A9D9E6", "#3FD0C9", "#FFD166", "", []string{"#3FD0C9", "#FFD166", "#EF476F", "#06D6A0", "#9BB1FF", "#F78C6B"}, "Inter", "Inter", "glass", "center", 22, "smooth", true)},
	"forest":     {"Forest", th("gradient", []string{"#0E2A22", "#1F5C46"}, "waves", "#F2FFF8", "#A9D8C2", "#5AD17A", "#FFD166", "", []string{"#5AD17A", "#FFD166", "#62C3E8", "#F08A5D", "#C3E86A", "#E86AA6"}, "Georgia", "Inter", "rounded", "center", 24, "calm", true)},
	"sunset":     {"Sunset", th("gradient", []string{"#8A2A1E", "#9C1F4A", "#4A1A8A"}, "none", "#FFFFFF", "#FFE1EA", "#FFE066", "#FFFFFF", "", []string{"#FFE066", "#FFFFFF", "#7CF5D0", "#FFB4A2", "#B9A3FF", "#9EE8FF"}, "Inter", "Inter", "glass", "center", 28, "lively", true)},
	"desert":     {"Desert", th("solid", []string{"#F6E9D7"}, "noise", "#3B2614", "#6E5238", "#B5541E", "#2F6F73", "#FFF8EE", []string{"#B5541E", "#2F6F73", "#C08A1E", "#8C3B5E", "#5A6E2E", "#4A5A8C"}, "Georgia", "Inter", "card", "center", 12, "calm", false)},
	"nordic":     {"Nordic", th("solid", []string{"#F4F5F2"}, "none", "#1E2A33", "#56636D", "#2B5F8A", "#B8442F", "#FFFFFF", []string{"#2B5F8A", "#B8442F", "#5B7F4F", "#C9962B", "#6B5B95", "#3F8F8F"}, "Inter", "Inter", "outline", "left", 4, "calm", false)},
	"candy":      {"Candy", th("gradient", []string{"#FFE3F1", "#E7E3FF"}, "dots", "#3A0F2E", "#6E3F62", "#D1287A", "#5B3DF5", "#FFFFFF", []string{"#D1287A", "#5B3DF5", "#0F8C8C", "#C77800", "#2D7FD1", "#8A3FD1"}, "Inter", "Inter", "rounded", "center", 30, "lively", false)},
	"pastel":     {"Pastel", th("solid", []string{"#FBF8FF"}, "none", "#2A2540", "#5F5A78", "#6D5BD0", "#C2508A", "#FFFFFF", []string{"#6D5BD0", "#C2508A", "#2E8B7A", "#B9771A", "#3C7DC4", "#8E5AA8"}, "Inter", "Inter", "card", "center", 24, "smooth", false)},
	"lavender":   {"Lavender", th("gradient", []string{"#2A1B4A", "#4A2F7A"}, "none", "#FBF7FF", "#D7C9F2", "#C9A7FF", "#FFC2E2", "", []string{"#C9A7FF", "#FFC2E2", "#9FE3D4", "#FFE29A", "#A7C7FF", "#FFB49A"}, "Georgia", "Inter", "glass", "center", 22, "calm", true)},
	"coffee":     {"Coffee", th("solid", []string{"#2C1E16"}, "none", "#F7EBDD", "#CDB39A", "#D9A066", "#8FC1B5", "#3B2A1F", []string{"#D9A066", "#8FC1B5", "#E07A5F", "#F2CC8F", "#A3B18A", "#C9ADA7"}, "Georgia", "Inter", "polaroid", "left", 10, "calm", true)},
	"retro":      {"Retro", th("solid", []string{"#FFF1D6"}, "grid", "#2B1B0E", "#6A4E33", "#C2410C", "#0E7490", "#FFFFFF", []string{"#C2410C", "#0E7490", "#A16207", "#9D174D", "#4D7C0F", "#6D28D9"}, "Courier New", "Inter", "outline", "center", 0, "lively", false)},
	"neon":       {"Neon", th("gradient", []string{"#05060F", "#141A33"}, "grid", "#EEF1FF", "#A3A9CC", "#4DD8FF", "#B6FF5C", "", neonPal, "Inter", "Inter", "neon", "left", 14, "lively", true)},
	"classroom":  {"Classroom", th("solid", []string{"#FFF9EE"}, "grid", "#2B2A28", "#5E5A52", "#B5541E", "#1F7A6F", "#FFFFFF", []string{"#B5541E", "#1F7A6F", "#B08900", "#264653", "#C2410C", "#4D7C0F"}, "Comic Neue", "Inter", "polaroid", "center", 12, "lively", false)},
	"corporate":  {"Corporate", th("solid", []string{"#0B1F3A"}, "none", "#FFFFFF", "#B7C6DB", "#5B9DF5", "#3DD68C", "", []string{"#5B9DF5", "#3DD68C", "#F2C94C", "#FF7A7A", "#C08CFF", "#56CCF2"}, "Inter", "Inter", "outline", "left", 8, "smooth", true)},
	"mono":       {"Monochrome", th("solid", []string{"#FFFFFF"}, "none", "#111111", "#4A4A4A", "#111111", "#555555", "#F2F2F2", []string{"#111111", "#555555", "#888888", "#333333", "#777777", "#AAAAAA"}, "Inter", "Inter", "outline", "left", 0, "none", false)},
	"contrast":   {"High contrast", th("solid", []string{"#000000"}, "none", "#FFFFFF", "#E0E0E0", "#FFFF00", "#00FFFF", "", []string{"#FFFF00", "#00FFFF", "#FF66FF", "#66FF66", "#FFFFFF", "#FF9933"}, "Atkinson Hyperlegible", "Atkinson Hyperlegible", "outline", "left", 4, "none", true)},
}

// BuiltinThemeOrder controls listing order.
var BuiltinThemeOrder = []string{"aurora", "light", "dark", "spring", "summer", "autumn", "winter", "sky", "rainbow",
	"camouflage", "ocean", "forest", "sunset", "desert", "nordic", "candy", "pastel", "lavender", "coffee", "retro",
	"neon", "classroom", "corporate", "mono", "contrast"}
