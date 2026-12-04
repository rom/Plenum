package server

import (
	"errors"
	"net/http"

	"github.com/rom/plenum/internal/live"
)

// handleTeam lets a participant pick their quiz team (team play).
func (s *Server) handleTeam(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.qa != nil && !s.d().lim.qa.Allow("team:"+pid) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		Team string `json:"team"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	team, err := sess.SetTeam(pid, in.Team)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"team": team})
}

// featureErr maps the errors of branching and team play to HTTP answers.
// It reports false for any other error.
func featureErr(w http.ResponseWriter, err error) bool {
	code := ""
	switch {
	case errors.Is(err, live.ErrNotOnPath):
		code = "not_on_path"
	case errors.Is(err, live.ErrTeamsDisabled):
		code = "teams_disabled"
	case errors.Is(err, live.ErrTeamsLocked), errors.Is(err, live.ErrTeamsAuto):
		code = "teams_locked"
	default:
		return false
	}
	writeErr(w, http.StatusConflict, code, err.Error())
	return true
}
