package live

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// teamDeck is deck() with three teams.
func teamDeck(assign, scoring string) *model.Presentation {
	p := deck()
	p.Settings.Teams = &model.TeamSettings{Enabled: true, Assign: assign, Scoring: scoring, Teams: []model.Team{
		{ID: "red", Name: "Red"}, {ID: "blue", Name: "Blue"}, {ID: "green", Name: "Green"}}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestTeams_LogicChooseAndLock(t *testing.T) {
	_, s, _, _ := started(t, teamDeck("", ""))
	pids := join(t, s, 3)
	if m, _ := s.Mine(pids[0]); m.Team != "" {
		t.Fatal("choose mode must not assign on join")
	}
	if tid, err := s.SetTeam(pids[0], "red"); err != nil || tid != "red" {
		t.Fatal(tid, err)
	}
	if _, err := s.SetTeam(pids[0], "blue"); err != nil {
		t.Fatalf("switching before the quiz: %v", err)
	}
	if _, err := s.SetTeam(pids[0], "nope"); !model.IsValidation(err) {
		t.Fatalf("unknown team: %v", err)
	}
	if _, err := s.SetTeam(pids[0], ""); !model.IsValidation(err) {
		t.Fatalf("empty team: %v", err)
	}
	if _, err := s.SetTeam("ghost", "red"); !errors.Is(err, ErrNotParticipant) {
		t.Fatal(err)
	}
	if m, _ := s.Mine(pids[0]); m.Team != "blue" {
		t.Fatalf("mine: %+v", m)
	}
	if s.ParticipantSnapshot().TeamsLocked {
		t.Fatal("locked before the quiz")
	}
	// The quiz starts: teams lock, re-picking one's own team is harmless.
	goTo(t, s, "qz")
	if !s.ParticipantSnapshot().TeamsLocked {
		t.Fatal("phones must learn that teams are locked")
	}
	if _, err := s.SetTeam(pids[0], "red"); !errors.Is(err, ErrTeamsLocked) {
		t.Fatalf("want locked, got %v", err)
	}
	if _, err := s.SetTeam(pids[0], "blue"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetTeam(pids[1], "red"); !errors.Is(err, ErrTeamsLocked) {
		t.Fatal("joining a team after the start is locked too")
	}
	// A player without a team is balanced into the smallest team.
	if _, err := s.Respond(pids[1], "qz", choose("a")); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.Mine(pids[1]); m.Team != "red" {
		t.Fatalf("auto-balanced into %q", m.Team)
	}
	// Stopping does not unlock: answers exist.
	s.Control(Control{Action: "stop"})
	if _, err := s.SetTeam(pids[2], "red"); !errors.Is(err, ErrTeamsLocked) {
		t.Fatal(err)
	}
	// A fresh game (reset all, off the quiz) unlocks.
	goTo(t, s, "mc")
	s.Control(Control{Action: "reset_all"})
	if _, err := s.SetTeam(pids[2], "red"); err != nil {
		t.Fatal(err)
	}
}

func TestTeams_NegativeDisabledAndAuto(t *testing.T) {
	_, s, _, _ := started(t, deck())
	pid := join(t, s, 1)[0]
	if _, err := s.SetTeam(pid, "red"); !errors.Is(err, ErrTeamsDisabled) {
		t.Fatal(err)
	}
	p := teamDeck("", "")
	p.Settings.Teams.Enabled = false
	s.UpdatePresentation(p)
	if _, err := s.SetTeam(pid, "red"); !errors.Is(err, ErrTeamsDisabled) {
		t.Fatal(err)
	}
	if fr := s.ParticipantSnapshot(); fr.Settings.Teams != nil {
		t.Fatal("disabled teams must not be sent")
	}
	_, s2, _, _ := started(t, teamDeck(model.TeamsAutoFill, ""))
	pid2 := join(t, s2, 1)[0]
	m, _ := s2.Mine(pid2)
	if m.Team != "red" {
		t.Fatalf("auto mode assigns on join: %q", m.Team)
	}
	if _, err := s2.SetTeam(pid2, "blue"); !errors.Is(err, ErrTeamsAuto) {
		t.Fatal(err)
	}
}

func TestTeams_LogicAutoBalance(t *testing.T) {
	_, s, _, _ := started(t, teamDeck(model.TeamsAutoFill, ""))
	join(t, s, 7)
	sizes := s.Snapshot().TeamSizes
	if sizes["red"] != 3 || sizes["blue"] != 2 || sizes["green"] != 2 {
		t.Fatalf("sizes %v", sizes)
	}
	// Teams enabled after people joined: they are placed when they rejoin.
	_, s2, _, _ := started(t, deck())
	pid := join(t, s2, 1)[0]
	s2.UpdatePresentation(teamDeck(model.TeamsAutoFill, ""))
	if _, err := s2.Join(pid, ""); err != nil {
		t.Fatal(err)
	}
	if m, _ := s2.Mine(pid); m.Team != "red" {
		t.Fatalf("rejoin: %q", m.Team)
	}
}

func TestTeamStandings_LogicScoringMath(t *testing.T) {
	set := &model.TeamSettings{Scoring: model.TeamAverage, Teams: []model.Team{
		{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C"}, {ID: "d", Name: "D"}}}
	members := map[string]string{"p1": "a", "p2": "a", "p3": "a", "p4": "b", "p5": "c", "p6": "c", "gone": "zzz"}
	scores := map[string]int{"p1": 1000, "p2": 500, "p3": 0, "p4": 600, "p5": 1001, "p6": 0, "solo": 5000, "gone": 99}
	got := teamStandings(set, members, scores)
	want := []TeamEntry{
		{Rank: 1, ID: "b", Name: "B", Score: 600, Total: 600, Members: 1}, // single member
		{Rank: 2, ID: "a", Name: "A", Score: 500, Total: 1500, Members: 3},
		{Rank: 2, ID: "c", Name: "C", Score: 501, Total: 1001, Members: 2}, // 500.5 rounds to 501
		{Rank: 4, ID: "d", Name: "D", Score: 0, Total: 0, Members: 0},      // empty team
	}
	// Ranking is by score: C (501) beats A (500).
	want[1], want[2] = want[2], want[1]
	want[1].Rank, want[2].Rank = 2, 3
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("average:\n got %+v\nwant %+v", got, want)
	}
	set.Scoring = model.TeamSum
	got = teamStandings(set, members, scores)
	if got[0].ID != "a" || got[0].Score != 1500 || got[1].ID != "c" || got[2].ID != "b" || got[3].Score != 0 {
		t.Fatalf("sum: %+v", got)
	}
}

func TestTeamStandings_BoundaryTiesAndEmpty(t *testing.T) {
	set := &model.TeamSettings{Scoring: model.TeamAverage, Teams: []model.Team{{ID: "x", Name: "X"}, {ID: "y", Name: "Y"}, {ID: "z", Name: "Z"}}}
	got := teamStandings(set, nil, nil)
	for _, e := range got {
		if e.Rank != 1 || e.Score != 0 || e.Members != 0 {
			t.Fatalf("all empty teams tie at rank 1: %+v", got)
		}
	}
	if got[0].ID != "x" || got[2].ID != "z" {
		t.Fatal("ties keep the presenter's order")
	}
	got = teamStandings(set, map[string]string{"p": "y", "q": "z"}, map[string]int{"p": 700, "q": 700})
	if got[0].Rank != 1 || got[1].Rank != 1 || got[2].Rank != 3 || got[0].ID != "y" {
		t.Fatalf("tie: %+v", got)
	}
}

func TestTeams_LeaderboardAndFrames(t *testing.T) {
	_, s, _, _ := started(t, teamDeck(model.TeamsAutoFill, ""))
	pids := join(t, s, 4)
	goTo(t, s, "qz")
	for _, pid := range pids[:2] {
		s.Respond(pid, "qz", choose("a"))
	}
	goTo(t, s, "lb")
	r := s.ParticipantSnapshot().Results
	if len(r.Teams) != 3 || len(r.Leaderboard) != 2 {
		t.Fatalf("leaderboard: %+v", r)
	}
	if r.Teams[0].ID != "blue" || r.Teams[0].Score != 1000 || r.Teams[1].ID != "red" || r.Teams[1].Score != 500 {
		t.Fatalf("team scores: %+v", r.Teams)
	}
	pf := s.ParticipantSnapshot()
	if pf.Settings.Teams == nil || len(pf.Settings.Teams.Teams) != 3 {
		t.Fatal("teams missing from participant settings")
	}
	pr := s.Snapshot()
	if pr.State.Teams != nil || pr.TeamSizes["red"] != 2 {
		t.Fatalf("presenter frame: %+v %v", pr.State.Teams, pr.TeamSizes)
	}
	raw := s.frame(AudiencePresenter)
	for _, pid := range pids {
		if containsStr(string(raw), pid) {
			t.Fatal("participant ids leaked to the presenter frame")
		}
	}
	members, standings := s.TeamData()
	if len(members) != 4 || len(standings) != 3 {
		t.Fatalf("%v %v", members, standings)
	}
	// Removing a team: its members no longer count.
	p := teamDeck(model.TeamsAutoFill, "")
	p.Settings.Teams.Teams = p.Settings.Teams.Teams[1:]
	s.UpdatePresentation(p)
	if m, _ := s.Mine(pids[0]); m.Team != "" {
		t.Fatalf("member of a deleted team: %q", m.Team)
	}
	if members, _ := s.TeamData(); len(members) != 2 {
		t.Fatalf("%v", members)
	}
	// Team play off: no team data at all.
	s.UpdatePresentation(deck())
	if members, st := s.TeamData(); len(members) != 0 || st != nil || s.Snapshot().TeamSizes != nil {
		t.Fatal("team play off")
	}
}

func TestTeams_ResiliencePersistAndErase(t *testing.T) {
	p := teamDeck(model.TeamsAutoFill, "")
	m, s, _, st := started(t, p)
	pids := join(t, s, 2)
	s.persistState(true)
	m.Discard(p.ID)
	st.mu.Lock()
	st.results = &store.Results{Participants: []store.Participant{{ID: pids[0]}}} // pids[1] erased
	st.mu.Unlock()
	s2, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if mine, _ := s2.Mine(pids[0]); mine.Team != "red" {
		t.Fatalf("team lost on restart: %q", mine.Team)
	}
	members, _ := s2.TeamData()
	if len(members) != 1 {
		t.Fatalf("erased participant kept a team: %v", members)
	}
	if s2.Snapshot().TeamSizes["blue"] != 0 || s2.Snapshot().TeamSizes["red"] != 1 {
		t.Fatal("sizes not rebuilt")
	}
}

func TestTeams_Concurrency(t *testing.T) {
	_, s, _, _ := started(t, teamDeck(model.TeamsAutoFill, ""))
	var wg sync.WaitGroup
	for i := 0; i < 90; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pid, err := s.Join("", fmt.Sprintf("c%03d", i))
			if err != nil {
				t.Error(err)
				return
			}
			s.Mine(pid)
			s.SetTeam(pid, "blue")
		}(i)
	}
	wg.Wait()
	sizes := s.Snapshot().TeamSizes
	if sizes["red"] != 30 || sizes["blue"] != 30 || sizes["green"] != 30 {
		t.Fatalf("auto balance under contention: %v", sizes)
	}
	// Choose mode: switching races with the quiz start; nobody is lost.
	_, s2, _, _ := started(t, teamDeck("", ""))
	pids := join(t, s2, 40)
	for i, pid := range pids {
		wg.Add(1)
		go func(i int, pid string) {
			defer wg.Done()
			s2.SetTeam(pid, []string{"red", "blue", "green"}[i%3])
			s2.Respond(pid, "qz", choose("a"))
		}(i, pid)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		goTo(t, s2, "qz")
	}()
	wg.Wait()
	total := 0
	for _, n := range s2.Snapshot().TeamSizes {
		total += n
	}
	members, _ := s2.TeamData()
	if total != len(members) || total > 40 {
		t.Fatalf("sizes %d vs members %d", total, len(members))
	}
}
