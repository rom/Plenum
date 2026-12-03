package model

// Team play for quizzes: participants play in teams and a team leaderboard
// is shown next to the individual one.

import (
	"fmt"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Limits for team play.
const (
	MinTeams      = 2
	MaxTeams      = 12
	MaxTeamName   = 40
	TeamAverage   = "average"
	TeamSum       = "sum"
	TeamsChoose   = "choose"
	TeamsAutoFill = "auto"
)

// TeamColors is the default palette, used for teams without a colour. Every
// colour has at least 3:1 contrast against white (WCAG non-text contrast);
// team names are always printed next to a bar, never on it.
var TeamColors = []string{"#2563EB", "#DC2626", "#059669", "#D97706", "#7C3AED", "#DB2777",
	"#0891B2", "#65A30D", "#EA580C", "#4F46E5", "#0D9488", "#9333EA"}

// Team is one quiz team.
type Team struct {
	ID    string `json:"id" yaml:"id,omitempty"`
	Name  string `json:"name" yaml:"name"`
	Color string `json:"color" yaml:"color,omitempty"`
}

// TeamSettings configures team play.
type TeamSettings struct {
	Enabled bool `json:"enabled" yaml:"enabled,omitempty"`
	// Assign is "choose" (participants pick a team when they join) or
	// "auto" (participants are put in the smallest team).
	Assign string `json:"assign" yaml:"assign,omitempty"`
	// Scoring is "average" (default: team size does not dominate) or "sum".
	Scoring string `json:"scoring" yaml:"scoring,omitempty"`
	Teams   []Team `json:"teams,omitempty" yaml:"teams,omitempty"`
}

// TeamByID returns the team with id, or nil.
func (t *TeamSettings) TeamByID(id string) *Team {
	if t == nil {
		return nil
	}
	for i := range t.Teams {
		if t.Teams[i].ID == id {
			return &t.Teams[i]
		}
	}
	return nil
}

// TeamsOn reports whether team play is enabled for the settings.
func (s *Settings) TeamsOn() bool {
	return s.Teams != nil && s.Teams.Enabled && len(s.Teams.Teams) >= MinTeams
}

// normalizeTeams validates team settings. A disabled configuration is kept
// (so it can be switched back on) but may have fewer than two teams.
func normalizeTeams(t *TeamSettings) error {
	if t.Assign == "" {
		t.Assign = TeamsChoose
	}
	if t.Assign != TeamsChoose && t.Assign != TeamsAutoFill {
		return verr("settings.teams.assign", "must be choose or auto")
	}
	if t.Scoring == "" {
		t.Scoring = TeamAverage
	}
	if t.Scoring != TeamAverage && t.Scoring != TeamSum {
		return verr("settings.teams.scoring", "must be average or sum")
	}
	if len(t.Teams) > MaxTeams {
		return verr("settings.teams.teams", "at most %d teams", MaxTeams)
	}
	if t.Enabled && len(t.Teams) < MinTeams {
		return verr("settings.teams.teams", "at least %d teams are needed", MinTeams)
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for i := range t.Teams {
		tm := &t.Teams[i]
		path := fmt.Sprintf("settings.teams.teams[%d]", i)
		if tm.ID == "" {
			tm.ID = NewID()
		}
		if !ValidID(tm.ID) || ids[tm.ID] {
			return verr(path+".id", "invalid or duplicate id")
		}
		ids[tm.ID] = true
		tm.Name = textutil.Line(tm.Name, MaxTeamName)
		if tm.Name == "" {
			return verr(path+".name", "a team name is required")
		}
		key := strings.ToLower(textutil.Fold(tm.Name))
		if names[key] {
			return verr(path+".name", "team names must be different")
		}
		names[key] = true
		if tm.Color == "" {
			tm.Color = TeamColors[i%len(TeamColors)]
		}
		if !colorRe.MatchString(tm.Color) {
			return verr(path+".color", "must be #RRGGBB")
		}
		tm.Color = strings.ToUpper(tm.Color)
	}
	return nil
}
