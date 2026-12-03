package live

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func waitCommit(t *testing.T, c *Commit) error {
	t.Helper()
	if c == nil {
		t.Fatal("no commit")
	}
	done, err := c.Wait(context.Background(), 5*time.Second)
	if !done {
		t.Fatal("commit never finished")
	}
	return err
}

func TestDurability_LogicModes(t *testing.T) {
	if (Config{}).DurabilityMode() != DurabilityDurable || (Config{Durability: "bogus"}).DurabilityMode() != DurabilityDurable {
		t.Fatal("durable is the default")
	}
	if (Config{Durability: DurabilityFast}).DurabilityMode() != DurabilityFast {
		t.Fatal("fast")
	}
	if DurabilityOf(DurabilityFast, model.Settings{}) != DurabilityFast {
		t.Fatal("fast server")
	}
	// Exam mode and binding votes cannot be made fast.
	if DurabilityOf(DurabilityFast, model.Settings{ParticipantAccess: model.AccessSSO}) != DurabilityDurable ||
		DurabilityOf(DurabilityFast, model.Settings{DurableAnswers: true}) != DurabilityDurable ||
		DurabilityOf(DurabilityFast, model.Settings{ParticipantAccess: model.AccessLTI}) != DurabilityDurable ||
		DurabilityOf(DurabilityDurable, model.Settings{}) != DurabilityDurable {
		t.Fatal("override")
	}
	if (Config{}).commitDelay() != DefaultCommitDelay || (Config{CommitDelay: -1}).commitDelay() != 0 || (Config{CommitDelay: time.Second}).commitDelay() != time.Second {
		t.Fatal("commit delay")
	}
	if (Config{}).CommitWait() != DefaultCommitTimeout || (Config{CommitTimeout: time.Second}).CommitWait() != time.Second {
		t.Fatal("commit wait")
	}
}

func TestCommit_LogicWait(t *testing.T) {
	c := newCommit()
	if done, _ := c.Wait(context.Background(), time.Millisecond); done || c.Done() {
		t.Fatal("not finished yet")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if done, _ := c.Wait(ctx, time.Hour); done {
		t.Fatal("cancelled context")
	}
	go c.resolve(nil)
	if done, err := c.Wait(context.Background(), 5*time.Second); !done || err != nil || c.failed() {
		t.Fatal(done, err)
	}
	bad := newCommit()
	bad.resolve(errors.New("db down"))
	if done, err := bad.Wait(context.Background(), 0); !done || err == nil || !bad.failed() {
		t.Fatal(done, err)
	}
	if !stored.Done() || stored.failed() {
		t.Fatal("stored")
	}
}

// applyErrStore fails selected ops like store.Store.Apply does.
type applyErrStore struct {
	*fakeStore
	mu   sync.Mutex
	fail func(ops []store.Op) error
}

func (s *applyErrStore) Apply(ctx context.Context, ops []store.Op) error {
	s.mu.Lock()
	f := s.fail
	s.mu.Unlock()
	if f != nil {
		if err := f(ops); err != nil {
			return err
		}
	}
	return s.fakeStore.Apply(ctx, ops)
}

func TestWriter_LogicGroupCommit(t *testing.T) {
	var batches atomic.Int32
	var mu sync.Mutex
	sizes := []int{}
	w := newWriter(func(_ context.Context, ops []store.Op) error {
		batches.Add(1)
		mu.Lock()
		sizes = append(sizes, len(ops))
		mu.Unlock()
		return nil
	}, 100, time.Hour, 20*time.Millisecond, 1000, quiet)
	defer w.close()
	// Ops nobody waits for stay queued for the normal interval...
	w.enqueue(store.PutParticipant{})
	time.Sleep(40 * time.Millisecond)
	if batches.Load() != 0 {
		t.Fatal("flushed without a waiter")
	}
	// ...a waiting answer commits within commitDelay, together with them.
	var cs []*Commit
	for i := 0; i < 5; i++ {
		c := newCommit()
		cs = append(cs, c)
		if !w.enqueueCommit(store.PutParticipant{}, c) {
			t.Fatal("enqueue")
		}
	}
	for _, c := range cs {
		if err := waitCommit(t, c); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sizes) != 1 || sizes[0] != 6 {
		t.Fatalf("batches %v, want one of 6", sizes)
	}
	if w.commits.Load() != 1 || w.written.Load() != 6 {
		t.Fatal(w.commits.Load(), w.written.Load())
	}
}

func TestWriter_NegativePartialFailure(t *testing.T) {
	calls := 0
	w := newWriter(func(_ context.Context, ops []store.Op) error {
		calls++
		if calls == 1 {
			return &store.ApplyError{Failed: []int{1}, Total: len(ops), Err: errors.New("bad row")}
		}
		return errors.New("db down")
	}, 100, time.Hour, time.Millisecond, 1000, quiet)
	defer w.close()
	a, b, c := newCommit(), newCommit(), newCommit()
	w.enqueueCommit(store.PutParticipant{}, a)
	w.enqueueCommit(store.PutParticipant{}, b)
	w.enqueue(store.PutParticipant{})
	w.enqueueCommit(store.PutParticipant{}, c)
	w.Flush()
	if waitCommit(t, a) != nil || waitCommit(t, b) == nil || waitCommit(t, c) != nil {
		t.Fatal("only the failed op's commit fails")
	}
	if w.failed.Load() != 1 || w.written.Load() != 3 {
		t.Fatal(w.failed.Load(), w.written.Load())
	}
	// Any other error fails every op of the batch.
	d := newCommit()
	w.enqueueCommit(store.PutParticipant{}, d)
	if waitCommit(t, d) == nil {
		t.Fatal("generic failure")
	}
}

func durableSession(t *testing.T, c Config, p *model.Presentation) (*Manager, *Session, *applyErrStore) {
	t.Helper()
	st := &applyErrStore{fakeStore: newFake(p)}
	m, _ := newMgr(t, st, c)
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.Control(Control{Action: "start"})
	return m, s, st
}

func TestRespondDurable_LogicCommitAndReplay(t *testing.T) {
	_, s, st := durableSession(t, cfg(), deck())
	goTo(t, s, "wc")
	pid := join(t, s, 1)[0]
	rc, rep, c, err := s.RespondDurable(pid, "durable-key-000001", "wc", model.Answer{Words: []string{"a", "b"}})
	if err != nil || rep || c == nil || rc.Durability != "durable" || rc.Saved {
		t.Fatal(rc, rep, c, err)
	}
	if err := waitCommit(t, c); err != nil {
		t.Fatal(err)
	}
	// The answer and its key were written as one unit.
	keys := 0
	st.mu.Lock()
	for _, op := range st.ops {
		if k, ok := op.(store.PutAnswerKey); ok && k.K.Key == "durable-key-000001" && k.K.SlideID == "wc" && k.K.ParticipantID == pid {
			keys++
		}
	}
	st.mu.Unlock()
	if keys != 1 {
		t.Fatal(keys)
	}
	rc2, rep, c2, err := s.RespondDurable(pid, "durable-key-000001", "wc", model.Answer{Words: []string{"a", "b"}})
	if err != nil || !rep || c2 != c || rc2.Remaining != rc.Remaining {
		t.Fatal(rc2, rep, err)
	}
	if n := entryCount(s, "wc"); n != 2 {
		t.Fatal(n)
	}
	mine, _ := s.Mine(pid)
	if mine.Durability != DurabilityDurable || len(mine.Unsaved) != 0 {
		t.Fatalf("%+v", mine)
	}
	if _, _, _, err := s.RespondDurable("ghost", "durable-key-000002", "wc", model.Answer{Words: []string{"x"}}); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
}

func TestRespondDurable_NegativeFailedWriteIsWrittenAgain(t *testing.T) {
	_, s, st := durableSession(t, cfg(), deck())
	goTo(t, s, "mc")
	pid := join(t, s, 1)[0]
	s.m.Flush() // the join
	st.mu.Lock()
	st.fail = func([]store.Op) error { return errors.New("db down") }
	st.mu.Unlock()
	_, _, c, err := s.RespondDurable(pid, "failing-key-00001", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil || waitCommit(t, c) == nil {
		t.Fatal("the write must fail", err)
	}
	mine, _ := s.Mine(pid)
	if len(mine.Unsaved) != 1 || mine.Unsaved[0] != "mc" {
		t.Fatalf("%+v", mine)
	}
	st.mu.Lock()
	st.fail = nil
	st.mu.Unlock()
	_, rep, c2, err := s.RespondDurable(pid, "failing-key-00001", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil || !rep || c2 == c || waitCommit(t, c2) != nil {
		t.Fatal(rep, err)
	}
	// A failed answer replaced by a newer one is not written over it.
	st.mu.Lock()
	st.fail = func([]store.Op) error { return errors.New("db down") }
	st.mu.Unlock()
	_, _, c3, _ := s.RespondDurable(pid, "failing-key-00002", "mc", model.Answer{Choices: []string{"b"}})
	waitCommit(t, c3)
	st.mu.Lock()
	st.fail = nil
	st.mu.Unlock()
	if _, _, c4, err := s.RespondDurable(pid, "failing-key-00003", "mc", model.Answer{Choices: []string{"c"}}); err != nil || waitCommit(t, c4) != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.RespondDurable(pid, "failing-key-00002", "mc", model.Answer{Choices: []string{"b"}}); !errors.Is(err, ErrSuperseded) {
		t.Fatal(err)
	}
	// After a reset the old round's failed answer is superseded too.
	st.mu.Lock()
	st.fail = func([]store.Op) error { return errors.New("db down") }
	st.mu.Unlock()
	_, _, c5, _ := s.RespondDurable(pid, "failing-key-00004", "mc", model.Answer{Choices: []string{"a"}})
	waitCommit(t, c5)
	st.mu.Lock()
	st.fail = nil
	st.mu.Unlock()
	s.Control(Control{Action: "reset"})
	if _, _, _, err := s.RespondDurable(pid, "failing-key-00004", "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrSuperseded) {
		t.Fatal(err)
	}
}

func TestRespondDurable_LogicFastMode(t *testing.T) {
	c := cfg()
	c.Durability = DurabilityFast
	m, s, st := durableSession(t, c, deck())
	goTo(t, s, "mc")
	pid := join(t, s, 1)[0]
	rc, _, cm, err := s.RespondDurable(pid, "fast-key-000000001", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil || cm != nil || rc.Durability != "fast" {
		t.Fatal(rc, cm, err)
	}
	rc, rep, cm, err := s.RespondDurable(pid, "fast-key-000000001", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil || !rep || cm != nil || rc.Durability != "fast" {
		t.Fatal(rc, rep, cm, err)
	}
	mine, _ := s.Mine(pid)
	if mine.Durability != DurabilityFast || mine.Unsaved != nil {
		t.Fatalf("%+v", mine)
	}
	if st := m.Stats(); st.Durability != DurabilityFast || st.DurableSessions != 0 {
		t.Fatalf("%+v", st)
	}
	if m.Sessions()[0].Durability != DurabilityFast || s.Durability() != DurabilityFast {
		t.Fatal("session mode")
	}
	// The presentation switches to binding: the answer accepted in fast
	// mode is written again so its retry can be confirmed as saved.
	p := s.Presentation()
	p.Settings.DurableAnswers = true
	s.UpdatePresentation(&p)
	m.Flush()
	before := st.opCount()
	rc, rep, cm, err = s.RespondDurable(pid, "fast-key-000000001", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil || !rep || cm == nil || rc.Durability != "durable" || waitCommit(t, cm) != nil {
		t.Fatal(rc, rep, err)
	}
	if st.opCount() <= before {
		t.Fatal("not written again")
	}
	if st := m.Stats(); st.DurableSessions != 1 {
		t.Fatalf("%+v", st)
	}
}

func TestRespondDurable_ResilienceKeysSurviveRestart(t *testing.T) {
	p := deck()
	p.Settings.Pace = "audience"
	st := newFake(p)
	st.results = &store.Results{
		Participants: []store.Participant{{PresentationID: p.ID, ID: "p1"}},
		Entries:      []store.Entry{{ID: "e1", PresentationID: p.ID, SlideID: "wc", Round: 2, ParticipantID: "p1", Body: "x", Status: store.StatusVisible}},
		Responses:    []store.Response{{PresentationID: p.ID, SlideID: "mc", Round: 0, ParticipantID: "p1", Answer: model.Answer{Choices: []string{"a"}}}},
		Keys: []store.AnswerKey{
			{PresentationID: p.ID, ParticipantID: "p1", Key: "stored-key-0000001", SlideID: "wc", Round: 2},
			{PresentationID: p.ID, ParticipantID: "p1", Key: "stored-key-0000002", SlideID: "mc", Round: 0},
			{PresentationID: p.ID, ParticipantID: "gone", Key: "stored-key-0000003", SlideID: "mc", Round: 0},
		},
	}
	m, _ := newMgr(t, st, cfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The saved state predates a reset of the word cloud (round 2 is in
	// the database): the round is caught up, so the answer stays visible.
	if s.State().Rounds["wc"] != 2 || entryCount(s, "wc") != 1 {
		t.Fatal(s.State().Rounds, entryCount(s, "wc"))
	}
	s.Control(Control{Action: "start"})
	before := st.opCount()
	rc, rep, c, err := s.RespondDurable("p1", "stored-key-0000001", "wc", model.Answer{Words: []string{"x"}})
	if err != nil || !rep || c != stored || rc.Round != 2 || rc.Remaining != 2 || rc.Next == "" {
		t.Fatal(rc, rep, c, err)
	}
	if _, rep, c, err := s.RespondDurable("p1", "stored-key-0000002", "mc", model.Answer{Choices: []string{"b"}}); err != nil || !rep || c != stored {
		t.Fatal(rep, err)
	}
	if st.opCount() != before || entryCount(s, "wc") != 1 {
		t.Fatal("a stored answer was applied again")
	}
	// The participant's view: everything is saved.
	if mine, _ := s.Mine("p1"); len(mine.Unsaved) != 0 {
		t.Fatalf("%+v", mine)
	}
	if _, err := s.Mine("nobody"); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	s.mu.Lock()
	if s.unsaved("nobody") != nil {
		t.Fatal("unknown participant")
	}
	s.mu.Unlock()
}

func TestRespondDurable_ResilienceEvictedEntriesWrittenAgain(t *testing.T) {
	_, s, st := durableSession(t, cfg(), deck())
	goTo(t, s, "ot")
	pid := join(t, s, 1)[0]
	_, _, c, err := s.RespondDurable(pid, "entry-key-00000001", "ot", model.Answer{Text: "hello"})
	if err != nil || waitCommit(t, c) != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.participants[pid].keys = nil
	s.mu.Unlock()
	before := st.opCount()
	rc, rep, c2, err := s.RespondDurable(pid, "entry-key-00000001", "ot", model.Answer{Text: "hello"})
	if err != nil || !rep || c2 == nil || rc.Durability != "durable" || waitCommit(t, c2) != nil {
		t.Fatal(rc, rep, err)
	}
	if st.opCount() <= before || entryCount(s, "ot") != 1 {
		t.Fatal("entry must be written again, not added")
	}
}

func TestRespondDurable_NegativeQueueFull(t *testing.T) {
	m, s, _ := durableSession(t, cfg(), deck())
	goTo(t, s, "mc")
	pid := join(t, s, 1)[0]
	s.mu.Lock()
	s.participants[pid].addKey(&keyRec{key: "fast-accepted-0001", slide: "mc", round: 0, rc: &Receipt{SlideID: "mc"}, op: store.PutParticipant{}})
	s.mu.Unlock()
	m.w.close() // nothing can be queued any more
	if _, _, _, err := s.RespondDurable(pid, "fast-accepted-0001", "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if _, _, _, err := s.RespondDurable(pid, "new-key-000000001", "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	goTo(t, s, "ot")
	if _, _, _, err := s.RespondDurable(pid, "new-key-000000002", "ot", model.Answer{Text: "x"}); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
}
