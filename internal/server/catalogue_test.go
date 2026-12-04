package server

import (
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/catalogue"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type catList struct {
	Items []catalogueSummary `json:"items"`
	Total int                `json:"total"`
	Can   struct {
		PublishOrg bool         `json:"publish_org"`
		Review     bool         `json:"review"`
		Units      []store.Unit `json:"units"`
		Settings   bool         `json:"settings"`
	} `json:"can"`
}

func (c *client) catalogue(query string) catList {
	c.e.t.Helper()
	r := c.do("GET", "/api/v1/catalogue"+query, nil)
	if r.code != 200 {
		c.e.t.Fatalf("catalogue: %d %s", r.code, r.body)
	}
	var l catList
	r.json(c.e.t, &l)
	return l
}

// saveItem saves slides of presentation pid to the catalogue.
func (c *client) saveItem(pid string, body map[string]any) (catalogueSummary, resp) {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+pid+"/catalogue", body)
	var it catalogueSummary
	if r.code == 201 || r.code == 200 {
		r.json(c.e.t, &it)
	}
	return it, r
}

func (c *client) catStatus(id, action string, extra ...any) resp {
	body := map[string]any{"action": action}
	for i := 0; i+1 < len(extra); i += 2 {
		body[extra[i].(string)] = extra[i+1]
	}
	return c.do("POST", "/api/v1/catalogue/"+id+"/status", body)
}

func mustCode(t *testing.T, r resp, code int, what string) {
	t.Helper()
	if r.code != code {
		t.Fatalf("%s: got %d want %d: %s", what, r.code, code, r.body)
	}
}

// insert returns the slides of catalogue items ready for presentation pid.
func (c *client) insert(pid string, items ...map[string]any) ([]model.Slide, resp) {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+pid+"/catalogue/insert", map[string]any{"items": items})
	var out struct {
		Slides []model.Slide `json:"slides"`
	}
	if r.code == 200 {
		r.json(c.e.t, &out)
	}
	return out.Slides, r
}

func TestCatalogue_LogicSaveReviewVersionsInsert(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	other := e.user("other@x.se", auth.RolePresenter)
	p := pres.createPres(quizDeck())

	it, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"qz"}, "tags": []string{"Geo", "capitals"}, "difficulty": 2, "topic": "Geography"})
	mustCode(t, r, 201, "save")
	if it.Kind != model.KindQuestion || it.Status != model.StatusDraft || it.Scope != model.ScopePersonal || it.Title != "Quiz" || !it.Mine || !it.CanManage {
		t.Fatalf("%+v", it)
	}
	// Full text search finds it by title, option and tag; others do not.
	for _, q := range []string{"?q=quiz", "?q=yes", "?tags=geo", "?q=capi", "?kind=question&slide_type=quiz&difficulty=2&topic=Geography&owner=me"} {
		if l := pres.catalogue(q); l.Total != 1 || l.Items[0].ID != it.ID {
			t.Fatalf("%s: %+v", q, l)
		}
	}
	if l := other.catalogue("?q=quiz"); l.Total != 0 {
		t.Fatalf("other sees %+v", l)
	}
	mustCode(t, other.do("GET", "/api/v1/catalogue/"+it.ID, nil), 404, "other get")
	mustCode(t, other.do("PUT", "/api/v1/catalogue/"+it.ID, map[string]any{"title": "x"}), 404, "other put")
	mustCode(t, other.do("DELETE", "/api/v1/catalogue/"+it.ID, nil), 404, "other delete")
	mustCode(t, other.catStatus(it.ID, "submit"), 404, "other submit")

	// Review: the owner submits; a presenter cannot approve.
	mustCode(t, pres.catStatus(it.ID, "submit"), 200, "submit")
	mustCode(t, pres.catStatus(it.ID, "approve"), 403, "self approve without permission")
	mustCode(t, e.admin.catStatus(it.ID, "reject"), 400, "reject without note")
	mustCode(t, e.admin.catStatus(it.ID, "approve", "version", 7), 409, "stale version")
	mustCode(t, e.admin.catStatus(it.ID, "approve"), 200, "approve")
	if n := e.auditCount("catalogue.approve"); n != 1 {
		t.Fatalf("approve audits %d", n)
	}
	mustCode(t, e.admin.catStatus(it.ID, "approve"), 404, "personal approved item is not the reviewer's")
	mustCode(t, pres.catStatus(it.ID, "withdraw"), 409, "withdraw approved")

	// Editing approved content makes a new draft version; v1 stays usable.
	slides := []model.Slide{{Type: model.Quiz, Title: "Quiz v2", Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"b"}}}
	r = pres.do("PUT", "/api/v1/catalogue/"+it.ID, map[string]any{"title": "Quiz", "tags": []string{"geo"}, "slides": slides})
	mustCode(t, r, 200, "edit")
	var detail struct {
		Item     catalogueSummary   `json:"item"`
		Doc      store.CatalogueDoc `json:"doc"`
		Versions []versionView      `json:"versions"`
		Unit     string             `json:"unit_name"`
	}
	pres.do("GET", "/api/v1/catalogue/"+it.ID, nil).json(t, &detail)
	if detail.Item.Version != 2 || detail.Item.ApprovedVersion != 1 || detail.Item.Status != model.StatusDraft || len(detail.Versions) != 2 ||
		detail.Doc.Slides[0].Title != "Quiz v2" || detail.Versions[0].ReviewedByName == "" && detail.Versions[1].ReviewedByName == "" {
		t.Fatalf("%+v", detail)
	}
	mustCode(t, pres.do("GET", "/api/v1/catalogue/"+it.ID+"/versions/1", nil), 200, "version 1")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/"+it.ID+"/versions/9", nil), 404, "version 9")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/"+it.ID+"/versions/x", nil), 404, "version x")

	// Insert into another presentation: the approved version, new id,
	// provenance recorded.
	q := pres.createPres(&model.Presentation{Title: "Target", Slides: []model.Slide{{ID: "intro", Type: model.Content, Title: "Hi"}}})
	got, r := pres.insert(q.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 200, "insert")
	if len(got) != 1 || got[0].Source == nil || got[0].Source.Item != it.ID || got[0].Source.Version != 1 || got[0].Title != "Quiz" || got[0].ID == "qz" {
		t.Fatalf("%+v", got)
	}
	_, r = other.insert(q.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 404, "insert into a presentation of someone else")
	_, r = pres.insert(q.ID, map[string]any{"id": "nope!"})
	mustCode(t, r, 404, "insert bad id")
	_, r = pres.insert(q.ID)
	mustCode(t, r, 400, "insert nothing")

	// Save the presentation with the inserted slide, approve v2: the
	// editor is told about the newer version and updates in place.
	target := pres.createPres(&model.Presentation{Title: "Target 2", Slides: got})
	var upd struct {
		Updates []slideUpdate `json:"updates"`
	}
	pres.do("GET", "/api/v1/presentations/"+target.ID+"/catalogue/updates", nil).json(t, &upd)
	if len(upd.Updates) != 0 {
		t.Fatalf("%+v", upd)
	}
	mustCode(t, pres.catStatus(it.ID, "submit"), 200, "submit v2")
	mustCode(t, e.admin.catStatus(it.ID, "approve"), 200, "approve v2")
	pres.do("GET", "/api/v1/presentations/"+target.ID+"/catalogue/updates", nil).json(t, &upd)
	if len(upd.Updates) != 1 || upd.Updates[0].ApprovedVersion != 2 || upd.Updates[0].Version != 1 || upd.Updates[0].SlideID != target.Slides[0].ID {
		t.Fatalf("%+v", upd)
	}
	got, r = pres.insert(target.ID, map[string]any{"id": it.ID, "slide_id": target.Slides[0].ID})
	mustCode(t, r, 200, "update in place")
	if got[0].ID != target.Slides[0].ID || got[0].Source.Version != 2 || got[0].Title != "Quiz v2" {
		t.Fatalf("%+v", got[0])
	}
	if e.auditCount("catalogue.insert") != 2 {
		t.Fatal("insert not audited")
	}

	// Retire and delete.
	mustCode(t, pres.catStatus(it.ID, "retire"), 200, "retire")
	_, r = pres.insert(q.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 403, "insert retired")
	mustCode(t, pres.catStatus(it.ID, "bogus"), 400, "bad action")
	mustCode(t, pres.do("DELETE", "/api/v1/catalogue/"+it.ID, nil), 204, "delete")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/"+it.ID, nil), 404, "deleted")
}

func TestCatalogue_SecurityScopes(t *testing.T) {
	o := newOrgEnv(t)
	e := o.env
	p := o.pA.createPres(quizDeck())
	body := func(scope, unit string) map[string]any {
		return map[string]any{"slide_ids": []string{"mc"}, "scope": scope, "unit_id": unit}
	}
	// A presenter publishes neither to the organisation nor to a unit.
	_, r := o.pA.saveItem(p.ID, body("org", ""))
	mustCode(t, r, 403, "presenter org")
	_, r = o.pA.saveItem(p.ID, body("unit", o.units["schoolA"]))
	mustCode(t, r, 403, "presenter unit")
	_, r = o.pA.saveItem(p.ID, body("galaxy", ""))
	mustCode(t, r, 400, "bad scope")
	_, r = o.pA.saveItem(p.ID, body("unit", "nope"))
	mustCode(t, r, 400, "unknown unit")
	// Publishing someone else's slides to a unit needs share access to
	// them, even for a unit admin; a personal copy needs read access.
	if r := o.pA.do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": "sa@example.com", "role": "viewer"}); r.code != 200 && r.code != 201 {
		t.Fatalf("share: %d %s", r.code, r.body)
	}
	_, r = o.sa.saveItem(p.ID, body("unit", o.units["schoolA"]))
	mustCode(t, r, 403, "unit admin publishes a deck shared read-only")
	_, r = o.sa.saveItem(p.ID, body("personal", ""))
	mustCode(t, r, 201, "personal copy of a shared deck")
	if e.auditCount("access.denied") < 2 {
		t.Fatal("denials not audited")
	}
	// A unit admin publishes to the units it administers only.
	sp := o.sa.createPres(quizDeck())
	_, r = o.sa.saveItem(sp.ID, body("unit", o.units["schoolB"]))
	mustCode(t, r, 403, "unit admin other unit")
	_, r = o.sa.saveItem(sp.ID, body("org", ""))
	mustCode(t, r, 403, "unit admin org")
	unitItem, r := o.sa.saveItem(sp.ID, body("unit", o.units["schoolA"]))
	mustCode(t, r, 201, "unit admin own unit")
	if l := o.sa.catalogue(""); len(l.Can.Units) != 2 || l.Can.PublishOrg {
		t.Fatalf("%+v", l.Can)
	}

	// Drafts stay with those who manage them.
	mustCode(t, o.pA.do("GET", "/api/v1/catalogue/"+unitItem.ID, nil), 404, "draft unit item")
	// The unit admin reviews items of its units.
	mustCode(t, o.sa.catStatus(unitItem.ID, "submit"), 200, "submit")
	mustCode(t, o.pA.catStatus(unitItem.ID, "approve"), 404, "presenter approve unseen")
	mustCode(t, o.sa.catStatus(unitItem.ID, "approve"), 200, "unit admin approves")
	// Approved: members of the unit (and below) use it; others do not see it.
	if l := o.pA.catalogue("?kind=question"); l.Total != 1 {
		t.Fatalf("unit member %+v", l)
	}
	if l := o.pB.catalogue("?kind=question"); l.Total != 0 {
		t.Fatalf("other unit member %+v", l)
	}
	// Analysts do not author presentations and have no catalogue.
	mustCode(t, o.aC.do("GET", "/api/v1/catalogue", nil), 403, "analyst")
	mustCode(t, o.pB.do("GET", "/api/v1/catalogue/"+unitItem.ID, nil), 404, "other school")
	mustCode(t, o.pN.do("GET", "/api/v1/catalogue/"+unitItem.ID, nil), 404, "no unit")
	// Seeing is not managing.
	mustCode(t, o.pA.do("PUT", "/api/v1/catalogue/"+unitItem.ID, map[string]any{"title": "x"}), 403, "member edits")
	mustCode(t, o.pA.do("DELETE", "/api/v1/catalogue/"+unitItem.ID, nil), 403, "member deletes")
	mustCode(t, o.pA.catStatus(unitItem.ID, "retire"), 403, "member retires")
	// The manager of a unit item cannot move it out of its units.
	mustCode(t, o.sa.do("PUT", "/api/v1/catalogue/"+unitItem.ID, map[string]any{"title": "x", "scope": "org"}), 403, "move to org")
	mustCode(t, o.sa.do("PUT", "/api/v1/catalogue/"+unitItem.ID, map[string]any{"title": "x", "scope": "unit", "unit_id": o.units["schoolB"]}), 403, "move to other unit")

	// An org item: admins publish, everyone signed in uses it once approved.
	ap := e.admin.createPres(quizDeck())
	orgItem, r := e.admin.saveItem(ap.ID, map[string]any{"slide_ids": []string{"qz", "wc"}, "kind": "quiz"})
	mustCode(t, r, 400, "quiz set with a word cloud")
	orgItem, r = e.admin.saveItem(ap.ID, map[string]any{"slide_ids": []string{"qz"}, "kind": "quiz", "scope": "org", "submit": true})
	mustCode(t, r, 201, "admin org")
	if orgItem.Status != model.StatusReview {
		t.Fatalf("%+v", orgItem)
	}
	mustCode(t, o.pB.do("GET", "/api/v1/catalogue/"+orgItem.ID, nil), 404, "org item in review")
	mustCode(t, e.admin.catStatus(orgItem.ID, "approve"), 200, "approve own")
	var a []store.AuditEvent
	a, _ = e.st.ListAudit(context.Background(), store.AuditFilter{Limit: 50})
	own := false
	for _, x := range a {
		if x.Action == "catalogue.approve" && x.TargetID == orgItem.ID && strings.Contains(x.Detail, `"own":true`) {
			own = true
		}
	}
	if !own {
		t.Fatal("self approval not marked in the audit log")
	}
	mustCode(t, o.pB.do("GET", "/api/v1/catalogue/"+orgItem.ID, nil), 200, "org item approved")
	mustCode(t, o.pB.do("DELETE", "/api/v1/catalogue/"+orgItem.ID, nil), 403, "presenter deletes org item")
	// Only the approved version is readable by consumers.
	mustCode(t, e.admin.do("PUT", "/api/v1/catalogue/"+orgItem.ID, map[string]any{"title": "Draft", "kind": "quiz", "scope": "org",
		"slides": []model.Slide{{Type: model.Quiz, Title: "Secret draft", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"a"}}}}), 200, "edit org")
	mustCode(t, o.pB.do("GET", "/api/v1/catalogue/"+orgItem.ID+"/versions/2", nil), 404, "draft version")
	var d struct {
		Doc      store.CatalogueDoc `json:"doc"`
		Versions []versionView      `json:"versions"`
	}
	o.pB.do("GET", "/api/v1/catalogue/"+orgItem.ID, nil).json(t, &d)
	if d.Doc.Slides[0].Title == "Secret draft" || len(d.Versions) != 0 {
		t.Fatalf("%+v", d)
	}
	// Reviewers can be granted the permission through configuration.
	if !auth.NewPolicy(nil).Can(auth.RoleAdmin, auth.PermCatalogueReview) || auth.NewPolicy(nil).Can(auth.RolePresenter, auth.PermCatalogueReview) {
		t.Fatal("default review permission")
	}
}

func TestCatalogue_SecurityApprovedOnlySetting(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	p := pres.createPres(quizDeck())
	it, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"mc"}})
	mustCode(t, r, 201, "save")
	// Drafts are usable by their owner by default.
	_, r = pres.insert(p.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 200, "insert own draft")

	mustCode(t, pres.do("PUT", "/api/v1/admin/catalogue/settings", map[string]any{"approved_only": true}), 403, "presenter settings")
	mustCode(t, pres.do("GET", "/api/v1/admin/catalogue/settings", nil), 403, "presenter reads settings")
	mustCode(t, e.admin.do("PUT", "/api/v1/admin/catalogue/settings", map[string]any{"approved_only": true}), 200, "admin settings")
	if e.auditCount("catalogue.settings") != 1 {
		t.Fatal("settings not audited")
	}
	var s struct {
		ApprovedOnly bool `json:"approved_only"`
	}
	e.admin.do("GET", "/api/v1/admin/catalogue/settings", nil).json(t, &s)
	if !s.ApprovedOnly {
		t.Fatal("setting not stored")
	}
	_, r = pres.insert(p.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 403, "insert draft when approved only")
	if r.errCode() != "not_approved" {
		t.Fatal(r.errCode())
	}
	if l := pres.catalogue("?usable=1"); l.Total != 0 {
		t.Fatalf("%+v", l)
	}
	mustCode(t, pres.catStatus(it.ID, "submit"), 200, "submit")
	mustCode(t, e.admin.catStatus(it.ID, "approve"), 200, "approve")
	_, r = pres.insert(p.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 200, "insert approved")
	mustCode(t, e.admin.do("PUT", "/api/v1/admin/catalogue/settings", "{"), 400, "bad json")
}

func TestCatalogue_LogicStatsAndElapsed(t *testing.T) {
	e := newEnv(t)
	src := e.admin.createPres(quizDeck())
	it, r := e.admin.saveItem(src.ID, map[string]any{"slide_ids": []string{"qz"}})
	mustCode(t, r, 201, "save")
	p := e.admin.createPres(&model.Presentation{Title: "Run", Slides: []model.Slide{{ID: "intro", Type: model.Content, Title: "Hi"}}})
	slides, r := e.admin.insert(p.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 200, "insert")
	// The editor puts the slides into the document and saves it.
	doc := *p
	doc.Slides = slides
	r = e.admin.do("PUT", "/api/v1/presentations/"+p.ID, doc)
	mustCode(t, r, 200, "save")
	r.json(t, p)
	e.admin.control(p.ID, live.Control{Action: "start"})
	sid := p.Slides[0].ID
	for i := 0; i < 6; i++ {
		c := "a"
		if i == 0 {
			c = "b"
		}
		mustCode(t, e.join(p.Code).respond(sid, model.Answer{Choices: []string{c}, Elapsed: 99_000_000}), 200, "respond")
	}
	var out struct {
		Stats  catalogue.Stats `json:"stats"`
		Slides []string        `json:"slides"`
	}
	mustCode(t, e.admin.do("GET", "/api/v1/catalogue/"+it.ID+"/stats", nil), 200, "stats")
	e.admin.do("GET", "/api/v1/catalogue/"+it.ID+"/stats", nil).json(t, &out)
	st := out.Stats
	if st.Uses != 1 || st.Responses != 6 || st.CorrectShare == nil || *st.CorrectShare < 83 || *st.CorrectShare > 84 || len(st.Options) != 2 ||
		st.Options[0].Count != 5 || st.AvgTimeMS == nil || !has(st.Flags, catalogue.FlagSmallSample) || len(out.Slides) != 1 {
		t.Fatalf("%+v", out)
	}
	// The time to answer is measured by the server, not taken from the
	// client.
	if *st.AvgTimeMS >= 99_000_000 {
		t.Fatalf("client elapsed time used: %d", *st.AvgTimeMS)
	}
	// Other slides of the item: nothing to report.
	e.admin.do("GET", "/api/v1/catalogue/"+it.ID+"/stats?index=3", nil).json(t, &out)
	if out.Stats.Responses != 0 {
		t.Fatalf("%+v", out.Stats)
	}
	// Deleting the presentation erases the usage.
	mustCode(t, e.admin.do("DELETE", "/api/v1/presentations/"+p.ID, nil), 204, "delete")
	e.admin.do("GET", "/api/v1/catalogue/"+it.ID+"/stats", nil).json(t, &out)
	if out.Stats.Responses != 0 {
		t.Fatalf("%+v", out.Stats)
	}
}

func TestCatalogue_LogicDraw(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	src := e.admin.createPres(quizDeck())
	for _, id := range []string{"mc", "qz", "wc"} {
		it, r := e.admin.saveItem(src.ID, map[string]any{"slide_ids": []string{id}, "scope": "org", "tags": []string{"geo"}, "submit": true})
		mustCode(t, r, 201, "save")
		mustCode(t, e.admin.catStatus(it.ID, "approve"), 200, "approve")
	}
	// A personal draft of the presenter is not drawn for others.
	d := &model.Presentation{Title: "Draw", Settings: model.Settings{Draw: &model.Draw{Enabled: true, Tags: []string{"geo"}, Count: 2}},
		Slides: []model.Slide{{ID: "intro", Type: model.Content, Title: "Hi"}}}
	p := pres.createPres(d)
	var out struct {
		Draw         store.CatalogueDraw `json:"draw"`
		Presentation model.Presentation  `json:"presentation"`
	}
	r := pres.do("POST", "/api/v1/presentations/"+p.ID+"/draw", nil)
	mustCode(t, r, 200, "draw")
	r.json(t, &out)
	if len(out.Draw.Items) != 2 || len(out.Presentation.Slides) != 3 || out.Presentation.Slides[1].Source == nil || !out.Presentation.Slides[1].Source.Draw {
		t.Fatalf("%+v", out)
	}
	// Starting a session draws again and records the draw with it.
	mustCode(t, pres.control(p.ID, live.Control{Action: "start"}), 200, "start")
	var list struct {
		Draws []store.CatalogueDraw `json:"draws"`
	}
	pres.do("GET", "/api/v1/presentations/"+p.ID+"/draws", nil).json(t, &list)
	if len(list.Draws) != 2 || list.Draws[0].RunID == "" && list.Draws[1].RunID == "" {
		t.Fatalf("%+v", list)
	}
	if e.auditCount("catalogue.draw") != 2 {
		t.Fatal("draws not audited")
	}
	// Quiz only: one candidate.
	only := &model.Presentation{Title: "Quiz only", Settings: model.Settings{Draw: &model.Draw{Enabled: true, Tags: []string{"geo"}, QuizOnly: true, Count: 5}}}
	q := pres.createPres(only)
	pres.do("POST", "/api/v1/presentations/"+q.ID+"/draw", nil).json(t, &out)
	if len(out.Draw.Items) != 1 {
		t.Fatalf("%+v", out.Draw)
	}
	// Nothing matches, draw switched off, someone else's presentation.
	none := pres.createPres(&model.Presentation{Title: "None", Settings: model.Settings{Draw: &model.Draw{Enabled: true, Tags: []string{"nothing"}}}})
	mustCode(t, pres.do("POST", "/api/v1/presentations/"+none.ID+"/draw", nil), 400, "no match")
	mustCode(t, pres.control(none.ID, live.Control{Action: "start"}), 200, "start despite failed draw")
	off := pres.createPres(&model.Presentation{Title: "Off"})
	mustCode(t, pres.do("POST", "/api/v1/presentations/"+off.ID+"/draw", nil), 400, "draw off")
	other := e.user("other@x.se", auth.RolePresenter)
	mustCode(t, other.do("POST", "/api/v1/presentations/"+p.ID+"/draw", nil), 404, "other draws")
	mustCode(t, other.do("GET", "/api/v1/presentations/"+p.ID+"/draws", nil), 404, "other lists")

	// A quiz set as the source draws from its questions.
	set, r := e.admin.saveItem(src.ID, map[string]any{"slide_ids": []string{"qz"}, "kind": "quiz", "scope": "org", "submit": true})
	mustCode(t, r, 201, "set")
	mustCode(t, e.admin.catStatus(set.ID, "approve"), 200, "approve set")
	fromSet := pres.createPres(&model.Presentation{Title: "Set", Settings: model.Settings{Draw: &model.Draw{Enabled: true, Source: set.ID, Count: 3}}})
	pres.do("POST", "/api/v1/presentations/"+fromSet.ID+"/draw", nil).json(t, &out)
	if len(out.Draw.Items) != 1 || out.Draw.Items[0].ItemID != set.ID {
		t.Fatalf("%+v", out.Draw)
	}
	gone := pres.createPres(&model.Presentation{Title: "Gone", Settings: model.Settings{Draw: &model.Draw{Enabled: true, Source: model.NewID()}}})
	mustCode(t, pres.do("POST", "/api/v1/presentations/"+gone.ID+"/draw", nil), 400, "unknown source")
}

func TestCatalogue_LogicImportExport(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	p := pres.createPres(quizDeck())
	it, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"qz"}, "tags": []string{"geo"}, "difficulty": 3})
	mustCode(t, r, 201, "save")
	r = pres.do("GET", "/api/v1/catalogue/export?ids="+it.ID, nil)
	mustCode(t, r, 200, "export yaml")
	if !strings.Contains(string(r.body), "plenum-catalogue") || !strings.Contains(r.header.Get("Content-Disposition"), ".yaml") {
		t.Fatalf("%s", r.body)
	}
	yaml := r.body
	r = pres.do("GET", "/api/v1/catalogue/export?format=json&ids="+it.ID, nil)
	mustCode(t, r, 200, "export json")
	other := e.user("other@x.se", auth.RolePresenter)
	mustCode(t, other.do("GET", "/api/v1/catalogue/export?ids="+it.ID, nil), 404, "export unseen")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/export", nil), 400, "export nothing")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/export?ids=a!", nil), 404, "export bad id")

	var rep importReport
	r = other.raw("POST", "/api/v1/catalogue/import", strings.NewReader(string(yaml)), map[string]string{"Content-Type": "application/yaml"})
	mustCode(t, r, 200, "import")
	r.json(t, &rep)
	if len(rep.Created) != 1 || rep.Created[0].Difficulty != 3 || rep.Created[0].OwnerID == it.OwnerID || rep.Created[0].Status != model.StatusDraft {
		t.Fatalf("%+v", rep)
	}
	// Importing to the organisation needs the permission.
	r = other.raw("POST", "/api/v1/catalogue/import?scope=org", strings.NewReader(string(yaml)), map[string]string{"Content-Type": "application/yaml"})
	mustCode(t, r, 403, "import to org")
	mustCode(t, other.raw("POST", "/api/v1/catalogue/import", strings.NewReader("{"), nil), 400, "import garbage")

	csv := "type,title,options,correct,explanation,tags,difficulty,topic,objective\n" +
		"quiz,Huvudstad i Norge?,Oslo | Bergen,Oslo,Sedan 1814,geo; norden,lätt,Geografi,Känna huvudstäder\n" +
		"content,Rubrik,,,,,,,\n" +
		"quiz,Trasig,,,,,9,,\n"
	r = other.raw("POST", "/api/v1/catalogue/import?format=csv&language=sv", strings.NewReader(csv), map[string]string{"Content-Type": "text/csv"})
	mustCode(t, r, 200, "csv")
	rep = importReport{}
	r.json(t, &rep)
	if len(rep.Created) < 2 {
		t.Fatalf("%s", r.body)
	}
	q := rep.Created[0]
	if q.Kind != model.KindQuestion || q.Difficulty != 1 || q.Topic != "Geografi" || q.Objective != "Känna huvudstäder" || len(q.Tags) != 2 || q.Language != "sv" {
		t.Fatalf("%+v", q)
	}
	if rep.Created[1].Kind != model.KindSlide {
		t.Fatalf("%+v", rep.Created[1])
	}
	var d struct {
		Doc store.CatalogueDoc `json:"doc"`
	}
	other.do("GET", "/api/v1/catalogue/"+q.ID, nil).json(t, &d)
	if d.Doc.Slides[0].Explanation != "Sedan 1814" {
		t.Fatalf("%+v", d.Doc)
	}
	mustCode(t, other.raw("POST", "/api/v1/catalogue/import?format=csv", strings.NewReader("a,b\n1,2\n"), nil), 422, "csv without title")
	if e.auditCount("catalogue.import") != 2 || e.auditCount("catalogue.export") != 2 {
		t.Fatal("import/export not audited")
	}
}

func TestCatalogue_LogicTemplatesAreItems(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	p := e.admin.createPres(quizDeck())
	mustCode(t, e.admin.publish(p.ID, map[string]any{"title": "Retro", "category": "retrospective"}), 201, "publish")
	l := pres.catalogue("?kind=template")
	if l.Total != 1 || l.Items[0].Status != model.StatusApproved || l.Items[0].Scope != model.ScopeOrg || !l.Items[0].CanUse || l.Items[0].CanManage {
		t.Fatalf("%+v", l)
	}
	if g := pres.gallery(""); len(g.Templates) != 1 || g.Templates[0].ID != l.Items[0].ID {
		t.Fatalf("%+v", g)
	}
	r := pres.do("POST", "/api/v1/catalogue/"+l.Items[0].ID+"/use", nil)
	mustCode(t, r, 201, "use")
	var np model.Presentation
	r.json(t, &np)
	if len(np.Slides) != 5 || np.Slides[0].Source == nil || np.Slides[0].Source.Item != l.Items[0].ID {
		t.Fatalf("%+v", np.Slides)
	}
	// A question cannot be used as a template.
	it, _ := e.admin.saveItem(p.ID, map[string]any{"slide_ids": []string{"mc"}})
	mustCode(t, e.admin.do("POST", "/api/v1/catalogue/"+it.ID+"/use", nil), 409, "question as template")
	// Save a whole presentation as a template draft in the catalogue.
	tpl, r := pres.saveItem(pres.createPres(quizDeck()).ID, map[string]any{"kind": "template", "title": "Mine"})
	mustCode(t, r, 201, "save template")
	if tpl.Category != "other" || tpl.Status != model.StatusDraft {
		t.Fatalf("%+v", tpl)
	}
}

func TestCatalogue_UnexpectedInput(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	p := pres.createPres(quizDeck())
	for _, tc := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"slide_ids": []string{"mc", "wc"}}, 400},               // question with two slides
		{map[string]any{"slide_ids": []string{"lb"}, "kind": "question"}, 400}, // not interactive
		{map[string]any{"slide_ids": []string{"nope"}}, 400},                   // unknown slide
		{map[string]any{"slide_ids": []string{}}, 400},                         // nothing
		{map[string]any{"slide_ids": []string{"mc"}, "kind": "poster"}, 400},   // bad kind
		{map[string]any{"slide_ids": []string{"mc"}, "difficulty": 9}, 400},    // bad difficulty
		{map[string]any{"slide_ids": []string{"mc"}, "language": "xx"}, 400},   // bad language
		{map[string]any{"slide_ids": []string{"mc"}, "kind": "template", "category": "nope"}, 400},
		{map[string]any{"slide_ids": []string{"mc"}, "tags": []string{strings.Repeat("t", 300)}}, 400},
		{map[string]any{"slide_ids": []string{"mc"}, "item_id": "x!"}, 404},
		{map[string]any{"slide_ids": []string{"mc"}, "item_id": model.NewID()}, 404},
	} {
		_, r := pres.saveItem(p.ID, tc.body)
		if r.code != tc.code {
			t.Errorf("%v: %d %s", tc.body, r.code, r.body)
		}
	}
	mustCode(t, pres.do("POST", "/api/v1/presentations/"+p.ID+"/catalogue", "{"), 400, "bad json")
	mustCode(t, pres.do("POST", "/api/v1/presentations/"+p.ID+"/catalogue", `{"slide_ids":["mc"],"x":1}`), 400, "unknown field")
	mustCode(t, pres.do("GET", "/api/v1/catalogue?owner=x!", nil), 400, "bad owner")
	mustCode(t, pres.do("GET", "/api/v1/catalogue?tags="+strings.Repeat("x", 300), nil), 400, "bad tags")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/x!", nil), 404, "bad id")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/"+model.NewID(), nil), 404, "unknown")
	mustCode(t, pres.do("GET", "/api/v1/catalogue/"+model.NewID()+"/stats", nil), 404, "stats unknown")
	// Weird search input is harmless.
	for _, q := range []string{"?q=%27%3B+DROP+TABLE+catalogue_items%3B--", "?q=" + strings.Repeat("å", 500), "?limit=-1&offset=-5", "?limit=100000",
		"?sort=evil", "?difficulty=x", "?status=draft&scope=unit&unit=x", "?featured=1", "?owner=" + model.NewID()} {
		pres.catalogue(q)
	}
	// Saving a new version of an item of someone else.
	it, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"mc"}})
	mustCode(t, r, 201, "save")
	other := e.user("other@x.se", auth.RolePresenter)
	op := other.createPres(quizDeck())
	_, r = other.saveItem(op.ID, map[string]any{"slide_ids": []string{"mc"}, "item_id": it.ID})
	mustCode(t, r, 404, "new version of unseen item")
	v2, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"wc"}, "item_id": it.ID, "submit": true})
	mustCode(t, r, 200, "new version")
	if v2.Status != model.StatusReview {
		t.Fatalf("%+v", v2)
	}
	_, r = pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"lb"}, "item_id": it.ID})
	mustCode(t, r, 400, "new version not a question")
	mustCode(t, pres.do("PUT", "/api/v1/catalogue/"+it.ID, map[string]any{"title": ""}), 400, "empty title")
	mustCode(t, pres.do("PUT", "/api/v1/catalogue/"+it.ID, map[string]any{"title": "x", "slides": []model.Slide{}}), 400, "no slides")
	mustCode(t, pres.catStatus(it.ID, "withdraw"), 200, "withdraw")
	mustCode(t, pres.catStatus(it.ID, "withdraw"), 409, "withdraw twice")
	mustCode(t, pres.do("POST", "/api/v1/catalogue/"+it.ID+"/status", "{"), 400, "bad status json")
	// Insert limits.
	many := make([]map[string]any, MaxInsertItems+1)
	for i := range many {
		many[i] = map[string]any{"id": it.ID}
	}
	_, r = pres.insert(p.ID, many...)
	mustCode(t, r, 400, "too many")
	_, r = pres.insert(p.ID, map[string]any{"id": model.NewID()})
	mustCode(t, r, 404, "unknown item")
	idx := 5
	_, r = pres.insert(p.ID, map[string]any{"id": it.ID, "index": idx})
	mustCode(t, r, 400, "index out of range")
	// Participants and anonymous callers have no access.
	anon := e.client()
	mustCode(t, anon.do("GET", "/api/v1/catalogue", nil), 401, "anonymous")
	viewer := e.user("viewer@x.se", auth.RoleAnalyst)
	mustCode(t, viewer.do("GET", "/api/v1/catalogue", nil), 403, "viewer")
	// CSRF: a state change without the token is refused.
	pres.csrf = ""
	mustCode(t, pres.catStatus(it.ID, "submit"), 403, "csrf")
}

// TestCatalogue_FaultsStorage checks that storage failures surface as 500
// without leaking details.
func TestCatalogue_FaultsStorage(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(&model.Presentation{Title: "Faults", Settings: model.Settings{Draw: &model.Draw{Enabled: true, Tags: []string{"geo"}}},
		Slides: quizDeck().Slides})
	it, r := e.admin.saveItem(p.ID, map[string]any{"slide_ids": []string{"qz"}, "tags": []string{"geo"}, "scope": "org", "submit": true})
	mustCode(t, r, 201, "save")
	mustCode(t, e.admin.catStatus(it.ID, "approve"), 200, "approve")
	slides, _ := e.admin.insert(p.ID, map[string]any{"id": it.ID})
	var cur model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Slides = append(cur.Slides, slides...)
	mustCode(t, e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur), 200, "save pres")

	bodies := map[string]any{
		"/draw": nil, "/settings": map[string]any{"approved_only": true}, "/insert": map[string]any{"items": []map[string]any{{"id": it.ID}}},
		"/status": map[string]any{"action": "retire"}, "/catalogue": map[string]any{"slide_ids": []string{"mc"}}, it.ID: map[string]any{"title": "x"},
	}
	check := func(stage string, cases ...[2]string) {
		t.Helper()
		for _, tc := range cases {
			var body any
			for suffix, b := range bodies {
				if tc[0] != "GET" && strings.HasSuffix(tc[1], suffix) {
					body = b
				}
			}
			if r := e.admin.do(tc[0], tc[1], body); r.code != 500 || strings.Contains(string(r.body), "no such table") {
				t.Errorf("%s: %s %s: %d %s", stage, tc[0], tc[1], r.code, r.body)
			}
		}
	}
	e.sqlExec("DROP TABLE catalogue_draws", "DROP TABLE app_settings")
	check("draws",
		[2]string{"POST", "/api/v1/presentations/" + p.ID + "/draw"},
		[2]string{"GET", "/api/v1/presentations/" + p.ID + "/draws"})
	// The approved-only switch is an admin setting (config_overlay).
	e.sqlExec("DROP TABLE config_overlay")
	check("settings", [2]string{"PUT", "/api/v1/admin/catalogue/settings"})
	// The presenter still starts the session when the draw fails.
	mustCode(t, e.admin.control(p.ID, live.Control{Action: "start"}), 200, "start")
	e.sqlExec("DROP TABLE catalogue_usage")
	check("usage",
		[2]string{"POST", "/api/v1/presentations/" + p.ID + "/catalogue/insert"},
		[2]string{"GET", "/api/v1/catalogue/" + it.ID + "/stats"})
	e.sqlExec("DROP TABLE catalogue_versions")
	check("versions",
		[2]string{"GET", "/api/v1/catalogue/" + it.ID},
		[2]string{"GET", "/api/v1/catalogue/" + it.ID + "/versions/1"},
		[2]string{"GET", "/api/v1/catalogue/export?ids=" + it.ID},
		[2]string{"PUT", "/api/v1/catalogue/" + it.ID},
		[2]string{"POST", "/api/v1/presentations/" + p.ID + "/catalogue"})
	e.sqlExec("DROP TABLE catalogue_terms", "DROP TABLE catalogue_items")
	check("items",
		[2]string{"GET", "/api/v1/catalogue"},
		[2]string{"GET", "/api/v1/catalogue/" + it.ID},
		[2]string{"GET", "/api/v1/presentations/" + p.ID + "/catalogue/updates"},
		[2]string{"POST", "/api/v1/catalogue/" + it.ID + "/status"},
		[2]string{"DELETE", "/api/v1/catalogue/" + it.ID})
}
