package export

// Export sheets for self-paced branching (the path each participant took)
// and team play (team per participant and team totals). Participants are
// always pseudonymous.

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// currentAnswers groups the current-round answers by participant and slide.
func currentAnswers(res *store.Results, rounds map[string]int) map[string]map[string]*model.Answer {
	out := map[string]map[string]*model.Answer{}
	if res == nil {
		return out
	}
	for i := range res.Responses {
		r := &res.Responses[i]
		if r.Round != rounds[r.SlideID] {
			continue
		}
		if out[r.ParticipantID] == nil {
			out[r.ParticipantID] = map[string]*model.Answer{}
		}
		out[r.ParticipantID][r.SlideID] = &r.Answer
	}
	return out
}

// PathSheet lists the way every participant who answered took through a
// self-paced survey with skip logic. ok is false when the presentation has
// no skip logic or is presenter-paced.
func PathSheet(p *model.Presentation, res *store.Results, rounds map[string]int) (Sheet, bool) {
	sh := Sheet{Name: "Paths", Rows: [][]string{{"Participant", "Path (slide numbers)", "Slides on path", "Answered on path", "Reached the end"}}}
	if p.Settings.Pace != "audience" || !p.HasBranching() {
		return sh, false
	}
	num := map[string]string{}
	for i, sl := range p.Slides {
		num[sl.ID] = strconv.Itoa(i + 1)
	}
	byPart := currentAnswers(res, rounds)
	if res != nil {
		for _, e := range res.Entries {
			if e.Round == rounds[e.SlideID] {
				if byPart[e.ParticipantID] == nil {
					byPart[e.ParticipantID] = map[string]*model.Answer{}
				}
				if _, ok := byPart[e.ParticipantID][e.SlideID]; !ok {
					byPart[e.ParticipantID][e.SlideID] = nil // answered, but not a branching answer
				}
			}
		}
	}
	type row struct {
		name  string
		cells []string
	}
	var rows []row
	for pid, answers := range byPart {
		path := model.SurveyPath(p, func(id string) *model.Answer { return answers[id] })
		steps := make([]string, len(path))
		answered := 0
		for i, id := range path {
			steps[i] = num[id]
			if _, ok := answers[id]; ok {
				answered++
			}
		}
		end := "no"
		if len(path) > 0 {
			if _, ok := answers[path[len(path)-1]]; ok {
				end = "yes"
			}
		}
		name := pseudonym(p.ID, pid)
		rows = append(rows, row{name, []string{name, strings.Join(steps, " → "), strconv.Itoa(len(path)), strconv.Itoa(answered), end}})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	for _, r := range rows {
		sh.Rows = append(sh.Rows, r.cells)
	}
	return sh, true
}

// TeamSheets lists the team totals and the team of every participant.
// members maps participant ids to team ids; standings come from the live
// session. It returns nothing when team play is off.
func TeamSheets(p *model.Presentation, res *store.Results, rounds map[string]int, members map[string]string, standings []live.TeamEntry) []Sheet {
	if !p.Settings.TeamsOn() {
		return nil
	}
	totals := Sheet{Name: "Teams", Rows: [][]string{{"Rank", "Team", "Members", "Total points", "Average points", "Score (" + p.Settings.Teams.Scoring + ")"}}}
	for _, t := range standings {
		avg := ""
		if t.Members > 0 {
			avg = f1(round1(float64(t.Total) / float64(t.Members)))
		}
		totals.Rows = append(totals.Rows, []string{strconv.Itoa(t.Rank), t.Name, strconv.Itoa(t.Members), strconv.Itoa(t.Total), avg, strconv.Itoa(t.Score)})
	}
	points := map[string]int{}
	if res != nil {
		for _, r := range res.Responses {
			if sl, _ := p.SlideByID(r.SlideID); sl != nil && sl.Type == model.Quiz && r.Round == rounds[r.SlideID] {
				points[r.ParticipantID] += r.Score
			}
		}
	}
	people := Sheet{Name: "Team members", Rows: [][]string{{"Participant", "Team", "Points"}}}
	var rows [][]string
	for pid, tid := range members {
		t := p.Settings.Teams.TeamByID(tid)
		if t == nil {
			continue
		}
		rows = append(rows, []string{pseudonym(p.ID, pid), t.Name, strconv.Itoa(points[pid])})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i][1] != rows[j][1] {
			return rows[i][1] < rows[j][1]
		}
		return rows[i][0] < rows[j][0]
	})
	people.Rows = append(people.Rows, rows...)
	return []Sheet{totals, people}
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
