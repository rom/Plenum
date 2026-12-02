package live

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

func newSession(t *testing.T, f *fixture) (*store.LiveSession, *store.Slide) {
	t.Helper()
	p, sl := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll})
	ls := &store.LiveSession{PresentationID: p.ID, OwnerID: f.owner.ID, Code: store.NewID()[:8], State: json.RawMessage(`{}`)}
	if err := f.st.CreateLiveSession(context.Background(), ls); err != nil {
		t.Fatal(err)
	}
	return ls, sl[0]
}

func ins(id, session, slide, pid string) op {
	return op{insert: &store.Response{ID: id, SessionID: session, SlideID: slide, ParticipantID: pid, Payload: json.RawMessage(`{"choices":["o1"]}`), CreatedAt: store.Now()}}
}

func countResponses(t *testing.T, st *store.Store, session string) int {
	t.Helper()
	rs, err := st.Responses(context.Background(), session, "")
	if err != nil {
		t.Fatal(err)
	}
	return len(rs)
}

func TestWriter_RetryIndividuallyOnFailure(t *testing.T) {
	f := newFixture(t)
	ls, sl := newSession(t, f)
	var m Metrics
	w := newBatchWriter(f.st, discard(), &m)
	w.enqueue(ins("r1", ls.ID, sl.ID, "p1"))
	w.enqueue(ins("r2", ls.ID, sl.ID, "p2"))
	w.enqueue(ins("r1", ls.ID, sl.ID, "p3")) // duplicate primary key: poisons the batch
	w.enqueue(ins("r4", ls.ID, sl.ID, "p4"))
	w.enqueue(op{del: &delKey{ls.ID, sl.ID, "p2"}})
	w.flush(context.Background())
	t.Run("resilience/good-ops-survive-bad-op", func(t *testing.T) {
		if n := countResponses(t, f.st, ls.ID); n != 2 { // r1, r4 (r2 deleted)
			t.Fatalf("responses %d want 2", n)
		}
		if m.FlushErrors.Load() != 1 {
			t.Fatalf("flush errors %d", m.FlushErrors.Load())
		}
	})
	t.Run("logical/clear-op", func(t *testing.T) {
		w.enqueue(op{clear: &delKey{session: ls.ID, slide: sl.ID}})
		w.flush(context.Background())
		if n := countResponses(t, f.st, ls.ID); n != 0 || m.FlushedWrites.Load() != 1 {
			t.Fatalf("n=%d flushed=%d", n, m.FlushedWrites.Load())
		}
	})
	t.Run("edge/empty-flush-noop", func(t *testing.T) {
		w.flush(context.Background())
	})
	t.Run("resilience/closed-db-counts-errors", func(t *testing.T) {
		_ = f.st.Close()
		w.enqueue(ins("x1", ls.ID, sl.ID, "p"))
		w.enqueue(op{del: &delKey{ls.ID, sl.ID, "p"}})
		w.flush(context.Background())
		if m.FlushErrors.Load() != 3 {
			t.Fatalf("flush errors %d", m.FlushErrors.Load())
		}
	})
}

func TestWriter_DeleteAndClearFailIndividually(t *testing.T) {
	f := newFixture(t)
	ls, sl := newSession(t, f)
	var m Metrics
	w := newBatchWriter(f.st, discard(), &m)
	// Make deletes fail by dropping the table index? Simpler: rename the table
	// so every statement fails at prepare time.
	if _, err := f.st.DB.Exec(`ALTER TABLE responses RENAME TO responses_x`); err != nil {
		t.Fatal(err)
	}
	w.enqueue(op{del: &delKey{ls.ID, sl.ID, "p"}})
	w.enqueue(op{clear: &delKey{session: ls.ID, slide: sl.ID}})
	w.flush(context.Background())
	if m.FlushErrors.Load() != 2 {
		t.Fatalf("resilience: flush errors %d", m.FlushErrors.Load())
	}
}

func TestWriter_MaxBatchKick(t *testing.T) {
	f := newFixture(t)
	ls, sl := newSession(t, f)
	var m Metrics
	w := newBatchWriter(f.st, discard(), &m)
	w.maxBatch = 50
	c, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.run(c); close(done) }()
	t.Run("size/max-batch-triggers-early-flush", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			w.enqueue(ins(fmt.Sprint("k", i), ls.ID, sl.ID, fmt.Sprint("p", i)))
		}
		// Extra enqueues past the threshold must not block (kick is non-blocking).
		for i := 50; i < 120; i++ {
			w.enqueue(ins(fmt.Sprint("k", i), ls.ID, sl.ID, fmt.Sprint("p", i)))
		}
		deadline := time.Now().Add(5 * time.Second)
		for m.FlushedWrites.Load() < 120 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if got := m.FlushedWrites.Load(); got != 120 {
			t.Fatalf("flushed %d", got)
		}
	})
	cancel()
	<-done
	if n := countResponses(t, f.st, ls.ID); n != 120 {
		t.Fatalf("persisted %d", n)
	}
}

func TestWriter_LargeBatch(t *testing.T) {
	f := newFixture(t)
	ls, sl := newSession(t, f)
	var m Metrics
	w := newBatchWriter(f.st, discard(), &m)
	const n = 5000 // > default maxBatch (2000)
	for i := 0; i < n; i++ {
		w.enqueue(ins(store.NewID(), ls.ID, sl.ID, fmt.Sprint("p", i)))
	}
	w.flush(context.Background())
	if got := countResponses(t, f.st, ls.ID); got != n {
		t.Fatalf("size: persisted %d want %d", got, n)
	}
}
