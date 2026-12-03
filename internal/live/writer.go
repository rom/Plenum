package live

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/failpoint"
	"github.com/rom/plenum/internal/store"
)

// writer batches database writes so that a burst of thousands of votes
// becomes a handful of transactions. Votes are applied to in-memory state
// immediately; persistence lags by at most flushEvery.
//
// Group commit: an op queued with a Commit (an answer in durable mode,
// whose receipt waits for the database) makes the writer flush after at
// most commitDelay instead of flushEvery, together with everything else
// queued by then. A burst of waiting answers therefore still shares a few
// transactions, and each waits about commitDelay plus one commit.
type writer struct {
	apply       func(context.Context, []store.Op) error
	ch          chan item
	flushEvery  time.Duration
	commitDelay time.Duration
	maxBatch    int
	log         *slog.Logger
	wg          sync.WaitGroup
	mu          sync.RWMutex // guards closed against concurrent send/close
	closed      atomic.Bool
	failed      atomic.Int64
	written     atomic.Int64
	commits     atomic.Int64 // transactions (batches) attempted
	flushReq    chan chan struct{}
}

// item is a queued op and, in durable mode, the Commit waiting for it.
type item struct {
	op store.Op
	c  *Commit
}

func newWriter(apply func(context.Context, []store.Op) error, capacity int, flushEvery, commitDelay time.Duration, maxBatch int, log *slog.Logger) *writer {
	w := &writer{
		apply:       apply,
		ch:          make(chan item, capacity),
		flushEvery:  flushEvery,
		commitDelay: commitDelay,
		maxBatch:    maxBatch,
		log:         log,
		flushReq:    make(chan chan struct{}),
	}
	w.wg.Add(1)
	go w.run()
	return w
}

// enqueue adds an op without blocking. It returns false when the queue is
// full (the database is not keeping up) or the writer is closed.
func (w *writer) enqueue(op store.Op) bool { return w.enqueueCommit(op, nil) }

// enqueueCommit is enqueue with a Commit that is resolved once the op's
// transaction has committed or failed (nil: nobody waits).
func (w *writer) enqueueCommit(op store.Op, c *Commit) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed.Load() {
		return false
	}
	select {
	case w.ch <- item{op: op, c: c}:
		return true
	default:
		return false
	}
}

func (w *writer) run() {
	defer w.wg.Done()
	t := time.NewTicker(w.flushEvery)
	defer t.Stop()
	soon := time.NewTimer(time.Hour)
	soon.Stop()
	armed := false
	batch := make([]item, 0, w.maxBatch)
	ops := make([]store.Op, 0, w.maxBatch)
	flush := func() {
		if armed {
			soon.Stop()
			armed = false
		}
		if len(batch) == 0 {
			return
		}
		ops = ops[:0]
		for _, it := range batch {
			ops = append(ops, it.op)
		}
		failpoint.Hit(failpoint.WriterBeforeApply)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := w.apply(ctx, ops)
		cancel()
		failpoint.Hit(failpoint.WriterAfterApply)
		w.commits.Add(1)
		w.settle(batch, err)
		clear(batch) // drop references to the ops
		batch = batch[:0]
	}
	add := func(it item) {
		batch = append(batch, it)
		if len(batch) >= w.maxBatch {
			flush()
		} else if it.c != nil && !armed {
			armed = true
			soon.Reset(w.commitDelay)
		}
	}
	drain := func() {
		for {
			select {
			case it, ok := <-w.ch:
				if !ok {
					return
				}
				add(it)
				continue
			default:
			}
			return
		}
	}
	for {
		select {
		case it, ok := <-w.ch:
			if !ok {
				flush()
				return
			}
			add(it)
		case <-t.C:
			flush()
		case <-soon.C:
			armed = false
			// Take whatever else is already queued into the same commit.
			drain()
			flush()
		case done := <-w.flushReq:
			// Drain what is queued right now, then flush.
			drain()
			flush()
			close(done)
		}
	}
}

// settle records the outcome of a batch and resolves its Commits. When the
// store reports which ops failed (store.ApplyError), all others are known
// to be committed.
func (w *writer) settle(batch []item, err error) {
	if err == nil {
		w.written.Add(int64(len(batch)))
		for _, it := range batch {
			if it.c != nil {
				it.c.resolve(nil)
			}
		}
		return
	}
	idx, _ := store.FailedOps(err, len(batch))
	bad := make(map[int]bool, len(idx))
	for _, i := range idx {
		bad[i] = true
	}
	w.failed.Add(int64(len(bad)))
	w.written.Add(int64(len(batch) - len(bad)))
	w.log.Error("persisting results failed", "ops", len(batch), "failed", len(bad), "err", err)
	for i, it := range batch {
		if it.c == nil {
			continue
		}
		if bad[i] {
			it.c.resolve(err)
		} else {
			it.c.resolve(nil)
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
