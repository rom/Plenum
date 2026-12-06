package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

// ---- test doubles ----

type fakeStore struct {
	mu        sync.Mutex
	pres      map[string]*model.Presentation
	state     map[string][]byte
	results   *store.Results
	ops       []store.Op
	loads     atomic.Int32
	getErr    error
	stateErr  error
	saveErr   error
	resErr    error
	applyErr  error
	applyWait chan struct{}
}

func newFake(p ...*model.Presentation) *fakeStore {
	f := &fakeStore{pres: map[string]*model.Presentation{}, state: map[string][]byte{}, results: &store.Results{}}
	for _, x := range p {
		f.pres[x.ID] = x
	}
	return f
}

func (f *fakeStore) GetPresentation(_ context.Context, id string) (*model.Presentation, error) {
	f.loads.Add(1)
	time.Sleep(5 * time.Millisecond) // widen the window for concurrent Get
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return nil, f.getErr
	}
	p, ok := f.pres[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (f *fakeStore) LoadLiveState(_ context.Context, id string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stateErr != nil {
		return nil, f.stateErr
	}
	b, ok := f.state[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return b, nil
}

func (f *fakeStore) SaveLiveState(_ context.Context, id string, b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return f.saveErr
	}
	f.state[id] = b
	return nil
}

func (f *fakeStore) LoadResults(context.Context, string) (*store.Results, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.results, f.resErr
}

func (f *fakeStore) Apply(_ context.Context, ops []store.Op) error {
	if f.applyWait != nil {
		<-f.applyWait
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, op := range ops {
		// Answers with an idempotency key are written as one atomic unit:
		// record its parts so tests can look for the answer ops.
		if a, ok := op.(store.Atomic); ok {
			f.ops = append(f.ops, a...)
			continue
		}
		f.ops = append(f.ops, op)
	}
	return f.applyErr
}

func (f *fakeStore) opCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.ops)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func cfg() Config {
	return Config{BroadcastInterval: time.Hour, HeartbeatInterval: time.Hour, PersistInterval: time.Hour,
		IdleUnloadAfter: time.Hour, MaxParticipants: 100, MaxOpenTextPerSlide: 50, MaxQuestionsPerSession: 5}
}

func newMgr(t *testing.T, st Store, c Config) (*Manager, *clock) {
	t.Helper()
	m := NewManager(c, st, moderation.New(nil, nil), quiet)
	ck := &clock{t: time.UnixMilli(1_700_000_000_000)}
	m.now = ck.now
	t.Cleanup(m.Close)
	return m, ck
}

func opt(id, label string) model.Option { return model.Option{ID: id, Label: label} }

// deck returns a presentation with one slide of every type.
func deck() *model.Presentation {
	p := &model.Presentation{ID: "pres", Title: "Deck", Code: "123456", Settings: model.Settings{QAEnabled: true, Reactions: true},
		Slides: []model.Slide{
			{ID: "mc", Type: model.MultipleChoice, Title: "MC", Options: []model.Option{opt("a", "A"), opt("b", "B"), opt("c", "C")}, Notes: "secret notes"},
			{ID: "wc", Type: model.WordCloud, Title: "WC", MaxEntries: 3},
			{ID: "ot", Type: model.OpenText, Title: "OT", MaxEntries: 2},
			{ID: "sc", Type: model.Scale, Title: "SC", Options: []model.Option{opt("s1", "S1"), opt("s2", "S2")}, ScaleMin: 1, ScaleMax: 5},
			{ID: "rk", Type: model.Ranking, Title: "RK", Options: []model.Option{opt("x", "X"), opt("y", "Y"), opt("z", "Z")}},
			{ID: "qz", Type: model.Quiz, Title: "QZ", Options: []model.Option{opt("a", "Right"), opt("b", "Wrong")}, Correct: []string{"a"}, TimeLimit: 10, Points: 1000},
			{ID: "lb", Type: model.Leaderboard, Title: "LB"},
			{ID: "qa", Type: model.QA, Title: "QA"},
			{ID: "ct", Type: model.Content, Title: "CT"},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func started(t *testing.T, p *model.Presentation) (*Manager, *Session, *clock, *fakeStore) {
	t.Helper()
	st := newFake(p)
	m, ck := newMgr(t, st, cfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	return m, s, ck, st
}

func join(t *testing.T, s *Session, n int) []string {
	t.Helper()
	var out []string
	for i := 0; i < n; i++ {
		pid, err := s.Join("", fmt.Sprintf("p%03d", i))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, pid)
	}
	return out
}

func goTo(t *testing.T, s *Session, id string) {
	t.Helper()
	_, idx := s.pres.SlideByID(id)
	if err := s.Control(Control{Action: "goto", Index: idx}); err != nil {
		t.Fatal(err)
	}
}

func decodeP(t *testing.T, b []byte) ParticipantFrame {
	t.Helper()
	var f ParticipantFrame
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func decodePr(t *testing.T, b []byte) PresenterFrame {
	t.Helper()
	var f PresenterFrame
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// ---- manager ----

func TestManager_GetNotFoundAndErrors(t *testing.T) {
	st := newFake()
	m, _ := newMgr(t, st, cfg())
	if _, err := m.Get(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	st.getErr = errors.New("db down")
	if _, err := m.Get(context.Background(), "x"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("want db error, got %v", err)
	}
	st.getErr = nil
	p := deck()
	st.pres[p.ID] = p
	st.stateErr = errors.New("state broken")
	if _, err := m.Get(context.Background(), p.ID); err == nil {
		t.Fatal("state error swallowed")
	}
	st.stateErr = nil
	st.resErr = errors.New("results broken")
	if _, err := m.Get(context.Background(), p.ID); err == nil {
		t.Fatal("results error swallowed")
	}
	st.resErr = nil
	if m.Loaded(p.ID) != nil {
		t.Fatal("failed loads must not be cached")
	}
	if _, err := m.Get(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	if m.Loaded(p.ID) == nil {
		t.Fatal("not cached")
	}
}

func TestManager_GetConcurrency(t *testing.T) {
	p := deck()
	st := newFake(p)
	m, _ := newMgr(t, st, cfg())
	var wg sync.WaitGroup
	sessions := make([]*Session, 50)
	for i := range sessions {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s, err := m.Get(context.Background(), p.ID)
			if err != nil {
				t.Error(err)
			}
			sessions[i] = s
		}(i)
	}
	wg.Wait()
	if n := st.loads.Load(); n != 1 {
		t.Fatalf("presentation loaded %d times, want 1 (single flight)", n)
	}
	for _, s := range sessions {
		if s != sessions[0] {
			t.Fatal("different sessions returned")
		}
	}
}

func TestManager_GetContextCancelled(t *testing.T) {
	p := deck()
	st := newFake(p)
	m, _ := newMgr(t, st, cfg())
	// Start a slow load, then a second caller with a cancelled context.
	st.mu.Lock()
	go m.Get(context.Background(), p.ID)
	time.Sleep(20 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := m.Get(ctx, p.ID)
	st.mu.Unlock()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestManager_CorruptStateIgnored(t *testing.T) {
	p := deck()
	st := newFake(p)
	st.state[p.ID] = []byte("{corrupt")
	m, _ := newMgr(t, st, cfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.State().Active {
		t.Fatal("corrupt state must reset to defaults")
	}
}

func TestManager_UnloadDiscardClose(t *testing.T) {
	m, s, _, st := started(t, deck())
	sub := s.Subscribe(AudienceParticipant)
	<-sub.C
	m.Unload(s.ID())
	if _, ok := <-sub.C; ok {
		t.Fatal("subscriber channel must be closed on unload")
	}
	if m.Loaded(s.ID()) != nil {
		t.Fatal("still loaded")
	}
	s2, _ := m.Get(context.Background(), s.ID())
	m.Discard(s2.ID())
	s2.persistState(true)
	if _, ok := st.state["pres"]; ok {
		t.Fatal("discarded session must not persist state")
	}
	m.Unload("unknown")
	m.Discard("unknown")
	s3, _ := m.Get(context.Background(), s.ID())
	s3.Control(Control{Action: "start"})
	sub3 := s3.Subscribe(AudiencePresenter)
	m.Close()
	m.Close() // idempotent
	for range sub3.C {
	}
	if _, ok := st.state["pres"]; !ok {
		t.Fatal("close must persist state")
	}
}

func TestManager_IdleUnload(t *testing.T) {
	c := cfg()
	c.IdleUnloadAfter = time.Minute
	p := deck()
	st := newFake(p)
	m, ck := newMgr(t, st, c)
	s, _ := m.Get(context.Background(), p.ID)
	sub := s.Subscribe(AudiencePresenter)
	ck.add(2 * time.Minute)
	m.persistAndUnload()
	if m.Loaded(p.ID) == nil {
		t.Fatal("session with subscribers must stay loaded")
	}
	s.Unsubscribe(sub)
	s.Unsubscribe(sub) // idempotent
	m.persistAndUnload()
	if m.Loaded(p.ID) != nil {
		t.Fatal("idle session not unloaded")
	}
}

func TestManager_StatsAndSessions(t *testing.T) {
	m, s, _, _ := started(t, deck())
	join(t, s, 3)
	sub := s.Subscribe(AudienceParticipant)
	defer s.Unsubscribe(sub)
	st := m.Stats()
	if st.Sessions != 1 || st.ActiveSessions != 1 || st.Participants != 3 || st.Subscribers != 1 {
		t.Fatalf("%+v", st)
	}
	list := m.Sessions()
	if len(list) != 1 || list[0].Online != 1 || list[0].Code != "123456" || !list[0].Active {
		t.Fatalf("%+v", list)
	}
}

func TestManager_LoopRuns(t *testing.T) {
	c := cfg()
	c.BroadcastInterval, c.HeartbeatInterval, c.PersistInterval = 5*time.Millisecond, 7*time.Millisecond, 9*time.Millisecond
	p := deck()
	st := newFake(p)
	m := NewManager(c, st, moderation.New(nil, nil), quiet)
	defer m.Close()
	s, _ := m.Get(context.Background(), p.ID)
	sub := s.Subscribe(AudienceParticipant)
	<-sub.C
	s.Control(Control{Action: "start"})
	deadline := time.After(2 * time.Second)
	gotState, gotPing := false, false
	for !(gotState && gotPing) {
		select {
		case f := <-sub.C:
			if string(f) == string(heartbeatFrame) {
				gotPing = true
			} else if decodeP(t, f).Active {
				gotState = true
			}
		case <-deadline:
			t.Fatalf("loop did not deliver: state=%v ping=%v", gotState, gotPing)
		}
	}
	time.Sleep(30 * time.Millisecond)
	st.mu.Lock()
	_, saved := st.state[p.ID]
	st.mu.Unlock()
	if !saved {
		t.Fatal("persist ticker did not save state")
	}
}

func TestNewManager_Defaults(t *testing.T) {
	m := NewManager(Config{BroadcastInterval: time.Hour, HeartbeatInterval: time.Hour, PersistInterval: time.Hour}, newFake(), moderation.New(nil, nil), quiet)
	defer m.Close()
	if m.cfg.QueueCapacity == 0 || m.cfg.ProfanityMode != moderation.ModeMask || m.cfg.MaxQuestionsSession() != 2000 {
		t.Fatalf("%+v", m.cfg)
	}
	if minDur(0, time.Second) != time.Second || minDur(time.Millisecond, time.Second) != time.Millisecond {
		t.Fatal("minDur")
	}
}

// ---- participants ----

func TestJoin_Logical(t *testing.T) {
	_, s, _, st := started(t, deck())
	pid, err := s.Join("", "new1")
	if err != nil || pid != "new1" {
		t.Fatal(pid, err)
	}
	again, _ := s.Join("new1", "ignored")
	if again != "new1" {
		t.Fatal("existing participant must keep id")
	}
	// A valid token for a participant unknown to this session (e.g. after
	// retention purge) re-registers the same id.
	re, _ := s.Join("restored", "ignored")
	if re != "restored" {
		t.Fatal(re)
	}
	s.m.Flush()
	if st.opCount() != 2 {
		t.Fatalf("expected 2 participant writes, got %d", st.opCount())
	}
}

func TestJoin_Boundary_Full(t *testing.T) {
	c := cfg()
	c.MaxParticipants = 2
	p := deck()
	m, _ := newMgr(t, newFake(p), c)
	s, _ := m.Get(context.Background(), p.ID)
	join(t, s, 2)
	if _, err := s.Join("", "third"); !errors.Is(err, ErrFull) {
		t.Fatalf("want ErrFull, got %v", err)
	}
	if _, err := s.Join("p000", ""); err != nil {
		t.Fatal("existing participant must rejoin when full")
	}
}

func TestRespond_Negative(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pids := join(t, s, 1)
	p := pids[0]
	if _, err := s.Respond("ghost", "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	if _, err := s.Respond(p, "wc", model.Answer{Words: []string{"x"}}); !errors.Is(err, ErrNotCurrent) {
		t.Fatal(err)
	}
	if _, err := s.Respond(p, "nope", model.Answer{}); !errors.Is(err, ErrNotCurrent) {
		t.Fatal(err)
	}
	if _, err := s.Respond(p, "mc", model.Answer{Choices: []string{"zzz"}}); !model.IsValidation(err) {
		t.Fatal(err)
	}
	s.Control(Control{Action: "lock"})
	if _, err := s.Respond(p, "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	s.Control(Control{Action: "unlock"})
	s.Control(Control{Action: "stop"})
	if _, err := s.Respond(p, "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	s.Control(Control{Action: "start"})
	goTo(t, s, "ct")
	if _, err := s.Respond(p, "ct", model.Answer{}); !errors.Is(err, ErrNotCurrent) {
		t.Fatal(err)
	}
}

func TestRespond_MultipleChoice_ReplaceVote(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pids := join(t, s, 4)
	for i, p := range pids {
		choice := []string{"a", "a", "b", "c"}[i]
		rc, err := s.Respond(p, "mc", model.Answer{Choices: []string{choice}})
		if err != nil || rc.SlideID != "mc" {
			t.Fatal(err)
		}
	}
	// Changing a vote replaces it (no double counting).
	s.Respond(pids[3], "mc", model.Answer{Choices: []string{"a"}})
	r, _ := s.ResultsFor("mc")
	if r.Respondents != 4 || r.Options[0].Count != 3 || r.Options[1].Count != 1 || r.Options[2].Count != 0 || r.Options[0].Percent != 75 {
		t.Fatalf("%+v", r)
	}
	if _, err := s.ResultsFor("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestRespond_WordCloud(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "wc")
	pids := join(t, s, 3)
	rc, err := s.Respond(pids[0], "wc", model.Answer{Words: []string{"Fika", " fika ", "Kaffe"}})
	if err != nil || rc.Remaining != 1 {
		t.Fatalf("%v %+v", err, rc)
	}
	if _, err := s.Respond(pids[0], "wc", model.Answer{Words: []string{"a", "b"}}); !errors.Is(err, ErrLimit) {
		t.Fatalf("limit: %v", err)
	}
	s.Respond(pids[1], "wc", model.Answer{Words: []string{"FIKA"}})
	s.Respond(pids[2], "wc", model.Answer{Words: []string{"shit"}})
	r, _ := s.ResultsFor("wc")
	if len(r.Words) != 2 || r.Words[0].Text != "fika" || r.Words[0].Count != 2 {
		t.Fatalf("%+v", r.Words)
	}
	for _, w := range r.Words {
		if w.Text == "s***" || w.Text == "shit" {
			t.Fatal("profanity reached the cloud")
		}
	}
	if r.Respondents != 3 {
		t.Fatal(r.Respondents)
	}
	// Presenter hides a word; it disappears from results.
	if err := s.Control(Control{Action: "hide_word", Word: " FIKA "}); err != nil {
		t.Fatal(err)
	}
	r, _ = s.ResultsFor("wc")
	if len(r.Words) != 1 || r.Words[0].Text != "kaffe" {
		t.Fatalf("hidden word shown: %+v", r.Words)
	}
	s.Control(Control{Action: "show_word", Word: "fika"})
	r, _ = s.ResultsFor("wc")
	if len(r.Words) != 2 {
		t.Fatal("show_word failed")
	}
	if err := s.Control(Control{Action: "hide_word", Word: "   "}); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
}

func TestRespond_ProfanityBlockMode(t *testing.T) {
	p := deck()
	p.Settings.Profanity = "block"
	_, s, _, _ := started(t, p)
	goTo(t, s, "ot")
	pid := join(t, s, 1)[0]
	if _, err := s.Respond(pid, "ot", model.Answer{Text: "this is shit"}); !errors.Is(err, ErrRejected) {
		t.Fatalf("want ErrRejected, got %v", err)
	}
	if _, err := s.Respond(pid, "ot", model.Answer{Text: "this is great"}); err != nil {
		t.Fatal(err)
	}
}

func TestRespond_OpenText_MaskAndModeration(t *testing.T) {
	p := deck()
	p.Settings.TextModeration = true
	_, s, _, _ := started(t, p)
	goTo(t, s, "ot")
	pid := join(t, s, 1)[0]
	rc, err := s.Respond(pid, "ot", model.Answer{Text: "what the fuck"})
	if err != nil || !rc.Pending {
		t.Fatalf("%v %+v", err, rc)
	}
	pr := s.Snapshot().Results
	if len(pr.Entries) != 1 || pr.Entries[0].Body != "what the f***" || pr.Entries[0].Status != store.StatusPending {
		t.Fatalf("presenter view: %+v", pr.Entries)
	}
	s.Control(Control{Action: "show_results"})
	s.pres.Settings.ResultsOnPhones = true
	if got := s.ParticipantSnapshot().Results; got != nil && len(got.Entries) != 0 {
		t.Fatal("pending entries must not reach participants")
	}
	if err := s.Control(Control{Action: "entry_status", Target: pr.Entries[0].ID, Status: "visible"}); err != nil {
		t.Fatal(err)
	}
	if got := s.ParticipantSnapshot().Results; got == nil || len(got.Entries) != 1 || got.Entries[0].Status != "" {
		t.Fatalf("approved entry missing or leaks status: %+v", got)
	}
	if err := s.Control(Control{Action: "entry_status", Target: "nope", Status: "visible"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "entry_status", Target: pr.Entries[0].ID, Status: "answered"}); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
}

func TestRespond_OpenText_SlideCapacity(t *testing.T) {
	c := cfg()
	c.MaxOpenTextPerSlide = 2
	p := deck()
	m, _ := newMgr(t, newFake(p), c)
	s, _ := m.Get(context.Background(), p.ID)
	s.Control(Control{Action: "start"})
	goTo(t, s, "ot")
	pids := join(t, s, 3)
	s.Respond(pids[0], "ot", model.Answer{Text: "a"})
	s.Respond(pids[1], "ot", model.Answer{Text: "b"})
	if _, err := s.Respond(pids[2], "ot", model.Answer{Text: "c"}); !errors.Is(err, ErrLimit) {
		t.Fatalf("slide capacity: %v", err)
	}
}

func TestRespond_ScaleAndRanking(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "sc")
	pids := join(t, s, 3)
	s.Respond(pids[0], "sc", model.Answer{Scores: map[string]int{"s1": 5, "s2": 1}})
	s.Respond(pids[1], "sc", model.Answer{Scores: map[string]int{"s1": 4}})
	if _, err := s.Respond(pids[2], "sc", model.Answer{Scores: map[string]int{"s1": 6}}); err == nil {
		t.Fatal("out of range accepted")
	}
	r, _ := s.ResultsFor("sc")
	if r.Statements[0].Average != 4.5 || r.Statements[0].Count != 2 || r.Statements[0].Histogram[4] != 1 || r.Statements[1].Count != 1 {
		t.Fatalf("%+v", r.Statements)
	}
	goTo(t, s, "rk")
	s.Respond(pids[0], "rk", model.Answer{Order: []string{"z", "y", "x"}})
	s.Respond(pids[1], "rk", model.Answer{Order: []string{"z", "x"}})
	r, _ = s.ResultsFor("rk")
	if r.Ranking[0].ID != "z" || r.Ranking[0].Score != 3 || r.Ranking[0].AvgPosition != 1 {
		t.Fatalf("%+v", r.Ranking)
	}
}

func TestQuiz_ScoringTimingLeaderboard(t *testing.T) {
	_, s, ck, _ := started(t, deck())
	goTo(t, s, "qz")
	pids := join(t, s, 4)
	s.SetNickname(pids[0], "Ada")
	if f := s.ParticipantSnapshot(); f.Quiz == nil || f.Slide.Correct != nil || f.ResultsVisible {
		t.Fatalf("quiz must start hidden: %+v", f.Quiz)
	}
	s.Respond(pids[0], "qz", model.Answer{Choices: []string{"a"}}) // t=0 → 1000
	ck.add(5 * time.Second)
	s.Respond(pids[1], "qz", model.Answer{Choices: []string{"a"}}) // t=5s → 750
	s.Respond(pids[2], "qz", model.Answer{Choices: []string{"b"}}) // wrong → 0
	if _, err := s.Respond(pids[0], "qz", model.Answer{Choices: []string{"b"}}); !errors.Is(err, ErrAlreadyAnswered) {
		t.Fatal(err)
	}
	ck.add(6500 * time.Millisecond) // 11.5s: within grace (10s + 1.5s)
	if _, err := s.Respond(pids[3], "qz", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatalf("grace period: %v", err)
	}
	ck.add(time.Second)
	s.tick() // auto reveal at deadline
	st := s.State()
	if !st.Revealed || !st.ResultsVisible {
		t.Fatal("quiz not auto-revealed")
	}
	if _, err := s.Respond("p003", "qz", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrAlreadyAnswered) && !errors.Is(err, ErrTimeUp) {
		t.Fatal(err)
	}
	pf := s.ParticipantSnapshot()
	if len(pf.Slide.Correct) != 1 || pf.Results == nil || !pf.Results.Options[0].Correct {
		t.Fatalf("reveal must show correct answer to participants: %+v", pf.Slide)
	}
	mine, _ := s.Mine(pids[1])
	if mine.Score != 750 {
		t.Fatalf("score %d", mine.Score)
	}
	goTo(t, s, "lb")
	lb := s.ParticipantSnapshot().Results.Leaderboard
	if len(lb) != 4 || lb[0].Nickname != "Ada" || lb[0].Score != 1000 || lb[1].Score != 750 || lb[2].Score != 500 || lb[3].Score != 0 {
		t.Fatalf("leaderboard %+v", lb)
	}
	// Going back to an answered quiz shows it finished.
	goTo(t, s, "qz")
	if st := s.State(); !st.Revealed {
		t.Fatal("re-entered answered quiz must be revealed")
	}
	if _, err := s.Respond(pids[3], "qz", model.Answer{Choices: []string{"a"}}); err == nil {
		t.Fatal("answer after reveal accepted")
	}
	// Restart timer allows a fresh window after reset.
	s.Control(Control{Action: "reset"})
	if st := s.State(); st.Revealed || st.Rounds["qz"] != 1 {
		t.Fatalf("%+v", st)
	}
	if _, err := s.Respond(pids[0], "qz", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "restart_timer"}); err != nil {
		t.Fatal(err)
	}
}

func TestQuiz_TimeUpBoundary(t *testing.T) {
	_, s, ck, _ := started(t, deck())
	goTo(t, s, "qz")
	pid := join(t, s, 1)[0]
	ck.add(10*time.Second + quizGraceMS*time.Millisecond + time.Millisecond)
	if _, err := s.Respond(pid, "qz", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrTimeUp) {
		t.Fatalf("want ErrTimeUp, got %v", err)
	}
}

func TestQuizScore_Boundary(t *testing.T) {
	sl := &model.Slide{Type: model.Quiz, Correct: []string{"a"}, TimeLimit: 10, Points: 1000}
	cases := []struct {
		choices []string
		elapsed int64
		want    int
	}{
		{[]string{"a"}, 0, 1000}, {[]string{"a"}, -50, 1000}, {[]string{"a"}, 10000, 500},
		{[]string{"a"}, 99999, 500}, {[]string{"a"}, 5000, 750}, {[]string{"b"}, 0, 0},
		{[]string{"a", "b"}, 0, 0}, {nil, 0, 0},
	}
	for _, c := range cases {
		if got := quizScore(sl, model.Answer{Choices: c.choices}, c.elapsed); got != c.want {
			t.Errorf("quizScore(%v,%d)=%d want %d", c.choices, c.elapsed, got, c.want)
		}
	}
}

func TestLeaderboard_TiesAndLimit(t *testing.T) {
	scores := map[string]int{"a": 10, "b": 10, "c": 5, "d": 1}
	lb := leaderboard(scores, func(s string) string { return s }, nil, 3)
	if len(lb) != 3 || lb[0].Rank != 1 || lb[1].Rank != 1 || lb[2].Rank != 3 || lb[0].Nickname != "a" {
		t.Fatalf("%+v", lb)
	}
	if len(leaderboard(nil, FunName, nil, 10)) != 0 {
		t.Fatal("empty")
	}
}

func TestAudiencePace(t *testing.T) {
	p := deck()
	p.Settings.Pace = "audience"
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	// Any non-quiz interactive slide may be answered, even when locked.
	s.Control(Control{Action: "lock"})
	if _, err := s.Respond(pid, "sc", model.Answer{Scores: map[string]int{"s1": 3}}); err != nil {
		t.Fatal(err)
	}
	f := s.ParticipantSnapshot()
	if f.Slide != nil || f.Deck == "" {
		t.Fatalf("audience pace frame: slide=%v deck=%q", f.Slide, f.Deck)
	}
	all := aheadAll(t, s, pid)
	if len(all) != 5 {
		t.Fatalf("audience pace slides=%d", len(all))
	}
	for _, sl := range all {
		if sl.Type == model.Quiz || len(sl.Correct) > 0 {
			t.Fatal("quiz leaked into audience pace")
		}
	}
	// Quiz still follows the presenter.
	if _, err := s.Respond(pid, "qz", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrNotCurrent) {
		t.Fatal(err)
	}
}

// ---- Q&A, nicknames, reactions ----

func TestQA_Logical(t *testing.T) {
	p := deck()
	p.Settings.QAModeration = true
	_, s, _, _ := started(t, p)
	pids := join(t, s, 3)
	s.SetNickname(pids[0], "Ada")
	q, err := s.Ask(pids[0], "  Why   is the sky blue? ", false)
	if err != nil || q.Status != store.StatusPending || q.Nickname != "Ada" || q.Body != "Why is the sky blue?" {
		t.Fatalf("%v %+v", err, q)
	}
	if _, err := s.Upvote(pids[1], q.ID, true); !errors.Is(err, ErrNotFound) {
		t.Fatal("upvoting a pending question must fail")
	}
	if len(s.ParticipantSnapshot().Questions) != 0 {
		t.Fatal("pending question visible to participants")
	}
	s.Control(Control{Action: "question_status", Target: q.ID, Status: "visible"})
	anon, _ := s.Ask(pids[1], "Anonymous one", true)
	s.Control(Control{Action: "question_status", Target: anon.ID, Status: "visible"})
	if anon.Nickname != "" {
		t.Fatal("anonymous question carries nickname")
	}
	n, _ := s.Upvote(pids[1], anon.ID, true)
	n, _ = s.Upvote(pids[1], anon.ID, true) // idempotent
	n, _ = s.Upvote(pids[2], anon.ID, true)
	if n != 2 {
		t.Fatal(n)
	}
	n, _ = s.Upvote(pids[2], anon.ID, false)
	if n != 1 {
		t.Fatal(n)
	}
	qs := s.ParticipantSnapshot().Questions
	if len(qs) != 2 || qs[0].ID != anon.ID {
		t.Fatalf("most voted first: %+v", qs)
	}
	s.Control(Control{Action: "question_status", Target: anon.ID, Status: "answered"})
	qs = s.ParticipantSnapshot().Questions
	if qs[1].ID != anon.ID {
		t.Fatal("answered questions sink to the bottom")
	}
	mine, _ := s.Mine(pids[1])
	if len(mine.Votes) != 1 || mine.Votes[0] != anon.ID {
		t.Fatalf("%+v", mine.Votes)
	}
	if err := s.Control(Control{Action: "question_status", Target: "nope", Status: "visible"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "question_status", Target: q.ID, Status: "weird"}); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "question_delete", Target: q.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "question_delete", Target: q.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.Ask(pids[0], "   ", false); !model.IsValidation(err) {
		t.Fatal("blank question accepted")
	}
	if _, err := s.Ask("ghost", "x", false); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	if _, err := s.Upvote("ghost", anon.ID, true); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
}

func TestQA_LimitsAndDisabled(t *testing.T) {
	p := deck()
	p.Settings.Profanity = "block"
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	if _, err := s.Ask(pid, "you are a cunt", false); !errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Ask(pid, fmt.Sprintf("q%d", i), false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Ask(pid, "one too many", false); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	s.pres.Settings.QAEnabled = false
	if _, err := s.Ask(pid, "x", false); !errors.Is(err, ErrQADisabled) {
		t.Fatal(err)
	}
	if _, err := s.Upvote(pid, "x", true); !errors.Is(err, ErrQADisabled) {
		t.Fatal(err)
	}
}

func TestNickname_Logical(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pid := join(t, s, 1)[0]
	if _, err := s.SetNickname(pid, "fuck you"); !errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
	name, _ := s.SetNickname(pid, "  Åsa‮  ")
	if name != "Åsa" {
		t.Fatalf("%q", name)
	}
	name, _ = s.SetNickname(pid, "")
	if name != FunName(pid) {
		t.Fatal(name)
	}
	if _, err := s.SetNickname("ghost", "x"); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
}

func TestReact_Logical(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pid := join(t, s, 1)[0]
	sub := s.Subscribe(AudiencePresenter)
	<-sub.C
	for i := 0; i < 3; i++ {
		if err := s.React(pid, "clap"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.React(pid, "<script>"); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	if err := s.React("ghost", "clap"); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	s.tick()
	f := decodePr(t, <-sub.C)
	// Keys of the first version count as their emoji (clap: 1f44f).
	if f.Reactions["1f44f"] != 3 || len(f.Reactions) != 1 {
		t.Fatalf("%+v", f.Reactions)
	}
	s.React(pid, "like")
	s.tick()
	if f := decodePr(t, <-sub.C); f.Reactions["1f44f"] != 0 || f.Reactions["1f44d"] != 1 || len(f.Reactions) != 1 {
		t.Fatal("reactions must reset after each broadcast")
	}
	s.pres.Settings.Reactions = false
	if err := s.React(pid, "clap"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

// ---- presenter controls ----

func TestControl_Navigation_Boundary(t *testing.T) {
	_, s, _, _ := started(t, deck())
	if err := s.Control(Control{Action: "prev"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("prev at first slide")
	}
	for i := 1; i < len(s.pres.Slides); i++ {
		if err := s.Control(Control{Action: "next"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Control(Control{Action: "next"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("next past last slide")
	}
	if err := s.Control(Control{Action: "prev"}); err != nil {
		t.Fatal(err)
	}
	for _, idx := range []int{-1, len(s.pres.Slides), 1 << 30} {
		if err := s.Control(Control{Action: "goto", Index: idx}); !errors.Is(err, ErrBadAction) {
			t.Fatalf("goto %d accepted", idx)
		}
	}
	if err := s.Control(Control{Action: "explode"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("unknown action")
	}
	if err := s.Control(Control{Action: "reveal"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("reveal on non-quiz")
	}
	if err := s.Control(Control{Action: "restart_timer"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("restart on non-quiz")
	}
	if err := s.Control(Control{Action: "hide_word", Word: "x"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("hide_word on non-cloud")
	}
	if err := s.Control(Control{Action: "reset", Target: "ghost"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("reset unknown target")
	}
}

func TestControl_ResultsVisibility(t *testing.T) {
	p := deck()
	p.Settings.HideResults = true
	p.Settings.ResultsOnPhones = true
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	s.Respond(pid, "mc", model.Answer{Choices: []string{"a"}})
	if f := s.ParticipantSnapshot(); f.ResultsVisible || f.Results != nil {
		t.Fatal("hide_results setting ignored")
	}
	s.Control(Control{Action: "show_results"})
	if f := s.ParticipantSnapshot(); !f.ResultsVisible || f.Results == nil || f.Results.Options[0].Count != 1 {
		t.Fatal("results not shown")
	}
	s.Control(Control{Action: "hide_results"})
	if s.ParticipantSnapshot().Results != nil {
		t.Fatal("results still shown")
	}
	// Presenter always sees results.
	if s.Snapshot().Results == nil {
		t.Fatal("presenter results missing")
	}
}

func TestControl_ResetRounds(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pids := join(t, s, 2)
	s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}})
	s.Control(Control{Action: "reset"})
	if r, _ := s.ResultsFor("mc"); r.Respondents != 0 || r.Round != 1 {
		t.Fatalf("%+v", r)
	}
	// After reset the participant can vote again (new round).
	if _, err := s.Respond(pids[0], "mc", model.Answer{Choices: []string{"b"}}); err != nil {
		t.Fatal(err)
	}
	goTo(t, s, "wc")
	s.Respond(pids[1], "wc", model.Answer{Words: []string{"x"}})
	s.Control(Control{Action: "hide_word", Word: "x"})
	s.Control(Control{Action: "reset", Target: "mc"})
	if r, _ := s.ResultsFor("wc"); len(r.Words) != 0 {
		t.Fatal("hidden word reappeared after resetting another slide")
	}
	s.Control(Control{Action: "reset_all"})
	st := s.State()
	if st.Rounds["mc"] != 3 || st.Rounds["wc"] != 1 || len(st.HiddenWords) != 0 {
		t.Fatalf("%+v", st)
	}
	if r, _ := s.ResultsFor("wc"); r.Respondents != 0 {
		t.Fatal("reset_all")
	}
}

func TestControl_StartIdempotent(t *testing.T) {
	_, s, ck, _ := started(t, deck())
	first := s.State().StartedAt
	ck.add(time.Minute)
	s.Control(Control{Action: "start"})
	if s.State().StartedAt != first {
		t.Fatal("start must not reset the start time")
	}
}

// ---- frames & subscribers ----

func TestFrames_ParticipantProjection_Security(t *testing.T) {
	_, s, _, _ := started(t, deck())
	b, _ := json.Marshal(s.ParticipantSnapshot())
	for _, secret := range []string{"secret notes", `"notes"`, `"correct"`} {
		if containsStr(string(b), secret) {
			t.Fatalf("participant frame leaks %s: %s", secret, b)
		}
	}
	goTo(t, s, "qz")
	b, _ = json.Marshal(s.ParticipantSnapshot())
	if containsStr(string(b), `"correct"`) {
		t.Fatal("quiz answer leaked before reveal")
	}
	s.Control(Control{Action: "stop"})
	if f := s.ParticipantSnapshot(); f.Slide != nil || f.Active {
		t.Fatal("inactive presentation must not expose slides")
	}
}

func containsStr(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestFrames_Presenter(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pids := join(t, s, 2)
	s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}})
	f := s.Snapshot()
	if f.Slide.Notes != "secret notes" || f.Next == nil || f.Next.ID != "wc" || f.Respondents["mc"] != 1 || f.Participants != 2 {
		t.Fatalf("%+v", f)
	}
	if f.State.Rounds != nil {
		t.Fatal("internal round map must not be sent")
	}
	goTo(t, s, "ct")
	if f := s.Snapshot(); f.Next != nil {
		t.Fatal("last slide has no next")
	}
}

func TestSubscribe_LatestWins(t *testing.T) {
	m, s, _, _ := started(t, deck())
	sub := s.Subscribe(AudienceParticipant)
	first := decodeP(t, <-sub.C)
	pid := join(t, s, 1)[0]
	// Several ticks without reading: only the newest frame is kept.
	for i := 0; i < 5; i++ {
		s.Respond(pid, "mc", model.Answer{Choices: []string{[]string{"a", "b"}[i%2]}})
		s.tick()
	}
	latest := decodeP(t, <-sub.C)
	if latest.Version <= first.Version {
		t.Fatal("stale frame")
	}
	select {
	case <-sub.C:
		t.Fatal("frames must not queue up")
	default:
	}
	if m.Stats().Dropped == 0 {
		t.Fatal("dropped frames not counted")
	}
	// No change → no broadcast.
	s.tick()
	select {
	case <-sub.C:
		t.Fatal("broadcast without changes")
	default:
	}
	s.heartbeat()
	if string(<-sub.C) != string(heartbeatFrame) {
		t.Fatal("heartbeat")
	}
	// Online count reaches presenters.
	ps := s.Subscribe(AudiencePresenter)
	if f := decodePr(t, <-ps.C); f.Online != 1 {
		t.Fatalf("online %d", f.Online)
	}
	s.Unsubscribe(sub)
	s.tick()
	if f := decodePr(t, <-ps.C); f.Online != 0 {
		t.Fatal("online not decremented")
	}
}

func TestPersistState_Resilience(t *testing.T) {
	_, s, _, st := started(t, deck())
	st.saveErr = errors.New("disk full")
	s.persistState(false)
	if !s.stateDirty {
		t.Fatal("failed save must stay dirty for retry")
	}
	st.saveErr = nil
	s.persistState(false)
	if s.stateDirty {
		t.Fatal("not cleared after successful save")
	}
	s.persistState(false) // nothing to do
}

func TestBusyQueue_Resilience(t *testing.T) {
	c := cfg()
	c.QueueCapacity = 1
	p := deck()
	st := newFake(p)
	st.applyWait = make(chan struct{})
	m, _ := newMgr(t, st, c)
	defer close(st.applyWait)
	s, _ := m.Get(context.Background(), p.ID)
	s.Control(Control{Action: "start"})
	var busy bool
	for i := 0; i < 50 && !busy; i++ {
		if _, err := s.Join("", fmt.Sprintf("b%d", i)); errors.Is(err, ErrBusy) {
			busy = true
		}
	}
	if !busy {
		t.Fatal("full queue must surface ErrBusy")
	}
	if len(s.participants) >= 50 {
		t.Fatal("state mutated despite busy")
	}
}

func TestUpdatePresentation_Logical(t *testing.T) {
	_, s, _, _ := started(t, deck())
	goTo(t, s, "sc")
	p := *s.pres
	p.Slides = append([]model.Slide{{ID: "new", Type: model.Content, Title: "New"}}, p.Slides...)
	s.UpdatePresentation(&p)
	if s.State().SlideIndex != 4 {
		t.Fatalf("current slide should follow its id, got %d", s.State().SlideIndex)
	}
	q := p
	q.Slides = q.Slides[:2]
	s.UpdatePresentation(&q)
	if s.State().SlideIndex != 1 {
		t.Fatal("index must clamp when the current slide is removed")
	}
	empty := p
	empty.Slides = nil
	s.UpdatePresentation(&empty)
	if s.Snapshot().Slide != nil || s.ParticipantSnapshot().Slide != nil {
		t.Fatal("empty deck")
	}
	if err := s.Control(Control{Action: "reset"}); !errors.Is(err, ErrBadAction) {
		t.Fatal("reset with no slides")
	}
}

func TestTranscript(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pids := join(t, s, 2)
	goTo(t, s, "ot")
	s.Respond(pids[0], "ot", model.Answer{Text: "more coffee"})
	q, _ := s.Ask(pids[0], "When is lunch?", false)
	s.Upvote(pids[1], q.ID, true)
	tr := s.Transcript()
	if len(tr) != 2 || tr[0] != "more coffee" || tr[1] != "When is lunch?\nWhen is lunch?\n" {
		t.Fatalf("%q", tr)
	}
}

func TestMine_Negative(t *testing.T) {
	_, s, _, _ := started(t, deck())
	if _, err := s.Mine("ghost"); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
}

// ---- determinism ----

func TestFunName_Determinism(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		id := fmt.Sprintf("pid-%d", i)
		a, b := FunName(id), FunName(id)
		if a != b || a == "" {
			t.Fatal("FunName not deterministic")
		}
		seen[a] = true
	}
	if len(seen) < 100 {
		t.Fatalf("too few distinct names: %d", len(seen))
	}
}

func TestTally_Determinism(t *testing.T) {
	p := deck()
	sl, _ := p.SlideByID("wc")
	d := newSlideData(0)
	for i, w := range []string{"b", "a", "c", "a", "b", "d"} {
		d.addEntry(&store.Entry{ID: fmt.Sprint(i), Body: w, Status: store.StatusVisible, ParticipantID: fmt.Sprint(i)})
	}
	first, _ := json.Marshal(tally(sl, d, nil, true, true))
	for i := 0; i < 20; i++ {
		again, _ := json.Marshal(tally(sl, d, nil, true, true))
		if string(again) != string(first) {
			t.Fatal("tally output not deterministic")
		}
	}
	r := tally(sl, d, nil, true, true)
	if r.Words[0].Text != "a" || r.Words[1].Text != "b" || r.Words[2].Text != "c" {
		t.Fatalf("ties must sort alphabetically: %+v", r.Words)
	}
}

func TestTally_SizeCaps(t *testing.T) {
	p := deck()
	wc, _ := p.SlideByID("wc")
	ot, _ := p.SlideByID("ot")
	d := newSlideData(0)
	for i := 0; i < MaxWords+50; i++ {
		d.addEntry(&store.Entry{ID: fmt.Sprint(i), Body: fmt.Sprintf("w%d", i), Status: store.StatusVisible, ParticipantID: "x"})
	}
	if n := len(tally(wc, d, nil, true, true).Words); n != MaxWords {
		t.Fatalf("words not capped: %d", n)
	}
	d2 := newSlideData(0)
	for i := 0; i < MaxEntriesShown+20; i++ {
		d2.addEntry(&store.Entry{ID: fmt.Sprint(i), Body: "x", Status: store.StatusVisible, ParticipantID: "x"})
	}
	if n := len(tally(ot, d2, nil, true, true).Entries); n != MaxEntriesShown {
		t.Fatalf("entries not capped: %d", n)
	}
	// Scale responses with corrupt values are ignored.
	sc, _ := p.SlideByID("sc")
	d3 := newSlideData(0)
	d3.responses["a"] = &store.Response{Answer: model.Answer{Scores: map[string]int{"s1": 99}}}
	if r := tally(sc, d3, nil, true, true); r.Statements[0].Count != 0 {
		t.Fatal("out-of-range stored score counted")
	}
}

// ---- persistence integration with the real SQLite store ----

func TestRestore_Integration(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "r.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := deck()
	if err := st.CreatePresentation(ctx, p, 6); err != nil {
		t.Fatal(err)
	}
	m1 := NewManager(cfg(), st, moderation.New(nil, nil), quiet)
	s, _ := m1.Get(ctx, p.ID)
	s.Control(Control{Action: "start"})
	pids := join(t, s, 3)
	s.SetNickname(pids[0], "Ada")
	s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}})
	s.Respond(pids[1], "mc", model.Answer{Choices: []string{"b"}})
	s.Control(Control{Action: "reset"}) // round 1: old answers become history
	s.Respond(pids[2], "mc", model.Answer{Choices: []string{"c"}})
	goTo(t, s, "ot")
	s.Respond(pids[0], "ot", model.Answer{Text: "hello"})
	q, _ := s.Ask(pids[1], "Question?", false)
	s.Upvote(pids[2], q.ID, true)
	goTo(t, s, "mc")
	m1.Close() // flushes writes and state

	m2 := NewManager(cfg(), st, moderation.New(nil, nil), quiet)
	defer m2.Close()
	s2, err := m2.Get(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	stt := s2.State()
	if !stt.Active || stt.Rounds["mc"] != 1 || stt.SlideIndex != 0 {
		t.Fatalf("state not restored: %+v", stt)
	}
	r, _ := s2.ResultsFor("mc")
	if r.Respondents != 1 || r.Options[2].Count != 1 {
		t.Fatalf("only the current round must be restored: %+v", r)
	}
	r, _ = s2.ResultsFor("ot")
	if len(r.Entries) != 1 || r.Entries[0].Body != "hello" {
		t.Fatal("entries not restored")
	}
	mine, _ := s2.Mine(pids[2])
	if len(mine.Votes) != 1 || mine.Nickname == "" {
		t.Fatalf("%+v", mine)
	}
	if mine0, _ := s2.Mine(pids[0]); mine0.Nickname != "Ada" {
		t.Fatal("nickname not restored")
	}
	if _, err := s2.Join(pids[1], "x"); err != nil {
		t.Fatal(err)
	}
}

// ---- concurrency ----

func TestConcurrency_ThousandsOfVoters(t *testing.T) {
	c := cfg()
	c.MaxParticipants = 5000
	p := deck()
	st := newFake(p)
	m, _ := newMgr(t, st, c)
	s, _ := m.Get(context.Background(), p.ID)
	s.Control(Control{Action: "start"})
	subs := make([]*Subscriber, 50)
	for i := range subs {
		subs[i] = s.Subscribe(AudienceParticipant)
	}
	const n = 2000
	var wg sync.WaitGroup
	var errs atomic.Int32
	stop := make(chan struct{})
	go func() { // concurrent ticker + readers
		for {
			select {
			case <-stop:
				return
			default:
				s.tick()
				for _, sub := range subs {
					select {
					case <-sub.C:
					default:
					}
				}
			}
		}
	}()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pid, err := s.Join("", fmt.Sprintf("v%05d", i))
			if err != nil {
				errs.Add(1)
				return
			}
			if _, err := s.Respond(pid, "mc", model.Answer{Choices: []string{[]string{"a", "b", "c"}[i%3]}}); err != nil {
				errs.Add(1)
			}
		}(i)
	}
	wg.Wait()
	close(stop)
	if errs.Load() != 0 {
		t.Fatalf("%d errors", errs.Load())
	}
	r, _ := s.ResultsFor("mc")
	total := 0
	for _, o := range r.Options {
		total += o.Count
	}
	if r.Respondents != n || total != n {
		t.Fatalf("lost votes: respondents=%d total=%d", r.Respondents, total)
	}
	m.Flush()
	if got := st.opCount(); got != 2*n {
		t.Fatalf("persisted %d ops, want %d", got, 2*n)
	}
}

// ---- writer ----

func TestWriter_BatchingAndFailure(t *testing.T) {
	var mu sync.Mutex
	var batches []int
	fail := atomic.Bool{}
	w := newWriter(func(_ context.Context, ops []store.Op) error {
		mu.Lock()
		batches = append(batches, len(ops))
		mu.Unlock()
		if fail.Load() {
			return errors.New("db down")
		}
		return nil
	}, 5000, time.Hour, time.Millisecond, 100, quiet)
	for i := 0; i < 250; i++ {
		if !w.enqueue(store.PutParticipant{}) {
			t.Fatal("enqueue failed")
		}
	}
	w.Flush()
	mu.Lock()
	total := 0
	for _, b := range batches {
		total += b
		if b > 100 {
			t.Fatalf("batch too large: %d", b)
		}
	}
	mu.Unlock()
	if total != 250 || w.written.Load() != 250 {
		t.Fatalf("total %d written %d", total, w.written.Load())
	}
	fail.Store(true)
	w.enqueue(store.PutParticipant{})
	w.Flush()
	if w.failed.Load() != 1 {
		t.Fatal("failure not counted")
	}
	w.Flush() // empty flush
	w.close()
	w.close()
	if w.enqueue(store.PutParticipant{}) {
		t.Fatal("enqueue after close")
	}
	w.Flush() // no-op after close
}

func TestWriter_TickerFlush(t *testing.T) {
	done := make(chan struct{}, 1)
	w := newWriter(func(context.Context, []store.Op) error { done <- struct{}{}; return nil }, 10, 5*time.Millisecond, time.Millisecond, 1000, quiet)
	defer w.close()
	w.enqueue(store.PutParticipant{})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ticker did not flush")
	}
}

func TestWriter_CloseFlushesPending(t *testing.T) {
	var n atomic.Int32
	w := newWriter(func(_ context.Context, ops []store.Op) error { n.Add(int32(len(ops))); return nil }, 10, time.Hour, time.Millisecond, 1000, quiet)
	w.enqueue(store.PutParticipant{})
	w.enqueue(store.PutParticipant{})
	w.close()
	if n.Load() != 2 {
		t.Fatalf("close lost %d ops", 2-n.Load())
	}
}

func TestPublicSettingsOf(t *testing.T) {
	s := model.Settings{Theme: "dark", QAModeration: true, Profanity: "block", Nicknames: true}
	p := PublicSettingsOf(s)
	if p.Theme != "dark" || !p.Nicknames {
		t.Fatal(p)
	}
	b, _ := json.Marshal(p)
	if containsStr(string(b), "profanity") || containsStr(string(b), "qa_moderation") {
		t.Fatal("moderation settings leak to participants")
	}
}

// Phones get the logo's look (for its opacity and plate) only with a logo,
// and a copy, not the presentation's own value.
func TestPublicSettingsOf_LogoStyle(t *testing.T) {
	st := &model.LogoStyle{Position: model.LogoTopLeft, Size: "small", Opacity: 80, Plate: "white", PlateOpacity: 60}
	if p := PublicSettingsOf(model.Settings{LogoStyle: st}); p.LogoStyle != nil {
		t.Fatal("logo style without a logo")
	}
	p := PublicSettingsOf(model.Settings{Logo: "/media/x", LogoStyle: st})
	if p.LogoStyle == nil || *p.LogoStyle != *st || p.LogoStyle == st {
		t.Fatalf("%+v", p.LogoStyle)
	}
	if p := PublicSettingsOf(model.Settings{Logo: "/media/x"}); p.LogoStyle != nil {
		t.Fatal("default look sent as a style")
	}
}

// An administrator changes the word list and the default mode at runtime:
// the next answer is filtered by the new settings.
func TestSetModeration_Live(t *testing.T) {
	m, s, _, _ := started(t, deck())
	goTo(t, s, "ot")
	pid := join(t, s, 1)[0]
	if _, err := s.Respond(pid, "ot", model.Answer{Text: "pineapple pizza"}); err != nil {
		t.Fatal(err)
	}
	m.SetModeration(moderation.New([]string{"pineapple"}, nil), moderation.ModeBlock)
	if _, err := s.Respond(pid, "ot", model.Answer{Text: "pineapple again"}); !errors.Is(err, ErrRejected) {
		t.Fatalf("new word list not applied: %v", err)
	}
	if !m.Offensive("pineapple") {
		t.Fatal("join code vetting uses the old list")
	}
	m.SetModeration(moderation.New(nil, nil), "")
	if s.filterMode() != moderation.ModeMask {
		t.Fatal("empty mode should mean mask")
	}
	m.SetMinGroup(9)
	s.mu.Lock()
	k := s.minGroup()
	s.mu.Unlock()
	if k != 9 {
		t.Fatalf("min group %d", k)
	}
}
