// Package theme defines Plenum's colour themes and renders them as CSS
// custom properties. Themes are defined here (not in the frontend) so the
// server can verify WCAG 2.1 AA contrast for every theme in tests and serve
// a single source of truth at /theme.css.
package theme

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Theme is a named colour scheme.
type Theme struct {
	Name       string   `json:"name"`
	Dark       bool     `json:"dark"`
	BG         string   `json:"bg"`
	Gradient   []string `json:"gradient"`
	Surface    string   `json:"surface"`
	Text       string   `json:"text"`
	Muted      string   `json:"muted"`
	Primary    string   `json:"primary"`
	OnPrimary  string   `json:"on_primary"`
	Accent     string   `json:"accent"`
	Border     string   `json:"border"`
	Success    string   `json:"success"`
	Danger     string   `json:"danger"`
	Chart      []string `json:"chart"`
	Decoration string   `json:"decoration"`
	// Optional defaults applied when the theme is picked in the editor, so a
	// theme brings a coherent look. They never override a font, frame or
	// layout the user chose explicitly. Values are model.Fonts, model.Frames
	// and model.Layouts ids.
	Font   string `json:"font,omitempty"`
	Frame  string `json:"frame,omitempty"`
	Layout string `json:"layout,omitempty"`
}

// All returns every built-in theme in display order.
func All() []Theme { return append([]Theme(nil), themes...) }

// Get returns a theme by name.
func Get(name string) (Theme, bool) {
	for _, t := range themes {
		if t.Name == name {
			return t, true
		}
	}
	return Theme{}, false
}

// Names returns theme names in display order.
func Names() []string {
	out := make([]string, len(themes))
	for i, t := range themes {
		out[i] = t.Name
	}
	return out
}

var themes = []Theme{
	{Name: "light", BG: "#F7F7FB", Gradient: []string{"#F7F7FB", "#EEF0FF"}, Surface: "#FFFFFF", Text: "#14142B", Muted: "#4E4B66",
		Primary: "#4B4BE0", OnPrimary: "#FFFFFF", Accent: "#C2410C", Border: "#D9DBE9", Success: "#0F7B3F", Danger: "#B42318",
		Chart: []string{"#4B4BE0", "#E8590C", "#0E8A7E", "#C2255C", "#7048E8", "#2B8A3E"}, Decoration: "dots"},
	{Name: "dark", Dark: true, BG: "#0F1020", Gradient: []string{"#0F1020", "#1B1C3A"}, Surface: "#1C1D36", Text: "#F4F4FB", Muted: "#B4B6D0",
		Primary: "#8C8CFF", OnPrimary: "#0F1020", Accent: "#FF9E7A", Border: "#34365C", Success: "#5BD39A", Danger: "#FF8A80",
		Chart: []string{"#8C8CFF", "#FF9E7A", "#4FD1C5", "#F783AC", "#B197FC", "#8CE99A"}, Decoration: "stars"},
	{Name: "spring", BG: "#F3FBEF", Gradient: []string{"#F3FBEF", "#FFF0F6"}, Surface: "#FFFFFF", Text: "#1E3A1E", Muted: "#4A5D45",
		Primary: "#2F7D32", OnPrimary: "#FFFFFF", Accent: "#C2255C", Border: "#CFE8C8", Success: "#2F7D32", Danger: "#B42318",
		Chart: []string{"#2F9E44", "#D6336C", "#D07900", "#1C7ED6", "#9C36B5", "#0CA678"}, Decoration: "blossoms"},
	{Name: "summer", BG: "#FFF9E6", Gradient: []string{"#FFF9E6", "#E3FAFC"}, Surface: "#FFFFFF", Text: "#2B2111", Muted: "#5C4A2A",
		Primary: "#B35C00", OnPrimary: "#FFFFFF", Accent: "#0B7285", Border: "#F5E3B3", Success: "#2B8A3E", Danger: "#C92A2A",
		Chart: []string{"#DC7200", "#0B7285", "#D6336C", "#2B8A3E", "#5F3DC4", "#C92A2A"}, Decoration: "sun"},
	{Name: "autumn", BG: "#FBF3EA", Gradient: []string{"#FBF3EA", "#F6E4D3"}, Surface: "#FFFBF6", Text: "#3B1F0E", Muted: "#6B4A35",
		Primary: "#A0410D", OnPrimary: "#FFFFFF", Accent: "#7A5C00", Border: "#EAD3BF", Success: "#3D6B1E", Danger: "#A61E1E",
		Chart: []string{"#C2410C", "#B7791F", "#7C2D12", "#4D7C0F", "#9A3412", "#A16207"}, Decoration: "leaves"},
	{Name: "winter", BG: "#F1F6FB", Gradient: []string{"#F1F6FB", "#E6EEF8"}, Surface: "#FFFFFF", Text: "#102A43", Muted: "#486581",
		Primary: "#1D5FA8", OnPrimary: "#FFFFFF", Accent: "#6741D9", Border: "#D3E0EE", Success: "#127A5B", Danger: "#B42318",
		Chart: []string{"#1D5FA8", "#6741D9", "#0B7285", "#5C7CFA", "#495057", "#1098AD"}, Decoration: "snow"},
	{Name: "sky", BG: "#EAF6FF", Gradient: []string{"#EAF6FF", "#D0EBFF"}, Surface: "#FFFFFF", Text: "#0B2545", Muted: "#3E5C76",
		Primary: "#1864AB", OnPrimary: "#FFFFFF", Accent: "#C2410C", Border: "#C5E0F5", Success: "#2B8A3E", Danger: "#C92A2A",
		Chart: []string{"#1971C2", "#D07900", "#0C8599", "#E64980", "#7048E8", "#32A346"}, Decoration: "clouds"},
	{Name: "ocean", Dark: true, BG: "#06283D", Gradient: []string{"#06283D", "#0B3D5C"}, Surface: "#0E3A55", Text: "#F1FAFF", Muted: "#B9D7E8",
		Primary: "#47B5FF", OnPrimary: "#06283D", Accent: "#FFD166", Border: "#1F5577", Success: "#63E6BE", Danger: "#FFA8A8",
		Chart: []string{"#47B5FF", "#FFD166", "#63E6BE", "#FF8FAB", "#B197FC", "#8CE99A"}, Decoration: "waves"},
	{Name: "forest", Dark: true, BG: "#0F2418", Gradient: []string{"#0F2418", "#173622"}, Surface: "#183524", Text: "#F0F7EE", Muted: "#B7CDB5",
		Primary: "#8BD17C", OnPrimary: "#0F2418", Accent: "#F2C14E", Border: "#2C5038", Success: "#8BD17C", Danger: "#FF9B85",
		Chart: []string{"#8BD17C", "#F2C14E", "#6CC4A1", "#E98A6B", "#C3A6FF", "#A9E34B"}, Decoration: "pines"},
	{Name: "rainbow", BG: "#FFFFFF", Gradient: []string{"#FFF5F5", "#FFF9DB", "#EBFBEE", "#E7F5FF", "#F3F0FF"}, Surface: "#FFFFFF", Text: "#1A1A2E", Muted: "#4A4A63",
		Primary: "#7048E8", OnPrimary: "#FFFFFF", Accent: "#D6336C", Border: "#E5E5F0", Success: "#2B8A3E", Danger: "#C92A2A",
		Chart: []string{"#E03131", "#E8590C", "#DC7200", "#2F9E44", "#1971C2", "#7048E8"}, Decoration: "rainbow"},
	{Name: "camouflage", Dark: true, BG: "#2E3326", Gradient: []string{"#2E3326", "#3A4030", "#2A2E22"}, Surface: "#3B4232", Text: "#F2F0E6", Muted: "#CFCBB8",
		Primary: "#C2B280", OnPrimary: "#1F2219", Accent: "#E0A458", Border: "#565D47", Success: "#A3BE8C", Danger: "#FF9F89",
		Chart: []string{"#C2B280", "#A3BE8C", "#E0A458", "#8FA876", "#D8C99B", "#B5A27A"}, Decoration: "camo"},
	{Name: "sunset", Dark: true, BG: "#2B1338", Gradient: []string{"#2B1338", "#5A1E45", "#7A2E2E"}, Surface: "#3A1B49", Text: "#FFF4EC", Muted: "#F0C9B8",
		Primary: "#FF9F68", OnPrimary: "#2B1338", Accent: "#FFD166", Border: "#5E3270", Success: "#8CE99A", Danger: "#FFA8A8",
		Chart: []string{"#FF9F68", "#FFD166", "#F783AC", "#B197FC", "#63E6BE", "#FFA94D"}, Decoration: "sun"},
	{Name: "midnight", Dark: true, BG: "#000814", Gradient: []string{"#000814", "#001D3D"}, Surface: "#001D3D", Text: "#F8F9FA", Muted: "#ADB5BD",
		Primary: "#FFC300", OnPrimary: "#000814", Accent: "#4CC9F0", Border: "#0A2A4F", Success: "#80ED99", Danger: "#FF8FA3",
		Chart: []string{"#FFC300", "#4CC9F0", "#F72585", "#80ED99", "#BB2BA6", "#FF9E00"}, Decoration: "stars"},
	{Name: "nordic", BG: "#ECEFF4", Gradient: []string{"#ECEFF4", "#E5E9F0"}, Surface: "#FFFFFF", Text: "#2E3440", Muted: "#4C566A",
		Primary: "#3B5B8C", OnPrimary: "#FFFFFF", Accent: "#9A4E2F", Border: "#D8DEE9", Success: "#4F6F3A", Danger: "#A3333D",
		Chart: []string{"#5E81AC", "#BF616A", "#80966E", "#A784A0", "#C37E69", "#6A95A2"}, Decoration: "fjord"},
	{Name: "sakura", BG: "#FFF0F5", Gradient: []string{"#FFF0F5", "#FDE2EC"}, Surface: "#FFFFFF", Text: "#3A1C2B", Muted: "#6B4558",
		Primary: "#B0306A", OnPrimary: "#FFFFFF", Accent: "#4C6EF5", Border: "#F6D0DF", Success: "#2B8A3E", Danger: "#C92A2A",
		Chart: []string{"#D6336C", "#4C6EF5", "#F76707", "#10A377", "#AE3EC9", "#FA5252"}, Decoration: "blossoms"},
	{Name: "desert", BG: "#F7EFE2", Gradient: []string{"#F7EFE2", "#F1E0C5"}, Surface: "#FFFAF2", Text: "#3D2B1F", Muted: "#6B5442",
		Primary: "#9C4A1A", OnPrimary: "#FFFFFF", Accent: "#2D6A4F", Border: "#E8D5B7", Success: "#2D6A4F", Danger: "#A61E1E",
		Chart: []string{"#C8691C", "#2D6A4F", "#9C4A1A", "#B08968", "#7F5539", "#B3824C"}, Decoration: "dunes"},
	{Name: "aurora", Dark: true, BG: "#0B1026", Gradient: []string{"#0B1026", "#0E2A3B", "#1B1640"}, Surface: "#141B3A", Text: "#F1F5FF", Muted: "#B8C2E0",
		Primary: "#5EEAD4", OnPrimary: "#0B1026", Accent: "#C084FC", Border: "#27315C", Success: "#86EFAC", Danger: "#FDA4AF",
		Chart: []string{"#5EEAD4", "#C084FC", "#86EFAC", "#60A5FA", "#F0ABFC", "#FDE68A"}, Decoration: "aurora"},
	{Name: "candy", BG: "#FFF4FB", Gradient: []string{"#FFF4FB", "#EEF7FF"}, Surface: "#FFFFFF", Text: "#2A1033", Muted: "#5E3F66",
		Primary: "#C2187E", OnPrimary: "#FFFFFF", Accent: "#1864AB", Border: "#F5D6EA", Success: "#2B8A3E", Danger: "#C92A2A",
		Chart: []string{"#E86190", "#4294D6", "#B08911", "#3FA14F", "#CC5DE8", "#D37923"}, Decoration: "confetti"},
	{Name: "coffee", Dark: true, BG: "#2A1E17", Gradient: []string{"#2A1E17", "#3A2A20"}, Surface: "#3A2A20", Text: "#F6EEE6", Muted: "#D7C4B2",
		Primary: "#E3B27A", OnPrimary: "#2A1E17", Accent: "#9FD8CB", Border: "#55402F", Success: "#A9D18E", Danger: "#FFA190",
		Chart: []string{"#E3B27A", "#9FD8CB", "#D08C60", "#C9ADA7", "#A9D18E", "#F2CC8F"}, Decoration: "beans"},
	{Name: "contrast", Dark: true, BG: "#000000", Gradient: []string{"#000000", "#000000"}, Surface: "#000000", Text: "#FFFFFF", Muted: "#FFFFFF",
		Primary: "#FFFF00", OnPrimary: "#000000", Accent: "#00FFFF", Border: "#FFFFFF", Success: "#00FF00", Danger: "#FF6B6B",
		Chart: []string{"#FFFF00", "#00FFFF", "#FF00FF", "#00FF00", "#FFFFFF", "#FFA500"}, Decoration: "none"},
	{Name: "mono", BG: "#FFFFFF", Gradient: []string{"#FFFFFF", "#F4F4F4"}, Surface: "#FFFFFF", Text: "#111111", Muted: "#4D4D4D",
		Primary: "#111111", OnPrimary: "#FFFFFF", Accent: "#555555", Border: "#DDDDDD", Success: "#1F5F1F", Danger: "#8B1A1A",
		Chart: []string{"#111111", "#555555", "#777777", "#333333", "#666666", "#444444"}, Decoration: "none"},
	{Name: "lavender", BG: "#F5F2FF", Gradient: []string{"#F5F2FF", "#ECE6FF"}, Surface: "#FFFFFF", Text: "#221A3D", Muted: "#4F4670",
		Primary: "#6741D9", OnPrimary: "#FFFFFF", Accent: "#B0306A", Border: "#DDD5F5", Success: "#2B8A3E", Danger: "#C92A2A",
		Chart: []string{"#7950F2", "#E64980", "#139EB1", "#BE8503", "#36A349", "#E17011"}, Decoration: "sparkles"},
	// Style themes: each brings a suggested font, frame and layout.
	{Name: "professional", BG: "#F5F7FA", Gradient: []string{"#F5F7FA", "#E8EEF5"}, Surface: "#FFFFFF", Text: "#0F1B2D", Muted: "#4A5568",
		Primary: "#1F4E79", OnPrimary: "#FFFFFF", Accent: "#0F766E", Border: "#D5DDE8", Success: "#15803D", Danger: "#B91C1C",
		Chart: []string{"#1F4E79", "#0F766E", "#B45309", "#6D28D9", "#BE185D", "#4D7C0F"}, Decoration: "lines", Font: "plex", Frame: "card"},
	{Name: "executive", Dark: true, BG: "#121417", Gradient: []string{"#121417", "#1E2228"}, Surface: "#1F2329", Text: "#F5F3EE", Muted: "#BDB8AD",
		Primary: "#D4AF37", OnPrimary: "#121417", Accent: "#8FB8DE", Border: "#343A42", Success: "#7BC99A", Danger: "#F08C8C",
		Chart: []string{"#D4AF37", "#8FB8DE", "#C9A27E", "#9FD3C7", "#E6A4B4", "#B5B9C9"}, Decoration: "lines", Font: "sourceserif", Frame: "rounded"},
	{Name: "corporate", BG: "#F4F6FB", Gradient: []string{"#F4F6FB", "#E9EEF8"}, Surface: "#FFFFFF", Text: "#111827", Muted: "#4B5563",
		Primary: "#1D4ED8", OnPrimary: "#FFFFFF", Accent: "#C2410C", Border: "#D9DFEA", Success: "#15803D", Danger: "#B91C1C",
		Chart: []string{"#1D4ED8", "#0E7490", "#C2410C", "#7C3AED", "#047857", "#BE185D"}, Decoration: "dots", Font: "worksans", Frame: "card"},
	{Name: "minimal", BG: "#FFFFFF", Gradient: []string{"#FFFFFF", "#FAFAFA"}, Surface: "#FFFFFF", Text: "#171717", Muted: "#525252",
		Primary: "#262626", OnPrimary: "#FFFFFF", Accent: "#E11D48", Border: "#E5E5E5", Success: "#15803D", Danger: "#B91C1C",
		Chart: []string{"#262626", "#E11D48", "#737373", "#404040", "#9F1239", "#5C5C5C"}, Decoration: "none", Font: "inter", Frame: "none", Layout: "minimal"},
	{Name: "academic", BG: "#FAF7F0", Gradient: []string{"#FAF7F0", "#F1EBDD"}, Surface: "#FFFDF8", Text: "#1C1F33", Muted: "#4F4A5E",
		Primary: "#002147", OnPrimary: "#FFFFFF", Accent: "#8C1D40", Border: "#E3DACA", Success: "#2F6B3A", Danger: "#A4262C",
		Chart: []string{"#002147", "#8C1D40", "#A16207", "#2F6B3A", "#5B4B8A", "#0E7490"}, Decoration: "paper", Font: "lora", Frame: "card"},
	{Name: "technical", Dark: true, BG: "#0D1117", Gradient: []string{"#0D1117", "#161B22"}, Surface: "#161B22", Text: "#E6EDF3", Muted: "#9DA7B3",
		Primary: "#58A6FF", OnPrimary: "#0D1117", Accent: "#F0883E", Border: "#30363D", Success: "#3FB950", Danger: "#F85149",
		Chart: []string{"#58A6FF", "#3FB950", "#F0883E", "#BC8CFF", "#FF7B72", "#39C5CF"}, Decoration: "grid", Font: "plexmono", Frame: "none"},
	{Name: "artisan", BG: "#F6EFE4", Gradient: []string{"#F6EFE4", "#EFE2CE"}, Surface: "#FFF9F0", Text: "#2E2118", Muted: "#5E4B3C",
		Primary: "#A24B2A", OnPrimary: "#FFFFFF", Accent: "#5B6B2E", Border: "#E6D5BD", Success: "#4A6B2A", Danger: "#A11D1D",
		Chart: []string{"#A24B2A", "#5B6B2E", "#A86A12", "#6D4C8F", "#2F6F73", "#8A5A44"}, Decoration: "paper", Font: "caveat", Frame: "rounded"},
	{Name: "studio", BG: "#F2F2EE", Gradient: []string{"#F2F2EE", "#E7E7E0"}, Surface: "#FFFFFF", Text: "#111111", Muted: "#4A4A4A",
		Primary: "#3D2BFF", OnPrimary: "#FFFFFF", Accent: "#D9411A", Border: "#DADAD2", Success: "#1E7F4F", Danger: "#C0262D",
		Chart: []string{"#3D2BFF", "#D9411A", "#0F8A6A", "#C81D84", "#111111", "#8A6D00"}, Decoration: "grid", Font: "outfit", Frame: "none", Layout: "split"},
	{Name: "gallery", BG: "#FBFAF8", Gradient: []string{"#FBFAF8", "#F3F1EC"}, Surface: "#FFFFFF", Text: "#1A1A1A", Muted: "#57534E",
		Primary: "#1A1A1A", OnPrimary: "#FFFFFF", Accent: "#9A3412", Border: "#E7E5E0", Success: "#3F6212", Danger: "#9F1239",
		Chart: []string{"#1A1A1A", "#9A3412", "#78716C", "#1E3A8A", "#6B21A8", "#115E59"}, Decoration: "none", Font: "raleway", Frame: "polaroid", Layout: "split"},
	{Name: "playful", BG: "#FFF8E1", Gradient: []string{"#FFF8E1", "#E0F7FA", "#FCE4EC"}, Surface: "#FFFFFF", Text: "#1F1147", Muted: "#4A3F73",
		Primary: "#6D28D9", OnPrimary: "#FFFFFF", Accent: "#DB2777", Border: "#F3E3B5", Success: "#15803D", Danger: "#B91C1C",
		Chart: []string{"#E11D48", "#2563EB", "#C26A00", "#15803D", "#9333EA", "#0E7490"}, Decoration: "confetti", Font: "nunito", Frame: "rounded"},
	{Name: "bold", Dark: true, BG: "#0A0A0A", Gradient: []string{"#0A0A0A", "#1A0A1F"}, Surface: "#18181B", Text: "#FFFFFF", Muted: "#D4D4D8",
		Primary: "#FF2E88", OnPrimary: "#0A0A0A", Accent: "#FACC15", Border: "#3F3F46", Success: "#4ADE80", Danger: "#FB7185",
		Chart: []string{"#FF2E88", "#FACC15", "#22D3EE", "#A3E635", "#A78BFA", "#FB923C"}, Decoration: "stripes", Font: "montserrat", Frame: "none"},
	{Name: "elegant", Dark: true, BG: "#1A1423", Gradient: []string{"#1A1423", "#2A1F33"}, Surface: "#251C30", Text: "#F7F1E8", Muted: "#CDBFAF",
		Primary: "#E2C799", OnPrimary: "#1A1423", Accent: "#D8A7B1", Border: "#3E3149", Success: "#9FD4B0", Danger: "#F2A0A0",
		Chart: []string{"#E2C799", "#D8A7B1", "#A9C2E0", "#B8D8C5", "#C9B3E6", "#F0D9B5"}, Decoration: "sparkles", Font: "playfair", Frame: "rounded"},
	{Name: "classic", BG: "#FDFBF5", Gradient: []string{"#FDFBF5", "#F4EFE2"}, Surface: "#FFFFFF", Text: "#1B1B2F", Muted: "#4A4A5E",
		Primary: "#1B365D", OnPrimary: "#FFFFFF", Accent: "#7A1F2B", Border: "#E2DCCB", Success: "#2E6B3A", Danger: "#9B1C1C",
		Chart: []string{"#1B365D", "#7A1F2B", "#8A6A1F", "#2E6B3A", "#5A4E7C", "#3F6E8C"}, Decoration: "none", Font: "garamond", Frame: "card"},
	{Name: "retro", Dark: true, BG: "#1B0B33", Gradient: []string{"#1B0B33", "#3A0F4F", "#5C1A4A"}, Surface: "#2A1044", Text: "#FFF5E6", Muted: "#EBCDEB",
		Primary: "#FF6EC7", OnPrimary: "#1B0B33", Accent: "#2DE2E6", Border: "#4B2470", Success: "#7CFFB2", Danger: "#FF9A8B",
		Chart: []string{"#FF6EC7", "#2DE2E6", "#FFD319", "#FF8B3D", "#A88BFF", "#7CFFB2"}, Decoration: "stripes", Font: "space", Frame: "neon"},
	{Name: "futuristic", Dark: true, BG: "#050816", Gradient: []string{"#050816", "#0A1430", "#0B0F2A"}, Surface: "#0E1631", Text: "#EAF6FF", Muted: "#A9BDD6",
		Primary: "#00E5FF", OnPrimary: "#050816", Accent: "#B388FF", Border: "#1E2A52", Success: "#69F0AE", Danger: "#FF8A80",
		Chart: []string{"#00E5FF", "#B388FF", "#69F0AE", "#FFD740", "#FF80AB", "#82B1FF"}, Decoration: "grid", Font: "orbitron", Frame: "glass"},
	{Name: "cinematic", Dark: true, BG: "#0B0B0D", Gradient: []string{"#0B0B0D", "#14161A", "#0B0B0D"}, Surface: "#17181C", Text: "#F5F0E6", Muted: "#BFB8AA",
		Primary: "#F2A93B", OnPrimary: "#0B0B0D", Accent: "#3FB8AF", Border: "#2E3036", Success: "#8BD17C", Danger: "#FF8A7A",
		Chart: []string{"#F2A93B", "#3FB8AF", "#E5675A", "#C9B27C", "#8FA8D8", "#D98CB3"}, Decoration: "vignette", Font: "oswald", Frame: "none", Layout: "focus"},
	{Name: "organic", BG: "#F3F5EC", Gradient: []string{"#F3F5EC", "#E7EDDB"}, Surface: "#FCFDF8", Text: "#1F2A1C", Muted: "#4B5944",
		Primary: "#3F6B3A", OnPrimary: "#FFFFFF", Accent: "#9C5B2E", Border: "#D9E0CB", Success: "#3F6B3A", Danger: "#A3302A",
		Chart: []string{"#4F7942", "#B05E1C", "#6E7D2C", "#2F6F6A", "#8B5E83", "#A44A3F"}, Decoration: "leaves", Font: "fraunces", Frame: "rounded"},
}

var hexRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// ParseHex parses #RRGGBB.
func ParseHex(c string) (r, g, b float64, err error) {
	if !hexRe.MatchString(c) {
		return 0, 0, 0, fmt.Errorf("theme: bad colour %q", c)
	}
	v, _ := strconv.ParseUint(c[1:], 16, 32)
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, nil
}

func channel(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// Luminance returns WCAG relative luminance.
func Luminance(c string) (float64, error) {
	r, g, b, err := ParseHex(c)
	if err != nil {
		return 0, err
	}
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b), nil
}

// Contrast returns the WCAG contrast ratio between two colours.
func Contrast(a, b string) (float64, error) {
	la, err := Luminance(a)
	if err != nil {
		return 0, err
	}
	lb, err := Luminance(b)
	if err != nil {
		return 0, err
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), nil
}

// ReadableOn returns black or white, whichever contrasts more with bg.
func ReadableOn(bg string) string {
	cw, err1 := Contrast(bg, "#FFFFFF")
	cb, err2 := Contrast(bg, "#000000")
	if err1 != nil || err2 != nil || cb >= cw {
		return "#000000"
	}
	return "#FFFFFF"
}

// CSS renders all themes as [data-theme] rule sets, followed by their
// projector (high-contrast) variants.
func CSS() string {
	var b strings.Builder
	b.WriteString("/* Generated by Plenum from internal/theme. */\n")
	for i, t := range themes {
		sel := fmt.Sprintf(`[data-theme="%s"]`, t.Name)
		if i == 0 {
			sel = ":root," + sel
		}
		b.WriteString(sel + "{")
		writeVars(&b, t)
		b.WriteString("}\n")
	}
	projectorCSS(&b)
	return b.String()
}

// writeVars writes the custom properties of a theme (without braces).
func writeVars(b *strings.Builder, t Theme) {
	scheme := "light"
	if t.Dark {
		scheme = "dark"
	}
	fmt.Fprintf(b, "color-scheme:%s;--bg:%s;--bg-gradient:linear-gradient(135deg,%s);--surface:%s;--text:%s;--muted:%s;--primary:%s;--on-primary:%s;--accent:%s;--border:%s;--success:%s;--danger:%s;",
		scheme, t.BG, strings.Join(t.Gradient, ","), t.Surface, t.Text, t.Muted, t.Primary, t.OnPrimary, t.Accent, t.Border, t.Success, t.Danger)
	for j, c := range t.Chart {
		fmt.Fprintf(b, "--chart-%d:%s;", j+1, c)
	}
	writeFolderVars(b, t)
	fmt.Fprintf(b, "--decoration:%q", t.Decoration)
}

// Check validates a theme against WCAG 2.1 AA and returns all violations.
func Check(t Theme) []string {
	var out []string
	need := func(name, fg, bg string, min float64) {
		c, err := Contrast(fg, bg)
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %v", name, err))
			return
		}
		if c < min {
			out = append(out, fmt.Sprintf("%s: contrast %.2f < %.1f (%s on %s)", name, c, min, fg, bg))
		}
	}
	for _, bg := range append([]string{t.BG, t.Surface}, t.Gradient...) {
		need("text", t.Text, bg, 4.5)
		need("muted", t.Muted, bg, 4.5)
	}
	need("on_primary", t.OnPrimary, t.Primary, 4.5)
	need("primary", t.Primary, t.Surface, 3)
	need("accent", t.Accent, t.Surface, 3)
	need("success", t.Success, t.Surface, 3)
	need("danger", t.Danger, t.Surface, 3)
	if len(t.Chart) != 6 {
		out = append(out, "chart: need 6 colours")
	}
	for i, c := range t.Chart {
		need(fmt.Sprintf("chart[%d]", i), c, t.Surface, 3)
	}
	return out
}

// Sorted returns theme names alphabetically (for docs).
func Sorted() []string {
	n := Names()
	sort.Strings(n)
	return n
}
