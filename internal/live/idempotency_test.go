package live

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func entryCount(s *Session, slide string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.data(slide).entries)
}

func TestRespondKeyed_LogicDuplicateKeyOneEffect(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "wc")
	p := join(t, s, 1)[0]
	rc1, rep, err := s.RespondKeyed(p, "key-aaaaaaaaaaaaaaaa", "wc", model.Answer{Words: []string{"one"}})
	if err != nil || rep || rc1.Remaining != 2 {
		t.Fatal(rc1, rep, err)
	}
	rc2, rep, err := s.RespondKeyed(p, "key-aaaaaaaaaaaaaaaa", "wc", model.Answer{Words: []string{"one"}})
	if err != nil || !rep || *rc2 != *rc1 {
		t.Fatal(rc2, rep, err)
	}
	if n := entryCount(s, "wc"); n != 1 {
		t.Fatalf("duplicate key counted twice: %d entries", n)
	}
	// A different key is a new action.
	if _, rep, err := s.RespondKeyed(p, "key-bbbbbbbbbbbbbbbb", "wc", model.Answer{Words: []string{"one"}}); err != nil || rep {
		t.Fatal(rep, err)
	}
	if n := entryCount(s, "wc"); n != 2 {
		t.Fatalf("different keys: %d entries", n)
	}
	// Keys are per participant: the same key from someone else is new.
	q := join(t, s, 2)[1]
	if _, rep, err := s.RespondKeyed(q, "key-aaaaaaaaaaaaaaaa", "wc", model.Answer{Words: []string{"one"}}); err != nil || rep {
		t.Fatal(rep, err)
	}
	if n := entryCount(s, "wc"); n != 3 {
		t.Fatalf("cross-participant key: %d entries", n)
	}
}

func TestRespondKeyed_NegativeErrorsAreNotRemembered(t *testing.T) {
	_, s, _, _ := started(t, deck())
	p := join(t, s, 1)[0]
	if _, _, err := s.RespondKeyed("ghost", "kkkkkkkkkkkkkkkk", "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	s.Control(Control{Action: "lock"})
	if _, _, err := s.RespondKeyed(p, "kkkkkkkkkkkkkkkk", "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	s.Control(Control{Action: "unlock"})
	// The failed attempt left no trace, so the retry is applied.
	if _, rep, err := s.RespondKeyed(p, "kkkkkkkkkkkkkkkk", "mc", model.Answer{Choices: []string{"a"}}); err != nil || rep {
		t.Fatal(rep, err)
	}
	// Unkeyed calls behave like Respond.
	if _, rep, err := s.RespondKeyed(p, "", "mc", model.Answer{Choices: []string{"b"}}); err != nil || rep {
		t.Fatal(rep, err)
	}
}

func TestRespondKeyed_LogicQuizRetryReplays(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "qz")
	p := join(t, s, 1)[0]
	if _, _, err := s.RespondKeyed(p, "quizquizquizquiz", "qz", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if _, rep, err := s.RespondKeyed(p, "quizquizquizquiz", "qz", model.Answer{Choices: []string{"a"}}); err != nil || !rep {
		t.Fatalf("lost-response retry of a quiz answer must replay, got %v %v", rep, err)
	}
}

func TestIdempotency_SizeBoundedMemory(t *testing.T) {
	p := deck()
	c := cfg()
	c.MaxIdempotencyKeys = 8
	c.MaxOpenTextPerSlide = 1000
	m, _ := newMgr(t, newFake(p), c)
	s, _ := m.Get(context.Background(), p.ID)
	s.Control(Control{Action: "start"})
	goTo(t, s, "mc")
	pid := join(t, s, 1)[0]
	// Answer keys are remembered per participant, the most recent ones only.
	for i := 0; i < 3*keysPerParticipant; i++ {
		if _, _, err := s.RespondKeyed(pid, fmt.Sprintf("bounded-key-%04d", i), "mc", model.Answer{Choices: []string{"a"}}); err != nil {
			t.Fatal(err)
		}
		s.mu.Lock()
		n := len(s.participants[pid].keys)
		s.mu.Unlock()
		if n > keysPerParticipant {
			t.Fatalf("memory grew past the bound: %d", n)
		}
	}
	s.mu.Lock()
	newest := s.participants[pid].findKey(fmt.Sprintf("bounded-key-%04d", 3*keysPerParticipant-1))
	oldest := s.participants[pid].findKey("bounded-key-0000")
	s.mu.Unlock()
	if newest == nil || oldest != nil {
		t.Fatal(newest, oldest)
	}
	// The Q&A key memory is a bounded FIFO.
	s.mu.Lock()
	for i := 0; i < 20; i++ {
		s.idem.put(fmt.Sprintf("ask\x00%s\x00k%02d", pid, i), idemResult{question: &QuestionView{}})
		if s.idem.len() > 8 || len(s.idem.ring) > 8 {
			s.mu.Unlock()
			t.Fatalf("memory grew past the bound: %d/%d", s.idem.len(), len(s.idem.ring))
		}
	}
	_, hasNewest := s.idem.get(fmt.Sprintf("ask\x00%s\x00k19", pid))
	_, hasOldest := s.idem.get(fmt.Sprintf("ask\x00%s\x00k00", pid))
	// Re-putting an existing key does not grow the ring.
	s.idem.put(fmt.Sprintf("ask\x00%s\x00k19", pid), idemResult{question: &QuestionView{}})
	r := len(s.idem.ring)
	s.mu.Unlock()
	if !hasNewest || hasOldest || r != 8 {
		t.Fatal(hasNewest, hasOldest, r)
	}
	if (Config{}).IdempotencyKeys() != DefaultIdempotencyKeys {
		t.Fatal("default")
	}
}

func TestIdempotency_ResilienceEntriesAfterEviction(t *testing.T) {
	p := deck()
	m, _ := newMgr(t, newFake(p), cfg())
	s, _ := m.Get(context.Background(), p.ID)
	s.Control(Control{Action: "start"})
	goTo(t, s, "ot")
	pid := join(t, s, 1)[0]
	if _, _, err := s.RespondKeyed(pid, "evicted-key-00001", "ot", model.Answer{Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	// Forget the participant's key memory, as if it had been evicted.
	s.mu.Lock()
	s.participants[pid].keys = nil
	s.mu.Unlock()
	rc, rep, err := s.RespondKeyed(pid, "evicted-key-00001", "ot", model.Answer{Text: "hello"})
	if err != nil || !rep || rc.Remaining != 1 {
		t.Fatal(rc, rep, err)
	}
	if n := entryCount(s, "ot"); n != 1 {
		t.Fatalf("evicted key counted twice: %d", n)
	}
	// A remembered key stays the answer it was, also after a reset: the
	// retry is confirmed for the round it was stored in, not counted again.
	if _, _, err := s.RespondKeyed(pid, "remembered-key-001", "ot", model.Answer{Text: "again"}); err != nil {
		t.Fatal(err)
	}
	s.Control(Control{Action: "reset"})
	rc, rep, err = s.RespondKeyed(pid, "remembered-key-001", "ot", model.Answer{Text: "again"})
	if err != nil || !rep || rc.Round != 0 {
		t.Fatal(rc, rep, err)
	}
	if n := entryCount(s, "ot"); n != 0 {
		t.Fatalf("new round: %d", n)
	}
	// After a reset an evicted key's old entry no longer matches: applied anew.
	s.mu.Lock()
	s.participants[pid].keys = nil
	s.mu.Unlock()
	if _, rep, err := s.RespondKeyed(pid, "evicted-key-00001", "ot", model.Answer{Text: "hello"}); err != nil || rep {
		t.Fatal(rep, err)
	}
}

func TestIdempotency_ResilienceSurvivesRestart(t *testing.T) {
	p := deck()
	st := newFake(p)
	m, _ := newMgr(t, st, cfg())
	s, _ := m.Get(context.Background(), p.ID)
	s.Control(Control{Action: "start"})
	goTo(t, s, "wc")
	pid := join(t, s, 1)[0]
	if _, _, err := s.RespondKeyed(pid, "restart-key-00001", "wc", model.Answer{Words: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AskKeyed(pid, "restart-key-00002", "Why?", true); err != nil {
		t.Fatal(err)
	}
	state := s.State()
	m.Close()
	// Rebuild results the way the store would after a restart.
	res := &store.Results{Participants: []store.Participant{{PresentationID: p.ID, ID: pid}}}
	st.mu.Lock()
	for _, op := range st.ops {
		switch o := op.(type) {
		case store.PutEntry:
			res.Entries = append(res.Entries, o.E)
		case store.PutQuestion:
			res.Questions = append(res.Questions, o.Q)
		}
	}
	st.results = res
	st.mu.Unlock()
	if len(res.Entries) != 2 || len(res.Questions) != 1 {
		t.Fatalf("ops: %d entries %d questions", len(res.Entries), len(res.Questions))
	}
	m2, _ := newMgr(t, st, cfg())
	s2, err := m2.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	s2.mu.Lock()
	s2.state = state
	s2.mu.Unlock()
	rc, rep, err := s2.RespondKeyed(pid, "restart-key-00001", "wc", model.Answer{Words: []string{"a", "b"}})
	if err != nil || !rep || rc.Remaining != 1 {
		t.Fatal(rc, rep, err)
	}
	q, rep, err := s2.AskKeyed(pid, "restart-key-00002", "Why?", true)
	if err != nil || !rep || q.ID != res.Questions[0].ID {
		t.Fatal(q, rep, err)
	}
	if n := entryCount(s2, "wc"); n != 2 {
		t.Fatal(n)
	}
	if len(s2.questions) != 1 {
		t.Fatal(len(s2.questions))
	}
}

func TestAskKeyed_Logic(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pid := join(t, s, 1)[0]
	q1, rep, err := s.AskKeyed(pid, "ask-key-000000001", "Will slides be shared?", true)
	if err != nil || rep {
		t.Fatal(err)
	}
	q2, rep, err := s.AskKeyed(pid, "ask-key-000000001", "Will slides be shared?", true)
	if err != nil || !rep || q2.ID != q1.ID {
		t.Fatal(q2, rep, err)
	}
	if _, rep, err := s.AskKeyed(pid, "ask-key-000000002", "Again?", true); err != nil || rep {
		t.Fatal(err)
	}
	if len(s.questions) != 2 {
		t.Fatal(len(s.questions))
	}
	if _, _, err := s.AskKeyed("ghost", "ask-key-000000003", "x", true); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	if _, _, err := s.AskKeyed(pid, "ask-key-000000004", "  ", true); !model.IsValidation(err) {
		t.Fatal(err)
	}
	// Evicted from memory: recognised by the derived question id.
	s.mu.Lock()
	s.idem = idemCache{max: 4}
	s.mu.Unlock()
	if q3, rep, err := s.AskKeyed(pid, "ask-key-000000001", "Will slides be shared?", true); err != nil || !rep || q3.ID != q1.ID {
		t.Fatal(q3, rep, err)
	}
	if _, rep, err := s.AskKeyed(pid, "", "Unkeyed", true); err != nil || rep {
		t.Fatal(err)
	}
}

func TestIdempotency_ConcurrencySameKey(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "wc")
	pids := join(t, s, 4)
	var wg sync.WaitGroup
	var mu sync.Mutex
	fresh := 0
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pid := pids[i%len(pids)]
			_, rep, err := s.RespondKeyed(pid, "concurrent-key-01", "wc", model.Answer{Words: []string{"w"}})
			if err != nil {
				t.Error(err)
				return
			}
			if !rep {
				mu.Lock()
				fresh++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if fresh != len(pids) {
		t.Fatalf("%d fresh responses, want one per participant (%d)", fresh, len(pids))
	}
	if n := entryCount(s, "wc"); n != len(pids) {
		t.Fatalf("%d entries", n)
	}
}

func TestDerivedID_Determinism(t *testing.T) {
	a := derivedID("entry", "p", "x", "k", "0")
	if !model.ValidID(a) || a != derivedID("entry", "p", "x", "k", "0") {
		t.Fatal(a)
	}
	// Separators prevent ambiguous concatenations.
	if derivedID("ab", "c") == derivedID("a", "bc") {
		t.Fatal("ambiguous")
	}
}

func TestManager_LoadedByCode(t *testing.T) {
	m, s, _, _ := started(t, deck())
	if m.LoadedByCode("123456") != s || m.LoadedByCode("654321") != nil || s.Archived() {
		t.Fatal("lookup")
	}
	m.Unload(s.ID())
	if m.LoadedByCode("123456") != nil {
		t.Fatal("unloaded session still found")
	}
	m.mu.Lock()
	_, stale := m.codes["123456"]
	m.mu.Unlock()
	if stale {
		t.Fatal("stale entry not pruned")
	}
	s2, err := m.Get(context.Background(), "pres")
	if err != nil || m.LoadedByCode("123456") != s2 {
		t.Fatal(err)
	}
	m.Discard("pres")
	if m.LoadedByCode("123456") != nil {
		t.Fatal("discarded session still found")
	}
}

func TestRespond_ReceiptVersionMatchesFrames(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "mc")
	pids := join(t, s, 2)
	before := s.ParticipantSnapshot().Version
	rc, err := s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if rc.Version <= before {
		t.Fatalf("receipt version %d not after %d", rc.Version, before)
	}
	// The next frame (version >= receipt) holds the answer.
	if snap := s.ParticipantSnapshot(); snap.Version < rc.Version {
		t.Fatalf("snapshot version %d < receipt %d", snap.Version, rc.Version)
	}
	// A keyed replay reports the current version, never an older one.
	rc1, _, err := s.RespondKeyed(pids[1], "version-key-aaaaaaa", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	rc2, rep, err := s.RespondKeyed(pids[1], "version-key-aaaaaaa", "mc", model.Answer{Choices: []string{"a"}})
	if err != nil || !rep || rc2.Version < rc1.Version {
		t.Fatal(rc1, rc2, rep, err)
	}
}
