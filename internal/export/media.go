package export

// Export of slider results (target and closeness) in sheets and reports.
// Image choice results are ordinary option results (see results.go).

import (
	"strconv"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func correctLabel(sl *model.Slide) string {
	if sl.Type == model.Slider {
		return "Target ✓"
	}
	return "Correct ✓"
}

// sliderSummary returns the Summary rows of a slider's closeness figures.
func sliderSummary(sl *model.Slide, nr *live.NumberResult, row func(item, count, avg, pct string) []string) [][]string {
	if sl.Type != model.Slider || nr.MAE == nil || nr.Within == nil || nr.Tolerance == nil {
		return nil
	}
	c := strconv.Itoa(nr.Count)
	return [][]string{
		row("Mean absolute error", c, withUnit(*nr.MAE, sl.Unit), ""),
		row("Within ± "+withUnit(*nr.Tolerance, sl.Unit), c, "", f1(*nr.Within)),
	}
}

// sliderLabel holds the report texts for slider targets in a language.
type sliderLabel struct{ Target, Tolerance, MAE, Within string }

var sliderLabels = map[string]sliderLabel{
	"en": {"Target", "Tolerance", "Mean absolute error", "Within tolerance"},
	"sv": {"Målvärde", "Tolerans", "Medelavvikelse", "Inom toleransen"},
	"nb": {"Målverdi", "Toleranse", "Gjennomsnittlig avvik", "Innenfor toleransen"},
	"da": {"Målværdi", "Tolerance", "Gennemsnitlig afvigelse", "Inden for tolerancen"},
	"fi": {"Tavoitearvo", "Toleranssi", "Keskimääräinen poikkeama", "Toleranssin sisällä"},
}

// sliderBlocks returns a stats block with a slider's target and how close
// the audience came (reports are built from presenter results, so the
// target is included whether or not it was revealed live).
func sliderBlocks(sl *model.Slide, r *live.Results, lang string) []Block {
	nr := r.Number
	if sl.Type != model.Slider || nr == nil || nr.Correct == nil || nr.MAE == nil || nr.Within == nil || nr.Tolerance == nil {
		return nil
	}
	l, ok := sliderLabels[lang]
	if !ok {
		l = sliderLabels["en"]
	}
	unit := clip(sl.Unit, model.MaxUnitRunes)
	u := func(v float64) string {
		if unit == "" {
			return numText(v)
		}
		return numText(v) + " " + unit
	}
	return []Block{{Kind: KindStats, Rows: [][]string{
		{l.Target, u(*nr.Correct)}, {l.Tolerance, "± " + u(*nr.Tolerance)},
		{l.MAE, u(*nr.MAE)}, {l.Within, pct(*nr.Within)},
	}}}
}
