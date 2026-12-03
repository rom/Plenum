package convert

// CSV import of the exercise types (quadrant notes, prediction,
// before/after, best–worst, pairwise) and of two-axis positioning (see
// docs/USAGE.md, "Importing questions").

import (
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// exerciseAliases maps CSV type names of the exercise types.
var exerciseAliases = map[string]model.SlideType{
	"quadrant_notes": model.QuadrantNotes, "quadrant_brainstorm": model.QuadrantNotes, "quadrants": model.QuadrantNotes, "swot": model.QuadrantNotes, "retro": model.QuadrantNotes,
	"prediction": model.Prediction, "predict": model.Prediction, "predict_reveal_reflect": model.Prediction,
	"before_after": model.BeforeAfter, "before/after": model.BeforeAfter, "pre_post": model.BeforeAfter,
	"best_worst": model.BestWorst, "maxdiff": model.BestWorst, "best_worst_scaling": model.BestWorst,
	"pairwise": model.Pairwise, "pairwise_comparison": model.Pairwise, "this_or_that": model.Pairwise,
	"matrix": model.Matrix, "positioning": model.Matrix, "two_axis": model.Matrix, "2x2": model.Matrix,
}

// isExercise reports whether t is read by csvExercise.
func isExercise(t model.SlideType) bool {
	for _, x := range exerciseAliases {
		if x == t {
			return true
		}
	}
	return false
}

// csvExercise fills the settings of an exercise type from a CSV row. It
// reports false (after recording an error) when the row is unusable;
// numbers of a number prediction are read by the caller.
func csvExercise(s *model.Slide, correct, cats []string, get func(string) string, issue func(col, format string, a ...any)) bool {
	s.Preset = strings.ToLower(strings.TrimSpace(get("preset")))
	s.Format = strings.ToLower(strings.TrimSpace(get("format")))
	s.Explanation = get("explanation")
	for name, dst := range map[string]*int{"rounds": &s.Rounds, "set_size": &s.SetSize, "steps": &s.Steps} {
		if v := get(name); v != "" {
			n, ok := parseInt(v)
			if !ok {
				issue(name, "%q is not a whole number", textutil.Line(v, 40))
				return false
			}
			*dst = n
		}
	}
	switch s.Type {
	case model.QuadrantNotes:
		s.Options = nil
		if len(cats) > 0 {
			if len(cats) != model.QuadrantAreas {
				issue("categories", "give exactly four areas (or a preset: swot, start_stop, four_ls)")
				return false
			}
			s.Categories = labelsToOptions(cats)
		}
	case model.Prediction:
		if s.Format == "" && len(s.Options) == 0 {
			s.Format = model.FormatNumber
		}
		if s.Format != model.FormatNumber && len(correct) > 0 {
			ids, bad := matchCorrect(correct, s.Options)
			if bad != "" {
				issue("correct", "%q is not one of the options (give the option text or its number, 1 = first)", textutil.Line(bad, 60))
				return false
			}
			s.Correct = ids
		}
	case model.BeforeAfter:
		if len(correct) > 0 && len(s.Options) > 0 {
			ids, bad := matchCorrect(correct, s.Options)
			if bad != "" {
				issue("correct", "%q is not one of the options (give the option text or its number, 1 = first)", textutil.Line(bad, 60))
				return false
			}
			s.Correct = ids
		}
	case model.Matrix:
		s.XLabel, s.YLabel = get("x_label"), get("y_label")
		if len(cats) > 0 {
			if len(cats) != 4 {
				issue("categories", "give four quadrant names: top left, top right, bottom left, bottom right")
				return false
			}
			s.Quadrants = cats
		}
	}
	return true
}

// csvConfidence reads the confidence column of choice and quiz rows.
func csvConfidence(s *model.Slide, get func(string) string) {
	if parseBool(get("confidence")) && (s.Type == model.MultipleChoice || s.Type == model.Quiz || s.Type == model.YesNo || s.Type == model.ImageChoice) {
		s.Confidence = true
	}
}
