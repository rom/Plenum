// Package analytics compares the results of a presentation over time:
// between rounds and sessions (runs) of the same presentation, as trends
// across sessions and between cohorts of sessions.
//
// Everything here is computed from stored answers on request; nothing is
// cached. Output never contains participant identifiers, and breakdowns
// of small groups are suppressed (see MinGroup).
package analytics

import (
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/spread"
	"github.com/rom/plenum/internal/store"
)

// DefaultMinGroup is the default small-group threshold.
const DefaultMinGroup = 5

// TopWords is how many word-cloud words are reported per group.
const TopWords = 10

// MaxLabel bounds session and cohort labels (runes).
const MaxLabel = 80

// ErrUnknownRef is returned for a comparison reference that does not name
// a session, round or cohort of the presentation.
var ErrUnknownRef = errors.New("analytics: unknown reference")

// Index holds the stored answers of a presentation split by session and
// round. Build it once per request with NewIndex.
type Index struct {
	Pres     *model.Presentation
	Sessions []store.RunSession
	MinGroup int
	// resp[i][slide][round] and ent[i][slide][round] for session i.
	resp []map[string]map[int][]store.Response
	ent  []map[string]map[int][]store.Entry
}

// NewIndex assigns every stored answer to its session: the latest session
// that started at or before the answer (the first takes anything older).
// sessions must be ordered by Seq. minGroup < 1 is treated as 1.
func NewIndex(p *model.Presentation, sessions []store.RunSession, res *store.Results, minGroup int) *Index {
	if minGroup < 1 {
		minGroup = 1
	}
	ix := &Index{Pres: p, Sessions: sessions, MinGroup: minGroup,
		resp: make([]map[string]map[int][]store.Response, len(sessions)),
		ent:  make([]map[string]map[int][]store.Entry, len(sessions))}
	for i := range sessions {
		ix.resp[i] = map[string]map[int][]store.Response{}
		ix.ent[i] = map[string]map[int][]store.Entry{}
	}
	if res == nil || len(sessions) == 0 {
		return ix
	}
	for _, r := range res.Responses {
		i := ix.sessionAt(r.CreatedAt)
		m := ix.resp[i][r.SlideID]
		if m == nil {
			m = map[int][]store.Response{}
			ix.resp[i][r.SlideID] = m
		}
		m[r.Round] = append(m[r.Round], r)
	}
	for _, e := range res.Entries {
		i := ix.sessionAt(e.CreatedAt)
		m := ix.ent[i][e.SlideID]
		if m == nil {
			m = map[int][]store.Entry{}
			ix.ent[i][e.SlideID] = m
		}
		m[e.Round] = append(m[e.Round], e)
	}
	return ix
}

func (ix *Index) sessionAt(ms int64) int {
	for i := len(ix.Sessions) - 1; i > 0; i-- {
		if ix.Sessions[i].StartedAt <= ms {
			return i
		}
	}
	return 0
}

// rounds returns the distinct rounds with answers to a slide in session i,
// ascending.
func (ix *Index) rounds(i int, slide string) []int {
	seen := map[int]bool{}
	for r := range ix.resp[i][slide] {
		seen[r] = true
	}
	for r := range ix.ent[i][slide] {
		seen[r] = true
	}
	out := make([]int, 0, len(seen))
	for r := range seen {
		out = append(out, r)
	}
	sort.Ints(out)
	return out
}

// Group is a set of answers to aggregate: a session (the latest round of
// each question in it), one round of a session, or a cohort (the union of
// its sessions).
type Group struct {
	Ref          string `json:"ref"`
	Kind         string `json:"kind"` // session, round or cohort
	Label        string `json:"label"`
	Sessions     int    `json:"sessions"`
	StartedAt    int64  `json:"started_at,omitempty"`
	Participants int    `json:"participants"`
	Suppressed   bool   `json:"suppressed,omitempty"`

	resp map[string][]store.Response
	ent  map[string][]store.Entry
}

func newGroup(ref, kind, label string) *Group {
	return &Group{Ref: ref, Kind: kind, Label: label, resp: map[string][]store.Response{}, ent: map[string][]store.Entry{}}
}

// add takes the answers of session i: round k (1-based) of every slide, or
// the latest round when k == 0.
func (g *Group) add(ix *Index, i, k int) {
	for _, sl := range ix.Pres.Slides {
		rs := ix.rounds(i, sl.ID)
		var r int
		switch {
		case len(rs) == 0:
			continue
		case k == 0:
			r = rs[len(rs)-1]
		case k <= len(rs):
			r = rs[k-1]
		default:
			continue
		}
		g.resp[sl.ID] = append(g.resp[sl.ID], ix.resp[i][sl.ID][r]...)
		g.ent[sl.ID] = append(g.ent[sl.ID], ix.ent[i][sl.ID][r]...)
	}
	g.Sessions++
	if g.StartedAt == 0 || ix.Sessions[i].StartedAt < g.StartedAt {
		g.StartedAt = ix.Sessions[i].StartedAt
	}
}

func (g *Group) finish(ix *Index) *Group {
	pids := map[string]bool{}
	for _, rs := range g.resp {
		for _, r := range rs {
			pids[r.ParticipantID] = true
		}
	}
	for _, es := range g.ent {
		for _, e := range es {
			pids[e.ParticipantID] = true
		}
	}
	g.Participants = len(pids)
	g.Suppressed = g.Participants < ix.MinGroup
	return g
}

// SessionLabel is the display label of session i: its label, or "#seq".
func (ix *Index) SessionLabel(i int) string {
	s := ix.Sessions[i]
	if s.Label != "" {
		return s.Label
	}
	return "#" + strconv.Itoa(s.Seq)
}

// Session returns the group of session i (latest round per question).
func (ix *Index) Session(i int) *Group {
	g := newGroup("session:"+ix.Sessions[i].ID, "session", ix.SessionLabel(i))
	g.add(ix, i, 0)
	return g.finish(ix)
}

// Round returns round k (1-based) of every question in session i.
func (ix *Index) Round(i, k int) *Group {
	g := newGroup("round:"+ix.Sessions[i].ID+":"+strconv.Itoa(k), "round", ix.SessionLabel(i)+" · R"+strconv.Itoa(k))
	g.add(ix, i, k)
	return g.finish(ix)
}

// Cohort returns the union of the sessions tagged with label.
func (ix *Index) Cohort(label string) *Group {
	g := newGroup("cohort:"+label, "cohort", label)
	for i, s := range ix.Sessions {
		if s.Cohort == label {
			g.add(ix, i, 0)
		}
	}
	return g.finish(ix)
}

// SessionSummary describes one session for listings.
type SessionSummary struct {
	store.RunSession
	Open         bool `json:"open"`
	Participants int  `json:"participants"`
	Rounds       int  `json:"rounds"`
	Suppressed   bool `json:"suppressed,omitempty"`
}

// Summaries lists the sessions with their participant and round counts.
// Participants are the distinct participants who answered at least once
// in any round of the session.
func (ix *Index) Summaries() []SessionSummary {
	out := make([]SessionSummary, len(ix.Sessions))
	for i, s := range ix.Sessions {
		pids := map[string]bool{}
		rounds := 0
		for slide, m := range ix.resp[i] {
			for _, rs := range m {
				for _, r := range rs {
					pids[r.ParticipantID] = true
				}
			}
			rounds = max(rounds, len(ix.rounds(i, slide)))
		}
		for slide, m := range ix.ent[i] {
			for _, es := range m {
				for _, e := range es {
					pids[e.ParticipantID] = true
				}
			}
			rounds = max(rounds, len(ix.rounds(i, slide)))
		}
		out[i] = SessionSummary{RunSession: s, Open: s.EndedAt == 0 && !s.Closed, Participants: len(pids), Rounds: rounds,
			Suppressed: len(pids) < ix.MinGroup}
	}
	return out
}

// CohortSummary describes one cohort.
type CohortSummary struct {
	Label        string `json:"label"`
	Sessions     int    `json:"sessions"`
	Participants int    `json:"participants"`
	Suppressed   bool   `json:"suppressed,omitempty"`
}

// Cohorts lists the cohort labels in use, in order of their first session.
func (ix *Index) Cohorts() []CohortSummary {
	var out []CohortSummary
	seen := map[string]bool{}
	for _, s := range ix.Sessions {
		if s.Cohort == "" || seen[s.Cohort] {
			continue
		}
		seen[s.Cohort] = true
		g := ix.Cohort(s.Cohort)
		out = append(out, CohortSummary{Label: s.Cohort, Sessions: g.Sessions, Participants: g.Participants, Suppressed: g.Suppressed})
	}
	return out
}

// Resolve parses a reference: "session:<id>", "round:<id>:<k>" or
// "cohort:<label>".
func (ix *Index) Resolve(ref string) (*Group, error) {
	kind, rest, _ := strings.Cut(ref, ":")
	find := func(id string) int {
		for i, s := range ix.Sessions {
			if s.ID == id {
				return i
			}
		}
		return -1
	}
	switch kind {
	case "session":
		if i := find(rest); i >= 0 {
			return ix.Session(i), nil
		}
	case "round":
		id, ks, _ := strings.Cut(rest, ":")
		k, err := strconv.Atoi(ks)
		if i := find(id); i >= 0 && err == nil && k >= 1 && k <= 1000 {
			return ix.Round(i, k), nil
		}
	case "cohort":
		if rest != "" {
			for _, s := range ix.Sessions {
				if s.Cohort == rest {
					return ix.Cohort(rest), nil
				}
			}
		}
	}
	return nil, ErrUnknownRef
}

// Item is one option, word or ranked item of a question.
type Item struct {
	ID      string  `json:"id,omitempty"`
	Label   string  `json:"label"`
	Count   int     `json:"count"`
	Value   float64 `json:"value"` // share in %, mean points or Borda score
	Correct bool    `json:"correct,omitempty"`
}

// Stat is one scale statement: mean and the distribution of values
// (Distribution[0] counts Min).
type Stat struct {
	ID           string  `json:"id"`
	Label        string  `json:"label"`
	Count        int     `json:"count"`
	Mean         float64 `json:"mean"`
	Min          int     `json:"min"`
	Distribution []int   `json:"distribution"`
}

// Quiz is the correctness of a quiz question.
type Quiz struct {
	Correct      int     `json:"correct"`
	CorrectShare float64 `json:"correct_share"`
	MeanScore    float64 `json:"mean_score"`
	// Kind is the quiz variant ("" for choice); Partial counts answers
	// with some but not full credit.
	Kind    string `json:"kind,omitempty"`
	Partial int    `json:"partial,omitempty"`
}

// NPSStat summarises a Net Promoter Score question (shares in percent).
type NPSStat struct {
	Count      int     `json:"count"`
	Score      float64 `json:"score"`
	Mean       float64 `json:"mean"`
	Promoters  float64 `json:"promoters"`
	Passives   float64 `json:"passives"`
	Detractors float64 `json:"detractors"`
}

// NumberStat summarises a number question.
type NumberStat struct {
	Count int     `json:"count"`
	Mean  float64 `json:"mean"`
}

// Question is the aggregate of one question in one group. When Suppressed,
// only Respondents and Participation are set.
type Question struct {
	SlideID       string          `json:"slide_id"`
	Number        int             `json:"number"`
	Title         string          `json:"title"`
	Type          model.SlideType `json:"type"`
	Respondents   int             `json:"respondents"`
	Participation float64         `json:"participation"`
	Suppressed    bool            `json:"suppressed,omitempty"`
	Options       []Item          `json:"options,omitempty"`
	Statements    []Stat          `json:"statements,omitempty"`
	Ranking       []Item          `json:"ranking,omitempty"`
	Points        []Item          `json:"points,omitempty"`
	Words         []Item          `json:"words,omitempty"`
	Quiz          *Quiz           `json:"quiz,omitempty"`
	Num           *NumberStat     `json:"number_stat,omitempty"`
	// NPS (net promoter score questions), Sorted (categorise: how often an
	// item went into a category, "item:category"; pin quiz: the pins in
	// each correct area, "area:N") and Blanks (fill in the blanks: the top
	// answers per blank, "blank:word").
	NPS    *NPSStat `json:"nps,omitempty"`
	Sorted []Item   `json:"sorted,omitempty"`
	Blanks []Item   `json:"blanks,omitempty"`
	// Exercise holds the figures of the exercise types, positioning and
	// the confidence rating, keyed as in Values (see exercises.go).
	Exercise []Item `json:"exercise,omitempty"`
	// Spread is how the answers are spread out (see internal/spread);
	// nil when the question is suppressed.
	Spread *spread.Result `json:"spread,omitempty"`

	words map[string]int // all visible word counts (for comparisons)
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

func pct(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return round1(100 * float64(n) / float64(d))
}

// Analyzable reports whether a slide type has answers to analyse.
func Analyzable(t model.SlideType) bool { return t.Interactive() }

// Aggregate computes every analysable question of the presentation for g.
func (ix *Index) Aggregate(g *Group) []Question {
	var out []Question
	for n, sl := range ix.Pres.Slides {
		if !Analyzable(sl.Type) {
			continue
		}
		out = append(out, aggregate(&ix.Pres.Slides[n], n+1, g.resp[sl.ID], g.ent[sl.ID], g.Participants, ix.MinGroup))
	}
	return out
}

func aggregate(sl *model.Slide, number int, resp []store.Response, ent []store.Entry, participants, minGroup int) Question {
	q := Question{SlideID: sl.ID, Number: number, Title: sl.Title, Type: sl.Type}
	pids := map[string]bool{}
	for _, r := range resp {
		pids[r.ParticipantID] = true
	}
	for _, e := range ent {
		pids[e.ParticipantID] = true
	}
	q.Respondents = len(pids)
	q.Participation = pct(q.Respondents, participants)
	if q.Respondents < minGroup || participants < minGroup {
		q.Suppressed = q.Respondents > 0
		return q
	}
	switch sl.Type {
	case model.MultipleChoice, model.Quiz, model.YesNo, model.ImageChoice:
		if sl.Type == model.Quiz && sl.QuizKind != model.QuizChoice && sl.QuizKind != model.QuizTrueFalse {
			aggregateQuiz(&q, sl, resp)
			break
		}
		counts := map[string]int{}
		for _, r := range resp {
			for _, c := range r.Answer.Choices {
				counts[c]++
			}
		}
		correct := map[string]bool{}
		for _, c := range sl.Correct {
			correct[c] = true
		}
		for _, o := range sl.Options {
			q.Options = append(q.Options, Item{ID: o.ID, Label: o.Label, Count: counts[o.ID], Value: pct(counts[o.ID], len(resp)), Correct: sl.Type == model.Quiz && correct[o.ID]})
		}
		if sl.Type == model.Quiz {
			aggregateQuiz(&q, sl, resp)
		}
	case model.Scale:
		span := sl.ScaleMax - sl.ScaleMin + 1
		if span < 1 {
			span = 1
		}
		for _, o := range sl.Options {
			st := Stat{ID: o.ID, Label: o.Label, Min: sl.ScaleMin, Distribution: make([]int, span)}
			sum := 0
			for _, r := range resp {
				v, ok := r.Answer.Scores[o.ID]
				if !ok || v < sl.ScaleMin || v > sl.ScaleMax {
					continue
				}
				st.Count++
				sum += v
				st.Distribution[v-sl.ScaleMin]++
			}
			if st.Count > 0 {
				st.Mean = round1(float64(sum) / float64(st.Count))
			}
			q.Statements = append(q.Statements, st)
		}
	case model.Ranking:
		n := len(sl.Options)
		points := map[string]float64{}
		for _, r := range resp {
			for i, id := range r.Answer.Order {
				points[id] += float64(n - i)
			}
		}
		for _, o := range sl.Options {
			it := Item{ID: o.ID, Label: o.Label}
			if len(resp) > 0 {
				it.Value = round1(points[o.ID] / float64(len(resp)))
			}
			q.Ranking = append(q.Ranking, it)
		}
	case model.Points:
		total := map[string]int{}
		for _, r := range resp {
			for id, v := range r.Answer.Points {
				total[id] += v
			}
		}
		for _, o := range sl.Options {
			it := Item{ID: o.ID, Label: o.Label, Count: total[o.ID]}
			if len(resp) > 0 {
				it.Value = round1(float64(total[o.ID]) / float64(len(resp)))
			}
			q.Points = append(q.Points, it)
		}
	case model.NPS, model.Categorize, model.FillBlanks:
		aggregateQuestion(&q, sl, resp)
	case model.Crossword, model.Bingo, model.WordSearch, model.Jigsaw, model.Sudoku, model.Nonogram:
		aggregatePuzzle(&q, sl, resp)
	case model.Number, model.Slider:
		ns := &NumberStat{}
		sum := 0.0
		for _, r := range resp {
			if r.Answer.Number != nil && !math.IsNaN(*r.Answer.Number) && !math.IsInf(*r.Answer.Number, 0) {
				ns.Count++
				sum += *r.Answer.Number
			}
		}
		if ns.Count > 0 {
			ns.Mean = math.Round(sum/float64(ns.Count)*100) / 100
		}
		q.Num = ns
	case model.WordCloud:
		q.words = map[string]int{}
		total := 0
		for _, e := range ent {
			if e.Status != store.StatusVisible {
				continue
			}
			q.words[e.Body]++
			total++
		}
		for w, c := range q.words {
			q.Words = append(q.Words, Item{Label: w, Count: c, Value: pct(c, total)})
		}
		sort.Slice(q.Words, func(i, j int) bool {
			if q.Words[i].Count != q.Words[j].Count {
				return q.Words[i].Count > q.Words[j].Count
			}
			return q.Words[i].Label < q.Words[j].Label
		})
		if len(q.Words) > TopWords {
			q.Words = q.Words[:TopWords]
		}
	}
	aggregateExercise(&q, sl, resp, ent)
	if spread.Supported(sl) {
		answers := make([]model.Answer, len(resp))
		for i := range resp {
			answers[i] = resp[i].Answer
		}
		q.Spread = spread.Compute(sl, answers, minGroup)
	}
	return q
}
