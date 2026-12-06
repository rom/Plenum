package server

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type shareCreated struct {
	Link  shareView `json:"link"`
	URL   string    `json:"url"`
	Token string    `json:"token"`
}

func (c *client) createShare(pid string, in map[string]any) (resp, shareCreated) {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+pid+"/result-links", in)
	var out shareCreated
	if r.code == 201 {
		r.json(c.e.t, &out)
	}
	return r, out
}

func (e *env) viewShare(tok string) resp {
	e.t.Helper()
	return e.client().raw("GET", "/api/v1/shared/results", nil, map[string]string{shareHeader: tok})
}

func (e *env) shareDoc(tok string) sharePublic {
	e.t.Helper()
	r := e.viewShare(tok)
	if r.code != 200 {
		e.t.Fatalf("view: %d %s", r.code, r.body)
	}
	var out sharePublic
	r.json(e.t, &out)
	return out
}

// shareFixture is a presentation with answers, moderated text and Q&A in
// every state, plus the secrets that must never reach a recipient.
type shareFixture struct {
	e       *env
	p       *model.Presentation
	parts   []*participant
	secrets []string
}

func shareDeck() *model.Presentation {
	d := qaDeck()
	d.Settings.TextModeration = true
	d.Slides = append(d.Slides, model.Slide{ID: "yn", Type: model.YesNo, Title: "Agree?"},
		model.Slide{ID: "pin", Type: model.Pin, Title: "Where?", Image: "/media/abcdefgh12345678"})
	return d
}

func newShareFixture(t *testing.T, opts ...envOpt) *shareFixture {
	e := newEnv(t, append([]envOpt{minGroup(2)}, opts...)...)
	f := &shareFixture{e: e}
	f.p = e.admin.createPres(shareDeck())
	e.admin.control(f.p.ID, live.Control{Action: "start"})
	for i := 0; i < 3; i++ {
		pt := e.join(f.p.Code)
		pt.do("POST", "/api/v1/live/"+f.p.Code+"/nickname", map[string]string{"nickname": "SECRETNICK" + string(rune('A'+i))})
		f.parts = append(f.parts, pt)
	}
	answer := func(idx int, fn func(i int, pt *participant)) {
		e.admin.control(f.p.ID, live.Control{Action: "goto", Index: idx})
		for i, pt := range f.parts {
			fn(i, pt)
		}
	}
	answer(0, func(_ int, pt *participant) { pt.respond("mc", model.Answer{Choices: []string{"a"}}) })
	answer(1, func(i int, pt *participant) {
		if i < 2 {
			pt.respond("wc", model.Answer{Words: []string{[]string{"sunshine", "secretword"}[i]}})
		}
	})
	answer(2, func(i int, pt *participant) {
		pt.respond("ot", model.Answer{Text: []string{"Approved idea", "SECRETPENDING text", "SECRETHIDDEN text"}[i]})
	})
	answer(3, func(_ int, pt *participant) { pt.respond("qz", model.Answer{Choices: []string{"a"}}) })
	e.admin.control(f.p.ID, live.Control{Action: "reveal"})
	answer(5, func(_ int, pt *participant) { pt.respond("yn", model.Answer{Choices: []string{"yes"}}) })
	answer(6, func(_ int, pt *participant) {
		pt.respond("pin", model.Answer{Pins: []model.Point{{X: 0.123456, Y: 0.654321}}})
	})
	var res struct {
		Slides []slideResults `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+f.p.ID+"/results", nil).json(t, &res)
	for _, s := range res.Slides {
		if s.Results == nil {
			continue
		}
		for _, en := range s.Results.Entries {
			switch en.Body {
			case "Approved idea":
				e.admin.control(f.p.ID, live.Control{Action: "entry_status", Target: en.ID, Status: store.StatusVisible})
			case "SECRETHIDDEN text":
				e.admin.control(f.p.ID, live.Control{Action: "entry_status", Target: en.ID, Status: store.StatusHidden})
			}
		}
	}
	// Word cloud entries are moderated too: "secretword" stays pending.
	// Q&A: answered with a public reply, a private note, a label and an
	// assignee; pending; hidden; merged into the answered one.
	_, q1 := f.parts[0].ask("Public question?")
	_, q2 := f.parts[1].ask("SECRETQPENDING?")
	_, q3 := f.parts[2].ask("SECRETQHIDDEN?")
	_, q4 := f.parts[2].ask("SECRETQMERGED?")
	a := e.admin
	a.qa(f.p.ID, map[string]any{"action": "status", "target": q1.ID, "status": "visible"})
	a.qa(f.p.ID, map[string]any{"action": "status", "target": q4.ID, "status": "visible"})
	a.qa(f.p.ID, map[string]any{"action": "status", "target": q3.ID, "status": "hidden"})
	_, lab := a.qa(f.p.ID, map[string]any{"action": "label_create", "name": "SECRETLABEL", "color": "green"})
	a.qa(f.p.ID, map[string]any{"action": "labels", "target": q1.ID, "labels": []string{lab.ID}})
	a.qa(f.p.ID, map[string]any{"action": "reply", "target": q1.ID, "body": "SECRETNOTE internal", "visibility": "private"})
	a.qa(f.p.ID, map[string]any{"action": "reply", "target": q1.ID, "body": "Published answer.", "mark_answered": true})
	a.qa(f.p.ID, map[string]any{"action": "assign", "target": q1.ID, "assignee": e.uid("admin@example.com")})
	a.qa(f.p.ID, map[string]any{"action": "merge", "target": q1.ID, "ids": []string{q4.ID}})
	_ = q2
	f.secrets = []string{"SECRETNICK", "SECRETPENDING", "SECRETHIDDEN", "SECRETQPENDING", "SECRETQHIDDEN", "SECRETQMERGED", "SECRETLABEL", "SECRETLINKLABEL",
		"SECRETNOTE", "secretword", "0.123456", "0.654321", f.p.ID, f.p.Code, e.uid("admin@example.com"), "admin@example.com",
		`"assignee"`, `"labels"`, `"nickname"`, `"participant_id"`}
	for _, pt := range f.parts {
		f.secrets = append(f.secrets, pt.id, pt.token)
	}
	return f
}

func everything() map[string]any {
	return map[string]any{"label": "Board SECRETLINKLABEL", "mode": "live", "questions": true, "open_text": true, "qa": true, "leaderboard": "anonymous"}
}

func (f *shareFixture) assertClean(t *testing.T, body []byte, extra ...string) {
	t.Helper()
	for _, s := range append(append([]string(nil), f.secrets...), extra...) {
		if bytes.Contains(body, []byte(s)) {
			t.Errorf("recipient sees %q", s)
		}
	}
}

func TestResultShare_LogicLiveLinkShowsApprovedAggregates(t *testing.T) {
	f := newShareFixture(t)
	e := f.e
	r, out := e.admin.createShare(f.p.ID, everything())
	if r.code != 201 || !strings.HasPrefix(out.URL, e.cfg.Server.PublicURL+"/s/r1_") || !strings.HasSuffix(out.URL, out.Token) ||
		out.Link.State != "active" || out.Link.Mode != "live" {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	if strings.Contains(string(r.body), `"token_hash"`) || strings.Contains(string(r.body), auth.HashToken(out.Token)) {
		t.Fatal("token hash leaked")
	}
	v := e.viewShare(out.Token)
	if v.code != 200 {
		t.Fatalf("view: %d %s", v.code, v.body)
	}
	body := string(v.body)
	for _, want := range []string{"Deck åäö", "Approved idea", "Public question?", "Published answer.", "Pick", `"#1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("view lacks %q: %s", want, body)
		}
	}
	f.assertClean(t, v.body)
	for _, h := range []string{"Referrer-Policy", "X-Robots-Tag", "Cache-Control"} {
		if v.header.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	if v.header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(v.header.Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("headers: %v", v.header)
	}
	// Pin answers are individual positions: only the count is shared.
	var doc sharePublic
	v.json(t, &doc)
	for _, sl := range doc.Doc.Sections[0].Slides {
		if sl.Type == model.Pin {
			for _, b := range sl.Blocks {
				if len(b.Points) > 0 {
					t.Fatal("pin positions shared")
				}
			}
		}
	}
	// The list shows views; the first view is audited once.
	e.viewShare(out.Token)
	var list struct {
		Links []shareView `json:"links"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+f.p.ID+"/result-links", nil).json(t, &list)
	if len(list.Links) != 1 || list.Links[0].ViewCount != 2 || list.Links[0].LastViewedAt == 0 || list.Links[0].CreatedByName == "" {
		t.Fatalf("list: %+v", list.Links)
	}
	if n := e.auditCount("result_share.first_view"); n != 1 {
		t.Fatalf("first view audited %d times", n)
	}
	if n := e.auditCount("result_share.create"); n != 1 {
		t.Fatalf("create audited %d times", n)
	}
	// The token is never logged.
	if strings.Contains(e.logText(), out.Token) {
		t.Fatal("token in logs")
	}
	// The page carries the same headers and is not frameable by default.
	pg := e.client().raw("GET", "/s/"+out.Token, nil, nil)
	if pg.header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(pg.header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("page headers: %v", pg.header)
	}
	if strings.Contains(e.logText(), out.Token) || !strings.Contains(e.logText(), "/s/[redacted]") {
		t.Fatal("page path not redacted in the access log")
	}
}

func TestResultShare_SecurityExclusionsBySection(t *testing.T) {
	f := newShareFixture(t)
	e := f.e
	// Leaderboard: hidden by default, top N with names, anonymised.
	_, only := e.admin.createShare(f.p.ID, map[string]any{"label": "x", "mode": "live", "questions": true})
	d := e.shareDoc(only.Token)
	b, _ := json.Marshal(d)
	f.assertClean(t, b, "Approved idea", "Public question?", "Published answer.", "Thoughts?", "Words")
	for _, sl := range d.Doc.Sections[0].Slides {
		if sl.Kind == "leaderboard" {
			t.Fatal("leaderboard shown while hidden")
		}
	}
	if d.Code != "" || d.JoinURL != "" {
		t.Fatal("join code shown without permission")
	}
	_, top := e.admin.createShare(f.p.ID, map[string]any{"label": "x", "mode": "live", "leaderboard": "top", "leaderboard_size": 2, "show_code": true})
	d = e.shareDoc(top.Token)
	if d.Code != f.p.Code || !strings.HasSuffix(d.JoinURL, "/j/"+f.p.Code) {
		t.Fatalf("join code: %+v", d)
	}
	var lb *shareSlide
	for i, sl := range d.Doc.Sections[0].Slides {
		if sl.Kind == "leaderboard" {
			lb = &d.Doc.Sections[0].Slides[i]
		} else {
			t.Errorf("unexpected slide %q", sl.Title)
		}
	}
	if lb == nil || len(lb.Blocks[0].Bars) != 2 || !strings.Contains(lb.Blocks[0].Bars[0].Label, "SECRETNICK") {
		t.Fatalf("top leaderboard: %+v", lb)
	}
	if len(d.Doc.Sections[0].QA) > 0 {
		t.Fatal("Q&A shown while not selected")
	}
}

func TestResultShare_LogicFrozenSnapshot(t *testing.T) {
	f := newShareFixture(t)
	e := f.e
	fr := everything()
	fr["mode"] = "frozen"
	r, out := e.admin.createShare(f.p.ID, fr)
	if r.code != 201 {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	before := e.shareDoc(out.Token)
	// Later answers and moderation do not change what recipients see.
	e.admin.control(f.p.ID, live.Control{Action: "goto", Index: 0})
	late := e.join(f.p.Code)
	if r := late.respond("mc", model.Answer{Choices: []string{"b"}}); r.code != 200 {
		t.Fatalf("late answer: %d %s", r.code, r.body)
	}
	var res struct {
		Slides []slideResults `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+f.p.ID+"/results", nil).json(t, &res)
	for _, s := range res.Slides {
		if s.Results != nil {
			for _, en := range s.Results.Entries {
				if en.Body == "Approved idea" {
					e.admin.control(f.p.ID, live.Control{Action: "entry_status", Target: en.ID, Status: store.StatusHidden})
				}
			}
		}
	}
	after := e.shareDoc(out.Token)
	b1, _ := json.Marshal(before.Doc)
	b2, _ := json.Marshal(after.Doc)
	if !bytes.Equal(b1, b2) || !bytes.Contains(b2, []byte("Approved idea")) {
		t.Fatal("frozen snapshot changed")
	}
	// A live link follows the moderation.
	_, lv := e.admin.createShare(f.p.ID, everything())
	if strings.Contains(string(e.viewShare(lv.Token).body), "Approved idea") {
		t.Fatal("live link shows a hidden entry")
	}
	// The PDF is built from the snapshot.
	pdf := e.client().raw("GET", "/api/v1/shared/results/pdf", nil, map[string]string{shareHeader: out.Token})
	if pdf.code != 200 || pdf.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(pdf.body, []byte("%PDF")) ||
		pdf.header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(pdf.header.Get("Content-Disposition"), ".pdf") {
		t.Fatalf("pdf: %d %v", pdf.code, pdf.header)
	}
	f.assertClean(t, pdf.body)

	// Erasing the results erases the snapshot (it is a copy of participant
	// data); the live link then shows nothing.
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+f.p.ID+"/results", nil); r.code != 204 {
		t.Fatalf("erase: %d %s", r.code, r.body)
	}
	if v := e.viewShare(out.Token); v.code != 410 || v.errCode() != "share_erased" || bytes.Contains(v.body, []byte("Approved")) {
		t.Fatalf("frozen after erase: %d %s", v.code, v.body)
	}
	x, _ := e.st.ResultShareByToken(context.Background(), auth.HashToken(out.Token))
	if x.Snapshot != "" || x.ErasedAt == 0 {
		t.Fatal("snapshot kept in the database")
	}
	d := e.shareDoc(lv.Token)
	for _, sec := range d.Doc.Sections {
		for _, sl := range sec.Slides {
			if sl.Respondents > 0 || len(sec.QA) > 0 {
				t.Fatalf("live link after erase: %+v", sec)
			}
		}
	}
	if pdf := e.client().raw("GET", "/api/v1/shared/results/pdf", nil, map[string]string{shareHeader: out.Token}); pdf.code != 410 {
		t.Fatalf("pdf after erase: %d", pdf.code)
	}
	var list struct {
		Links []shareView `json:"links"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+f.p.ID+"/result-links", nil).json(t, &list)
	if len(list.Links) != 2 || list.Links[1].State != "erased" || list.Links[0].State != "active" {
		t.Fatalf("list after erase: %+v", list.Links)
	}
}

func TestResultShare_SecurityRetentionAndLegalHold(t *testing.T) {
	f := newShareFixture(t)
	e := f.e
	fr := everything()
	fr["mode"] = "frozen"
	_, held := e.admin.createShare(f.p.ID, fr)
	// A legal hold blocks erasing, and the snapshot stays.
	hr := e.admin.do("POST", "/api/v1/admin/holds", map[string]any{"target_type": "presentation", "target_id": f.p.ID, "reason": "case", "case_ref": "C-1"})
	if hr.code != 201 {
		t.Fatalf("hold: %d %s", hr.code, hr.body)
	}
	var hold store.LegalHold
	hr.json(t, &hold)
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+f.p.ID+"/results", nil); r.code != 409 {
		t.Fatalf("erase under hold: %d", r.code)
	}
	// Retention skips held presentations, snapshots included.
	e.lm.Flush()
	future := time.Now().Add(400 * 24 * time.Hour).UnixMilli()
	if _, err := e.st.PurgeResults(context.Background(), future, func(int) int { return 1 }); err != nil {
		t.Fatal(err)
	}
	if e.viewShare(held.Token).code != 200 {
		t.Fatal("held snapshot erased")
	}
	// Without the hold, the retention purge erases the snapshot.
	if r := e.admin.do("POST", "/api/v1/admin/holds/"+hold.ID+"/release", map[string]any{"reason": "closed"}); r.code != 200 && r.code != 204 {
		t.Fatalf("release: %d %s", r.code, r.body)
	}
	if _, err := e.st.PurgeResults(context.Background(), future, func(int) int { return 1 }); err != nil {
		t.Fatal(err)
	}
	if v := e.viewShare(held.Token); v.code != 410 || v.errCode() != "share_erased" {
		t.Fatalf("after retention: %d %s", v.code, v.body)
	}
}

func TestResultShare_SecurityExpiryRevocationTampering(t *testing.T) {
	f := newShareFixture(t)
	e := f.e
	in := everything()
	in["expires_in_days"] = 1
	_, exp := e.admin.createShare(f.p.ID, in)
	_, rev := e.admin.createShare(f.p.ID, everything())
	if exp.Link.ExpiresAt == 0 || e.viewShare(exp.Token).code != 200 {
		t.Fatal("expiring link")
	}
	// Revocation is immediate, also for a cached live document.
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+f.p.ID+"/result-links/"+rev.Link.ID, nil); r.code != 204 {
		t.Fatalf("revoke: %d %s", r.code, r.body)
	}
	if v := e.viewShare(rev.Token); v.code != 410 || v.errCode() != "share_revoked" || bytes.Contains(v.body, []byte("Pick")) {
		t.Fatalf("revoked: %d %s", v.code, v.body)
	}
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+f.p.ID+"/result-links/"+rev.Link.ID, nil); r.code != 404 {
		t.Fatalf("revoke twice: %d", r.code)
	}
	if e.auditCount("result_share.revoke") != 1 {
		t.Fatal("revocation not audited")
	}
	// Expiry.
	real := e.srv.now
	e.srv.now = func() time.Time { return real().Add(25 * time.Hour) }
	if v := e.viewShare(exp.Token); v.code != 410 || v.errCode() != "share_expired" {
		t.Fatalf("expired: %d %s", v.code, v.body)
	}
	e.srv.now = real
	// Tampering and malformed tokens.
	for _, bad := range []string{"", "r1_", exp.Token[:len(exp.Token)-1], flipLast(exp.Token), exp.Token + "x", strings.ToUpper(exp.Token),
		"r2_" + exp.Token[3:], "../" + exp.Token, auth.HashToken(exp.Token)} {
		if v := e.viewShare(bad); v.code != 404 || v.errCode() != "share_invalid" {
			t.Errorf("token %q: %d %s", bad, v.code, v.body)
		}
	}
	// The token is never taken from the query string.
	if v := e.client().raw("GET", "/api/v1/shared/results?t="+exp.Token, nil, nil); v.code != 404 {
		t.Fatalf("query token: %d", v.code)
	}
	// Another presentation's link shows only that presentation, and
	// cannot be revoked through this one.
	other := e.admin.createPres(&model.Presentation{Title: "Other deck", Slides: []model.Slide{{ID: "q", Type: model.YesNo, Title: "Other?"}}})
	_, ol := e.admin.createShare(other.ID, map[string]any{"label": "o", "mode": "live", "questions": true})
	if d := e.shareDoc(ol.Token); d.Doc.Title != "Other deck" {
		t.Fatalf("other: %+v", d.Doc)
	}
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+f.p.ID+"/result-links/"+ol.Link.ID, nil); r.code != 404 {
		t.Fatalf("cross-presentation revoke: %d", r.code)
	}
	if e.viewShare(ol.Token).code != 200 {
		t.Fatal("cross-presentation revoke worked")
	}
	// Deleting the presentation deletes its links.
	e.cfg.Compliance.Deletion.SoftDelete = false
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+other.ID, nil); r.code != 204 {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if v := e.viewShare(ol.Token); v.code != 404 && v.code != 410 {
		t.Fatalf("deleted presentation: %d", v.code)
	}
}

func TestResultShare_SecurityAccess(t *testing.T) {
	e := newEnv(t, minGroup(1))
	owner := e.user("owner@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	mod := e.user("mod@x.se", auth.RolePresenter)
	editor := e.user("editor@x.se", auth.RolePresenter)
	analyst := e.user("analyst@x.se", auth.RoleAnalyst)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	e.grant(p.ID, "mod@x.se", auth.ShareModerator)
	e.grant(p.ID, "editor@x.se", auth.ShareEditor)
	base := "/api/v1/presentations/" + p.ID + "/result-links"
	in := map[string]any{"label": "x", "mode": "live", "questions": true}
	for name, c := range map[string]*client{"viewer": viewer, "moderator": mod, "stranger": stranger} {
		if r := c.do("POST", base, in); r.code != 404 {
			t.Errorf("%s create: %d", name, r.code)
		}
		if r := c.do("GET", base, nil); r.code != 404 {
			t.Errorf("%s list: %d", name, r.code)
		}
	}
	if r := e.client().do("GET", base, nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	tokens := map[string]string{}
	for name, c := range map[string]*client{"owner": owner, "editor": editor, "analyst": analyst} {
		r, out := c.createShare(p.ID, in)
		if r.code != 201 {
			t.Fatalf("%s create: %d %s", name, r.code, r.body)
		}
		tokens[name] = out.Token
	}
	var perms PresPermissionsResp
	editor.do("GET", "/api/v1/presentations/"+p.ID+"/permissions", nil).json(t, &perms)
	if !perms.Actions["share_results"] {
		t.Fatal("permissions lack share_results")
	}
	viewer.do("GET", "/api/v1/presentations/"+p.ID+"/permissions", nil).json(t, &perms)
	if perms.Actions["share_results"] {
		t.Fatal("viewer may share results")
	}
	_, lnk := owner.createShare(p.ID, in)
	if r := viewer.do("DELETE", base+"/"+lnk.Link.ID, nil); r.code != 404 {
		t.Fatalf("viewer revoke: %d", r.code)
	}
	// CSRF: a cross-site POST is refused.
	if r := owner.raw("POST", base, strings.NewReader(`{"label":"x","mode":"live","questions":true}`),
		map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); r.code != 403 {
		t.Fatalf("cross-site: %d", r.code)
	}
	// A link stops working when its creator loses the right to share.
	if err := e.st.DeleteGrant(context.Background(), p.ID, e.uid("editor@x.se")); err != nil {
		t.Fatal(err)
	}
	if v := e.viewShare(tokens["editor"]); v.code != 410 || v.errCode() != "share_unavailable" || bytes.Contains(v.body, []byte("Pick")) {
		t.Fatalf("after losing access: %d %s", v.code, v.body)
	}
	if e.viewShare(tokens["owner"]).code != 200 || e.viewShare(tokens["analyst"]).code != 200 {
		t.Fatal("other links broken")
	}
	// A disabled creator's links stop working.
	u, _ := e.st.GetUser(context.Background(), e.uid("owner@x.se"))
	u.Disabled = true
	if err := e.st.UpdateUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	if v := e.viewShare(tokens["owner"]); v.code != 410 || v.errCode() != "share_unavailable" {
		t.Fatalf("disabled creator: %d %s", v.code, v.body)
	}
	// A deleted creator's links are removed.
	if r := e.admin.do("DELETE", "/api/v1/admin/users/"+e.uid("analyst@x.se"), nil); r.code != 204 && r.code != 200 {
		t.Fatalf("delete user: %d %s", r.code, r.body)
	}
	if v := e.viewShare(tokens["analyst"]); v.code != 404 {
		t.Fatalf("deleted creator's link: %d %s", v.code, v.body)
	}
}

func TestResultShare_LogicStoredSessionTextAndQA(t *testing.T) {
	e := newEnv(t, minGroup(1))
	d := qaDeck()
	p := e.admin.createPres(d)
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 2})
	a, b, c := e.join(p.Code), e.join(p.Code), e.join(p.Code)
	a.respond("ot", model.Answer{Text: "Visible thought about planning"})
	b.respond("ot", model.Answer{Text: "SECRETHIDDEN thought"})
	c.respond("ot", model.Answer{Text: "visible thought about  planning!"})
	var res struct {
		Slides []slideResults `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	for _, s := range res.Slides {
		if s.Results != nil {
			for _, en := range s.Results.Entries {
				if strings.HasPrefix(en.Body, "SECRET") {
					e.admin.control(p.ID, live.Control{Action: "entry_status", Target: en.ID, Status: store.StatusHidden})
				}
			}
		}
	}
	_, q1 := a.ask("Answered in session one?")
	b.ask("SECRETQPENDING?")
	_, q3 := b.ask("Popular question?")
	e.admin.qa(p.ID, map[string]any{"action": "status", "target": q3.ID, "status": "visible"})
	e.admin.qa(p.ID, map[string]any{"action": "status", "target": q1.ID, "status": "visible"})
	e.admin.qa(p.ID, map[string]any{"action": "reply", "target": q1.ID, "body": "Yes, answered.", "mark_answered": true})
	e.admin.qa(p.ID, map[string]any{"action": "reply", "target": q1.ID, "body": "SECRETNOTE", "visibility": "private"})
	a.do("POST", "/api/v1/live/"+p.Code+"/questions/"+q3.ID+"/vote", map[string]any{"on": true})
	b.do("POST", "/api/v1/live/"+p.Code+"/questions/"+q3.ID+"/vote", map[string]any{"on": true})
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/sessions", map[string]any{"label": "Later"}); r.code != 201 && r.code != 200 {
		t.Fatalf("new session: %d", r.code)
	}
	e.lm.Flush()
	sess, _ := e.st.ListRunSessions(context.Background(), p.ID)
	_, out := e.admin.createShare(p.ID, map[string]any{"label": "s1", "mode": "live", "open_text": true, "qa": true, "sessions": []string{sess[0].ID}})
	v := e.viewShare(out.Token)
	body := string(v.body)
	// Identical replies are listed once with their count.
	for _, want := range []string{"Visible thought about planning ×2", "Answered in session one?", "Yes, answered.", "Popular question?"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q: %s", want, body)
		}
	}
	for _, bad := range []string{"SECRETHIDDEN", "SECRETQPENDING", "SECRETNOTE", "Pick"} {
		if strings.Contains(body, bad) {
			t.Errorf("leaks %q", bad)
		}
	}
	var doc sharePublic
	v.json(t, &doc)
	if qa := doc.Doc.Sections[0].QA; len(qa) != 2 || qa[0].Body != "Popular question?" || qa[0].Votes != 2 {
		t.Fatalf("qa order: %+v", qa)
	}
	if pdf := e.client().raw("GET", "/api/v1/shared/results/pdf", nil, map[string]string{shareHeader: out.Token}); pdf.code != 200 {
		t.Fatalf("pdf: %d", pdf.code)
	}
}

// PresPermissionsResp is the permissions response.
type PresPermissionsResp struct {
	Actions map[string]bool `json:"actions"`
}

func TestResultShare_BoundaryValidation(t *testing.T) {
	e := newEnv(t, minGroup(1))
	p := e.admin.createPres(shareDeck())
	base := "/api/v1/presentations/" + p.ID + "/result-links"
	bad := []map[string]any{
		{"label": "", "mode": "live", "questions": true},
		{"label": "x", "mode": "forever", "questions": true},
		{"label": "x", "mode": "live"},
		{"label": "x", "mode": "live", "questions": true, "expires_in_days": -1},
		{"label": "x", "mode": "live", "questions": true, "expires_in_days": MaxShareExpiryDays + 1},
		{"label": "x", "mode": "live", "questions": true, "leaderboard": "names"},
		{"label": "x", "mode": "live", "leaderboard": "top", "leaderboard_size": MaxLeaderboardSize + 1},
		{"label": "x", "mode": "live", "questions": true, "sessions": []string{"../etc"}},
		{"label": "x", "mode": "live", "questions": true, "sessions": []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}},
		{"label": "x", "mode": "live", "breakdowns": []map[string]string{{"source": "ot", "target": "mc"}}},
		{"label": "x", "mode": "live", "breakdowns": []map[string]string{{"source": "yn", "target": "yn"}}},
	}
	for i, in := range bad {
		if r := e.admin.do("POST", base, in); r.code != 400 {
			t.Errorf("case %d: %d %s", i, r.code, r.body)
		}
	}
	if r := e.admin.do("POST", base, map[string]any{"label": "x", "mode": "live", "questions": true, "sessions": []string{"abcdefgh12345678"}}); r.code != 404 {
		t.Fatalf("unknown session: %d %s", r.code, r.body)
	}
	if r := e.admin.do("POST", base, `{"label":`); r.code != 400 {
		t.Fatalf("bad json: %d", r.code)
	}
	if r := e.admin.do("POST", base, strings.Repeat("x", maxShareInputBytes+1)); r.code != 413 && r.code != 400 {
		t.Fatalf("huge body: %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/not-an-id!", nil); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
	// Labels are cleaned and bounded; embedding needs embed links on.
	r, out := e.admin.createShare(p.ID, map[string]any{"label": "  <b>Board</b>\n" + strings.Repeat("é", 300), "mode": "live", "questions": true, "embed": true})
	if r.code != 201 || len([]rune(out.Link.Label)) > MaxShareLabel || strings.Contains(out.Link.Label, "\n") {
		t.Fatalf("label: %d %q", r.code, out.Link.Label)
	}
	// Too many active links.
	for i := 0; i < store.MaxResultShares; i++ {
		e.admin.do("POST", base, map[string]any{"label": "x", "mode": "live", "questions": true})
	}
	if r := e.admin.do("POST", base, map[string]any{"label": "x", "mode": "live", "questions": true}); r.code != 409 {
		t.Fatalf("limit: %d", r.code)
	}
}

func TestResultShare_LogicSessionsSuppressionBreakdowns(t *testing.T) {
	e := newEnv(t, minGroup(3))
	p := e.admin.createPres(shareDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	var pts []*participant
	for i := 0; i < 4; i++ {
		pts = append(pts, e.join(p.Code))
	}
	for i, pt := range pts {
		pt.respond("mc", model.Answer{Choices: []string{"a"}})
		_ = i
	}
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 5})
	for i, pt := range pts {
		pt.respond("yn", model.Answer{Choices: []string{[]string{"yes", "no"}[i%2]}})
	}
	// Only two people answered the quiz: suppressed.
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 3})
	for _, pt := range pts[:2] {
		pt.respond("qz", model.Answer{Choices: []string{"a"}})
	}
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 0})
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/sessions", map[string]any{"label": "Second run"}); r.code != 201 && r.code != 200 {
		t.Fatalf("new session: %d %s", r.code, r.body)
	}
	pt := e.join(p.Code)
	pt.respond("mc", model.Answer{Choices: []string{"b"}})
	var sessions []store.RunSession
	sess, _ := e.st.ListRunSessions(context.Background(), p.ID)
	sessions = append(sessions, sess...)
	if len(sessions) != 2 {
		t.Fatalf("sessions: %d", len(sessions))
	}
	in := map[string]any{"label": "first", "mode": "live", "questions": true, "sessions": []string{sessions[0].ID},
		"breakdowns": []map[string]string{{"source": "yn", "target": "mc"}}}
	r, out := e.admin.createShare(p.ID, in)
	if r.code != 201 {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	d := e.shareDoc(out.Token)
	if len(d.Doc.Sections) != 1 || d.Doc.Sections[0].Participants < 4 {
		t.Fatalf("sections: %+v", d.Doc.Sections)
	}
	var quiz, mc, bd bool
	for _, sl := range d.Doc.Sections[0].Slides {
		switch {
		case sl.Type == model.Quiz:
			quiz = sl.Suppressed
		case sl.Type == model.MultipleChoice:
			mc = !sl.Suppressed && len(sl.Blocks) > 0
		case sl.Kind == "breakdown":
			bd = true
		}
	}
	if !quiz || !mc || !bd {
		t.Fatalf("quiz suppressed %v, mc shown %v, breakdown %v: %+v", quiz, mc, bd, d.Doc.Sections[0].Slides)
	}
	// "latest" is the second session: one participant, suppressed.
	_, lt := e.admin.createShare(p.ID, map[string]any{"label": "latest", "mode": "live", "questions": true})
	d = e.shareDoc(lt.Token)
	if len(d.Doc.Sections) != 1 || !strings.Contains(d.Doc.Sections[0].Session, "Second run") {
		t.Fatalf("latest: %+v", d.Doc.Sections)
	}
	for _, sl := range d.Doc.Sections[0].Slides {
		if sl.Respondents > 0 && !sl.Suppressed {
			t.Fatalf("small group shown: %+v", sl)
		}
	}
	// Frozen snapshots of the first session record its oldest answer.
	fr := map[string]any{"label": "f", "mode": "frozen", "questions": true, "sessions": []string{sessions[0].ID, ShareLatest}}
	_, fz := e.admin.createShare(p.ID, fr)
	x, err := e.st.ResultShareByToken(context.Background(), auth.HashToken(fz.Token))
	if err != nil || x.DataSince == 0 || x.DataSince > sessions[1].StartedAt || x.Snapshot == "" {
		t.Fatalf("frozen: %+v %v", x, err)
	}
	if d := e.shareDoc(fz.Token); len(d.Doc.Sections) != 2 {
		t.Fatalf("frozen sections: %d", len(d.Doc.Sections))
	}
}

func TestResultShare_SecurityEmbedFrameAndRateLimit(t *testing.T) {
	e := newEnv(t, minGroup(1), func(c *config.Config) {
		c.Integrations.Embed.Enabled = true
		c.RateLimit.Enabled = true
		c.RateLimit.APIPerMinutePerIP = 100000
	})
	p := e.admin.createPres(quizDeck())
	_, framed := e.admin.createShare(p.ID, map[string]any{"label": "f", "mode": "live", "questions": true, "embed": true})
	_, plain := e.admin.createShare(p.ID, map[string]any{"label": "p", "mode": "live", "questions": true})
	if !framed.Link.Spec.Embed || plain.Link.Spec.Embed {
		t.Fatal("embed flag")
	}
	c := e.client()
	if csp := c.raw("GET", "/s/"+framed.Token, nil, nil).header.Get("Content-Security-Policy"); csp != e.srv.d().integ.cspEmbed {
		t.Fatalf("framed csp: %s", csp)
	}
	if csp := c.raw("GET", "/s/"+plain.Token, nil, nil).header.Get("Content-Security-Policy"); csp != e.srv.d().csp {
		t.Fatalf("plain csp: %s", csp)
	}
	if csp := c.raw("GET", "/s/"+flipLast(framed.Token), nil, nil).header.Get("Content-Security-Policy"); csp != e.srv.d().csp {
		t.Fatalf("bad token csp: %s", csp)
	}
	limited := 0
	for i := 0; i < 80; i++ {
		if c.raw("GET", "/api/v1/shared/results", nil, map[string]string{shareHeader: plain.Token}).code == 429 {
			limited++
		}
	}
	if limited == 0 {
		t.Fatal("views not rate limited")
	}
}

func TestResultShare_LogicStoreLifecycle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := e.admin.createPres(quizDeck())
	now := time.Now().UnixMilli()
	mk := func(id string, exp, revoked int64) {
		if err := e.st.CreateResultShare(ctx, &store.ResultShare{ID: id, PresentationID: p.ID, TokenHash: "h" + id, Label: id, Spec: "{}",
			Mode: store.ShareModeFrozen, Snapshot: `{"x":1}`, DataSince: now, CreatedBy: "u", ExpiresAt: exp, RevokedAt: revoked}); err != nil {
			t.Fatal(err)
		}
	}
	mk("a0000000000000001", now-1000, 0)                      // expired: snapshot dropped
	mk("a0000000000000002", now-store.ShareRetention-1000, 0) // long expired: deleted
	mk("a0000000000000003", 0, now-store.ShareRetention-1000) // long revoked: deleted
	mk("a0000000000000004", 0, 0)                             // active
	if n, err := e.st.PurgeResultShares(ctx, now); err != nil || n < 3 {
		t.Fatalf("purge: %d %v", n, err)
	}
	list, _ := e.st.ListResultShares(ctx, p.ID)
	if len(list) != 2 {
		t.Fatalf("left: %d", len(list))
	}
	for _, x := range list {
		if (x.ID == "a0000000000000001") != (x.Snapshot == "") {
			t.Fatalf("snapshot: %+v", x)
		}
	}
	if first, err := e.st.RecordResultShareView(ctx, "a0000000000000004", now); err != nil || !first {
		t.Fatal("first view")
	}
	if first, _ := e.st.RecordResultShareView(ctx, "a0000000000000004", now+1); first {
		t.Fatal("second view counted as first")
	}
	if err := e.st.RevokeResultShare(ctx, "otherpres0000001", "a0000000000000004", "u"); err == nil {
		t.Fatal("revoked through another presentation")
	}
	// The global purge (PurgeBefore) erases old snapshots too.
	if _, err := e.st.PurgeBefore(ctx, now+1); err != nil {
		t.Fatal(err)
	}
	x, _ := e.st.ResultShareByToken(ctx, "ha0000000000000004")
	if x.ErasedAt == 0 || x.Snapshot != "" {
		t.Fatalf("PurgeBefore kept the snapshot: %+v", x)
	}
	if err := e.st.EraseResultSnapshots(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
}
