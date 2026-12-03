package model

// Two-axis positioning: the matrix slide type with axis presets, labels at
// both ends of each axis, item images and an optional grid of discrete
// steps. Positions stay 0..MatrixMax on both axes (0.1 resolution when
// continuous, which the web app shows as 0–100).

import (
	"fmt"
	"math"

	"github.com/rom/plenum/internal/textutil"
)

// MatrixPresets are the named axis pairs of a two-axis positioning slide
// ("" is custom).
var MatrixPresets = []string{
	"effort_impact", "likelihood_consequence", "urgency_importance", "interest_influence", "confidence_impact",
	"readiness_criticality", "feasibility_desirability", "knowledge_confidence", "value_risk", "detection_impact",
}

// MaxMatrixSteps bounds Slide.Steps (0 is continuous).
const MaxMatrixSteps = 11

// matrixPresetAxes holds the horizontal and vertical axis names of each
// preset per language.
var matrixPresetAxes = map[string]map[string][2]string{
	"effort_impact": {
		"en": {"Effort", "Expected impact"}, "sv": {"Insats", "Förväntad effekt"}, "nb": {"Innsats", "Forventet effekt"},
		"da": {"Indsats", "Forventet effekt"}, "fi": {"Työmäärä", "Odotettu vaikutus"},
	},
	"likelihood_consequence": {
		"en": {"Likelihood", "Consequence"}, "sv": {"Sannolikhet", "Konsekvens"}, "nb": {"Sannsynlighet", "Konsekvens"},
		"da": {"Sandsynlighed", "Konsekvens"}, "fi": {"Todennäköisyys", "Seuraus"},
	},
	"urgency_importance": {
		"en": {"Urgency", "Importance"}, "sv": {"Brådska", "Vikt"}, "nb": {"Hast", "Viktighet"},
		"da": {"Hast", "Vigtighed"}, "fi": {"Kiireellisyys", "Tärkeys"},
	},
	"interest_influence": {
		"en": {"Stakeholder interest", "Stakeholder influence"}, "sv": {"Intressentens intresse", "Intressentens inflytande"},
		"nb": {"Interessentens interesse", "Interessentens innflytelse"}, "da": {"Interessentens interesse", "Interessentens indflydelse"},
		"fi": {"Sidosryhmän kiinnostus", "Sidosryhmän vaikutusvalta"},
	},
	"confidence_impact": {
		"en": {"Confidence in an assumption", "Impact if wrong"}, "sv": {"Tilltro till antagandet", "Påverkan om det är fel"},
		"nb": {"Tillit til antagelsen", "Konsekvens hvis den er feil"}, "da": {"Tiltro til antagelsen", "Konsekvens hvis den er forkert"},
		"fi": {"Luottamus oletukseen", "Vaikutus, jos se on väärä"},
	},
	"readiness_criticality": {
		"en": {"Readiness", "Criticality"}, "sv": {"Beredskap", "Kritikalitet"}, "nb": {"Beredskap", "Kritikalitet"},
		"da": {"Parathed", "Kritikalitet"}, "fi": {"Valmius", "Kriittisyys"},
	},
	"feasibility_desirability": {
		"en": {"Feasibility", "Desirability"}, "sv": {"Genomförbarhet", "Önskvärdhet"}, "nb": {"Gjennomførbarhet", "Ønskelighet"},
		"da": {"Gennemførlighed", "Ønskværdighed"}, "fi": {"Toteutettavuus", "Haluttavuus"},
	},
	"knowledge_confidence": {
		"en": {"Demonstrated knowledge", "Self-rated confidence"}, "sv": {"Påvisad kunskap", "Självskattad säkerhet"},
		"nb": {"Påvist kunnskap", "Egenvurdert sikkerhet"}, "da": {"Påvist viden", "Selvvurderet sikkerhed"},
		"fi": {"Osoitettu osaaminen", "Itse arvioitu varmuus"},
	},
	"value_risk": {
		"en": {"Business value", "Implementation risk"}, "sv": {"Affärsvärde", "Genomföranderisk"}, "nb": {"Forretningsverdi", "Gjennomføringsrisiko"},
		"da": {"Forretningsværdi", "Implementeringsrisiko"}, "fi": {"Liiketoiminta-arvo", "Toteutusriski"},
	},
	"detection_impact": {
		"en": {"Detection capability", "Potential impact"}, "sv": {"Upptäcktsförmåga", "Möjlig påverkan"}, "nb": {"Deteksjonsevne", "Mulig konsekvens"},
		"da": {"Detektionsevne", "Mulig konsekvens"}, "fi": {"Havaitsemiskyky", "Mahdollinen vaikutus"},
	},
}

var axisEndLabels = map[string][2]string{
	"en": {"Low", "High"}, "sv": {"Låg", "Hög"}, "nb": {"Lav", "Høy"}, "da": {"Lav", "Høj"}, "fi": {"Matala", "Korkea"},
}

// PresetAxes returns the axis names of a positioning preset in lang.
func PresetAxes(preset, lang string) (x, y string, ok bool) {
	m, ok := matrixPresetAxes[preset]
	if !ok {
		return "", "", false
	}
	l := labelsFor(m, lang)
	return l[0], l[1], true
}

// normalizePositioning validates the two-axis positioning settings of a
// matrix slide. Axis names and end labels default from the preset.
func normalizePositioning(s *Slide, f func(string) string, lang string) error {
	if s.Preset != "" && !oneOf(s.Preset, MatrixPresets) {
		return verr(f("preset"), "unknown preset %q", s.Preset)
	}
	if x, y, ok := PresetAxes(s.Preset, lang); ok {
		if s.XLabel == "" {
			s.XLabel = x
		}
		if s.YLabel == "" {
			s.YLabel = y
		}
		ends := labelsFor(axisEndLabels, lang)
		for _, p := range []*string{&s.XMinLabel, &s.YMinLabel} {
			if *p == "" {
				*p = ends[0]
			}
		}
		for _, p := range []*string{&s.XMaxLabel, &s.YMaxLabel} {
			if *p == "" {
				*p = ends[1]
			}
		}
	}
	for _, p := range []*string{&s.XMinLabel, &s.XMaxLabel, &s.YMinLabel, &s.YMaxLabel} {
		*p = textutil.Line(*p, MaxLabelRunes)
	}
	if s.Steps != 0 && (s.Steps < 2 || s.Steps > MaxMatrixSteps) {
		return verr(f("steps"), "use 0 (continuous) or 2 to %d steps", MaxMatrixSteps)
	}
	return requireItemAlt(s, f)
}

// requireItemAlt makes image-only items (positioning, best–worst,
// pairwise) carry a text alternative.
func requireItemAlt(s *Slide, f func(string) string) error {
	for i, o := range s.Options {
		if o.Image != "" && o.Alt == "" && o.Label == "" {
			return verr(fmt.Sprintf("%s[%d].alt", f("options"), i), "describe the image")
		}
	}
	return nil
}

// clearPositioning drops positioning settings from other slide types.
func clearPositioning(s *Slide) {
	if s.Type != Matrix {
		s.XMinLabel, s.XMaxLabel, s.YMinLabel, s.YMaxLabel, s.Steps = "", "", "", "", 0
	}
}

// Text is the option's label, or its image's text alternative.
func (o Option) Text() string {
	if o.Label != "" {
		return o.Label
	}
	return o.Alt
}

// MatchText is the right-hand side of a matching pair as text: the text,
// or the image's text alternative.
func (o Option) MatchText() string {
	if o.Match != "" {
		return o.Match
	}
	return o.MatchAlt
}

// SnapMatrix snaps a coordinate to the slide's grid: steps evenly spaced
// values from 0 to MatrixMax, or 0.1 resolution when continuous.
func (s *Slide) SnapMatrix(v float64) float64 {
	if s.Steps < 2 {
		return roundTo(v, 10)
	}
	unit := float64(MatrixMax) / float64(s.Steps-1)
	return cleanFloat(roundTo(math.Round(v/unit)*unit, 1e4))
}

// Quadrant returns the quadrant of a matrix position: 0 top left, 1 top
// right, 2 bottom left, 3 bottom right. Points on the middle lines count
// to the right and to the top.
func Quadrant(p Point) int {
	q := 0
	if p.Y < MatrixMax/2.0 {
		q = 2
	}
	if p.X >= MatrixMax/2.0 {
		q++
	}
	return q
}
