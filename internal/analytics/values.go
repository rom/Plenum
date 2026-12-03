package analytics

import (
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/model"
)

// Metric names of a Value.
const (
	MetricRespondents   = "respondents"
	MetricParticipation = "participation" // % of the group's participants
	MetricShare         = "share"         // % of respondents choosing an option
	MetricMean          = "mean"          // scale statement, points or number mean
	MetricScore         = "score"         // ranking Borda score, quiz mean score
	MetricCorrect       = "correct"       // quiz: % answering correctly
	MetricCount         = "count"         // scale distribution, word counts
)

// Value is one named figure of a question in a group. Value is nil when it
// is suppressed (small group) or has no data.
type Value struct {
	Key    string   `json:"key"`
	Item   string   `json:"item"`
	Metric string   `json:"metric"`
	Value  *float64 `json:"value"`
}

func fp(v float64) *float64 { return &v }

// Values flattens a question into named figures. The keys are derived
// from the slide definition, so a suppressed question yields the same keys
// (with nil values, words excepted) as an unsuppressed one.
func Values(sl *model.Slide, q *Question) []Value {
	out := []Value{
		{Key: MetricRespondents, Metric: MetricRespondents, Value: fp(float64(q.Respondents))},
		{Key: MetricParticipation, Metric: MetricParticipation, Value: fp(q.Participation)},
	}
	open := !q.Suppressed && q.Respondents > 0
	get := func(list []Item, id string) *float64 {
		if !open {
			return nil
		}
		for _, it := range list {
			if it.ID == id {
				return fp(it.Value)
			}
		}
		return nil
	}
	switch sl.Type {
	case model.MultipleChoice, model.Quiz, model.YesNo, model.ImageChoice:
		if sl.Type != model.Quiz || sl.QuizKind == model.QuizChoice || sl.QuizKind == model.QuizTrueFalse {
			for _, o := range sl.Options {
				out = append(out, Value{Key: "share:" + o.ID, Item: o.Label, Metric: MetricShare, Value: get(q.Options, o.ID)})
			}
		}
		if sl.Type == model.Quiz {
			c, s := Value{Key: MetricCorrect, Metric: MetricCorrect}, Value{Key: MetricScore, Metric: MetricScore}
			if open && q.Quiz != nil {
				c.Value, s.Value = fp(q.Quiz.CorrectShare), fp(q.Quiz.MeanScore)
			}
			out = append(out, c, s)
		}
	case model.Scale:
		for _, o := range sl.Options {
			var st *Stat
			for i := range q.Statements {
				if q.Statements[i].ID == o.ID {
					st = &q.Statements[i]
				}
			}
			v := Value{Key: "mean:" + o.ID, Item: o.Label, Metric: MetricMean}
			if open && st != nil && st.Count > 0 {
				v.Value = fp(st.Mean)
			}
			out = append(out, v)
			for x := sl.ScaleMin; x <= sl.ScaleMax && x-sl.ScaleMin < 100; x++ {
				d := Value{Key: "dist:" + o.ID + ":" + strconv.Itoa(x), Item: o.Label + " = " + strconv.Itoa(x), Metric: MetricCount}
				if open && st != nil && x-st.Min < len(st.Distribution) {
					d.Value = fp(float64(st.Distribution[x-st.Min]))
				}
				out = append(out, d)
			}
		}
	case model.Ranking:
		for _, o := range sl.Options {
			out = append(out, Value{Key: "rank:" + o.ID, Item: o.Label, Metric: MetricScore, Value: get(q.Ranking, o.ID)})
		}
	case model.Points:
		for _, o := range sl.Options {
			out = append(out, Value{Key: "points:" + o.ID, Item: o.Label, Metric: MetricMean, Value: get(q.Points, o.ID)})
		}
	case model.Number, model.Slider:
		v := Value{Key: "number", Metric: MetricMean}
		if open && q.Num != nil && q.Num.Count > 0 {
			v.Value = fp(q.Num.Mean)
		}
		out = append(out, v)
	case model.WordCloud:
		if open {
			for _, w := range q.Words {
				out = append(out, Value{Key: "word:" + w.Label, Item: w.Label, Metric: MetricCount, Value: fp(float64(w.Count))})
			}
		}
	}
	out = append(out, questionValues(sl, q, open)...)
	return append(out, exerciseValues(sl, q, open)...)
}

// Row is one line of a comparison: the figure in A and B and B − A.
type Row struct {
	Key    string   `json:"key"`
	Item   string   `json:"item"`
	Metric string   `json:"metric"`
	A      *float64 `json:"a"`
	B      *float64 `json:"b"`
	Delta  *float64 `json:"delta"`
}

// QuestionComparison puts one question of two groups side by side.
type QuestionComparison struct {
	SlideID string          `json:"slide_id"`
	Number  int             `json:"number"`
	Title   string          `json:"title"`
	Type    model.SlideType `json:"type"`
	A       Question        `json:"a"`
	B       Question        `json:"b"`
	Rows    []Row           `json:"rows"`
}

// Comparison is the result of Compare.
type Comparison struct {
	A         *Group               `json:"a"`
	B         *Group               `json:"b"`
	Questions []QuestionComparison `json:"questions"`
}

// Compare aggregates two groups and lines up their figures.
func (ix *Index) Compare(a, b *Group) *Comparison {
	qa, qb := ix.Aggregate(a), ix.Aggregate(b)
	c := &Comparison{A: a, B: b, Questions: make([]QuestionComparison, 0, len(qa))}
	for i := range qa {
		sl, _ := ix.Pres.SlideByID(qa[i].SlideID)
		c.Questions = append(c.Questions, QuestionComparison{SlideID: sl.ID, Number: qa[i].Number, Title: sl.Title, Type: sl.Type,
			A: qa[i], B: qb[i], Rows: compareRows(sl, &qa[i], &qb[i])})
	}
	return c
}

func compareRows(sl *model.Slide, a, b *Question) []Row {
	va, vb := Values(sl, a), Values(sl, b)
	byKey := map[string]*Value{}
	for i := range vb {
		byKey[vb[i].Key] = &vb[i]
	}
	seen := map[string]bool{}
	var rows []Row
	for _, v := range va {
		r := Row{Key: v.Key, Item: v.Item, Metric: v.Metric, A: v.Value}
		if w := byKey[v.Key]; w != nil {
			r.B = w.Value
		} else if word, ok := wordCount(b, v.Key); ok {
			r.B = word
		}
		seen[v.Key] = true
		rows = append(rows, r)
	}
	for _, v := range vb {
		if seen[v.Key] {
			continue
		}
		r := Row{Key: v.Key, Item: v.Item, Metric: v.Metric, B: v.Value}
		if word, ok := wordCount(a, v.Key); ok {
			r.A = word
		}
		rows = append(rows, r)
	}
	for i := range rows {
		if rows[i].A != nil && rows[i].B != nil {
			rows[i].Delta = fp(round1(*rows[i].B - *rows[i].A))
		}
	}
	return rows
}

// wordCount looks a "word:" key up in all visible words of q (not only its
// top words), so a word that is in one group's top list is compared with
// its real count in the other.
func wordCount(q *Question, key string) (*float64, bool) {
	w, ok := strings.CutPrefix(key, "word:")
	if !ok || q.Suppressed || q.words == nil {
		return nil, false
	}
	return fp(float64(q.words[w])), true
}

// TrendPoint is one group of a trend: its figures for one question.
type TrendPoint struct {
	Group  *Group  `json:"group"`
	Values []Value `json:"values"`
}

// Groups returns all sessions (by "session") or all cohorts (by
// "cohort"), oldest first.
func (ix *Index) Groups(by string) ([]*Group, error) {
	var groups []*Group
	switch by {
	case "session", "":
		for i := range ix.Sessions {
			groups = append(groups, ix.Session(i))
		}
	case "cohort":
		for _, c := range ix.Cohorts() {
			groups = append(groups, ix.Cohort(c.Label))
		}
	default:
		return nil, ErrUnknownRef
	}
	return groups, nil
}

// Trend returns the figures of one question across all sessions (by
// "session") or all cohorts (by "cohort"), oldest first.
func (ix *Index) Trend(slideID, by string) ([]TrendPoint, error) {
	groups, err := ix.Groups(by)
	if err != nil {
		return nil, err
	}
	return ix.trend(slideID, groups)
}

func (ix *Index) trend(slideID string, groups []*Group) ([]TrendPoint, error) {
	sl, n := ix.Pres.SlideByID(slideID)
	if sl == nil || !Analyzable(sl.Type) {
		return nil, ErrUnknownRef
	}
	out := make([]TrendPoint, 0, len(groups))
	for _, g := range groups {
		q := aggregate(sl, n+1, g.resp[sl.ID], g.ent[sl.ID], g.Participants, ix.MinGroup)
		out = append(out, TrendPoint{Group: g, Values: Values(sl, &q)})
	}
	return out, nil
}
