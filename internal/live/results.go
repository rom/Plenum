package live

import (
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/spread"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/wordgroup"
)

// OptionResult is the tally of one choice.
type OptionResult struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Image   string  `json:"image,omitempty"`
	Alt     string  `json:"alt,omitempty"`
	Count   int     `json:"count"`
	Percent float64 `json:"percent"`
	Correct bool    `json:"correct,omitempty"`
}

// WordCount is a word cloud entry.
type WordCount struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
	// Variants lists the merged spellings (presenter views only).
	Variants []wordgroup.Variant `json:"variants,omitempty"`
}

// EntryView is an open text answer as shown to an audience.
type EntryView struct {
	ID        string `json:"id"`
	Body      string `json:"body"`
	Status    string `json:"status,omitempty"`
	CreatedAt int64  `json:"created_at"`
	// Area is the area id of a quadrant brainstorming note.
	Area string `json:"area,omitempty"`
	// Count is how many participants gave this reply (identical replies
	// of open text, quadrant notes and reflections are grouped; see
	// replies.go). The id, text and area are those of the first reply of
	// the group and CreatedAt is the time of its latest one.
	Count int `json:"count,omitempty"`
}

// StatementResult is the result of one scale statement.
type StatementResult struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Count     int     `json:"count"`
	Average   float64 `json:"average"`
	Histogram []int   `json:"histogram"`
}

// RankResult is the aggregate position of a ranking item.
type RankResult struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Score       float64 `json:"score"`
	AvgPosition float64 `json:"avg_position"`
	Count       int     `json:"count"`
}

// LeaderEntry is a row on the quiz leaderboard.
type LeaderEntry struct {
	Rank     int    `json:"rank"`
	Nickname string `json:"nickname"`
	Score    int    `json:"score"`
	// Avatar is the participant's library avatar id when the presentation
	// asks for avatars (see avatars.go).
	Avatar string `json:"avatar,omitempty"`
}

// Results is the aggregated, display-ready result of a slide.
type Results struct {
	SlideID     string            `json:"slide_id"`
	Type        model.SlideType   `json:"type"`
	Round       int               `json:"round"`
	Respondents int               `json:"respondents"`
	Options     []OptionResult    `json:"options,omitempty"`
	Words       []WordCount       `json:"words,omitempty"`
	Entries     []EntryView       `json:"entries,omitempty"`
	Statements  []StatementResult `json:"statements,omitempty"`
	Ranking     []RankResult      `json:"ranking,omitempty"`
	Leaderboard []LeaderEntry     `json:"leaderboard,omitempty"`
	Points      []PointsResult    `json:"points,omitempty"`
	Number      *NumberResult     `json:"number,omitempty"`
	Matrix      []MatrixResult    `json:"matrix,omitempty"`
	Pins        []model.Point     `json:"pins,omitempty"`
	Heat        []int             `json:"heat,omitempty"`
	Fields      []FieldResult     `json:"fields,omitempty"`
	NPS         *NPSResult        `json:"nps,omitempty"`
	Blanks      []BlankResult     `json:"blanks,omitempty"`
	Sorted      []SortResult      `json:"sorted,omitempty"`
	Quiz        *QuizResult       `json:"quiz,omitempty"`
	// Moderated is set on form results when text moderation is on: free
	// text answers are then kept off public displays.
	Moderated bool `json:"moderated,omitempty"`
	// Merged is set on word cloud results when similar words are merged.
	Merged bool `json:"merged,omitempty"`
	// Themes groups open text answers by shared keywords (presenter
	// views only).
	Themes []wordgroup.Theme `json:"themes,omitempty"`
	// Teams is the team leaderboard (leaderboard slides with team play).
	Teams []TeamEntry `json:"teams,omitempty"`

	// Exercise types (see exercises.go).
	Plane      *PlaneResult      `json:"plane,omitempty"`
	Areas      []AreaCount       `json:"areas,omitempty"`
	Prediction *PredictionResult `json:"prediction,omitempty"`
	Shift      *ShiftResult      `json:"shift,omitempty"`
	BestWorst  []BWResult        `json:"best_worst,omitempty"`
	Pairwise   []PairResult      `json:"pairwise,omitempty"`
	Confidence *ConfidenceResult `json:"confidence,omitempty"`

	// Puzzle types (see puzzles.go): the shared board.
	Puzzle *PuzzleResult `json:"puzzle,omitempty"`

	// Spread is how the answers are spread out (presenter views only;
	// small groups suppressed, see internal/spread).
	Spread *spread.Result `json:"spread,omitempty"`
}

// MaxWords bounds the number of distinct words sent to clients.
const MaxWords = 120

// MaxEntriesShown bounds open text answers sent to clients.
const MaxEntriesShown = 300

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// slideData holds the live answers to one slide in the current round.
type slideData struct {
	round     int
	responses map[string]*store.Response // by participant
	entries   []*store.Entry
	perPart   map[string]int // entry count by participant
	byID      map[string]*store.Entry
	keys      map[string]string // grouping key by entry id (replies.go)
}

func newSlideData(round int) *slideData {
	return &slideData{round: round, responses: map[string]*store.Response{}, perPart: map[string]int{}, byID: map[string]*store.Entry{}}
}

func (d *slideData) addEntry(e *store.Entry) {
	d.entries = append(d.entries, e)
	d.perPart[e.ParticipantID]++
	d.byID[e.ID] = e
}

// respondents counts distinct participants who answered (a prediction
// slide has both answers and text entries).
func (d *slideData) respondents() int {
	if len(d.perPart) == 0 {
		return len(d.responses)
	}
	n := len(d.perPart)
	for pid := range d.responses {
		if d.perPart[pid] == 0 {
			n++
		}
	}
	return n
}

// tally computes Results for slide s. audienceView hides pending/hidden
// entries and the correct answer unless revealed.
func tally(s *model.Slide, d *slideData, hidden map[string]bool, revealCorrect, audienceView bool) *Results {
	r := &Results{SlideID: s.ID, Type: s.Type, Round: d.round, Respondents: d.respondents()}
	switch s.Type {
	case model.Quiz:
		if s.QuizKind != model.QuizChoice && s.QuizKind != model.QuizTrueFalse {
			tallyQuestion(r, s, d, revealCorrect || !audienceView, audienceView)
			break
		}
		fallthrough
	case model.MultipleChoice, model.ImageChoice, model.YesNo:
		counts := map[string]int{}
		for _, resp := range d.responses {
			for _, c := range resp.Answer.Choices {
				counts[c]++
			}
		}
		correct := map[string]bool{}
		if revealCorrect || !audienceView {
			for _, c := range s.Correct {
				correct[c] = true
			}
		}
		for _, o := range s.Options {
			or := OptionResult{ID: o.ID, Label: optionLabel(o), Image: o.Image, Alt: o.Alt, Count: counts[o.ID], Correct: correct[o.ID]}
			if r.Respondents > 0 {
				or.Percent = round1(100 * float64(or.Count) / float64(r.Respondents))
			}
			r.Options = append(r.Options, or)
		}
	case model.WordCloud:
		counts := map[string]int{}
		for _, e := range d.entries {
			if e.Status != store.StatusVisible || hidden[e.Body] {
				continue
			}
			counts[e.Body]++
		}
		for w, c := range counts {
			r.Words = append(r.Words, WordCount{Text: w, Count: c})
		}
		sort.Slice(r.Words, func(i, j int) bool {
			if r.Words[i].Count != r.Words[j].Count {
				return r.Words[i].Count > r.Words[j].Count
			}
			return r.Words[i].Text < r.Words[j].Text
		})
		if len(r.Words) > MaxWords {
			r.Words = r.Words[:MaxWords]
		}
	case model.OpenText:
		for i := len(d.entries) - 1; i >= 0 && len(r.Entries) < MaxEntriesShown; i-- {
			e := d.entries[i]
			if audienceView && e.Status != store.StatusVisible {
				continue
			}
			v := EntryView{ID: e.ID, Body: e.Body, CreatedAt: e.CreatedAt}
			if !audienceView {
				v.Status = e.Status
			}
			r.Entries = append(r.Entries, v)
		}
	case model.Scale:
		span := s.ScaleMax - s.ScaleMin + 1
		for _, st := range s.Options {
			sr := StatementResult{ID: st.ID, Label: st.Label, Histogram: make([]int, span)}
			sum := 0
			for _, resp := range d.responses {
				v, ok := resp.Answer.Scores[st.ID]
				if !ok || v < s.ScaleMin || v > s.ScaleMax {
					continue
				}
				sr.Count++
				sum += v
				sr.Histogram[v-s.ScaleMin]++
			}
			if sr.Count > 0 {
				sr.Average = round1(float64(sum) / float64(sr.Count))
			}
			r.Statements = append(r.Statements, sr)
		}
	case model.Ranking:
		n := len(s.Options)
		points := map[string]float64{}
		pos := map[string]int{}
		cnt := map[string]int{}
		for _, resp := range d.responses {
			for i, id := range resp.Answer.Order {
				points[id] += float64(n - i) // Borda count
				pos[id] += i + 1
				cnt[id]++
			}
		}
		for _, o := range s.Options {
			rr := RankResult{ID: o.ID, Label: o.Label, Count: cnt[o.ID]}
			if len(d.responses) > 0 {
				rr.Score = round1(points[o.ID] / float64(len(d.responses)))
			}
			if cnt[o.ID] > 0 {
				rr.AvgPosition = round1(float64(pos[o.ID]) / float64(cnt[o.ID]))
			}
			r.Ranking = append(r.Ranking, rr)
		}
		sort.SliceStable(r.Ranking, func(i, j int) bool { return r.Ranking[i].Score > r.Ranking[j].Score })
	case model.Points, model.Number, model.Matrix, model.Pin, model.Form, model.Slider:
		tallyInteractive(r, s, d, revealCorrect || !audienceView)
	case model.NPS, model.FillBlanks, model.Categorize:
		tallyQuestion(r, s, d, false, audienceView)
	}
	return r
}

// leaderboard ranks participants by total quiz score (ties share a rank).
// avatars (nil when the presentation does not ask for avatars) gives each
// participant's avatar.
func leaderboard(scores map[string]int, names, avatars func(string) string, limit int) []LeaderEntry {
	type row struct {
		pid   string
		score int
	}
	rows := make([]row, 0, len(scores))
	for pid, sc := range scores {
		rows = append(rows, row{pid, sc})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		return rows[i].pid < rows[j].pid
	})
	var out []LeaderEntry
	rank := 0
	prev := -1
	for i, r := range rows {
		if i >= limit {
			break
		}
		if r.score != prev {
			rank = i + 1
			prev = r.score
		}
		e := LeaderEntry{Rank: rank, Nickname: names(r.pid), Score: r.score}
		if avatars != nil {
			e.Avatar = avatars(r.pid)
		}
		out = append(out, e)
	}
	return out
}
