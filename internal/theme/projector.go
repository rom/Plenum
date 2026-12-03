package theme

import (
	"fmt"
	"math"
	"strings"
)

// Projector mode: projectors wash out colour and contrast, so the big screen
// can switch to a boosted variant of the current theme. The variant keeps the
// theme's hues but uses a pure white (or black) background without gradient
// or decoration, pure black (or white) text, and pushes every other colour
// away from the background until it meets the stricter projector targets.
const (
	// ProjectorText is the minimum contrast of body and muted text (WCAG AAA).
	ProjectorText = 7.0
	// ProjectorGraphic is the minimum contrast of chart, primary, accent,
	// success and danger colours against the background (AA for text).
	ProjectorGraphic = 4.5
	// ProjectorBorder is the minimum contrast of borders (non-text AA).
	ProjectorBorder = 3.0
)

// Boost returns the high-contrast projector variant of t.
func Boost(t Theme) Theme {
	b := t
	b.Chart = append([]string(nil), t.Chart...)
	toward := "#000000"
	if t.Dark {
		b.BG, b.Surface, b.Text = "#000000", "#0A0A0A", "#FFFFFF"
		toward = "#FFFFFF"
	} else {
		b.BG, b.Surface, b.Text = "#FFFFFF", "#FFFFFF", "#000000"
	}
	b.Gradient = []string{b.BG, b.BG}
	b.Decoration = "none"
	bgs := []string{b.BG, b.Surface}
	b.Muted = ensure(t.Muted, toward, bgs, ProjectorText)
	b.Primary = ensure(t.Primary, toward, bgs, ProjectorGraphic)
	b.OnPrimary = ReadableOn(b.Primary)
	b.Accent = ensure(t.Accent, toward, bgs, ProjectorGraphic)
	b.Success = ensure(t.Success, toward, bgs, ProjectorGraphic)
	b.Danger = ensure(t.Danger, toward, bgs, ProjectorGraphic)
	b.Border = ensure(t.Border, toward, bgs, ProjectorBorder)
	for i, c := range b.Chart {
		b.Chart[i] = ensure(c, toward, bgs, ProjectorGraphic)
	}
	return b
}

// ensure mixes c toward the colour `toward` in small steps until it reaches
// min contrast against every background. Invalid colours become `toward`.
func ensure(c, toward string, bgs []string, min float64) string {
	r, g, b, err := ParseHex(c)
	if err != nil {
		return toward
	}
	tr, tg, tb, _ := ParseHex(toward)
	for step := 0; step <= 20; step++ {
		f := float64(step) / 20
		out := hexOf(r+(tr-r)*f, g+(tg-g)*f, b+(tb-b)*f)
		if contrastAll(out, bgs) >= min {
			return out
		}
	}
	return toward
}

func contrastAll(c string, bgs []string) float64 {
	worst := math.Inf(1)
	for _, bg := range bgs {
		v, err := Contrast(c, bg)
		if err != nil {
			return 0
		}
		worst = math.Min(worst, v)
	}
	return worst
}

func hexOf(r, g, b float64) string {
	ch := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return fmt.Sprintf("#%02X%02X%02X", ch(r), ch(g), ch(b))
}

// CheckProjector validates a boosted theme against the projector targets
// and returns all violations.
func CheckProjector(t Theme) []string {
	var out []string
	need := func(name, fg string, min float64, bgs ...string) {
		for _, bg := range bgs {
			c, err := Contrast(fg, bg)
			if err != nil {
				out = append(out, fmt.Sprintf("%s: %v", name, err))
				continue
			}
			if c < min {
				out = append(out, fmt.Sprintf("%s: contrast %.2f < %.1f (%s on %s)", name, c, min, fg, bg))
			}
		}
	}
	bgs := append([]string{t.BG, t.Surface}, t.Gradient...)
	need("text", t.Text, ProjectorText, bgs...)
	need("muted", t.Muted, ProjectorText, bgs...)
	need("on_primary", t.OnPrimary, 4.5, t.Primary)
	need("primary", t.Primary, ProjectorGraphic, bgs...)
	need("accent", t.Accent, ProjectorGraphic, bgs...)
	need("success", t.Success, ProjectorGraphic, bgs...)
	need("danger", t.Danger, ProjectorGraphic, bgs...)
	need("border", t.Border, ProjectorBorder, bgs...)
	for i, c := range t.Chart {
		need(fmt.Sprintf("chart[%d]", i), c, ProjectorGraphic, bgs...)
	}
	for _, g := range t.Gradient {
		if !strings.EqualFold(g, t.BG) {
			out = append(out, "gradient: projector backgrounds must be solid")
			break
		}
	}
	if t.Decoration != "none" {
		out = append(out, "decoration: projector variant must not decorate")
	}
	return out
}

// projectorCSS renders the boosted variants. They apply to themed elements
// inside (or on) an element carrying data-projector, and win over the
// normal [data-theme] rules by specificity.
func projectorCSS(b *strings.Builder) {
	for _, t := range themes {
		p := Boost(t)
		fmt.Fprintf(b, `[data-projector] [data-theme="%s"],[data-projector][data-theme="%s"]{`, t.Name, t.Name)
		writeVars(b, p)
		b.WriteString("}\n")
	}
}
