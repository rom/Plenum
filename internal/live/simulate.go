package live

// The simulated audience of rehearsal and demo runs (see rehearsal.go).
//
// A Simulator drives synthetic participants through the ordinary Session
// methods (Join, Respond, Ask, Upvote, React), so every slide type is
// answered exactly as phones would answer it and the same validation
// applies. It never touches anything but its own sandbox session.
//
// Everything is planned from a seed: when a slide opens, the simulator
// draws who answers, when, and what, from a generator keyed by the seed
// and the slide (and round), so the same seed and the same presenter
// actions give the same answers. Time is the simulator's own clock, which
// runs at the presenter-chosen speed and stands still while paused; the
// sandbox advances it in small steps (Advance), tests advance it by hand.

import (
	"container/heap"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Simulator limits and defaults.
const (
	DefaultSimParticipants = 30
	DefaultSimSkill        = 0.6
	MinSimSpeed            = 0.5
	MaxSimSpeed            = 8.0
	// simJoinSpread is how long the synthetic audience takes to arrive.
	simJoinSpread = 12 * time.Second
	// simAmbientEvery is the step of reactions, Q&A questions and votes.
	simAmbientEvery = 1500 * time.Millisecond
	// simMaxQuestions bounds the questions the simulated audience asks.
	simMaxQuestions = 40
)

// SimOptions configures a simulated audience.
type SimOptions struct {
	// Participants is the number of synthetic participants (0: none, only
	// real phones).
	Participants int
	// Skill (0..1) is the average chance of a correct quiz answer.
	Skill float64
	// Seed makes the run reproducible.
	Seed uint64
	// Speed scales the simulator clock (MinSimSpeed..MaxSimSpeed, 1 is
	// real time).
	Speed float64
}

func (o *SimOptions) normalize() {
	if o.Participants < 0 {
		o.Participants = 0
	}
	if math.IsNaN(o.Skill) || o.Skill < 0 {
		o.Skill = 0
	}
	if o.Skill > 1 {
		o.Skill = 1
	}
	o.Speed = clampSpeed(o.Speed)
}

func clampSpeed(v float64) float64 {
	if math.IsNaN(v) || v == 0 {
		return 1
	}
	return math.Min(MaxSimSpeed, math.Max(MinSimSpeed, v))
}

type simKind uint8

const (
	simJoin simKind = iota
	simNick
	simAnswer
	simAsk
	simUpvote
	simReact
	simAvatar
)

type simEvent struct {
	at    time.Duration
	seq   int
	kind  simKind
	who   int
	slide string
	ans   model.Answer
	text  string
	flag  bool
}

type simQueue []simEvent

func (q simQueue) Len() int { return len(q) }
func (q simQueue) Less(i, j int) bool {
	if q[i].at != q[j].at {
		return q[i].at < q[j].at
	}
	return q[i].seq < q[j].seq
}
func (q simQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *simQueue) Push(x any)   { *q = append(*q, x.(simEvent)) }
func (q *simQueue) Pop() any {
	old := *q
	e := old[len(old)-1]
	*q = old[:len(old)-1]
	return e
}

// SimStats counts what the simulated audience did. Refused counts actions
// the session turned down (a closed slide, time up, a full session…),
// which is normal when the presenter moves on quickly.
type SimStats struct {
	Joined    int `json:"joined"`
	Answers   int `json:"answers"`
	Changed   int `json:"changed"`
	Questions int `json:"questions"`
	Upvotes   int `json:"upvotes"`
	Reactions int `json:"reactions"`
	Refused   int `json:"refused"`
}

type simSlideStat struct {
	seconds      float64
	interactions int
}

// Simulator is the synthetic audience of one sandbox session.
type Simulator struct {
	s    *Session
	opt  SimOptions
	bank simBank

	mu          sync.Mutex
	ids         []string
	joinAt      []time.Duration
	joined      []bool
	ability     []float64
	clock       time.Duration
	last        time.Time
	paused      bool
	speed       float64
	events      simQueue
	seq         int
	planned     map[string]bool
	nextAmbient time.Duration
	rng         *rand.Rand
	stats       SimStats
	cur         string
	perSlide    map[string]*simSlideStat
}

// newSimulator prepares the audience of s: participant ids derived from
// the seed and the session, staggered join times and per-person quiz
// ability. Nobody joins before the first Advance.
func newSimulator(s *Session, opt SimOptions) *Simulator {
	opt.normalize()
	sm := &Simulator{
		s: s, opt: opt, bank: simBankFor(s.pres.Settings.Language), speed: opt.Speed,
		planned: map[string]bool{}, perSlide: map[string]*simSlideStat{},
		rng: rand.New(rand.NewPCG(opt.Seed, 0xa11ce)),
	}
	n := opt.Participants
	sm.ids, sm.joinAt, sm.joined, sm.ability = make([]string, n), make([]time.Duration, n), make([]bool, n), make([]float64, n)
	seed := strconv.FormatUint(opt.Seed, 10)
	for i := 0; i < n; i++ {
		sm.ids[i] = derivedID("sim", s.pres.ID, seed, strconv.Itoa(i))
		u := sm.rng.Float64()
		sm.joinAt[i] = 300*time.Millisecond + time.Duration(u*u*float64(simJoinSpread))
		sm.ability[i] = math.Min(1, math.Max(0, opt.Skill+sm.rng.NormFloat64()*0.15))
		sm.push(simEvent{at: sm.joinAt[i], kind: simJoin, who: i})
	}
	if s.pres.Settings.Nicknames {
		for i := 0; i < n; i++ {
			if sm.rng.Float64() < 0.7 {
				name := simNames[sm.rng.IntN(len(simNames))] + " " + string(rune('A'+sm.rng.IntN(26))) + "."
				sm.push(simEvent{at: sm.joinAt[i] + 2*time.Second, kind: simNick, who: i, text: name})
			}
		}
	}
	if s.pres.Settings.Avatars {
		// Most simulated participants pick an avatar; the choice comes
		// from their id, so the random plan stays as without avatars.
		for i := 0; i < n; i++ {
			if fnvShare(sm.ids[i]) < 0.8 {
				sm.push(simEvent{at: sm.joinAt[i] + 2500*time.Millisecond, kind: simAvatar, who: i, text: DefaultAvatar(sm.ids[i] + ":pick")})
			}
		}
	}
	sm.nextAmbient = simJoinSpread / 4
	return sm
}

func (sm *Simulator) push(e simEvent) {
	sm.seq++
	e.seq = sm.seq
	heap.Push(&sm.events, e)
}

// SetPaused stops or resumes the simulator clock.
func (sm *Simulator) SetPaused(p bool) {
	sm.mu.Lock()
	sm.paused = p
	sm.mu.Unlock()
	sm.publish()
}

// SetSpeed changes how fast the simulator clock runs.
func (sm *Simulator) SetSpeed(v float64) {
	sm.mu.Lock()
	sm.speed = clampSpeed(v)
	sm.mu.Unlock()
	sm.publish()
}

// Stats returns the counters.
func (sm *Simulator) Stats() SimStats {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.stats
}

// IsSynthetic reports whether pid is one of the simulated participants.
func (sm *Simulator) IsSynthetic(pid string) bool {
	for _, id := range sm.ids {
		if id == pid {
			return true
		}
	}
	return false
}

// simObs is what the simulator reads from the session on each step.
type simObs struct {
	active    bool
	pace      string
	cur       *model.Slide
	round     int
	quizOpen  bool
	quizStart int64
	seed      string
	qa        bool
	reactions []string
	slides    []model.Slide
	rounds    map[string]int
	questions []string
}

func (sm *Simulator) observe() simObs {
	s := sm.s
	s.mu.Lock()
	defer s.mu.Unlock()
	o := simObs{active: s.state.Active, pace: s.pres.Settings.Pace, seed: s.state.QuizSeed,
		qa: s.pres.Settings.QAEnabled}
	if s.state.Active {
		o.reactions = s.pres.Settings.ReactionSetFor(s.reactionSlide())
	}
	if cur := s.current(); cur != nil {
		c := *cur
		o.cur = &c
		o.round = s.state.Rounds[c.ID]
		o.quizOpen = c.Type == model.Quiz && s.state.QuizSlide == c.ID && !s.state.Revealed
		o.quizStart = s.state.QuizStart
	}
	if o.pace == "audience" && o.active {
		o.slides = append([]model.Slide(nil), s.pres.Slides...)
		o.rounds = make(map[string]int, len(s.state.Rounds))
		for k, v := range s.state.Rounds {
			o.rounds[k] = v
		}
	}
	if o.qa {
		for _, id := range s.qOrder {
			if q := s.questions[id]; q != nil && publicStatus(q.q.Status) && q.q.MergedInto == "" {
				o.questions = append(o.questions, id)
			}
		}
	}
	return o
}

// Advance moves the simulator to the real time now: the simulator clock
// moves by the elapsed time times the speed (not while paused), newly
// opened slides are planned and due actions are carried out.
func (sm *Simulator) Advance(now time.Time) {
	sm.mu.Lock()
	if sm.last.IsZero() {
		sm.last = now
	}
	d := now.Sub(sm.last)
	if d < 0 {
		d = 0
	}
	sm.last = now
	if !sm.paused {
		sm.clock += time.Duration(float64(d) * sm.speed)
	}
	o := sm.observe()
	if o.cur != nil && o.active {
		st := sm.slideStat(o.cur.ID)
		st.seconds += d.Seconds()
		sm.cur = o.cur.ID
	}
	if !sm.paused {
		sm.plan(o)
		sm.ambient(o)
	}
	for len(sm.events) > 0 && sm.events[0].at <= sm.clock {
		e := heap.Pop(&sm.events).(simEvent)
		sm.apply(e)
	}
	sm.mu.Unlock()
	sm.publish()
}

func (sm *Simulator) slideStat(id string) *simSlideStat {
	st := sm.perSlide[id]
	if st == nil {
		st = &simSlideStat{}
		sm.perSlide[id] = st
	}
	return st
}

func (sm *Simulator) apply(e simEvent) {
	if e.who < 0 || e.who >= len(sm.ids) {
		return
	}
	pid := sm.ids[e.who]
	if e.kind != simJoin && !sm.joined[e.who] {
		sm.stats.Refused++
		return
	}
	var err error
	switch e.kind {
	case simJoin:
		if _, err = sm.s.Join("", pid); err == nil {
			sm.joined[e.who] = true
			sm.stats.Joined++
		}
	case simNick:
		_, err = sm.s.SetNickname(pid, e.text)
	case simAvatar:
		_, err = sm.s.SetAvatar(pid, e.text)
	case simAnswer:
		if _, err = sm.s.Respond(pid, e.slide, e.ans); err == nil {
			sm.stats.Answers++
			if e.flag {
				sm.stats.Changed++
			}
			sm.slideStat(e.slide).interactions++
		}
	case simAsk:
		if _, err = sm.s.Ask(pid, e.text, e.flag); err == nil {
			sm.stats.Questions++
			if sm.cur != "" {
				sm.slideStat(sm.cur).interactions++
			}
		}
	case simUpvote:
		if _, err = sm.s.Upvote(pid, e.text, true); err == nil {
			sm.stats.Upvotes++
		}
	case simReact:
		if err = sm.s.React(pid, e.text); err == nil {
			sm.stats.Reactions++
			if sm.cur != "" {
				sm.slideStat(sm.cur).interactions++
			}
		}
	}
	if err != nil {
		sm.stats.Refused++
	}
}

// plan schedules the answers of slides that opened since the last step.
func (sm *Simulator) plan(o simObs) {
	if !o.active {
		return
	}
	if o.cur != nil && (o.pace != "audience" || o.cur.Type == model.Quiz) {
		key := o.cur.ID + "/" + strconv.Itoa(o.round)
		if o.cur.Type == model.Quiz {
			if !o.quizOpen {
				return
			}
			key += "/" + strconv.FormatInt(o.quizStart, 10)
		}
		sm.planSlide(o.cur, key, 0, o.seed)
	}
	if o.pace == "audience" {
		step := time.Duration(0)
		for i := range o.slides {
			sl := &o.slides[i]
			if !sl.Type.Interactive() || sl.Type == model.Quiz || sl.Hidden {
				continue
			}
			sm.planSlide(sl, sl.ID+"/"+strconv.Itoa(o.rounds[sl.ID]), step, o.seed)
			step += 6 * time.Second
		}
	}
}

func hashKey(parts ...string) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// simProfile is a slide's "opinion": how popular each option is, where
// numbers and positions cluster. Drawn once per slide and round.
type simProfile struct {
	weights []float64
	means   []float64
	center  float64
	spots   []model.Point
	prefer  map[string]string
}

func newProfile(sl *model.Slide, r *rand.Rand) simProfile {
	p := simProfile{prefer: map[string]string{}}
	n := len(sl.Options)
	p.weights, p.means = make([]float64, n), make([]float64, n)
	for i := range p.weights {
		p.weights[i] = 0.15 + r.ExpFloat64()
		p.means[i] = r.Float64()
	}
	p.center = 0.25 + 0.5*r.Float64()
	for i := 0; i < 1+r.IntN(3); i++ {
		p.spots = append(p.spots, model.Point{X: 0.15 + 0.7*r.Float64(), Y: 0.15 + 0.7*r.Float64()})
	}
	for _, o := range sl.Options {
		if len(sl.Categories) > 0 {
			p.prefer[o.ID] = sl.Categories[r.IntN(len(sl.Categories))].ID
		}
	}
	return p
}

func (sm *Simulator) planSlide(sl *model.Slide, key string, offset time.Duration, seed string) {
	if sm.planned[key] || !sl.Type.Interactive() {
		return
	}
	sm.planned[key] = true
	r := rand.New(rand.NewPCG(sm.opt.Seed, hashKey(key)))
	prof := newProfile(sl, r)
	rate := 0.78 + 0.17*r.Float64()
	limit := time.Duration(0)
	if sl.Type == model.Quiz {
		tl := sl.TimeLimit
		if tl <= 0 {
			tl = 20
		}
		limit = time.Duration(float64(tl) * 0.85 * float64(time.Second))
	}
	for i := range sm.ids {
		if r.Float64() > rate {
			continue // a non-responder
		}
		delay := offset + answerDelay(sl, r)
		at := sm.clock + delay
		if earliest := sm.joinAt[i] + 400*time.Millisecond; at < earliest {
			at = earliest + time.Duration(r.Float64()*float64(2*time.Second))
		}
		if limit > 0 && at > sm.clock+limit {
			if sm.joinAt[i] > sm.clock+limit {
				continue
			}
			at = sm.clock + limit
		}
		ans, ok := sm.gen(sl, r, i, &prof, seed)
		if !ok {
			continue
		}
		// Puzzles played over time: the starting position first, the
		// result some time later.
		if start, took, ok := sm.puzzleStart(sl, r, i); ok {
			sm.push(simEvent{at: at, kind: simAnswer, who: i, slide: sl.ID, ans: start})
			at += took
		}
		sm.push(simEvent{at: at, kind: simAnswer, who: i, slide: sl.ID, ans: ans})
		if changeable(sl) && r.Float64() < 0.08 {
			if again, ok := sm.gen(sl, r, i, &prof, seed); ok {
				sm.push(simEvent{at: at + 2*time.Second + time.Duration(r.Float64()*float64(4*time.Second)),
					kind: simAnswer, who: i, slide: sl.ID, ans: again, flag: true})
			}
		}
	}
}

func answerDelay(sl *model.Slide, r *rand.Rand) time.Duration {
	sec := func(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
	switch {
	case sl.Type == model.Quiz:
		tl := float64(sl.TimeLimit)
		if tl <= 0 {
			tl = 20
		}
		return sec(tl * (0.12 + 0.6*math.Pow(r.Float64(), 1.3)))
	case sl.Type == model.WordCloud || sl.Type == model.OpenText || sl.Type == model.Form || sl.Type == model.FillBlanks:
		return sec(3 + 9*r.Float64())
	}
	return sec(1.2 + 3*(r.Float64()+r.Float64()))
}

// changeable: slides where people sometimes change their mind.
func changeable(sl *model.Slide) bool {
	switch sl.Type {
	case model.MultipleChoice, model.ImageChoice, model.YesNo, model.Scale, model.NPS, model.Number, model.Slider,
		model.Points, model.Ranking, model.Matrix, model.Categorize, model.Pin:
		return true
	}
	return false
}

func weightedPick(w []float64, skip map[int]bool, r *rand.Rand) int {
	total := 0.0
	for i, x := range w {
		if !skip[i] {
			total += x
		}
	}
	if total <= 0 {
		return -1
	}
	u := r.Float64() * total
	for i, x := range w {
		if skip[i] {
			continue
		}
		if u < x {
			return i
		}
		u -= x
	}
	for i := len(w) - 1; i >= 0; i-- {
		if !skip[i] {
			return i
		}
	}
	return -1
}

// zipf picks an index biased towards the start of a list.
func zipf(n int, r *rand.Rand) int {
	if n <= 0 {
		return 0
	}
	return min(n-1, int(float64(n)*math.Pow(r.Float64(), 2.2)))
}

func snap(v, lo, hi, step float64) float64 {
	if step <= 0 {
		step = 1
	}
	if hi < lo {
		hi = lo
	}
	v = math.Max(lo, math.Min(hi, v))
	k := math.Round((v - lo) / step)
	out := lo + k*step
	for out > hi+1e-9 && k > 0 {
		k--
		out = lo + k*step
	}
	return math.Round(out*1e6) / 1e6
}

func clip(s string, n int) string {
	if n <= 0 {
		return s
	}
	return textutil.Line(s, n)
}

// gen draws participant i's answer to a slide.
func (sm *Simulator) gen(sl *model.Slide, r *rand.Rand, i int, p *simProfile, seed string) (model.Answer, bool) {
	var a model.Answer
	pick := func() string {
		if j := weightedPick(p.weights, nil, r); j >= 0 {
			return sl.Options[j].ID
		}
		return ""
	}
	switch sl.Type {
	case model.MultipleChoice, model.ImageChoice, model.YesNo:
		if len(sl.Options) == 0 {
			return a, false
		}
		k := 1
		if sl.MultiSelect && sl.MaxChoices > 1 {
			k = 1 + r.IntN(min(sl.MaxChoices, len(sl.Options)))
		}
		skip := map[int]bool{}
		for len(a.Choices) < k {
			j := weightedPick(p.weights, skip, r)
			if j < 0 {
				break
			}
			skip[j] = true
			a.Choices = append(a.Choices, sl.Options[j].ID)
		}
	case model.WordCloud:
		n := 1 + r.IntN(max(1, min(3, sl.MaxEntries)))
		seen := map[string]bool{}
		for len(a.Words) < n && len(seen) < len(sm.bank.words) {
			w := sm.bank.words[zipf(len(sm.bank.words), r)]
			if seen[w] {
				continue
			}
			seen[w] = true
			if sl.MaxLength > 0 && textutil.RuneLen(w) > sl.MaxLength {
				continue
			}
			a.Words = append(a.Words, w)
		}
		if len(a.Words) == 0 {
			return a, false
		}
	case model.OpenText:
		a.Text = clip(sm.bank.sentences[r.IntN(len(sm.bank.sentences))], sl.MaxLength)
	case model.Scale:
		a.Scores = map[string]int{}
		span := float64(sl.ScaleMax - sl.ScaleMin)
		for j, o := range sl.Options {
			v := float64(sl.ScaleMin) + span*(p.means[j]*0.6+0.25) + r.NormFloat64()*span*0.2
			a.Scores[o.ID] = int(snap(v, float64(sl.ScaleMin), float64(sl.ScaleMax), 1))
		}
	case model.Ranking:
		a.Order = gumbelOrder(sl.Options, p.weights, r)
	case model.Quiz:
		return sm.genQuiz(sl, r, i, p, seed)
	case model.NPS:
		v := 5 + 4*p.center + r.NormFloat64()*2.2
		n := snap(v, 0, model.NPSMax, 1)
		a.Number = &n
	case model.FillBlanks:
		n := model.CountBlanks(sl.Cloze)
		for b := 0; b < n; b++ {
			w := sm.bank.words[(b*7+zipf(len(sm.bank.words), r))%len(sm.bank.words)]
			if r.Float64() < 0.08 {
				w = ""
			}
			a.Blanks = append(a.Blanks, clip(w, sl.MaxLength))
		}
		if n > 0 && a.Blanks[0] == "" {
			a.Blanks[0] = clip(sm.bank.words[0], sl.MaxLength)
		}
	case model.Categorize:
		if len(sl.Categories) == 0 {
			return a, false
		}
		a.Buckets = map[string]string{}
		for _, o := range sl.Options {
			c := p.prefer[o.ID]
			if r.Float64() < 0.35 || c == "" {
				c = sl.Categories[r.IntN(len(sl.Categories))].ID
			}
			a.Buckets[o.ID] = c
		}
	case model.Points:
		if sl.Budget <= 0 || len(sl.Options) == 0 {
			return a, false
		}
		a.Points = map[string]int{}
		raw := make([]float64, len(sl.Options))
		total := 0.0
		for j := range raw {
			raw[j] = p.weights[j] * r.Float64()
			total += raw[j]
		}
		given := 0
		for j, o := range sl.Options {
			v := 0
			if total > 0 {
				v = int(math.Floor(raw[j] / total * float64(sl.Budget)))
			}
			if v > 0 {
				a.Points[o.ID] = v
				given += v
			}
		}
		if given == 0 {
			a.Points[pick()] = sl.Budget
		}
	case model.Number, model.Slider:
		lo, hi := sl.MinValue, sl.MaxValue
		mid := lo + (hi-lo)*p.center
		if sl.CorrectValue != nil {
			mid = (mid + *sl.CorrectValue) / 2
		}
		n := snap(mid+r.NormFloat64()*(hi-lo)*0.15, lo, hi, sl.Step)
		a.Number = &n
	case model.Matrix:
		a.Positions = map[string]model.Point{}
		for j, o := range sl.Options {
			x := snap(model.MatrixMax*p.means[j]+r.NormFloat64()*1.5, 0, model.MatrixMax, 0.1)
			y := snap(model.MatrixMax*p.weights[j]/(1+p.weights[j])+r.NormFloat64()*1.5, 0, model.MatrixMax, 0.1)
			a.Positions[o.ID] = model.Point{X: x, Y: y}
		}
	case model.Pin:
		n := 1
		if sl.MaxPins > 1 && r.Float64() < 0.3 {
			n = 2
		}
		for k := 0; k < n; k++ {
			c := p.spots[r.IntN(len(p.spots))]
			a.Pins = append(a.Pins, model.Point{X: snap(c.X+r.NormFloat64()*0.06, 0, 1, 0.0001), Y: snap(c.Y+r.NormFloat64()*0.06, 0, 1, 0.0001)})
		}
	case model.Form:
		return sm.genForm(sl, r, i)
	case model.Crossword, model.Bingo, model.WordSearch, model.Jigsaw, model.Sudoku, model.Nonogram:
		return sm.genPuzzle(sl, r, i)
	default:
		return a, false
	}
	return a, true
}

func gumbelOrder(opts []model.Option, w []float64, r *rand.Rand) []string {
	type kv struct {
		id  string
		key float64
	}
	ks := make([]kv, len(opts))
	for j, o := range opts {
		u := math.Max(r.Float64(), 1e-12)
		ks[j] = kv{o.ID, math.Log(w[j]) - math.Log(-math.Log(u))}
	}
	sort.SliceStable(ks, func(a, b int) bool { return ks[a].key > ks[b].key })
	out := make([]string, len(ks))
	for j, k := range ks {
		out[j] = k.id
	}
	return out
}

func (sm *Simulator) genQuiz(sl *model.Slide, r *rand.Rand, i int, p *simProfile, seed string) (model.Answer, bool) {
	var a model.Answer
	right := r.Float64() < sm.ability[i]
	switch sl.QuizKind {
	case model.QuizChoice, model.QuizTrueFalse:
		if len(sl.Options) == 0 {
			return a, false
		}
		correct := map[int]bool{}
		for j, o := range sl.Options {
			for _, c := range sl.Correct {
				if c == o.ID {
					correct[j] = true
				}
			}
		}
		var j int
		if right && len(correct) > 0 {
			j = weightedPick(p.weights, invert(correct, len(sl.Options)), r)
		} else {
			j = weightedPick(p.weights, correct, r)
		}
		if j < 0 {
			j = r.IntN(len(sl.Options))
		}
		a.Choices = []string{sl.Options[j].ID}
	case model.QuizTypeAnswer:
		if right && len(sl.Accepted) > 0 {
			a.Text = sl.Accepted[r.IntN(len(sl.Accepted))]
		} else {
			a.Text = sm.bank.words[zipf(len(sm.bank.words), r)]
		}
		a.Text = clip(a.Text, sl.MaxLength)
	case model.QuizGraded:
		if right && len(sl.Accepted) > 0 {
			a.Text = sl.Accepted[r.IntN(len(sl.Accepted))]
		} else {
			a.Text = sm.bank.sentences[r.IntN(len(sm.bank.sentences))]
		}
		a.Text = clip(a.Text, sl.MaxLength)
	case model.QuizOrder:
		for _, o := range sl.Options {
			a.Order = append(a.Order, o.ID)
		}
		if !right && len(a.Order) > 1 {
			for k := 0; k < 1+r.IntN(2); k++ {
				x, y := r.IntN(len(a.Order)), r.IntN(len(a.Order))
				if x == y {
					y = (x + 1) % len(a.Order)
				}
				a.Order[x], a.Order[y] = a.Order[y], a.Order[x]
			}
		}
	case model.QuizNumber:
		lo, hi := sl.MinValue, sl.MaxValue
		target := lo + (hi-lo)*p.center
		if sl.CorrectValue != nil {
			target = *sl.CorrectValue
		}
		if !right {
			target += r.NormFloat64() * (hi - lo) * 0.2
		}
		n := snap(target, lo, hi, sl.Step)
		a.Number = &n
	case model.QuizMatch:
		if len(sl.Options) == 0 {
			return a, false
		}
		perm := make([]int, len(sl.Options))
		for j := range perm {
			perm[j] = j
		}
		if !right && len(perm) > 1 {
			for k := 0; k < 1+r.IntN(2); k++ {
				x, y := r.IntN(len(perm)), r.IntN(len(perm))
				if x == y {
					y = (x + 1) % len(perm)
				}
				perm[x], perm[y] = perm[y], perm[x]
			}
		}
		a.Buckets = map[string]string{}
		for j, o := range sl.Options {
			// Phones send the opaque right-hand ids of the session.
			a.Buckets[o.ID] = token(seed, sl.ID, "match/"+sl.Options[perm[j]].ID)
		}
	case model.QuizPin:
		if len(sl.Areas) == 0 {
			return a, false
		}
		// Right answers land in an area, the others near one of the
		// crowd's favourite spots.
		c := model.Point{X: sl.Areas[0].X, Y: sl.Areas[0].Y}
		spread := 0.0
		if right {
			ar := sl.Areas[r.IntN(len(sl.Areas))]
			c, spread = model.Point{X: ar.X, Y: ar.Y}, math.Min(ar.W, ar.H)/5
		} else if len(p.spots) > 0 {
			c, spread = p.spots[r.IntN(len(p.spots))], 0.08
		} else {
			spread = 0.2
		}
		a.Pins = []model.Point{{X: snap(c.X+r.NormFloat64()*spread, 0, 1, 0.0001), Y: snap(c.Y+r.NormFloat64()*spread, 0, 1, 0.0001)}}
	case model.QuizCategorize:
		if len(sl.Categories) == 0 {
			return a, false
		}
		a.Buckets = map[string]string{}
		for _, o := range sl.Options {
			c := o.Match
			if r.Float64() > sm.ability[i] || c == "" {
				c = sl.Categories[r.IntN(len(sl.Categories))].ID
			}
			a.Buckets[o.ID] = c
		}
	default:
		return a, false
	}
	return a, true
}

func invert(set map[int]bool, n int) map[int]bool {
	out := map[int]bool{}
	for j := 0; j < n; j++ {
		if !set[j] {
			out[j] = true
		}
	}
	return out
}

func (sm *Simulator) genForm(sl *model.Slide, r *rand.Rand, i int) (model.Answer, bool) {
	a := model.Answer{Fields: map[string]model.FieldValue{}}
	for _, f := range sl.Fields {
		if !f.Required && r.Float64() < 0.25 {
			continue
		}
		var v model.FieldValue
		switch f.Kind {
		case model.ShortText:
			v.Text = clip(sm.bank.words[zipf(len(sm.bank.words), r)], f.MaxLength)
		case model.LongText:
			v.Text = clip(sm.bank.sentences[r.IntN(len(sm.bank.sentences))], f.MaxLength)
		case model.Email:
			v.Text = "participant" + strconv.Itoa(i+1) + "@example.org"
		case model.Date:
			v.Text = time.Date(2026, time.Month(1+r.IntN(12)), 1+r.IntN(28), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		case model.NumberField:
			lo, hi := 1.0, 100.0
			if f.Min != nil {
				lo = *f.Min
			}
			if f.Max != nil {
				hi = *f.Max
			}
			n := snap(lo+(hi-lo)*r.Float64(), lo, hi, 1)
			if n < lo || n > hi {
				n = lo
			}
			v.Number = &n
		case model.Rating:
			n := snap(3.5+r.NormFloat64(), 1, model.RatingMax, 1)
			v.Number = &n
		case model.Checkbox:
			b := f.Required || r.Float64() < 0.7
			v.Bool = &b
		case model.SingleChoice:
			if len(f.Options) == 0 {
				continue
			}
			v.Text = f.Options[r.IntN(len(f.Options))].ID
		case model.MultiChoice:
			if len(f.Options) == 0 {
				continue
			}
			for _, o := range f.Options {
				if r.Float64() < 0.4 {
					v.Choices = append(v.Choices, o.ID)
				}
			}
			if len(v.Choices) == 0 {
				v.Choices = []string{f.Options[0].ID}
			}
		default:
			continue
		}
		a.Fields[f.ID] = v
	}
	return a, len(a.Fields) > 0
}

// simReactionWeights make the first emoji of a set the most popular (the
// standard set: thumbs up, heart, laugh, wow, applause).
var simReactionWeights = []float64{5, 3, 2, 1.5, 4, 1.5, 1, 1}

// ambient schedules reactions, Q&A questions and upvotes.
func (sm *Simulator) ambient(o simObs) {
	if !o.active || len(sm.ids) == 0 {
		return
	}
	for sm.nextAmbient <= sm.clock {
		at := sm.nextAmbient
		sm.nextAmbient += simAmbientEvery
		r := sm.rng
		if len(o.reactions) > 0 && r.Float64() < 0.35 {
			w := simReactionWeights[:min(len(o.reactions), len(simReactionWeights))]
			for k := 0; k < 1+r.IntN(3); k++ {
				kind := o.reactions[weightedPick(w, nil, r)]
				sm.push(simEvent{at: at + time.Duration(r.IntN(1000))*time.Millisecond, kind: simReact, who: r.IntN(len(sm.ids)), text: kind})
			}
		}
		if !o.qa {
			continue
		}
		askP := 0.06
		if o.cur != nil && o.cur.Type == model.QA {
			askP = 0.5
		}
		if sm.stats.Questions < min(simMaxQuestions, len(sm.ids)) && r.Float64() < askP {
			q := sm.bank.questions[r.IntN(len(sm.bank.questions))]
			sm.push(simEvent{at: at, kind: simAsk, who: r.IntN(len(sm.ids)), text: q, flag: r.Float64() < 0.3})
		}
		if len(o.questions) > 0 && r.Float64() < 0.5 {
			for k := 0; k < 1+r.IntN(4); k++ {
				q := o.questions[zipf(len(o.questions), r)]
				sm.push(simEvent{at: at + time.Duration(r.IntN(1500))*time.Millisecond, kind: simUpvote, who: r.IntN(len(sm.ids)), text: q})
			}
		}
	}
}

// publish copies the simulator's state into the session's rehearsal view.
func (sm *Simulator) publish() {
	sm.mu.Lock()
	joined, paused, speed := sm.stats.Joined, sm.paused, sm.speed
	sm.mu.Unlock()
	s := sm.s
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.rehearsal
	if v == nil {
		return
	}
	if v.Joined != joined || v.Paused != paused || v.Speed != speed {
		v.Joined, v.Paused, v.Speed = joined, paused, speed
		s.version++
	}
}

// genPuzzle draws participant i's progress on a puzzle: a crossword with
// most clues right (by ability), a bingo card with about half its squares
// marked and a claim when that makes a line, or up to five words found in
// a word search. Bingo and word search slides that take their terms from
// an earlier slide's answers are skipped (their cards and grids only
// exist in the live session).
func (sm *Simulator) genPuzzle(sl *model.Slide, r *rand.Rand, i int) (model.Answer, bool) {
	var a model.Answer
	switch sl.Type {
	case model.Crossword:
		a.Clues = map[string]string{}
		for _, o := range sl.Options {
			switch {
			case r.Float64() < sm.ability[i]:
				a.Clues[o.ID] = o.Match
			case r.Float64() < 0.5:
				a.Clues[o.ID] = clip(sm.bank.words[zipf(len(sm.bank.words), r)], model.MaxCrosswordLetters)
			}
		}
		return a, len(a.Clues) > 0
	case model.Bingo:
		if sl.PoolFrom != "" {
			return a, false
		}
		card := model.BingoCard(sl, sm.ids[i])
		marked := map[string]bool{}
		for _, id := range card {
			if id != "" && r.Float64() < 0.55 {
				a.Marks = append(a.Marks, id)
				marked[id] = true
			}
		}
		a.Bingo = sl.BingoMode == model.BingoBuzzword && model.BingoWon(sl, card, marked, nil)
		return a, true
	case model.WordSearch:
		if sl.WordGrid == nil || sl.PoolFrom != "" {
			return a, false
		}
		for _, w := range sl.WordGrid.Words {
			if len(a.Finds) < model.MaxFindsPerAnswer && r.Float64() < sm.ability[i] {
				a.Finds = append(a.Finds, model.GridFind{Row: w.Row, Col: w.Col, Row2: w.Row2, Col2: w.Col2})
			}
		}
		return a, len(a.Finds) > 0
	case model.Jigsaw:
		// Better players put more pieces in place; the best finish.
		a.Pieces, a.Turns = model.JigsawStart(sl, sm.ids[i])
		fix := len(a.Pieces)
		if r.Float64() > sm.ability[i] {
			fix = r.IntN(len(a.Pieces))
		}
		for slot := 0; slot < fix; slot++ {
			for j := range a.Pieces {
				if a.Pieces[j] == slot {
					a.Pieces[j], a.Pieces[slot] = a.Pieces[slot], a.Pieces[j]
					if a.Turns != nil {
						a.Turns[j], a.Turns[slot] = a.Turns[slot], 0
					}
					break
				}
			}
		}
		return a, true
	case model.Sudoku:
		// The givens and, by ability, the right digits; weaker players
		// leave cells empty or get some wrong.
		g := sl.Sudoku
		if g == nil {
			return a, false
		}
		good := r.Float64() < sm.ability[i]
		a.Cells = make([]int, len(g.Puzzle))
		for k := range a.Cells {
			switch {
			case g.Puzzle[k] != '0', good:
				a.Cells[k] = int(g.Solution[k] - '0')
			case r.Float64() < 0.6:
				a.Cells[k] = int(g.Solution[k] - '0')
			case r.Float64() < 0.3:
				a.Cells[k] = 1 + r.IntN(g.Size)
			}
		}
		return a, true
	case model.Nonogram:
		// The picture, by ability: weaker players leave cells open or
		// fill some wrong ones; empty cells are mostly left unmarked.
		if sl.NonoCells == "" {
			return a, false
		}
		good := r.Float64() < sm.ability[i]
		a.Cells = make([]int, len(sl.NonoCells))
		for k := range a.Cells {
			on := sl.NonoCells[k] == '1'
			switch {
			case on && (good || r.Float64() < 0.7):
				a.Cells[k] = model.NonoFilled
			case !on && !good && r.Float64() < 0.05:
				a.Cells[k] = model.NonoFilled
			case !on && r.Float64() < 0.3:
				a.Cells[k] = model.NonoMarked
			}
		}
		return a, true
	}
	return a, false
}

// puzzleStart returns the first answer of a puzzle played over time (a
// jigsaw's starting shuffle) and how long participant i then takes.
func (sm *Simulator) puzzleStart(sl *model.Slide, r *rand.Rand, i int) (model.Answer, time.Duration, bool) {
	switch sl.Type {
	case model.Jigsaw:
		var a model.Answer
		a.Pieces, a.Turns = model.JigsawStart(sl, sm.ids[i])
		n := len(a.Pieces)
		return a, time.Duration(float64(n) * (1.5 + 2.5*r.Float64()) * float64(time.Second)), n > 0
	case model.Sudoku:
		if sl.Sudoku == nil {
			return model.Answer{}, 0, false
		}
		g := sl.Sudoku
		a := model.Answer{Cells: make([]int, len(g.Puzzle))}
		blanks := 0
		for k := range a.Cells {
			a.Cells[k] = int(g.Puzzle[k] - '0')
			if a.Cells[k] == 0 {
				blanks++
			}
		}
		return a, time.Duration(float64(blanks) * (2 + 4*r.Float64()) * float64(time.Second)), true
	case model.Nonogram:
		if sl.NonoCells == "" {
			return model.Answer{}, 0, false
		}
		n := len(sl.NonoCells)
		return model.Answer{Cells: make([]int, n)}, time.Duration(float64(n) * (0.5 + r.Float64()) * float64(time.Second)), true
	}
	return model.Answer{}, 0, false
}
