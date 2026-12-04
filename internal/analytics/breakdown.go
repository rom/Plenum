package analytics

// "Break down by…": a crosstab of one question (the target) by the answer
// to a single-choice question (the source, for example "department").
//
// Answers are joined per participant within one session, server-side; the
// output never contains participant identifiers. Each participant counts
// with their final answer: the answer of the latest round of the question
// they answered in the session (changed answers overwrite the stored row,
// so a round holds only the final answer anyway).
//
// Small-group suppression (the rule, see also docs/THREATMODEL.md):
//
//  1. The unit of suppression is a row (group): the participants with a
//     given source answer who also answered the target, plus the "No
//     answer" row of participants who answered the target but not the
//     source. Cells within a row are never suppressed; a row of k or more
//     people may show that one of them chose an option, but not who.
//  2. Every row with fewer than k participants is merged into "Other
//     (small groups)". If that merged row would itself be smaller than k,
//     the smallest remaining visible rows are added to it until it reaches
//     k, so the merged row can neither be read directly nor recovered as
//     total minus the visible rows. If everything ends up merged and the
//     total is below k, the whole table is suppressed and only the number
//     of participants is shown.
//  3. k is max(organisation minimum, presentation setting): a presentation
//     can raise but never lower it, and it is never taken from the request,
//     so nobody can ask for the same table at two thresholds. (The merged
//     sets are nested anyway: a higher k only adds rows that were visible
//     at a lower k.)
//  4. Breakdowns exist only per session. There is no union of sessions,
//     rounds or cohorts, so tables over overlapping populations that could
//     be subtracted from each other are never produced.
//  5. JSON, CSV, XLSX, PDF and the big screen all use the same computed
//     table; suppressed rows are removed before anything leaves this
//     package.
//
// Residual risk: watching the same table before and after one more person
// answers shows that person's row and answer. This also holds for live
// results without a breakdown; presenters who need more protection raise
// the presentation's threshold.

import (
	"errors"
	"math"
	"sort"
	"strconv"

	"github.com/rom/plenum/internal/model"
)

// DefaultBreakdownMinGroup is the default breakdown threshold.
const DefaultBreakdownMinGroup = 5

// MaxBreakdownBins bounds the value columns of a numeric target.
const MaxBreakdownBins = 11

// Breakdown kinds.
const (
	BreakdownChoice = "choice" // counts per option
	BreakdownScale  = "scale"  // distribution, mean and median
)

// Row kinds.
const (
	RowGroup    = "group"
	RowNoAnswer = "no_answer"
	RowOther    = "other"
	RowTotal    = "total"
)

// Breakdown errors.
var (
	ErrBreakdownSource = errors.New("analytics: the source must be a single-choice question")
	ErrBreakdownTarget = errors.New("analytics: the target cannot be broken down")
	ErrBreakdownSame   = errors.New("analytics: source and target must differ")
)

// BreakdownQuestion names a question of a breakdown.
type BreakdownQuestion struct {
	SlideID string          `json:"slide_id"`
	Number  int             `json:"number"`
	Title   string          `json:"title"`
	Type    model.SlideType `json:"type"`
}

// BreakdownColumn is an option (choice targets) or a value bin (scale
// targets).
type BreakdownColumn struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Correct bool   `json:"correct,omitempty"`
}

// BreakdownRow is one group. RowPct is the share of the row's participants
// who chose each column; ColPct the share of each column's total that is
// in this row (both in percent, one decimal). For scale targets Mean and
// Median describe the row's values (NPS adds the score).
type BreakdownRow struct {
	Key    string    `json:"key"`
	Label  string    `json:"label"`
	Kind   string    `json:"kind"`
	N      int       `json:"n"`
	Counts []int     `json:"counts"`
	RowPct []float64 `json:"row_pct"`
	ColPct []float64 `json:"col_pct"`
	Mean   *float64  `json:"mean,omitempty"`
	Median *float64  `json:"median,omitempty"`
	NPS    *float64  `json:"nps,omitempty"`
	// Merged names the groups merged into "Other (small groups)".
	Merged []string `json:"merged,omitempty"`
}

// Breakdown is a suppressed crosstab ready for any output.
type Breakdown struct {
	SessionID    string            `json:"session_id"`
	SessionLabel string            `json:"session_label"`
	Source       BreakdownQuestion `json:"source"`
	Target       BreakdownQuestion `json:"target"`
	// Statement is the scale statement of a scale target.
	Statement      string            `json:"statement,omitempty"`
	StatementLabel string            `json:"statement_label,omitempty"`
	Kind           string            `json:"kind"`
	MinGroup       int               `json:"min_group"`
	Columns        []BreakdownColumn `json:"columns"`
	Rows           []BreakdownRow    `json:"rows"`
	Total          BreakdownRow      `json:"total"`
	// SourceOnly and TargetOnly count participants who answered only one
	// of the two questions (TargetOnly is the size of the "No answer"
	// group, which may be merged into Other).
	SourceOnly int `json:"source_only"`
	TargetOnly int `json:"target_only"`
	// Suppressed is set when even all groups together are below
	// MinGroup: then Rows is empty and Total carries only N.
	Suppressed bool `json:"suppressed,omitempty"`
}

// BreakdownSource reports whether sl can group a breakdown.
func BreakdownSource(sl *model.Slide) bool {
	switch sl.Type {
	case model.YesNo:
		return true
	case model.MultipleChoice, model.ImageChoice:
		return !sl.MultiSelect && sl.MaxChoices <= 1 && len(sl.Options) > 0
	}
	return false
}

// BreakdownTarget returns the breakdown kind of sl, or "" when it cannot be
// a target.
func BreakdownTarget(sl *model.Slide) string {
	switch sl.Type {
	case model.MultipleChoice, model.ImageChoice, model.YesNo:
		return BreakdownChoice
	case model.Quiz:
		if sl.QuizKind == model.QuizChoice || sl.QuizKind == model.QuizTrueFalse {
			return BreakdownChoice
		}
	case model.Scale, model.Slider, model.Number, model.NPS:
		return BreakdownScale
	case model.Prediction: // the predictions, not the reflections
		if sl.Format == model.FormatNumber {
			return BreakdownScale
		}
		return BreakdownChoice
	}
	return ""
}

// BreakdownSpec selects the questions of a breakdown.
type BreakdownSpec struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	Statement string `json:"statement,omitempty"`
}

// finalAnswers returns each participant's answer of the latest round they
// answered of slide in session i.
func (ix *Index) finalAnswers(i int, slide string) map[string]model.Answer {
	out := map[string]model.Answer{}
	for _, r := range ix.rounds(i, slide) {
		for _, x := range ix.resp[i][slide][r] {
			out[x.ParticipantID] = x.Answer
		}
	}
	return out
}

// SessionIndex returns the position of the session with id, or -1.
func (ix *Index) SessionIndex(id string) int {
	for i, s := range ix.Sessions {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// Breakdown computes the suppressed crosstab of spec in session i.
func (ix *Index) Breakdown(i int, spec BreakdownSpec) (*Breakdown, error) {
	if spec.Source == spec.Target {
		return nil, ErrBreakdownSame
	}
	src, sn := ix.Pres.SlideByID(spec.Source)
	if src == nil || !BreakdownSource(src) {
		return nil, ErrBreakdownSource
	}
	tgt, tn := ix.Pres.SlideByID(spec.Target)
	if tgt == nil || BreakdownTarget(tgt) == "" {
		return nil, ErrBreakdownTarget
	}
	if i < 0 || i >= len(ix.Sessions) {
		return nil, ErrUnknownRef
	}
	b := &Breakdown{SessionID: ix.Sessions[i].ID, SessionLabel: ix.SessionLabel(i), MinGroup: ix.MinGroup, Kind: BreakdownTarget(tgt),
		Source: BreakdownQuestion{SlideID: src.ID, Number: sn + 1, Title: src.Title, Type: src.Type},
		Target: BreakdownQuestion{SlideID: tgt.ID, Number: tn + 1, Title: tgt.Title, Type: tgt.Type}}
	var val valuer
	if b.Kind == BreakdownChoice {
		val = choiceValuer(tgt)
	} else {
		var err error
		if val, err = scaleValuer(tgt, spec.Statement); err != nil {
			return nil, err
		}
		if tgt.Type == model.Scale {
			b.Statement, b.StatementLabel = val.statement, val.statementLabel
		}
	}
	b.Columns = val.columns

	srcAns := ix.finalAnswers(i, src.ID)
	tgtAns := ix.finalAnswers(i, tgt.ID)
	// Group the target answers by source answer.
	acc := map[string]*rowAcc{}
	order := make([]string, 0, len(src.Options)+1)
	labels := map[string]string{}
	for _, o := range src.Options {
		order = append(order, o.ID)
		labels[o.ID] = o.Label
	}
	order = append(order, RowNoAnswer)
	for pid, a := range tgtAns {
		cols, v, ok := val.read(a)
		if !ok {
			continue
		}
		key := RowNoAnswer
		if s, ok := srcAns[pid]; ok && len(s.Choices) == 1 && labels[s.Choices[0]] != "" {
			key = s.Choices[0]
		}
		ra := acc[key]
		if ra == nil {
			ra = &rowAcc{counts: make([]int, len(val.columns))}
			acc[key] = ra
		}
		ra.add(cols, v)
		if key == RowNoAnswer {
			b.TargetOnly++
		}
	}
	for pid := range srcAns {
		if _, ok := tgtAns[pid]; !ok {
			b.SourceOnly++
		}
	}

	total := &rowAcc{counts: make([]int, len(val.columns))}
	var rows []*rowAcc
	for _, key := range order {
		ra := acc[key]
		if ra == nil || ra.n == 0 {
			continue
		}
		ra.key, ra.kind, ra.label = key, RowGroup, labels[key]
		if key == RowNoAnswer {
			ra.kind, ra.label = RowNoAnswer, ""
		}
		rows = append(rows, ra)
		total.merge(ra)
	}
	k := ix.MinGroup
	if total.n < k {
		b.Suppressed = total.n > 0
		b.Total = BreakdownRow{Key: RowTotal, Kind: RowTotal, N: total.n}
		b.Rows = []BreakdownRow{}
		return b, nil
	}
	visible, merged := suppress(rows, k)
	colTotals := total.counts
	for _, ra := range visible {
		b.Rows = append(b.Rows, ra.row(ra.key, ra.label, ra.kind, nil, val, colTotals))
	}
	if merged != nil {
		var names []string
		for _, ra := range merged.parts {
			if ra.kind == RowNoAnswer {
				names = append(names, "")
			} else {
				names = append(names, ra.label)
			}
		}
		b.Rows = append(b.Rows, merged.row(RowOther, "", RowOther, names, val, colTotals))
	}
	b.Total = total.row(RowTotal, "", RowTotal, nil, val, colTotals)
	return b, nil
}

// suppress splits rows into visible ones (in their order) and the merged
// "Other" row (nil when nothing is merged), following the rule in the
// package comment.
func suppress(rows []*rowAcc, k int) ([]*rowAcc, *rowAcc) {
	small := map[*rowAcc]bool{}
	sum := 0
	for _, ra := range rows {
		if ra.n < k {
			small[ra] = true
			sum += ra.n
		}
	}
	if len(small) == 0 {
		return rows, nil
	}
	// Grow the merged row with the smallest visible rows until it is
	// large enough (ties: the later row first, so the order of options
	// decides deterministically).
	for sum < k {
		var pick *rowAcc
		for _, ra := range rows {
			if !small[ra] && (pick == nil || ra.n <= pick.n) {
				pick = ra
			}
		}
		if pick == nil {
			break
		}
		small[pick] = true
		sum += pick.n
	}
	var visible []*rowAcc
	other := &rowAcc{counts: make([]int, len(rows[0].counts))}
	for _, ra := range rows {
		if small[ra] {
			other.merge(ra)
			other.parts = append(other.parts, ra)
		} else {
			visible = append(visible, ra)
		}
	}
	return visible, other
}

// rowAcc accumulates one row.
type rowAcc struct {
	key, label, kind string
	n                int
	counts           []int
	values           []float64
	parts            []*rowAcc
}

func (ra *rowAcc) add(cols []int, v float64) {
	ra.n++
	for _, c := range cols {
		ra.counts[c]++
	}
	if !math.IsNaN(v) {
		ra.values = append(ra.values, v)
	}
}

func (ra *rowAcc) merge(o *rowAcc) {
	ra.n += o.n
	for i, c := range o.counts {
		ra.counts[i] += c
	}
	ra.values = append(ra.values, o.values...)
}

func (ra *rowAcc) row(key, label, kind string, merged []string, val valuer, colTotals []int) BreakdownRow {
	r := BreakdownRow{Key: key, Label: label, Kind: kind, N: ra.n, Counts: append([]int{}, ra.counts...), Merged: merged,
		RowPct: make([]float64, len(ra.counts)), ColPct: make([]float64, len(ra.counts))}
	for i, c := range ra.counts {
		r.RowPct[i] = pct(c, ra.n)
		if colTotals != nil {
			r.ColPct[i] = pct(c, colTotals[i])
		}
	}
	if val.kind == BreakdownScale && len(ra.values) > 0 {
		mean, med := meanMedian(ra.values)
		r.Mean, r.Median = &mean, &med
		if val.nps {
			prom, det := 0, 0
			for _, v := range ra.values {
				switch {
				case v >= 9:
					prom++
				case v <= 6:
					det++
				}
			}
			s := round1(100 * float64(prom-det) / float64(len(ra.values)))
			r.NPS = &s
		}
	}
	return r
}

func meanMedian(vs []float64) (float64, float64) {
	s := append([]float64(nil), vs...)
	sort.Float64s(s)
	sum := 0.0
	for _, v := range s {
		sum += v
	}
	mid := len(s) / 2
	med := s[mid]
	if len(s)%2 == 0 {
		med = (s[mid-1] + s[mid]) / 2
	}
	return math.Round(sum/float64(len(s))*100) / 100, math.Round(med*100) / 100
}

// valuer reads a target answer: the columns it counts in and, for scale
// targets, its value (NaN for choices).
type valuer struct {
	kind                      string
	columns                   []BreakdownColumn
	nps                       bool
	statement, statementLabel string
	read                      func(model.Answer) ([]int, float64, bool)
}

func choiceValuer(sl *model.Slide) valuer {
	idx := map[string]int{}
	correct := map[string]bool{}
	for _, c := range sl.Correct {
		correct[c] = true
	}
	v := valuer{kind: BreakdownChoice}
	for i, o := range sl.Options {
		idx[o.ID] = i
		v.columns = append(v.columns, BreakdownColumn{ID: o.ID, Label: o.Label, Correct: (sl.Type == model.Quiz || sl.Type == model.Prediction) && correct[o.ID]})
	}
	v.read = func(a model.Answer) ([]int, float64, bool) {
		var cols []int
		seen := map[int]bool{}
		for _, c := range a.Choices {
			if j, ok := idx[c]; ok && !seen[j] {
				seen[j] = true
				cols = append(cols, j)
			}
		}
		return cols, math.NaN(), len(cols) > 0
	}
	return v
}

func scaleValuer(sl *model.Slide, statement string) (valuer, error) {
	v := valuer{kind: BreakdownScale}
	var lo, step float64
	n := 0
	switch sl.Type {
	case model.Scale:
		if len(sl.Options) == 0 {
			return v, ErrBreakdownTarget
		}
		st := sl.Options[0]
		if statement != "" {
			found := false
			for _, o := range sl.Options {
				if o.ID == statement {
					st, found = o, true
				}
			}
			if !found {
				return v, ErrBreakdownTarget
			}
		}
		v.statement, v.statementLabel = st.ID, st.Label
		lo, step, n = float64(sl.ScaleMin), 1, sl.ScaleMax-sl.ScaleMin+1
		v.read = func(a model.Answer) ([]int, float64, bool) {
			x, ok := a.Scores[st.ID]
			if !ok || x < sl.ScaleMin || x > sl.ScaleMax {
				return nil, 0, false
			}
			return []int{x - sl.ScaleMin}, float64(x), true
		}
	case model.NPS:
		v.nps = true
		lo, step, n = 0, 1, model.NPSMax+1
	default: // number, slider
		lo, step = sl.MinValue, sl.Step
		if step <= 0 {
			step = 1
		}
		n = int(math.Floor((sl.MaxValue-sl.MinValue)/step+1e-9)) + 1
		if n > MaxBreakdownBins || n < 1 {
			n = MaxBreakdownBins - 1
			step = (sl.MaxValue - sl.MinValue) / float64(n)
			if step <= 0 {
				step, n = 1, 1
			}
		}
	}
	hi := lo + step*float64(n)
	binned := sl.Type == model.Number || sl.Type == model.Slider
	if binned && sl.MaxValue > sl.MinValue {
		hi = sl.MaxValue
	}
	for j := 0; j < n; j++ {
		a := lo + step*float64(j)
		c := BreakdownColumn{ID: strconv.Itoa(j), Label: numLabel(a)}
		if binned && !isStepBins(sl, n) {
			c.Label = numLabel(a) + "–" + numLabel(math.Min(a+step, hi))
		}
		v.columns = append(v.columns, c)
	}
	if v.read == nil {
		v.read = func(a model.Answer) ([]int, float64, bool) {
			if a.Number == nil || math.IsNaN(*a.Number) || math.IsInf(*a.Number, 0) {
				return nil, 0, false
			}
			x := *a.Number
			j := int(math.Floor((x - lo) / step))
			if !binned {
				j = int(math.Round(x - lo))
			}
			if j >= n && x <= hi+1e-9 {
				j = n - 1 // the upper edge belongs to the last bin
			}
			if j < 0 || j >= n {
				return nil, 0, false
			}
			return []int{j}, x, true
		}
	}
	return v, nil
}

// isStepBins reports whether a number or slider target has one column per
// step (small ranges) rather than equal-width bins.
func isStepBins(sl *model.Slide, n int) bool {
	step := sl.Step
	if step <= 0 {
		step = 1
	}
	return int(math.Floor((sl.MaxValue-sl.MinValue)/step+1e-9))+1 == n
}

func numLabel(f float64) string {
	return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64)
}

// BreakdownOptions lists the questions that can be a source or target.
type BreakdownOptions struct {
	Sources []BreakdownQuestion `json:"sources"`
	Targets []BreakdownTargetQ  `json:"targets"`
}

// BreakdownTargetQ is a possible target with its kind and, for scales, its
// statements.
type BreakdownTargetQ struct {
	BreakdownQuestion
	Kind       string            `json:"kind"`
	Statements []BreakdownColumn `json:"statements,omitempty"`
}

// BreakdownChoices lists the sources and targets of p.
func BreakdownChoices(p *model.Presentation) BreakdownOptions {
	out := BreakdownOptions{Sources: []BreakdownQuestion{}, Targets: []BreakdownTargetQ{}}
	for i := range p.Slides {
		sl := &p.Slides[i]
		q := BreakdownQuestion{SlideID: sl.ID, Number: i + 1, Title: sl.Title, Type: sl.Type}
		if BreakdownSource(sl) {
			out.Sources = append(out.Sources, q)
		}
		if k := BreakdownTarget(sl); k != "" {
			t := BreakdownTargetQ{BreakdownQuestion: q, Kind: k}
			if sl.Type == model.Scale {
				for _, o := range sl.Options {
					t.Statements = append(t.Statements, BreakdownColumn{ID: o.ID, Label: o.Label})
				}
			}
			out.Targets = append(out.Targets, t)
		}
	}
	return out
}
