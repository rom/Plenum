package slides

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Payload is the union of audience submission shapes.
type Payload struct {
	Choices []string          `json:"choices,omitempty"` // multiple_choice, quiz
	Words   []string          `json:"words,omitempty"`   // word_cloud
	Text    string            `json:"text,omitempty"`    // open_ended
	Ratings map[string]int    `json:"ratings,omitempty"` // scales
	Order   []string          `json:"order,omitempty"`   // ranking
	Fields  map[string]string `json:"fields,omitempty"`  // form

	// Set by the server for quizzes.
	Correct bool  `json:"correct,omitempty"`
	Points  int   `json:"points,omitempty"`
	TimeMS  int64 `json:"time_ms,omitempty"`
}

// ErrInvalidPayload wraps all validation failures of audience input.
var ErrInvalidPayload = errors.New("invalid answer")

func invalid(f string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPayload, fmt.Sprintf(f, a...))
}

// CleanText trims, collapses whitespace, strips control characters and
// enforces a rune limit.
func CleanText(s string, max int) string {
	var b strings.Builder
	space := false
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r == utf8.RuneError || (unicode.IsControl(r) && !unicode.IsSpace(r)) || unicode.Is(unicode.Cf, r) && r != '‍' {
			continue
		}
		if unicode.IsSpace(r) {
			if space {
				continue
			}
			space = true
			r = ' '
		} else {
			space = false
		}
		if n >= max {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// ValidatePayload checks a submission against the slide config and returns
// a normalised payload. Quiz correctness is computed by the caller.
func ValidatePayload(typ string, c *Config, raw json.RawMessage, maxText int, filter *Filter) (*Payload, error) {
	var p Payload
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, invalid("malformed")
	}
	out := &Payload{}
	switch typ {
	case TypeMultipleChoice, TypeQuiz:
		if len(p.Choices) == 0 {
			return nil, invalid("choose an option")
		}
		max := 1
		if typ == TypeMultipleChoice && c.Multiple {
			max = c.MaxChoices
			if max == 0 {
				max = len(c.Options)
			}
		}
		if typ == TypeQuiz {
			nc := 0
			for _, o := range c.Options {
				if o.Correct {
					nc++
				}
			}
			if nc > 1 {
				max = nc
			}
		}
		if len(p.Choices) > max {
			return nil, invalid("too many choices")
		}
		valid := map[string]bool{}
		for _, o := range c.Options {
			valid[o.ID] = true
		}
		seen := map[string]bool{}
		for _, ch := range p.Choices {
			if !valid[ch] || seen[ch] {
				return nil, invalid("unknown option")
			}
			seen[ch] = true
			out.Choices = append(out.Choices, ch)
		}
	case TypeWordCloud:
		if len(p.Words) == 0 || len(p.Words) > c.MaxEntries {
			return nil, invalid("submit 1 to %d entries", c.MaxEntries)
		}
		for _, w := range p.Words {
			w = CleanText(w, 40)
			if w == "" {
				continue
			}
			if len(strings.Fields(w)) > c.MaxWords {
				return nil, invalid("use at most %d words per entry", c.MaxWords)
			}
			if filter != nil {
				w = filter.Mask(w)
			}
			out.Words = append(out.Words, w)
		}
		if len(out.Words) == 0 {
			return nil, invalid("empty entry")
		}
	case TypeOpenEnded:
		t := CleanText(p.Text, maxText)
		if t == "" {
			return nil, invalid("empty answer")
		}
		if filter != nil {
			t = filter.Mask(t)
		}
		out.Text = t
	case TypeScales:
		if len(p.Ratings) == 0 || len(p.Ratings) > len(c.Statements) {
			return nil, invalid("rate at least one statement")
		}
		valid := map[string]bool{}
		for _, s := range c.Statements {
			valid[s.ID] = true
		}
		out.Ratings = map[string]int{}
		for k, v := range p.Ratings {
			if !valid[k] || v < c.Min || v > c.Max {
				return nil, invalid("rating out of range")
			}
			out.Ratings[k] = v
		}
	case TypeRanking:
		valid := map[string]bool{}
		for _, it := range c.Items {
			valid[it.ID] = true
		}
		if len(p.Order) == 0 || len(p.Order) > len(c.Items) {
			return nil, invalid("rank the items")
		}
		seen := map[string]bool{}
		for _, id := range p.Order {
			if !valid[id] || seen[id] {
				return nil, invalid("unknown or duplicate item")
			}
			seen[id] = true
		}
		out.Order = append([]string(nil), p.Order...)
	case TypeForm:
		out.Fields = map[string]string{}
		for _, f := range c.Fields {
			v := CleanText(p.Fields[f.ID], maxText*4)
			if v == "" {
				if f.Required {
					return nil, invalid("%s is required", f.Label)
				}
				continue
			}
			switch f.Kind {
			case "number":
				if _, err := strconv.ParseFloat(v, 64); err != nil {
					return nil, invalid("%s must be a number", f.Label)
				}
			case "email":
				if a, err := mail.ParseAddress(v); err != nil || a.Address != v {
					return nil, invalid("%s must be an email address", f.Label)
				}
			case "select", "radio":
				if !contains(f.Options, v) {
					return nil, invalid("%s: choose a listed option", f.Label)
				}
			case "checkbox":
				if len(f.Options) == 0 {
					if v != "true" && v != "false" {
						return nil, invalid("%s: invalid value", f.Label)
					}
				} else {
					for _, part := range strings.Split(v, "|") {
						if !contains(f.Options, part) {
							return nil, invalid("%s: choose listed options", f.Label)
						}
					}
				}
			default:
				if filter != nil {
					v = filter.Mask(v)
				}
			}
			out.Fields[f.ID] = v
		}
		for k := range p.Fields {
			found := false
			for _, f := range c.Fields {
				if f.ID == k {
					found = true
				}
			}
			if !found {
				return nil, invalid("unknown field")
			}
		}
	default:
		return nil, invalid("this slide does not accept answers")
	}
	return out, nil
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// ScoreQuiz computes correctness and points for a quiz answer.
func ScoreQuiz(c *Config, p *Payload, elapsedMS int64) {
	correct := map[string]bool{}
	for _, o := range c.Options {
		if o.Correct {
			correct[o.ID] = true
		}
	}
	ok := len(p.Choices) == len(correct)
	for _, ch := range p.Choices {
		if !correct[ch] {
			ok = false
		}
	}
	p.Correct = ok
	p.TimeMS = elapsedMS
	if !ok {
		p.Points = 0
		return
	}
	pts := float64(c.Points)
	if c.SpeedBonus && c.TimeLimit > 0 {
		frac := float64(elapsedMS) / float64(c.TimeLimit*1000)
		frac = math.Max(0, math.Min(1, frac))
		pts = pts * (1 - frac/2) // half points at the buzzer, full points instantly
	}
	p.Points = int(math.Round(pts))
}

// Entry is one stored submission used for aggregation.
type Entry struct {
	ParticipantID string
	Nickname      string
	Payload       *Payload
	CreatedAt     int64
}

// OptionCount is a bar in a poll chart.
type OptionCount struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Count   int    `json:"count"`
	Correct bool   `json:"correct,omitempty"`
}

// WordCount is one word in a cloud.
type WordCount struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

// TextEntry is one open-ended answer.
type TextEntry struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	TS   int64  `json:"ts"`
}

// ScaleResult aggregates one statement.
type ScaleResult struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	N     int     `json:"n"`
	Avg   float64 `json:"avg"`
	Dist  []int   `json:"dist"`
}

// RankResult aggregates one ranking item.
type RankResult struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	Score  float64 `json:"score"`
	AvgPos float64 `json:"avg_pos"`
	Firsts int     `json:"firsts"`
}

// LeaderEntry is one row of the quiz leaderboard.
type LeaderEntry struct {
	Nickname string `json:"nickname"`
	Points   int    `json:"points"`
	Correct  int    `json:"correct"`
	Rank     int    `json:"rank"`
}

// FormRow is one form submission.
type FormRow struct {
	TS     int64             `json:"ts"`
	Fields map[string]string `json:"fields"`
}

// Results is the aggregated view of a slide.
type Results struct {
	SlideID     string                    `json:"slide_id"`
	Type        string                    `json:"type"`
	Respondents int                       `json:"respondents"`
	Responses   int                       `json:"responses"`
	Options     []OptionCount             `json:"options,omitempty"`
	Words       []WordCount               `json:"words,omitempty"`
	Texts       []TextEntry               `json:"texts,omitempty"`
	Scales      []ScaleResult             `json:"scales,omitempty"`
	Ranking     []RankResult              `json:"ranking,omitempty"`
	Leaderboard []LeaderEntry             `json:"leaderboard,omitempty"`
	Rows        []FormRow                 `json:"rows,omitempty"`
	FieldStats  map[string]map[string]int `json:"field_stats,omitempty"`
	CorrectN    int                       `json:"correct_n,omitempty"`
	AvgTimeMS   int64                     `json:"avg_time_ms,omitempty"`
}

// Aggregate builds results for a slide from its entries.
func Aggregate(slideID, typ string, c *Config, entries []Entry, revealCorrect bool) *Results {
	r := &Results{SlideID: slideID, Type: typ, Responses: len(entries)}
	people := map[string]bool{}
	for _, e := range entries {
		people[e.ParticipantID] = true
	}
	r.Respondents = len(people)
	switch typ {
	case TypeMultipleChoice, TypeQuiz:
		counts := map[string]int{}
		var totalTime int64
		for _, e := range entries {
			for _, ch := range e.Payload.Choices {
				counts[ch]++
			}
			if e.Payload.Correct {
				r.CorrectN++
			}
			totalTime += e.Payload.TimeMS
		}
		if typ == TypeQuiz && len(entries) > 0 {
			r.AvgTimeMS = totalTime / int64(len(entries))
		}
		for _, o := range c.Options {
			oc := OptionCount{ID: o.ID, Label: o.Label, Count: counts[o.ID]}
			if typ == TypeQuiz && revealCorrect {
				oc.Correct = o.Correct
			}
			r.Options = append(r.Options, oc)
		}
		if typ == TypeQuiz && !revealCorrect {
			r.CorrectN = 0
		}
	case TypeWordCloud:
		counts := map[string]int{}
		// The displayed spelling is the most frequent variant (ties: the
		// lexicographically smallest), so results do not depend on order.
		variants := map[string]map[string]int{}
		for _, e := range entries {
			for _, w := range e.Payload.Words {
				k := strings.ToLower(w)
				if variants[k] == nil {
					variants[k] = map[string]int{}
				}
				variants[k][w]++
				counts[k]++
			}
		}
		display := map[string]string{}
		for k, vs := range variants {
			best, bn := "", -1
			for v, n := range vs {
				if n > bn || (n == bn && v < best) {
					best, bn = v, n
				}
			}
			display[k] = best
		}
		for k, n := range counts {
			r.Words = append(r.Words, WordCount{Text: display[k], Count: n})
		}
		sort.Slice(r.Words, func(i, j int) bool {
			if r.Words[i].Count != r.Words[j].Count {
				return r.Words[i].Count > r.Words[j].Count
			}
			return r.Words[i].Text < r.Words[j].Text
		})
		if len(r.Words) > 150 {
			r.Words = r.Words[:150]
		}
	case TypeOpenEnded:
		start := 0
		if len(entries) > 300 {
			start = len(entries) - 300
		}
		for i, e := range entries[start:] {
			r.Texts = append(r.Texts, TextEntry{ID: strconv.Itoa(start + i), Text: e.Payload.Text, TS: e.CreatedAt})
		}
	case TypeScales:
		span := c.Max - c.Min + 1
		for _, s := range c.Statements {
			sr := ScaleResult{ID: s.ID, Label: s.Label, Dist: make([]int, span)}
			sum := 0
			for _, e := range entries {
				// Skip ratings outside the current range (scale edited after answers arrived).
				if v, ok := e.Payload.Ratings[s.ID]; ok && v >= c.Min && v <= c.Max {
					sr.Dist[v-c.Min]++
					sr.N++
					sum += v
				}
			}
			if sr.N > 0 {
				sr.Avg = math.Round(float64(sum)/float64(sr.N)*100) / 100
			}
			r.Scales = append(r.Scales, sr)
		}
	case TypeRanking:
		n := len(c.Items)
		score := map[string]float64{}
		pos := map[string]float64{}
		cnt := map[string]int{}
		firsts := map[string]int{}
		for _, e := range entries {
			for i, id := range e.Payload.Order {
				score[id] += float64(n - i) // Borda count
				pos[id] += float64(i + 1)
				cnt[id]++
				if i == 0 {
					firsts[id]++
				}
			}
		}
		for _, it := range c.Items {
			rr := RankResult{ID: it.ID, Label: it.Label, Firsts: firsts[it.ID]}
			if r.Respondents > 0 {
				rr.Score = math.Round(score[it.ID]/float64(r.Respondents)*100) / 100
			}
			if cnt[it.ID] > 0 {
				rr.AvgPos = math.Round(pos[it.ID]/float64(cnt[it.ID])*100) / 100
			}
			r.Ranking = append(r.Ranking, rr)
		}
		sort.SliceStable(r.Ranking, func(i, j int) bool { return r.Ranking[i].Score > r.Ranking[j].Score })
	case TypeForm:
		r.FieldStats = map[string]map[string]int{}
		for _, f := range c.Fields {
			if f.Kind == "select" || f.Kind == "radio" || f.Kind == "checkbox" {
				r.FieldStats[f.ID] = map[string]int{}
			}
		}
		for _, e := range entries {
			for id, v := range e.Payload.Fields {
				if st, ok := r.FieldStats[id]; ok {
					for _, part := range strings.Split(v, "|") {
						st[part]++
					}
				}
			}
		}
		start := 0
		if len(entries) > 200 {
			start = len(entries) - 200
		}
		for _, e := range entries[start:] {
			r.Rows = append(r.Rows, FormRow{TS: e.CreatedAt, Fields: e.Payload.Fields})
		}
	}
	return r
}

// Leaderboard ranks participants by total quiz points.
func Leaderboard(entries []Entry, limit int) []LeaderEntry {
	type acc struct {
		nick    string
		points  int
		correct int
		time    int64
	}
	m := map[string]*acc{}
	for _, e := range entries {
		a := m[e.ParticipantID]
		if a == nil {
			nick := e.Nickname
			if nick == "" {
				nick = "Anonymous " + strings.ToUpper(e.ParticipantID[max(0, len(e.ParticipantID)-4):])
			}
			a = &acc{nick: nick}
			m[e.ParticipantID] = a
		}
		a.points += e.Payload.Points
		a.time += e.Payload.TimeMS
		if e.Payload.Correct {
			a.correct++
		}
	}
	list := make([]*acc, 0, len(m))
	for _, a := range m {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].points != list[j].points {
			return list[i].points > list[j].points
		}
		if list[i].time != list[j].time {
			return list[i].time < list[j].time
		}
		return list[i].nick < list[j].nick
	})
	out := []LeaderEntry{}
	for i, a := range list {
		if limit > 0 && i >= limit {
			break
		}
		rank := i + 1
		if i > 0 && out[i-1].Points == a.points {
			rank = out[i-1].Rank
		}
		out = append(out, LeaderEntry{Nickname: a.nick, Points: a.points, Correct: a.correct, Rank: rank})
	}
	return out
}
