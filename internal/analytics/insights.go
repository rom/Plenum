package analytics

// Session insights for moderators: per-question quality metrics (response
// rate, the drop-off through the deck, time to answer, quiz difficulty and
// discrimination), participation over time and Q&A figures.
//
// Everything is an aggregate over one session. Figures that describe the
// answers of fewer than MinGroup participants (time to answer, quiz item
// statistics) are left out; counts of how many took part are always shown,
// as elsewhere in the analytics.

import (
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// MaxTimelineBuckets bounds the points of a participation timeline.
const MaxTimelineBuckets = 120

// TopQAQuestions is how many top-voted Q&A questions insights list.
const TopQAQuestions = 5

// timelineSteps are the bucket widths a timeline may use (ms).
var timelineSteps = []int64{60_000, 5 * 60_000, 15 * 60_000, 3600_000, 6 * 3600_000, 24 * 3600_000, 7 * 24 * 3600_000}

// QuestionQuality is the quality of one question in a session.
type QuestionQuality struct {
	SlideID     string          `json:"slide_id"`
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Type        model.SlideType `json:"type"`
	Respondents int             `json:"respondents"`
	// ResponseRate is the share of the session's participants who
	// answered; Retention the share of the first question's respondents
	// (the funnel); DropOff the loss against the previous question, in
	// percentage points of the participants.
	ResponseRate float64 `json:"response_rate"`
	Retention    float64 `json:"retention"`
	DropOff      float64 `json:"drop_off"`
	// MedianSeconds is the median time from the question's first answer
	// in a round to each participant's final answer (an approximation of
	// the time to answer: the moment the question was shown is not
	// stored). Nil for small groups.
	MedianSeconds *float64 `json:"median_seconds,omitempty"`
	// Difficulty is the share of fully correct answers (quizzes); the
	// discrimination is the corrected item-total (point-biserial)
	// correlation of being correct with the score on the other quiz
	// questions, from -1 to 1. Nil when undefined or for small groups.
	Difficulty     *float64 `json:"difficulty,omitempty"`
	Discrimination *float64 `json:"discrimination,omitempty"`
}

// TimelinePoint counts joins and answers in one time bucket.
type TimelinePoint struct {
	At      int64 `json:"at"`
	Joins   int   `json:"joins"`
	Answers int   `json:"answers"`
}

// QAStats summarises the Q&A of a session. Time to answer is not
// reported: questions do not record when they were answered.
type QAStats struct {
	Questions    int       `json:"questions"`
	Answered     int       `json:"answered"`
	AnsweredRate float64   `json:"answered_rate"`
	Pending      int       `json:"pending"`
	Hidden       int       `json:"hidden"`
	Upvotes      int       `json:"upvotes"`
	MeanUpvotes  float64   `json:"mean_upvotes"`
	Askers       int       `json:"askers"`
	Voters       int       `json:"voters"`
	Top          []QATopQ  `json:"top"`
	PerBucket    []QAPoint `json:"per_bucket"`
}

// QATopQ is one of the most upvoted visible questions (no author).
type QATopQ struct {
	Body   string `json:"body"`
	Votes  int    `json:"votes"`
	Status string `json:"status"`
}

// QAPoint counts questions asked in a timeline bucket.
type QAPoint struct {
	At        int64 `json:"at"`
	Questions int   `json:"questions"`
}

// Insights is the moderator view of one session.
type Insights struct {
	SessionID    string            `json:"session_id"`
	SessionLabel string            `json:"session_label"`
	MinGroup     int               `json:"min_group"`
	Participants int               `json:"participants"`
	Joined       int               `json:"joined"`
	Questions    []QuestionQuality `json:"questions"`
	BucketMs     int64             `json:"bucket_ms"`
	Timeline     []TimelinePoint   `json:"timeline"`
	QA           QAStats           `json:"qa"`
}

// sessionWindow returns the [from, to) time range of session i (to = 0
// for the latest session).
func (ix *Index) sessionWindow(i int) (int64, int64) {
	var from, to int64
	if i > 0 {
		from = ix.Sessions[i].StartedAt
	}
	if i+1 < len(ix.Sessions) {
		to = ix.Sessions[i+1].StartedAt
	}
	return from, to
}

func inWindow(ms, from, to int64) bool { return ms >= from && (to == 0 || ms < to) }

// Insights computes the insights of session i from the index and the
// participants and Q&A of the presentation (all sessions; filtered here by
// time like answers).
func (ix *Index) Insights(i int, res *store.Results) *Insights {
	out := &Insights{SessionID: ix.Sessions[i].ID, SessionLabel: ix.SessionLabel(i), MinGroup: ix.MinGroup,
		Questions: []QuestionQuality{}, Timeline: []TimelinePoint{}}
	from, to := ix.sessionWindow(i)
	sum := ix.Summaries()[i]
	out.Participants = sum.Participants

	// Answer times for the timeline (final answers: a changed answer
	// counts when it was last changed).
	var answerTimes []int64
	for _, m := range ix.resp[i] {
		for _, rs := range m {
			for _, r := range rs {
				answerTimes = append(answerTimes, r.CreatedAt)
			}
		}
	}
	for _, m := range ix.ent[i] {
		for _, es := range m {
			for _, e := range es {
				answerTimes = append(answerTimes, e.CreatedAt)
			}
		}
	}
	var joinTimes []int64
	if res != nil {
		for _, p := range res.Participants {
			if inWindow(p.CreatedAt, from, to) {
				joinTimes = append(joinTimes, p.CreatedAt)
			}
		}
	}
	out.Joined = len(joinTimes)
	out.BucketMs, out.Timeline = timeline(joinTimes, answerTimes)

	// Per-question quality, in deck order.
	quiz := ix.quizScores(i)
	first, prev := -1, -1
	for n := range ix.Pres.Slides {
		sl := &ix.Pres.Slides[n]
		if !Analyzable(sl.Type) {
			continue
		}
		q := QuestionQuality{SlideID: sl.ID, Number: n + 1, Title: sl.Title, Type: sl.Type}
		pids, times := ix.respondents(i, sl.ID)
		q.Respondents = len(pids)
		q.ResponseRate = pct(q.Respondents, out.Participants)
		if first < 0 && q.Respondents > 0 {
			first = q.Respondents
		}
		if first > 0 {
			q.Retention = pct(q.Respondents, first)
		}
		if prev >= 0 {
			q.DropOff = round1(pct(prev, out.Participants) - q.ResponseRate)
		}
		prev = q.Respondents
		if q.Respondents >= ix.MinGroup && len(times) > 0 {
			m := median(times)
			q.MedianSeconds = &m
		}
		if sl.Type == model.Quiz && q.Respondents >= ix.MinGroup {
			q.Difficulty, q.Discrimination = quiz.item(sl.ID)
		}
		out.Questions = append(out.Questions, q)
	}
	if res != nil {
		out.QA = ix.qaStats(res, from, to, out.BucketMs, out.Timeline)
	}
	return out
}

// respondents returns the participants who answered slide in session i and
// the seconds from each round's first answer to each final answer.
func (ix *Index) respondents(i int, slide string) (map[string]bool, []float64) {
	pids := map[string]bool{}
	var secs []float64
	for _, r := range ix.rounds(i, slide) {
		var times []int64
		for _, x := range ix.resp[i][slide][r] {
			pids[x.ParticipantID] = true
			times = append(times, x.CreatedAt)
		}
		// Text answers: a participant's first entry of the round.
		firstEntry := map[string]int64{}
		for _, e := range ix.ent[i][slide][r] {
			pids[e.ParticipantID] = true
			if t, ok := firstEntry[e.ParticipantID]; !ok || e.CreatedAt < t {
				firstEntry[e.ParticipantID] = e.CreatedAt
			}
		}
		for _, t := range firstEntry {
			times = append(times, t)
		}
		if len(times) == 0 {
			continue
		}
		start := times[0]
		for _, t := range times {
			start = min(start, t)
		}
		for _, t := range times {
			secs = append(secs, float64(t-start)/1000)
		}
	}
	return pids, secs
}

func median(vs []float64) float64 {
	_, m := meanMedian(vs)
	return math.Round(m*10) / 10
}

// timeline buckets joins and answers with the smallest step that keeps the
// number of buckets within MaxTimelineBuckets.
func timeline(joins, answers []int64) (int64, []TimelinePoint) {
	all := append(append([]int64(nil), joins...), answers...)
	if len(all) == 0 {
		return timelineSteps[0], []TimelinePoint{}
	}
	lo, hi := all[0], all[0]
	for _, t := range all {
		lo, hi = min(lo, t), max(hi, t)
	}
	step := timelineSteps[len(timelineSteps)-1]
	for _, s := range timelineSteps {
		if (hi-lo)/s < MaxTimelineBuckets {
			step = s
			break
		}
	}
	start := lo - lo%step
	n := int((hi-start)/step) + 1
	if n > MaxTimelineBuckets {
		n = MaxTimelineBuckets
	}
	pts := make([]TimelinePoint, n)
	for j := range pts {
		pts[j].At = start + int64(j)*step
	}
	at := func(t int64) int { return min(int((t-start)/step), n-1) }
	for _, t := range joins {
		pts[at(t)].Joins++
	}
	for _, t := range answers {
		pts[at(t)].Answers++
	}
	return step, pts
}

// quizScores holds each participant's correctness per quiz question of a
// session, for item statistics.
type quizScores struct {
	correct map[string]map[string]bool // slide -> participant -> fully correct
	total   map[string]int             // participant -> number of correct items
	slides  int
}

func (ix *Index) quizScores(i int) *quizScores {
	qs := &quizScores{correct: map[string]map[string]bool{}, total: map[string]int{}}
	for n := range ix.Pres.Slides {
		sl := &ix.Pres.Slides[n]
		if sl.Type != model.Quiz {
			continue
		}
		qs.slides++
		m := map[string]bool{}
		for pid, a := range ix.finalAnswers(i, sl.ID) {
			ok := model.QuizCorrect(sl, a)
			m[pid] = ok
			if ok {
				qs.total[pid]++
			} else if _, seen := qs.total[pid]; !seen {
				qs.total[pid] = 0
			}
		}
		qs.correct[sl.ID] = m
	}
	return qs
}

// item returns the difficulty (share correct, percent) and the corrected
// point-biserial discrimination of a quiz question. Participants who did
// not answer an item are left out of its statistics. Discrimination needs
// at least two quiz questions and variance in both variables.
func (qs *quizScores) item(slide string) (*float64, *float64) {
	m := qs.correct[slide]
	if len(m) == 0 {
		return nil, nil
	}
	right := 0
	var xs, ys []float64
	for pid, ok := range m {
		x := 0.0
		if ok {
			right++
			x = 1
		}
		rest := float64(qs.total[pid]) - x
		xs = append(xs, x)
		ys = append(ys, rest)
	}
	d := pct(right, len(m))
	if qs.slides < 2 {
		return &d, nil
	}
	r, ok := pearson(xs, ys)
	if !ok {
		return &d, nil
	}
	r = math.Round(r*100) / 100
	return &d, &r
}

func pearson(xs, ys []float64) (float64, bool) {
	n := float64(len(xs))
	if n < 2 {
		return 0, false
	}
	var mx, my float64
	for k := range xs {
		mx += xs[k]
		my += ys[k]
	}
	mx, my = mx/n, my/n
	var sxy, sxx, syy float64
	for k := range xs {
		dx, dy := xs[k]-mx, ys[k]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return 0, false
	}
	return sxy / math.Sqrt(sxx*syy), true
}

// qaQuestions selects the Q&A questions that Q&A analytics count: those
// asked within [from, to). It reads only existing fields of qa_questions.
// This is the single place to adjust when questions gain fields that
// change what counts, for example excluding merged duplicates (a non-null
// merged_into) so that a duplicate and its primary count once; votes are
// counted only for the questions returned here.
func qaQuestions(res *store.Results, from, to int64) []store.Question {
	var qs []store.Question
	for _, q := range res.Questions {
		// A duplicate merged into another question is counted through
		// its primary (see qaStats), not as a question of its own.
		if q.MergedInto == "" && inWindow(q.CreatedAt, from, to) {
			qs = append(qs, q)
		}
	}
	return qs
}

// qaStats summarises the Q&A questions asked during the session window.
func (ix *Index) qaStats(res *store.Results, from, to, step int64, tl []TimelinePoint) QAStats {
	st := QAStats{Top: []QATopQ{}, PerBucket: []QAPoint{}}
	votes := map[string]int{}
	voters := map[string]bool{}
	in := map[string]bool{}
	askers := map[string]bool{}
	qs := qaQuestions(res, from, to)
	for _, q := range qs {
		in[q.ID] = true
		askers[q.ParticipantID] = true
		st.Questions++
		switch q.Status {
		case store.StatusAnswered:
			st.Answered++
		case store.StatusPending:
			st.Pending++
		case store.StatusHidden:
			st.Hidden++
		}
	}
	// Votes on a merged duplicate count for its primary, once per
	// participant, as the moderator view counts them.
	primary := map[string]string{}
	for _, q := range res.Questions {
		if q.MergedInto != "" {
			primary[q.ID] = q.MergedInto
		}
	}
	counted := map[[2]string]bool{}
	for _, v := range res.Votes {
		qid := v.QuestionID
		if p, ok := primary[qid]; ok {
			qid = p
		}
		if in[qid] && !counted[[2]string{qid, v.ParticipantID}] {
			counted[[2]string{qid, v.ParticipantID}] = true
			votes[qid]++
			voters[v.ParticipantID] = true
			st.Upvotes++
		}
	}
	st.Askers, st.Voters = len(askers), len(voters)
	st.AnsweredRate = pct(st.Answered, st.Questions)
	if st.Questions > 0 {
		st.MeanUpvotes = round1(float64(st.Upvotes) / float64(st.Questions))
	}
	sort.SliceStable(qs, func(a, b int) bool { return votes[qs[a].ID] > votes[qs[b].ID] })
	for _, q := range qs {
		if len(st.Top) >= TopQAQuestions {
			break
		}
		if q.Status == store.StatusVisible || q.Status == store.StatusAnswered {
			st.Top = append(st.Top, QATopQ{Body: q.Body, Votes: votes[q.ID], Status: q.Status})
		}
	}
	if len(tl) > 0 && st.Questions > 0 {
		pts := make([]QAPoint, len(tl))
		for j := range tl {
			pts[j].At = tl[j].At
		}
		for _, q := range qs {
			j := int((q.CreatedAt - tl[0].At) / step)
			if j >= 0 && j < len(pts) {
				pts[j].Questions++
			}
		}
		st.PerBucket = pts
	}
	return st
}
