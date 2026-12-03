package convert

// CSV import of the yes/no, NPS, fill-in-the-blanks and categorise polls
// and of the quiz variants (see docs/USAGE.md, "Importing questions").

import (
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// quizAliases maps CSV type names to quiz kinds.
var quizAliases = map[string]string{
	"true_false": model.QuizTrueFalse, "true_false_quiz": model.QuizTrueFalse, "truefalse": model.QuizTrueFalse,
	"type_answer": model.QuizTypeAnswer, "typed_answer": model.QuizTypeAnswer, "type_the_answer": model.QuizTypeAnswer,
	"order": model.QuizOrder, "put_in_order": model.QuizOrder, "correct_order": model.QuizOrder, "sequence": model.QuizOrder,
	"number_quiz": model.QuizNumber, "closest_wins": model.QuizNumber, "numeric_guess": model.QuizNumber,
	"match": model.QuizMatch, "matching": model.QuizMatch, "matching_pairs": model.QuizMatch, "pairs": model.QuizMatch,
	"categorize_quiz": model.QuizCategorize, "categorise_quiz": model.QuizCategorize, "sort_quiz": model.QuizCategorize,
	"graded": model.QuizGraded, "graded_text": model.QuizGraded, "graded_free_text": model.QuizGraded, "essay": model.QuizGraded,
}

// newTypeAliases maps CSV type names of the new poll types.
var newTypeAliases = map[string]model.SlideType{
	"yes_no": model.YesNo, "yesno": model.YesNo, "yes/no": model.YesNo,
	"nps": model.NPS, "net_promoter_score": model.NPS,
	"fill_blanks": model.FillBlanks, "fill_in_the_blanks": model.FillBlanks, "fill_in_the_blank": model.FillBlanks, "cloze": model.FillBlanks,
	"categorize": model.Categorize, "categorise": model.Categorize, "sort_into_categories": model.Categorize, "buckets": model.Categorize,
}

// splitPair splits "left = right" (also "->" or "→").
func splitPair(s string) (string, string, bool) {
	for _, sep := range []string{"→", "->", "="} {
		if l, r, ok := strings.Cut(s, sep); ok {
			return strings.TrimSpace(l), strings.TrimSpace(r), true
		}
	}
	return s, "", false
}

// csvNewType fills the settings of a new poll type or quiz variant from a
// CSV row. It reports false (after recording an error) when the row is
// unusable; numbers of the number quiz are read by the caller.
func csvNewType(s *model.Slide, opts, correct, cats []string, get func(string) string, issue func(col, format string, a ...any)) bool {
	s.Explanation = get("explanation")
	s.PartialCredit = parseBool(get("partial_credit"))
	switch {
	case s.Type == model.YesNo:
		s.DontKnow = parseBool(get("dont_know")) || len(opts) == 3
		s.Options = nil
		for i, id := range []string{model.YesID, model.NoID, model.UnsureID} {
			if i < len(opts) {
				s.Options = append(s.Options, model.Option{ID: id, Label: opts[i]})
			}
		}
	case s.Type == model.NPS:
		s.Options = nil
	case s.Type == model.FillBlanks:
		s.Options = nil
		s.Cloze = s.Body
		if model.CountBlanks(s.Cloze) == 0 && model.CountBlanks(s.Title) > 0 {
			s.Cloze = s.Title
		}
		s.Body = ""
		if model.CountBlanks(s.Cloze) == 0 {
			issue("body", "mark the blanks in the text with ___ (three underscores)")
			return false
		}
	case s.Type == model.Categorize:
		s.Categories = labelsToOptions(cats)
	case s.QuizKind == model.QuizTrueFalse:
		s.Options = nil
		if len(correct) != 1 {
			issue("correct", "give true or false")
			return false
		}
		s.Correct = []string{model.FalseID}
		if parseBool(correct[0]) || strings.EqualFold(correct[0], "true") || strings.EqualFold(correct[0], "tosi") || strings.EqualFold(correct[0], "sandt") {
			s.Correct = []string{model.TrueID}
		}
	case s.QuizKind == model.QuizTypeAnswer || s.QuizKind == model.QuizGraded:
		s.Options = nil
		s.Accepted = append(correct, opts...)
		s.Fuzzy = parseBool(get("fuzzy"))
	case s.QuizKind == model.QuizOrder:
		// Options are given in the correct order.
	case s.QuizKind == model.QuizMatch:
		for i, o := range opts {
			l, r, ok := splitPair(o)
			if !ok {
				issue("options", "write each pair as \"left = right\" (%q)", textutil.Line(o, 40))
				return false
			}
			s.Options[i].Label, s.Options[i].Match = l, r
		}
	case s.QuizKind == model.QuizCategorize:
		s.Categories = labelsToOptions(cats)
		byLabel := map[string]string{}
		for _, c := range s.Categories {
			byLabel[strings.ToLower(c.Label)] = c.ID
		}
		for i, o := range opts {
			l, r, ok := splitPair(o)
			id := byLabel[strings.ToLower(r)]
			if !ok || id == "" {
				issue("options", "write each item as \"item = category\" with a category from the categories column (%q)", textutil.Line(o, 40))
				return false
			}
			s.Options[i].Label, s.Options[i].Match = l, id
		}
	}
	return true
}
