package theme

import (
	"strings"
	"testing"
)

func TestBoost_AllThemesMeetProjectorTargets(t *testing.T) {
	for _, th := range All() {
		b := Boost(th)
		if v := CheckProjector(b); len(v) > 0 {
			t.Errorf("%s: %v", th.Name, v)
		}
		// The boosted variant is still a valid WCAG AA theme.
		if v := Check(b); len(v) > 0 {
			t.Errorf("%s boosted fails AA: %v", th.Name, v)
		}
		if b.Name != th.Name || b.Dark != th.Dark || len(b.Chart) != len(th.Chart) {
			t.Errorf("%s: identity changed", th.Name)
		}
	}
}

func TestBoost_IncreasesContrast(t *testing.T) {
	for _, th := range All() {
		b := Boost(th)
		for _, pair := range [][2]string{{th.Muted, b.Muted}, {th.Primary, b.Primary}, {th.Chart[0], b.Chart[0]}} {
			before, _ := Contrast(pair[0], th.Surface)
			after, _ := Contrast(pair[1], b.Surface)
			if after+0.01 < before && after < ProjectorText {
				t.Errorf("%s: contrast fell from %.2f to %.2f", th.Name, before, after)
			}
		}
		if tc, _ := Contrast(b.Text, b.BG); tc < 19 {
			t.Errorf("%s: text contrast %.2f, want near maximum", th.Name, tc)
		}
	}
}

func TestBoost_DoesNotMutateOriginal(t *testing.T) {
	th, _ := Get("light")
	orig := th.Chart[0]
	b := Boost(th)
	b.Chart[0] = "#123456"
	if again, _ := Get("light"); again.Chart[0] != orig {
		t.Fatal("Boost shares the chart slice with the built-in theme")
	}
}

func TestBoost_DarkAndLight(t *testing.T) {
	l, _ := Get("light")
	d, _ := Get("dark")
	if b := Boost(l); b.BG != "#FFFFFF" || b.Text != "#000000" || b.Decoration != "none" || b.Gradient[0] != b.Gradient[1] {
		t.Fatalf("light boost: %+v", b)
	}
	if b := Boost(d); b.BG != "#000000" || b.Text != "#FFFFFF" || b.OnPrimary != "#000000" {
		t.Fatalf("dark boost: %+v", b)
	}
}

func TestEnsure_Boundaries(t *testing.T) {
	bgs := []string{"#FFFFFF"}
	if got := ensure("#000000", "#000000", bgs, 7); got != "#000000" {
		t.Fatalf("already sufficient colour changed: %s", got)
	}
	if got := ensure("red", "#000000", bgs, 7); got != "#000000" {
		t.Fatalf("malformed colour: %s", got)
	}
	if got := ensure("#FFFFFF", "#FFFFFF", bgs, 7); got != "#FFFFFF" {
		t.Fatalf("unreachable target: %s", got)
	}
	got := ensure("#BBBBBB", "#000000", bgs, 4.5)
	if c, _ := Contrast(got, "#FFFFFF"); c < 4.5 || c > 6 {
		t.Fatalf("%s contrast %.2f, want just above 4.5", got, c)
	}
	if contrastAll("#000000", []string{"bad"}) != 0 {
		t.Fatal("bad background accepted")
	}
	if hexOf(-1, 2, 0.5) != "#00FF80" {
		t.Fatalf("hexOf clamps: %s", hexOf(-1, 2, 0.5))
	}
}

func TestCheckProjector_Negative(t *testing.T) {
	th, _ := Get("light")
	joined := strings.Join(CheckProjector(th), "\n") // the normal theme has a gradient and decoration
	for _, want := range []string{"gradient", "decoration"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q violation in %s", want, joined)
		}
	}
	bad := Boost(th)
	bad.Text = "#777777"
	bad.Chart[2] = "nope"
	bad.Border = "#FAFAFA"
	joined = strings.Join(CheckProjector(bad), "\n")
	for _, want := range []string{"text:", "chart[2]", "border:"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
}

func TestCSS_ProjectorRules(t *testing.T) {
	css := CSS()
	for _, th := range All() {
		sel := `[data-projector] [data-theme="` + th.Name + `"],[data-projector][data-theme="` + th.Name + `"]{`
		if !strings.Contains(css, sel) {
			t.Fatalf("missing projector rule for %s", th.Name)
		}
	}
	if strings.Count(css, "{") != 2*len(All()) || strings.Count(css, "{") != strings.Count(css, "}") {
		t.Fatal("unbalanced CSS")
	}
	if !strings.Contains(css, `--decoration:"none"`) {
		t.Fatal("projector rules keep decorations")
	}
}
