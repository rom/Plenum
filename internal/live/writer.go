package live

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/rom/plenum/internal/store"
)

// op is one pending database mutation. Ops are applied strictly in order.
type op struct {
	insert *store.Response
	del    *delKey
	clear  *delKey // participantID empty: clear whole slide
}

type delKey struct{ session, slide, participant string }

// batchWriter persists responses in batches so a burst of thousands of
// votes costs a handful of transactions instead of thousands of fsyncs.
type batchWriter struct {
	st       *store.Store
	log      *slog.Logger
	m        *Metrics
	mu       sync.Mutex
	pending  []op
	flushMu  sync.Mutex
	kick     chan struct{}
	maxBatch int
}

const flushInterval = 200 * time.Millisecond

func newBatchWriter(st *store.Store, log *slog.Logger, m *Metrics) *batchWriter {
	return &batchWriter{st: st, log: log, m: m, kick: make(chan struct{}, 1), maxBatch: 2000}
}

func (w *batchWriter) enqueue(o op) {
	w.mu.Lock()
	w.pending = append(w.pending, o)
	n := len(w.pending)
	w.mu.Unlock()
	if n >= w.maxBatch {
		select {
		case w.kick <- struct{}{}:
		default:
		}
	}
}

func (w *batchWriter) run(ctx context.Context) {
	t := time.NewTicker(flushInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-w.kick:
		}
		w.flush(ctx)
	}
}

// flush writes all pending ops. On failure the batch is retried once op by
// op so one bad row cannot drop the others (graceful degradation).
func (w *batchWriter) flush(ctx context.Context) {
	w.flushMu.Lock()
	defer w.flushMu.Unlock()
	w.mu.Lock()
	batch := w.pending
	w.pending = nil
	w.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := w.apply(ctx, batch); err != nil {
		w.log.Warn("batch write failed, retrying individually", "ops", len(batch), "err", err)
		for _, o := range batch {
			if err := w.apply(ctx, []op{o}); err != nil {
				w.m.FlushErrors.Add(1)
				w.log.Error("dropping response write", "err", err)
			}
		}
		return
	}
	w.m.FlushedWrites.Add(int64(len(batch)))
}

func (w *batchWriter) apply(ctx context.Context, batch []op) error {
	tx, err := w.st.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := w.st.Rebind
	for _, o := range batch {
		switch {
		case o.insert != nil:
			r := o.insert
			if _, err := tx.ExecContext(ctx, q(`INSERT INTO responses (id, session_id, slide_id, participant_id, payload, created_at) VALUES (?,?,?,?,?,?)`),
				r.ID, r.SessionID, r.SlideID, r.ParticipantID, string(r.Payload), r.CreatedAt); err != nil {
				return err
			}
		case o.del != nil:
			if _, err := tx.ExecContext(ctx, q(`DELETE FROM responses WHERE session_id=? AND slide_id=? AND participant_id=?`),
				o.del.session, o.del.slide, o.del.participant); err != nil {
				return err
			}
		case o.clear != nil:
			if _, err := tx.ExecContext(ctx, q(`DELETE FROM responses WHERE session_id=? AND slide_id=?`), o.clear.session, o.clear.slide); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
