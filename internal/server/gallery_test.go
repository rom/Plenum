package server

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type galleryList struct {
	Templates  []gallerySummary `json:"templates"`
	CanPublish bool             `json:"can_publish"`
	CanManage  bool             `json:"can_manage"`
}

func (c *client) gallery(query string) galleryList {
	c.e.t.Helper()
	r := c.do("GET", "/api/v1/gallery"+query, nil)
	if r.code != 200 {
		c.e.t.Fatalf("gallery: %d %s", r.code, r.body)
	}
	var g galleryList
	r.json(c.e.t, &g)
	return g
}

func (c *client) publish(id string, body map[string]any) resp {
	return c.do("POST", "/api/v1/presentations/"+id+"/publish", body)
}

func (e *env) auditCount(action string) int {
	e.t.Helper()
	list, err := e.st.ListAudit(context.Background(), store.AuditFilter{Limit: 500})
	if err != nil {
		e.t.Fatal(err)
	}
	n := 0
	for _, a := range list {
		if a.Action == action {
			n++
		}
	}
	return n
}

func TestGallery_LogicPublishListUse(t *testing.T) {
	e := newEnv(t)
	presenter := e.user("pres@x.se", auth.RolePresenter)
	p := e.admin.createPres(quizDeck())
	// Run a session so the source has participants, answers and Q&A.
	e.admin.control(p.ID, live.Control{Action: "start"})
	part := e.join(p.Code)
	if r := part.respond("mc", model.Answer{Choices: []string{"b"}}); r.code != 200 {
		t.Fatalf("respond %d", r.code)
	}
	part.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"body": "A question?"})
	e.lm.Flush()

	r := e.admin.publish(p.ID, map[string]any{"title": "Team quiz", "description": "Warm-up\nfor teams", "category": "quiz", "language": "sv"})
	if r.code != 201 {
		t.Fatalf("publish %d %s", r.code, r.body)
	}
	var tpl gallerySummary
	r.json(t, &tpl)
	if tpl.Title != "Team quiz" || tpl.Slides != 5 || tpl.Language != "sv" || !tpl.Mine || tpl.FirstSlide != "Pick" || len(tpl.Types) != 5 {
		t.Fatalf("%+v", tpl)
	}
	if tpl.Tags == nil || tpl.Facets.Slides != 5 || !tpl.Facets.Scored || tpl.Facets.Anonymous || tpl.Facets.Minutes < 1 {
		t.Fatalf("facets %+v tags %v", tpl.Facets, tpl.Tags)
	}
	if e.auditCount("template.publish") != 1 {
		t.Fatal("publish not audited")
	}
	// Presenters see it, filter by category, language and text.
	g := presenter.gallery("")
	if len(g.Templates) != 1 || g.Templates[0].Mine || g.CanPublish || g.CanManage {
		t.Fatalf("%+v", g)
	}
	for q, want := range map[string]int{"?category=quiz": 1, "?category=survey": 0, "?language=sv": 1, "?language=fi": 0,
		"?q=warm": 1, "?q=TEAM+quiz": 1, "?q=nothing": 0, "?q=" + strings.Repeat("x", 300): 0} {
		if n := len(presenter.gallery(q).Templates); n != want {
			t.Errorf("%s: %d want %d", q, n, want)
		}
	}
	// Using it copies the slides but none of the participant data.
	r = presenter.do("POST", "/api/v1/gallery/"+tpl.ID+"/use", map[string]any{"title": "My copy"})
	if r.code != 201 {
		t.Fatalf("use %d %s", r.code, r.body)
	}
	var cp model.Presentation
	r.json(t, &cp)
	if cp.Title != "My copy" || len(cp.Slides) != 5 || cp.ID == p.ID || cp.Code == p.Code || cp.Revision != 1 || cp.Collab != nil {
		t.Fatalf("%+v", cp)
	}
	res, err := e.st.LoadResults(context.Background(), cp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Participants) != 0 || len(res.Responses) != 0 || len(res.Questions) != 0 {
		t.Fatalf("copy has participant data: %+v", res)
	}
	if e.auditCount("template.use") != 1 {
		t.Fatal("use not audited")
	}
	// Edits of the source do not change the published snapshot.
	src, _ := e.st.GetPresentation(context.Background(), p.ID)
	src.Slides = src.Slides[:1]
	e.st.UpdatePresentation(context.Background(), src, 0)
	if g := presenter.gallery(""); g.Templates[0].Slides != 5 {
		t.Fatal("snapshot changed with the source")
	}
	// Using without a title keeps the template's.
	r = presenter.do("POST", "/api/v1/gallery/"+tpl.ID+"/use", map[string]any{})
	r.json(t, &cp)
	if r.code != 201 || cp.Title != "Team quiz" {
		t.Fatalf("%d %q", r.code, cp.Title)
	}
}

func TestGallery_SecurityPermissions(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	analyst := e.user("ana@x.se", auth.RoleAnalyst)
	p := owner.createPres(collabDeck())
	body := map[string]any{"category": "meeting"}
	// Presenters cannot publish by default (403), even their own.
	if r := owner.publish(p.ID, body); r.code != 403 {
		t.Fatalf("presenter publish: %d", r.code)
	}
	// Admins can publish anything they may share; unknown ids are 404.
	if r := e.admin.publish("nope0000nope0000", body); r.code != 404 {
		t.Fatalf("unknown: %d", r.code)
	}
	r := e.admin.publish(p.ID, body)
	if r.code != 201 {
		t.Fatalf("admin publish: %d %s", r.code, r.body)
	}
	var tpl gallerySummary
	r.json(t, &tpl)
	if tpl.Title != "Shared deck" || tpl.Language != "en" {
		t.Fatalf("defaults: %+v", tpl)
	}
	// Analysts cannot list or use (no presentation.create).
	if r := analyst.do("GET", "/api/v1/gallery", nil); r.code != 403 {
		t.Fatalf("analyst list: %d", r.code)
	}
	if r := analyst.do("POST", "/api/v1/gallery/"+tpl.ID+"/use", map[string]any{}); r.code != 403 {
		t.Fatalf("analyst use: %d", r.code)
	}
	// Only managers feature; non-publishers cannot unpublish (404).
	if r := owner.do("PUT", "/api/v1/gallery/"+tpl.ID, map[string]any{"featured": true}); r.code != 403 {
		t.Fatalf("presenter feature: %d", r.code)
	}
	if r := owner.do("DELETE", "/api/v1/gallery/"+tpl.ID, nil); r.code != 404 {
		t.Fatalf("presenter unpublish: %d", r.code)
	}
	if r := owner.do("POST", "/api/v1/gallery/nope0000nope0000/use", map[string]any{}); r.code != 404 {
		t.Fatalf("unknown template: %d", r.code)
	}
	if r := owner.do("POST", "/api/v1/gallery/bad!/use", map[string]any{}); r.code != 404 {
		t.Fatalf("bad template id: %d", r.code)
	}
	// CSRF on publish.
	c := e.client()
	c.do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword})
	if r := c.publish(p.ID, body); r.code != 403 || r.errCode() != "csrf" {
		t.Fatalf("csrf: %d", r.code)
	}
	if e.auditCount("access.denied") == 0 {
		t.Fatal("denied publish not audited")
	}
}

func TestGallery_SecurityConfiguredPublishers(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.RBAC.Grants = map[string][]string{"presenter": {"template.publish"}} })
	owner := e.user("owner@x.se", auth.RolePresenter)
	editor := e.user("editor@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	p := owner.createPres(collabDeck())
	e.grant(p.ID, "editor@x.se", auth.ShareEditor)
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	var me meResponse
	owner.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	found := false
	for _, x := range me.Permissions {
		found = found || x == auth.PermTemplatePublish
	}
	if !found {
		t.Fatalf("granted permission missing from /me: %v", me.Permissions)
	}
	body := map[string]any{"category": "workshop", "description": "x"}
	// Publishing needs the right to share the presentation too.
	if r := editor.publish(p.ID, body); r.code != 404 {
		t.Fatalf("editor publish: %d", r.code)
	}
	if r := viewer.publish(p.ID, body); r.code != 404 {
		t.Fatalf("viewer publish: %d", r.code)
	}
	r := owner.publish(p.ID, body)
	if r.code != 201 {
		t.Fatalf("owner publish: %d %s", r.code, r.body)
	}
	var tpl gallerySummary
	r.json(t, &tpl)
	if g := owner.gallery(""); !g.CanPublish || g.CanManage {
		t.Fatalf("%+v", g)
	}
	// Somebody else's template cannot be removed by another publisher.
	other := e.user("other@x.se", auth.RolePresenter)
	if r := other.do("DELETE", "/api/v1/gallery/"+tpl.ID, nil); r.code != 404 {
		t.Fatalf("other publisher unpublish: %d", r.code)
	}
	// The publisher can.
	if r := owner.do("DELETE", "/api/v1/gallery/"+tpl.ID, nil); r.code != 204 {
		t.Fatalf("own unpublish: %d", r.code)
	}
	if e.auditCount("template.unpublish") != 1 {
		t.Fatal("unpublish not audited")
	}
}

func TestGallery_LogicFeatureAndUnpublish(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(collabDeck())
	var a, b gallerySummary
	e.admin.publish(p.ID, map[string]any{"title": "A", "category": "survey"}).json(t, &a)
	e.admin.publish(p.ID, map[string]any{"title": "B", "category": "survey"}).json(t, &b)
	if g := e.admin.gallery(""); g.Templates[0].Title != "B" || !g.CanManage {
		t.Fatalf("newest first: %+v", g.Templates)
	}
	r := e.admin.do("PUT", "/api/v1/gallery/"+a.ID, map[string]any{"featured": true})
	if r.code != 200 {
		t.Fatalf("feature %d", r.code)
	}
	if g := e.admin.gallery(""); g.Templates[0].Title != "A" || !g.Templates[0].Featured {
		t.Fatalf("featured first: %+v", g.Templates)
	}
	e.admin.do("PUT", "/api/v1/gallery/"+a.ID, map[string]any{"featured": false})
	if e.auditCount("template.feature") != 1 || e.auditCount("template.unfeature") != 1 {
		t.Fatal("feature not audited")
	}
	if r := e.admin.do("PUT", "/api/v1/gallery/nope0000nope0000", map[string]any{"featured": true}); r.code != 404 {
		t.Fatalf("feature unknown: %d", r.code)
	}
	if r := e.admin.do("DELETE", "/api/v1/gallery/"+b.ID, nil); r.code != 204 {
		t.Fatalf("unpublish %d", r.code)
	}
	if r := e.admin.do("DELETE", "/api/v1/gallery/"+b.ID, nil); r.code != 404 {
		t.Fatalf("unpublish twice %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/gallery/"+b.ID+"/use", map[string]any{}); r.code != 404 {
		t.Fatalf("use unpublished %d", r.code)
	}
}

func TestGallery_UnexpectedInput(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(collabDeck())
	empty := e.admin.createPres(&model.Presentation{Title: "Empty"})
	cases := []struct {
		id    string
		body  any
		field string
	}{
		{p.ID, map[string]any{"category": "nonsense"}, "category"},
		{p.ID, map[string]any{"category": "quiz", "language": "xx"}, "language"},
		{empty.ID, map[string]any{"category": "quiz"}, "slides"},
	}
	for _, c := range cases {
		r := e.admin.publish(c.id, c.body.(map[string]any))
		if r.code != 400 || !bytes.Contains(r.body, []byte(c.field)) {
			t.Errorf("%v: %d %s", c.body, r.code, r.body)
		}
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/publish", `{"category":"quiz","extra":1}`); r.code != 400 {
		t.Fatalf("unknown field %d", r.code)
	}
	// Descriptions are bounded and cleaned.
	r := e.admin.publish(p.ID, map[string]any{"category": "quiz", "description": strings.Repeat("å", 3000) + "‮"})
	var tpl gallerySummary
	r.json(t, &tpl)
	if r.code != 201 || len([]rune(tpl.Description)) > MaxTemplateDescription || strings.ContainsRune(tpl.Description, '‮') {
		t.Fatalf("%d %d", r.code, len([]rune(tpl.Description)))
	}
	// A template must not point at deleted images.
	q := collabDeck()
	q.Slides[0].Image = "/media/abcdefghijkmnpqr"
	withImg := e.admin.createPres(q)
	if r := e.admin.publish(withImg.ID, map[string]any{"category": "quiz"}); r.code != 400 {
		t.Fatalf("missing media: %d %s", r.code, r.body)
	}
	up := e.admin.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(4, 4)), nil)
	var m map[string]any
	up.json(t, &m)
	q.Slides[0].Image = m["url"].(string)
	q.Slides[2].Options[0].Image = m["url"].(string)
	withImg = e.admin.createPres(q)
	if r := e.admin.publish(withImg.ID, map[string]any{"category": "quiz"}); r.code != 201 {
		t.Fatalf("media by reference: %d %s", r.code, r.body)
	}
}

func TestGallery_SizeLimit(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(collabDeck())
	full, _ := e.st.GetPresentation(context.Background(), p.ID)
	for i := 0; i < store.MaxOrgTemplates; i++ {
		if err := e.st.CreateOrgTemplate(context.Background(), &store.OrgTemplate{ID: model.NewID(), Title: "t", Category: "quiz", Language: "en", Presentation: full}); err != nil {
			t.Fatal(err)
		}
	}
	if r := e.admin.publish(p.ID, map[string]any{"category": "quiz"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("limit: %d", r.code)
	}
}
