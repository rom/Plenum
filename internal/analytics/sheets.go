package analytics

import (
	"strconv"
	"time"

	"github.com/rom/plenum/internal/export"
)

// MaxTrendColumns bounds the sessions in the trend sheet (the most recent
// ones are kept).
const MaxTrendColumns = 200

func num(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func when(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return ""
}

// Sheets builds the comparison export: the two groups, the side by side
// figures with deltas, the sessions and the trend of every figure across
// sessions. Cell values are made formula-safe by the export writers.
func (ix *Index) Sheets(c *Comparison) []export.Sheet {
	groups := export.Sheet{Name: "Groups", Rows: [][]string{{"Group", "Label", "Kind", "Sessions", "Participants", "Breakdown hidden"}}}
	for i, g := range []*Group{c.A, c.B} {
		groups.Rows = append(groups.Rows, []string{string(rune('A' + i)), g.Label, g.Kind, strconv.Itoa(g.Sessions),
			strconv.Itoa(g.Participants), yes(g.Suppressed)})
	}
	groups.Rows = append(groups.Rows, []string{}, []string{"Minimum group size", strconv.Itoa(ix.MinGroup)})

	cmp := export.Sheet{Name: "Comparison", Rows: [][]string{{"#", "Question", "Type", "Item", "Metric", "A: " + c.A.Label, "B: " + c.B.Label, "Delta (B - A)"}}}
	for _, q := range c.Questions {
		for _, r := range q.Rows {
			cmp.Rows = append(cmp.Rows, []string{strconv.Itoa(q.Number), q.Title, string(q.Type), r.Item, r.Metric, num(r.A), num(r.B), num(r.Delta)})
		}
	}

	sessions := export.Sheet{Name: "Sessions", Rows: [][]string{{"Session", "Label", "Cohort", "Started (UTC)", "Ended (UTC)", "Participants", "Rounds", "Breakdown hidden"}}}
	sums := ix.Summaries()
	for _, s := range sums {
		sessions.Rows = append(sessions.Rows, []string{strconv.Itoa(s.Seq), s.Label, s.Cohort, when(s.StartedAt), when(s.EndedAt),
			strconv.Itoa(s.Participants), strconv.Itoa(s.Rounds), yes(s.Suppressed)})
	}

	first := max(0, len(ix.Sessions)-MaxTrendColumns)
	head := []string{"#", "Question", "Item", "Metric"}
	for i := first; i < len(ix.Sessions); i++ {
		head = append(head, ix.SessionLabel(i))
	}
	trend := export.Sheet{Name: "Trend", Rows: [][]string{head}}
	all, _ := ix.Groups("session")
	all = all[first:]
	for n, sl := range ix.Pres.Slides {
		points, err := ix.trend(sl.ID, all)
		if err != nil {
			continue
		}
		for _, key := range trendKeys(points) {
			row := []string{strconv.Itoa(n + 1), sl.Title, key.Item, key.Metric}
			for _, p := range points {
				row = append(row, num(lookup(p.Values, key.Key)))
			}
			trend.Rows = append(trend.Rows, row)
		}
	}
	return []export.Sheet{groups, cmp, sessions, trend}
}

// trendKeys lists the distinct keys of a trend in first-seen order.
func trendKeys(points []TrendPoint) []Value {
	var keys []Value
	seen := map[string]bool{}
	for _, p := range points {
		for _, v := range p.Values {
			if !seen[v.Key] {
				seen[v.Key] = true
				keys = append(keys, Value{Key: v.Key, Item: v.Item, Metric: v.Metric})
			}
		}
	}
	return keys
}

func lookup(vs []Value, key string) *float64 {
	for _, v := range vs {
		if v.Key == key {
			return v.Value
		}
	}
	return nil
}

// MaxReportSessions and MaxReportRows bound the trend section of the
// Markdown report.
const (
	MaxReportSessions = 8
	MaxReportRows     = 12
)

// ReportTrend builds the trend section of the Markdown report: the most
// recent sessions and, per question, its main figures (distributions and
// words are left out). It returns nil with fewer than two sessions.
func (ix *Index) ReportTrend() *export.TrendSection {
	if len(ix.Sessions) < 2 {
		return nil
	}
	groups, _ := ix.Groups("session")
	first := max(0, len(groups)-MaxReportSessions)
	groups = groups[first:]
	tr := &export.TrendSection{MinGroup: ix.MinGroup}
	for i, g := range groups {
		tr.Sessions = append(tr.Sessions, []string{ix.SessionLabel(first + i),
			time.UnixMilli(ix.Sessions[first+i].StartedAt).UTC().Format("2006-01-02"), strconv.Itoa(g.Participants)})
	}
	for n, sl := range ix.Pres.Slides {
		points, err := ix.trend(sl.ID, groups)
		if err != nil {
			continue
		}
		tb := export.TrendTable{Title: strconv.Itoa(n+1) + ". " + sl.Title}
		for _, key := range trendKeys(points) {
			if key.Metric == MetricCount || len(tb.Rows) >= MaxReportRows {
				continue
			}
			row := []string{key.Item, key.Metric}
			for _, p := range points {
				v := num(lookup(p.Values, key.Key))
				if v == "" {
					v = "–"
				}
				row = append(row, v)
			}
			tb.Rows = append(tb.Rows, row)
		}
		tr.Tables = append(tr.Tables, tb)
	}
	return tr
}
