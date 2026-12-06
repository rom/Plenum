package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func cohostPath(id string) string { return "/api/v1/presentations/" + id + "/cohost" }

// cohostAs shares p with email as co-host with the given capabilities
// (through the API, as the owner would).
func cohostAs(t *testing.T, owner *client, pid, email string, caps ...string) {
	t.Helper()
	if caps == nil {
		caps = []string{}
	}
	r := owner.do("POST", "/api/v1/presentations/"+pid+"/access", map[string]any{"email": email, "role": "co-host", "caps": caps})
	if r.code != 201 && r.code != 200 {
		t.Fatalf("share co-host: %d %s", r.code, r.body)
	}
}

func cohostSnap(t *testing.T, c *client, pid string) (resp, cohostView) {
	t.Helper()
	r := c.do("GET", cohostPath(pid), nil)
	var v cohostView
	if r.code == 200 {
		r.json(t, &v)
	}
	return r, v
}

// cohostFixture: an owner presenting a deck (Q&A moderation on, open text
// and word cloud slides) and a participant who answered and asked.
type cohostFixture struct {
	e     *env
	owner *client
	p     *model.Presentation
	part  *participant
	q     live.QuestionView
}

func newCohostFixture(t *testing.T) *cohostFixture {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(qaDeck())
	if r := owner.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatalf("start: %d", r.code)
	}
	part := e.join(p.Code)
	_, q := part.ask("Why?")
	return &cohostFixture{e: e, owner: owner, p: p, part: part, q: q}
}

// openTextEntry moves to the open text slide and returns a reply's id.
func (f *cohostFixture) openTextEntry(t *testing.T) string {
	t.Helper()
	f.owner.control(f.p.ID, live.Control{Action: "goto", Index: 2})
	if r := f.part.respond("ot", model.Answer{Text: "More breaks"}); r.code != 200 {
		t.Fatalf("respond: %d %s", r.code, r.body)
	}
	var fr live.PresenterFrame
	f.owner.do("GET", "/api/v1/presentations/"+f.p.ID+"/live", nil).json(t, &fr)
	if fr.Results == nil || len(fr.Results.Entries) != 1 {
		t.Fatalf("entries %+v", fr.Results)
	}
	return fr.Results.Entries[0].ID
}

// TestCohost_Invite: co-hosts are invited through the share dialog's
// access endpoints with capabilities; defaults leave slide control off;
// bad capabilities, capabilities on other roles and co-host groups are
// refused; the audit log names the capabilities.
func TestCohost_Invite(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	e.user("ann@x.se", auth.RolePresenter)
	e.user("bo@x.se", auth.RolePresenter)
	e.user("cy@x.se", auth.RolePresenter)
	e.user("ana@x.se", auth.RoleAnalyst)
	p := owner.createPres(qaDeck())
	base := "/api/v1/presentations/" + p.ID + "/access"
	// Default capabilities.
	r := owner.do("POST", base, map[string]any{"email": "ann@x.se", "role": "co-host"})
	var out struct {
		Role string   `json:"role"`
		Caps []string `json:"caps"`
	}
	r.json(t, &out)
	if r.code != 201 || out.Role != "co-host" || strings.Join(out.Caps, ",") != "replies,qa,followup" {
		t.Fatalf("default: %d %s", r.code, r.body)
	}
	// Explicit, including slide control.
	if r := owner.do("POST", base, map[string]any{"email": "bo@x.se", "role": "co-host", "caps": []string{"slides", "qa"}}); r.code != 201 || !strings.Contains(string(r.body), `"caps":["qa","slides"]`) {
		t.Fatalf("explicit: %d %s", r.code, r.body)
	}
	// Refused.
	for name, body := range map[string]map[string]any{
		"unknown capability": {"email": "cy@x.se", "role": "co-host", "caps": []string{"delete"}},
		"repeated":           {"email": "cy@x.se", "role": "co-host", "caps": []string{"qa", "qa"}},
		"caps on editor":     {"email": "cy@x.se", "role": "editor", "caps": []string{"qa"}},
		"bad role":           {"email": "cy@x.se", "role": "cohost"},
	} {
		if r := owner.do("POST", base, body); r.code != 400 && r.code != 422 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	if r := owner.do("POST", base, map[string]any{"email": "ana@x.se", "role": "co-host"}); r.code != 422 || r.errCode() != "role_not_allowed" {
		t.Fatalf("analyst co-host: %d %s", r.code, r.body)
	}
	// The access list shows capabilities; groups cannot be co-hosts.
	var list struct {
		Grants []struct {
			Email string   `json:"email"`
			Role  string   `json:"role"`
			Caps  []string `json:"caps"`
		} `json:"grants"`
		Roles      []string `json:"roles"`
		GroupRoles []string `json:"group_roles"`
		Caps       []string `json:"caps"`
	}
	owner.do("GET", base, nil).json(t, &list)
	if len(list.Grants) != 2 || strings.Join(list.Grants[1].Caps, ",") != "qa,slides" || strings.Join(list.Roles, ",") != "viewer,co-host,moderator,editor,co-owner" ||
		strings.Contains(strings.Join(list.GroupRoles, ","), "co-host") || len(list.Caps) != 4 {
		t.Fatalf("list %+v", list)
	}
	if r := owner.do("POST", base+"/groups", map[string]any{"group_id": model.NewID(), "role": "co-host"}); r.code != 422 && r.code != 400 {
		t.Fatalf("group co-host: %d", r.code)
	}
	// Updating: no caps keeps them, a list replaces them, another role
	// drops them.
	bo := e.uid("bo@x.se")
	if r := owner.do("PUT", base+"/"+bo, map[string]any{"role": "co-host"}); r.code != 200 || !strings.Contains(string(r.body), `"caps":["qa","slides"]`) {
		t.Fatalf("keep: %d %s", r.code, r.body)
	}
	if r := owner.do("PUT", base+"/"+bo, map[string]any{"role": "co-host", "caps": []string{}}); r.code != 200 || !strings.Contains(string(r.body), `"caps":[]`) {
		t.Fatalf("none: %d %s", r.code, r.body)
	}
	if r := owner.do("PUT", base+"/"+bo, map[string]any{"role": "co-host", "caps": []string{"bogus"}}); r.code != 422 && r.code != 400 {
		t.Fatalf("bogus update: %d", r.code)
	}
	if r := owner.do("PUT", base+"/"+bo, map[string]any{"role": "viewer"}); r.code != 200 {
		t.Fatal(r.code)
	}
	if role, caps, _ := e.st.GetGrant(context.Background(), p.ID, bo); role != "viewer" || caps != "" {
		t.Fatal(role, caps)
	}
	// A viewer becoming co-host gets the defaults.
	if r := owner.do("PUT", base+"/"+bo, map[string]any{"role": "co-host"}); r.code != 200 || !strings.Contains(string(r.body), `"caps":["replies","qa","followup"]`) {
		t.Fatalf("defaults on update: %d %s", r.code, r.body)
	}
	// Bulk sharing takes capabilities too, and reports a change of
	// capabilities alone as an update.
	r = owner.do("POST", base+"/bulk", map[string]any{"tokens": []string{"ann@x.se", "cy@x.se"}, "role": "co-host", "caps": []string{"replies"}})
	if r.code != 200 || !strings.Contains(string(r.body), `"status":"updated"`) || !strings.Contains(string(r.body), `"status":"shared"`) {
		t.Fatalf("bulk: %d %s", r.code, r.body)
	}
	if _, caps, _ := e.st.GetGrant(context.Background(), p.ID, e.uid("cy@x.se")); caps != "replies" {
		t.Fatal("bulk caps", caps)
	}
	r = owner.do("POST", base+"/bulk", map[string]any{"tokens": []string{"cy@x.se"}, "role": "co-host", "caps": []string{"replies"}})
	if !strings.Contains(string(r.body), `"status":"unchanged"`) {
		t.Fatalf("bulk unchanged: %s", r.body)
	}
	if r := owner.do("POST", base+"/bulk", map[string]any{"tokens": []string{"cy@x.se"}, "role": "viewer", "caps": []string{"qa"}}); r.code != 422 && r.code != 400 {
		t.Fatalf("bulk caps on viewer: %d", r.code)
	}
	// Audited with the capabilities.
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{TargetID: p.ID, Limit: 100})
	found := false
	for _, ev := range evs {
		if ev.Action == "share.grant" && strings.Contains(ev.Detail, `"caps":["qa","slides"]`) && ev.Actor == "owner@x.se" {
			found = true
		}
	}
	if !found {
		t.Fatal("grant with capabilities not audited")
	}
}

// TestCohost_Console: the console snapshot and stream need a co-host
// capability (or the right to present); viewers and strangers get 404.
func TestCohost_Console(t *testing.T) {
	f := newCohostFixture(t)
	e := f.e
	e.user("co@x.se", auth.RolePresenter)
	co := e.client()
	co.do("POST", "/api/v1/auth/login", map[string]string{"email": "co@x.se", "password": testPassword})
	co.refreshCSRF()
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	e.grant(f.p.ID, "viewer@x.se", auth.ShareViewer)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	cohostAs(t, f.owner, f.p.ID, "co@x.se", "replies", "slides")
	r, v := cohostSnap(t, co, f.p.ID)
	if r.code != 200 || v.Access != "co-host" || !v.Can.Replies || !v.Can.Slides || v.Can.QA || v.Can.FollowUp || v.CanEdit || v.CanPresent ||
		len(v.Slides) != 5 || v.Slides[2].ID != "ot" || v.Live == nil || !v.Live.State.Active {
		t.Fatalf("co-host snapshot: %d %+v", r.code, v)
	}
	if code := co.status("GET", cohostPath(f.p.ID)+"/stream", nil); code != 200 {
		t.Fatalf("stream: %d", code)
	}
	ws, code := e.dialWS(cohostPath(f.p.ID)+"/ws", nil, co.hc)
	if code != 101 {
		t.Fatalf("websocket: %d", code)
	}
	readFrame(t, ws, "presenter")
	ws.CloseNow()
	if _, code := e.dialWS(cohostPath(f.p.ID)+"/ws", nil, viewer.hc); code != 404 {
		t.Fatalf("viewer websocket: %d", code)
	}
	// The owner may use the console too, with everything.
	if _, v := cohostSnap(t, f.owner, f.p.ID); v.Can != (auth.CohostView{Replies: true, QA: true, FollowUp: true, Slides: true}) || !v.CanPresent {
		t.Fatalf("owner %+v", v.Can)
	}
	for name, c := range map[string]*client{"viewer": viewer, "stranger": stranger} {
		if r, _ := cohostSnap(t, c, f.p.ID); r.code != 404 {
			t.Errorf("%s snapshot: %d", name, r.code)
		}
		if code := c.status("GET", cohostPath(f.p.ID)+"/stream", nil); code != 404 {
			t.Errorf("%s stream: %d", name, code)
		}
		if r := c.do("POST", cohostPath(f.p.ID), map[string]any{"action": "next"}); r.code != 404 {
			t.Errorf("%s control: %d", name, r.code)
		}
	}
	if r := e.client().do("GET", cohostPath(f.p.ID), nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	// The permissions endpoint reports the console.
	var perms struct {
		Access  string          `json:"access"`
		Actions map[string]bool `json:"actions"`
		Cohost  auth.CohostView `json:"cohost"`
	}
	co.do("GET", "/api/v1/presentations/"+f.p.ID+"/permissions", nil).json(t, &perms)
	if perms.Access != "co-host" || !perms.Actions["cohost"] || !perms.Actions["navigate"] || perms.Actions["write"] || !perms.Cohost.Replies || perms.Cohost.QA {
		t.Fatalf("permissions %+v", perms)
	}
	// Taking the grant away closes the console at once.
	f.owner.do("DELETE", "/api/v1/presentations/"+f.p.ID+"/access/"+e.uid("co@x.se"), nil)
	if r, _ := cohostSnap(t, co, f.p.ID); r.code != 404 {
		t.Fatalf("after revoke: %d", r.code)
	}
}

// TestCohost_Capabilities: each capability, allowed and denied, through
// every route a co-host could try.
func TestCohost_Capabilities(t *testing.T) {
	f := newCohostFixture(t)
	e := f.e
	for _, u := range []string{"replies", "qa", "followup", "slides", "none"} {
		e.user(u+"@x.se", auth.RolePresenter)
	}
	login := func(email string) *client {
		c := e.client()
		c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword})
		c.refreshCSRF()
		return c
	}
	cohostAs(t, f.owner, f.p.ID, "replies@x.se", "replies")
	cohostAs(t, f.owner, f.p.ID, "qa@x.se", "qa")
	cohostAs(t, f.owner, f.p.ID, "followup@x.se", "followup")
	cohostAs(t, f.owner, f.p.ID, "slides@x.se", "slides")
	cohostAs(t, f.owner, f.p.ID, "none@x.se")
	cs := map[string]*client{}
	for _, u := range []string{"replies", "qa", "followup", "slides", "none"} {
		cs[u] = login(u + "@x.se")
	}
	entry := f.openTextEntry(t)
	pid := f.p.ID

	type try struct {
		name string
		run  func(c *client) int
		ok   string // the capability that allows it
	}
	n := 0
	tries := []try{
		{"approve reply", func(c *client) int {
			return c.do("POST", cohostPath(pid), live.Control{Action: "entry_status", Target: entry, Status: store.StatusVisible}).code
		}, "replies"},
		{"hide reply", func(c *client) int {
			return c.do("POST", cohostPath(pid), live.Control{Action: "entry_status", Target: entry, Status: store.StatusHidden}).code
		}, "replies"},
		{"approve question", func(c *client) int {
			r, _ := c.qa(pid, map[string]any{"action": "status", "target": f.q.ID, "status": "visible"})
			return r.code
		}, "qa"},
		{"answer question", func(c *client) int {
			r, _ := c.qa(pid, map[string]any{"action": "reply", "target": f.q.ID, "body": "Because.", "visibility": "public"})
			return r.code
		}, "qa"},
		{"pin question", func(c *client) int {
			r, _ := c.qa(pid, map[string]any{"action": "pin", "target": f.q.ID})
			return r.code
		}, "qa"},
		{"question snapshot", func(c *client) int { return c.do("GET", "/api/v1/presentations/"+pid+"/qa", nil).code }, "qa"},
		{"follow-up", func(c *client) int {
			n++
			r, _ := c.followUp(pid, map[string]any{"request_id": model.NewID(), "type": "open_text", "title": "And then?"})
			return r.code
		}, "followup"},
		{"next slide", func(c *client) int { return c.do("POST", cohostPath(pid), live.Control{Action: "next"}).code }, "slides"},
		{"go to slide", func(c *client) int { return c.do("POST", cohostPath(pid), live.Control{Action: "goto", Index: 2}).code }, "slides"},
	}
	for _, tr := range tries {
		for who, c := range cs {
			code := tr.run(c)
			if who == tr.ok {
				if code != 200 {
					t.Errorf("%s by %s co-host: %d", tr.name, who, code)
				}
			} else if code != 403 && code != 404 {
				t.Errorf("%s by %s co-host: %d, want refused", tr.name, who, code)
			}
		}
	}
	// No capability gives presenter controls, editing, sharing or
	// deleting, through the co-host route or the presenter's.
	e.user("all@x.se", auth.RolePresenter)
	cohostAs(t, f.owner, pid, "all@x.se", "replies", "qa", "followup", "slides")
	every := login("all@x.se")
	for _, a := range []string{"start", "stop", "reset", "reset_all", "show_results", "lock", "timer_start", "question_delete", "grade", "special_show", "bogus", ""} {
		if r := every.do("POST", cohostPath(pid), map[string]any{"action": a}); r.code != 403 {
			t.Errorf("co-host %q: %d", a, r.code)
		}
	}
	base := "/api/v1/presentations/" + pid
	for _, d := range []struct{ method, path string }{
		{"POST", "/live"}, {"GET", "/live"}, {"PUT", ""}, {"PATCH", ""}, {"DELETE", ""}, {"POST", "/projector"},
		{"POST", "/remote"}, {"DELETE", "/results"}, {"POST", "/access"}, {"POST", "/sessions"}, {"POST", "/versions"},
	} {
		if r := every.do(d.method, base+d.path, map[string]any{"action": "next", "title": "Hijacked"}); r.code != 404 && r.code != 403 {
			t.Errorf("co-host %s %s: %d", d.method, d.path, r.code)
		}
	}
	if code := every.status("GET", base+"/live/stream", nil); code != 404 {
		t.Fatalf("presenter stream: %d", code)
	}
	if got := storedPres(t, e, pid); got.Title != f.p.Title || len(got.Slides) != 5+1 {
		t.Fatalf("deck changed beyond the one follow-up: %q %d", got.Title, len(got.Slides))
	}
	// Audited with the acting user.
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{TargetID: pid, Limit: 500})
	seen := map[string]bool{}
	for _, ev := range evs {
		seen[ev.Action+":"+ev.Outcome+":"+ev.Actor] = true
		if ev.Action == "presentation.followup" {
			var d map[string]any
			json.Unmarshal([]byte(ev.Detail), &d)
			if d["via"] != "cohost" {
				t.Errorf("follow-up via %v", d["via"])
			}
		}
	}
	for _, want := range []string{"live.entry_status:success:replies@x.se", "qa.status:success:qa@x.se", "qa.reply:success:qa@x.se", "qa.pin:success:qa@x.se",
		"presentation.followup:success:followup@x.se", "live.next:success:slides@x.se", "live.goto:success:slides@x.se",
		"cohost.denied:denied:qa@x.se", "cohost.denied:denied:all@x.se", "cohost.denied:denied:replies@x.se"} {
		if !seen[want] {
			t.Errorf("audit lacks %s", want)
		}
	}
	// Taking a capability away works at once.
	cohostAs(t, f.owner, pid, "replies@x.se", "qa")
	if r := cs["replies"].do("POST", cohostPath(pid), live.Control{Action: "entry_status", Target: entry, Status: store.StatusVisible}); r.code != 403 {
		t.Fatalf("after removal: %d", r.code)
	}
}

// TestCohost_WordsAndEditors: word cloud moderation by a co-host, bad
// controls, and editors using the co-host controls.
func TestCohost_WordsAndEditors(t *testing.T) {
	f := newCohostFixture(t)
	e := f.e
	e.user("co@x.se", auth.RolePresenter)
	co := e.client()
	co.do("POST", "/api/v1/auth/login", map[string]string{"email": "co@x.se", "password": testPassword})
	co.refreshCSRF()
	cohostAs(t, f.owner, f.p.ID, "co@x.se", "replies")
	f.owner.control(f.p.ID, live.Control{Action: "goto", Index: 1})
	f.part.respond("wc", model.Answer{Words: []string{"rude"}})
	if r := co.do("POST", cohostPath(f.p.ID), live.Control{Action: "hide_word", Word: "rude"}); r.code != 200 {
		t.Fatalf("hide word: %d %s", r.code, r.body)
	}
	var fr live.PresenterFrame
	f.owner.do("GET", "/api/v1/presentations/"+f.p.ID+"/live", nil).json(t, &fr)
	if len(fr.HiddenWords) != 1 || fr.HiddenWords[0] != "rude" {
		t.Fatalf("hidden %v", fr.HiddenWords)
	}
	// A bad control is still a bad request.
	if r := co.do("POST", cohostPath(f.p.ID), live.Control{Action: "entry_status", Target: "nope", Status: "visible"}); r.code != 404 {
		t.Fatalf("unknown entry: %d", r.code)
	}
	if r := co.do("POST", cohostPath(f.p.ID), "{"); r.code != 400 {
		t.Fatalf("malformed: %d", r.code)
	}
	// An editor may use every co-host control.
	e.user("ed@x.se", auth.RolePresenter)
	e.grant(f.p.ID, "ed@x.se", auth.ShareEditor)
	ed := e.client()
	ed.do("POST", "/api/v1/auth/login", map[string]string{"email": "ed@x.se", "password": testPassword})
	ed.refreshCSRF()
	if r := ed.do("POST", cohostPath(f.p.ID), live.Control{Action: "show_word", Word: "rude"}); r.code != 200 {
		t.Fatalf("editor: %d", r.code)
	}
	if r := ed.do("POST", cohostPath(f.p.ID), live.Control{Action: "prev"}); r.code != 200 {
		t.Fatalf("editor prev: %d", r.code)
	}
}

// TestCohost_PresenceAndActivity: the presenter sees who has the co-host
// console open and what co-hosts did; the presenter's own actions are not
// listed; the e-mail invitation links to the console.
func TestCohost_PresenceAndActivity(t *testing.T) {
	f := newCohostFixture(t)
	e := f.e
	e.user("co@x.se", auth.RolePresenter)
	co := e.client()
	co.do("POST", "/api/v1/auth/login", map[string]string{"email": "co@x.se", "password": testPassword})
	co.refreshCSRF()
	cohostAs(t, f.owner, f.p.ID, "co@x.se", "replies", "qa", "followup", "slides")
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	e.grant(f.p.ID, "viewer@x.se", auth.ShareViewer)
	presence := cohostPath(f.p.ID) + "/presence"
	if r := co.do("POST", presence, map[string]any{}); r.code != 204 {
		t.Fatalf("beat: %d %s", r.code, r.body)
	}
	if r := viewer.do("POST", presence, map[string]any{}); r.code != 404 {
		t.Fatalf("viewer beat: %d", r.code)
	}
	if r := co.do("POST", presence, map[string]any{"leave": "yes"}); r.code != 400 {
		t.Fatalf("bad beat: %d", r.code)
	}
	frame := func() live.PresenterFrame {
		var fr live.PresenterFrame
		f.owner.do("GET", "/api/v1/presentations/"+f.p.ID+"/live", nil).json(t, &fr)
		return fr
	}
	if fr := frame(); len(fr.Cohosts) != 1 || fr.Cohosts[0].Name != "Test" || fr.Cohosts[0].ID != e.uid("co@x.se") {
		t.Fatalf("presence %+v", fr.Cohosts)
	}
	// The presenter's own moderation is not "co-host activity".
	f.owner.qa(f.p.ID, map[string]any{"action": "status", "target": f.q.ID, "status": "visible"})
	if fr := frame(); len(fr.CohostActivity) != 0 {
		t.Fatalf("presenter's action listed: %+v", fr.CohostActivity)
	}
	// Co-host actions are, through every route.
	entry := f.openTextEntry(t)
	co.do("POST", cohostPath(f.p.ID), live.Control{Action: "entry_status", Target: entry, Status: store.StatusVisible})
	co.do("POST", cohostPath(f.p.ID), live.Control{Action: "entry_status", Target: entry, Status: store.StatusHidden})
	co.qa(f.p.ID, map[string]any{"action": "status", "target": f.q.ID, "status": "answered"})
	co.qa(f.p.ID, map[string]any{"action": "label_create", "name": "Later", "color": "blue"})
	co.followUp(f.p.ID, map[string]any{"request_id": model.NewID(), "type": "open_text", "title": "More?"})
	co.do("POST", cohostPath(f.p.ID), live.Control{Action: "next"})
	var kinds []string
	for _, a := range frame().CohostActivity {
		if a.Name != "Test" || a.Count != 1 || a.UserID != e.uid("co@x.se") {
			t.Errorf("entry %+v", a)
		}
		kinds = append(kinds, a.Kind)
	}
	if got := strings.Join(kinds, ","); got != "replies_approved,replies_hidden,questions_answered,followup,slide" {
		t.Fatalf("activity %s", got)
	}
	// The presenter's console marked as co-host console counts too.
	r := f.owner.raw("POST", "/api/v1/presentations/"+f.p.ID+"/qa", strings.NewReader(`{"action":"status","target":"`+f.q.ID+`","status":"hidden"}`),
		map[string]string{"Content-Type": "application/json", cohostConsoleHeader: "cohost"})
	if r.code != 200 || frame().CohostActivity[5].Kind != "questions_hidden" {
		t.Fatalf("console header: %d", r.code)
	}
	co.do("POST", presence, map[string]any{"leave": true})
	if fr := frame(); len(fr.Cohosts) != 0 {
		t.Fatalf("after leave %+v", fr.Cohosts)
	}
}

func TestCohost_ActivityKinds(t *testing.T) {
	for c, want := range map[live.Control]string{
		{Action: "entry_status", Status: "visible"}: "replies_approved", {Action: "entry_status", Status: "hidden"}: "replies_hidden",
		{Action: "entry_status", Status: "pending"}: "", {Action: "hide_word"}: "words_hidden", {Action: "show_word"}: "words_shown",
		{Action: "goto"}: "slide", {Action: "prev"}: "slide", {Action: "stop"}: "",
	} {
		if got := controlActivity(c); got != want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	for _, tc := range []struct {
		a    live.QAAction
		kind string
		n    int
	}{
		{live.QAAction{Action: "status", Status: "visible"}, "questions_approved", 1},
		{live.QAAction{Action: "status", Status: "hidden"}, "questions_hidden", 1},
		{live.QAAction{Action: "status", Status: "pending"}, "questions_updated", 1},
		{live.QAAction{Action: "reply"}, "questions_replied", 1},
		{live.QAAction{Action: "pin"}, "questions_pinned", 1},
		{live.QAAction{Action: "merge", IDs: []string{"a", "b"}}, "questions_merged", 2},
		{live.QAAction{Action: "assign"}, "questions_updated", 1},
		{live.QAAction{Action: "unpin"}, "", 0},
		{live.QAAction{Action: "label_delete"}, "", 0},
	} {
		if k, n := qaActivity(tc.a); k != tc.kind || n != tc.n {
			t.Errorf("%+v: %q %d", tc.a, k, n)
		}
	}
}

// TestCohost_InviteMail: the invitation e-mail of a co-host links to the
// co-host console.
func TestCohost_InviteMail(t *testing.T) {
	e := newEnv(t, withMail)
	owner := e.user("owner@x.se", auth.RolePresenter)
	e.user("co@x.se", auth.RolePresenter)
	p := owner.createPres(qaDeck())
	if r := owner.do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": "co@x.se", "role": "co-host", "notify": true}); r.code != 201 {
		t.Fatalf("grant: %d %s", r.code, r.body)
	}
	e.srv.FlushMail(5 * time.Second)
	if msgs := e.mail.To("co@x.se"); len(msgs) != 1 || !strings.Contains(msgs[0].Text, "/cohost/"+p.ID) {
		t.Fatalf("mail %+v", msgs)
	}
}
