package export

import (
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/model"
)

// FollowupRow is one question of the post-event follow-up list, with the
// owner's display name resolved by the caller.
type FollowupRow struct {
	Question   string
	Votes      int
	Labels     []string
	Owner      string
	Status     string // model.Follow*
	Moderation string // visible, pending, answered
	Answer     string // published (public) replies
	Merged     int    // questions merged into this one
	CreatedAt  int64  // Unix ms
}

// FollowupSheet is the follow-up list as a spreadsheet table. It never
// contains participant names, only the operator each question is assigned to.
func FollowupSheet(rows []FollowupRow) Sheet {
	sh := Sheet{Name: "Follow-up", Rows: [][]string{{"Question", "Votes", "Labels", "Owner", "Status", "Moderation", "Answer", "Merged duplicates", "Asked (UTC)"}}}
	for _, r := range rows {
		sh.Rows = append(sh.Rows, []string{r.Question, strconv.Itoa(r.Votes), strings.Join(r.Labels, ", "), r.Owner,
			r.Status, r.Moderation, r.Answer, strconv.Itoa(r.Merged), time.UnixMilli(r.CreatedAt).UTC().Format("2006-01-02 15:04:05")})
	}
	return sh
}

// followupWorthy reports whether the follow-up list adds anything to the
// plain Q&A table of a report: some question has an owner, a published
// answer or a follow-up status other than open/answered.
func followupWorthy(rows []FollowupRow) bool {
	for _, r := range rows {
		if r.Owner != "" || r.Answer != "" || r.Status == model.FollowInProgress || r.Status == model.FollowWontAnswer {
			return true
		}
	}
	return false
}

// followupBlocks is the follow-up section of a report: visible and
// answered questions only (pending ones are not reported), most votes
// first as given.
func followupBlocks(rows []FollowupRow, l Labels) []Block {
	if !followupWorthy(rows) {
		return nil
	}
	status := map[string]string{model.FollowOpen: l.Open, model.FollowInProgress: l.InProgress,
		model.FollowAnswered: l.AnsweredStatus, model.FollowWontAnswer: l.WontAnswer}
	b := Block{Kind: KindTable, Head: []string{l.QA, l.Owner, l.Status, l.Answer}}
	n := 0
	for _, r := range rows {
		if r.Moderation == "pending" || r.Moderation == "hidden" {
			continue
		}
		if len(b.Rows) == MaxReportQuestions {
			n++
			continue
		}
		b.Rows = append(b.Rows, []string{clip(r.Question, MaxReportTextRunes), clip(r.Owner, 80), status[r.Status], clip(r.Answer, MaxReportTextRunes)})
	}
	if len(b.Rows) == 0 {
		return nil
	}
	b.More = n
	return []Block{b}
}
