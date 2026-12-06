package live

// Rehearsal and demo runs: a presentation played to a simulated audience
// (simulate.go) without touching real data.
//
// Isolation is structural. A Sandbox owns its own Manager whose Store is
// a memStore: it hands out the run's in-memory copy of the presentation,
// loads no state and no results, and discards every write. The sandbox
// has no reference to the database at all, so nothing a run does (synthetic
// answers, real phones that join the rehearsal, Q&A, reactions) can reach
// responses, text_entries, qa_questions, participants or answer_keys, and
// every result, export and analytics path, which reads the database, sees
// nothing. The run's copy also has its own id and join code: the session
// is keyed apart from the real live session of the same presentation
// (which can run at the same time), participant tokens are signed for the
// run id and are useless anywhere else, and ending the run forgets it.
//
// Runs are node-local: they live in the memory of the node that started
// them and die with it (see docs/ARCHITECTURE.md for cluster routing).

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

// Mode says what a sandbox run is for.
type Mode string

// Run modes.
const (
	ModeRehearsal Mode = "rehearsal"
	ModeDemo      Mode = "demo"
)

// Sandbox errors.
var (
	ErrSandboxBusy = errors.New("too many simulated participants on this server, try fewer or later")
	ErrSandboxRuns = errors.New("too many rehearsals are running on this server, try again later")
)

// SandboxConfig limits the sandbox of one node.
type SandboxConfig struct {
	// Engine is the base engine configuration (intervals, limits). The
	// sandbox always runs single-node, fast receipts and its own store.
	Engine Config
	// MaxSynthetic bounds the simulated participants of all runs on the
	// node together; MaxPerRun those of one run.
	MaxSynthetic int
	MaxPerRun    int
	// MaxRuns bounds concurrent runs on the node.
	MaxRuns int
	// MaxDuration ends a run automatically.
	MaxDuration time.Duration
	// RealJoiners is how many real phones may join one run (negative:
	// DefaultSandboxJoiners).
	RealJoiners int
	// Tick is the simulator step (default 100ms).
	Tick time.Duration
}

// Sandbox defaults.
const (
	DefaultSandboxSynthetic = 2000
	DefaultSandboxPerRun    = 500
	DefaultSandboxRuns      = 20
	DefaultSandboxDuration  = 4 * time.Hour
	DefaultSandboxJoiners   = 50
)

func (c *SandboxConfig) normalize() {
	if c.MaxSynthetic <= 0 {
		c.MaxSynthetic = DefaultSandboxSynthetic
	}
	if c.MaxPerRun <= 0 {
		c.MaxPerRun = DefaultSandboxPerRun
	}
	if c.MaxRuns <= 0 {
		c.MaxRuns = DefaultSandboxRuns
	}
	if c.MaxDuration <= 0 {
		c.MaxDuration = DefaultSandboxDuration
	}
	if c.RealJoiners < 0 {
		c.RealJoiners = DefaultSandboxJoiners
	}
	if c.Tick <= 0 {
		c.Tick = 100 * time.Millisecond
	}
}

// memStore is the sandbox's only "persistence": presentation copies in
// memory, nothing loaded, every write discarded (and counted for tests).
type memStore struct {
	mu        sync.Mutex
	pres      map[string]*model.Presentation
	discarded atomic.Int64
}

func (m *memStore) GetPresentation(_ context.Context, id string) (*model.Presentation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pres[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	c := *p
	c.Slides = append([]model.Slide(nil), p.Slides...)
	return &c, nil
}

func (m *memStore) LoadLiveState(context.Context, string) ([]byte, error) {
	return nil, store.ErrNotFound
}
func (m *memStore) SaveLiveState(context.Context, string, []byte) error { return nil }
func (m *memStore) LoadResults(context.Context, string) (*store.Results, error) {
	return &store.Results{}, nil
}
func (m *memStore) Apply(_ context.Context, ops []store.Op) error {
	m.discarded.Add(int64(len(ops)))
	return nil
}

// RehearsalView describes a sandbox run in presenter and screen frames.
type RehearsalView struct {
	Mode      Mode    `json:"mode"`
	ID        string  `json:"id"`
	Synthetic int     `json:"synthetic"`
	Joined    int     `json:"joined"`
	Paused    bool    `json:"paused"`
	Speed     float64 `json:"speed"`
	Skill     float64 `json:"skill"`
	AllowJoin bool    `json:"allow_join"`
	ExpiresAt int64   `json:"expires_at"`
	// PresentationID is the real presentation (presenter frames only).
	PresentationID string `json:"presentation_id,omitempty"`
}

// Run is one rehearsal or demo run.
type Run struct {
	ID             string
	Code           string
	PresentationID string
	Owner          string
	Mode           Mode
	AllowJoin      bool
	Started        time.Time
	Expires        time.Time
	sess           *Session
	sim            *Simulator
}

// Session returns the run's sandbox session.
func (r *Run) Session() *Session { return r.sess }

// Simulator returns the run's simulated audience.
func (r *Run) Simulator() *Simulator { return r.sim }

// StartOptions describe a new run.
type StartOptions struct {
	// Presentation is the real presentation; the run plays a copy.
	Presentation *model.Presentation
	Mode         Mode
	Owner        string
	// Code is the run's join code (chosen by the caller so it differs
	// from every real code); AllowJoin lets real phones use it.
	Code      string
	AllowJoin bool
	Sim       SimOptions
}

// Sandbox runs rehearsals and demos on one node.
type Sandbox struct {
	cfg SandboxConfig
	st  *memStore
	m   *Manager
	now func() time.Time

	mu        sync.Mutex
	runs      map[string]*Run
	codes     map[string]string
	synthetic int

	stop chan struct{}
	done chan struct{}
	once sync.Once
	// OnTick is called with every run on each step (cluster mode keeps
	// the real presentation's lease alive with it). Set before use.
	OnTick func(*Run)
	// OnExpire is called when a run ends because it ran too long.
	OnExpire func(*Run, *Summary)
}

// NewSandbox starts a node's sandbox. Its engine never has a database.
func NewSandbox(cfg SandboxConfig, filter *moderation.Filter, log *slog.Logger) *Sandbox {
	cfg.normalize()
	ec := cfg.Engine
	ec.Cluster = nil
	ec.Durability = DurabilityFast
	ec.MaxParticipants = cfg.MaxPerRun + cfg.RealJoiners
	ec.IdleUnloadAfter = cfg.MaxDuration + time.Hour
	if ec.BroadcastInterval <= 0 {
		ec.BroadcastInterval = 250 * time.Millisecond
	}
	if ec.HeartbeatInterval <= 0 {
		ec.HeartbeatInterval = 20 * time.Second
	}
	if ec.PersistInterval <= 0 {
		ec.PersistInterval = 2 * time.Second
	}
	if ec.MaxOpenTextPerSlide <= 0 {
		ec.MaxOpenTextPerSlide = 5000
	}
	if ec.MaxQuestionsPerSession <= 0 {
		ec.MaxQuestionsPerSession = 2000
	}
	ec.QueueCapacity = 4096
	st := &memStore{pres: map[string]*model.Presentation{}}
	b := &Sandbox{
		cfg: cfg, st: st, m: NewManager(ec, st, filter, log), now: time.Now,
		runs: map[string]*Run{}, codes: map[string]string{},
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	go b.loop()
	return b
}

// Config returns the effective limits.
func (b *Sandbox) Config() SandboxConfig { return b.cfg }

// Discarded counts writes the sandbox engine threw away (tests).
func (b *Sandbox) Discarded() int64 {
	b.m.Flush()
	return b.st.discarded.Load()
}

// Close ends every run.
func (b *Sandbox) Close() {
	b.once.Do(func() {
		close(b.stop)
		<-b.done
		b.mu.Lock()
		ids := make([]string, 0, len(b.runs))
		for id := range b.runs {
			ids = append(ids, id)
		}
		b.mu.Unlock()
		for _, id := range ids {
			b.End(id)
		}
		b.m.Close()
	})
}

func (b *Sandbox) loop() {
	defer close(b.done)
	t := time.NewTicker(b.cfg.Tick)
	defer t.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
			b.Step(b.now())
		}
	}
}

// Step advances every run to now and ends expired runs.
func (b *Sandbox) Step(now time.Time) {
	for _, r := range b.List() {
		if now.After(r.Expires) {
			if sum := b.End(r.ID); sum != nil && b.OnExpire != nil {
				b.OnExpire(r, sum)
			}
			continue
		}
		r.sim.Advance(now)
		if b.OnTick != nil {
			b.OnTick(r)
		}
	}
}

// List returns the current runs ordered by start.
func (b *Sandbox) List() []*Run {
	b.mu.Lock()
	out := make([]*Run, 0, len(b.runs))
	for _, r := range b.runs {
		out = append(out, r)
	}
	b.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].Started.Before(out[j].Started) || out[i].Started.Equal(out[j].Started) && out[i].ID < out[j].ID
	})
	return out
}

// Synthetic returns the simulated participants of all runs.
func (b *Sandbox) Synthetic() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.synthetic
}

// CodeTaken reports whether a run uses a join code.
func (b *Sandbox) CodeTaken(code string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range b.runs {
		if r.Code == code {
			return true
		}
	}
	return false
}

// Start begins a run: a copy of the presentation under a new id, started
// at its first slide, with a simulated audience.
func (b *Sandbox) Start(ctx context.Context, o StartOptions) (*Run, error) {
	if o.Mode != ModeRehearsal && o.Mode != ModeDemo {
		return nil, ErrBadAction
	}
	o.Sim.normalize()
	if o.Sim.Participants > b.cfg.MaxPerRun {
		return nil, &model.ValidationError{Field: "participants", Message: "too many simulated participants"}
	}
	raw, err := json.Marshal(o.Presentation)
	if err != nil {
		return nil, err
	}
	var p model.Presentation
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	id := o.Presentation.ID + "-" + model.NewID()
	p.ID, p.Code, p.Archived = id, o.Code, false
	// No real-world gates in a rehearsal: exam mode, binding votes,
	// opening hours and catalogue draws apply to the real session only.
	p.Settings.ParticipantAccess, p.Settings.AccessDomains, p.Settings.AccessGroups = "", nil, nil
	p.Settings.DurableAnswers = false
	p.Settings.QAOpensAt, p.Settings.QAClosesAt, p.Settings.QAPublishFollowup = "", "", false
	p.Settings.Draw = nil

	b.mu.Lock()
	switch {
	case len(b.runs) >= b.cfg.MaxRuns:
		b.mu.Unlock()
		return nil, ErrSandboxRuns
	case b.synthetic+o.Sim.Participants > b.cfg.MaxSynthetic:
		b.mu.Unlock()
		return nil, ErrSandboxBusy
	}
	b.synthetic += o.Sim.Participants
	b.mu.Unlock()
	release := func() {
		b.mu.Lock()
		b.synthetic -= o.Sim.Participants
		b.mu.Unlock()
	}

	b.st.mu.Lock()
	b.st.pres[id] = &p
	b.st.mu.Unlock()
	sess, err := b.m.Get(ctx, id)
	if err != nil {
		release()
		b.forget(id)
		return nil, err
	}
	now := b.now()
	r := &Run{ID: id, Code: o.Code, PresentationID: o.Presentation.ID, Owner: o.Owner, Mode: o.Mode,
		AllowJoin: o.AllowJoin, Started: now, Expires: now.Add(b.cfg.MaxDuration), sess: sess}
	sess.mu.Lock()
	sess.rehearsal = &RehearsalView{Mode: o.Mode, ID: id, Synthetic: o.Sim.Participants, Speed: o.Sim.Speed,
		Skill: o.Sim.Skill, AllowJoin: o.AllowJoin, ExpiresAt: r.Expires.UnixMilli(), PresentationID: o.Presentation.ID}
	sess.mu.Unlock()
	if len(p.Slides) > 0 {
		if err := sess.Control(Control{Action: "start"}); err != nil {
			release()
			b.forget(id)
			return nil, err
		}
	}
	r.sim = newSimulator(sess, o.Sim)
	b.mu.Lock()
	b.runs[id] = r
	if o.AllowJoin && o.Code != "" {
		b.codes[o.Code] = id
	}
	b.mu.Unlock()
	return r, nil
}

func (b *Sandbox) forget(id string) {
	b.m.Discard(id)
	b.st.mu.Lock()
	delete(b.st.pres, id)
	b.st.mu.Unlock()
}

// Get returns a run by id, or nil.
func (b *Sandbox) Get(id string) *Run {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.runs[id]
}

// ByCode returns the session of a run that real phones may join, or nil.
func (b *Sandbox) ByCode(code string) *Session {
	if code == "" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if id, ok := b.codes[code]; ok {
		if r := b.runs[id]; r != nil {
			return r.sess
		}
	}
	return nil
}

// End stops a run and forgets everything about it. It returns the
// summary, computed just before the data is dropped (nil if there was no
// such run).
func (b *Sandbox) End(id string) *Summary {
	b.mu.Lock()
	r := b.runs[id]
	if r == nil {
		b.mu.Unlock()
		return nil
	}
	delete(b.runs, id)
	delete(b.codes, r.Code)
	b.synthetic -= r.sim.opt.Participants
	b.mu.Unlock()
	sum := r.Summary(b.now())
	b.forget(id)
	return sum
}

// SlideSummary is one slide in a run summary.
type SlideSummary struct {
	Index        int             `json:"index"`
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Type         model.SlideType `json:"type"`
	Seconds      float64         `json:"seconds"`
	Responses    int             `json:"responses"`
	Interactions int             `json:"interactions"`
	// Planned is the slide's countdown or quiz time limit in seconds (0:
	// none); Hidden marks a hidden slide.
	Planned int  `json:"planned,omitempty"`
	Hidden  bool `json:"hidden,omitempty"`
	// Mini is a small result of the slide's answers: the most chosen
	// options or words (at most MaxMiniResult).
	Mini []MiniItem `json:"mini,omitempty"`
}

// MiniItem is one line of a slide's small result in a run summary.
type MiniItem struct {
	Label   string `json:"label"`
	Count   int    `json:"count"`
	Correct bool   `json:"correct,omitempty"`
}

// MaxMiniResult bounds the lines of a slide's small result.
const MaxMiniResult = 4

// MaxSummaryLeaders is the size of the leaderboard sample in a summary.
const MaxSummaryLeaders = 5

// miniResult condenses a slide's results for the summary. Caller holds
// s.mu.
func (s *Session) miniResult(sl *model.Slide) []MiniItem {
	if !sl.Type.Interactive() {
		return nil
	}
	r := s.results(sl, false)
	if r == nil {
		return nil
	}
	var out []MiniItem
	if len(r.Options) > 0 {
		opts := append([]OptionResult(nil), r.Options...)
		sort.SliceStable(opts, func(i, j int) bool { return opts[i].Count > opts[j].Count })
		for _, o := range opts {
			if len(out) == MaxMiniResult || o.Count == 0 {
				break
			}
			label := o.Label
			if label == "" {
				label = o.Alt
			}
			out = append(out, MiniItem{Label: label, Count: o.Count, Correct: o.Correct})
		}
		return out
	}
	for _, w := range r.Words {
		if len(out) == MaxMiniResult {
			break
		}
		out = append(out, MiniItem{Label: w.Text, Count: w.Count})
	}
	return out
}

// Summary is what a run leaves behind for the presenter: timing and
// interaction per slide. It is shown once and not stored.
type Summary struct {
	Mode             Mode           `json:"mode"`
	Seconds          float64        `json:"seconds"`
	Synthetic        int            `json:"synthetic"`
	RealParticipants int            `json:"real_participants"`
	Stats            SimStats       `json:"stats"`
	Slides           []SlideSummary `json:"slides"`
	// Busiest lists up to three slide ids with the most interaction.
	Busiest []string `json:"busiest"`
	// Leaders is a sample of the quiz leaderboard (top MaxSummaryLeaders,
	// with avatars when the presentation asks for them); empty without a
	// quiz.
	Leaders []LeaderEntry `json:"leaders,omitempty"`
}

// Summary computes the run summary at now.
func (r *Run) Summary(now time.Time) *Summary {
	sm := r.sim
	sm.mu.Lock()
	stats := sm.stats
	per := make(map[string]simSlideStat, len(sm.perSlide))
	for k, v := range sm.perSlide {
		per[k] = *v
	}
	synthetic := map[string]bool{}
	for i, id := range sm.ids {
		if sm.joined[i] {
			synthetic[id] = true
		}
	}
	sm.mu.Unlock()
	s := r.sess
	s.mu.Lock()
	out := &Summary{Mode: r.Mode, Seconds: now.Sub(r.Started).Seconds(), Synthetic: len(synthetic), Stats: stats}
	for pid := range s.participants {
		if !synthetic[pid] {
			out.RealParticipants++
		}
	}
	for i := range s.pres.Slides {
		sl := &s.pres.Slides[i]
		ps := SlideSummary{Index: i, ID: sl.ID, Title: sl.Title, Type: sl.Type, Seconds: per[sl.ID].seconds, Planned: sl.Timer, Hidden: sl.Hidden}
		if sl.Type == model.Quiz {
			ps.Planned = sl.TimeLimit
		}
		if d, ok := s.slides[sl.ID]; ok {
			ps.Responses = d.respondents()
			if ps.Responses > 0 {
				ps.Mini = s.miniResult(sl)
			}
		}
		if sl.Type == model.Quiz && out.Leaders == nil {
			out.Leaders = leaderboard(s.scores(), s.nickname, s.avatarFor(), MaxSummaryLeaders)
		}
		ps.Interactions = max(ps.Responses, per[sl.ID].interactions)
		out.Slides = append(out.Slides, ps)
	}
	s.mu.Unlock()
	busy := append([]SlideSummary(nil), out.Slides...)
	sort.SliceStable(busy, func(i, j int) bool { return busy[i].Interactions > busy[j].Interactions })
	for _, x := range busy {
		if len(out.Busiest) == 3 || x.Interactions == 0 {
			break
		}
		out.Busiest = append(out.Busiest, x.ID)
	}
	return out
}

// Rehearsal returns the run mode of a sandbox session ("" for a real one).
func (s *Session) Rehearsal() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rehearsal == nil {
		return ""
	}
	return s.rehearsal.Mode
}
