package model

// Progress meter on participant screens: an optional indicator of how far
// the audience is through a presentation ("Question 3 of 8"), drawn in one
// of several designs. Only counts leave the server (see live.ProgressView),
// never anything about hidden slides.

// Values of ProgressSettings.Count and ProgressSettings.Position.
const (
	ProgressCountInteractive = "interactive"
	ProgressCountAll         = "all"
	ProgressTop              = "top"
	ProgressBottom           = "bottom"
)

// ProgressDesigns are the available looks of the meter: a thin bar, one
// segment per question, "Question 3 of 8", a percentage, dots, a ring,
// milestones along a road and a fuel-style gauge.
var ProgressDesigns = []string{"bar", "steps", "numbers", "percent", "dots", "ring", "road", "gauge"}

// ProgressSettings configures the progress meter.
type ProgressSettings struct {
	Enabled bool `json:"enabled" yaml:"enabled,omitempty"`
	// Design is one of ProgressDesigns (default "bar").
	Design string `json:"design" yaml:"design,omitempty"`
	// Count is "interactive" (default: questions only) or "all" (every
	// visible slide). Self-paced surveys always count questions.
	Count string `json:"count" yaml:"count,omitempty"`
	// Position on the phone: "top" (default) or "bottom".
	Position string `json:"position" yaml:"position,omitempty"`
	// OnScreen also shows the meter on the big screen.
	OnScreen bool `json:"on_screen,omitempty" yaml:"on_screen,omitempty"`
	// HideCountdown hides the meter while a quiz countdown runs.
	HideCountdown bool `json:"hide_countdown,omitempty" yaml:"hide_countdown,omitempty"`
}

// ProgressOn reports whether the progress meter is switched on.
func (s *Settings) ProgressOn() bool { return s.Progress != nil && s.Progress.Enabled }

// CountsSlide reports whether a slide of type t counts towards progress.
// Questions are counted generically through SlideType.Interactive, so new
// question types need no special case here.
func (p *ProgressSettings) CountsSlide(t SlideType) bool {
	return p.Count == ProgressCountAll || t.Interactive()
}

// normalizeProgress validates the progress settings and applies defaults.
// A switched-off configuration is kept so it can be switched back on.
func normalizeProgress(p *ProgressSettings) error {
	if p.Design == "" {
		p.Design = ProgressDesigns[0]
	}
	if !oneOf(p.Design, ProgressDesigns) {
		return verr("settings.progress.design", "unknown design %q", p.Design)
	}
	if p.Count == "" {
		p.Count = ProgressCountInteractive
	}
	if p.Count != ProgressCountInteractive && p.Count != ProgressCountAll {
		return verr("settings.progress.count", "must be interactive or all")
	}
	if p.Position == "" {
		p.Position = ProgressTop
	}
	if p.Position != ProgressTop && p.Position != ProgressBottom {
		return verr("settings.progress.position", "must be top or bottom")
	}
	return nil
}
