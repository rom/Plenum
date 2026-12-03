package live

import (
	"math"

	"github.com/rom/plenum/internal/model"
)

// Gradebook is the quiz result of every participant, for grade passback to
// a learning management system (LTI AGS).
//
// Grades measure correctness, not speed: each visible quiz question is
// worth its points, and an answer earns its credit (partial credit where
// the question allows it) times the points. The speed bonus of the live
// leaderboard is left out, so the maximum is reachable. A graded free-text
// answer earns the points the presenter gave it; until it is graded (and
// was not accepted automatically) it is pending manual grading.
type Gradebook struct {
	// Max is the sum of the points of the visible quiz questions.
	Max float64 `json:"max"`
	// Questions is the number of visible quiz questions.
	Questions int `json:"questions"`
	// Entries by participant id (participants with at least one answer).
	Entries map[string]GradeEntry `json:"entries"`
}

// GradeEntry is one participant's quiz result.
type GradeEntry struct {
	Score    float64 `json:"score"`
	Answered int     `json:"answered"`
	// PendingManual counts graded free-text answers not graded yet.
	PendingManual int `json:"pending_manual"`
}

// Gradebook computes the current round's quiz results.
func (s *Session) Gradebook() Gradebook {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := Gradebook{Entries: map[string]GradeEntry{}}
	for i := range s.pres.Slides {
		sl := &s.pres.Slides[i]
		if sl.Type != model.Quiz || sl.Hidden || sl.Points <= 0 {
			continue
		}
		g.Questions++
		g.Max += float64(sl.Points)
		d, ok := s.slides[sl.ID]
		if !ok || d.round != s.state.Rounds[sl.ID] {
			continue
		}
		for pid, r := range d.responses {
			e := g.Entries[pid]
			e.Answered++
			switch {
			case sl.IsQuiz(model.QuizGraded) && r.Answer.Grade != nil:
				e.Score += float64(r.Answer.Grade.Points)
			case sl.IsQuiz(model.QuizGraded):
				e.PendingManual++
			default:
				e.Score += model.QuizCredit(sl, r.Answer) * float64(sl.Points)
			}
			g.Entries[pid] = e
		}
	}
	for pid, e := range g.Entries {
		e.Score = math.Round(e.Score*100) / 100
		g.Entries[pid] = e
	}
	return g
}

// Nicknames returns the display name of every participant of the
// session (the chosen nickname or the generated fun name).
func (s *Session) Nicknames() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.participants))
	for pid := range s.participants {
		out[pid] = s.nickname(pid)
	}
	return out
}
