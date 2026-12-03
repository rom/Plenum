package model

import (
	"strings"
	"testing"
)

func teamsOf(n int) []Team {
	out := make([]Team, n)
	for i := range out {
		out[i] = Team{Name: "Team " + string(rune('A'+i))}
	}
	return out
}

func TestTeams_LogicDefaults(t *testing.T) {
	s := Settings{Teams: &TeamSettings{Enabled: true, Teams: teamsOf(3)}}
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	ts := s.Teams
	if ts.Assign != TeamsChoose || ts.Scoring != TeamAverage {
		t.Fatalf("defaults: %+v", ts)
	}
	for i, tm := range ts.Teams {
		if !ValidID(tm.ID) || tm.Color != TeamColors[i] {
			t.Fatalf("team %d: %+v", i, tm)
		}
	}
	if !s.TeamsOn() || ts.TeamByID(ts.Teams[1].ID) != &ts.Teams[1] || ts.TeamByID("nope") != nil {
		t.Fatal("lookup")
	}
	var nilTeams *TeamSettings
	if nilTeams.TeamByID("x") != nil {
		t.Fatal("nil settings")
	}
	off := Settings{Teams: &TeamSettings{Teams: teamsOf(1)}}
	if err := NormalizeSettings(&off); err != nil || off.TeamsOn() {
		t.Fatalf("a disabled config may have one team: %v", err)
	}
	if (&Settings{}).TeamsOn() {
		t.Fatal("no teams")
	}
}

func TestTeams_BoundaryCount(t *testing.T) {
	for _, c := range []struct {
		n  int
		ok bool
	}{{1, false}, {2, true}, {12, true}, {13, false}} {
		s := Settings{Teams: &TeamSettings{Enabled: true, Teams: teamsOf(c.n)}}
		if err := NormalizeSettings(&s); (err == nil) != c.ok {
			t.Errorf("%d teams: %v", c.n, err)
		}
	}
	long := strings.Repeat("ä", MaxTeamName+5)
	s := Settings{Teams: &TeamSettings{Enabled: true, Teams: []Team{{Name: long}, {Name: "B"}}}}
	if err := NormalizeSettings(&s); err != nil || len([]rune(s.Teams.Teams[0].Name)) != MaxTeamName {
		t.Fatalf("name not truncated: %v", err)
	}
}

func TestTeams_NegativeValidation(t *testing.T) {
	cases := []struct {
		name  string
		ts    TeamSettings
		field string
	}{
		{"assign", TeamSettings{Assign: "random", Teams: teamsOf(2)}, "settings.teams.assign"},
		{"scoring", TeamSettings{Scoring: "max", Teams: teamsOf(2)}, "settings.teams.scoring"},
		{"blank name", TeamSettings{Teams: []Team{{Name: " ​ "}, {Name: "B"}}}, "settings.teams.teams[0].name"},
		{"duplicate name (case, width)", TeamSettings{Teams: []Team{{Name: "Red"}, {Name: "ＲＥＤ"}}}, "settings.teams.teams[1].name"},
		{"duplicate id", TeamSettings{Teams: []Team{{ID: "a", Name: "A"}, {ID: "a", Name: "B"}}}, "settings.teams.teams[1].id"},
		{"bad id", TeamSettings{Teams: []Team{{ID: "a b", Name: "A"}, {Name: "B"}}}, "settings.teams.teams[0].id"},
		{"css colour", TeamSettings{Teams: []Team{{Name: "A", Color: "red;background:url(x)"}, {Name: "B"}}}, "settings.teams.teams[0].color"},
		{"too many", TeamSettings{Teams: teamsOf(13)}, "settings.teams.teams"},
	}
	for _, c := range cases {
		ts := c.ts
		s := Settings{Teams: &ts}
		err := NormalizeSettings(&s)
		ve, ok := err.(*ValidationError)
		if !ok || ve.Field != c.field {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

func TestTeams_EncodingColourUppercased(t *testing.T) {
	s := Settings{Teams: &TeamSettings{Teams: []Team{{Name: "Ålands lag 🦊", Color: "#abcdef"}, {Name: "Æ"}}}}
	if err := NormalizeSettings(&s); err != nil {
		t.Fatal(err)
	}
	if s.Teams.Teams[0].Color != "#ABCDEF" || s.Teams.Teams[0].Name != "Ålands lag 🦊" {
		t.Fatalf("%+v", s.Teams.Teams[0])
	}
}
