package export

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// pseudonym maps a participant id to a short stable label so exports never
// contain the raw participant token identifier.
func pseudonym(presID, pid string) string {
	sum := sha256.Sum256([]byte(presID + "/" + pid))
	return "P-" + hex.EncodeToString(sum[:4])
}

func ts(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }

func f1(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func labels(opts []model.Option) map[string]string {
	m := make(map[string]string, len(opts))
	for _, o := range opts {
		m[o.ID] = o.Label
		if o.Label == "" {
			m[o.ID] = o.Alt // image choice options may have only alt text
		}
	}
	return m
}

func describe(sl *model.Slide, a model.Answer) string {
	return describeAnswer(sl, a) + confidenceSuffix(sl, a)
}

func describeAnswer(sl *model.Slide, a model.Answer) string {
	if s, ok := describeExercise(sl, a); ok {
		return s
	}
	if s, ok := describePuzzle(sl, a); ok {
		return s
	}
	if s, ok := describeQuestion(sl, a); ok {
		return s
	}
	lb := labels(sl.Options)
	switch sl.Type {
	case model.MultipleChoice, model.Quiz, model.ImageChoice, model.YesNo:
		out := make([]string, len(a.Choices))
		for i, c := range a.Choices {
			out[i] = lb[c]
		}
		return strings.Join(out, "; ")
	case model.Ranking:
		out := make([]string, len(a.Order))
		for i, c := range a.Order {
			out[i] = fmt.Sprintf("%d. %s", i+1, lb[c])
		}
		return strings.Join(out, "; ")
	case model.Scale:
		var out []string
		for _, o := range sl.Options {
			if v, ok := a.Scores[o.ID]; ok {
				out = append(out, fmt.Sprintf("%s: %d", o.Label, v))
			}
		}
		return strings.Join(out, "; ")
	case model.Points, model.Number, model.Matrix, model.Pin, model.Form, model.Slider:
		return describeInteractive(sl, a)
	}
	return ""
}

// Build turns a presentation and its stored results into sheets. current
// holds the aggregated results of the current round per slide; only
// responses of the given rounds are exported (older rounds are kept in the
// database for history).
func Build(p *model.Presentation, res *store.Results, rounds map[string]int, current map[string]*live.Results) []Sheet {
	summary := Sheet{Name: "Summary", Rows: [][]string{{"#", "Type", "Question", "Item", "Count", "Average / Score", "Percent"}}}
	responses := Sheet{Name: "Responses", Rows: [][]string{{"#", "Question", "Round", "Participant", "Answer", "Score", "Time (UTC)"}}}
	texts := Sheet{Name: "Text answers", Rows: [][]string{{"#", "Question", "Round", "Participant", "Answer", "Status", "Time (UTC)"}}}
	qa := Sheet{Name: "Q&A", Rows: [][]string{{"Question", "Votes", "Status", "Name", "Time (UTC)"}}}

	idx := map[string]int{}
	for i, sl := range p.Slides {
		idx[sl.ID] = i
		n := strconv.Itoa(i + 1)
		r := current[sl.ID]
		if r == nil {
			continue
		}
		t := string(sl.Type)
		if rows, ok := summaryPuzzle(n, &sl, r); ok {
			summary.Rows = append(summary.Rows, rows...)
			continue
		}
		if rows, ok := summaryExercise(n, &sl, r); ok {
			summary.Rows = append(summary.Rows, rows...)
			continue
		}
		if rows, ok := summaryQuestion(n, &sl, r); ok {
			summary.Rows = append(append(summary.Rows, rows...), quizInfoRows(n, &sl)...)
			continue
		}
		if rows, ok := summaryInteractive(n, &sl, r); ok {
			summary.Rows = append(summary.Rows, rows...)
			continue
		}
		switch {
		case len(r.Options) > 0:
			for _, o := range r.Options {
				item := o.Label
				if o.Correct {
					item += " ✓"
				}
				summary.Rows = append(summary.Rows, []string{n, t, sl.Title, item, strconv.Itoa(o.Count), "", f1(o.Percent)})
			}
		case len(r.Statements) > 0:
			for _, st := range r.Statements {
				summary.Rows = append(summary.Rows, []string{n, t, sl.Title, st.Label, strconv.Itoa(st.Count), f1(st.Average), ""})
			}
		case len(r.Ranking) > 0:
			for _, rk := range r.Ranking {
				summary.Rows = append(summary.Rows, []string{n, t, sl.Title, rk.Label, strconv.Itoa(rk.Count), f1(rk.Score), ""})
			}
		case len(r.Words) > 0:
			for _, w := range r.Words {
				summary.Rows = append(summary.Rows, []string{n, t, sl.Title, w.Text, strconv.Itoa(w.Count), "", ""})
			}
		case len(r.Leaderboard) > 0:
			for _, le := range r.Leaderboard {
				summary.Rows = append(summary.Rows, []string{n, t, sl.Title, le.Nickname, strconv.Itoa(le.Rank), strconv.Itoa(le.Score), ""})
			}
		default:
			summary.Rows = append(summary.Rows, []string{n, t, sl.Title, "", strconv.Itoa(r.Respondents), "", ""})
		}
		summary.Rows = append(summary.Rows, confidenceRows(n, &sl, r)...)
		summary.Rows = append(summary.Rows, quizInfoRows(n, &sl)...)
	}

	if res != nil {
		rs := append([]store.Response(nil), res.Responses...)
		sort.SliceStable(rs, func(i, j int) bool { return idx[rs[i].SlideID] < idx[rs[j].SlideID] })
		for _, r := range rs {
			sl, i := p.SlideByID(r.SlideID)
			if sl == nil || r.Round != rounds[r.SlideID] {
				continue
			}
			responses.Rows = append(responses.Rows, []string{strconv.Itoa(i + 1), sl.Title, strconv.Itoa(r.Round),
				pseudonym(p.ID, r.ParticipantID), describe(sl, r.Answer), strconv.Itoa(r.Score), ts(r.CreatedAt)})
		}
		es := append([]store.Entry(nil), res.Entries...)
		sort.SliceStable(es, func(i, j int) bool { return idx[es[i].SlideID] < idx[es[j].SlideID] })
		for _, e := range es {
			sl, i := p.SlideByID(e.SlideID)
			if sl == nil || e.Round != rounds[e.SlideID] {
				continue
			}
			texts.Rows = append(texts.Rows, []string{strconv.Itoa(i + 1), sl.Title, strconv.Itoa(e.Round),
				pseudonym(p.ID, e.ParticipantID), entryText(sl, e), e.Status, ts(e.CreatedAt)})
		}
		votes := map[string]int{}
		for _, v := range res.Votes {
			votes[v.QuestionID]++
		}
		qs := append([]store.Question(nil), res.Questions...)
		sort.SliceStable(qs, func(i, j int) bool { return votes[qs[i].ID] > votes[qs[j].ID] })
		for _, q := range qs {
			qa.Rows = append(qa.Rows, []string{q.Body, strconv.Itoa(votes[q.ID]), q.Status, q.Nickname, ts(q.CreatedAt)})
		}
	}
	sheets := append([]Sheet{summary, responses, texts, qa}, formSheets(p, res, rounds)...)
	sheets = append(sheets, gradingSheet(p, res, rounds)...)
	return append(sheets, chartSheets(p)...)
}
