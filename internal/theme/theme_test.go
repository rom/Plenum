package theme

import (
	"math"
	"strings"
	"testing"
)

func TestThemes_WCAG(t *testing.T) {
	if len(All()) < 17 {
		t.Fatalf("need at least 17 themes (7 named + 10 more), have %d", len(All()))
	}
	for _, th := range All() {
		for _, v := range Check(th) {
			t.Errorf("%s: %s", th.Name, v)
		}
	}
}

func TestThemes_Required(t *testing.T) {
	for _, n := range []string{"light", "dark", "spring", "autumn", "sky", "rainbow", "camouflage"} {
		if _, ok := Get(n); !ok {
			t.Errorf("missing required theme %s", n)
		}
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("unknown theme found")
	}
	seen := map[string]bool{}
	for _, n := range Names() {
		if seen[n] {
			t.Fatalf("duplicate %s", n)
		}
		seen[n] = true
	}
	if s := Sorted(); len(s) != len(Names()) || s[0] > s[1] {
		t.Fatal("Sorted")
	}
}

func TestAll_ReturnsCopy(t *testing.T) {
	a := All()
	a[0].Name = "mutated"
	if All()[0].Name == "mutated" {
		t.Fatal("All exposes internal slice")
	}
}

func TestContrast_Logical(t *testing.T) {
	c, err := Contrast("#000000", "#FFFFFF")
	if err != nil || math.Abs(c-21) > 0.01 {
		t.Fatalf("black/white %v", c)
	}
	c, _ = Contrast("#FFFFFF", "#FFFFFF")
	if c != 1 {
		t.Fatal("same colour")
	}
	c1, _ := Contrast("#767676", "#FFFFFF")
	if c1 < 4.5 || c1 > 4.6 {
		t.Fatalf("#767676 should be ~4.54, got %v", c1)
	}
	for _, bad := range [][2]string{{"red", "#000000"}, {"#000000", "#12345"}} {
		if _, err := Contrast(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := Luminance("#GGGGGG"); err == nil {
		t.Fatal("bad hex")
	}
}

func TestReadableOn(t *testing.T) {
	if ReadableOn("#000000") != "#FFFFFF" || ReadableOn("#FFFF00") != "#000000" || ReadableOn("bad") != "#000000" {
		t.Fatal("ReadableOn")
	}
}

func TestCheck_Negative(t *testing.T) {
	bad := Theme{Name: "bad", BG: "#FFFFFF", Gradient: []string{"#FFFFFF"}, Surface: "#FFFFFF", Text: "#EEEEEE", Muted: "#DDDDDD",
		Primary: "#FFFFFF", OnPrimary: "#FFFFFF", Accent: "#FFFFFF", Success: "#FFFFFF", Danger: "#FFFFFF", Chart: []string{"#FFFFFF", "nope"}}
	v := Check(bad)
	joined := strings.Join(v, "\n")
	for _, want := range []string{"text:", "muted:", "on_primary", "chart: need 6", "chart[1]: theme: bad colour"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing violation %q in\n%s", want, joined)
		}
	}
}

func TestCSS(t *testing.T) {
	css := CSS()
	if !strings.HasPrefix(css, "/* Generated") || !strings.Contains(css, `:root,[data-theme="light"]{color-scheme:light;`) || !strings.Contains(css, `[data-theme="dark"]{color-scheme:dark;`) {
		t.Fatal("selectors")
	}
	for _, th := range All() {
		if !strings.Contains(css, `[data-theme="`+th.Name+`"]`) {
			t.Errorf("missing %s", th.Name)
		}
	}
	for _, v := range []string{"--bg:", "--bg-gradient:linear-gradient(135deg,", "--chart-6:", "--on-primary:", "--decoration:"} {
		if !strings.Contains(css, v) {
			t.Errorf("missing %s", v)
		}
	}
	if strings.ContainsAny(css, "<>") || CSS() != css {
		t.Fatal("unsafe or non-deterministic CSS")
	}
	if strings.Count(css, "\n") != len(All())+1 {
		t.Fatal("one rule per theme expected")
	}
}
