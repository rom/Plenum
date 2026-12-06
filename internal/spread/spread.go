// Package spread describes how the answers to a question are spread out:
// the five-number summary, mean and standard deviation of numeric answers
// (per scale statement, ranking item, points option, matrix axis, number,
// slider or NPS question), a compact distribution for drawing, and for
// choice questions the share of every option with a 95 % confidence
// interval and, for single-choice questions, an agreement index.
//
// Everything is computed from answers on request and never contains
// participant identifiers. A question with fewer respondents than the
// small-group threshold has no figures (Suppressed), and so has any item
// that fewer than the threshold answered: a minimum and maximum of two
// answers would give both answers away.
package spread

import (
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
)

// Kinds of a Result.
const (
	KindNumeric = "numeric"
	KindChoice  = "choice"
)

// Axes of a matrix (two-axis positioning) item.
const (
	AxisX = "x"
	AxisY = "y"
)

// MaxBins bounds the distribution of an item. Integer domains with at
// most MaxBins values get one bin per value; anything else gets
// EqualBins bins of equal width.
const (
	MaxBins   = 21
	EqualBins = 10
)

// Z95 is the normal quantile of a two-sided 95 % interval.
const Z95 = 1.959963984540054

// Summary is the five-number summary, mean and sample standard deviation
// of a set of numbers. Quartiles interpolate linearly between the closest
// ranks (the default of most spreadsheets). SD is nil below two values.
type Summary struct {
	N      int      `json:"n"`
	Min    float64  `json:"min"`
	Q1     float64  `json:"q1"`
	Median float64  `json:"median"`
	Q3     float64  `json:"q3"`
	Max    float64  `json:"max"`
	Mean   float64  `json:"mean"`
	SD     *float64 `json:"sd,omitempty"`
}

// IQR is the interquartile range.
func (s *Summary) IQR() float64 { return s.Q3 - s.Q1 }

// Bin is one bar of a distribution: the values from From up to To (To
// included for the last bin and for single-value bins, where From == To).
type Bin struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Count int     `json:"count"`
}

// Item is the spread of one statement, option, ranking item or matrix
// axis.
type Item struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Axis is "x" or "y" for the two items of a matrix row.
	Axis string `json:"axis,omitempty"`
	// Suppressed is set when fewer than the threshold answered this item.
	Suppressed bool `json:"suppressed,omitempty"`

	// Numeric items.
	Stats *Summary `json:"stats,omitempty"`
	Bins  []Bin    `json:"bins,omitempty"`
	// Consensus is the Tastle–Wierman consensus of an ordinal scale
	// (1: everyone gave the same value, 0: split between both ends).
	Consensus *float64 `json:"consensus,omitempty"`

	// Choice items: how many respondents chose the option, the share in
	// percent and its 95 % Wilson score interval (percent).
	Count int      `json:"count,omitempty"`
	Share *float64 `json:"share,omitempty"`
	Low   *float64 `json:"low,omitempty"`
	High  *float64 `json:"high,omitempty"`
}

// Result is the spread of one question.
type Result struct {
	Kind string `json:"kind"`
	// N is the number of respondents; MinGroup the threshold applied.
	N          int  `json:"n"`
	MinGroup   int  `json:"min_group"`
	Suppressed bool `json:"suppressed,omitempty"`
	// Lo and Hi are the axis range of numeric items (for drawing).
	Lo float64 `json:"lo"`
	Hi float64 `json:"hi"`
	// Lower marks ranking positions, where a lower number is better.
	Lower bool `json:"lower,omitempty"`
	// Agreement (single-choice questions) is 1 minus the normalised
	// entropy of the answers: 1 when everyone chose the same option, 0
	// when the answers are spread evenly over all options.
	Agreement *float64 `json:"agreement,omitempty"`
	Items     []Item   `json:"items"`
}

// Supported reports whether a slide's answers have a spread.
func Supported(sl *model.Slide) bool {
	switch sl.Type {
	case model.MultipleChoice, model.YesNo, model.ImageChoice, model.Scale, model.NPS, model.Ranking,
		model.Points, model.Number, model.Slider, model.Matrix:
		return true
	case model.Quiz:
		return sl.QuizKind == model.QuizChoice || sl.QuizKind == model.QuizTrueFalse || sl.QuizKind == model.QuizNumber
	}
	return false
}

func label(o model.Option) string {
	if o.Label == "" {
		return o.Alt
	}
	return o.Label
}

// Compute returns the spread of the answers to sl, or nil for a slide type
// without one. minGroup < 1 counts as 1.
func Compute(sl *model.Slide, answers []model.Answer, minGroup int) *Result {
	if !Supported(sl) {
		return nil
	}
	minGroup = max(minGroup, 1)
	r := &Result{Kind: KindNumeric, N: len(answers), MinGroup: minGroup}
	r.Suppressed = r.N > 0 && r.N < minGroup
	switch sl.Type {
	case model.MultipleChoice, model.YesNo, model.ImageChoice, model.Quiz:
		if sl.Type == model.Quiz && sl.QuizKind == model.QuizNumber {
			numberSpread(r, sl, answers, minGroup)
			break
		}
		choiceSpread(r, sl, answers)
	case model.Scale:
		r.Lo, r.Hi = float64(sl.ScaleMin), float64(sl.ScaleMax)
		for _, o := range sl.Options {
			var vs []float64
			for _, a := range answers {
				if v, ok := a.Scores[o.ID]; ok && v >= sl.ScaleMin && v <= sl.ScaleMax {
					vs = append(vs, float64(v))
				}
			}
			r.Items = append(r.Items, numericItem(Item{ID: o.ID, Label: label(o)}, vs, r, minGroup, true))
		}
	case model.NPS:
		r.Lo, r.Hi = 0, model.NPSMax
		var vs []float64
		for _, a := range answers {
			if a.Number != nil && *a.Number >= 0 && *a.Number <= model.NPSMax {
				vs = append(vs, *a.Number)
			}
		}
		r.Items = append(r.Items, numericItem(Item{ID: "nps"}, vs, r, minGroup, true))
	case model.Ranking:
		r.Lo, r.Hi, r.Lower = 1, float64(max(len(sl.Options), 1)), true
		for _, o := range sl.Options {
			var vs []float64
			for _, a := range answers {
				for i, id := range a.Order {
					if id == o.ID {
						vs = append(vs, float64(i+1))
						break
					}
				}
			}
			r.Items = append(r.Items, numericItem(Item{ID: o.ID, Label: label(o)}, vs, r, minGroup, false))
		}
	case model.Points:
		r.Lo, r.Hi = 0, float64(max(sl.Budget, 1))
		for _, o := range sl.Options {
			vs := make([]float64, 0, len(answers))
			for _, a := range answers {
				vs = append(vs, float64(a.Points[o.ID])) // nothing given counts as 0
			}
			r.Items = append(r.Items, numericItem(Item{ID: o.ID, Label: label(o)}, vs, r, minGroup, false))
		}
	case model.Number, model.Slider:
		numberSpread(r, sl, answers, minGroup)
	case model.Matrix:
		r.Lo, r.Hi = 0, model.MatrixMax
		for _, o := range sl.Options {
			var xs, ys []float64
			for _, a := range answers {
				if p, ok := a.Positions[o.ID]; ok && finite(p.X) && finite(p.Y) {
					xs = append(xs, p.X)
					ys = append(ys, p.Y)
				}
			}
			r.Items = append(r.Items,
				numericItem(Item{ID: o.ID, Label: label(o), Axis: AxisX}, xs, r, minGroup, false),
				numericItem(Item{ID: o.ID, Label: label(o), Axis: AxisY}, ys, r, minGroup, false))
		}
	}
	return r
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func numberSpread(r *Result, sl *model.Slide, answers []model.Answer, minGroup int) {
	var vs []float64
	for _, a := range answers {
		if a.Number != nil && finite(*a.Number) {
			vs = append(vs, *a.Number)
		}
	}
	if sl.Type == model.Slider && sl.MaxValue > sl.MinValue {
		r.Lo, r.Hi = sl.MinValue, sl.MaxValue
	} else if len(vs) > 0 {
		r.Lo, r.Hi = vs[0], vs[0]
		for _, v := range vs {
			r.Lo, r.Hi = math.Min(r.Lo, v), math.Max(r.Hi, v)
		}
	}
	r.Items = append(r.Items, numericItem(Item{ID: "number"}, vs, r, minGroup, false))
}

// numericItem fills the summary and distribution of one item unless the
// question or the item is below the threshold.
func numericItem(it Item, vs []float64, r *Result, minGroup int, ordinal bool) Item {
	if r.Suppressed {
		return it
	}
	if len(vs) > 0 && len(vs) < minGroup {
		it.Suppressed = true
		return it
	}
	it.Stats = Summarize(vs)
	if it.Stats == nil {
		return it
	}
	it.Bins = Distribution(vs, r.Lo, r.Hi)
	if ordinal {
		it.Consensus = Consensus(vs, r.Lo, r.Hi)
	}
	return it
}

func choiceSpread(r *Result, sl *model.Slide, answers []model.Answer) {
	r.Kind = KindChoice
	counts := map[string]int{}
	for _, a := range answers {
		seen := map[string]bool{}
		for _, c := range a.Choices {
			if !seen[c] {
				seen[c] = true
				counts[c]++
			}
		}
	}
	single := !sl.MultiSelect || sl.MaxChoices == 1
	var cs []int
	for _, o := range sl.Options {
		it := Item{ID: o.ID, Label: label(o)}
		if !r.Suppressed && r.N > 0 {
			it.Count = counts[o.ID]
			share, lo, hi := Wilson(it.Count, r.N)
			it.Share, it.Low, it.High = fp(round2(100*share)), fp(round2(100*lo)), fp(round2(100*hi))
		}
		cs = append(cs, counts[o.ID])
		r.Items = append(r.Items, it)
	}
	if single && !r.Suppressed && r.N > 0 {
		r.Agreement = Agreement(cs)
	}
}

func fp(v float64) *float64 { return &v }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Quantile returns the q-th quantile (0–1) of sorted values, interpolating
// linearly between the closest ranks. It is 0 for no values.
func Quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	q = math.Min(math.Max(q, 0), 1)
	pos := q * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(sorted)-1)
	return sorted[lo] + (sorted[hi]-sorted[lo])*(pos-float64(lo))
}

// Summarize returns the summary of the values (rounded to two decimals),
// or nil for none. Non-finite values are ignored.
func Summarize(values []float64) *Summary {
	vs := make([]float64, 0, len(values))
	for _, v := range values {
		if finite(v) {
			vs = append(vs, v)
		}
	}
	if len(vs) == 0 {
		return nil
	}
	sort.Float64s(vs)
	n := len(vs)
	sum := 0.0
	for _, v := range vs {
		sum += v
	}
	mean := sum / float64(n)
	s := &Summary{N: n, Min: round2(vs[0]), Max: round2(vs[n-1]), Mean: round2(mean),
		Q1: round2(Quantile(vs, 0.25)), Median: round2(Quantile(vs, 0.5)), Q3: round2(Quantile(vs, 0.75))}
	if n >= 2 {
		ss := 0.0
		for _, v := range vs {
			ss += (v - mean) * (v - mean)
		}
		s.SD = fp(round2(math.Sqrt(ss / float64(n-1))))
	}
	return s
}

// Distribution counts the values in bins over [lo, hi]: one bin per whole
// number when the range holds at most MaxBins whole numbers and every
// value is whole, otherwise EqualBins bins of equal width. Values outside
// the range go to the first or last bin.
func Distribution(values []float64, lo, hi float64) []Bin {
	if hi < lo {
		lo, hi = hi, lo
	}
	whole := lo == math.Trunc(lo) && hi == math.Trunc(hi) && hi-lo+1 <= MaxBins
	for _, v := range values {
		if finite(v) && v != math.Trunc(v) {
			whole = false
			break
		}
	}
	var bins []Bin
	switch {
	case whole:
		for x := lo; x <= hi; x++ {
			bins = append(bins, Bin{From: x, To: x})
		}
	case hi == lo:
		bins = []Bin{{From: lo, To: hi}}
	default:
		w := (hi - lo) / EqualBins
		for i := 0; i < EqualBins; i++ {
			bins = append(bins, Bin{From: round2(lo + float64(i)*w), To: round2(lo + float64(i+1)*w)})
		}
		bins[EqualBins-1].To = round2(hi)
	}
	for _, v := range values {
		if !finite(v) {
			continue
		}
		var i int
		switch {
		case whole:
			i = int(v - lo)
		case hi == lo:
			i = 0
		default:
			i = int((v - lo) / (hi - lo) * EqualBins)
		}
		bins[min(max(i, 0), len(bins)-1)].Count++
	}
	return bins
}

// Wilson returns the share k/n and its 95 % Wilson score interval, all
// from 0 to 1. n = 0 gives zeros.
func Wilson(k, n int) (share, lo, hi float64) {
	if n <= 0 {
		return 0, 0, 0
	}
	k = min(max(k, 0), n)
	p := float64(k) / float64(n)
	z2 := Z95 * Z95
	nf := float64(n)
	den := 1 + z2/nf
	centre := (p + z2/(2*nf)) / den
	half := Z95 * math.Sqrt(p*(1-p)/nf+z2/(4*nf*nf)) / den
	return p, math.Max(0, centre-half), math.Min(1, centre+half)
}

// Agreement is 1 minus the normalised Shannon entropy of the counts (over
// all options, chosen or not), rounded to two decimals; nil for fewer
// than two options or no answers.
func Agreement(counts []int) *float64 {
	total := 0
	for _, c := range counts {
		total += max(c, 0)
	}
	if len(counts) < 2 || total == 0 {
		return nil
	}
	h := 0.0
	for _, c := range counts {
		if c > 0 {
			p := float64(c) / float64(total)
			h -= p * math.Log2(p)
		}
	}
	return fp(round2(math.Max(0, 1-h/math.Log2(float64(len(counts))))))
}

// Consensus is the Tastle–Wierman consensus of ordinal values on the
// scale lo..hi, rounded to two decimals: 1 when all values are equal, 0
// when they are split evenly between both ends. nil for no values or an
// empty scale.
func Consensus(values []float64, lo, hi float64) *float64 {
	width := hi - lo
	if width <= 0 || len(values) == 0 {
		return nil
	}
	counts := map[float64]int{}
	sum := 0.0
	for _, v := range values {
		counts[v]++
		sum += v
	}
	n := float64(len(values))
	mean := sum / n
	c := 1.0
	for v, k := range counts {
		d := 1 - math.Abs(v-mean)/width
		if d <= 0 {
			continue // only reachable with zero weight
		}
		c += float64(k) / n * math.Log2(d)
	}
	return fp(round2(math.Min(1, math.Max(0, c))))
}

// Range returns the smallest and largest finite value (0, 0 for none).
func Range(values []float64) (lo, hi float64) {
	first := true
	for _, v := range values {
		if !finite(v) {
			continue
		}
		if first {
			lo, hi, first = v, v, false
			continue
		}
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	return lo, hi
}
