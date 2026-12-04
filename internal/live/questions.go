package live

// Aggregation and scoring for the yes/no, NPS, fill-in-the-blanks and
// categorise polls and for the quiz variants (see model/quizkinds.go):
// typed answers, order, number guesses, matching pairs, categorisation
// and graded free text with a manual grading queue.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Limits on what the new types send to clients.
const (
	MaxAnswerGroups = 30  // grouped typed answers
	MaxGradingQueue = 500 // graded answers listed for the presenter
	MaxBlankWords   = 60  // words per blank
)

// NPSResult is the Net Promoter Score of an NPS slide: promoters (9–10)
// minus detractors (0–6) in percent of all answers.
type NPSResult struct {
	Count      int     `json:"count"`
	Score      int     `json:"score"`
	Promoters  int     `json:"promoters"`
	Passives   int     `json:"passives"`
	Detractors int     `json:"detractors"`
	Average    float64 `json:"average"`
	Histogram  []int   `json:"histogram"`
}

// BlankResult groups the answers to one blank of a fill-in-the-blanks
// slide.
type BlankResult struct {
	Index int         `json:"index"`
	Count int         `json:"count"`
	Words []WordCount `json:"words,omitempty"`
}

// SortResult is how often an item was put into each category, aligned
// with the slide's categories. Match is the correct category of a
// categorisation quiz item (presenters, or after the reveal).
type SortResult struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Count  int    `json:"count"`
	Counts []int  `json:"counts"`
	Match  string `json:"match,omitempty"`
	Right  int    `json:"right,omitempty"`
}

// AnswerGroup is a typed quiz answer with how many gave it.
type AnswerGroup struct {
	Text    string `json:"text"`
	Count   int    `json:"count"`
	Correct bool   `json:"correct,omitempty"`
}

// ItemResult is how many placed an item correctly (order and matching
// quizzes). Match is the correct partner (matching, once revealed).
type ItemResult struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Match string `json:"match,omitempty"`
	Right int    `json:"right"`
	// AvgPosition is the average position given to the item (order).
	AvgPosition float64 `json:"avg_position,omitempty"`
}

// GradeItem is one answer in the grading queue (presenters only). Key is a
// pseudonymous handle of the participant's answer.
type GradeItem struct {
	Key   string       `json:"key"`
	Text  string       `json:"text"`
	Grade *model.Grade `json:"grade,omitempty"`
	At    int64        `json:"at"`
}

// QuizResult summarises the answers to a quiz variant other than choice.
type QuizResult struct {
	Kind string `json:"kind"`
	// Correct counts fully correct answers, Partial answers with some
	// credit; both are sent once revealed (or to presenters).
	Correct *int          `json:"correct,omitempty"`
	Partial *int          `json:"partial,omitempty"`
	Answers []AnswerGroup `json:"answers,omitempty"`
	Items   []ItemResult  `json:"items,omitempty"`
	// Graded free text: answers still to grade, and the queue.
	Pending int         `json:"pending,omitempty"`
	Grading []GradeItem `json:"grading,omitempty"`
	// Pin quiz: the pins (newest MaxPinsShown) with how each scored, and
	// how many pins landed in each correct area. Sent to presenters, and
	// to the audience only once revealed, so nobody can copy the crowd.
	Pins     []PinMark `json:"pins,omitempty"`
	AreaHits []int     `json:"area_hits,omitempty"`
}

// Verdicts of a pin in a pin quiz.
const (
	HitCorrect = "correct"
	HitPartial = "partial"
	HitWrong   = "wrong"
)

// PinMark is one participant's pin in a pin quiz and its verdict
// (HitCorrect, HitPartial or HitWrong).
type PinMark struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Hit string  `json:"hit"`
}

// tallyPinQuiz lists the pins of a pin quiz with their verdicts and counts
// the pins inside each correct area (a pin in overlapping areas counts in
// each).
func tallyPinQuiz(s *model.Slide, resp []*store.Response) ([]PinMark, []int) {
	hits := make([]int, len(s.Areas))
	var pins []PinMark
	for _, x := range resp {
		if len(x.Answer.Pins) != 1 {
			continue
		}
		p := x.Answer.Pins[0]
		m := PinMark{X: p.X, Y: p.Y, Hit: HitWrong}
		switch c := model.QuizCredit(s, x.Answer); {
		case c >= 1:
			m.Hit = HitCorrect
		case c > 0:
			m.Hit = HitPartial
		}
		for i, a := range s.Areas {
			if a.Contains(p) {
				hits[i]++
			}
		}
		pins = append(pins, m)
	}
	if len(pins) > MaxPinsShown {
		pins = pins[len(pins)-MaxPinsShown:]
	}
	return pins, hits
}

// answerKey is the pseudonymous handle of a participant's answer.
func answerKey(slideID, pid string) string {
	sum := sha256.Sum256([]byte(slideID + "/" + pid))
	return hex.EncodeToString(sum[:6])
}

// token is an opaque, per-session id derived from the session seed, so
// participants cannot work out matching pairs or the correct order from
// ids or their order.
func token(seed, slideID, id string) string {
	m := hmac.New(sha256.New, []byte(seed))
	m.Write([]byte(slideID + "/" + id))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:9])
}

// shuffled returns options ordered by their session token: stable during
// a session, unpredictable to participants.
func shuffled(seed, slideID string, opts []model.Option) []model.Option {
	out := append([]model.Option(nil), opts...)
	keys := make(map[string]string, len(out))
	for _, o := range out {
		keys[o.ID] = token(seed, slideID, "order/"+o.ID)
	}
	sort.SliceStable(out, func(i, j int) bool { return keys[out[i].ID] < keys[out[j].ID] })
	return out
}

// matchRight returns the right-hand items of a matching quiz as options
// with opaque ids, shuffled.
func matchRight(seed string, s *model.Slide) []model.Option {
	out := make([]model.Option, 0, len(s.Options))
	for _, o := range s.Options {
		out = append(out, model.Option{ID: token(seed, s.ID, "match/"+o.ID), Label: o.Match, Image: o.MatchImage, Alt: o.MatchAlt})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// canonicalMatch translates the opaque right-hand ids of a matching
// answer back to option ids. Unknown ids are kept so validation rejects
// them.
func canonicalMatch(seed string, s *model.Slide, a model.Answer) model.Answer {
	if !s.IsQuiz(model.QuizMatch) || len(a.Buckets) == 0 {
		return a
	}
	byToken := make(map[string]string, len(s.Options))
	for _, o := range s.Options {
		byToken[token(seed, s.ID, "match/"+o.ID)] = o.ID
	}
	out := make(map[string]string, len(a.Buckets))
	for k, v := range a.Buckets {
		if id, ok := byToken[v]; ok {
			v = id
		} else {
			v = "?" + v
		}
		out[k] = v
	}
	a.Buckets = out
	return a
}

// quizScore awards points for a quiz answer: the answer's credit times
// the points, with a speed bonus that decreases linearly from full points
// for an instant answer to half points at the deadline.
func quizScore(s *model.Slide, a model.Answer, elapsedMS int64) int {
	credit := model.QuizCredit(s, a)
	if credit <= 0 {
		return 0
	}
	limit := int64(s.TimeLimit) * 1000
	if elapsedMS < 0 {
		elapsedMS = 0
	}
	if elapsedMS > limit {
		elapsedMS = limit
	}
	frac := 1 - 0.5*float64(elapsedMS)/float64(limit)
	return int(math.Round(float64(s.Points) * credit * frac))
}

// tallyQuestion aggregates the new poll types and quiz variants.
func tallyQuestion(r *Results, s *model.Slide, d *slideData, showCorrect, audience bool) {
	resp := sortedResponses(d)
	switch s.Type {
	case model.NPS:
		r.NPS = tallyNPS(resp)
	case model.FillBlanks:
		r.Blanks = tallyBlanks(s, resp)
	case model.Categorize:
		r.Sorted = tallySorted(s, resp, false)
	case model.Quiz:
		r.Quiz = tallyQuiz(r, s, resp, showCorrect, audience)
	}
}

func tallyNPS(resp []*store.Response) *NPSResult {
	n := &NPSResult{Histogram: make([]int, model.NPSMax+1)}
	sum := 0
	for _, r := range resp {
		if r.Answer.Number == nil {
			continue
		}
		v := int(*r.Answer.Number)
		if v < 0 || v > model.NPSMax {
			continue
		}
		n.Count++
		n.Histogram[v]++
		sum += v
		switch {
		case v >= 9:
			n.Promoters++
		case v >= 7:
			n.Passives++
		default:
			n.Detractors++
		}
	}
	if n.Count > 0 {
		n.Average = round1(float64(sum) / float64(n.Count))
		n.Score = int(math.Round(100 * float64(n.Promoters-n.Detractors) / float64(n.Count)))
	}
	return n
}

func tallyBlanks(s *model.Slide, resp []*store.Response) []BlankResult {
	n := model.CountBlanks(s.Cloze)
	out := make([]BlankResult, n)
	for i := range out {
		counts := map[string]int{}
		for _, r := range resp {
			if i >= len(r.Answer.Blanks) {
				continue
			}
			if k := model.BlankKey(r.Answer.Blanks[i]); k != "" {
				counts[k]++
				out[i].Count++
			}
		}
		out[i].Index = i
		for w, c := range counts {
			out[i].Words = append(out[i].Words, WordCount{Text: w, Count: c})
		}
		sort.Slice(out[i].Words, func(a, b int) bool {
			wa, wb := out[i].Words[a], out[i].Words[b]
			if wa.Count != wb.Count {
				return wa.Count > wb.Count
			}
			return wa.Text < wb.Text
		})
		if len(out[i].Words) > MaxBlankWords {
			out[i].Words = out[i].Words[:MaxBlankWords]
		}
	}
	return out
}

func tallySorted(s *model.Slide, resp []*store.Response, showCorrect bool) []SortResult {
	idx := make(map[string]int, len(s.Categories))
	for i, c := range s.Categories {
		idx[c.ID] = i
	}
	out := make([]SortResult, len(s.Options))
	for i, o := range s.Options {
		sr := SortResult{ID: o.ID, Label: o.Label, Counts: make([]int, len(s.Categories))}
		for _, r := range resp {
			c, ok := r.Answer.Buckets[o.ID]
			if j, known := idx[c]; ok && known {
				sr.Counts[j]++
				sr.Count++
				if c == o.Match {
					sr.Right++
				}
			}
		}
		if showCorrect {
			sr.Match = o.Match
		} else {
			sr.Right = 0
		}
		out[i] = sr
	}
	return out
}

func tallyQuiz(r *Results, s *model.Slide, resp []*store.Response, showCorrect, audience bool) *QuizResult {
	q := &QuizResult{Kind: s.QuizKind}
	if showCorrect {
		correct, partial := 0, 0
		for _, x := range resp {
			switch {
			case model.QuizCorrect(s, x.Answer):
				correct++
			case x.Score > 0:
				partial++
			}
		}
		q.Correct, q.Partial = &correct, &partial
	}
	switch s.QuizKind {
	case model.QuizTypeAnswer:
		q.Answers = groupAnswers(s, resp, showCorrect)
	case model.QuizGraded:
		for _, x := range resp {
			if x.Answer.Grade == nil {
				q.Pending++
			}
		}
		if !audience {
			q.Answers = groupAnswers(s, resp, true)
			for i := len(resp) - 1; i >= 0 && len(q.Grading) < MaxGradingQueue; i-- {
				x := resp[i]
				q.Grading = append(q.Grading, GradeItem{Key: answerKey(s.ID, x.ParticipantID), Text: x.Answer.Text, Grade: x.Answer.Grade, At: x.CreatedAt})
			}
		}
	case model.QuizOrder:
		for i, o := range s.Options {
			it := ItemResult{ID: o.ID, Label: o.Label}
			pos, n := 0, 0
			for _, x := range resp {
				for j, id := range x.Answer.Order {
					if id == o.ID {
						pos += j + 1
						n++
						if j == i {
							it.Right++
						}
					}
				}
			}
			if n > 0 {
				it.AvgPosition = round1(float64(pos) / float64(n))
			}
			if !showCorrect {
				it.Right = 0
			}
			q.Items = append(q.Items, it)
		}
		if !showCorrect {
			// Before the reveal the items must not appear in their
			// correct order.
			sort.SliceStable(q.Items, func(i, j int) bool { return q.Items[i].Label < q.Items[j].Label })
		}
	case model.QuizMatch:
		for _, o := range s.Options {
			it := ItemResult{ID: o.ID, Label: o.Label}
			if showCorrect {
				it.Match = o.Match
				for _, x := range resp {
					if x.Answer.Buckets[o.ID] == o.ID {
						it.Right++
					}
				}
			}
			q.Items = append(q.Items, it)
		}
	case model.QuizCategorize:
		r.Sorted = tallySorted(s, resp, showCorrect)
	case model.QuizPin:
		if showCorrect {
			q.Pins, q.AreaHits = tallyPinQuiz(s, resp)
		}
	case model.QuizNumber:
		r.Number = tallyNumber(s, resp)
		r.Number.Bins = rangeBins(s, resp)
		if showCorrect && s.CorrectValue != nil {
			c := *s.CorrectValue
			r.Number.Correct = &c
			if s.Tolerance != nil {
				t := *s.Tolerance
				r.Number.Tolerance = &t
			}
		}
	}
	return q
}

// groupAnswers groups typed answers by their matching key. Audiences see
// wrong answers only when text moderation is off (the caller clears
// them otherwise) and correctness only once revealed.
func groupAnswers(s *model.Slide, resp []*store.Response, showCorrect bool) []AnswerGroup {
	type group struct {
		g     AnswerGroup
		first int
	}
	groups := map[string]*group{}
	for i, x := range resp {
		k := textutil.AnswerKey(x.Answer.Text)
		if k == "" {
			continue
		}
		g, ok := groups[k]
		if !ok {
			g = &group{g: AnswerGroup{Text: textutil.Line(x.Answer.Text, model.MaxLabelRunes), Correct: s.AcceptsText(x.Answer.Text)}, first: i}
			groups[k] = g
		}
		g.g.Count++
	}
	out := make([]*group, 0, len(groups))
	for _, g := range groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].g.Count != out[j].g.Count {
			return out[i].g.Count > out[j].g.Count
		}
		return out[i].first < out[j].first
	})
	var res []AnswerGroup
	for _, g := range out {
		if len(res) == MaxAnswerGroups {
			break
		}
		if !showCorrect {
			g.g.Correct = false
		}
		res = append(res, g.g)
	}
	return res
}

// moderateQuestion withholds participants' free text from audience views
// while text moderation is on: fill-in-the-blank answers, and typed quiz
// answers other than the accepted ones. Caller holds s.mu.
func (s *Session) moderateQuestion(r *Results, audience bool) {
	if r == nil || !s.pres.Settings.TextModeration || (r.Blanks == nil && (r.Quiz == nil || r.Quiz.Answers == nil)) {
		return
	}
	r.Moderated = true
	if !audience {
		return
	}
	for i := range r.Blanks {
		r.Blanks[i].Words = nil
	}
	if r.Quiz != nil {
		kept := r.Quiz.Answers[:0:0]
		for _, a := range r.Quiz.Answers {
			if a.Correct {
				kept = append(kept, a)
			}
		}
		r.Quiz.Answers = kept
	}
}

// filterText runs the profanity filter over typed quiz answers and
// fill-in-the-blank answers. Caller holds s.mu.
func (s *Session) filterText(sl *model.Slide, a *model.Answer) error {
	mode := s.filterMode()
	apply := func(t string) (string, error) {
		if t == "" {
			return t, nil
		}
		out, rejected, _ := s.m.mod.Load().filter.Apply(mode, t)
		if rejected {
			return "", ErrRejected
		}
		return out, nil
	}
	var err error
	switch {
	case sl.Type == model.FillBlanks:
		for i := range a.Blanks {
			if a.Blanks[i], err = apply(a.Blanks[i]); err != nil {
				return err
			}
		}
	case sl.IsQuiz(model.QuizTypeAnswer) || sl.IsQuiz(model.QuizGraded):
		a.Text, err = apply(a.Text)
	}
	return err
}

// grade records the presenter's verdict on a graded free-text answer and
// updates the participant's score. Caller holds s.mu.
func (s *Session) grade(c Control) error {
	slideID := c.Slide
	if slideID == "" {
		if cur := s.current(); cur != nil {
			slideID = cur.ID
		}
	}
	sl, _ := s.pres.SlideByID(slideID)
	if sl == nil || !sl.IsQuiz(model.QuizGraded) {
		return ErrBadAction
	}
	d, ok := s.slides[sl.ID]
	if !ok || d.round != s.state.Rounds[sl.ID] {
		return ErrNotFound
	}
	var target *store.Response
	for pid, r := range d.responses {
		if answerKey(sl.ID, pid) == c.Target {
			target = r
			break
		}
	}
	if target == nil {
		return ErrNotFound
	}
	g, err := model.NormalizeGrade(sl, c.Status, c.Points, c.Comment)
	if err != nil {
		return err
	}
	upd := *target
	upd.Answer.Grade = g
	upd.Score = g.Points
	if !s.m.w.enqueue(store.PutResponse{R: upd}) {
		return ErrBusy
	}
	*target = upd
	return nil
}
