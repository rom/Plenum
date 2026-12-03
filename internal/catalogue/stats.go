// Package catalogue holds the pure parts of the content catalogue:
// question statistics aggregated across the presentations that used an
// item, the random draw of questions for a session, and the export file
// format.
//
// Statistics are computed on demand from the stored results, so the
// retention and erasure of results applies to them at once; nothing
// personal is kept or returned, only counts and shares, and breakdowns of
// fewer than the privacy minimum of responses are withheld.
package catalogue

import (
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Thresholds of the statistics.
const (
	// SmallSample is the number of responses below which statistics are
	// flagged as unreliable.
	SmallSample = 30
	// MinDiscriminationGroup is the number of quiz participants a
	// presentation needs to count towards the discrimination index.
	MinDiscriminationGroup = 10
	// GroupShare is the share of top and bottom scorers compared by the
	// discrimination index (27 %, after Kelley).
	GroupShare = 0.27
	TooEasy    = 90.0 // % correct above which a question is too easy
	TooHard    = 30.0 // % correct below which it is too hard
	LowDisc    = 0.2  // discrimination below which a question separates poorly
)

// Flags of a question's statistics.
const (
	FlagSmallSample = "small_sample"
	FlagTooEasy     = "too_easy"
	FlagTooHard     = "too_hard"
	FlagAmbiguous   = "ambiguous"
	FlagLowDisc     = "low_discrimination"
)

// Use is one presentation that used the item: its slide that came from the
// item and every stored response of the presentation (all slides, so
// quiz totals can be ranked).
type Use struct {
	Slide     *model.Slide
	Slides    []model.Slide
	Responses []store.Response
}

// OptionStat is how often an option was chosen.
type OptionStat struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Count   int     `json:"count"`
	Share   float64 `json:"share"`
	Correct bool    `json:"correct,omitempty"`
	// Upper is how often the top scorers chose it (quizzes).
	Upper int `json:"upper"`
}

// Stats are the aggregated statistics of a catalogue question.
type Stats struct {
	Uses      int `json:"uses"`
	Responses int `json:"responses"`
	// Quiz only (nil otherwise).
	CorrectShare *float64 `json:"correct_share,omitempty"`
	AvgTimeMS    *int64   `json:"avg_time_ms,omitempty"`
	// Discrimination is the share correct among the top 27 % of quiz
	// scorers minus that among the bottom 27 % (-1…1).
	Discrimination *float64     `json:"discrimination,omitempty"`
	UpperShare     *float64     `json:"upper_share,omitempty"`
	LowerShare     *float64     `json:"lower_share,omitempty"`
	Options        []OptionStat `json:"options"`
	Flags          []string     `json:"flags"`
	// Suppressed is set when breakdowns were withheld because fewer than
	// the privacy minimum of people answered.
	Suppressed   bool `json:"suppressed,omitempty"`
	MinResponses int  `json:"min_responses"`
}

func choiceSlide(s *model.Slide) bool {
	switch s.Type {
	case model.MultipleChoice, model.ImageChoice, model.YesNo:
		return true
	case model.Quiz:
		return s.QuizKind == model.QuizChoice || s.QuizKind == model.QuizTrueFalse
	case model.Prediction:
		return s.Format == model.FormatChoice
	}
	return false
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
func round2(f float64) float64 { return math.Round(f*100) / 100 }

// Compute aggregates the statistics of a question over its uses. ref is
// the item's current slide (for option labels and order); minGroup is the
// privacy minimum (config privacy.min_group_size).
func Compute(ref *model.Slide, uses []Use, minGroup int) *Stats {
	st := &Stats{Options: []OptionStat{}, Flags: []string{}, MinResponses: SmallSample}
	isQuiz := ref != nil && ref.Type == model.Quiz
	opts := map[string]*OptionStat{}
	var order []string
	addOpt := func(o model.Option, correct bool) *OptionStat {
		if x, ok := opts[o.ID]; ok {
			return x
		}
		x := &OptionStat{ID: o.ID, Label: o.Label, Correct: correct}
		opts[o.ID] = x
		order = append(order, o.ID)
		return x
	}
	isCorrect := func(s *model.Slide, id string) bool {
		for _, c := range s.Correct {
			if c == id {
				return true
			}
		}
		return false
	}
	if ref != nil && choiceSlide(ref) {
		for _, o := range ref.Options {
			addOpt(o, isQuiz && isCorrect(ref, o.ID))
		}
	}
	correct, timed := 0, 0
	var timeSum int64
	var upN, upOK, loN, loOK int
	for _, u := range uses {
		if u.Slide == nil {
			continue
		}
		st.Uses++
		sl := u.Slide
		var mine []store.Response
		for _, r := range u.Responses {
			if r.SlideID == sl.ID {
				mine = append(mine, r)
			}
		}
		st.Responses += len(mine)
		for _, r := range mine {
			if isQuiz && sl.Type == model.Quiz && model.QuizCorrect(sl, r.Answer) {
				correct++
			}
			if r.Answer.Elapsed > 0 {
				timed++
				timeSum += r.Answer.Elapsed
			}
			if choiceSlide(sl) {
				for _, c := range r.Answer.Choices {
					for _, o := range sl.Options {
						if o.ID == c {
							addOpt(o, sl.Type == model.Quiz && isCorrect(sl, o.ID)).Count++
						}
					}
				}
			}
		}
		if !isQuiz || sl.Type != model.Quiz {
			continue
		}
		upper, lower := scoreGroups(u.Slides, u.Responses, mine)
		for _, r := range upper {
			upN++
			if model.QuizCorrect(sl, r.Answer) {
				upOK++
			}
			for _, c := range r.Answer.Choices {
				if x, ok := opts[c]; ok {
					x.Upper++
				}
			}
		}
		for _, r := range lower {
			loN++
			if model.QuizCorrect(sl, r.Answer) {
				loOK++
			}
		}
	}
	if isQuiz && st.Responses > 0 {
		v := round1(100 * float64(correct) / float64(st.Responses))
		st.CorrectShare = &v
	}
	if timed > 0 {
		v := timeSum / int64(timed)
		st.AvgTimeMS = &v
	}
	if st.Responses > 0 && st.Responses < max(minGroup, 1) {
		// Too few people for any breakdown.
		st.Suppressed = true
		st.CorrectShare, st.AvgTimeMS = nil, nil
		upN, loN = 0, 0
		order = nil
	}
	for _, id := range order {
		x := opts[id]
		if st.Responses > 0 {
			x.Share = round1(100 * float64(x.Count) / float64(st.Responses))
		}
		if upN < max(minGroup, 1) {
			x.Upper = 0
		}
		st.Options = append(st.Options, *x)
	}
	if upN >= max(minGroup, 1) && loN >= max(minGroup, 1) {
		pu, pl := float64(upOK)/float64(upN), float64(loOK)/float64(loN)
		d, a, b := round2(pu-pl), round1(100*pu), round1(100*pl)
		st.Discrimination, st.UpperShare, st.LowerShare = &d, &a, &b
	}
	st.Flags = flags(st, upN >= max(minGroup, 1))
	return st
}

// flags derives the warnings shown next to a question.
func flags(st *Stats, upperKnown bool) []string {
	out := []string{}
	if st.Responses < SmallSample {
		out = append(out, FlagSmallSample)
	}
	if st.CorrectShare != nil {
		switch {
		case *st.CorrectShare > TooEasy:
			out = append(out, FlagTooEasy)
		case *st.CorrectShare < TooHard:
			out = append(out, FlagTooHard)
		}
	}
	if upperKnown {
		best := -1
		for _, o := range st.Options {
			if o.Correct && o.Upper > best {
				best = o.Upper
			}
		}
		for _, o := range st.Options {
			if best >= 0 && !o.Correct && o.Upper > best {
				out = append(out, FlagAmbiguous)
				break
			}
		}
	}
	if st.Discrimination != nil && *st.Discrimination < LowDisc {
		out = append(out, FlagLowDisc)
	}
	return out
}

// scoreGroups ranks the participants who answered the item's slide by
// their total quiz score in the presentation and returns their answers in
// the top and bottom 27 %. Presentations with fewer than
// MinDiscriminationGroup such participants are left out.
func scoreGroups(slides []model.Slide, all, mine []store.Response) (upper, lower []store.Response) {
	if len(mine) < MinDiscriminationGroup {
		return nil, nil
	}
	quiz := map[string]bool{}
	for _, s := range slides {
		if s.Type == model.Quiz {
			quiz[s.ID] = true
		}
	}
	total := map[string]int{}
	for _, r := range all {
		if quiz[r.SlideID] {
			total[r.ParticipantID] += r.Score
		}
	}
	ranked := append([]store.Response(nil), mine...)
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := total[ranked[i].ParticipantID], total[ranked[j].ParticipantID]
		if a != b {
			return a > b
		}
		return ranked[i].ParticipantID < ranked[j].ParticipantID
	})
	k := int(math.Round(GroupShare * float64(len(ranked))))
	k = max(1, k)
	return ranked[:k], ranked[len(ranked)-k:]
}
