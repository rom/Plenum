package live

import "github.com/rom/plenum/internal/model"

// AudienceScreen receives the big-screen projection of the presenter
// frame used by embed links (iframes in PowerPoint, Teams, Zoom). It shows
// what the projector shows and nothing more: no speaker notes, no next
// slide, no unrevealed answers, no hidden results and no unmoderated
// questions.
const AudienceScreen Audience = 2

// EmbedKey returns the current generation key of embed links, creating
// one when none exists yet. It is independent of the remote key, so
// revoking embed links does not invalidate a phone remote (and vice versa).
func (s *Session) EmbedKey() string {
	s.mu.Lock()
	created := s.state.EmbedKey == ""
	if created {
		s.state.EmbedKey = newRemoteKey()
		s.stateDirty = true
	}
	key := s.state.EmbedKey
	s.mu.Unlock()
	if created {
		s.persistState(true)
	}
	return key
}

// CheckEmbedKey reports whether key is the current, non-empty generation.
func (s *Session) CheckEmbedKey(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return key != "" && s.state.EmbedKey == key
}

// RotateEmbedKey replaces the embed key, invalidating every embed link
// issued so far, and persists the change before returning.
func (s *Session) RotateEmbedKey() string {
	key := newRemoteKey()
	s.mu.Lock()
	s.state.EmbedKey = key
	s.stateDirty = true
	s.mu.Unlock()
	s.persistState(true)
	return key
}

// ScreenSnapshot returns the big-screen frame (REST fallback for embeds).
func (s *Session) ScreenSnapshot() *PresenterFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.screenFrame()
}

// SlideRef names a slide for integrations that map their own slides
// (PowerPoint) to Plenum slides.
type SlideRef struct {
	Index  int             `json:"index"`
	ID     string          `json:"id"`
	Type   model.SlideType `json:"type"`
	Title  string          `json:"title"`
	Hidden bool            `json:"hidden,omitempty"`
}

// SlideList returns the slides in order, without content.
func (s *Session) SlideList() []SlideRef {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SlideRef, len(s.pres.Slides))
	for i, sl := range s.pres.Slides {
		out[i] = SlideRef{Index: i, ID: sl.ID, Type: sl.Type, Title: sl.Title, Hidden: sl.Hidden}
	}
	return out
}

// screenFrame redacts the presenter frame for the big screen. Caller holds
// s.mu.
func (s *Session) screenFrame() *PresenterFrame {
	f := s.presenterFrame()
	f.Next, f.HiddenWords, f.UnmergedWords, f.HiddenSlides, f.TeamSizes, f.Labels = nil, nil, nil, nil, nil, nil
	// Who helps the presenter is not for the room.
	f.Cohosts, f.CohostActivity = nil, nil
	f.Questions = s.feedQuestions()
	// Links, the way back and the next presentation name other
	// presentations: embeds never see them.
	f.State.Forward, f.State.LinkStack, f.Settings.Next = nil, nil, nil
	if f.Rehearsal != nil {
		f.Rehearsal.PresentationID = ""
	}
	if cur := s.current(); cur != nil && f.Slide != nil {
		if !s.revealedState(cur) {
			h := hideAnswers(cur, s.state.QuizSeed)
			f.Slide = &h
		}
		f.Slide.Notes = ""
		f.Slide.Links = nil
		if !cur.TimerOnScreen() {
			f.Timer = nil // shown on phones only
		}
		f.Results = nil
		if s.state.ResultsVisible || cur.Type == model.Leaderboard {
			f.Results = s.results(cur, true)
		}
	}
	return f
}
