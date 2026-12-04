package live

// Aggregation for the points, number, matrix, pin and form slide types.

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// PointsResult is the aggregate of one option on a points slide.
type PointsResult struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Average float64 `json:"average"` // points per respondent
	Total   int     `json:"total"`
	Count   int     `json:"count"` // respondents who gave it any points
}

// Bin is one histogram bar of a number slide. A bin of a single value has
// From == To; otherwise it covers [From, To), the last bin including To.
type Bin struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Count int     `json:"count"`
}

// NumberResult summarises the answers to a number slide. Correct is only
// present for presenters or after the presenter revealed it.
type NumberResult struct {
	Count   int      `json:"count"`
	Mean    float64  `json:"mean"`
	Median  float64  `json:"median"`
	Min     float64  `json:"min"`
	Max     float64  `json:"max"`
	Bins    []Bin    `json:"bins"`
	Correct *float64 `json:"correct,omitempty"`
	// Sliders, with the target shown: the tolerance, the mean absolute
	// error and the percentage of answers within the tolerance.
	Tolerance *float64 `json:"tolerance,omitempty"`
	MAE       *float64 `json:"mae,omitempty"`
	Within    *float64 `json:"within,omitempty"`
}

// MatrixResult is the average position of one item on the 2×2 matrix.
type MatrixResult struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Count int     `json:"count"`
	// Image and Alt are the item's image (two-axis positioning).
	Image string `json:"image,omitempty"`
	Alt   string `json:"alt,omitempty"`
	// The interquartile range of the placements on each axis.
	XQ1 float64 `json:"x_q1"`
	XQ3 float64 `json:"x_q3"`
	YQ1 float64 `json:"y_q1"`
	YQ3 float64 `json:"y_q3"`
}

// NumberStats are the minimum, maximum and average of numeric answers.
type NumberStats struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Average float64 `json:"average"`
}

// FieldResult summarises one form field.
type FieldResult struct {
	ID      string          `json:"id"`
	Label   string          `json:"label"`
	Kind    model.FieldKind `json:"kind"`
	Count   int             `json:"count"`
	Options []OptionResult  `json:"options,omitempty"`
	Stats   *NumberStats    `json:"stats,omitempty"`
	Texts   []string        `json:"texts,omitempty"`
	// Hidden marks answers that are withheld from this view: e-mail
	// addresses always (export only), free text while moderated.
	Hidden bool `json:"hidden,omitempty"`
}

// Limits on what the newer types send to clients.
const (
	MaxBins          = 20
	HeatSize         = 20 // the pin heat map is HeatSize × HeatSize cells
	MaxPinsShown     = 1000
	MaxFormTexts     = 50  // per field
	MaxFormTextTotal = 300 // per form
)

// sortedResponses returns responses oldest first (participant id breaks
// ties) so aggregates never depend on map order.
func sortedResponses(d *slideData) []*store.Response {
	out := make([]*store.Response, 0, len(d.responses))
	for _, r := range d.responses {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ParticipantID < out[j].ParticipantID
	})
	return out
}

func tallyInteractive(r *Results, s *model.Slide, d *slideData, showCorrect bool) {
	resp := sortedResponses(d)
	switch s.Type {
	case model.Points:
		r.Points = tallyPoints(s, resp)
	case model.Number:
		r.Number = tallyNumber(s, resp)
		if showCorrect && s.CorrectValue != nil {
			c := *s.CorrectValue
			r.Number.Correct = &c
		}
	case model.Slider:
		r.Number = tallySlider(s, resp, showCorrect)
	case model.Matrix:
		r.Matrix = tallyMatrix(s, resp)
	case model.Pin:
		r.Pins, r.Heat = tallyPins(resp)
	case model.Form:
		r.Fields = tallyForm(s, resp)
	}
}

func tallyPoints(s *model.Slide, resp []*store.Response) []PointsResult {
	out := make([]PointsResult, 0, len(s.Options))
	for _, o := range s.Options {
		pr := PointsResult{ID: o.ID, Label: o.Label}
		for _, r := range resp {
			if v := r.Answer.Points[o.ID]; v > 0 {
				pr.Total += v
				pr.Count++
			}
		}
		if len(resp) > 0 {
			pr.Average = round1(float64(pr.Total) / float64(len(resp)))
		}
		out = append(out, pr)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total > out[j].Total })
	return out
}

// decimals returns how many decimals a step needs (capped at 6).
func decimals(step float64) int {
	s := strconv.FormatFloat(step, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return min(6, len(s)-i-1)
	}
	return 0
}

func roundDec(x float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(x*p) / p
}

func tallyNumber(s *model.Slide, resp []*store.Response) *NumberResult {
	vals := make([]float64, 0, len(resp))
	for _, r := range resp {
		if r.Answer.Number != nil && !math.IsNaN(*r.Answer.Number) && !math.IsInf(*r.Answer.Number, 0) {
			vals = append(vals, *r.Answer.Number)
		}
	}
	nr := &NumberResult{Count: len(vals), Bins: []Bin{}}
	if len(vals) == 0 {
		return nr
	}
	sort.Float64s(vals)
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	prec := decimals(s.Step) + 1
	n := len(vals)
	nr.Mean = roundDec(sum/float64(n), prec)
	if n%2 == 1 {
		nr.Median = vals[n/2]
	} else {
		nr.Median = roundDec((vals[n/2-1]+vals[n/2])/2, prec)
	}
	nr.Min, nr.Max = vals[0], vals[n-1]
	nr.Bins = numberBins(vals, s.Step)
	return nr
}

// niceWidth rounds w up to 1, 2, 2.5 or 5 × 10^k.
func niceWidth(w float64) float64 {
	if !(w > 0) {
		return 1
	}
	base := math.Pow(10, math.Floor(math.Log10(w)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*base >= w*(1-1e-9) {
			return m * base
		}
	}
	return 10 * base
}

// numberBins builds a histogram over the observed range of sorted values.
// When the answers span at most MaxBins step values, every value gets its
// own bar; otherwise the range is cut into "nice" equal-width bins, about
// √n of them (5 to MaxBins).
func numberBins(vals []float64, step float64) []Bin {
	lo, hi := vals[0], vals[len(vals)-1]
	if step > 0 {
		if distinct := math.Round((hi-lo)/step) + 1; distinct <= MaxBins {
			bins := make([]Bin, int(distinct))
			for i := range bins {
				v := roundDec(lo+float64(i)*step, decimals(step))
				bins[i] = Bin{From: v, To: v}
			}
			for _, v := range vals {
				i := int(math.Round((v - lo) / step))
				bins[min(max(i, 0), len(bins)-1)].Count++
			}
			return bins
		}
	}
	k := math.Min(MaxBins, math.Max(5, math.Ceil(math.Sqrt(float64(len(vals))))))
	// More than MaxBins step values span the range, so this width is
	// always at least one step.
	width := niceWidth((hi - lo) / k)
	start := math.Floor(lo/width) * width
	// The last bin includes its upper edge, so a maximum exactly on a
	// boundary does not open an extra, almost empty bin.
	nb := min(max(1, int(math.Ceil((hi-start)/width))), MaxBins+5)
	bins := make([]Bin, nb)
	for i := range bins {
		from := start + float64(i)*width
		bins[i] = Bin{From: cleanNum(from), To: cleanNum(from + width)}
	}
	for _, v := range vals {
		i := int(math.Floor((v - start) / width))
		bins[min(max(i, 0), nb-1)].Count++
	}
	return bins
}

func cleanNum(x float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 12, 64), 64)
	return f
}

func tallyMatrix(s *model.Slide, resp []*store.Response) []MatrixResult {
	out := make([]MatrixResult, 0, len(s.Options))
	for _, o := range s.Options {
		mr := MatrixResult{ID: o.ID, Label: o.Label}
		var sx, sy float64
		for _, r := range resp {
			if p, ok := r.Answer.Positions[o.ID]; ok {
				sx += p.X
				sy += p.Y
				mr.Count++
			}
		}
		if mr.Count > 0 {
			mr.X = round1(sx / float64(mr.Count))
			mr.Y = round1(sy / float64(mr.Count))
		}
		out = append(out, mr)
	}
	return out
}

// tallyPins returns the most recent pins (at most MaxPinsShown) and a
// HeatSize × HeatSize density grid over all pins, row by row from the top.
func tallyPins(resp []*store.Response) ([]model.Point, []int) {
	var pins []model.Point
	heat := make([]int, HeatSize*HeatSize)
	for _, r := range resp {
		for _, p := range r.Answer.Pins {
			if !(p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1) {
				continue
			}
			pins = append(pins, p)
			cx := min(HeatSize-1, int(p.X*HeatSize))
			cy := min(HeatSize-1, int(p.Y*HeatSize))
			heat[cy*HeatSize+cx]++
		}
	}
	if len(pins) == 0 {
		return nil, nil
	}
	if len(pins) > MaxPinsShown {
		pins = pins[len(pins)-MaxPinsShown:]
	}
	return pins, heat
}

func tallyForm(s *model.Slide, resp []*store.Response) []FieldResult {
	out := make([]FieldResult, 0, len(s.Fields))
	textBudget := MaxFormTextTotal
	for i := range s.Fields {
		fd := &s.Fields[i]
		fr := FieldResult{ID: fd.ID, Label: fd.Label, Kind: fd.Kind}
		counts := map[string]int{}
		var sum float64
		for _, r := range resp {
			v, ok := r.Answer.Fields[fd.ID]
			if !ok {
				continue
			}
			fr.Count++
			switch {
			case v.Choices != nil:
				for _, c := range v.Choices {
					counts[c]++
				}
			case v.Bool != nil:
				counts[strconv.FormatBool(*v.Bool)]++
			case v.Number != nil:
				n := *v.Number
				if fr.Stats == nil {
					fr.Stats = &NumberStats{Min: n, Max: n}
				}
				fr.Stats.Min = math.Min(fr.Stats.Min, n)
				fr.Stats.Max = math.Max(fr.Stats.Max, n)
				sum += n
				if fd.Kind == model.Rating {
					counts[strconv.FormatFloat(n, 'f', -1, 64)]++
				}
			}
		}
		if fr.Stats != nil {
			fr.Stats.Average = round1(sum / float64(fr.Count))
		}
		opt := func(id, label string) {
			o := OptionResult{ID: id, Label: label, Count: counts[id]}
			if fr.Count > 0 {
				o.Percent = round1(100 * float64(o.Count) / float64(fr.Count))
			}
			fr.Options = append(fr.Options, o)
		}
		switch fd.Kind {
		case model.SingleChoice, model.MultiChoice:
			for _, o := range fd.Options {
				opt(o.ID, o.Label)
			}
		case model.Checkbox:
			opt("true", "yes")
			opt("false", "no")
		case model.Rating:
			for v := 1; v <= model.RatingMax; v++ {
				opt(strconv.Itoa(v), strconv.Itoa(v))
			}
		case model.Email:
			fr.Hidden = true
		case model.ShortText, model.LongText, model.Date:
			// Newest first, bounded per field and per form.
			for j := len(resp) - 1; j >= 0 && len(fr.Texts) < MaxFormTexts && textBudget > 0; j-- {
				if v, ok := resp[j].Answer.Fields[fd.ID]; ok && v.Text != "" {
					fr.Texts = append(fr.Texts, v.Text)
					textBudget--
				}
			}
		}
		out = append(out, fr)
	}
	return out
}

// filterForm runs the profanity filter over the free-text answers of a
// form: blocked words reject the submission, masked words are replaced.
// Caller holds s.mu.
func (s *Session) filterForm(sl *model.Slide, a *model.Answer) error {
	mode := s.filterMode()
	for _, fd := range sl.Fields {
		v, ok := a.Fields[fd.ID]
		if !ok || !fd.Kind.Text() {
			continue
		}
		out, rejected, _ := s.m.mod.Load().filter.Apply(mode, v.Text)
		if rejected {
			return ErrRejected
		}
		v.Text = out
		a.Fields[fd.ID] = v
	}
	return nil
}

// moderateForm withholds free text from audience views while text
// moderation is on. Caller holds s.mu.
func (s *Session) moderateForm(r *Results, audience bool) {
	if r == nil || r.Type != model.Form || !s.pres.Settings.TextModeration {
		return
	}
	r.Moderated = true
	if !audience {
		return
	}
	for i := range r.Fields {
		if r.Fields[i].Kind.Text() {
			r.Fields[i].Texts = nil
			r.Fields[i].Hidden = true
		}
	}
}

// revealedFor reports whether the correct answer of sl is revealed to the
// audience: quiz after its timer or the presenter's reveal, number guesses
// after the presenter's reveal while the slide is shown. Caller holds s.mu.
func (s *Session) revealedFor(sl *model.Slide) bool {
	if !s.state.Revealed {
		return false
	}
	switch sl.Type {
	case model.Quiz:
		return s.state.QuizSlide == sl.ID
	case model.Number, model.Slider:
		cur := s.current()
		return cur != nil && cur.ID == sl.ID
	}
	return false
}

// revealedState reports whether the slide's hidden answer is shown: the
// reveal of the current quiz, number or slider, or a prediction slide in
// its reflection phase. Caller holds s.mu.
func (s *Session) revealedState(sl *model.Slide) bool {
	if sl.Type == model.Prediction {
		return s.phase(sl) == model.PhaseReflect
	}
	if sl.Type.IsPuzzle() {
		return s.puzzleRevealed(sl)
	}
	return s.revealedFor(sl)
}
