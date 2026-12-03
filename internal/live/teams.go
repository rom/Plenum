package live

import (
	"errors"
	"math"
	"sort"

	"github.com/rom/plenum/internal/model"
)

// Team play errors.
var (
	ErrTeamsDisabled = errors.New("team play is not enabled")
	ErrTeamsLocked   = errors.New("teams are locked once the quiz has started")
	ErrTeamsAuto     = errors.New("teams are assigned automatically")
)

// TeamEntry is a row on the team leaderboard.
type TeamEntry struct {
	Rank  int    `json:"rank"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	// Score is what the team is ranked by: the members' average points
	// (rounded) or their sum, as the presenter chose.
	Score   int `json:"score"`
	Total   int `json:"total"`
	Members int `json:"members"`
}

// teamOf returns pid's team id when team play is on and the team still
// exists. Caller holds s.mu.
func (s *Session) teamOf(pid string) string {
	if !s.pres.Settings.TeamsOn() {
		return ""
	}
	tid := s.state.Teams[pid]
	if s.pres.Settings.Teams.TeamByID(tid) == nil {
		return ""
	}
	return tid
}

// assignTeam moves pid into team tid. Caller holds s.mu.
func (s *Session) assignTeam(pid, tid string) {
	if old, ok := s.state.Teams[pid]; ok {
		s.teamSize[old]--
		if s.teamSize[old] <= 0 {
			delete(s.teamSize, old)
		}
	}
	s.state.Teams[pid] = tid
	s.teamSize[tid]++
	s.touch(true)
}

// ensureTeam puts a participant without a team into the smallest team
// (the first one in the list on a tie), so every quiz player counts for a
// team. Caller holds s.mu.
func (s *Session) ensureTeam(pid string) {
	if !s.pres.Settings.TeamsOn() || s.teamOf(pid) != "" {
		return
	}
	best := ""
	for _, t := range s.pres.Settings.Teams.Teams {
		if best == "" || s.teamSize[t.ID] < s.teamSize[best] {
			best = t.ID
		}
	}
	s.assignTeam(pid, best)
}

// autoTeam assigns a team on joining when teams are filled automatically.
// Caller holds s.mu.
func (s *Session) autoTeam(pid string) {
	if s.pres.Settings.TeamsOn() && s.pres.Settings.Teams.Assign == model.TeamsAutoFill {
		s.ensureTeam(pid)
	}
}

// teamsLocked reports whether the quiz has started: a quiz question is
// open in a running session, or any quiz question has answers in its
// current round. Caller holds s.mu.
func (s *Session) teamsLocked() bool {
	if s.state.Active && s.state.QuizSlide != "" {
		return true
	}
	for i := range s.pres.Slides {
		sl := &s.pres.Slides[i]
		if sl.Type != model.Quiz {
			continue
		}
		if d, ok := s.slides[sl.ID]; ok && d.round == s.state.Rounds[sl.ID] && len(d.responses) > 0 {
			return true
		}
	}
	return false
}

// SetTeam lets a participant pick (or switch) their team until the quiz
// starts. It returns the team id.
func (s *Session) SetTeam(pid, teamID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.participants[pid]; !ok {
		return "", ErrNotParticipant
	}
	set := s.pres.Settings.Teams
	if !s.pres.Settings.TeamsOn() {
		return "", ErrTeamsDisabled
	}
	if set.TeamByID(teamID) == nil {
		return "", &model.ValidationError{Field: "team", Message: "unknown team"}
	}
	if s.teamOf(pid) == teamID {
		return teamID, nil
	}
	if set.Assign == model.TeamsAutoFill {
		return "", ErrTeamsAuto
	}
	if s.teamsLocked() {
		return "", ErrTeamsLocked
	}
	s.assignTeam(pid, teamID)
	return teamID, nil
}

// restoreTeams drops assignments of participants that no longer exist
// (results were erased) and rebuilds the team sizes. Caller holds s.mu.
func (s *Session) restoreTeams() {
	s.teamSize = map[string]int{}
	for pid, tid := range s.state.Teams {
		if _, ok := s.participants[pid]; !ok {
			delete(s.state.Teams, pid)
			s.stateDirty = true
			continue
		}
		s.teamSize[tid]++
	}
}

// teamStandings ranks the teams. Every team is listed, empty ones too;
// ties share a rank and keep the presenter's team order.
func teamStandings(set *model.TeamSettings, members map[string]string, scores map[string]int) []TeamEntry {
	idx := make(map[string]int, len(set.Teams))
	out := make([]TeamEntry, len(set.Teams))
	for i, t := range set.Teams {
		out[i] = TeamEntry{ID: t.ID, Name: t.Name, Color: t.Color}
		idx[t.ID] = i
	}
	for pid, tid := range members {
		if i, ok := idx[tid]; ok {
			out[i].Members++
			out[i].Total += scores[pid]
		}
	}
	for i := range out {
		e := &out[i]
		switch {
		case set.Scoring == model.TeamSum:
			e.Score = e.Total
		case e.Members > 0:
			e.Score = int(math.Round(float64(e.Total) / float64(e.Members)))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	for i := range out {
		if i > 0 && out[i].Score == out[i-1].Score {
			out[i].Rank = out[i-1].Rank
		} else {
			out[i].Rank = i + 1
		}
	}
	return out
}

// teams returns the team leaderboard, or nil when team play is off. Caller
// holds s.mu.
func (s *Session) teams() []TeamEntry {
	if !s.pres.Settings.TeamsOn() {
		return nil
	}
	return teamStandings(s.pres.Settings.Teams, s.state.Teams, s.scores())
}

// TeamData returns the team of every participant and the team standings,
// for exports. Both are empty when team play is off.
func (s *Session) TeamData() (map[string]string, []TeamEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for pid := range s.state.Teams {
		if tid := s.teamOf(pid); tid != "" {
			out[pid] = tid
		}
	}
	return out, s.teams()
}

// teamSizes returns the member count per team for the presenter console.
// Caller holds s.mu.
func (s *Session) teamSizes() map[string]int {
	if !s.pres.Settings.TeamsOn() {
		return nil
	}
	out := map[string]int{}
	for _, t := range s.pres.Settings.Teams.Teams {
		out[t.ID] = s.teamSize[t.ID]
	}
	return out
}
