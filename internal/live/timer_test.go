package live

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

// timerDeck has a 20 s timer on the multiple choice slide and a hidden
// slide in the middle.
func timerDeck() *model.Presentation {
	p := &model.Presentation{ID: "tp", Title: "Timers", Code: "654321",
		Slides: []model.Slide{
			{ID: "mc", Type: model.MultipleChoice, Title: "MC", Options: []model.Option{opt("a", "A"), opt("b", "B")}, Timer: 20},
			{ID: "hid", Type: model.WordCloud, Title: "Hidden", Hidden: true},
			{ID: "wc", Type: model.WordCloud, Title: "WC", Timer: 10},
			{ID: "qz", Type: model.Quiz, Title: "QZ", Options: []model.Option{opt("a", "Right"), opt("b", "Wrong")}, Correct: []string{"a"}, TimeLimit: 10},
			{ID: "ct", Type: model.Content, Title: "End", Hidden: true},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func ctl(t *testing.T, s *Session, action string) {
	t.Helper()
	if err := s.Control(Control{Action: action}); err != nil {
		t.Fatalf("%s: %v", action, err)
	}
}

func TestTimer_LogicArmStartExpireLocks(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	pids := join(t, s, 2)
	tv := s.Snapshot().Timer
	if tv == nil || tv.Running || tv.Remaining != 20000 || tv.Duration != 20 {
		t.Fatalf("armed timer = %+v", tv)
	}
	if pf := s.ParticipantSnapshot(); pf.Timer == nil || pf.Slide.Timer != 20 {
		t.Fatalf("participants must see the timer: %+v", pf.Timer)
	}
	ctl(t, s, "timer_start")
	if tv := s.Snapshot().Timer; !tv.Running || tv.Deadline != ck.now().UnixMilli()+20000 {
		t.Fatalf("running = %+v", tv)
	}
	ck.add(19999 * time.Millisecond)
	if _, err := s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatalf("answer before deadline: %v", err)
	}
	if tv := s.Snapshot().Timer; tv.Remaining != 1 {
		t.Fatalf("remaining = %d", tv.Remaining)
	}
	ck.add(time.Millisecond)
	// No tick yet: the answer path itself enforces the deadline.
	if _, err := s.Respond(pids[1], "mc", model.Answer{Choices: []string{"a"}}); !errors.Is(err, ErrLocked) {
		t.Fatalf("answer at deadline: %v", err)
	}
	st := s.State()
	if !st.Locked || !st.TimerExpired || st.TimerRunning {
		t.Fatalf("state after expiry = %+v", st)
	}
}

func TestTimer_LogicTickExpiresWithoutVotes(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	ctl(t, s, "timer_start")
	ck.add(21 * time.Second)
	v := s.version
	s.tick()
	if !s.State().Locked || s.version == v {
		t.Fatal("tick must lock at the deadline and bump the version")
	}
	s.tick() // idempotent
	if tv := s.Snapshot().Timer; !tv.Expired || tv.Remaining != 0 || tv.Running {
		t.Fatalf("expired view = %+v", tv)
	}
}

func TestTimer_LogicPauseResumeAddStop(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	ctl(t, s, "timer_start")
	ck.add(5 * time.Second)
	ctl(t, s, "timer_pause")
	if st := s.State(); st.TimerRunning || st.TimerRemaining != 15000 {
		t.Fatalf("paused = %+v", st)
	}
	ck.add(time.Hour) // a paused timer never expires
	s.tick()
	if s.State().Locked {
		t.Fatal("paused timer locked voting")
	}
	ctl(t, s, "timer_add")
	if s.State().TimerRemaining != 45000 {
		t.Fatalf("add while paused = %d", s.State().TimerRemaining)
	}
	ctl(t, s, "timer_start")
	ctl(t, s, "timer_start") // already running: no-op
	ctl(t, s, "timer_add")
	if d := s.State().TimerDeadline - ck.now().UnixMilli(); d != 75000 {
		t.Fatalf("add while running = %d", d)
	}
	ctl(t, s, "timer_stop")
	if st := s.State(); st.TimerRunning || st.TimerRemaining != 20000 || st.TimerExpired || st.Locked {
		t.Fatalf("stopped = %+v", st)
	}
}

func TestTimer_LogicAddAfterExpiryReopens(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	pid := join(t, s, 1)[0]
	ctl(t, s, "timer_start")
	ck.add(20 * time.Second)
	s.tick()
	ctl(t, s, "timer_add")
	st := s.State()
	if st.Locked || st.TimerExpired || !st.TimerRunning || st.TimerDeadline != ck.now().UnixMilli()+TimerAddMS {
		t.Fatalf("reopened = %+v", st)
	}
	if _, err := s.Respond(pid, "mc", model.Answer{Choices: []string{"b"}}); err != nil {
		t.Fatal(err)
	}
	// Restarting after expiry runs the full duration again.
	ck.add(31 * time.Second)
	s.tick()
	ctl(t, s, "timer_start")
	if st := s.State(); st.Locked || st.TimerDeadline != ck.now().UnixMilli()+20000 {
		t.Fatalf("restart = %+v", st)
	}
}

func TestTimer_BoundaryAddCappedAtMax(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	for i := 0; i < 100; i++ {
		ctl(t, s, "timer_add")
	}
	if s.State().TimerRemaining != int64(model.MaxTimer)*1000 {
		t.Fatalf("paused cap = %d", s.State().TimerRemaining)
	}
	ctl(t, s, "timer_start")
	ctl(t, s, "timer_add")
	if d := s.State().TimerDeadline - ck.now().UnixMilli(); d != int64(model.MaxTimer)*1000 {
		t.Fatalf("running cap = %d", d)
	}
}

func TestTimer_NegativeActions(t *testing.T) {
	_, s, _, _ := started(t, timerDeck())
	if err := s.Control(Control{Action: "timer_pause"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("pause when not running: %v", err)
	}
	goTo(t, s, "qz") // quiz: no voting timer
	for _, a := range []string{"timer_start", "timer_pause", "timer_add", "timer_stop"} {
		if err := s.Control(Control{Action: a}); !errors.Is(err, ErrBadAction) {
			t.Fatalf("%s on quiz: %v", a, err)
		}
	}
	if s.Snapshot().Timer != nil || s.ParticipantSnapshot().Timer != nil {
		t.Fatal("quiz must not show a voting timer")
	}
	goTo(t, s, "mc")
	ctl(t, s, "stop")
	if err := s.Control(Control{Action: "timer_start"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("timer on stopped session: %v", err)
	}
	ctl(t, s, "start")
	s.mu.Lock()
	err := s.timerControl("timer_bogus")
	s.mu.Unlock()
	if !errors.Is(err, ErrBadAction) {
		t.Fatalf("unknown timer action: %v", err)
	}
}

func TestTimer_EdgeAudiencePaceHasNoTimer(t *testing.T) {
	p := timerDeck()
	p.Settings.Pace = "audience"
	_, s, ck, _ := started(t, p)
	pid := join(t, s, 1)[0]
	if err := s.Control(Control{Action: "timer_start"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("audience pace timer: %v", err)
	}
	ck.add(time.Hour)
	s.tick()
	if _, err := s.Respond(pid, "mc", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
}

func TestTimer_LogicNavigationRearmsAndQuizUnchanged(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	ctl(t, s, "timer_start")
	ck.add(3 * time.Second)
	ctl(t, s, "next") // skips the hidden slide
	st := s.State()
	if st.SlideIndex != 2 || st.TimerSlide != "wc" || st.TimerRunning || st.TimerRemaining != 10000 || st.Locked {
		t.Fatalf("after next = %+v", st)
	}
	ctl(t, s, "next")
	st = s.State()
	if st.TimerSlide != "" || st.QuizSlide != "qz" || st.QuizStart != ck.now().UnixMilli() {
		t.Fatalf("quiz timing changed: %+v", st)
	}
	ck.add(10 * time.Second)
	s.tick()
	if st := s.State(); !st.Revealed || st.Locked {
		t.Fatalf("quiz auto reveal = %+v", st)
	}
}

func TestTimer_EdgeEditingTheDeck(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	ctl(t, s, "timer_start")
	ck.add(2 * time.Second)
	p := s.Presentation()
	p.Slides = append([]model.Slide(nil), p.Slides...)
	// Shortening the timer of a running countdown keeps it running.
	p.Slides[0].Timer = 10
	s.UpdatePresentation(&p)
	if !s.State().TimerRunning {
		t.Fatal("edit stopped a running timer")
	}
	ctl(t, s, "timer_pause")
	q := s.Presentation()
	q.Slides = append([]model.Slide(nil), q.Slides...)
	q.Slides[0].Timer = 10
	s.UpdatePresentation(&q)
	if r := s.State().TimerRemaining; r != 10000 {
		t.Fatalf("paused remaining clamped to new duration: %d", r)
	}
	r := s.Presentation()
	r.Slides = append([]model.Slide(nil), r.Slides...)
	r.Slides[0].Timer = 0
	s.UpdatePresentation(&r)
	if st := s.State(); st.TimerSlide != "" || s.Snapshot().Timer != nil {
		t.Fatalf("removed timer still armed: %+v", st)
	}
	// Adding a timer to the current slide arms it.
	u := s.Presentation()
	u.Slides = append([]model.Slide(nil), u.Slides...)
	u.Slides[0].Timer = 30
	s.UpdatePresentation(&u)
	if st := s.State(); st.TimerSlide != "mc" || st.TimerRemaining != 30000 {
		t.Fatalf("new timer not armed: %+v", st)
	}
	// A running timer whose slide lost its timer is cleared on the next tick.
	ctl(t, s, "timer_start")
	s.mu.Lock()
	s.pres.Slides[0].Timer = 0
	s.mu.Unlock()
	s.tick()
	if st := s.State(); st.TimerRunning || st.TimerSlide != "" {
		t.Fatalf("orphan timer = %+v", st)
	}
}

func TestTimer_ResilienceRestartKeepsDeadline(t *testing.T) {
	p := timerDeck()
	st := newFake(p)
	m, ck := newMgr(t, st, cfg())
	s, _ := m.Get(context.Background(), p.ID)
	ctl(t, s, "start")
	ctl(t, s, "timer_start")
	deadline := s.State().TimerDeadline
	s.persistState(true)
	m.Discard(p.ID)
	st.mu.Lock()
	raw := st.state[p.ID]
	st.mu.Unlock()
	var saved State
	if err := json.Unmarshal(raw, &saved); err != nil || saved.TimerDeadline != deadline || !saved.TimerRunning {
		t.Fatalf("persisted = %+v %v", saved, err)
	}
	s2, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	ck.add(25 * time.Second)
	s2.tick()
	if !s2.State().Locked {
		t.Fatal("restored timer did not lock at its deadline")
	}
}

func TestTimer_ConcurrencyAnswersAtDeadline(t *testing.T) {
	_, s, ck, _ := started(t, timerDeck())
	pids := join(t, s, 50)
	ctl(t, s, "timer_start")
	ck.add(19 * time.Second)
	// One answer lands before the deadline for sure; the rest race it.
	if _, err := s.Respond(pids[0], "mc", model.Answer{Choices: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i, pid := range pids[1:] {
		wg.Add(1)
		go func(i int, pid string) {
			defer wg.Done()
			if i == 25 {
				ck.add(2 * time.Second)
			}
			_, _ = s.Respond(pid, "mc", model.Answer{Choices: []string{"a"}})
			s.tick()
		}(i, pid)
	}
	wg.Wait()
	if !s.State().Locked {
		t.Fatal("not locked after the deadline")
	}
	n := s.Snapshot().Respondents["mc"]
	if n == 0 || n > len(pids) {
		t.Fatalf("respondents = %d", n)
	}
}

func TestHidden_LogicNextPrevSkip(t *testing.T) {
	_, s, _, _ := started(t, timerDeck())
	f := s.Snapshot()
	if f.Next == nil || f.Next.ID != "wc" {
		t.Fatalf("up next must skip the hidden slide: %+v", f.Next)
	}
	if len(f.HiddenSlides) != 2 || f.HiddenSlides[0] != 1 || f.HiddenSlides[1] != 4 {
		t.Fatalf("hidden slides = %v", f.HiddenSlides)
	}
	ctl(t, s, "next")
	if s.State().SlideIndex != 2 {
		t.Fatalf("next landed on %d", s.State().SlideIndex)
	}
	ctl(t, s, "next")
	// The last slide is hidden: there is no next.
	if err := s.Control(Control{Action: "next"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("next onto trailing hidden slide: %v", err)
	}
	if s.Snapshot().Next != nil {
		t.Fatal("up next shows a hidden slide")
	}
	ctl(t, s, "prev")
	ctl(t, s, "prev")
	if s.State().SlideIndex != 0 {
		t.Fatalf("prev landed on %d", s.State().SlideIndex)
	}
	if err := s.Control(Control{Action: "prev"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("prev at start: %v", err)
	}
	// The presenter can still jump to a hidden slide explicitly.
	ctl(t, s, "next")
	if err := s.Control(Control{Action: "goto", Index: 1}); err != nil {
		t.Fatal(err)
	}
	if pf := s.ParticipantSnapshot(); pf.Slide == nil || pf.Slide.ID != "hid" {
		t.Fatal("explicitly shown hidden slide must reach participants")
	}
	ctl(t, s, "prev")
	if s.State().SlideIndex != 0 {
		t.Fatalf("prev from hidden = %d", s.State().SlideIndex)
	}
}

func TestHidden_EdgeStartOnHiddenSlide(t *testing.T) {
	p := timerDeck()
	p.Slides[0].Hidden = true
	_, s, _, _ := started(t, p)
	if s.State().SlideIndex != 2 {
		t.Fatalf("start on hidden slide went to %d", s.State().SlideIndex)
	}
	// All slides hidden: start stays where it is.
	q := timerDeck()
	for i := range q.Slides {
		q.Slides[i].Hidden = true
	}
	q.ID = "all"
	_, s2, _, _ := started(t, q)
	if s2.State().SlideIndex != 0 || !s2.State().Active {
		t.Fatalf("all hidden = %+v", s2.State())
	}
}

func TestHidden_SecurityAudiencePace(t *testing.T) {
	p := timerDeck()
	p.Settings.Pace = "audience"
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	pf := s.ParticipantSnapshot()
	for _, sl := range pf.Slides {
		if sl.ID == "hid" {
			t.Fatal("hidden slide offered to self-paced participants")
		}
	}
	if len(pf.Slides) != 2 {
		t.Fatalf("audience slides = %d", len(pf.Slides))
	}
	if _, err := s.Respond(pid, "hid", model.Answer{Words: []string{"x"}}); !errors.Is(err, ErrNotCurrent) {
		t.Fatalf("answer to hidden slide: %v", err)
	}
	if _, err := s.Respond(pid, "wc", model.Answer{Words: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
}
