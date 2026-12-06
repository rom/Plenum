package live

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/spread"
	"github.com/rom/plenum/internal/store"
)

// State is the presenter-controlled state of a session. It is persisted so
// a restart resumes exactly where the presenter was.
type State struct {
	// QAPinned is the Q&A question pinned to the top of every list ("now
	// answering"); only a visible question shows as pinned.
	QAPinned       string              `json:"qa_pinned,omitempty"`
	Active         bool                `json:"active"`
	SlideIndex     int                 `json:"slide_index"`
	ResultsVisible bool                `json:"results_visible"`
	Locked         bool                `json:"locked"`
	Revealed       bool                `json:"revealed"`
	Rounds         map[string]int      `json:"rounds,omitempty"`
	HiddenWords    map[string][]string `json:"hidden_words,omitempty"`
	QuizSlide      string              `json:"quiz_slide,omitempty"`
	QuizStart      int64               `json:"quiz_start,omitempty"`
	StartedAt      int64               `json:"started_at,omitempty"`
	// SlideAt is when the current slide opened and RevealAt when its
	// answer was revealed (server Unix ms, 0 when unknown): the anchors
	// devices schedule sound start times on (model.SoundStart).
	SlideAt  int64 `json:"slide_at,omitempty"`
	RevealAt int64 `json:"reveal_at,omitempty"`
	// MergeWords overrides a word cloud slide's merge_words setting;
	// Unmerged lists spellings the presenter split off a merged word.
	MergeWords map[string]bool     `json:"merge_words,omitempty"`
	Unmerged   map[string][]string `json:"unmerged,omitempty"`
	// Teams maps participant ids to their quiz team (team play).
	Teams map[string]string `json:"teams,omitempty"`
	// Voting timer of the current slide (see timer.go).
	TimerSlide     string `json:"timer_slide,omitempty"`
	TimerRunning   bool   `json:"timer_running,omitempty"`
	TimerDeadline  int64  `json:"timer_deadline,omitempty"`
	TimerRemaining int64  `json:"timer_remaining,omitempty"`
	TimerExpired   bool   `json:"timer_expired,omitempty"`
	// RemoteKey is the secret generation of phone remote links; rotating
	// it revokes every link issued before. Never sent to clients.
	RemoteKey string `json:"remote_key,omitempty"`
	// Video playback on the big screen (see media.go): the slide, whether
	// it plays, the position in seconds at VideoAt (Unix ms) and a counter
	// bumped on every jump.
	VideoSlide   string  `json:"video_slide,omitempty"`
	VideoPlaying bool    `json:"video_playing,omitempty"`
	VideoPos     float64 `json:"video_pos,omitempty"`
	VideoAt      int64   `json:"video_at,omitempty"`
	VideoSeq     int     `json:"video_seq,omitempty"`
	// EmbedKey is the secret generation of embed links (see embed.go).
	EmbedKey string `json:"embed_key,omitempty"`
	// JoinQR shows the join QR code full screen on the big screen.
	JoinQR bool `json:"join_qr,omitempty"`
	// Interstitial is a start, pause or end screen the presenter shows
	// over the deck; BreakSlide and BreakUntil (Unix ms) are the break of
	// the current pause slide (see special.go).
	Interstitial *Interstitial `json:"interstitial,omitempty"`
	BreakSlide   string        `json:"break_slide,omitempty"`
	BreakUntil   int64         `json:"break_until,omitempty"`
	// SpreadScreen also shows the spread of the answers on the big
	// screens (the presenter console shows it on its own toggle).
	SpreadScreen bool `json:"spread_screen,omitempty"`
	// RepliesSlide, RepliesTop and RepliesZoom are the big screen's view
	// of the current slide's reply list (open text, reflections, notes,
	// Q&A): the index of the first reply shown and the zoomed reply
	// (replyview.go). Navigation clears them. Sent as the frame's
	// "replies", never as they are.
	RepliesSlide string `json:"replies_slide,omitempty"`
	RepliesTop   int    `json:"replies_top,omitempty"`
	RepliesZoom  string `json:"replies_zoom,omitempty"`
	// SoundMuted silences the big screen; PhonesMuted tells phones to
	// stop playing sound (see sound.go in model).
	SoundMuted  bool `json:"sound_muted,omitempty"`
	PhonesMuted bool `json:"phones_muted,omitempty"`
	// EffectsOff turns the slides' visual effects off on every screen and
	// phone (see model.SlideEffect); a session starts with the
	// presentation's effects_off setting.
	EffectsOff bool `json:"effects_off,omitempty"`
	// EffectPlay is the effect the presenter last played on demand
	// ("Play effect now", see effects.go).
	EffectPlay *EffectPlay `json:"effect_play,omitempty"`
	// QuizSeed keys the opaque ids and shuffled order of quiz items
	// (order and matching quizzes). Never sent to clients.
	QuizSeed string `json:"quiz_seed,omitempty"`
	// Phases holds the phase of prediction ("reflect" once revealed) and
	// before/after ("after") slides by slide id; absent is the first
	// phase.
	Phases map[string]string `json:"phases,omitempty"`
	// Puzzles holds the live state of puzzle slides by slide id (see
	// puzzles.go).
	Puzzles map[string]*PuzzleState `json:"puzzles,omitempty"`
	// Forward is where this presentation's audience went when the
	// presenter followed a link away (see links.go); phones move on
	// while the presentation is stopped. LinkStack is the way back to
	// the presentations the presenter came from.
	Forward   *LinkTarget `json:"forward,omitempty"`
	LinkStack []LinkFrame `json:"link_stack,omitempty"`
	// Reactions counts the reactions of this run by slide id and emoji
	// (see React): the presenter console shows the running totals of the
	// current slide. Resetting a slide (or all) clears them.
	Reactions map[string]map[string]int `json:"reactions,omitempty"`
}

func (st *State) normalize(slides int) {
	if st.SlideIndex >= slides {
		st.SlideIndex = slides - 1
	}
	if st.SlideIndex < 0 {
		st.SlideIndex = 0
	}
	if st.Rounds == nil {
		st.Rounds = map[string]int{}
	}
	if st.HiddenWords == nil {
		st.HiddenWords = map[string][]string{}
	}
	if st.MergeWords == nil {
		st.MergeWords = map[string]bool{}
	}
	if st.Unmerged == nil {
		st.Unmerged = map[string][]string{}
	}
	if st.Teams == nil {
		st.Teams = map[string]string{}
	}
	if st.Phases == nil {
		st.Phases = map[string]string{}
	}
	if st.Puzzles == nil {
		st.Puzzles = map[string]*PuzzleState{}
	}
	if st.QuizSeed == "" {
		st.QuizSeed = newRemoteKey()
	}
}

type participant struct {
	nickname string
	avatar   string // library avatar id ("" none, see avatars.go)
	joined   int64
	lastSeen int64
	keys     []*keyRec // recent answer keys (durable.go)
	// countdowns are the participant's own countdowns on self-paced
	// slides, by slide id (timer.go); a cache of countdown_starts.
	countdowns map[string]*countdownStart
	// ahead holds the self-paced questions handed out to the participant
	// (their read-ahead window, see ahead.go), by slide id. Kept in memory
	// only; rebuilt from their answers after a restart.
	ahead map[string]bool
}

type question struct {
	q       store.Question
	votes   map[string]bool
	labels  []string
	replies []*store.QAReply
}

// Audience selects which view a subscriber receives.
type Audience int

// Audiences.
const (
	AudienceParticipant Audience = iota
	AudiencePresenter
)

// Subscriber receives serialized snapshots. C has capacity one and always
// holds the most recent frame; frames are never queued up behind a slow
// client.
type Subscriber struct {
	C        chan []byte
	audience Audience
	closed   bool
	reason   CloseReason
}

// CloseReason says why a subscriber's channel was closed.
type CloseReason int

// Close reasons.
const (
	// CloseEnded: the session ended (presentation deleted, or the node
	// stopped in single-node mode): clients are told "bye".
	CloseEnded CloseReason = iota
	// CloseRestart: the session moves to another node (cluster shutdown,
	// lease lost, owner gone): clients reconnect without "bye".
	CloseRestart
)

// Reason is valid once C is closed.
func (sub *Subscriber) Reason() CloseReason { return sub.reason }

// close closes C once with a reason. Callers serialise access.
func (sub *Subscriber) close(r CloseReason) {
	if !sub.closed {
		sub.closed = true
		sub.reason = r
		close(sub.C)
	}
}

// FrameSource delivers frames: a local Session, or a Relay of the frames
// of a session that runs on another node (cluster mode).
type FrameSource interface {
	Subscribe(a Audience) *Subscriber
	Unsubscribe(sub *Subscriber)
}

// Session is the live state of one presentation.
type Session struct {
	m *Manager
	// code is the join code the manager indexes the session by. It
	// changes only through SetCode (guarded by m.mu).
	code string
	// joinURL is what the big screen's QR code encodes (see joincode.go).
	joinURL string

	// saveMu orders state saves, so an older snapshot never overwrites a
	// newer one (other nodes read the saved state, e.g. link keys).
	saveMu sync.Mutex

	mu           sync.Mutex
	pres         *model.Presentation
	state        State
	slides       map[string]*slideData
	participants map[string]*participant
	questions    map[string]*question
	qOrder       []string
	subs         map[*Subscriber]struct{}
	online       int
	reactions    map[string]int
	version      uint64
	sentVersion  uint64
	stateDirty   bool
	lastActivity time.Time
	discarded    bool
	idem         idemCache
	teamSize     map[string]int
	labels       []store.QALabel // Q&A labels (see qa.go)
	qaWindowSeen int             // last Q&A opening-hours state + 2
	// overlay is an aggregate the presenter put on the big screen (see
	// overlay.go); never persisted.
	overlay *Overlay
	// rehearsal marks a sandbox session (rehearsal.go); nil for real
	// sessions.
	rehearsal *RehearsalView
	// cohosts and activity: co-host presence and recent actions
	// (cohost.go); never persisted.
	cohosts  map[string]*cohostSeen
	activity []CohostActivity

	// Cluster mode (see cluster.go). leaseUntil is the local fencing
	// deadline (Unix ns): no state is persisted and no request served
	// after it unless a renewal moves it.
	leaseUntil atomic.Int64
	acquiredAt time.Time
	remote     map[string]*remoteInterest
	remoteOn   int // participants streaming through other nodes
}

func newSession(m *Manager, p *model.Presentation) *Session {
	return &Session{
		m: m, pres: p, code: p.Code,
		slides: map[string]*slideData{}, participants: map[string]*participant{},
		questions: map[string]*question{}, subs: map[*Subscriber]struct{}{},
		reactions: map[string]int{}, lastActivity: m.now(), version: 1,
		idem: idemCache{max: m.cfg.IdempotencyKeys()}, teamSize: map[string]int{},
	}
}

func (s *Session) restore(r *store.Results) {
	for _, p := range r.Participants {
		s.participants[p.ID] = &participant{nickname: p.Nickname, avatar: model.AvatarID(p.Avatar), joined: p.CreatedAt}
	}
	s.catchUpRounds(r)
	for i := range r.Responses {
		resp := r.Responses[i]
		if resp.Round != s.state.Rounds[resp.SlideID] {
			continue
		}
		s.data(resp.SlideID).responses[resp.ParticipantID] = &resp
	}
	for i := range r.Entries {
		e := r.Entries[i]
		if e.Round != s.state.Rounds[e.SlideID] {
			continue
		}
		s.data(e.SlideID).addEntry(&e)
	}
	for _, q := range r.Questions {
		s.questions[q.ID] = &question{q: q, votes: map[string]bool{}}
		s.qOrder = append(s.qOrder, q.ID)
	}
	for _, v := range r.Votes {
		if q, ok := s.questions[v.QuestionID]; ok {
			q.votes[v.ParticipantID] = true
		}
	}
	for i := range r.Replies {
		if q, ok := s.questions[r.Replies[i].QuestionID]; ok {
			q.replies = append(q.replies, &r.Replies[i])
		}
	}
	s.labels = append(s.labels, r.Labels...)
	for _, l := range r.LabelLinks {
		if q, ok := s.questions[l.QuestionID]; ok {
			q.labels = append(q.labels, l.LabelID)
		}
	}
	if len(r.Participants) == 0 {
		// Results were erased (or nobody ever joined): reactions belong to
		// the erased run.
		s.state.Reactions = nil
	}
	s.restoreKeys(r.Keys)
	s.restoreCountdowns(r.Countdowns)
	s.restoreTeams()
}

// catchUpRounds repairs a presenter state that is older than the stored
// answers. State is saved every persist_interval, answers on their own
// schedule (at once in durable mode), so after a crash an answer can be
// stored in a round that the saved state does not know yet ("reset
// results" just before the crash). Rounds only grow, so a stored answer in
// a later round proves the reset happened: adopt it, so saved answers are
// never hidden.
func (s *Session) catchUpRounds(r *store.Results) {
	seen := func(slide string, round int) {
		if round > s.state.Rounds[slide] {
			s.state.Rounds[slide] = round
			s.stateDirty = true
		}
	}
	for _, x := range r.Responses {
		seen(x.SlideID, x.Round)
	}
	for _, e := range r.Entries {
		seen(e.SlideID, e.Round)
	}
}

// data returns the slide data for the current round, creating it. Caller
// holds s.mu.
func (s *Session) data(slideID string) *slideData {
	round := s.state.Rounds[slideID]
	d, ok := s.slides[slideID]
	if !ok || d.round != round {
		d = newSlideData(round)
		s.slides[slideID] = d
	}
	return d
}

// touch marks the session changed. Caller holds s.mu.
func (s *Session) touch(stateChanged bool) {
	s.version++
	s.lastActivity = s.m.now()
	if stateChanged {
		s.stateDirty = true
	}
}

func (s *Session) current() *model.Slide {
	if len(s.pres.Slides) == 0 {
		return nil
	}
	return &s.pres.Slides[s.state.SlideIndex]
}

// ID returns the presentation id.
func (s *Session) ID() string { return s.pres.ID }

// Presentation returns a copy of the presentation metadata (code, title,
// settings) and slide list currently used by the session.
func (s *Session) Presentation() model.Presentation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.pres
}

// Archived reports whether the presentation is archived (closed to the
// audience).
func (s *Session) Archived() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pres.Archived
}

// State returns a copy of the presenter state.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// UpdatePresentation swaps in an edited presentation (slides added,
// removed, reordered or retitled) without losing answers.
func (s *Session) UpdatePresentation(p *model.Presentation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var curID string
	if c := s.current(); c != nil {
		curID = c.ID
	}
	// The join code changes only through SetCode: an edit saved from an
	// older copy must not bring back the previous code.
	p.Code = s.pres.Code
	s.pres = p
	if _, idx := p.SlideByID(curID); idx >= 0 {
		s.state.SlideIndex = idx
	}
	s.state.normalize(len(p.Slides))
	s.syncTimer()
	s.touch(true)
}

// Subscribe registers a subscriber. The first frame is delivered
// immediately.
func (s *Session) Subscribe(a Audience) *Subscriber {
	sub := &Subscriber{C: make(chan []byte, 1), audience: a}
	s.mu.Lock()
	s.subs[sub] = struct{}{}
	if a == AudienceParticipant {
		s.online++
	}
	s.version++ // presenters see the new online count
	frame := s.frame(a)
	s.mu.Unlock()
	s.m.subscribers.Add(1)
	sub.C <- frame
	return sub
}

// Unsubscribe removes a subscriber.
func (s *Session) Unsubscribe(sub *Subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[sub]; !ok {
		return
	}
	delete(s.subs, sub)
	if sub.audience == AudienceParticipant {
		s.online--
	}
	s.version++
	s.m.subscribers.Add(-1)
}

func (s *Session) closeSubscribers(r CloseReason) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range s.subs {
		sub.close(r)
		delete(s.subs, sub)
		s.m.subscribers.Add(-1)
	}
	s.online = 0
}

// deliver replaces any unread frame with the new one. Caller holds s.mu.
func (s *Session) deliver(sub *Subscriber, frame []byte) {
	if sub.closed {
		return
	}
	select {
	case sub.C <- frame:
	default:
		select {
		case <-sub.C:
			s.m.dropped.Add(1)
		default:
		}
		select {
		case sub.C <- frame:
		default:
		}
	}
}

// tick broadcasts a new snapshot if anything changed.
//
// In cluster mode the frames of audiences that other nodes relay are also
// published on the bus (still one serialization per audience).
func (s *Session) tick() {
	s.mu.Lock()
	s.autoReveal()
	s.autoExpire()
	s.autoQAWindow()
	s.autoCohostExpire()
	var remote [3]bool
	anyRemote := false
	if len(s.remote) > 0 {
		remote, anyRemote = s.remoteAudiences()
	}
	if s.version == s.sentVersion || (len(s.subs) == 0 && !anyRemote) {
		s.sentVersion = s.version
		s.mu.Unlock()
		return
	}
	s.sentVersion = s.version
	var frames [3][]byte // one serialization per audience
	for sub := range s.subs {
		if frames[sub.audience] == nil {
			frames[sub.audience] = s.frame(sub.audience)
		}
		s.deliver(sub, frames[sub.audience])
	}
	for a, on := range remote {
		if on && frames[a] == nil {
			frames[a] = s.frame(Audience(a))
		}
	}
	for k := range s.reactions {
		delete(s.reactions, k)
	}
	s.m.broadcasts.Add(1)
	id := s.pres.ID
	s.mu.Unlock()
	for a, on := range remote {
		if on {
			s.m.cl.publishFrame(id, Audience(a), frames[a])
		}
	}
}

var heartbeatFrame = []byte(`{"type":"ping"}`)

func (s *Session) heartbeat() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range s.subs {
		select {
		case sub.C <- heartbeatFrame:
		default: // a real frame is pending; that is heartbeat enough
		}
	}
}

// autoReveal shows quiz results once the timer has run out. Caller holds
// s.mu.
func (s *Session) autoReveal() {
	cur := s.current()
	if cur == nil || cur.Type != model.Quiz || s.state.Revealed || s.state.QuizSlide != cur.ID {
		return
	}
	deadline := s.state.QuizStart + int64(cur.TimeLimit)*1000
	if s.m.now().UnixMilli() >= deadline {
		s.state.Revealed = true
		s.state.ResultsVisible = true
		// The reveal happened at the deadline, even if noticed later.
		s.state.RevealAt = deadline
		s.touch(true)
	}
}

func (s *Session) persistState(force bool) {
	if s.m.cl != nil && !s.leaseValid() {
		return // fenced: the lease may belong to another node by now
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.Lock()
	if (!s.stateDirty && !force) || s.discarded {
		s.mu.Unlock()
		return
	}
	raw, _ := json.Marshal(s.state)
	s.stateDirty = false
	id := s.pres.ID
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.m.store.SaveLiveState(ctx, id, raw); err != nil {
		s.m.log.Error("saving live state failed", "presentation", id, "err", err)
		s.mu.Lock()
		s.stateDirty = true
		s.mu.Unlock()
	}
}

// nickname returns the display name of a participant. Caller holds s.mu.
func (s *Session) nickname(pid string) string {
	if p, ok := s.participants[pid]; ok && p.nickname != "" {
		return p.nickname
	}
	return FunName(pid)
}

// scores sums quiz points per participant for current rounds. Caller holds
// s.mu.
func (s *Session) scores() map[string]int {
	out := map[string]int{}
	for _, sl := range s.pres.Slides {
		if sl.Type != model.Quiz && !(sl.Type.IsPuzzle() && sl.Points > 0) {
			continue
		}
		d, ok := s.slides[sl.ID]
		if !ok || d.round != s.state.Rounds[sl.ID] {
			continue
		}
		for pid, r := range d.responses {
			out[pid] += r.Score
		}
	}
	return out
}

func hiddenSet(words []string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// results computes the results of a slide. Caller holds s.mu.
func (s *Session) results(sl *model.Slide, audience bool) *Results {
	if sl.Type == model.Leaderboard {
		return &Results{SlideID: sl.ID, Type: sl.Type, Leaderboard: leaderboard(s.scores(), s.nickname, s.avatarFor(), 10), Teams: s.teams()}
	}
	if !sl.Type.Interactive() {
		return nil
	}
	reveal := (sl.Type != model.Quiz && sl.Type != model.Number && sl.Type != model.Slider && sl.Type != model.Prediction) || s.revealedState(sl)
	d := s.data(sl.ID)
	r := tally(sl, d, hiddenSet(s.state.HiddenWords[sl.ID]), reveal, audience)
	s.exerciseResults(sl, d, r, reveal || (!audience && sl.Type == model.Quiz), audience)
	if sl.Type.IsPuzzle() {
		s.puzzleResults(sl, d, r)
	}
	s.moderateForm(r, audience)
	s.moderateQuestion(r, audience)
	s.groupWords(sl, r, audience)
	groupReplies(sl, d, r, audience)
	if !audience {
		r.Spread = spreadOf(sl, d, s.minGroup())
	}
	return r
}

// spreadOf computes the spread of the current round's answers.
func spreadOf(sl *model.Slide, d *slideData, minGroup int) *spread.Result {
	if !spread.Supported(sl) {
		return nil
	}
	answers := make([]model.Answer, 0, len(d.responses))
	for _, r := range d.responses { // order does not matter
		answers = append(answers, r.Answer)
	}
	return spread.Compute(sl, answers, minGroup)
}
