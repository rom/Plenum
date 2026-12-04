// Package live is Plenum's realtime engine.
//
// Each running presentation has exactly one in-memory Session that is the
// single source of truth for what participants see. Answers update the
// session immediately and are persisted asynchronously in batches. Instead
// of pushing one update per vote, the Manager's ticker serialises a snapshot
// per audience at a fixed interval (default 250ms) and fans the same bytes
// out to every subscriber. Slow subscribers simply skip intermediate
// snapshots, so a burst of thousands of votes costs a few JSON encodes.
package live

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

// Store is the persistence the engine needs.
type Store interface {
	GetPresentation(ctx context.Context, id string) (*model.Presentation, error)
	LoadLiveState(ctx context.Context, id string) ([]byte, error)
	SaveLiveState(ctx context.Context, id string, state []byte) error
	LoadResults(ctx context.Context, id string) (*store.Results, error)
	Apply(ctx context.Context, ops []store.Op) error
}

// Config tunes the engine.
type Config struct {
	BroadcastInterval      time.Duration
	HeartbeatInterval      time.Duration
	PersistInterval        time.Duration
	IdleUnloadAfter        time.Duration
	MaxParticipants        int
	MaxOpenTextPerSlide    int
	MaxQuestionsPerSession int
	ProfanityMode          moderation.Mode
	QueueCapacity          int
	// MaxIdempotencyKeys bounds the client action keys remembered per
	// session (default DefaultIdempotencyKeys).
	MaxIdempotencyKeys int
	// Durability is the receipt mode of answers (default durable; see
	// durable.go). Presentations in exam mode are always durable.
	Durability Durability
	// CommitDelay is how long the writer waits for more answers before it
	// commits one that a receipt waits for (group commit; default
	// DefaultCommitDelay, negative: commit at once).
	CommitDelay time.Duration
	// CommitTimeout bounds how long an answer request waits for its commit
	// (default DefaultCommitTimeout); after it the receipt says "sent".
	CommitTimeout time.Duration
	// Cluster enables scale-out (nil: single node, see cluster.go).
	Cluster *ClusterConfig
	// Clock replaces the wall clock of answers and timers (tests that
	// move time, such as scheduled sessions; nil: time.Now).
	Clock func() time.Time
	// MinGroup is the organisation's small-group threshold for
	// per-participant comparisons in live results (before/after shifts;
	// default DefaultMinGroup). A presentation can raise it.
	MinGroup int
}

// Errors returned to participants. Their messages are safe to show.
var (
	ErrNotFound        = errors.New("not found")
	ErrClosed          = errors.New("the presentation is not running")
	ErrNotCurrent      = errors.New("this question is no longer active")
	ErrLocked          = errors.New("voting is closed")
	ErrTimeUp          = errors.New("time is up")
	ErrAlreadyAnswered = errors.New("you have already answered")
	ErrLimit           = errors.New("you have reached the maximum number of answers")
	ErrRejected        = errors.New("please rephrase your answer")
	ErrBusy            = errors.New("server busy, please retry")
	ErrFull            = errors.New("this session is full")
	ErrQADisabled      = errors.New("questions are not enabled")
	ErrNotParticipant  = errors.New("unknown participant")
	ErrBadAction       = errors.New("invalid action")
)

// Manager owns all live sessions.
type Manager struct {
	cfg   Config
	store Store
	// mod is the profanity filter and default mode, replaced when an
	// administrator changes the moderation settings (SetModeration).
	mod atomic.Pointer[moderationState]
	// minGroup is Config.MinGroup, changeable at runtime (SetMinGroup).
	minGroup atomic.Int64
	log      *slog.Logger
	w        *writer
	now      func() time.Time

	mu       sync.Mutex
	sessions map[string]*Session
	loading  map[string]*loadCall
	relays   map[string]*Relay // cluster mode: sessions owned elsewhere
	// codes maps join codes to the ids of sessions loaded with them, so the
	// hot participant endpoints find a loaded session without a database
	// query. Entries of unloaded sessions are pruned lazily.
	codes map[string]string
	// joinLinker computes the big screen's join URL (see joincode.go).
	joinLinker JoinLinker

	cl *cluster // nil on a single node

	stop    chan struct{}
	done    chan struct{}
	stopped atomic.Bool

	// counters for metrics
	responses   atomic.Int64
	broadcasts  atomic.Int64
	dropped     atomic.Int64
	subscribers atomic.Int64
}

type loadCall struct {
	done chan struct{}
	s    *Session
	err  error
}

type moderationState struct {
	filter *moderation.Filter
	mode   moderation.Mode
}

// SetModeration replaces the profanity filter and the default mode (for
// presentations that do not choose their own). Text already accepted is
// not filtered again.
func (m *Manager) SetModeration(filter *moderation.Filter, mode moderation.Mode) {
	if mode == "" {
		mode = moderation.ModeMask
	}
	m.mod.Store(&moderationState{filter: filter, mode: mode})
}

// SetMinGroup changes the organisation's small-group threshold.
func (m *Manager) SetMinGroup(k int) { m.minGroup.Store(int64(k)) }

// NewManager starts the engine.
func NewManager(cfg Config, st Store, filter *moderation.Filter, log *slog.Logger) *Manager {
	if cfg.QueueCapacity == 0 {
		cfg.QueueCapacity = 1 << 16
	}
	if cfg.ProfanityMode == "" {
		cfg.ProfanityMode = moderation.ModeMask
	}
	m := &Manager{
		cfg: cfg, store: st, log: log, now: time.Now,
		sessions: map[string]*Session{}, loading: map[string]*loadCall{}, relays: map[string]*Relay{}, codes: map[string]string{},
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	m.mod.Store(&moderationState{filter: filter, mode: cfg.ProfanityMode})
	m.minGroup.Store(int64(cfg.MinGroup))
	if cfg.Clock != nil {
		m.now = cfg.Clock
	}
	m.w = newWriter(st.Apply, cfg.QueueCapacity, minDur(cfg.PersistInterval, 500*time.Millisecond), cfg.commitDelay(), 1000, log)
	if cfg.Cluster != nil {
		m.cl = newCluster(m, *cfg.Cluster)
	}
	go m.loop()
	return m
}

func minDur(a, b time.Duration) time.Duration {
	if a > 0 && a < b {
		return a
	}
	return b
}

// Close stops the ticker, persists all state and flushes queued writes.
// In cluster mode it first drains (see Drain).
func (m *Manager) Close() { m.shutdown(true) }

// Halt stops the engine the way a crash would in cluster mode: nothing is
// persisted and no lease is released, so other nodes take over only after
// the lease TTL. Streams are closed without "bye". For tests.
func (m *Manager) Halt() { m.shutdown(false) }

func (m *Manager) shutdown(graceful bool) {
	if m.cl != nil && graceful {
		m.Drain()
	}
	if m.stopped.Swap(true) {
		return
	}
	close(m.stop)
	<-m.done
	reason := CloseEnded
	if m.cl != nil {
		reason = CloseRestart
		m.cl.close(graceful)
	}
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	if !graceful {
		m.sessions = map[string]*Session{}
	}
	m.mu.Unlock()
	for _, s := range sessions {
		if graceful {
			s.persistState(true)
		}
		s.closeSubscribers(reason)
	}
	m.w.close()
}

// Flush persists queued writes synchronously (used by tests and export).
func (m *Manager) Flush() { m.w.Flush() }

// Get returns the session of a presentation, loading it if necessary.
// Concurrent callers for the same presentation share one load.
//
// In cluster mode loading first acquires the presentation's lease; when
// another live node holds it, Get returns *OwnedElsewhere. A loaded
// session whose lease could not be renewed in time answers ErrBusy (the
// client retries) rather than serve state another node may own by now.
func (m *Manager) Get(ctx context.Context, presentationID string) (*Session, error) {
	m.mu.Lock()
	if s, ok := m.sessions[presentationID]; ok {
		m.mu.Unlock()
		if m.cl != nil && !s.leaseValid() {
			return nil, ErrBusy
		}
		return s, nil
	}
	if c, ok := m.loading[presentationID]; ok {
		m.mu.Unlock()
		select {
		case <-c.done:
			return c.s, c.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if m.cl != nil && m.cl.draining.Load() {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	c := &loadCall{done: make(chan struct{})}
	m.loading[presentationID] = c
	m.mu.Unlock()

	c.s, c.err = m.load(ctx, presentationID)

	m.mu.Lock()
	delete(m.loading, presentationID)
	if c.err == nil {
		m.sessions[presentationID] = c.s
		if c.s.code != "" {
			m.codes[c.s.code] = presentationID
		}
	}
	m.mu.Unlock()
	if c.err == nil {
		m.initJoin(ctx, c.s)
	}
	close(c.done)
	if c.err == nil && m.cl != nil {
		m.cl.tookOver(presentationID)
	}
	return c.s, c.err
}

// Loaded returns a session only if it is already in memory.
func (m *Manager) Loaded(presentationID string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[presentationID]
}

// LoadedByCode returns the session loaded with join code code, without
// touching the database, or nil. A code changes only through SetCode on the
// node that runs the session (which updates this index), and deleted
// (trashed) presentations are discarded from memory, so a hit is as good as
// a lookup by code; callers still check the presentation (archived) and,
// in cluster mode, the lease (through Get).
func (m *Manager) LoadedByCode(code string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.codes[code]
	if !ok {
		return nil
	}
	s := m.sessions[id]
	if s == nil || s.code != code {
		delete(m.codes, code)
		return nil
	}
	return s
}

// Unload drops a session from memory (e.g. after a retention purge).
// Subscribers are disconnected. In cluster mode its state and writes are
// persisted first and its lease is released.
func (m *Manager) Unload(presentationID string) {
	m.mu.Lock()
	s := m.sessions[presentationID]
	delete(m.sessions, presentationID)
	m.mu.Unlock()
	if s == nil {
		return
	}
	if m.cl == nil {
		s.closeSubscribers(CloseEnded)
		return
	}
	s.persistState(true)
	m.w.Flush()
	s.closeSubscribers(CloseRestart)
	m.cl.release(s, goneMoved)
}

// Discard drops a session without persisting state (presentation deleted).
// In cluster mode a session owned by another node is discarded there.
func (m *Manager) Discard(presentationID string) {
	m.discard(presentationID, true)
}

func (m *Manager) discard(presentationID string, forward bool) {
	m.mu.Lock()
	s := m.sessions[presentationID]
	delete(m.sessions, presentationID)
	m.mu.Unlock()
	if s == nil {
		if m.cl != nil && forward {
			// This node knows the presentation is gone: end its own relay
			// now rather than waiting for the owner's message on the bus.
			m.cl.endRelay(presentationID)
			m.cl.forwardDiscard(presentationID)
		}
		return
	}
	s.mu.Lock()
	s.discarded = true
	s.mu.Unlock()
	s.closeSubscribers(CloseEnded)
	if m.cl != nil {
		m.cl.release(s, goneEnded)
	}
}

func (m *Manager) load(ctx context.Context, id string) (*Session, error) {
	p, err := m.store.GetPresentation(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s := newSession(m, p)
	if m.cl != nil {
		// The lease comes first: state and results are read after it so
		// they include everything the previous owner persisted.
		if err := m.cl.acquire(ctx, s); err != nil {
			return nil, err
		}
	}
	if err := m.loadState(ctx, s); err != nil {
		if m.cl != nil {
			m.cl.releaseLease(id)
		}
		return nil, err
	}
	return s, nil
}

func (m *Manager) loadState(ctx context.Context, s *Session) error {
	id := s.pres.ID
	if raw, err := m.store.LoadLiveState(ctx, id); err == nil {
		var st State
		if json.Unmarshal(raw, &st) == nil {
			s.state = st
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.state.normalize(len(s.pres.Slides))
	res, err := m.store.LoadResults(ctx, id)
	if err != nil {
		return err
	}
	s.restore(res)
	return nil
}

// StoredState returns the presenter state as last persisted (used by nodes
// that relay a session owned elsewhere, e.g. to check remote link keys).
func (m *Manager) StoredState(ctx context.Context, id string) (State, error) {
	var st State
	raw, err := m.store.LoadLiveState(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, err
	}
	return st, nil
}

func (m *Manager) loop() {
	defer close(m.done)
	tick := time.NewTicker(m.cfg.BroadcastInterval)
	defer tick.Stop()
	hb := time.NewTicker(m.cfg.HeartbeatInterval)
	defer hb.Stop()
	persist := time.NewTicker(m.cfg.PersistInterval)
	defer persist.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-tick.C:
			for _, s := range m.snapshot() {
				s.tick()
			}
			if m.cl != nil {
				for _, r := range m.relaySnapshot() {
					r.flushInterest()
				}
			}
		case <-hb.C:
			for _, s := range m.snapshot() {
				s.heartbeat()
			}
			if m.cl != nil {
				for _, r := range m.relaySnapshot() {
					r.heartbeat()
				}
			}
		case <-persist.C:
			m.persistAndUnload()
		}
	}
}

func (m *Manager) snapshot() []*Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s)
	}
	return out
}

func (m *Manager) persistAndUnload() {
	now := m.now()
	var unloaded []*Session
	for _, s := range m.snapshot() {
		s.persistState(false)
		s.mu.Lock()
		idle := len(s.subs) == 0 && len(s.remote) == 0 && now.Sub(s.lastActivity) > m.cfg.IdleUnloadAfter
		s.mu.Unlock()
		if idle {
			m.mu.Lock()
			if m.sessions[s.pres.ID] == s {
				delete(m.sessions, s.pres.ID)
				unloaded = append(unloaded, s)
			}
			m.mu.Unlock()
		}
	}
	if m.cl != nil && len(unloaded) > 0 {
		// Queued answers must be in the database before another node
		// may load the session.
		m.w.Flush()
		for _, s := range unloaded {
			m.cl.release(s, goneMoved)
		}
	}
}

// KeepAlive postpones the idle unload of a session (collaborative editing
// keeps the lease, and with it the editors' presence, on one node).
func (s *Session) KeepAlive() {
	s.mu.Lock()
	s.lastActivity = s.m.now()
	s.mu.Unlock()
}

// Stats are exported for monitoring.
type Stats struct {
	Sessions       int   `json:"sessions"`
	ActiveSessions int   `json:"active_sessions"`
	Participants   int   `json:"participants"`
	Subscribers    int64 `json:"subscribers"`
	Responses      int64 `json:"responses_total"`
	Broadcasts     int64 `json:"broadcasts_total"`
	Dropped        int64 `json:"dropped_frames_total"`
	QueueDepth     int   `json:"write_queue_depth"`
	WritesOK       int64 `json:"writes_total"`
	WritesFailed   int64 `json:"writes_failed_total"`
	Commits        int64 `json:"write_transactions_total"`
	// Durability is the server-wide receipt mode; DurableSessions counts
	// loaded sessions whose receipts wait for the commit (all of them in
	// durable mode, exam mode and opted-in presentations in fast mode).
	Durability      Durability `json:"durability"`
	DurableSessions int        `json:"durable_sessions"`
}

// Stats returns current engine statistics.
func (m *Manager) Stats() Stats {
	st := Stats{
		Subscribers: m.subscribers.Load(), Responses: m.responses.Load(), Broadcasts: m.broadcasts.Load(),
		Dropped: m.dropped.Load(), QueueDepth: m.w.queued(), WritesOK: m.w.written.Load(), WritesFailed: m.w.failed.Load(),
		Commits: m.w.commits.Load(), Durability: m.cfg.DurabilityMode(),
	}
	for _, s := range m.snapshot() {
		s.mu.Lock()
		st.Sessions++
		if s.state.Active {
			st.ActiveSessions++
		}
		st.Participants += len(s.participants)
		if s.durability() == DurabilityDurable {
			st.DurableSessions++
		}
		s.mu.Unlock()
	}
	return st
}

// ActiveSummary describes a running session for the admin overview.
type ActiveSummary struct {
	PresentationID string `json:"presentation_id"`
	Title          string `json:"title"`
	Code           string `json:"code"`
	Active         bool   `json:"active"`
	Online         int    `json:"online"`
	Participants   int    `json:"participants"`
	// Durability is the session's receipt mode.
	Durability Durability `json:"durability"`
}

// Sessions lists loaded sessions.
func (m *Manager) Sessions() []ActiveSummary {
	var out []ActiveSummary
	for _, s := range m.snapshot() {
		s.mu.Lock()
		out = append(out, ActiveSummary{PresentationID: s.pres.ID, Title: s.pres.Title, Code: s.pres.Code,
			Active: s.state.Active, Online: s.online + s.remoteOn, Participants: len(s.participants), Durability: s.durability()})
		s.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PresentationID < out[j].PresentationID })
	return out
}
