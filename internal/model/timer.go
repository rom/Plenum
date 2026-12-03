package model

// Limits on the voting timer of interactive slides (seconds).
const (
	MinTimer = 10
	MaxTimer = 30 * 60
)

// TimerAllowed reports whether a slide type can carry a voting timer. Quiz
// questions have their own time limit and keep their semantics.
func TimerAllowed(t SlideType) bool { return t.Interactive() && t != Quiz }

// normalizeTimer validates the optional voting timer. Types without a timer
// silently drop the field (like other type-specific settings); an
// out-of-range value on an eligible type is an error.
func normalizeTimer(s *Slide, f func(string) string) error {
	if !TimerAllowed(s.Type) {
		s.Timer = 0
		return nil
	}
	if s.Timer != 0 && (s.Timer < MinTimer || s.Timer > MaxTimer) {
		return verr(f("timer"), "must be between %d and %d seconds", MinTimer, MaxTimer)
	}
	return nil
}
