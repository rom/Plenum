package live

// Countdowns on slides and hidden-slide navigation.
//
// Presenter clock: on a slide everyone sees at the same time (presenter
// pace, and content slides in any pace) the server is the source of truth:
// the deadline is an absolute Unix millisecond timestamp in the persisted
// State, evaluated on every tick and before every answer. The presenter
// starts it, or it starts by itself when the slide opens (timer_start
// "auto"). When it passes, a question is locked with the same semantics as
// the presenter's "lock" control, unless the slide only shows the clock
// (timer_end "show", and always on content slides).
//
// Participant clock: in a self-paced survey a countdown that starts by
// itself runs per participant, from when the server first hears that the
// participant opened the slide (OpenCountdown) or, failing that, from
// their first answer. With timer_end "lock" the server refuses answers
// that arrive after the deadline plus countdownGraceMS, measured on its
// own clock; the phone's clock is never trusted (see selfDeadline).
//
// The start of each participant countdown is stored (countdown_starts,
// first start wins) and read back with the session's other participant
// data when a node loads the session: after a restart, and on the node
// that takes over a session in cluster mode. The in-memory value is the
// cache: only the lease holder serves the session, and it loaded every
// stored start before serving its first request, so a start missing from
// memory has not been stored either. In durable mode the deadline is only
// sent to the phone once the start is committed (within commit_timeout).
//
// Quiz questions keep their own, unchanged time limit.

import (
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// countdownGraceMS tolerates network latency at a self-paced deadline.
const countdownGraceMS = 3000

// TimerAddMS is how much "timer_add" adds to a running or paused timer.
const TimerAddMS = 30_000

// TimerView describes the voting timer of the current slide. Remaining is
// in milliseconds as of the frame's server_time; while Running, clients
// count down to Deadline (corrected by the server_time offset).
type TimerView struct {
	Duration  int   `json:"duration"`
	Running   bool  `json:"running"`
	Deadline  int64 `json:"deadline,omitempty"`
	Remaining int64 `json:"remaining"`
	Expired   bool  `json:"expired,omitempty"`
	// Auto: the countdown started when the slide opened. Lock: answers
	// lock at zero (otherwise the clock is only shown). Show is "screen"
	// or "phones" when it is shown in one place only.
	Auto bool   `json:"auto,omitempty"`
	Lock bool   `json:"lock,omitempty"`
	Show string `json:"show,omitempty"`
}

// timerSlide returns the current slide if it has a presenter clock: a
// countdown on a slide everyone sees at the same time. In a self-paced
// survey that is a content slide on the big screen; questions there run a
// clock per participant instead. Caller holds s.mu.
func (s *Session) timerSlide() *model.Slide {
	cur := s.current()
	if cur == nil || !cur.HasTimer() || s.selfPacedSlide(cur) {
		return nil
	}
	return cur
}

// selfPacedSlide reports whether participants answer sl at their own pace.
// Caller holds s.mu.
func (s *Session) selfPacedSlide(sl *model.Slide) bool {
	return s.pres.Settings.Pace == "audience" && sl.Type.Interactive() && sl.Type != model.Quiz
}

// clearTimer removes all timer state. Caller holds s.mu.
func (s *Session) clearTimer() {
	s.state.TimerSlide, s.state.TimerRunning, s.state.TimerDeadline = "", false, 0
	s.state.TimerRemaining, s.state.TimerExpired = 0, false
}

// armTimer prepares the full countdown of the current slide (paused) or
// clears the timer when the slide has none. Caller holds s.mu.
func (s *Session) armTimer() {
	s.clearTimer()
	if cur := s.timerSlide(); cur != nil {
		s.state.TimerSlide = cur.ID
		s.state.TimerRemaining = int64(cur.Timer) * 1000
		if cur.TimerAuto() && s.state.Active {
			s.state.TimerRunning = true
			s.state.TimerDeadline = s.m.now().UnixMilli() + s.state.TimerRemaining
		}
	}
}

// syncTimer keeps the timer consistent after the presentation was edited.
// Caller holds s.mu.
func (s *Session) syncTimer() {
	cur := s.timerSlide()
	switch {
	case cur == nil:
		s.clearTimer()
	case s.state.TimerSlide != cur.ID:
		s.armTimer()
	case !s.state.TimerRunning && s.state.TimerRemaining > int64(cur.Timer)*1000:
		s.state.TimerRemaining = int64(cur.Timer) * 1000
	}
}

// autoExpire ends the running timer at its deadline and locks voting
// unless the slide only shows the clock. Caller holds s.mu.
func (s *Session) autoExpire() {
	if !s.state.TimerRunning {
		return
	}
	cur := s.timerSlide()
	if cur == nil || cur.ID != s.state.TimerSlide {
		s.clearTimer()
		s.touch(true)
		return
	}
	if s.m.now().UnixMilli() >= s.state.TimerDeadline {
		s.state.TimerRunning, s.state.TimerDeadline, s.state.TimerRemaining = false, 0, 0
		s.state.TimerExpired = true
		if cur.TimerLocks() {
			s.state.Locked = true
		}
		s.touch(true)
	}
}

// timerControl applies timer_start, timer_pause, timer_add and timer_stop.
// Caller holds s.mu.
func (s *Session) timerControl(action string) error {
	cur := s.timerSlide()
	if cur == nil || !s.state.Active {
		return ErrBadAction
	}
	s.autoExpire()
	if s.state.TimerSlide != cur.ID {
		s.armTimer()
	}
	now := s.m.now().UnixMilli()
	full, maxMS := int64(cur.Timer)*1000, int64(model.MaxTimer)*1000
	st := &s.state
	switch action {
	case "timer_start":
		if st.TimerRunning {
			return nil
		}
		if st.TimerExpired || st.TimerRemaining <= 0 {
			st.TimerRemaining = full
		}
		s.reopen(cur)
		st.TimerRunning, st.TimerDeadline = true, now+st.TimerRemaining
	case "timer_pause":
		if !st.TimerRunning {
			return ErrBadAction
		}
		st.TimerRemaining = max(0, st.TimerDeadline-now)
		st.TimerRunning, st.TimerDeadline = false, 0
	case "timer_add":
		switch {
		case st.TimerExpired:
			// Extra time after the deadline reopens voting at once.
			s.reopen(cur)
			st.TimerRunning, st.TimerRemaining, st.TimerDeadline = true, TimerAddMS, now+TimerAddMS
		case st.TimerRunning:
			st.TimerDeadline = now + min(st.TimerDeadline-now+TimerAddMS, maxMS)
		default:
			st.TimerRemaining = min(st.TimerRemaining+TimerAddMS, maxMS)
		}
	case "timer_stop":
		st.TimerRunning, st.TimerDeadline, st.TimerExpired, st.TimerRemaining = false, 0, false, full
	default:
		return ErrBadAction
	}
	return nil
}

// reopen clears the expiry of the timer and, on a slide that locks at zero,
// reopens voting. A slide that only shows the clock keeps whatever lock
// the presenter set by hand. Caller holds s.mu.
func (s *Session) reopen(cur *model.Slide) {
	s.state.TimerExpired = false
	if cur.TimerLocks() {
		s.state.Locked = false
	}
}

// timerView projects the timer of the current slide. Caller holds s.mu.
func (s *Session) timerView() *TimerView {
	cur := s.timerSlide()
	if cur == nil || s.state.TimerSlide != cur.ID {
		return nil
	}
	v := &TimerView{Duration: cur.Timer, Running: s.state.TimerRunning, Remaining: s.state.TimerRemaining, Expired: s.state.TimerExpired,
		Auto: cur.TimerAuto(), Lock: cur.TimerLocks(), Show: cur.TimerShow}
	if v.Running {
		v.Deadline = s.state.TimerDeadline
		v.Remaining = max(0, s.state.TimerDeadline-s.m.now().UnixMilli())
	}
	return v
}

// CountdownView is a participant's own countdown on a self-paced slide.
// StartedAt and Deadline are server Unix milliseconds; phones count down
// with the offset between ServerTime and their own clock.
type CountdownView struct {
	SlideID    string `json:"slide_id"`
	Duration   int    `json:"duration"`
	StartedAt  int64  `json:"started_at"`
	Deadline   int64  `json:"deadline"`
	ServerTime int64  `json:"server_time"`
	Lock       bool   `json:"lock,omitempty"`
}

// countdownStart is when a participant's countdown on a slide started, in
// the slide's round (a reset starts a new round and a new countdown).
type countdownStart struct {
	round int
	at    int64
	// c is the Commit of the start's write: stored when read back from
	// the database, nil in fast mode. unsent marks a start whose write
	// could not be queued (the writer was full); it is queued again on the
	// next open or answer, like a failed durable write.
	c      *Commit
	unsent bool
}

// selfTimed reports whether sl runs a countdown per participant: an
// automatic countdown on a self-paced question. Caller holds s.mu.
func (s *Session) selfTimed(sl *model.Slide) bool {
	return sl != nil && sl.TimerAuto() && s.selfPacedSlide(sl)
}

// selfStart returns when participant pid's countdown on sl started,
// starting it now if it has not started in the slide's current round, and
// the Commit of the start's write in durable mode. Only the server's clock
// is used. Caller holds s.mu.
func (s *Session) selfStart(pid string, sl *model.Slide, now int64) (int64, *Commit) {
	p := s.participants[pid]
	round := s.state.Rounds[sl.ID]
	if c, ok := p.countdowns[sl.ID]; ok && c.round == round {
		if c.unsent || (c.c != nil && c.c.failed()) {
			s.persistStart(pid, sl.ID, c)
		}
		return c.at, c.c
	}
	if p.countdowns == nil {
		p.countdowns = map[string]*countdownStart{}
	}
	c := &countdownStart{round: round, at: now}
	p.countdowns[sl.ID] = c
	s.persistStart(pid, sl.ID, c)
	return now, c.c
}

// persistStart queues the write of a countdown start. The store keeps the
// first start, so writing it again is harmless. Caller holds s.mu.
func (s *Session) persistStart(pid, slideID string, c *countdownStart) {
	op := store.PutCountdownStart{C: store.CountdownStart{PresentationID: s.pres.ID, ParticipantID: pid,
		SlideID: slideID, Round: c.round, StartedAt: c.at}}
	var commit *Commit
	if s.durability() == DurabilityDurable {
		commit = newCommit()
	}
	if !s.m.w.enqueueCommit(op, commit) {
		c.c, c.unsent = nil, true
		return
	}
	c.c, c.unsent = commit, false
}

// restoreCountdowns reads back the stored countdown starts of the current
// rounds. Caller holds s.mu.
func (s *Session) restoreCountdowns(starts []store.CountdownStart) {
	for _, c := range starts {
		p, ok := s.participants[c.ParticipantID]
		if !ok || c.Round != s.state.Rounds[c.SlideID] {
			continue
		}
		if p.countdowns == nil {
			p.countdowns = map[string]*countdownStart{}
		}
		if _, dup := p.countdowns[c.SlideID]; !dup {
			p.countdowns[c.SlideID] = &countdownStart{round: c.Round, at: c.StartedAt, c: stored}
		}
	}
}

// selfDeadline refuses a late answer to a self-paced slide whose
// countdown locks: the answer must reach the server within the countdown
// (plus countdownGraceMS) from when the participant opened the slide. An
// answer without an earlier opening starts the countdown itself. Caller
// holds s.mu.
func (s *Session) selfDeadline(pid string, sl *model.Slide, now int64) error {
	if !s.selfTimed(sl) || !sl.TimerLocks() {
		return nil
	}
	start, _ := s.selfStart(pid, sl, now)
	if now > start+int64(sl.Timer)*1000+countdownGraceMS {
		return ErrTimeUp
	}
	return nil
}

func (s *Session) countdownView(sl *model.Slide, start int64) *CountdownView {
	return &CountdownView{SlideID: sl.ID, Duration: sl.Timer, StartedAt: start, Deadline: start + int64(sl.Timer)*1000,
		ServerTime: s.m.now().UnixMilli(), Lock: sl.TimerLocks()}
}

// OpenCountdown tells the server that participant pid opened a self-paced
// slide with an automatic countdown. The first call in the slide's round
// starts the participant's countdown; later calls (a reload, another tab)
// return the same deadline, so opening again never adds time.
func (s *Session) OpenCountdown(pid, slideID string) (*CountdownView, error) {
	v, _, err := s.OpenCountdownDurable(pid, slideID)
	return v, err
}

// OpenCountdownDurable is OpenCountdown that also returns the Commit of
// the start's write in durable mode (nil in fast mode). A start whose
// earlier write failed is written again.
func (s *Session) OpenCountdownDurable(pid, slideID string) (*CountdownView, *Commit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.participants[pid]; !ok {
		return nil, nil, ErrNotParticipant
	}
	if !s.state.Active {
		return nil, nil, ErrClosed
	}
	sl, _ := s.pres.SlideByID(slideID)
	if sl == nil || sl.Hidden || !s.selfTimed(sl) {
		return nil, nil, ErrNotCurrent
	}
	if err := s.checkPath(pid, sl.ID); err != nil {
		return nil, nil, err
	}
	start, c := s.selfStart(pid, sl, s.m.now().UnixMilli())
	return s.countdownView(sl, start), c, nil
}

// myCountdowns lists pid's running and finished countdowns in the current
// rounds, so a reloaded phone shows the same clock. Caller holds s.mu.
func (s *Session) myCountdowns(p *participant) map[string]*CountdownView {
	var out map[string]*CountdownView
	for id, c := range p.countdowns {
		sl, _ := s.pres.SlideByID(id)
		if !s.selfTimed(sl) || c.round != s.state.Rounds[id] {
			continue
		}
		if out == nil {
			out = map[string]*CountdownView{}
		}
		out[id] = s.countdownView(sl, c.at)
	}
	return out
}

// visibleStep returns the index of the next (dir 1) or previous (dir -1)
// slide that is not hidden, or -1. Caller holds s.mu.
func (s *Session) visibleStep(from, dir int) int {
	for i := from + dir; i >= 0 && i < len(s.pres.Slides); i += dir {
		if !s.pres.Slides[i].Hidden {
			return i
		}
	}
	return -1
}

// hiddenIndexes lists the indexes of hidden slides for the presenter
// console. Caller holds s.mu.
func (s *Session) hiddenIndexes() []int {
	var out []int
	for i := range s.pres.Slides {
		if s.pres.Slides[i].Hidden {
			out = append(out, i)
		}
	}
	return out
}
