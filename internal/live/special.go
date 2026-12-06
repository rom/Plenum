package live

import "github.com/rom/plenum/internal/model"

// Start, pause and end screens.
//
// A start, pause or end slide in the deck shows its screen when it is the
// current slide; a pause slide's break starts when the slide opens. The
// presenter can also show any of the three at any time without such a
// slide (an interstitial, actions special_show and special_hide): the big
// screen and the phones show the screen over the deck, answers are locked
// while it is up, and hiding it returns to the slide where the presenter
// was. Moving to another slide or stopping the session hides it too. The
// interstitial and the break deadline are part of the persisted State, so
// they survive reconnects and restarts, and in cluster mode they live on
// the session's owner like every other control.

// Interstitial is a start, pause or end screen shown over the deck.
type Interstitial struct {
	// Kind is start, pause or end.
	Kind string `json:"kind"`
	// Slide is the deck's slide of that kind whose content is shown
	// (empty: the default texts).
	Slide string `json:"slide,omitempty"`
	// Since is when it was shown; Until is when a break ends (Unix ms).
	Since int64 `json:"since"`
	Until int64 `json:"until,omitempty"`
}

// SpecialSummary is the end screen's summary of the session.
type SpecialSummary struct {
	Participants int `json:"participants"`
	// Top is the top three of the quiz leaderboard, when there is a quiz.
	Top []LeaderEntry `json:"top,omitempty"`
}

// SpecialView is what the big screen and phones show for a start, pause
// or end screen. Empty texts are replaced by the defaults of the viewer's
// language.
type SpecialView struct {
	Kind string `json:"kind"`
	// Overlay: shown over the deck by the presenter, not a slide.
	Overlay     bool            `json:"overlay"`
	SlideID     string          `json:"slide_id,omitempty"`
	Title       string          `json:"title,omitempty"`
	Body        string          `json:"body,omitempty"`
	Image       string          `json:"image,omitempty"`
	ImageAlt    string          `json:"image_alt,omitempty"`
	ImageFx     *model.ImageFx  `json:"image_fx,omitempty"`
	Agenda      []string        `json:"agenda,omitempty"`
	Until       int64           `json:"until,omitempty"`
	Minutes     int             `json:"minutes,omitempty"`
	BreakSound  string          `json:"break_sound,omitempty"`
	FeedbackURL string          `json:"feedback_url,omitempty"`
	Contact     string          `json:"contact,omitempty"`
	Summary     *SpecialSummary `json:"summary,omitempty"`
}

// Bounds of the break_add step in minutes.
const (
	minBreakStep = -60
	maxBreakStep = 120
)

func validSpecialKind(k string) bool {
	return model.SlideType(k).IsSpecial()
}

// specialSlide finds the deck's slide of kind: id when it names one of
// that kind, else the first. Caller holds s.mu.
func (s *Session) specialSlide(kind, id string) (*model.Slide, error) {
	if id != "" {
		sl, _ := s.pres.SlideByID(id)
		if sl == nil || string(sl.Type) != kind {
			return nil, ErrBadAction
		}
		return sl, nil
	}
	for i := range s.pres.Slides {
		if string(s.pres.Slides[i].Type) == kind {
			return &s.pres.Slides[i], nil
		}
	}
	return nil, nil
}

// specialControl applies special_show, special_hide and break_add. Caller
// holds s.mu.
func (s *Session) specialControl(c Control) error {
	now := s.m.now().UnixMilli()
	switch c.Action {
	case "special_hide":
		s.state.Interstitial = nil
	case "special_show":
		if !validSpecialKind(c.Status) {
			return ErrBadAction
		}
		sl, err := s.specialSlide(c.Status, c.Target)
		if err != nil {
			return err
		}
		in := &Interstitial{Kind: c.Status, Since: now}
		if sl != nil {
			in.Slide = sl.ID
		}
		if c.Status == string(model.Pause) {
			mins := c.Index
			if mins == 0 {
				mins = model.DefaultBreakMinutes
				if sl != nil && sl.BreakMinutes > 0 {
					mins = sl.BreakMinutes
				}
			}
			if mins < 1 || mins > model.MaxBreakMinutes {
				return ErrBadAction
			}
			in.Until = now + int64(mins)*60_000
		} else if c.Index != 0 {
			return ErrBadAction
		}
		s.state.Interstitial = in
	case "break_add":
		if c.Index == 0 || c.Index < minBreakStep || c.Index > maxBreakStep {
			return ErrBadAction
		}
		d := int64(c.Index) * 60_000
		if in := s.state.Interstitial; in != nil {
			if in.Kind != string(model.Pause) {
				return ErrBadAction
			}
			in.Until = max(in.Until+d, now)
			return nil
		}
		cur := s.current()
		if cur == nil || cur.Type != model.Pause || s.state.BreakSlide != cur.ID {
			return ErrBadAction
		}
		s.state.BreakUntil = max(s.state.BreakUntil+d, now)
	default:
		return ErrBadAction
	}
	return nil
}

// enterBreak starts (or clears) the break of a pause slide as it opens.
// Caller holds s.mu.
func (s *Session) enterBreak(sl *model.Slide) {
	if sl.Type != model.Pause {
		s.state.BreakSlide, s.state.BreakUntil = "", 0
		return
	}
	mins := sl.BreakMinutes
	if mins <= 0 {
		mins = model.DefaultBreakMinutes
	}
	s.state.BreakSlide = sl.ID
	s.state.BreakUntil = s.m.now().UnixMilli() + int64(mins)*60_000
}

// specialView is the start, pause or end screen to show now, or nil: the
// interstitial when the presenter shows one, else the current slide's
// when it is a special slide (presenter pace). Caller holds s.mu.
func (s *Session) specialView() *SpecialView {
	if in := s.state.Interstitial; in != nil {
		v := &SpecialView{Kind: in.Kind, Overlay: true, Until: in.Until}
		var sl *model.Slide
		if in.Slide != "" {
			if x, _ := s.pres.SlideByID(in.Slide); x != nil && string(x.Type) == in.Kind {
				sl = x
			}
		}
		if sl != nil {
			s.fillSpecial(v, sl)
		} else if in.Kind == string(model.End) {
			v.Summary = s.specialSummary()
		}
		if in.Until > 0 {
			v.Minutes = int((in.Until - in.Since + 59_999) / 60_000)
		}
		return v
	}
	if s.pres.Settings.Pace == "audience" {
		return nil
	}
	cur := s.current()
	if cur == nil || !cur.Type.IsSpecial() {
		return nil
	}
	v := &SpecialView{Kind: string(cur.Type)}
	s.fillSpecial(v, cur)
	if cur.Type == model.Pause && s.state.BreakSlide == cur.ID {
		v.Until = s.state.BreakUntil
	}
	return v
}

// fillSpecial copies a special slide's content into v. Caller holds s.mu.
func (s *Session) fillSpecial(v *SpecialView, sl *model.Slide) {
	v.SlideID, v.Title, v.Body, v.Image, v.ImageAlt, v.ImageFx = sl.ID, sl.Title, sl.Body, sl.Image, sl.ImageAlt, sl.ImageFx
	switch sl.Type {
	case model.Start:
		v.Agenda = sl.Agenda
	case model.Pause:
		v.Minutes, v.BreakSound = sl.BreakMinutes, sl.BreakSound
	case model.End:
		v.FeedbackURL, v.Contact = sl.FeedbackURL, sl.Contact
		if sl.ShowSummary {
			v.Summary = s.specialSummary()
		}
	}
}

// specialSummary counts the participants and, when the deck has a quiz,
// adds the top three. Caller holds s.mu.
func (s *Session) specialSummary() *SpecialSummary {
	sum := &SpecialSummary{Participants: len(s.participants)}
	for i := range s.pres.Slides {
		if s.pres.Slides[i].Type == model.Quiz {
			sum.Top = leaderboard(s.scores(), s.nickname, s.avatarFor(), 3)
			break
		}
	}
	return sum
}
