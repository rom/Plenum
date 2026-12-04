package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type qaResp struct {
	ID    string              `json:"id"`
	Frame live.PresenterFrame `json:"frame"`
}

func (c *client) qa(id string, a map[string]any) (resp, qaResp) {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+id+"/qa", a)
	var out qaResp
	if r.code == 200 {
		r.json(c.e.t, &out)
	}
	return r, out
}

func (p *participant) ask(text string) (resp, live.QuestionView) {
	r := p.do("POST", "/api/v1/live/"+p.code+"/questions", map[string]any{"text": text, "anonymous": true})
	var q live.QuestionView
	if r.code == 201 {
		r.json(p.e.t, &q)
	}
	return r, q
}

func qaDeck() *model.Presentation {
	p := quizDeck()
	p.Settings.QAModeration = true
	return p
}

// TestQA_ModeratorFlow: a moderator approves, replies, labels, assigns,
// merges and follows up questions through the moderation API; the audit
// log records it; participants only ever see the public parts.
func TestQA_ModeratorFlow(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	mod := e.user("mod@x.se", auth.RolePresenter)
	e.user("viewer@x.se", auth.RolePresenter)
	e.user("stranger@x.se", auth.RolePresenter)
	p := owner.createPres(qaDeck())
	e.grant(p.ID, "mod@x.se", auth.ShareModerator)
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	owner.control(p.ID, live.Control{Action: "start"})

	part := e.join(p.Code)
	r, q1 := part.ask("How do we hire?")
	if r.code != 201 || q1.Status != store.StatusPending {
		t.Fatalf("ask: %d %s", r.code, r.body)
	}
	_, q2 := part.ask("Hiring plans SECRETDUP?")
	base := "/api/v1/presentations/" + p.ID

	// Approve both, reply publicly and privately, label, assign, merge.
	for _, id := range []string{q1.ID, q2.ID} {
		if r, _ := mod.qa(p.ID, map[string]any{"action": "status", "target": id, "status": "visible"}); r.code != 200 {
			t.Fatalf("approve: %d %s", r.code, r.body)
		}
	}
	_, lab := mod.qa(p.ID, map[string]any{"action": "label_create", "name": "SECRETLABEL", "color": "green"})
	if lab.ID == "" || len(lab.Frame.Labels) != 1 || lab.Frame.Labels[0].FG == "" {
		t.Fatalf("label: %+v", lab)
	}
	mod.qa(p.ID, map[string]any{"action": "labels", "target": q1.ID, "labels": []string{lab.ID}})
	mod.qa(p.ID, map[string]any{"action": "reply", "target": q1.ID, "body": "SECRETNOTE ask HR", "visibility": "private"})
	if r, out := mod.qa(p.ID, map[string]any{"action": "reply", "target": q1.ID, "body": "We hire in spring.", "mark_answered": true}); r.code != 200 || out.ID == "" {
		t.Fatalf("reply: %d %s", r.code, r.body)
	}
	modID := e.uid("mod@x.se")
	if r, _ := mod.qa(p.ID, map[string]any{"action": "assign", "target": q1.ID, "assignee": modID}); r.code != 200 {
		t.Fatalf("assign: %d %s", r.code, r.body)
	}
	// Only people who may moderate can be assigned.
	for _, who := range []string{e.uid("viewer@x.se"), e.uid("stranger@x.se"), "nosuchuser00000"} {
		if r, _ := mod.qa(p.ID, map[string]any{"action": "assign", "target": q1.ID, "assignee": who}); r.code != 400 {
			t.Errorf("assign %s: %d", who, r.code)
		}
	}
	_, merged := mod.qa(p.ID, map[string]any{"action": "merge", "target": q1.ID, "ids": []string{q2.ID}})
	if len(merged.Frame.Questions) != 1 || len(merged.Frame.Questions[0].Merged) != 1 {
		t.Fatalf("merge: %+v", merged.Frame.Questions)
	}

	// Participants: public reply, no private data.
	st := part.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	for _, secret := range []string{"SECRETDUP", "SECRETNOTE", "SECRETLABEL", modID, `"assignee"`, `"labels"`} {
		if strings.Contains(string(st.body), secret) {
			t.Errorf("participant state leaks %q", secret)
		}
	}
	if !strings.Contains(string(st.body), "We hire in spring.") {
		t.Fatal("public reply missing")
	}

	// Moderator snapshot, follow-up list and exports.
	var snap live.PresenterFrame
	mod.do("GET", base+"/qa", nil).json(t, &snap)
	if len(snap.Questions) != 1 || snap.Questions[0].Assignee != modID || len(snap.Questions[0].Replies) != 2 {
		t.Fatalf("snapshot: %+v", snap.Questions)
	}
	var fu struct {
		Items []followupView `json:"items"`
	}
	mod.do("GET", base+"/qa/followup", nil).json(t, &fu)
	if len(fu.Items) != 1 || fu.Items[0].Owner == "" || fu.Items[0].Answer != "We hire in spring." || fu.Items[0].Status != model.FollowAnswered {
		t.Fatalf("followup: %+v", fu.Items)
	}
	csv := mod.do("GET", base+"/qa/followup/export/csv", nil)
	if csv.code != 200 || !strings.Contains(string(csv.body), "We hire in spring.") || !strings.Contains(string(csv.body), "SECRETLABEL") {
		t.Fatalf("csv: %d %s", csv.code, csv.body)
	}
	if r := mod.do("GET", base+"/qa/followup/export/html", nil); r.code != 404 {
		t.Fatalf("unknown format: %d", r.code)
	}
	res := owner.do("GET", base+"/results/export/csv", nil)
	if !strings.Contains(string(res.body), "Follow-up") {
		t.Fatal("results export lacks the follow-up list")
	}
	if r := owner.do("GET", base+"/results/export/pdf", nil); r.code != 200 {
		t.Fatalf("pdf: %d", r.code)
	}
	var people []qaPerson
	mod.do("GET", base+"/qa/assignees", nil).json(t, &people)
	names := ""
	for _, x := range people {
		names += x.Email + " "
	}
	if !strings.Contains(names, "owner@x.se") || !strings.Contains(names, "mod@x.se") || strings.Contains(names, "viewer@x.se") {
		t.Fatalf("assignees: %s", names)
	}

	// Unmerge and audit trail.
	if r, out := mod.qa(p.ID, map[string]any{"action": "unmerge", "target": q2.ID}); r.code != 200 || len(out.Frame.Questions) != 2 {
		t.Fatalf("unmerge: %d", r.code)
	}
	for _, action := range []string{"qa.status", "qa.reply", "qa.labels", "qa.assign", "qa.merge", "qa.unmerge", "qa.label_create", "qa.followup.export"} {
		evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: action, TargetID: p.ID})
		if len(evs) == 0 {
			t.Errorf("no audit entry %s", action)
		} else if action != "qa.followup.export" && evs[0].ActorID != modID {
			t.Errorf("%s actor %s", action, evs[0].ActorID)
		}
	}
}

// TestQA_ModeratorSecurity: the moderator role cannot edit the
// presentation, change slides or control the session, through any route.
func TestQA_ModeratorSecurity(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	mod := e.user("mod@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	p := owner.createPres(qaDeck())
	e.grant(p.ID, "mod@x.se", auth.ShareModerator)
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	owner.control(p.ID, live.Control{Action: "start"})
	part := e.join(p.Code)
	_, q := part.ask("Question")
	base := "/api/v1/presentations/" + p.ID
	denied := []struct {
		method, path string
		body         any
	}{
		{"PUT", "", map[string]any{"title": "Hijacked", "slides": []any{}}},
		{"PATCH", "", map[string]any{"title": "Hijacked"}},
		{"DELETE", "", nil},
		{"POST", "/live", map[string]any{"action": "next"}},
		{"POST", "/live", map[string]any{"action": "stop"}},
		{"POST", "/live", map[string]any{"action": "question_status", "target": q.ID, "status": "visible"}},
		{"POST", "/live", map[string]any{"action": "reset_all"}},
		{"GET", "/live", nil},
		{"POST", "/projector", map[string]any{"enabled": true}},
		{"POST", "/remote", nil},
		{"DELETE", "/remote", nil},
		{"POST", "/embed", nil},
		{"DELETE", "/results", nil},
		{"POST", "/access", map[string]any{"email": "viewer@x.se", "role": "editor"}},
		{"PUT", "/tags", map[string]any{"tags": []string{"x"}}},
		{"POST", "/sessions", nil},
	}
	for _, d := range denied {
		if r := mod.do(d.method, base+d.path, d.body); r.code != 404 && r.code != 403 {
			t.Errorf("moderator %s %s: %d", d.method, d.path, r.code)
		}
	}
	var got model.Presentation
	owner.do("GET", base, nil).json(t, &got)
	if got.Title != p.Title {
		t.Fatal("presentation changed")
	}
	// A viewer cannot moderate; neither can strangers or participants.
	if r, _ := viewer.qa(p.ID, map[string]any{"action": "status", "target": q.ID, "status": "visible"}); r.code != 404 {
		t.Fatalf("viewer: %d", r.code)
	}
	if r := part.do("POST", base+"/qa", map[string]any{"action": "status", "target": q.ID, "status": "visible"}); r.code != 401 {
		t.Fatalf("participant: %d", r.code)
	}
	// Bad commands.
	for _, body := range []map[string]any{
		{"action": "start"},
		{"action": "status", "target": q.ID, "status": "gone"},
		{"action": "reply", "target": q.ID, "body": strings.Repeat("x", maxQABody)},
		{"action": "status", "target": q.ID, "bogus": 1},
	} {
		if r, _ := mod.qa(p.ID, body); r.code < 400 || r.code >= 500 {
			t.Errorf("%v: %d", body["action"], r.code)
		}
	}
	if r, _ := mod.qa(p.ID, map[string]any{"action": "status", "target": "nope", "status": "visible"}); r.code != 404 {
		t.Fatalf("unknown question: %d", r.code)
	}
	// The moderator may still moderate and read the live data.
	if r, _ := mod.qa(p.ID, map[string]any{"action": "status", "target": q.ID, "status": "visible"}); r.code != 200 {
		t.Fatalf("moderate: %d", r.code)
	}
	if code := mod.status("GET", base+"/qa/stream", nil); code != 200 {
		t.Fatalf("stream: %d", code)
	}
	if code := mod.status("GET", base+"/live/stream", nil); code != 404 {
		t.Fatalf("presenter stream: %d", code)
	}
}

// TestQA_OpeningHours: questions are collected before the session starts
// within the opening hours, refused outside them, and the participant
// endpoints report why.
func TestQA_OpeningHours(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := qaDeck()
	p.Settings.QAModeration = false
	now := time.Now().UTC()
	p.Settings.QAOpensAt = now.Add(time.Hour).Format(time.RFC3339)
	p = owner.createPres(p)
	part := e.join(p.Code)
	if r, _ := part.ask("Too early"); r.code != 409 || r.errCode() != "qa_not_open" {
		t.Fatalf("early: %d %s", r.code, r.body)
	}
	// Open now, closing later: ask without a running session.
	p.Settings.QAOpensAt = now.Add(-time.Hour).Format(time.RFC3339)
	p.Settings.QAClosesAt = now.Add(time.Hour).Format(time.RFC3339)
	if r := owner.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 200 {
		t.Fatalf("update: %d %s", r.code, r.body)
	} else {
		r.json(t, p)
	}
	r, q := part.ask("Before the event")
	if r.code != 201 {
		t.Fatalf("ask: %d %s", r.code, r.body)
	}
	if v := part.do("POST", "/api/v1/live/"+p.Code+"/questions/"+q.ID+"/vote", map[string]any{"on": true}); v.code != 200 {
		t.Fatalf("vote: %d %s", v.code, v.body)
	}
	var f live.ParticipantFrame
	part.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &f)
	if f.Active || len(f.Questions) != 1 || f.Settings.QAClosesAt == "" {
		t.Fatalf("frame: %+v", f)
	}
	// Closed.
	p.Settings.QAOpensAt = now.Add(-2 * time.Hour).Format(time.RFC3339)
	p.Settings.QAClosesAt = now.Add(-time.Hour).Format(time.RFC3339)
	if r := owner.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 200 {
		t.Fatalf("update: %d %s", r.code, r.body)
	} else {
		r.json(t, p)
	}
	if r, _ := part.ask("Too late"); r.code != 409 || r.errCode() != "qa_closed" {
		t.Fatalf("late: %d %s", r.code, r.body)
	}
	// Invalid window.
	p.Settings.QAOpensAt = "next week"
	if r := owner.do("PUT", "/api/v1/presentations/"+p.ID, p); r.code != 400 {
		t.Fatalf("invalid window: %d", r.code)
	}
}
