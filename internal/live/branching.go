package live

import (
	"errors"

	"github.com/rom/plenum/internal/model"
)

// ErrNotOnPath refuses an answer to a slide the participant's skip logic
// does not lead to (self-paced surveys with branching).
var ErrNotOnPath = errors.New("this question is not on your path through the survey")

// audiencePaced reports whether participants move through the slides on
// their own. Caller holds s.mu.
func (s *Session) audiencePaced() bool { return s.pres.Settings.Pace == "audience" }

// answerOf returns pid's current-round answer to a slide, or nil. Caller
// holds s.mu.
func (s *Session) answerOf(pid, slideID string) *model.Answer {
	d, ok := s.slides[slideID]
	if !ok || d.round != s.state.Rounds[slideID] {
		return nil
	}
	if r, ok := d.responses[pid]; ok {
		return &r.Answer
	}
	return nil
}

// path returns the self-paced slides participant pid visits, decided by the
// server from their own recorded answers: model.SurveyPath over the
// questions phones are offered (hidden slides left out, in the
// participant's own order when questions are shuffled), the same walk the
// phone runs. Caller holds s.mu.
func (s *Session) path(pid string) []string {
	order := s.paceOrder(pid)
	return s.pacePath(pid, order, positions(s, order))
}

// checkPath refuses answers to slides off the participant's path. Without
// skip logic every self-paced slide is on the path, so the check is
// skipped. Caller holds s.mu.
func (s *Session) checkPath(pid, slideID string) error {
	if !s.pres.HasBranching() {
		return nil
	}
	for _, id := range s.path(pid) {
		if id == slideID {
			return nil
		}
	}
	return ErrNotOnPath
}

// nextAfter returns the slide that follows slideID on pid's path, or
// model.EndSurvey. Caller holds s.mu.
func (s *Session) nextAfter(pid, slideID string) string {
	p := s.path(pid)
	for i, id := range p {
		if id == slideID && i+1 < len(p) {
			return p[i+1]
		}
	}
	return model.EndSurvey
}
