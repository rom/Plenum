// Package live is the real-time engine.
//
// Design (see docs/ARCHITECTURE.md):
//   - One Room per running session holds the single source of truth: the
//     presenter-controlled State plus all answers, in memory.
//   - Votes update memory immediately and are persisted by a write-behind
//     batcher (one transaction every flush interval), which absorbs the
//     "everyone votes at once" peak.
//   - A ticker per room coalesces changes and broadcasts full snapshots at a
//     fixed cadence (default 250 ms) instead of one message per vote. Full
//     snapshots are idempotent, so dropped messages and reconnects heal.
//   - Audience snapshots never include data the audience should not see
//     (hidden results, quiz answers, unmoderated questions, speaker notes).
package live

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// Errors returned to HTTP handlers.
var (
	ErrNotFound       = errors.New("session not found")
	ErrEnded          = errors.New("session has ended")
	ErrLocked         = errors.New("voting is closed for this question")
	ErrNotActive      = errors.New("this question is not open")
	ErrAlreadyVoted   = errors.New("you have already answered")
	ErrLimit          = errors.New("limit reached")
	ErrTooLate        = errors.New("time is up")
	ErrFull           = errors.New("session is full")
	ErrNotInteractive = errors.New("this slide does not accept answers")
)

// Metrics are process-wide counters exported by /metrics.
type Metrics struct {
	Votes         atomic.Int64
	Joins         atomic.Int64
	Questions     atomic.Int64
	Broadcasts    atomic.Int64
	Dropped       atomic.Int64
	Streams       atomic.Int64
	FlushErrors   atomic.Int64
	FlushedWrites atomic.Int64
}

// Engine manages rooms.
type Engine struct {
	st      *store.Store
	log     *slog.Logger
	cfg     config.Live
	filter  *slides.Filter
	M       Metrics
	mu      sync.Mutex
	rooms   map[string]*Room // by session id
	writer  *batchWriter
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	streams map[string]int // open streams per client IP
}

// NewEngine starts the engine and its background writer.
func NewEngine(st *store.Store, log *slog.Logger, cfg config.Live) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		st: st, log: log, cfg: cfg,
		filter: slides.NewFilter(cfg.ProfanityFilter, cfg.ExtraBlockedWords),
		rooms:  map[string]*Room{}, ctx: ctx, cancel: cancel, streams: map[string]int{},
	}
	e.writer = newBatchWriter(st, log, &e.M)
	e.wg.Add(1)
	go func() { defer e.wg.Done(); e.writer.run(ctx) }()
	return e
}

// Close stops all rooms and flushes pending writes.
func (e *Engine) Close() {
	e.mu.Lock()
	for _, r := range e.rooms {
		r.stop()
	}
	e.mu.Unlock()
	e.cancel()
	e.wg.Wait()
	e.writer.flush(context.Background())
}

// Flush forces pending writes to the database (used by tests and shutdown).
func (e *Engine) Flush() { e.writer.flush(context.Background()) }

// Filter returns the configured profanity filter (may be nil).
func (e *Engine) Filter() *slides.Filter { return e.filter }

// AcquireStream reserves a streaming slot for an IP.
func (e *Engine) AcquireStream(ip string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cfg.MaxStreamsPerIP > 0 && e.streams[ip] >= e.cfg.MaxStreamsPerIP {
		return false
	}
	e.streams[ip]++
	e.M.Streams.Add(1)
	return true
}

// ReleaseStream frees a streaming slot.
func (e *Engine) ReleaseStream(ip string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.streams[ip] > 0 {
		e.streams[ip]--
		e.M.Streams.Add(-1)
	}
	if e.streams[ip] == 0 {
		delete(e.streams, ip)
	}
}

const codeAlphabet = "0123456789"

// NewCode generates a numeric join code that is not in use.
func (e *Engine) NewCode(ctx context.Context) (string, error) {
	for i := 0; i < 50; i++ {
		var b []byte
		for j := 0; j < e.cfg.CodeLength; j++ {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
			if err != nil {
				return "", err
			}
			b = append(b, codeAlphabet[n.Int64()])
		}
		if b[0] == '0' {
			continue // avoid leading zeros that some people drop when typing
		}
		code := string(b)
		if _, err := e.st.ActiveLiveSessionByCode(ctx, code); errors.Is(err, store.ErrNotFound) {
			return code, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", errors.New("could not allocate a join code")
}

// Start begins a new live session for a presentation.
func (e *Engine) Start(ctx context.Context, p *store.Presentation, ownerID string) (*store.LiveSession, error) {
	code, err := e.NewCode(ctx)
	if err != nil {
		return nil, err
	}
	st := State{SlideIndex: 0, Revealed: map[string]bool{}, Locked: map[string]bool{}, ShowCorrect: map[string]bool{}, SlideStartedAt: store.Now()}
	raw, _ := json.Marshal(st)
	ls := &store.LiveSession{PresentationID: p.ID, OwnerID: ownerID, Code: code, State: raw}
	if err := e.st.CreateLiveSession(ctx, ls); err != nil {
		return nil, err
	}
	if _, err := e.Room(ctx, ls.ID); err != nil {
		return nil, err
	}
	return ls, nil
}

// Room returns (loading if needed) the room of an active session.
func (e *Engine) Room(ctx context.Context, sessionID string) (*Room, error) {
	e.mu.Lock()
	r := e.rooms[sessionID]
	e.mu.Unlock()
	if r != nil {
		return r, nil
	}
	ls, err := e.st.LiveSessionByID(ctx, sessionID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if ls.Status != "active" {
		return nil, ErrEnded
	}
	// Make sure batched writes are visible before rebuilding from the DB.
	e.writer.flush(ctx)
	nr, err := loadRoom(ctx, e, ls)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if r := e.rooms[sessionID]; r != nil { // lost a race; keep the first
		return r, nil
	}
	e.rooms[sessionID] = nr
	nr.start()
	return nr, nil
}

// RoomByCode resolves a join code to its active room.
func (e *Engine) RoomByCode(ctx context.Context, code string) (*Room, error) {
	e.mu.Lock()
	for _, r := range e.rooms {
		if r.Code == code {
			e.mu.Unlock()
			return r, nil
		}
	}
	e.mu.Unlock()
	ls, err := e.st.ActiveLiveSessionByCode(ctx, code)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return e.Room(ctx, ls.ID)
}

// End stops a session.
func (e *Engine) End(ctx context.Context, sessionID string) error {
	e.mu.Lock()
	r := e.rooms[sessionID]
	delete(e.rooms, sessionID)
	e.mu.Unlock()
	e.writer.flush(ctx)
	if err := e.st.EndLiveSession(ctx, sessionID); err != nil {
		return err
	}
	if r != nil {
		r.mu.Lock()
		r.ended = true
		r.dirtyAudience, r.dirtyResults = true, true // final "ended" snapshot to every stream
		r.mu.Unlock()
		r.broadcastNow()
		r.stop()
	}
	return nil
}

// ReloadPresentation refreshes slides of all rooms showing a presentation
// (called after edits so a running session picks up changes immediately).
func (e *Engine) ReloadPresentation(ctx context.Context, presentationID string) {
	e.mu.Lock()
	var rs []*Room
	for _, r := range e.rooms {
		if r.PresentationID == presentationID {
			rs = append(rs, r)
		}
	}
	e.mu.Unlock()
	for _, r := range rs {
		if err := r.reloadSlides(ctx); err != nil {
			e.log.Warn("reload slides", "session", r.ID, "err", err)
		}
	}
}

// ActiveRooms returns a summary of rooms in memory.
func (e *Engine) ActiveRooms() []RoomInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RoomInfo, 0, len(e.rooms))
	for _, r := range e.rooms {
		out = append(out, r.Info())
	}
	return out
}

// ExpireStale ends sessions older than live.session_expiry.
func (e *Engine) ExpireStale(ctx context.Context) {
	cutoff := time.Now().Add(-e.cfg.SessionExpiry).UnixMilli()
	e.mu.Lock()
	var old []string
	for id, r := range e.rooms {
		if r.startedAt < cutoff {
			old = append(old, id)
		}
	}
	e.mu.Unlock()
	for _, id := range old {
		_ = e.End(ctx, id)
	}
	if n, err := e.st.ExpireLiveSessions(ctx, cutoff); err == nil && n > 0 {
		e.log.Info("expired live sessions", "count", n)
	}
}

// RoomInfo is a monitoring summary.
type RoomInfo struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	Title        string `json:"title"`
	Participants int    `json:"participants"`
	Subscribers  int    `json:"subscribers"`
	SlideIndex   int    `json:"slide_index"`
	Slides       int    `json:"slides"`
	StartedAt    int64  `json:"started_at"`
}

func errf(err error, f string, a ...any) error {
	return fmt.Errorf("%w: %s", err, fmt.Sprintf(f, a...))
}
