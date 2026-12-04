package model

// Quiz variants. Every variant is a slide of type quiz, so the shared
// quiz machinery (timer, reveal, team play, leaderboard) applies to all of
// them; QuizKind selects how the question is asked and scored:
//
//   - "" (choice): pick the correct option (the classic quiz)
//   - true_false: a statement that is true or false
//   - type_answer: type the answer; matched against accepted answers
//   - order: put the items in the correct order
//   - number: guess a number; the closer, the more points
//   - match: connect each left item to its right-hand partner
//   - categorize: sort items into the correct categories
//   - graded: free text, auto-accepted from a list or graded by hand
//   - pin: place a pin on the image; correct inside a marked area
//     (see pinquiz.go)
//
// QuizCredit gives the share of the points an answer earns; the live
// session multiplies it with the speed bonus (see live.quizScore).

import (
	"fmt"
	"math"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Quiz kinds (QuizChoice is stored as "").
const (
	QuizChoice     = ""
	QuizTrueFalse  = "true_false"
	QuizTypeAnswer = "type_answer"
	QuizOrder      = "order"
	QuizNumber     = "number"
	QuizMatch      = "match"
	QuizCategorize = "categorize"
	QuizGraded     = "graded"
	QuizPin        = "pin"
)

// QuizKinds lists the quiz kinds in display order ("choice" is the
// classic quiz).
var QuizKinds = []string{"choice", QuizTrueFalse, QuizTypeAnswer, QuizOrder, QuizNumber, QuizMatch, QuizCategorize, QuizGraded, QuizPin}

// Limits of the quiz variants.
const (
	MaxAccepted         = 20
	MaxExplanationRunes = 1000
	MaxOrderItems       = 10
	MaxMatchPairs       = 8
	MaxCategories       = 6
	MaxCategorizeItems  = 20
	MaxGradeComment     = 500
	// TrueID and FalseID are the option ids of a true/false quiz.
	TrueID  = "true"
	FalseID = "false"
)

// Grade statuses of a graded free-text answer.
const (
	GradeCorrect   = "correct"
	GradeIncorrect = "incorrect"
	GradePartial   = "partial"
)

// Grade is the verdict on a graded free-text answer.
type Grade struct {
	Status string `json:"status"`
	// Points awarded (0..the slide's points).
	Points  int    `json:"points"`
	Comment string `json:"comment,omitempty"`
	// Auto is set when the answer matched an accepted answer.
	Auto bool `json:"auto,omitempty"`
}

var trueFalseLabels = map[string][2]string{
	"en": {"True", "False"}, "sv": {"Sant", "Falskt"}, "nb": {"Sant", "Usant"},
	"da": {"Sandt", "Falsk"}, "fi": {"Tosi", "Epätosi"},
}

func labelsFor[T any](m map[string]T, lang string) T {
	if v, ok := m[lang]; ok {
		return v
	}
	return m["en"]
}

// Kind returns the quiz kind of a quiz slide ("" for other slides).
func (s *Slide) Kind() string {
	if s.Type != Quiz {
		return ""
	}
	return s.QuizKind
}

// IsQuiz reports whether s is a quiz slide of the given kind.
func (s *Slide) IsQuiz(kind string) bool { return s.Type == Quiz && s.QuizKind == kind }

// fixedOptions returns options with the given ids, keeping labels the
// author set and filling the others with defaults.
func fixedOptions(have []Option, ids, defaults []string) []Option {
	byID := map[string]string{}
	for _, o := range have {
		byID[o.ID] = textutil.Line(o.Label, MaxLabelRunes)
	}
	out := make([]Option, len(ids))
	for i, id := range ids {
		l := byID[id]
		if l == "" {
			l = defaults[i]
		}
		out[i] = Option{ID: id, Label: l}
	}
	return out
}

// normalizeAccepted cleans a list of accepted answers, dropping blanks
// and duplicates (by matching key).
func normalizeAccepted(field string, in []string, min int) ([]string, error) {
	if len(in) > MaxAccepted {
		return nil, verr(field, "at most %d accepted answers", MaxAccepted)
	}
	seen := map[string]bool{}
	var out []string
	for _, a := range in {
		a = textutil.Line(a, MaxLabelRunes)
		k := textutil.AnswerKey(a)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, a)
	}
	if len(out) < min {
		return nil, verr(field, "add at least one accepted answer")
	}
	return out, nil
}

func normalizeQuiz(s *Slide, f func(string) string, lang string) error {
	if s.QuizKind == "choice" {
		s.QuizKind = QuizChoice
	}
	var err error
	switch s.QuizKind {
	case QuizChoice:
		err = normalizeChoiceQuiz(s, f)
	case QuizTrueFalse:
		l := labelsFor(trueFalseLabels, lang)
		s.Options = fixedOptions(s.Options, []string{TrueID, FalseID}, l[:])
		if len(s.Correct) != 1 {
			return verr(f("correct"), "mark the statement true or false")
		}
		err = checkCorrect(s, f)
	case QuizTypeAnswer:
		s.Options = nil
		s.Accepted, err = normalizeAccepted(f("accepted"), s.Accepted, 1)
		s.MaxLength = clampDefault(s.MaxLength, 1, MaxLabelRunes, 100)
	case QuizGraded:
		s.Options = nil
		s.Accepted, err = normalizeAccepted(f("accepted"), s.Accepted, 0)
		s.MaxLength = clampDefault(s.MaxLength, 1, 2000, 500)
	case QuizOrder:
		s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxOrderItems)
	case QuizNumber:
		if err = normalizeSlider(s, f); err == nil && s.CorrectValue == nil {
			err = verr(f("correct_value"), "enter the correct value")
		}
	case QuizMatch:
		err = normalizeMatch(s, f)
	case QuizCategorize:
		err = normalizeCategorizeQuiz(s, f)
	case QuizPin:
		err = normalizePinQuiz(s, f)
	default:
		return verr(f("quiz_kind"), "unknown quiz kind %q", s.QuizKind)
	}
	if err != nil {
		return err
	}
	if s.QuizKind == QuizChoice || s.QuizKind == QuizTrueFalse {
		s.MaxChoices = 1
	} else {
		s.MaxChoices = 0
	}
	if s.QuizKind == QuizGraded {
		// Graded answers take longer to write.
		s.TimeLimit = clampDefault(s.TimeLimit, 5, 900, 60)
	} else {
		s.TimeLimit = clampDefault(s.TimeLimit, 5, 300, 20)
	}
	s.Points = clampDefault(s.Points, 10, 10000, 1000)
	s.Explanation = textutil.Block(s.Explanation, MaxExplanationRunes)
	return nil
}

func normalizeMatch(s *Slide, f func(string) string) error {
	var err error
	if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxMatchPairs); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, o := range s.Options {
		k := textutil.AnswerKey(o.Match)
		if k == "" && o.MatchImage != "" {
			// An image partner without text is told apart by its image
			// and needs a text alternative.
			if o.MatchAlt == "" {
				return verr(fmt.Sprintf("%s[%d].match_alt", f("options"), i), "describe the matching image")
			}
			k = "image:" + o.MatchImage
		}
		if k == "" {
			return verr(fmt.Sprintf("%s[%d].match", f("options"), i), "enter the matching item")
		}
		if o.Image != "" && o.Label == "" && o.Alt == "" {
			return verr(fmt.Sprintf("%s[%d].alt", f("options"), i), "describe the image")
		}
		if seen[k] {
			return verr(fmt.Sprintf("%s[%d].match", f("options"), i), "matching items must differ")
		}
		seen[k] = true
	}
	return nil
}

func normalizeCategorizeQuiz(s *Slide, f func(string) string) error {
	var err error
	if s.Categories, err = normalizeOptions(f("categories"), s.Categories, 2, MaxCategories); err != nil {
		return err
	}
	if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxCategorizeItems); err != nil {
		return err
	}
	cats := optionSet(s.Categories)
	for i, o := range s.Options {
		if !cats[o.Match] {
			return verr(fmt.Sprintf("%s[%d].match", f("options"), i), "choose the correct category")
		}
	}
	return nil
}

// clearQuiz drops quiz settings that do not apply to the slide.
func clearQuiz(s *Slide) {
	k := s.Kind()
	if s.Type != Quiz {
		s.QuizKind = ""
		if s.Type != Prediction {
			s.Explanation = ""
		}
	}
	if k != QuizTypeAnswer && k != QuizGraded {
		s.Accepted = nil
		if s.Type != Crossword {
			s.Fuzzy = false
		}
	}
	if k != QuizOrder && k != QuizMatch && k != QuizPin {
		s.PartialCredit = false
	}
	if k != QuizPin {
		s.Areas = nil
		if s.Type != Jigsaw {
			s.ImageAlt = ""
		}
	}
	if s.Type == Quiz && k != QuizChoice && k != QuizTrueFalse {
		s.Correct = nil
	}
	if k != QuizMatch && k != QuizCategorize && s.Type != Crossword {
		for i := range s.Options {
			s.Options[i].Match = ""
		}
	}
	if k != QuizMatch {
		for i := range s.Options {
			s.Options[i].MatchImage, s.Options[i].MatchAlt = "", ""
		}
	}
	if s.Type != MultipleChoice && s.Type != ImageChoice && !s.IsQuiz(QuizChoice) {
		s.Shuffle = false
	}
	if s.Type == Quiz && k != QuizTypeAnswer && k != QuizGraded {
		s.MaxLength = 0
	}
}

func normalizeQuizAnswer(s *Slide, a Answer) (Answer, error) {
	var out Answer
	var err error
	switch s.QuizKind {
	case QuizChoice, QuizTrueFalse:
		out.Choices, err = uniqueValid("choices", a.Choices, optionSet(s.Options), 1, 1)
	case QuizTypeAnswer, QuizGraded:
		if textutil.RuneLen(a.Text) > s.MaxLength*4+64 {
			return Answer{}, verr("text", "too long")
		}
		if s.QuizKind == QuizGraded {
			out.Text = textutil.Block(a.Text, s.MaxLength)
		} else {
			out.Text = textutil.Line(a.Text, s.MaxLength)
		}
		if textutil.IsBlank(out.Text) {
			return Answer{}, verr("text", "enter an answer")
		}
	case QuizOrder:
		out.Order, err = uniqueValid("order", a.Order, optionSet(s.Options), len(s.Options), len(s.Options))
	case QuizNumber:
		return normalizeNumberAnswer(s, a)
	case QuizMatch:
		out.Buckets, err = normalizeBuckets(a.Buckets, optionSet(s.Options), optionSet(s.Options), true)
	case QuizCategorize:
		out.Buckets, err = normalizeBuckets(a.Buckets, optionSet(s.Options), optionSet(s.Categories), false)
	case QuizPin:
		// One pin per participant, inside the image.
		out.Pins, err = normalizePins(a.Pins, 1)
	}
	if err != nil {
		return Answer{}, err
	}
	return out, nil
}

// normalizeBuckets validates an item → target map. With distinct, every
// target may be used once (matching pairs).
func normalizeBuckets(in map[string]string, items, targets map[string]bool, distinct bool) (map[string]string, error) {
	if len(in) == 0 {
		return nil, verr("buckets", "place at least one item")
	}
	used := map[string]bool{}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if !items[k] {
			return nil, verr("buckets", "unknown item")
		}
		if !targets[v] {
			return nil, verr("buckets", "unknown category")
		}
		if distinct && used[v] {
			return nil, verr("buckets", "each item can be matched once")
		}
		used[v] = true
		out[k] = v
	}
	return out, nil
}

// AcceptsText reports whether a typed answer matches one of the slide's
// accepted answers (case, diacritics and punctuation ignored; with Fuzzy
// small typos are forgiven).
func (s *Slide) AcceptsText(text string) bool {
	k := textutil.AnswerKey(text)
	if k == "" {
		return false
	}
	for _, acc := range s.Accepted {
		ak := textutil.AnswerKey(acc)
		if ak == k {
			return true
		}
		if s.Fuzzy {
			if b := textutil.TypoBudget(ak); b > 0 && textutil.Distance(ak, k, 2*MaxLabelRunes) <= b {
				return true
			}
		}
	}
	return false
}

// NumberWindow is how far beyond the tolerance a numeric guess still earns
// points in a number quiz: a quarter of the range.
func (s *Slide) NumberWindow() float64 { return (s.MaxValue - s.MinValue) / 4 }

// QuizTolerance is the distance from the correct value that still earns
// full points in a number quiz (0 unless set).
func (s *Slide) QuizTolerance() float64 {
	if s.Tolerance != nil {
		return *s.Tolerance
	}
	return 0
}

// QuizCredit returns the share (0..1) of a quiz question's points that an
// answer earns before the speed bonus. Graded answers that are not auto
// accepted earn nothing here; their score is set by the grade.
func QuizCredit(s *Slide, a Answer) float64 {
	switch s.QuizKind {
	case QuizChoice, QuizTrueFalse:
		if len(a.Choices) != 1 {
			return 0
		}
		for _, c := range s.Correct {
			if c == a.Choices[0] {
				return 1
			}
		}
	case QuizTypeAnswer, QuizGraded:
		if s.AcceptsText(a.Text) {
			return 1
		}
	case QuizOrder:
		if len(a.Order) != len(s.Options) || len(s.Options) == 0 {
			return 0
		}
		right := 0
		for i, id := range a.Order {
			if s.Options[i].ID == id {
				right++
			}
		}
		return share(right, len(s.Options), s.PartialCredit)
	case QuizNumber:
		if a.Number == nil || s.CorrectValue == nil {
			return 0
		}
		d := math.Abs(*a.Number-*s.CorrectValue) - s.QuizTolerance()
		if d <= 1e-9 {
			return 1
		}
		w := s.NumberWindow()
		if w <= 0 {
			return 0
		}
		return math.Max(0, 1-d/w)
	case QuizMatch:
		right := 0
		for _, o := range s.Options {
			if a.Buckets[o.ID] == o.ID {
				right++
			}
		}
		return share(right, len(s.Options), s.PartialCredit)
	case QuizCategorize:
		right := 0
		for _, o := range s.Options {
			if a.Buckets[o.ID] == o.Match {
				right++
			}
		}
		return share(right, len(s.Options), true)
	case QuizPin:
		return pinCredit(s, a)
	}
	return 0
}

func share(right, total int, partial bool) float64 {
	if total == 0 {
		return 0
	}
	if right == total {
		return 1
	}
	if !partial {
		return 0
	}
	return float64(right) / float64(total)
}

// QuizCorrect reports whether a quiz answer is fully correct (graded
// answers by their grade).
func QuizCorrect(s *Slide, a Answer) bool {
	if s.QuizKind == QuizGraded {
		return a.Grade != nil && a.Grade.Status == GradeCorrect
	}
	return QuizCredit(s, a) >= 1
}

// NormalizeGrade validates a presenter's grade for a graded answer and
// returns it with its points: all for correct, none for incorrect, the
// given points (1..points-1) for partial.
func NormalizeGrade(s *Slide, status string, points int, comment string) (*Grade, error) {
	g := &Grade{Status: status, Comment: textutil.Block(comment, MaxGradeComment)}
	switch status {
	case GradeCorrect:
		g.Points = s.Points
	case GradeIncorrect:
		g.Points = 0
	case GradePartial:
		if points <= 0 || points >= s.Points {
			return nil, verr("points", "partial points must be between 1 and %d", s.Points-1)
		}
		g.Points = points
	default:
		return nil, verr("status", "must be correct, incorrect or partial")
	}
	return g, nil
}

// QuizAnswerText renders a quiz answer as text (exports and grading).
func QuizAnswerText(s *Slide, a Answer) string {
	lb := map[string]string{}
	for _, o := range s.Options {
		lb[o.ID] = o.Label
	}
	var out []string
	switch s.QuizKind {
	case QuizChoice, QuizTrueFalse:
		for _, c := range a.Choices {
			out = append(out, lb[c])
		}
	case QuizTypeAnswer, QuizGraded:
		return a.Text
	case QuizOrder:
		for i, id := range a.Order {
			out = append(out, fmt.Sprintf("%d. %s", i+1, lb[id]))
		}
	case QuizNumber:
		if a.Number != nil {
			v := fmt.Sprint(*a.Number)
			if s.Unit != "" {
				v += " " + s.Unit
			}
			return v
		}
	case QuizMatch:
		right := map[string]string{}
		for _, o := range s.Options {
			right[o.ID] = o.MatchText()
		}
		for _, o := range s.Options {
			if v, ok := a.Buckets[o.ID]; ok {
				out = append(out, o.Text()+" → "+right[v])
			}
		}
	case QuizCategorize:
		cats := map[string]string{}
		for _, c := range s.Categories {
			cats[c.ID] = c.Label
		}
		for _, o := range s.Options {
			if v, ok := a.Buckets[o.ID]; ok {
				out = append(out, o.Label+" → "+cats[v])
			}
		}
	case QuizPin:
		for _, p := range a.Pins {
			out = append(out, PinText(p))
		}
	}
	return strings.Join(out, "; ")
}
