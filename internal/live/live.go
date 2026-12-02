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
	cfg    Config
	store  Store
	filter *moderation.Filter
	log    *slog.Logger
	w      *writer
	now    func() time.Time

	mu       sync.Mutex
	sessions map[string]*Session
	loading  map[string]*loadCall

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

// NewManager starts the engine.
func NewManager(cfg Config, st Store, filter *moderation.Filter, log *slog.Logger) *Manager {
	if cfg.QueueCapacity == 0 {
		cfg.QueueCapacity = 1 << 16
	}
	if cfg.ProfanityMode == "" {
		cfg.ProfanityMode = moderation.ModeMask
	}
	m := &Manager{
		cfg: cfg, store: st, filter: filter, log: log, now: time.Now,
		sessions: map[string]*Session{}, loading: map[string]*loadCall{},
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	m.w = newWriter(st.Apply, cfg.QueueCapacity, minDur(cfg.PersistInterval, 500*time.Millisecond), 1000, log)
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
func (m *Manager) Close() {
	if m.stopped.Swap(true) {
		return
	}
	close(m.stop)
	<-m.done
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
	for _, s := range sessions {
		s.persistState(true)
		s.closeSubscribers()
	}
	m.w.close()
}

// Flush persists queued writes synchronously (used by tests and export).
func (m *Manager) Flush() { m.w.Flush() }

// Get returns the session of a presentation, loading it if necessary.
// Concurrent callers for the same presentation share one load.
func (m *Manager) Get(ctx context.Context, presentationID string) (*Session, error) {
	m.mu.Lock()
	if s, ok := m.sessions[presentationID]; ok {
		m.mu.Unlock()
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
	c := &loadCall{done: make(chan struct{})}
	m.loading[presentationID] = c
	m.mu.Unlock()

	c.s, c.err = m.load(ctx, presentationID)

	m.mu.Lock()
	delete(m.loading, presentationID)
	if c.err == nil {
		m.sessions[presentationID] = c.s
	}
	m.mu.Unlock()
	close(c.done)
	return c.s, c.err
}

// Loaded returns a session only if it is already in memory.
func (m *Manager) Loaded(presentationID string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[presentationID]
}

// Unload drops a session from memory after persisting it (e.g. when the
// presentation is deleted). Subscribers are disconnected.
func (m *Manager) Unload(presentationID string) {
	m.mu.Lock()
	s := m.sessions[presentationID]
	delete(m.sessions, presentationID)
	m.mu.Unlock()
	if s != nil {
		s.closeSubscribers()
	}
}

// Discard drops a session without persisting state (presentation deleted).
func (m *Manager) Discard(presentationID string) {
	m.mu.Lock()
	s := m.sessions[presentationID]
	delete(m.sessions, presentationID)
	m.mu.Unlock()
	if s != nil {
		s.mu.Lock()
		s.discarded = true
		s.mu.Unlock()
		s.closeSubscribers()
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
	if raw, err := m.store.LoadLiveState(ctx, id); err == nil {
		var st State
		if json.Unmarshal(raw, &st) == nil {
			s.state = st
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	s.state.normalize(len(p.Slides))
	res, err := m.store.LoadResults(ctx, id)
	if err != nil {
		return nil, err
	}
	s.restore(res)
	return s, nil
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
		case <-hb.C:
			for _, s := range m.snapshot() {
				s.heartbeat()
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
	for _, s := range m.snapshot() {
		s.persistState(false)
		s.mu.Lock()
		idle := len(s.subs) == 0 && now.Sub(s.lastActivity) > m.cfg.IdleUnloadAfter
		s.mu.Unlock()
		if idle {
			m.mu.Lock()
			if m.sessions[s.pres.ID] == s {
				delete(m.sessions, s.pres.ID)
			}
			m.mu.Unlock()
		}
	}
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
}

// Stats returns current engine statistics.
func (m *Manager) Stats() Stats {
	st := Stats{
		Subscribers: m.subscribers.Load(), Responses: m.responses.Load(), Broadcasts: m.broadcasts.Load(),
		Dropped: m.dropped.Load(), QueueDepth: m.w.queued(), WritesOK: m.w.written.Load(), WritesFailed: m.w.failed.Load(),
	}
	for _, s := range m.snapshot() {
		s.mu.Lock()
		st.Sessions++
		if s.state.Active {
			st.ActiveSessions++
		}
		st.Participants += len(s.participants)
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
}

// Sessions lists loaded sessions.
func (m *Manager) Sessions() []ActiveSummary {
	var out []ActiveSummary
	for _, s := range m.snapshot() {
		s.mu.Lock()
		out = append(out, ActiveSummary{PresentationID: s.pres.ID, Title: s.pres.Title, Code: s.pres.Code,
			Active: s.state.Active, Online: s.online, Participants: len(s.participants)})
		s.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PresentationID < out[j].PresentationID })
	return out
}
