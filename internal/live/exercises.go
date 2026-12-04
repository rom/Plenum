package live

// Live handling of the exercise types (see model/exercises.go): quadrant
// brainstorming notes, prediction → reveal → reflection, before/after
// assessment, best–worst choice, pairwise comparison, the confidence
// rating on quiz and choice questions, and the extra results of two-axis
// positioning (matrix) slides.

import (
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Limits on what the exercise types send to clients.
const (
	MaxPlaneDots = 2000
	// DefaultMinGroup is the small-group threshold of before/after shifts
	// when Config.MinGroup is not set.
	DefaultMinGroup = 5
)

// AreaCount is how many notes one area of a quadrant brainstorm holds.
type AreaCount struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// PlaneDot is one participant's placement of an item on a two-axis
// positioning slide (anonymous).
type PlaneDot struct {
	Item string  `json:"item"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// PlaneResult holds the individual placements of a positioning slide
// (the most recent MaxPlaneDots; More counts those left out) and how many
// placements fell into each quadrant (top left, top right, bottom left,
// bottom right).
type PlaneResult struct {
	Dots      []PlaneDot `json:"dots"`
	More      int        `json:"more,omitempty"`
	Quadrants []int      `json:"quadrants"`
}

// PredictionResult summarises the predictions of a prediction slide.
// Before the reveal audiences see the distribution without the actual
// answer; Right (correct or within the tolerance) comes with the reveal.
type PredictionResult struct {
	Format      string         `json:"format"`
	Phase       string         `json:"phase"`
	Count       int            `json:"count"`
	Options     []OptionResult `json:"options,omitempty"`
	Number      *NumberResult  `json:"number,omitempty"`
	Right       *int           `json:"right,omitempty"`
	Reflections int            `json:"reflections"`
}

// PhaseDist is the distribution of one phase of a before/after slide:
// counts per scale value (ScaleMin upwards) or per option.
type PhaseDist struct {
	Count   int      `json:"count"`
	Counts  []int    `json:"counts"`
	Mean    *float64 `json:"mean,omitempty"`
	Correct *int     `json:"correct,omitempty"`
}

// ShiftResult compares the two phases of a before/after slide. Paired
// counts participants who answered both. Changes per participant are only
// shown when at least MinGroup participants answered both: Changed (a
// different answer), Up/Same/Down (a higher, equal or lower scale value;
// for choices with a correct answer: became right, unchanged, became
// wrong), MeanShift (scales) and the before → after Transitions, whose
// cells below MinGroup are -1 (hidden).
type ShiftResult struct {
	Format      string    `json:"format"`
	Phase       string    `json:"phase"`
	Before      PhaseDist `json:"before"`
	After       PhaseDist `json:"after"`
	Paired      int       `json:"paired"`
	MinGroup    int       `json:"min_group"`
	Suppressed  bool      `json:"suppressed,omitempty"`
	Changed     *int      `json:"changed,omitempty"`
	Up          *int      `json:"up,omitempty"`
	Same        *int      `json:"same,omitempty"`
	Down        *int      `json:"down,omitempty"`
	MeanShift   *float64  `json:"mean_shift,omitempty"`
	Transitions [][]int   `json:"transitions,omitempty"`
}

// BWResult is the best–worst score of one item: how often it was shown,
// chosen as best and as worst, and (best − worst) / shown from −1 to 1.
type BWResult struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Image string  `json:"image,omitempty"`
	Alt   string  `json:"alt,omitempty"`
	Shown int     `json:"shown"`
	Best  int     `json:"best"`
	Worst int     `json:"worst"`
	Score float64 `json:"score"`
}

// PairResult is the pairwise result of one item: wins out of comparisons
// (win rate in percent) and its Bradley–Terry strength as a share of all
// items' strength in percent.
type PairResult struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Image       string  `json:"image,omitempty"`
	Alt         string  `json:"alt,omitempty"`
	Wins        int     `json:"wins"`
	Comparisons int     `json:"comparisons"`
	WinRate     float64 `json:"win_rate"`
	Strength    float64 `json:"strength"`
}

// OptionConfidence is the average confidence of those who chose an option.
type OptionConfidence struct {
	ID    string  `json:"id"`
	Count int     `json:"count"`
	Mean  float64 `json:"mean"`
}

// ConfidenceGrid crosses correctness with confidence (levels
// model.ConfidentFrom and above are confident). ConfidentWrong are the
// confident misunderstandings.
type ConfidenceGrid struct {
	ConfidentRight int `json:"confident_right"`
	ConfidentWrong int `json:"confident_wrong"`
	UnsureRight    int `json:"unsure_right"`
	UnsureWrong    int `json:"unsure_wrong"`
}

// ConfidenceResult summarises the confidence ratings given with answers.
type ConfidenceResult struct {
	Rated   int                `json:"rated"`
	Levels  []int              `json:"levels"`
	Options []OptionConfidence `json:"options,omitempty"`
	Grid    *ConfidenceGrid    `json:"grid,omitempty"`
}

// minGroup is the small-group threshold of per-participant comparisons.
// Caller holds s.mu.
func (s *Session) minGroup() int {
	k := int(s.m.minGroup.Load())
	if k <= 0 {
		k = DefaultMinGroup
	}
	return max(k, s.pres.Settings.BreakdownMinGroup, 2)
}

// phase returns the live phase of a prediction or before/after slide.
// Caller holds s.mu.
func (s *Session) phase(sl *model.Slide) string {
	p := s.state.Phases[sl.ID]
	switch sl.Type {
	case model.Prediction:
		if p != model.PhaseReflect {
			return model.PhasePredict
		}
	case model.BeforeAfter:
		if p != model.PhaseAfter {
			return model.PhaseBefore
		}
	default:
		return ""
	}
	return p
}

// setPhase switches a prediction or before/after slide (the current one,
// or c.Target) to the phase c.Status. Caller holds s.mu.
func (s *Session) setPhase(c Control) error {
	sl := s.current()
	if c.Target != "" {
		sl, _ = s.pres.SlideByID(c.Target)
	}
	if sl == nil {
		return ErrBadAction
	}
	ok := false
	switch sl.Type {
	case model.Prediction:
		ok = c.Status == model.PhasePredict || c.Status == model.PhaseReflect
	case model.BeforeAfter:
		ok = c.Status == model.PhaseBefore || c.Status == model.PhaseAfter
	}
	if !ok {
		return ErrBadAction
	}
	if c.Status == model.PhasePredict || c.Status == model.PhaseBefore {
		delete(s.state.Phases, sl.ID)
	} else {
		s.state.Phases[sl.ID] = c.Status
	}
	if c.Status == model.PhaseReflect {
		// The reveal shows the actual answer with the predictions.
		s.state.ResultsVisible = true
	}
	return nil
}

// checkExercise applies the live rules of the exercise types to a
// normalised answer: predictions before the reveal and reflections after
// it, the participant's own best–worst sets and pairs, and the phase of a
// before/after answer (merged with the other phase). Caller holds s.mu.
func (s *Session) checkExercise(sl *model.Slide, pid string, a *model.Answer, d *slideData) error {
	switch sl.Type {
	case model.Prediction:
		revealed := s.phase(sl) == model.PhaseReflect
		if a.Text != "" && !revealed {
			return &model.ValidationError{Field: "text", Message: "reflections open after the reveal"}
		}
		if a.Text == "" && revealed {
			return ErrLocked
		}
	case model.BestWorst, model.Pairwise:
		return model.CheckSchedule(sl, pid, *a)
	case model.BeforeAfter:
		v := &model.BeforeAfterValue{Number: a.Number}
		if len(a.Choices) == 1 {
			v.Choice = a.Choices[0]
		}
		out := model.Answer{}
		if prev, ok := d.responses[pid]; ok {
			out.Before, out.After = prev.Answer.Before, prev.Answer.After
		}
		if s.phase(sl) == model.PhaseAfter {
			out.After = v
		} else {
			out.Before = v
		}
		*a = out
	}
	return nil
}

// entryAnswer reports whether an answer is stored as text entries (word
// clouds, open text, quadrant notes and prediction reflections), with
// the entry bodies and tag.
func entryAnswer(sl *model.Slide, a model.Answer) (bodies []string, tag string, ok bool) {
	switch {
	case sl.Type == model.WordCloud:
		return a.Words, "", true
	case sl.Type == model.OpenText:
		return []string{a.Text}, "", true
	case sl.Type == model.QuadrantNotes:
		return []string{a.Text}, a.Area, true
	case sl.Type == model.Prediction && a.Text != "":
		return []string{a.Text}, "", true
	}
	return nil, "", false
}

// entryViews lists entries newest first as shown to a view (audiences
// only see visible ones).
func entryViews(d *slideData, audience bool) []EntryView {
	var out []EntryView
	for i := len(d.entries) - 1; i >= 0 && len(out) < MaxEntriesShown; i-- {
		e := d.entries[i]
		if audience && e.Status != store.StatusVisible {
			continue
		}
		v := EntryView{ID: e.ID, Body: e.Body, CreatedAt: e.CreatedAt, Area: e.Tag}
		if !audience {
			v.Status = e.Status
		}
		out = append(out, v)
	}
	return out
}

// exerciseResults adds the results of the exercise types, the confidence
// rating and the positioning extras. Caller holds s.mu.
func (s *Session) exerciseResults(sl *model.Slide, d *slideData, r *Results, reveal, audience bool) {
	resp := sortedResponses(d)
	switch sl.Type {
	case model.Matrix:
		r.Plane = tallyPlane(sl, resp)
		addQuartiles(sl, r.Matrix, resp)
	case model.QuadrantNotes:
		r.Entries = entryViews(d, audience)
		counts := map[string]int{}
		for _, e := range d.entries {
			if !audience || e.Status == store.StatusVisible {
				counts[e.Tag]++
			}
		}
		for _, c := range sl.Categories {
			r.Areas = append(r.Areas, AreaCount{ID: c.ID, Label: c.Label, Count: counts[c.ID]})
		}
	case model.Prediction:
		r.Entries = entryViews(d, audience)
		r.Prediction = tallyPrediction(sl, resp, len(d.entries), s.phase(sl), reveal)
	case model.BeforeAfter:
		r.Shift = tallyShift(sl, resp, s.phase(sl), s.minGroup())
	case model.BestWorst:
		r.BestWorst = tallyBestWorst(sl, resp)
	case model.Pairwise:
		r.Pairwise = tallyPairwise(sl, resp)
	}
	if sl.Confidence && sl.ConfidenceAllowed() {
		r.Confidence = tallyConfidence(sl, resp, reveal)
	}
}

func tallyPlane(sl *model.Slide, resp []*store.Response) *PlaneResult {
	p := &PlaneResult{Dots: []PlaneDot{}, Quadrants: make([]int, 4)}
	for _, r := range resp {
		for _, o := range sl.Options {
			pt, ok := r.Answer.Positions[o.ID]
			if !ok {
				continue
			}
			p.Quadrants[model.Quadrant(pt)]++
			p.Dots = append(p.Dots, PlaneDot{Item: o.ID, X: pt.X, Y: pt.Y})
		}
	}
	if len(p.Dots) > MaxPlaneDots {
		p.More = len(p.Dots) - MaxPlaneDots
		p.Dots = p.Dots[p.More:]
	}
	return p
}

// quartile returns the q-th quantile of sorted values (linear
// interpolation between the closest ranks).
func quartile(vals []float64, q float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	pos := q * float64(len(vals)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(vals)-1)
	return round1(vals[lo] + (vals[hi]-vals[lo])*(pos-float64(lo)))
}

// addQuartiles adds the interquartile range per axis and the item images
// to matrix results.
func addQuartiles(sl *model.Slide, items []MatrixResult, resp []*store.Response) {
	for i := range items {
		var xs, ys []float64
		for _, r := range resp {
			if pt, ok := r.Answer.Positions[items[i].ID]; ok {
				xs = append(xs, pt.X)
				ys = append(ys, pt.Y)
			}
		}
		sort.Float64s(xs)
		sort.Float64s(ys)
		m := &items[i]
		m.XQ1, m.XQ3, m.YQ1, m.YQ3 = quartile(xs, 0.25), quartile(xs, 0.75), quartile(ys, 0.25), quartile(ys, 0.75)
		if i < len(sl.Options) {
			m.Image, m.Alt = sl.Options[i].Image, sl.Options[i].Alt
		}
	}
}

func tallyPrediction(sl *model.Slide, resp []*store.Response, reflections int, phase string, reveal bool) *PredictionResult {
	p := &PredictionResult{Format: sl.Format, Phase: phase, Reflections: reflections}
	right := 0
	if sl.Format == model.FormatNumber {
		p.Number = tallySlider(sl, resp, reveal)
		p.Count = p.Number.Count
		if reveal && sl.CorrectValue != nil {
			tol := sl.SliderTolerance()
			for _, r := range resp {
				if r.Answer.Number != nil && math.Abs(*r.Answer.Number-*sl.CorrectValue) <= tol+1e-9 {
					right++
				}
			}
		}
	} else {
		counts := map[string]int{}
		for _, r := range resp {
			if len(r.Answer.Choices) == 1 {
				counts[r.Answer.Choices[0]]++
				p.Count++
			}
		}
		correct := map[string]bool{}
		for _, c := range sl.Correct {
			correct[c] = true
		}
		for _, o := range sl.Options {
			or := OptionResult{ID: o.ID, Label: optionLabel(o), Image: o.Image, Alt: o.Alt, Count: counts[o.ID]}
			if p.Count > 0 {
				or.Percent = round1(100 * float64(or.Count) / float64(p.Count))
			}
			if reveal && correct[o.ID] {
				or.Correct = true
				right += or.Count
			}
			p.Options = append(p.Options, or)
		}
	}
	if reveal {
		p.Right = &right
	}
	return p
}

// phaseIndex maps a before/after value to its bucket (scale value or
// option position), or -1.
func phaseIndex(sl *model.Slide, v *model.BeforeAfterValue) int {
	if v == nil {
		return -1
	}
	if sl.Format == model.FormatChoice {
		for i, o := range sl.Options {
			if o.ID == v.Choice {
				return i
			}
		}
		return -1
	}
	if v.Number == nil {
		return -1
	}
	i := int(*v.Number) - sl.ScaleMin
	if i < 0 || i > sl.ScaleMax-sl.ScaleMin {
		return -1
	}
	return i
}

func tallyShift(sl *model.Slide, resp []*store.Response, phase string, k int) *ShiftResult {
	n := len(sl.Options)
	if sl.Format != model.FormatChoice {
		n = sl.ScaleMax - sl.ScaleMin + 1
	}
	right := ""
	if len(sl.Correct) == 1 {
		right = sl.Correct[0]
	}
	sh := &ShiftResult{Format: sl.Format, Phase: phase, MinGroup: k,
		Before: PhaseDist{Counts: make([]int, n)}, After: PhaseDist{Counts: make([]int, n)}}
	trans := make([][]int, n)
	for i := range trans {
		trans[i] = make([]int, n)
	}
	var sumB, sumA, sumShift float64
	up, same, down, changed, bc, ac := 0, 0, 0, 0, 0, 0
	for _, r := range resp {
		b, a := phaseIndex(sl, r.Answer.Before), phaseIndex(sl, r.Answer.After)
		if b >= 0 {
			sh.Before.Count++
			sh.Before.Counts[b]++
			sumB += float64(b + sl.ScaleMin)
			if right != "" && r.Answer.Before.Choice == right {
				bc++
			}
		}
		if a >= 0 {
			sh.After.Count++
			sh.After.Counts[a]++
			sumA += float64(a + sl.ScaleMin)
			if right != "" && r.Answer.After.Choice == right {
				ac++
			}
		}
		if a < 0 || b < 0 {
			continue
		}
		sh.Paired++
		trans[b][a]++
		if a != b {
			changed++
		}
		delta := a - b
		if sl.Format == model.FormatChoice {
			// Choices move up or down only with a correct answer:
			// becoming right or wrong.
			delta = 0
			if right != "" {
				delta = boolInt(r.Answer.After.Choice == right) - boolInt(r.Answer.Before.Choice == right)
			}
		} else {
			sumShift += float64(delta)
		}
		switch {
		case delta == 0:
			same++
		case delta > 0:
			up++
		default:
			down++
		}
	}
	if sl.Format != model.FormatChoice {
		if sh.Before.Count > 0 {
			m := round1(sumB / float64(sh.Before.Count))
			sh.Before.Mean = &m
		}
		if sh.After.Count > 0 {
			m := round1(sumA / float64(sh.After.Count))
			sh.After.Mean = &m
		}
	} else if right != "" {
		sh.Before.Correct, sh.After.Correct = &bc, &ac
	}
	if sh.Paired < k {
		sh.Suppressed = sh.Paired > 0
		return sh
	}
	sh.Changed = &changed
	if sl.Format != model.FormatChoice || right != "" {
		sh.Up, sh.Same, sh.Down = &up, &same, &down
	}
	if sl.Format != model.FormatChoice {
		m := round1(sumShift / float64(sh.Paired))
		sh.MeanShift = &m
	}
	for i := range trans {
		for j, c := range trans[i] {
			if c > 0 && c < k {
				trans[i][j] = -1
			}
		}
	}
	sh.Transitions = trans
	return sh
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func tallyBestWorst(sl *model.Slide, resp []*store.Response) []BWResult {
	idx := make(map[string]int, len(sl.Options))
	out := make([]BWResult, len(sl.Options))
	for i, o := range sl.Options {
		idx[o.ID] = i
		out[i] = BWResult{ID: o.ID, Label: optionLabel(o), Image: o.Image, Alt: o.Alt}
	}
	for _, r := range resp {
		if len(r.Answer.Picks) == 0 {
			continue
		}
		sets := model.BestWorstSets(sl, r.ParticipantID)
		for i, p := range r.Answer.Picks {
			if i < len(sets) {
				for _, id := range sets[i] {
					if j, ok := idx[id]; ok {
						out[j].Shown++
					}
				}
			}
			if j, ok := idx[p.Best]; ok {
				out[j].Best++
			}
			if j, ok := idx[p.Worst]; ok {
				out[j].Worst++
			}
		}
	}
	for i := range out {
		if out[i].Shown > 0 {
			out[i].Score = math.Round(100*float64(out[i].Best-out[i].Worst)/float64(out[i].Shown)) / 100
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Best > out[j].Best
	})
	return out
}

// bradleyTerry estimates Bradley–Terry strengths from wins[i][j] (times i
// beat j) with Hunter's MM algorithm. Every item also gets one win and
// one loss against a virtual item of strength 1, so items that never won
// (or never lost) keep a finite strength.
func bradleyTerry(wins [][]int) []float64 {
	n := len(wins)
	p := make([]float64, n)
	for i := range p {
		p[i] = 1
	}
	w := make([]float64, n)
	for i := range wins {
		for j := range wins[i] {
			w[i] += float64(wins[i][j])
		}
	}
	for iter := 0; iter < 200; iter++ {
		next := make([]float64, n)
		delta := 0.0
		for i := 0; i < n; i++ {
			den := 2 / (p[i] + 1)
			for j := 0; j < n; j++ {
				if c := wins[i][j] + wins[j][i]; c > 0 && i != j {
					den += float64(c) / (p[i] + p[j])
				}
			}
			next[i] = (w[i] + 1) / den
			delta = math.Max(delta, math.Abs(next[i]-p[i]))
		}
		p = next
		if delta < 1e-9 {
			break
		}
	}
	return p
}

func tallyPairwise(sl *model.Slide, resp []*store.Response) []PairResult {
	n := len(sl.Options)
	idx := make(map[string]int, n)
	out := make([]PairResult, n)
	for i, o := range sl.Options {
		idx[o.ID] = i
		out[i] = PairResult{ID: o.ID, Label: optionLabel(o), Image: o.Image, Alt: o.Alt}
	}
	wins := make([][]int, n)
	for i := range wins {
		wins[i] = make([]int, n)
	}
	for _, r := range resp {
		for _, p := range r.Answer.Pairs {
			a, okA := idx[p.A]
			b, okB := idx[p.B]
			if !okA || !okB || a == b {
				continue
			}
			out[a].Comparisons++
			out[b].Comparisons++
			if p.Winner == p.A {
				out[a].Wins++
				wins[a][b]++
			} else if p.Winner == p.B {
				out[b].Wins++
				wins[b][a]++
			}
		}
	}
	strength := bradleyTerry(wins)
	total := 0.0
	for _, v := range strength {
		total += v
	}
	for i := range out {
		if out[i].Comparisons > 0 {
			out[i].WinRate = round1(100 * float64(out[i].Wins) / float64(out[i].Comparisons))
		}
		if total > 0 {
			out[i].Strength = round1(100 * strength[i] / total)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Strength != out[j].Strength {
			return out[i].Strength > out[j].Strength
		}
		return out[i].WinRate > out[j].WinRate
	})
	return out
}

func tallyConfidence(sl *model.Slide, resp []*store.Response, showCorrect bool) *ConfidenceResult {
	c := &ConfidenceResult{Levels: make([]int, model.ConfidenceMax)}
	choice := sl.Type != model.Quiz || sl.QuizKind == model.QuizChoice || sl.QuizKind == model.QuizTrueFalse
	sum, cnt := map[string]int{}, map[string]int{}
	grid := &ConfidenceGrid{}
	graded := sl.Type == model.Quiz && showCorrect
	for _, r := range resp {
		lv := r.Answer.Confidence
		if lv < 1 || lv > model.ConfidenceMax {
			continue
		}
		c.Rated++
		c.Levels[lv-1]++
		if choice {
			for _, id := range r.Answer.Choices {
				sum[id] += lv
				cnt[id]++
			}
		}
		if graded {
			if sl.QuizKind == model.QuizGraded && r.Answer.Grade == nil {
				continue // not graded yet
			}
			right := model.QuizCorrect(sl, r.Answer)
			switch {
			case model.Confident(lv) && right:
				grid.ConfidentRight++
			case model.Confident(lv):
				grid.ConfidentWrong++
			case right:
				grid.UnsureRight++
			default:
				grid.UnsureWrong++
			}
		}
	}
	if choice {
		for _, o := range sl.Options {
			oc := OptionConfidence{ID: o.ID, Count: cnt[o.ID]}
			if oc.Count > 0 {
				oc.Mean = round1(float64(sum[o.ID]) / float64(oc.Count))
			}
			c.Options = append(c.Options, oc)
		}
	}
	if graded {
		c.Grid = grid
	}
	return c
}
