package live

// ProgressView is the presenter-paced position for the progress meter on
// phones (and on the big screen when the presenter allows it). It holds
// counts only: hidden slides are left out of both numbers, so nothing
// about them reaches participants. Self-paced phones count their own
// answers from the slides they already have (see docs/USAGE.md).
type ProgressView struct {
	// Current is the 1-based number of the current slide among the
	// counted slides; when the current slide is not counted (a content
	// slide between questions, or a hidden slide shown with "go to"), it
	// is the number of counted slides before it.
	Current int `json:"current"`
	// Total is the number of counted slides.
	Total int `json:"total"`
	// Counted reports whether the current slide itself is counted.
	Counted bool `json:"counted"`
}

// progressView computes the meter for the presenter pace. It returns nil
// when the meter is off, the session is not running or there is nothing
// to count. Caller holds s.mu.
func (s *Session) progressView() *ProgressView {
	set := &s.pres.Settings
	if !set.ProgressOn() || !s.state.Active || set.Pace == "audience" {
		return nil
	}
	v := &ProgressView{}
	for i := range s.pres.Slides {
		sl := &s.pres.Slides[i]
		if sl.Hidden || !set.Progress.CountsSlide(sl.Type) {
			continue
		}
		v.Total++
		if i <= s.state.SlideIndex {
			v.Current = v.Total
			v.Counted = i == s.state.SlideIndex
		}
	}
	if v.Total == 0 {
		return nil
	}
	return v
}
