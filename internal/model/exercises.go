package model

// Validation for the exercise types added in v0.7: quadrant brainstorming,
// prediction → reveal → reflection, before/after assessment, best–worst
// choice and pairwise comparison, plus the optional confidence rating on
// quiz and choice questions. Two-axis positioning extends the matrix type
// (see positioning.go).
//
// Best–worst sets and pairwise pairs are drawn per participant with a
// deterministic generator (Schedule) that the web app mirrors, so a phone
// can show its rounds offline and the server can check every answer
// against the same schedule.

import (
	"fmt"
	"math"

	"github.com/rom/plenum/internal/textutil"
)

// Exercise slide types.
const (
	QuadrantNotes SlideType = "quadrant_notes"
	Prediction    SlideType = "prediction"
	BeforeAfter   SlideType = "before_after"
	BestWorst     SlideType = "best_worst"
	Pairwise      SlideType = "pairwise"
)

// Limits of the exercise types.
const (
	QuadrantAreas      = 4
	MaxNotesPerPerson  = 20
	MaxNoteRunes       = 280
	MaxReflectionRunes = 1000
	MaxReflections     = 3
	MaxExerciseItems   = 20
	MaxBWSetSize       = 8
	MaxBWRounds        = 15
	MaxPairRounds      = 40
	// ConfidenceMax is the top of the confidence rating (1..ConfidenceMax);
	// ConfidentFrom and above counts as confident.
	ConfidenceMax = 4
	ConfidentFrom = 3
)

// Formats of prediction and before/after slides.
const (
	FormatChoice     = "choice"
	FormatNumber     = "number"
	FormatScale      = "scale"
	FormatConfidence = "confidence"
)

// Phases of prediction and before/after slides (live state).
const (
	PhasePredict = "predict"
	PhaseReflect = "reflect"
	PhaseBefore  = "before"
	PhaseAfter   = "after"
)

// QuadrantPresets are the named area sets of a quadrant brainstorm ("" is
// custom).
var QuadrantPresets = []string{"swot", "start_stop", "four_ls"}

var quadrantPresetLabels = map[string]map[string][4]string{
	"swot": {
		"en": {"Strengths", "Weaknesses", "Opportunities", "Threats"},
		"sv": {"Styrkor", "Svagheter", "Möjligheter", "Hot"},
		"nb": {"Styrker", "Svakheter", "Muligheter", "Trusler"},
		"da": {"Styrker", "Svagheder", "Muligheder", "Trusler"},
		"fi": {"Vahvuudet", "Heikkoudet", "Mahdollisuudet", "Uhat"},
	},
	"start_stop": {
		"en": {"Start", "Stop", "Continue", "More / less"},
		"sv": {"Börja", "Sluta", "Fortsätta", "Mer / mindre"},
		"nb": {"Begynne", "Slutte", "Fortsette", "Mer / mindre"},
		"da": {"Begynde", "Stoppe", "Fortsætte", "Mere / mindre"},
		"fi": {"Aloita", "Lopeta", "Jatka", "Enemmän / vähemmän"},
	},
	"four_ls": {
		"en": {"Liked", "Learned", "Lacked", "Longed for"},
		"sv": {"Gillade", "Lärde oss", "Saknade", "Längtade efter"},
		"nb": {"Likte", "Lærte", "Manglet", "Lengtet etter"},
		"da": {"Kunne lide", "Lærte", "Manglede", "Længtes efter"},
		"fi": {"Pidimme", "Opimme", "Puuttui", "Kaipasimme"},
	},
}

var bestWorstLabels = map[string][2]string{
	"en": {"Most important", "Least important"}, "sv": {"Viktigast", "Minst viktig"},
	"nb": {"Viktigst", "Minst viktig"}, "da": {"Vigtigst", "Mindst vigtig"},
	"fi": {"Tärkein", "Vähiten tärkeä"},
}

var confidenceLabels = map[string][2]string{
	"en": {"Not at all confident", "Very confident"}, "sv": {"Inte alls säker", "Mycket säker"},
	"nb": {"Ikke sikker i det hele tatt", "Svært sikker"}, "da": {"Slet ikke sikker", "Meget sikker"},
	"fi": {"En lainkaan varma", "Erittäin varma"},
}

// ConfidenceAllowed reports whether a slide can ask for a confidence
// rating with the answer: quizzes and choice questions.
func (s *Slide) ConfidenceAllowed() bool {
	switch s.Type {
	case Quiz, MultipleChoice, ImageChoice, YesNo:
		return true
	}
	return false
}

// Confident reports whether a confidence rating counts as confident.
func Confident(level int) bool { return level >= ConfidentFrom }

// normalizeExercise validates the settings of the exercise types.
func normalizeExercise(s *Slide, f func(string) string, lang string) error {
	var err error
	switch s.Type {
	case QuadrantNotes:
		return normalizeQuadrantNotes(s, f, lang)
	case Prediction:
		return normalizePrediction(s, f)
	case BeforeAfter:
		return normalizeBeforeAfter(s, f, lang)
	case BestWorst:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 3, MaxExerciseItems); err != nil {
			return err
		}
		n := len(s.Options)
		if s.SetSize == 0 {
			s.SetSize = n
			if n > 6 {
				s.SetSize = 4
			}
		}
		if s.SetSize < 3 || s.SetSize > min(n, MaxBWSetSize) {
			return verr(f("set_size"), "show from 3 to %d items per round", min(n, MaxBWSetSize))
		}
		if s.SetSize == n {
			s.Rounds = 1
		} else if s.Rounds == 0 {
			s.Rounds = min(MaxBWRounds, (2*n+s.SetSize-1)/s.SetSize)
		}
		if s.Rounds < 1 || s.Rounds > MaxBWRounds {
			return verr(f("rounds"), "from 1 to %d rounds", MaxBWRounds)
		}
		if err := requireItemAlt(s, f); err != nil {
			return err
		}
		l := labelsFor(bestWorstLabels, lang)
		if s.MaxLabel == "" {
			s.MaxLabel = l[0]
		}
		if s.MinLabel == "" {
			s.MinLabel = l[1]
		}
	case Pairwise:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 3, MaxExerciseItems); err != nil {
			return err
		}
		pairs := len(s.Options) * (len(s.Options) - 1) / 2
		hi := min(pairs, MaxPairRounds)
		if s.Rounds == 0 {
			s.Rounds = min(pairs, 10)
		}
		if s.Rounds < 1 || s.Rounds > hi {
			return verr(f("rounds"), "from 1 to %d rounds", hi)
		}
		return requireItemAlt(s, f)
	}
	return nil
}

func normalizeQuadrantNotes(s *Slide, f func(string) string, lang string) error {
	if s.Preset != "" && !oneOf(s.Preset, QuadrantPresets) {
		return verr(f("preset"), "unknown preset %q", s.Preset)
	}
	if len(s.Categories) == 0 && s.Preset != "" {
		l := labelsFor(quadrantPresetLabels[s.Preset], lang)
		for i, x := range l {
			s.Categories = append(s.Categories, Option{ID: fmt.Sprintf("a%d", i+1), Label: x})
		}
	}
	var err error
	if s.Categories, err = normalizeOptions(f("categories"), s.Categories, QuadrantAreas, QuadrantAreas); err != nil {
		return verr(f("categories"), "name the four areas")
	}
	for i, c := range s.Categories {
		if c.Label == "" {
			return verr(fmt.Sprintf("%s[%d].label", f("categories"), i), "name the area")
		}
		s.Categories[i].Image, s.Categories[i].Alt = "", ""
	}
	s.Options = nil
	s.MaxEntries = clampDefault(s.MaxEntries, 1, MaxNotesPerPerson, 5)
	s.MaxLength = clampDefault(s.MaxLength, 1, MaxNoteRunes, 140)
	return nil
}

func normalizePrediction(s *Slide, f func(string) string) error {
	if s.Format == "" {
		s.Format = FormatChoice
		if len(s.Options) == 0 && s.CorrectValue != nil {
			s.Format = FormatNumber
		}
	}
	switch s.Format {
	case FormatChoice:
		var err error
		if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxOptions); err != nil {
			return err
		}
		if len(s.Correct) != 1 {
			return verr(f("correct"), "mark the actual answer")
		}
		if err := checkCorrect(s, f); err != nil {
			return err
		}
	case FormatNumber:
		if err := normalizeSlider(s, f); err != nil {
			return err
		}
		if s.CorrectValue == nil {
			return verr(f("correct_value"), "enter the actual value")
		}
	default:
		return verr(f("format"), "must be choice or number")
	}
	s.Explanation = textutil.Block(s.Explanation, MaxExplanationRunes)
	s.MaxEntries = clampDefault(s.MaxEntries, 1, MaxReflections, 1)
	s.MaxLength = clampDefault(s.MaxLength, 1, MaxReflectionRunes, 280)
	return nil
}

func normalizeBeforeAfter(s *Slide, f func(string) string, lang string) error {
	if s.Format == "" {
		s.Format = FormatScale
		if len(s.Options) > 0 {
			s.Format = FormatChoice
		}
	}
	switch s.Format {
	case FormatScale, FormatConfidence:
		s.Options = nil
		if s.Format == FormatConfidence {
			s.ScaleMin, s.ScaleMax = 1, 5
			l := labelsFor(confidenceLabels, lang)
			if s.MinLabel == "" {
				s.MinLabel = l[0]
			}
			if s.MaxLabel == "" {
				s.MaxLabel = l[1]
			}
		}
		if s.ScaleMin == 0 && s.ScaleMax == 0 {
			s.ScaleMin, s.ScaleMax = 1, 5
		}
		if s.ScaleMin < 0 || s.ScaleMin > 1 || s.ScaleMax < 2 || s.ScaleMax > 10 || s.ScaleMin >= s.ScaleMax {
			return verr(f("scale_max"), "scale must start at 0 or 1 and end between 2 and 10")
		}
		s.Correct = nil
	case FormatChoice:
		var err error
		if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxOptions); err != nil {
			return err
		}
		if len(s.Correct) > 1 {
			return verr(f("correct"), "mark at most one correct answer")
		}
		if len(s.Correct) == 1 {
			if err := checkCorrect(s, f); err != nil {
				return err
			}
		}
		s.ScaleMin, s.ScaleMax, s.MinLabel, s.MaxLabel = 0, 0, "", ""
	default:
		return verr(f("format"), "must be scale, choice or confidence")
	}
	return nil
}

// clearExercise drops exercise settings that do not apply to the slide.
func clearExercise(s *Slide) {
	if s.Type != Prediction && s.Type != BeforeAfter {
		s.Format = ""
	}
	if s.Type != BestWorst {
		s.SetSize = 0
	}
	if s.Type != BestWorst && s.Type != Pairwise {
		s.Rounds = 0
	}
	if !s.ConfidenceAllowed() {
		s.Confidence = false
	}
	if s.Type != Matrix && s.Type != QuadrantNotes {
		s.Preset = ""
	}
}

// keepsCorrect reports whether the slide stores correct option ids.
func (s *Slide) keepsCorrect() bool {
	return s.Type == Quiz || s.Type == Prediction || s.Type == BeforeAfter
}

// keepsNumberRange reports whether the slide uses min/max/step/unit.
func (s *Slide) keepsNumberRange() bool {
	return s.Type == Number || s.Type == Slider || s.IsQuiz(QuizNumber) || (s.Type == Prediction && s.Format == FormatNumber)
}

// BeforeAfterValue is one phase's answer to a before/after slide: a
// scale value or a chosen option.
type BeforeAfterValue struct {
	Number *float64 `json:"number,omitempty"`
	Choice string   `json:"choice,omitempty"`
}

// BestWorstPick is one round of a best–worst answer.
type BestWorstPick struct {
	Best  string `json:"best"`
	Worst string `json:"worst"`
}

// PairPick is one round of a pairwise comparison: the pair shown and the
// option chosen.
type PairPick struct {
	A      string `json:"a"`
	B      string `json:"b"`
	Winner string `json:"winner"`
}

// normalizeExerciseAnswer validates answers to the exercise types. It does
// not know the live phase or the participant: the live session checks
// that a prediction comes before the reveal and a reflection after it, and
// that best–worst sets and pairs are the participant's own (CheckSchedule).
func normalizeExerciseAnswer(s *Slide, a Answer) (Answer, error) {
	switch s.Type {
	case QuadrantNotes:
		cats := optionSet(s.Categories)
		if !cats[a.Area] {
			return Answer{}, verr("area", "choose an area")
		}
		if textutil.RuneLen(a.Text) > s.MaxLength*4+64 {
			return Answer{}, verr("text", "too long")
		}
		t := textutil.Block(a.Text, s.MaxLength)
		if textutil.IsBlank(t) {
			return Answer{}, verr("text", "write a note")
		}
		return Answer{Text: t, Area: a.Area}, nil
	case Prediction:
		if a.Text != "" {
			if a.Choices != nil || a.Number != nil {
				return Answer{}, verr("text", "send a prediction or a reflection, not both")
			}
			if textutil.RuneLen(a.Text) > s.MaxLength*4+64 {
				return Answer{}, verr("text", "too long")
			}
			t := textutil.Block(a.Text, s.MaxLength)
			if textutil.IsBlank(t) {
				return Answer{}, verr("text", "write a reflection")
			}
			return Answer{Text: t}, nil
		}
		if s.Format == FormatNumber {
			return normalizeNumberAnswer(s, a)
		}
		ch, err := uniqueValid("choices", a.Choices, optionSet(s.Options), 1, 1)
		if err != nil {
			return Answer{}, err
		}
		return Answer{Choices: ch}, nil
	case BeforeAfter:
		if s.Format == FormatChoice {
			ch, err := uniqueValid("choices", a.Choices, optionSet(s.Options), 1, 1)
			if err != nil {
				return Answer{}, err
			}
			return Answer{Choices: ch}, nil
		}
		if a.Number == nil {
			return Answer{}, verr("number", "choose a value")
		}
		v := *a.Number
		if !finite(v) || v != math.Trunc(v) || v < float64(s.ScaleMin) || v > float64(s.ScaleMax) {
			return Answer{}, verr("number", "choose a whole number from %d to %d", s.ScaleMin, s.ScaleMax)
		}
		return Answer{Number: &v}, nil
	case BestWorst:
		if len(a.Picks) != s.Rounds {
			return Answer{}, verr("picks", "answer all %d rounds", s.Rounds)
		}
		valid := optionSet(s.Options)
		out := make([]BestWorstPick, len(a.Picks))
		for i, p := range a.Picks {
			if !valid[p.Best] || !valid[p.Worst] {
				return Answer{}, verr("picks", "unknown option")
			}
			if p.Best == p.Worst {
				return Answer{}, verr("picks", "the best and the worst must differ")
			}
			out[i] = BestWorstPick{Best: p.Best, Worst: p.Worst}
		}
		return Answer{Picks: out}, nil
	case Pairwise:
		if len(a.Pairs) != s.Rounds {
			return Answer{}, verr("pairs", "answer all %d rounds", s.Rounds)
		}
		valid := optionSet(s.Options)
		seen := map[[2]string]bool{}
		out := make([]PairPick, len(a.Pairs))
		for i, p := range a.Pairs {
			if !valid[p.A] || !valid[p.B] || p.A == p.B {
				return Answer{}, verr("pairs", "unknown pair")
			}
			if p.Winner != p.A && p.Winner != p.B {
				return Answer{}, verr("pairs", "choose one of the pair")
			}
			k := pairKey(p.A, p.B)
			if seen[k] {
				return Answer{}, verr("pairs", "duplicate pair")
			}
			seen[k] = true
			out[i] = PairPick{A: p.A, B: p.B, Winner: p.Winner}
		}
		return Answer{Pairs: out}, nil
	}
	return Answer{}, verr("slide", "this slide does not accept answers")
}

func pairKey(a, b string) [2]string {
	if a > b {
		a, b = b, a
	}
	return [2]string{a, b}
}

// normalizeConfidence validates the optional confidence rating that comes
// with an answer and copies it to out.
func normalizeConfidence(s *Slide, in Answer, out *Answer) error {
	if !s.Confidence || in.Confidence == 0 {
		return nil
	}
	if in.Confidence < 1 || in.Confidence > ConfidenceMax {
		return verr("confidence", "rate your confidence from 1 to %d", ConfidenceMax)
	}
	out.Confidence = in.Confidence
	return nil
}

// ---------- per-participant schedules ----------

// rng is the deterministic generator shared with the web app
// (web/src/lib/exercises.ts): an FNV-1a seed over the key's code points
// and mulberry32.
type rng struct{ x uint32 }

func newRNG(key string) *rng {
	x := uint32(0x811c9dc5)
	for _, r := range key {
		x = (x ^ uint32(r)) * 0x01000193
	}
	return &rng{x: x}
}

func (g *rng) next() uint32 {
	g.x += 0x6d2b79f5
	t := g.x
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + (t^(t>>7))*(t|61)
	return t ^ (t >> 14)
}

func scheduleKey(s *Slide, pid, what string) string { return pid + "\x00" + s.ID + "\x00" + what }

// BestWorstSets returns the option ids shown to participant pid in each
// round of a best–worst slide: every round takes the items shown least
// often so far (random tie-break), so each item appears about equally
// often.
func BestWorstSets(s *Slide, pid string) [][]string {
	n := len(s.Options)
	if s.Type != BestWorst || n == 0 || s.Rounds <= 0 {
		return nil
	}
	k := min(max(s.SetSize, 1), n)
	g := newRNG(scheduleKey(s, pid, "bw"))
	cnt := make([]int, n)
	out := make([][]string, 0, s.Rounds)
	for r := 0; r < s.Rounds; r++ {
		keys := make([]uint32, n)
		idx := make([]int, n)
		for i := range keys {
			keys[i] = g.next()
			idx[i] = i
		}
		insertionSort(idx, func(a, b int) bool {
			if cnt[a] != cnt[b] {
				return cnt[a] < cnt[b]
			}
			return keys[a] < keys[b]
		})
		set := make([]string, k)
		for j := 0; j < k; j++ {
			set[j] = s.Options[idx[j]].ID
			cnt[idx[j]]++
		}
		out = append(out, set)
	}
	return out
}

// PairwiseSchedule returns the pairs shown to participant pid on a
// pairwise slide: each round takes the remaining pair whose items were
// shown least often, preferring pairs that share no item with the
// previous one (random tie-break); the sides are random.
func PairwiseSchedule(s *Slide, pid string) [][2]string {
	n := len(s.Options)
	if s.Type != Pairwise || n < 2 || s.Rounds <= 0 {
		return nil
	}
	g := newRNG(scheduleKey(s, pid, "pairs"))
	type pair struct {
		i, j int
		key  uint32
		used bool
	}
	var all []*pair
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			all = append(all, &pair{i: i, j: j})
		}
	}
	for _, p := range all {
		p.key = g.next()
	}
	cnt := make([]int, n)
	prev := [2]int{-1, -1}
	rounds := min(s.Rounds, len(all))
	out := make([][2]string, 0, rounds)
	for r := 0; r < rounds; r++ {
		var best *pair
		cost := func(p *pair) (int, int) {
			share := 0
			if p.i == prev[0] || p.i == prev[1] || p.j == prev[0] || p.j == prev[1] {
				share = 1
			}
			return cnt[p.i] + cnt[p.j], share
		}
		for _, p := range all {
			if p.used {
				continue
			}
			if best == nil {
				best = p
				continue
			}
			c1, s1 := cost(p)
			c2, s2 := cost(best)
			if c1 < c2 || (c1 == c2 && (s1 < s2 || (s1 == s2 && p.key < best.key))) {
				best = p
			}
		}
		best.used = true
		cnt[best.i]++
		cnt[best.j]++
		prev = [2]int{best.i, best.j}
		a, b := s.Options[best.i].ID, s.Options[best.j].ID
		if g.next()&1 == 1 {
			a, b = b, a
		}
		out = append(out, [2]string{a, b})
	}
	return out
}

// insertionSort is a stable sort that the web app reproduces exactly.
func insertionSort(idx []int, less func(a, b int) bool) {
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0 && less(idx[j], idx[j-1]); j-- {
			idx[j], idx[j-1] = idx[j-1], idx[j]
		}
	}
}

// CheckSchedule verifies that a normalised best–worst or pairwise answer
// uses participant pid's own sets or pairs, round by round.
func CheckSchedule(s *Slide, pid string, a Answer) error {
	switch s.Type {
	case BestWorst:
		sets := BestWorstSets(s, pid)
		if len(sets) != len(a.Picks) {
			return verr("picks", "answer all %d rounds", len(sets))
		}
		for i, p := range a.Picks {
			in := map[string]bool{}
			for _, id := range sets[i] {
				in[id] = true
			}
			if !in[p.Best] || !in[p.Worst] {
				return verr("picks", "round %d: choose from the items shown", i+1)
			}
		}
	case Pairwise:
		pairs := PairwiseSchedule(s, pid)
		if len(pairs) != len(a.Pairs) {
			return verr("pairs", "answer all %d rounds", len(pairs))
		}
		mine := map[[2]string]bool{}
		for _, p := range pairs {
			mine[pairKey(p[0], p[1])] = true
		}
		for _, p := range a.Pairs {
			if !mine[pairKey(p.A, p.B)] {
				return verr("pairs", "compare the pairs shown")
			}
		}
	}
	return nil
}
