package live

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// countdownDeck covers the countdown options in presenter pace: an
// automatic countdown that only shows the clock, a content slide (break)
// with an automatic countdown on phones only, and a manual countdown on a
// question shown on the big screen only.
func countdownDeck() *model.Presentation {
	p := &model.Presentation{ID: "cd", Title: "Countdowns", Code: "246810",
		Slides: []model.Slide{
			{ID: "mc", Type: model.MultipleChoice, Title: "MC", Options: []model.Option{opt("a", "A"), opt("b", "B")},
				Timer: 30, TimerStart: model.TimerStartAuto, TimerEnd: model.TimerEndShow},
			{ID: "brk", Type: model.Content, Title: "Break: 5 minutes", Timer: 300, TimerStart: model.TimerStartAuto, TimerShow: model.TimerShowPhones},
			{ID: "wc", Type: model.WordCloud, Title: "WC", Timer: 20, TimerShow: model.TimerShowScreen},
			{ID: "talk", Type: model.Content, Title: "Discuss", Timer: 60},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestCountdown_LogicAutoStartShowOnly(t *testing.T) {
	_, s, ck, _ := started(t, countdownDeck())
	pid := join(t, s, 1)[0]
	tv := s.Snapshot().Timer
	if tv == nil || !tv.Running || !tv.Auto || tv.Lock || tv.Deadline != ck.now().UnixMilli()+30000 {
		t.Fatalf("auto countdown on start = %+v", tv)
	}
	ck.add(31 * time.Second)
	s.tick()
	st := s.State()
	if !st.TimerExpired || st.Locked {
		t.Fatalf("show-only countdown must not lock: %+v", st)
	}
	if _, err := s.Respond(pid, "mc", choose("a")); err != nil {
		t.Fatalf("answers stay open after a show-only countdown: %v", err)
	}
	// Restarting or adding time never unlocks what the presenter locked.
	ctl(t, s, "lock")
	ctl(t, s, "timer_add")
	if st := s.State(); !st.Locked || !st.TimerRunning {
		t.Fatalf("+30 s on a show-only countdown: %+v", st)
	}
	ctl(t, s, "timer_stop")
	ctl(t, s, "timer_start")
	if !s.State().Locked {
		t.Fatal("start must not unlock a show-only slide")
	}
}

func TestCountdown_LogicContentSlideAndPlaces(t *testing.T) {
	_, s, ck, _ := started(t, countdownDeck())
	goTo(t, s, "brk")
	tv := s.Snapshot().Timer
	if tv == nil || !tv.Running || tv.Lock || tv.Show != model.TimerShowPhones || tv.Duration != 300 {
		t.Fatalf("break countdown = %+v", tv)
	}
	if pf := s.ParticipantSnapshot(); pf.Timer == nil || pf.Slide.TimerShow != model.TimerShowPhones || pf.Slide.TimerStart != model.TimerStartAuto {
		t.Fatalf("phones must see the break countdown: %+v", pf.Timer)
	}
	s.mu.Lock()
	scr := s.screenFrame()
	s.mu.Unlock()
	if scr.Timer != nil {
		t.Fatal("a phones-only countdown must not reach the big screen")
	}
	ck.add(301 * time.Second)
	s.tick()
	if st := s.State(); !st.TimerExpired || st.Locked {
		t.Fatalf("content countdown at zero = %+v", st)
	}
	// Screen-only countdown: not on phones, still on the screen; manual.
	goTo(t, s, "wc")
	if tv := s.Snapshot().Timer; tv == nil || tv.Running || !tv.Lock || tv.Show != model.TimerShowScreen {
		t.Fatalf("manual screen countdown = %+v", tv)
	}
	if pf := s.ParticipantSnapshot(); pf.Timer != nil {
		t.Fatal("a screen-only countdown must not reach phones")
	}
	s.mu.Lock()
	scr = s.screenFrame()
	s.mu.Unlock()
	if scr.Timer == nil {
		t.Fatal("the big screen shows a screen-only countdown")
	}
	// A manual countdown on a content slide: the presenter starts it.
	goTo(t, s, "talk")
	if tv := s.Snapshot().Timer; tv == nil || tv.Running {
		t.Fatalf("manual content countdown = %+v", tv)
	}
	ctl(t, s, "timer_start")
	ck.add(61 * time.Second)
	s.tick()
	if st := s.State(); !st.TimerExpired || st.Locked {
		t.Fatalf("content slide must never lock: %+v", st)
	}
}

func TestCountdown_EdgeAutoStartWaitsForSession(t *testing.T) {
	p := countdownDeck()
	st := newFake(p)
	m, ck := newMgr(t, st, cfg())
	s, err := m.Get(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if tv := s.Snapshot().Timer; tv != nil && tv.Running {
		t.Fatalf("nothing runs before the session starts: %+v", tv)
	}
	ck.add(time.Hour)
	ctl(t, s, "start")
	if tv := s.Snapshot().Timer; tv == nil || !tv.Running || tv.Deadline != ck.now().UnixMilli()+30000 {
		t.Fatalf("starting the session starts the automatic countdown: %+v", tv)
	}
}

func TestCountdown_LogicAudiencePaceContentOnScreen(t *testing.T) {
	// In a self-paced survey a content slide is still shown by the
	// presenter on the big screen, with its own presenter clock.
	p := countdownDeck()
	p.Settings.Pace = "audience"
	_, s, _, _ := started(t, p)
	goTo(t, s, "brk")
	if tv := s.Snapshot().Timer; tv == nil || !tv.Running {
		t.Fatalf("content countdown in a self-paced survey = %+v", tv)
	}
	goTo(t, s, "wc")
	if tv := s.Snapshot().Timer; tv != nil {
		t.Fatalf("questions in a self-paced survey have no presenter clock: %+v", tv)
	}
}

// surveyDeck is a self-paced survey with a locking and a show-only
// countdown per participant, and a manual one (not run in this pace).
func surveyDeck() *model.Presentation {
	p := &model.Presentation{ID: "sv", Title: "Survey", Code: "135790", Settings: model.Settings{Pace: "audience"},
		Slides: []model.Slide{
			{ID: "q1", Type: model.MultipleChoice, Title: "Q1", Options: []model.Option{opt("a", "A"), opt("b", "B")},
				Timer: 60, TimerStart: model.TimerStartAuto},
			{ID: "q2", Type: model.OpenText, Title: "Q2", MaxEntries: 3, Timer: 30, TimerStart: model.TimerStartAuto, TimerEnd: model.TimerEndShow},
			{ID: "q3", Type: model.MultipleChoice, Title: "Q3", Options: []model.Option{opt("a", "A")}, Timer: 30},
			{ID: "hid", Type: model.MultipleChoice, Title: "Hidden", Options: []model.Option{opt("a", "A")}, Hidden: true, Timer: 30, TimerStart: model.TimerStartAuto},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestCountdown_SecuritySelfPacedLateAnswerRejected(t *testing.T) {
	_, s, ck, _ := started(t, surveyDeck())
	pids := join(t, s, 2)
	v, err := s.OpenCountdown(pids[0], "q1")
	if err != nil || v.Deadline != ck.now().UnixMilli()+60000 || !v.Lock || v.Duration != 60 {
		t.Fatalf("open = %+v %v", v, err)
	}
	// Opening again (a reload, a second tab) never adds time.
	ck.add(40 * time.Second)
	if again, err := s.OpenCountdown(pids[0], "q1"); err != nil || again.Deadline != v.Deadline {
		t.Fatalf("reopen moved the deadline: %+v %v", again, err)
	}
	// Within the countdown plus the grace period: accepted.
	ck.add(20*time.Second + countdownGraceMS*time.Millisecond)
	if _, err := s.Respond(pids[0], "q1", choose("a")); err != nil {
		t.Fatalf("answer within the grace period: %v", err)
	}
	ck.add(time.Millisecond)
	if _, err := s.Respond(pids[0], "q1", choose("b")); !errors.Is(err, ErrTimeUp) {
		t.Fatalf("late change accepted: %v", err)
	}
	// The other participant has their own countdown: it starts with their
	// first answer if the phone never said it opened the slide.
	if _, err := s.Respond(pids[1], "q1", choose("b")); err != nil {
		t.Fatalf("first answer without opening: %v", err)
	}
	ck.add(61*time.Second + countdownGraceMS*time.Millisecond)
	if _, err := s.Respond(pids[1], "q1", choose("a")); !errors.Is(err, ErrTimeUp) {
		t.Fatalf("change after the participant's own deadline: %v", err)
	}
	// Show-only countdown: never refuses.
	if _, err := s.OpenCountdown(pids[0], "q2"); err != nil {
		t.Fatal(err)
	}
	ck.add(10 * time.Minute)
	if _, err := s.Respond(pids[0], "q2", model.Answer{Text: "late but fine"}); err != nil {
		t.Fatalf("show-only countdown refused an answer: %v", err)
	}
	// Answers to the first question stay as they were.
	if s.data("q1").responses[pids[0]].Answer.Choices[0] != "a" {
		t.Fatal("the late change must not replace the answer")
	}
}

func TestCountdown_SecurityOpenCountdownRefusals(t *testing.T) {
	_, s, _, _ := started(t, surveyDeck())
	pid := join(t, s, 1)[0]
	for _, c := range []struct {
		pid, slide string
		want       error
	}{
		{"stranger", "q1", ErrNotParticipant},
		{pid, "nope", ErrNotCurrent},
		{pid, "q3", ErrNotCurrent},  // manual: no participant clock
		{pid, "hid", ErrNotCurrent}, // hidden from participants
		{pid, "", ErrNotCurrent},
	} {
		if _, err := s.OpenCountdown(c.pid, c.slide); !errors.Is(err, c.want) {
			t.Fatalf("open %q by %q: %v, want %v", c.slide, c.pid, err, c.want)
		}
	}
	ctl(t, s, "stop")
	if _, err := s.OpenCountdown(pid, "q1"); !errors.Is(err, ErrClosed) {
		t.Fatalf("open after stop: %v", err)
	}
	// Presenter pace: no participant clocks at all.
	p := surveyDeck()
	p.Settings.Pace = "presenter"
	_, s2, _, _ := started(t, p)
	pid2 := join(t, s2, 1)[0]
	if _, err := s2.OpenCountdown(pid2, "q1"); !errors.Is(err, ErrNotCurrent) {
		t.Fatalf("open in presenter pace: %v", err)
	}
}

func TestCountdown_SecuritySelfPacedPathChecked(t *testing.T) {
	p := surveyDeck()
	p.Slides[0].Branching = &model.Branching{Rules: []model.BranchRule{{Option: "a", Goto: model.EndSurvey}}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	if _, err := s.Respond(pid, "q1", choose("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenCountdown(pid, "q2"); !errors.Is(err, ErrNotOnPath) {
		t.Fatalf("open off the path: %v", err)
	}
}

func TestCountdown_LogicReplayAndResetAndMine(t *testing.T) {
	_, s, ck, _ := started(t, surveyDeck())
	pid := join(t, s, 1)[0]
	if _, err := s.OpenCountdown(pid, "q1"); err != nil {
		t.Fatal(err)
	}
	const key = "key-cccccccccccccccc"
	if _, _, err := s.RespondKeyed(pid, key, "q1", choose("a")); err != nil {
		t.Fatal(err)
	}
	// A retry of an answer accepted in time (the receipt was lost) is
	// still confirmed after the deadline: it was on time.
	ck.add(5 * time.Minute)
	if _, replayed, err := s.RespondKeyed(pid, key, "q1", choose("a")); err != nil || !replayed {
		t.Fatalf("retry after the deadline: replayed=%v %v", replayed, err)
	}
	// A new answer with a new key is late.
	if _, _, err := s.RespondKeyed(pid, "key-dddddddddddddddd", "q1", choose("b")); !errors.Is(err, ErrTimeUp) {
		t.Fatalf("new late answer: %v", err)
	}
	mine, err := s.Mine(pid)
	if err != nil || mine.Countdowns["q1"] == nil || mine.Countdowns["q1"].Deadline != ck.now().Add(-5*time.Minute).UnixMilli()+60000 {
		t.Fatalf("mine countdowns = %+v %v", mine.Countdowns, err)
	}
	// Resetting the slide starts a new round and a new countdown.
	goTo(t, s, "q1")
	ctl(t, s, "reset")
	if mine, _ := s.Mine(pid); mine.Countdowns["q1"] != nil {
		t.Fatalf("countdown of the old round still listed: %+v", mine.Countdowns)
	}
	v, err := s.OpenCountdown(pid, "q1")
	if err != nil || v.StartedAt != ck.now().UnixMilli() {
		t.Fatalf("new round countdown = %+v %v", v, err)
	}
	if _, err := s.Respond(pid, "q1", choose("b")); err != nil {
		t.Fatalf("answer in the new round: %v", err)
	}
}

func TestCountdown_LogicSelfPacedFramesCarryOptions(t *testing.T) {
	_, s, _, _ := started(t, surveyDeck())
	f := s.ParticipantSnapshot()
	if f.Timer != nil || f.Deck == "" {
		t.Fatalf("self-paced frame: timer=%+v deck=%q", f.Timer, f.Deck)
	}
	all := aheadAll(t, s, join(t, s, 1)[0])
	if len(all) != 3 {
		t.Fatalf("self-paced slides=%d", len(all))
	}
	if all[0].Timer != 60 || all[0].TimerStart != model.TimerStartAuto || all[1].TimerEnd != model.TimerEndShow {
		t.Fatalf("slides lack countdown options: %+v", all[:2])
	}
}

func TestCountdown_EdgeEditedLiveExtendsTime(t *testing.T) {
	// WCAG 2.2.1: a longer countdown, "only show the clock" or no countdown,
	// saved while the survey runs, applies at once to everyone.
	p := surveyDeck()
	_, s, ck, _ := started(t, p)
	pid := join(t, s, 1)[0]
	if _, err := s.OpenCountdown(pid, "q1"); err != nil {
		t.Fatal(err)
	}
	ck.add(2 * time.Minute)
	if _, err := s.Respond(pid, "q1", choose("a")); !errors.Is(err, ErrTimeUp) {
		t.Fatalf("late answer: %v", err)
	}
	longer := surveyDeck()
	longer.Slides[0].Timer = 600
	s.UpdatePresentation(longer)
	if _, err := s.Respond(pid, "q1", choose("a")); err != nil {
		t.Fatalf("a longer countdown must apply at once: %v", err)
	}
	ck.add(10 * time.Minute)
	show := surveyDeck()
	show.Slides[0].TimerEnd = model.TimerEndShow
	s.UpdatePresentation(show)
	if _, err := s.Respond(pid, "q1", choose("b")); err != nil {
		t.Fatalf("show-only must accept answers: %v", err)
	}
}

// countdownWrites lists the stored countdown starts written so far.
func countdownWrites(st *fakeStore) []store.CountdownStart {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []store.CountdownStart
	for _, op := range st.ops {
		if c, ok := op.(store.PutCountdownStart); ok {
			out = append(out, c.C)
		}
	}
	return out
}

func TestCountdown_ResilienceStartIsStored(t *testing.T) {
	m, s, st := durableSession(t, cfg(), surveyDeck())
	pids := join(t, s, 3)
	v, c, err := s.OpenCountdownDurable(pids[0], "q1")
	if err != nil || waitCommit(t, c) != nil {
		t.Fatal(v, err)
	}
	w := countdownWrites(st.fakeStore)
	if len(w) != 1 || w[0] != (store.CountdownStart{PresentationID: "sv", ParticipantID: pids[0], SlideID: "q1", Round: 0, StartedAt: v.StartedAt}) {
		t.Fatalf("writes = %+v", w)
	}
	// Opening again neither restarts the clock nor writes again.
	again, c2, err := s.OpenCountdownDurable(pids[0], "q1")
	if err != nil || again.StartedAt != v.StartedAt || c2 != c || len(countdownWrites(st.fakeStore)) != 1 {
		t.Fatal(again, err)
	}
	// A start whose write failed is written again on the next open, with
	// the original start time.
	st.mu.Lock()
	st.fail = func(ops []store.Op) error {
		for _, op := range ops {
			if _, ok := op.(store.PutCountdownStart); ok {
				return errors.New("db down")
			}
		}
		return nil
	}
	st.mu.Unlock()
	v1, c, err := s.OpenCountdownDurable(pids[1], "q1")
	if err != nil || waitCommit(t, c) == nil {
		t.Fatal("the write must fail", err)
	}
	st.mu.Lock()
	st.fail = nil
	st.mu.Unlock()
	retry, c, err := s.OpenCountdownDurable(pids[1], "q1")
	if err != nil || waitCommit(t, c) != nil || retry.StartedAt != v1.StartedAt {
		t.Fatal(retry, err)
	}
	if w := countdownWrites(st.fakeStore); len(w) != 2 || w[1].StartedAt != v1.StartedAt {
		t.Fatalf("writes = %+v", w)
	}
	// An answer without an earlier opening stores the start too.
	if _, err := s.Respond(pids[2], "q1", choose("a")); err != nil {
		t.Fatal(err)
	}
	m.Flush()
	if w := countdownWrites(st.fakeStore); len(w) != 3 || w[2].ParticipantID != pids[2] {
		t.Fatalf("writes = %+v", w)
	}
	// A full or closed queue: the countdown still runs; the start is
	// queued again on the next open.
	m.w.close()
	p := s.participants[pids[0]]
	v3, c, err := s.OpenCountdownDurable(pids[0], "q2")
	if err != nil || c != nil || v3 == nil || !p.countdowns["q2"].unsent {
		t.Fatal(v3, c, err)
	}
	if v4, c, err := s.OpenCountdownDurable(pids[0], "q2"); err != nil || c != nil || v4.StartedAt != v3.StartedAt {
		t.Fatal(v4, c, err)
	}
}

func TestCountdown_LogicFastModeQueuesStart(t *testing.T) {
	c := cfg()
	c.Durability = DurabilityFast
	m, s, st := durableSession(t, c, surveyDeck())
	pid := join(t, s, 1)[0]
	if _, cm, err := s.OpenCountdownDurable(pid, "q1"); err != nil || cm != nil {
		t.Fatal(cm, err)
	}
	m.Flush()
	if len(countdownWrites(st.fakeStore)) != 1 {
		t.Fatal("fast mode must still store the start")
	}
}

func TestCountdown_ResilienceStartsReadBack(t *testing.T) {
	p := surveyDeck()
	st := newFake(p)
	const at = 1_700_000_000_000 - 120_000 // two minutes before the restart
	st.results = &store.Results{
		Participants: []store.Participant{{PresentationID: p.ID, ID: "p1"}, {PresentationID: p.ID, ID: "p2"}},
		Countdowns: []store.CountdownStart{
			{PresentationID: p.ID, ParticipantID: "p1", SlideID: "q1", Round: 0, StartedAt: at},
			{PresentationID: p.ID, ParticipantID: "p1", SlideID: "q1", Round: 0, StartedAt: at + 5000}, // never kept
			{PresentationID: p.ID, ParticipantID: "p1", SlideID: "q2", Round: 3, StartedAt: at},        // an old round
			{PresentationID: p.ID, ParticipantID: "gone", SlideID: "q1", Round: 0, StartedAt: at},
		},
	}
	m, _ := newMgr(t, st, cfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.Control(Control{Action: "start"})
	v, c, err := s.OpenCountdownDurable("p1", "q1")
	if err != nil || v.StartedAt != at || c != stored {
		t.Fatal(v, c, err)
	}
	// Past the stored deadline (60 s + grace): the late answer is refused.
	if _, err := s.Respond("p1", "q1", choose("a")); !errors.Is(err, ErrTimeUp) {
		t.Fatalf("late answer after a restart: %v", err)
	}
	if v, _, err := s.OpenCountdownDurable("p1", "q2"); err != nil || v.StartedAt == at {
		t.Fatal("a start of an older round must not count", v, err)
	}
	if v, _, err := s.OpenCountdownDurable("p2", "q1"); err != nil || v.StartedAt == at {
		t.Fatal("another participant has their own countdown", v, err)
	}
	if mine, _ := s.Mine("p1"); mine.Countdowns["q1"] == nil || mine.Countdowns["q1"].StartedAt != at {
		t.Fatalf("%+v", mine.Countdowns)
	}
	m.Flush()
	for _, w := range countdownWrites(st) {
		if w.ParticipantID == "p1" && w.SlideID == "q1" {
			t.Fatal("a stored start was written again")
		}
	}
}
