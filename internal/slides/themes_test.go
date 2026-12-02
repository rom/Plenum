package slides

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
)

// --- WCAG 2.1 helpers -------------------------------------------------------

func channel(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.03928 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	if !colorRe.MatchString(hex) {
		t.Fatalf("bad colour %q", hex)
	}
	p := func(i int) uint8 {
		n, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		return uint8(n)
	}
	return 0.2126*channel(p(1)) + 0.7152*channel(p(3)) + 0.0722*channel(p(5))
}

func contrast(t *testing.T, a, b string) float64 {
	la, lb := luminance(t, a), luminance(t, b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestContrastHelper_Logical(t *testing.T) {
	if c := contrast(t, "#000000", "#FFFFFF"); math.Abs(c-21) > 0.01 {
		t.Fatalf("black/white = %v, want 21", c)
	}
	if c := contrast(t, "#777777", "#777777"); c != 1 {
		t.Fatalf("same colour = %v, want 1", c)
	}
}

// --- Built-in themes ---------------------------------------------------------

func TestBuiltinThemes_AllValidate(t *testing.T) {
	for key, bt := range BuiltinThemes {
		raw, _ := json.Marshal(bt.Config)
		out, err := ValidateTheme(raw)
		if err != nil {
			t.Errorf("theme %s: %v", key, err)
			continue
		}
		var back ThemeConfig
		if err := json.Unmarshal(out, &back); err != nil {
			t.Errorf("theme %s: round-trip: %v", key, err)
		}
		if bt.Name == "" {
			t.Errorf("theme %s has no display name", key)
		}
	}
}

func TestBuiltinThemeContrast_WCAGAA(t *testing.T) {
	for key, bt := range BuiltinThemes {
		bg := bt.Config.Background
		stops := bg.Gradient
		if bg.Type == "solid" {
			stops = []string{bg.Color}
		}
		if len(stops) == 0 {
			t.Errorf("theme %s has no background colours", key)
		}
		for _, s := range stops {
			if c := contrast(t, bt.Config.TextColor, s); c < 4.5 {
				t.Errorf("theme %s: text %s on %s contrast %.2f < 4.5", key, bt.Config.TextColor, s, c)
			}
		}
	}
}

func TestBuiltinThemeOrder_Complete(t *testing.T) {
	if len(BuiltinThemes) < 24 {
		t.Fatalf("only %d built-in themes, want >= 24", len(BuiltinThemes))
	}
	seen := map[string]int{}
	for _, k := range BuiltinThemeOrder {
		seen[k]++
		if _, ok := BuiltinThemes[k]; !ok {
			t.Errorf("order lists unknown theme %q", k)
		}
	}
	for k := range BuiltinThemes {
		if seen[k] != 1 {
			t.Errorf("theme %q listed %d times in BuiltinThemeOrder", k, seen[k])
		}
	}
	if len(BuiltinThemeOrder) != len(BuiltinThemes) {
		t.Errorf("order has %d entries, map has %d", len(BuiltinThemeOrder), len(BuiltinThemes))
	}
}

// --- ValidateTheme -----------------------------------------------------------

func TestValidateTheme_EmptyUsesDefault(t *testing.T) {
	out, err := ValidateTheme(nil)
	if err != nil {
		t.Fatal(err)
	}
	var tc ThemeConfig
	_ = json.Unmarshal(out, &tc)
	if tc.TextColor != BuiltinThemes["aurora"].Config.TextColor {
		t.Fatalf("default theme not aurora: %+v", tc)
	}
}

func TestValidateTheme_Determinism(t *testing.T) {
	raw := []byte(`{"text_color":"#101010","background":{"type":"solid","color":"#FAFAFA"},"palette":["#111111","#222222"]}`)
	first, err := ValidateTheme(raw)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		again, _ := ValidateTheme(raw)
		if string(again) != string(first) {
			t.Fatal("ValidateTheme not deterministic")
		}
	}
}

func TestValidateTheme_Negative(t *testing.T) {
	cases := map[string]string{
		"malformed":            `{"text_color":`,
		"unknown field":        `{"txt_color":"#000000"}`,
		"wrong type":           `{"radius":"big"}`,
		"bg type":              `{"background":{"type":"video"}}`,
		"bg pattern":           `{"background":{"type":"solid","pattern":"stripes"}}`,
		"bg colour name":       `{"background":{"type":"solid","color":"red"}}`,
		"gradient too many":    `{"background":{"type":"gradient","gradient":["#000000","#111111","#222222","#333333","#444444"]}}`,
		"gradient empty stop":  `{"background":{"type":"gradient","gradient":[""]}}`,
		"angle":                `{"background":{"type":"gradient","gradient":["#000000"],"angle":361}}`,
		"angle negative":       `{"background":{"type":"gradient","gradient":["#000000"],"angle":-1}}`,
		"blur":                 `{"background":{"type":"solid","blur":41}}`,
		"overlay":              `{"background":{"type":"solid","overlay":0.91}}`,
		"overlay negative":     `{"background":{"type":"solid","overlay":-0.1}}`,
		"text missing":         `{"text_color":""}`,
		"text short hex":       `{"text_color":"#FFF"}`,
		"muted":                `{"muted_color":"#GGGGGG"}`,
		"primary":              `{"primary":"rgb(0,0,0)"}`,
		"accent":               `{"accent":"#00000"}`,
		"card":                 `{"card_color":"transparent"}`,
		"palette short":        `{"palette":["#000000"]}`,
		"palette long":         `{"palette":["#000000","#000000","#000000","#000000","#000000","#000000","#000000","#000000","#000000","#000000","#000000","#000000","#000000"]}`,
		"palette bad":          `{"palette":["#000000","red"]}`,
		"font injection":       `{"font_heading":"Inter;}body{display:none"}`,
		"font quote":           `{"font_body":"Inter'"}`,
		"font long":            `{"font_body":"` + strings.Repeat("A", 49) + `"}`,
		"frame":                `{"frame":"spiky"}`,
		"layout":               `{"layout":"diagonal"}`,
		"animation":            `{"animation":"wild"}`,
		"join bar":             `{"join_bar":"middle"}`,
		"logo position":        `{"logo_position":"center"}`,
		"radius":               `{"radius":49}`,
		"radius negative":      `{"radius":-1}`,
		"logo javascript":      `{"logo":"javascript:alert(1)"}`,
		"font url data":        `{"font_url":"data:font/woff2;base64,AAAA"}`,
		"font url body http":   `{"font_url_body":"http://example.com/f.woff2"}`,
		"bg image css escape":  `{"background":{"type":"image","image":"https://x/a);background:url(evil"}}`,
		"bg image quote":       `{"background":{"type":"image","image":"https://x/a'b"}}`,
		"bg image space":       `{"background":{"type":"image","image":"https://x/a b"}}`,
		"bg image newline":     `{"background":{"type":"image","image":"https://x/a\nb"}}`,
		"text colour injected": `{"text_color":"#000000;color:red"}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if out, err := ValidateTheme(json.RawMessage(raw)); err == nil {
				t.Fatalf("accepted %s -> %s", raw, out)
			}
		})
	}
}

func TestValidateTheme_Boundary(t *testing.T) {
	ok := []string{
		`{"radius":0}`, `{"radius":48}`,
		`{"background":{"type":"gradient","gradient":["#000000","#111111","#222222","#333333"],"angle":360,"blur":40,"overlay":0.9}}`,
		`{"background":{"type":"solid","color":"#000000","angle":0,"overlay":0}}`,
		`{"text_color":"#FFFFFF80"}`, // 8-digit hex with alpha
		`{"font_heading":"` + strings.Repeat("A", 48) + `"}`,
		`{"font_heading":""}`,
		`{"palette":["#000000","#ffffff"]}`,
		`{"logo":"/api/v1/assets/0123456789abcdef01234567","logo_position":"bottom-right"}`,
		`{"background":{"type":"image","image":"https://cdn.example.com:8443/img/bg.png?v=1&x=2"}}`,
	}
	for _, raw := range ok {
		if _, err := ValidateTheme(json.RawMessage(raw)); err != nil {
			t.Errorf("%s rejected: %v", raw, err)
		}
	}
}

func TestValidateTheme_Encoding(t *testing.T) {
	for _, f := range []string{"Åäö Sans", "Inter\u200b", "Inter\u0000", "خط", "😀"} {
		raw, _ := json.Marshal(map[string]string{"font_heading": f})
		if _, err := ValidateTheme(raw); err == nil {
			t.Errorf("font %q accepted", f)
		}
	}
	// Invalid UTF-8 inside a JSON string is replaced by U+FFFD by encoding/json
	// and therefore still rejected by the allow-list.
	if _, err := ValidateTheme([]byte("{\"font_body\":\"In\xfftr\"}")); err == nil {
		t.Error("invalid UTF-8 font accepted")
	}
}

func TestSafeURL_Security(t *testing.T) {
	good := []string{"", "https://example.com", "https://example.com/a/b.png", "https://ex-ample.se:443/x?y=1",
		"/api/v1/assets/abcdefabcdefabcdefabcdef"}
	bad := []string{
		"javascript:alert(1)", "JAVASCRIPT:alert(1)", "data:image/png;base64,AAAA", "http://example.com",
		"https://x/a);background:url(evil", "https://x/a\"b", "https://x/a'b", "https://x/a b", "https://x/a\tb",
		"https://x/a\\b", "https://x/<script>", "//evil.com/x", "https://", "https://x/a#frag(1)",
		"/api/v1/assets/ABCDEFABCDEFABCDEFABCDEF", "/api/v1/assets/abc", "/api/v1/assets/../../etc/passwd",
		"https://exämple.com/", "https://x/\u202e", "https://x/\x00", " https://x/", "https://x/\n",
		"https://" + strings.Repeat("a", 1100),
	}
	for _, u := range good {
		if !SafeURL(u) {
			t.Errorf("SafeURL(%q) = false", u)
		}
	}
	for _, u := range bad {
		if SafeURL(u) {
			t.Errorf("SafeURL(%q) = true", u)
		}
	}
	// Boundary: exactly 1024 bytes accepted, 1025 rejected.
	base := "https://x.se/"
	if !SafeURL(base + strings.Repeat("a", 1024-len(base))) {
		t.Error("1024-byte URL rejected")
	}
	if SafeURL(base + strings.Repeat("a", 1025-len(base))) {
		t.Error("1025-byte URL accepted")
	}
}

// Regression: decoding user input used to write into the shared backing
// arrays of the built-in default theme (palette and gradient), corrupting
// every theme that uses the same palette.
func TestValidateTheme_Regression_NoGlobalMutation(t *testing.T) {
	before, _ := json.Marshal(BuiltinThemes)
	for _, raw := range []string{
		`{"palette":["#000000","red"]}`,
		`{"palette":["#010101","#020202"]}`,
		`{"background":{"type":"mesh","gradient":["#ABCDEF","#123456","zzz"]}}`,
		`{"background":{"type":"mesh","gradient":["#ABCDEF"]}}`,
	} {
		_, _ = ValidateTheme(json.RawMessage(raw))
	}
	after, _ := json.Marshal(BuiltinThemes)
	if string(before) != string(after) {
		t.Fatal("ValidateTheme mutated BuiltinThemes")
	}
}

func TestValidateTheme_Concurrency(t *testing.T) {
	done := make(chan struct{})
	for i := 0; i < 16; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			raw := []byte(`{"palette":["#00000` + strconv.Itoa(i%10) + `","#FFFFFF"]}`)
			for j := 0; j < 50; j++ {
				if _, err := ValidateTheme(raw); err != nil {
					t.Error(err)
					return
				}
			}
		}(i)
	}
	for i := 0; i < 16; i++ {
		<-done
	}
}
