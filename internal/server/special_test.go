package server

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func specialServerDeck() *model.Presentation {
	return &model.Presentation{Title: "Day", Slides: []model.Slide{
		{Type: model.Start, Title: "Welcome", Agenda: []string{"Intro", "Workshop"}, Timer: 120, TimerStart: model.TimerStartAuto},
		{Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
		{Type: model.Pause, Body: "Coffee in the hall", BreakMinutes: 20, BreakSound: "library:gong", Image: "icon:coffee"},
		{Type: model.End, Title: "Thank you", FeedbackURL: "https://example.org/feedback", Contact: "Ann, ann@example.org", ShowSummary: true},
	}}
}

func TestSpecial_SecurityControlAccess(t *testing.T) {
	for _, a := range []string{"special_show", "special_hide", "break_add"} {
		if !remoteActions[a] {
			t.Errorf("the phone remote cannot send %s", a)
		}
	}
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(specialServerDeck())
	base := "/api/v1/presentations/" + p.ID
	other := e.user("other@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	if r := owner.do("POST", base+"/access", map[string]any{"email": "viewer@x.se", "role": "viewer"}); r.code != 201 && r.code != 200 {
		t.Fatalf("share: %d %s", r.code, r.body)
	}
	mustControl(t, owner, p.ID, "start")
	show := live.Control{Action: "special_show", Status: "pause", Index: 5}
	if r := other.control(p.ID, show); r.code != 404 {
		t.Fatalf("stranger: %d", r.code)
	}
	if r := viewer.control(p.ID, show); r.code != 404 && r.code != 403 {
		t.Fatalf("viewer: %d", r.code)
	}
	pt := e.join(p.Code)
	if r := pt.control(p.ID, show); r.code != 401 && r.code != 403 && r.code != 404 {
		t.Fatalf("participant: %d", r.code)
	}
	if r := owner.control(p.ID, live.Control{Action: "special_show", Status: "lunch"}); r.code != 400 {
		t.Fatalf("bad kind: %d", r.code)
	}
	r := owner.control(p.ID, show)
	var snap live.PresenterFrame
	r.json(t, &snap)
	if r.code != 200 || snap.Special == nil || snap.Special.Kind != "pause" || !snap.Special.Overlay || snap.Special.Body != "Coffee in the hall" {
		t.Fatalf("owner: %d %s", r.code, r.body)
	}
	if r := owner.control(p.ID, live.Control{Action: "special_hide"}); r.code != 200 {
		t.Fatal(r.code)
	}
}

func TestSpecial_LogicImportExportRoundTrip(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	p := c.createPres(specialServerDeck())
	if p.Slides[2].BreakMinutes != 20 || len(p.Slides[0].Agenda) != 2 || p.Slides[3].FeedbackURL != "https://example.org/feedback" {
		t.Fatalf("created %+v", p.Slides)
	}
	for _, format := range []string{"yaml", "json", "md"} {
		r := c.do("GET", "/api/v1/presentations/"+p.ID+"/document?format="+format, nil)
		if r.code != 200 {
			t.Fatalf("%s export: %d %s", format, r.code, r.body)
		}
		ct := map[string]string{"yaml": "application/yaml", "json": "application/json", "md": "text/markdown"}[format]
		r2 := c.raw("POST", "/api/v1/presentations/import", strings.NewReader(string(r.body)), map[string]string{"Content-Type": ct})
		var q model.Presentation
		r2.json(t, &q)
		if r2.code != 201 || len(q.Slides) != 4 {
			t.Fatalf("%s import: %d %s", format, r2.code, r2.body)
		}
		st, br, en := q.Slides[0], q.Slides[2], q.Slides[3]
		if st.Type != model.Start || st.Title != "Welcome" || len(st.Agenda) != 2 || st.Agenda[1] != "Workshop" || st.Timer != 120 {
			t.Errorf("%s start %+v", format, st)
		}
		if br.Type != model.Pause || br.BreakMinutes != 20 || br.BreakSound != "library:gong" || br.Body != "Coffee in the hall" || br.Image != "icon:coffee" {
			t.Errorf("%s pause %+v", format, br)
		}
		if en.Type != model.End || en.FeedbackURL != "https://example.org/feedback" || en.Contact != "Ann, ann@example.org" || !en.ShowSummary {
			t.Errorf("%s end %+v", format, en)
		}
	}
	bad := "title: x\nslides:\n  - type: end\n    feedback_url: javascript:alert(1)\n"
	if r := c.raw("POST", "/api/v1/presentations/import", strings.NewReader(bad), map[string]string{"Content-Type": "application/yaml"}); r.code != 400 || !strings.Contains(string(r.body), "feedback_url") {
		t.Fatalf("unsafe feedback link: %d %s", r.code, r.body)
	}
}
