package model

// Countdowns on slides (the slide's Timer and its options).
//
// Any slide except a quiz question can carry a countdown: interactive
// questions ("one minute to vote") and content slides ("Break: 5 minutes").
// Quiz questions keep their own time limit and semantics.

// Limits on the countdown of a slide (seconds).
const (
	MinTimer = 10
	MaxTimer = 30 * 60
)

// When a countdown starts (Slide.TimerStart). Empty means manual.
const (
	TimerStartManual = "manual"
	TimerStartAuto   = "auto"
)

// What happens at zero (Slide.TimerEnd). Empty means lock on interactive
// slides and show on content slides.
const (
	TimerEndLock = "lock"
	TimerEndShow = "show"
)

// Where the countdown is shown (Slide.TimerShow). Empty means both.
const (
	TimerShowBoth   = "both"
	TimerShowScreen = "screen"
	TimerShowPhones = "phones"
)

// TimerAllowed reports whether a slide type can carry a countdown. Quiz
// questions have their own time limit and keep their semantics; a break
// has its own length and an end slide no countdown.
func TimerAllowed(t SlideType) bool { return t.Valid() && t != Quiz && t != Pause && t != End }

// HasTimer reports whether the slide has a usable countdown.
func (s *Slide) HasTimer() bool { return s.Timer > 0 && TimerAllowed(s.Type) }

// TimerAuto reports whether the countdown starts by itself when the slide
// opens (on the presenter's slide change, or per participant in a
// self-paced survey).
func (s *Slide) TimerAuto() bool { return s.HasTimer() && s.TimerStart == TimerStartAuto }

// TimerLocks reports whether answers are locked when the countdown reaches
// zero. Content slides only show the clock.
func (s *Slide) TimerLocks() bool {
	return s.HasTimer() && s.Type.Interactive() && s.TimerEnd != TimerEndShow
}

// TimerOnScreen reports whether the big screen shows the countdown.
func (s *Slide) TimerOnScreen() bool { return s.HasTimer() && s.TimerShow != TimerShowPhones }

// TimerOnPhones reports whether phones show the countdown.
func (s *Slide) TimerOnPhones() bool { return s.HasTimer() && s.TimerShow != TimerShowScreen }

// normalizeTimer validates the optional countdown and its options. Types
// without a countdown (quiz questions) silently drop the fields, like other
// type-specific settings; so does a slide without a countdown. An
// out-of-range duration or an unknown option is an error. Defaults are
// stored as empty strings, so decks without the options keep loading and
// saving unchanged.
func normalizeTimer(s *Slide, f func(string) string) error {
	if !TimerAllowed(s.Type) {
		s.Timer = 0
	}
	if s.Timer != 0 && (s.Timer < MinTimer || s.Timer > MaxTimer) {
		return verr(f("timer"), "must be between %d and %d seconds", MinTimer, MaxTimer)
	}
	if s.Timer == 0 {
		s.TimerStart, s.TimerEnd, s.TimerShow = "", "", ""
		return nil
	}
	switch s.TimerStart {
	case "", TimerStartManual:
		s.TimerStart = ""
	case TimerStartAuto:
	default:
		return verr(f("timer_start"), "must be manual or auto")
	}
	switch s.TimerEnd {
	case "", TimerEndLock, TimerEndShow:
		if s.TimerEnd == TimerEndLock || !s.Type.Interactive() {
			// Lock is the default of questions and means nothing on a
			// content slide, which only shows the clock.
			s.TimerEnd = ""
		}
	default:
		return verr(f("timer_end"), "must be lock or show")
	}
	switch s.TimerShow {
	case "", TimerShowBoth:
		s.TimerShow = ""
	case TimerShowScreen, TimerShowPhones:
	default:
		return verr(f("timer_show"), "must be both, screen or phones")
	}
	return nil
}
