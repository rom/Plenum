package live

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/store"
)

// writer batches database writes so that a burst of thousands of votes
// becomes a handful of transactions. Votes are applied to in-memory state
// immediately; persistence lags by at most flushEvery.
type writer struct {
	apply      func(context.Context, []store.Op) error
	ch         chan store.Op
	flushEvery time.Duration
	maxBatch   int
	log        *slog.Logger
	wg         sync.WaitGroup
	mu         sync.RWMutex // guards closed against concurrent send/close
	closed     atomic.Bool
	failed     atomic.Int64
	written    atomic.Int64
	flushReq   chan chan struct{}
}

func newWriter(apply func(context.Context, []store.Op) error, capacity int, flushEvery time.Duration, maxBatch int, log *slog.Logger) *writer {
	w := &writer{
		apply:      apply,
		ch:         make(chan store.Op, capacity),
		flushEvery: flushEvery,
		maxBatch:   maxBatch,
		log:        log,
		flushReq:   make(chan chan struct{}),
	}
	w.wg.Add(1)
	go w.run()
	return w
}

// enqueue adds an op without blocking. It returns false when the queue is
// full (the database is not keeping up) or the writer is closed.
func (w *writer) enqueue(op store.Op) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed.Load() {
		return false
	}
	select {
	case w.ch <- op:
		return true
	default:
		return false
	}
}

func (w *writer) run() {
	defer w.wg.Done()
	t := time.NewTicker(w.flushEvery)
	defer t.Stop()
	batch := make([]store.Op, 0, w.maxBatch)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := w.apply(ctx, batch)
		cancel()
		if err != nil {
			w.failed.Add(int64(len(batch)))
			w.log.Error("persisting results failed", "ops", len(batch), "err", err)
		} else {
			w.written.Add(int64(len(batch)))
		}
		batch = batch[:0]
	}
	for {
		select {
		case op, ok := <-w.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, op)
			if len(batch) >= w.maxBatch {
				flush()
			}
		case <-t.C:
			flush()
		case done := <-w.flushReq:
			// Drain what is queued right now, then flush.
			for {
				select {
				case op := <-w.ch:
					batch = append(batch, op)
					if len(batch) >= w.maxBatch {
						flush()
					}
					continue
				default:
				}
				break
			}
			flush()
			close(done)
		}
	}
}

// Flush synchronously persists everything queued so far.
func (w *writer) Flush() {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed.Load() {
		return
	}
	done := make(chan struct{})
	w.flushReq <- done
	<-done
}

func (w *writer) close() {
	w.mu.Lock()
	if w.closed.Swap(true) {
		w.mu.Unlock()
		return
	}
	close(w.ch)
	w.mu.Unlock()
	w.wg.Wait()
}

func (w *writer) queued() int { return len(w.ch) }
