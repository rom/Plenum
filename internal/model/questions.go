package model

// Validation for the yes/no, NPS, fill-in-the-blanks and categorise poll
// types and their answers, and the word cloud orientation setting.

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Limits of the poll types.
const (
	MaxBlanks     = 10
	NPSMax        = 10
	UnsureID      = "unsure"
	YesID         = "yes"
	NoID          = "no"
	MaxBlankRunes = 100
)

// Cloud layouts: how words of a word cloud are oriented.
const (
	CloudHorizontal = "horizontal"
	CloudMixed      = "mixed"
	CloudVertical   = "vertical"
)

// CloudLayouts lists the accepted cloud layouts ("" means mixed).
var CloudLayouts = []string{CloudHorizontal, CloudMixed, CloudVertical}

// blankRe finds the blanks of a fill-in-the-blanks text.
var blankRe = regexp.MustCompile(`_{3,}`)

// CountBlanks returns the number of blanks (runs of three or more
// underscores) in a fill-in-the-blanks text.
func CountBlanks(cloze string) int { return len(blankRe.FindAllStringIndex(cloze, -1)) }

// ClozeParts splits a fill-in-the-blanks text at its blanks: n blanks give
// n+1 parts.
func ClozeParts(cloze string) []string { return blankRe.Split(cloze, -1) }

var yesNoLabels = map[string][3]string{
	"en": {"Yes", "No", "Don't know"}, "sv": {"Ja", "Nej", "Vet inte"}, "nb": {"Ja", "Nei", "Vet ikke"},
	"da": {"Ja", "Nej", "Ved ikke"}, "fi": {"Kyllä", "Ei", "En tiedä"},
}

var npsLabels = map[string][2]string{
	"en": {"Not at all likely", "Extremely likely"}, "sv": {"Inte alls troligt", "Extremt troligt"},
	"nb": {"Ikke sannsynlig", "Svært sannsynlig"}, "da": {"Slet ikke sandsynligt", "Meget sandsynligt"},
	"fi": {"Ei lainkaan todennäköistä", "Erittäin todennäköistä"},
}

func normalizeCloudLayout(s *Slide, f func(string) string) error {
	if s.CloudLayout == CloudMixed {
		s.CloudLayout = ""
	}
	if s.CloudLayout != "" && !oneOf(s.CloudLayout, CloudLayouts) {
		return verr(f("cloud_layout"), "must be horizontal, mixed or vertical")
	}
	return nil
}

// normalizeQuestion validates the settings of the newer poll types.
func normalizeQuestion(s *Slide, f func(string) string, lang string) error {
	var err error
	switch s.Type {
	case YesNo:
		l := labelsFor(yesNoLabels, lang)
		ids, defs := []string{YesID, NoID}, []string{l[0], l[1]}
		if s.DontKnow {
			ids, defs = append(ids, UnsureID), append(defs, l[2])
		}
		s.Options = fixedOptions(s.Options, ids, defs)
		s.MaxChoices = 1
	case NPS:
		s.Options = nil
		l := labelsFor(npsLabels, lang)
		if s.MinLabel == "" {
			s.MinLabel = l[0]
		}
		if s.MaxLabel == "" {
			s.MaxLabel = l[1]
		}
	case FillBlanks:
		s.Options = nil
		s.Cloze = textutil.Block(s.Cloze, MaxBodyRunes)
		n := CountBlanks(s.Cloze)
		if n == 0 {
			return verr(f("cloze"), "mark at least one blank with ___")
		}
		if n > MaxBlanks {
			return verr(f("cloze"), "at most %d blanks", MaxBlanks)
		}
		s.MaxLength = clampDefault(s.MaxLength, 1, MaxBlankRunes, 40)
		return normalizeCloudLayout(s, f)
	case Categorize:
		if s.Categories, err = normalizeOptions(f("categories"), s.Categories, 2, MaxCategories); err != nil {
			return err
		}
		if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxCategorizeItems); err != nil {
			return err
		}
	}
	return nil
}

// clearQuestion drops poll settings that do not apply to the slide.
func clearQuestion(s *Slide) {
	if s.Type != YesNo {
		s.DontKnow = false
	}
	if s.Type != FillBlanks {
		s.Cloze = ""
	}
	if s.Type != Categorize && !s.IsQuiz(QuizCategorize) && s.Type != QuadrantNotes {
		s.Categories = nil
	}
	if s.Type != WordCloud && s.Type != FillBlanks {
		s.CloudLayout = ""
	}
	if s.Type == NPS || s.Type == Categorize || s.Type == YesNo {
		s.MaxLength = 0
	}
}

// normalizeQuestionAnswer validates answers to the newer poll types.
func normalizeQuestionAnswer(s *Slide, a Answer) (Answer, error) {
	switch s.Type {
	case NPS:
		if a.Number == nil {
			return Answer{}, verr("number", "choose a score")
		}
		v := *a.Number
		if !finite(v) || v != math.Trunc(v) || v < 0 || v > NPSMax {
			return Answer{}, verr("number", "choose a whole number from 0 to %d", NPSMax)
		}
		return Answer{Number: &v}, nil
	case FillBlanks:
		n := CountBlanks(s.Cloze)
		if len(a.Blanks) == 0 || len(a.Blanks) > n {
			return Answer{}, verr("blanks", "fill in the blanks")
		}
		out := make([]string, n)
		filled := false
		for i, b := range a.Blanks {
			if textutil.RuneLen(b) > s.MaxLength*4+64 {
				return Answer{}, verr("blanks", "an answer is too long")
			}
			out[i] = textutil.Line(b, s.MaxLength)
			filled = filled || out[i] != ""
		}
		if !filled {
			return Answer{}, verr("blanks", "fill in at least one blank")
		}
		return Answer{Blanks: out}, nil
	}
	m, err := normalizeBuckets(a.Buckets, optionSet(s.Options), optionSet(s.Categories), false)
	if err != nil {
		return Answer{}, err
	}
	return Answer{Buckets: m}, nil
}

// BlankKey is the grouping key of a fill-in-the-blanks answer.
func BlankKey(s string) string { return textutil.NormalizeWord(s, MaxBlankRunes) }

// ClozeText renders a cloze with the blanks filled (exports).
func ClozeText(cloze string, blanks []string) string {
	parts := ClozeParts(cloze)
	var b strings.Builder
	for i, p := range parts {
		b.WriteString(p)
		if i < len(parts)-1 {
			v := ""
			if i < len(blanks) {
				v = blanks[i]
			}
			if v == "" {
				v = "___"
			}
			fmt.Fprintf(&b, "[%s]", v)
		}
	}
	return b.String()
}
