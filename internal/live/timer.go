package live

// Voting timers for non-quiz interactive slides and hidden-slide navigation.
//
// The server is the source of truth: the deadline is an absolute Unix
// millisecond timestamp in the persisted State, evaluated on every tick and
// before every answer. When it passes, the slide is locked with the same
// semantics as the presenter's "lock" control. Timers apply in presenter
// pace only (audience pace never locks). Quiz questions keep their own,
// unchanged time limit.

import "github.com/rom/plenum/internal/model"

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
}

// timerSlide returns the current slide if it has a usable timer. Caller
// holds s.mu.
func (s *Session) timerSlide() *model.Slide {
	cur := s.current()
	if cur == nil || cur.Timer <= 0 || !model.TimerAllowed(cur.Type) || s.pres.Settings.Pace == "audience" {
		return nil
	}
	return cur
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

// autoExpire locks voting once the running timer has reached its deadline.
// Caller holds s.mu.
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
		s.state.Locked = true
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
		st.TimerExpired, st.Locked = false, false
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
			st.TimerExpired, st.Locked = false, false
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

// timerView projects the timer of the current slide. Caller holds s.mu.
func (s *Session) timerView() *TimerView {
	cur := s.timerSlide()
	if cur == nil || s.state.TimerSlide != cur.ID {
		return nil
	}
	v := &TimerView{Duration: cur.Timer, Running: s.state.TimerRunning, Remaining: s.state.TimerRemaining, Expired: s.state.TimerExpired}
	if v.Running {
		v.Deadline = s.state.TimerDeadline
		v.Remaining = max(0, s.state.TimerDeadline-s.m.now().UnixMilli())
	}
	return v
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
