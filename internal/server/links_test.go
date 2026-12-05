package server

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// linkPair creates an origin deck whose first slide links to the second
// slide of a target deck.
func linkPair(t *testing.T, c *client) (*model.Presentation, *model.Presentation) {
	t.Helper()
	target := c.createPres(&model.Presentation{Title: "Deep dive", Slides: []model.Slide{
		{ID: "t1", Type: model.Content, Title: "Welcome"},
		{ID: "t2", Type: model.MultipleChoice, Title: "Which part?", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
	}})
	origin := c.createPres(&model.Presentation{Title: "Intro", Slides: []model.Slide{
		{ID: "o1", Type: model.MultipleChoice, Title: "Ready?", Options: []model.Option{{ID: "y", Label: "Yes"}, {ID: "n", Label: "No"}},
			Links: []model.SlideLink{{Presentation: target.ID, Slide: "t2", Title: target.Title, SlideTitle: "Which part?"}}},
		{ID: "o2", Type: model.Content, Title: "Thanks"},
	}})
	return origin, target
}

type enterResult struct {
	Frame      live.PresenterFrame `json:"frame"`
	SlideFound bool                `json:"slide_found"`
}

func TestLinks_FollowAndBack(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	origin, target := linkPair(t, owner)
	if len(origin.Slides[0].Links) != 1 || origin.Slides[0].Links[0].ID == "" {
		t.Fatalf("links not stored: %+v", origin.Slides[0].Links)
	}
	if r := owner.control(origin.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatalf("start: %d", r.code)
	}
	phone := e.join(origin.Code)
	if r := phone.respond("o1", model.Answer{Choices: []string{"y"}}); r.code != 200 {
		t.Fatalf("answer: %d %s", r.code, r.body)
	}

	// Follow the link: enter the target, then hand the origin over.
	var in enterResult
	r := owner.do("POST", "/api/v1/presentations/"+target.ID+"/live/enter", map[string]any{
		"slide": "t2", "via": "link", "stack": []map[string]string{{"id": origin.ID, "slide": "o1", "via": "link"}}})
	if r.code != 200 {
		t.Fatalf("enter: %d %s", r.code, r.body)
	}
	r.json(t, &in)
	st := in.Frame.State
	if !in.SlideFound || !st.Active || st.SlideIndex != 1 || len(st.LinkStack) != 1 || st.LinkStack[0].Title != "Intro" {
		t.Fatalf("entered: %+v", in)
	}
	r = owner.do("POST", "/api/v1/presentations/"+origin.ID+"/live/leave", map[string]any{"to": target.ID, "via": "link"})
	if r.code != 200 {
		t.Fatalf("leave: %d %s", r.code, r.body)
	}
	var left live.PresenterFrame
	r.json(t, &left)
	if left.State.Active || left.State.Forward == nil || left.State.Forward.Code != target.Code {
		t.Fatalf("left: %+v", left.State)
	}

	// The phone on the origin learns where the session went.
	var pf live.ParticipantFrame
	phone.do("GET", "/api/v1/live/"+origin.Code+"/state", nil).json(t, &pf)
	if pf.Follow == nil || pf.Follow.Code != target.Code || pf.Follow.Title != "Deep dive" {
		t.Fatalf("follow: %+v", pf.Follow)
	}
	// It joins the target and answers there: the answer belongs to the
	// target presentation, the earlier one stays with the origin.
	moved := e.join(target.Code)
	if r := moved.respond("t2", model.Answer{Choices: []string{"b"}}); r.code != 200 {
		t.Fatalf("answer on target: %d %s", r.code, r.body)
	}
	if r := phone.respond("o1", model.Answer{Choices: []string{"n"}}); r.code == 200 {
		t.Fatal("origin still takes answers after the hand-over")
	}
	e.lm.Flush()
	ctx := context.Background()
	for _, c := range []struct {
		id, slide string
	}{{origin.ID, "o1"}, {target.ID, "t2"}} {
		res, err := e.st.LoadResults(ctx, c.id)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Responses) != 1 || res.Responses[0].SlideID != c.slide {
			t.Fatalf("%s: responses %+v", c.id, res.Responses)
		}
	}
	// Each presentation has its own run session; the origin's is paused.
	runs, _ := e.st.ListRunSessions(ctx, origin.ID)
	if len(runs) != 1 || runs[0].EndedAt == 0 {
		t.Fatalf("origin runs: %+v", runs)
	}
	runs, _ = e.st.ListRunSessions(ctx, target.ID)
	if len(runs) != 1 || runs[0].EndedAt != 0 {
		t.Fatalf("target runs: %+v", runs)
	}

	// Back: the origin resumes at the slide it was left at, the target
	// hands over to it, and the origin's run session continues.
	r = owner.do("POST", "/api/v1/presentations/"+origin.ID+"/live/enter", map[string]any{"slide": "o1", "via": "back", "stack": []any{}})
	if r.code != 200 {
		t.Fatalf("back enter: %d %s", r.code, r.body)
	}
	if r := owner.do("POST", "/api/v1/presentations/"+target.ID+"/live/leave", map[string]any{"to": origin.ID, "via": "back"}); r.code != 200 {
		t.Fatalf("back leave: %d %s", r.code, r.body)
	}
	moved.do("GET", "/api/v1/live/"+target.Code+"/state", nil).json(t, &pf)
	if pf.Follow == nil || pf.Follow.Code != origin.Code {
		t.Fatalf("follow back: %+v", pf.Follow)
	}
	pf = live.ParticipantFrame{}
	phone.do("GET", "/api/v1/live/"+origin.Code+"/state", nil).json(t, &pf)
	if pf.Follow != nil || !pf.Active || pf.Slide == nil || pf.Slide.ID != "o1" {
		t.Fatalf("origin after back: %+v", pf)
	}
	runs, _ = e.st.ListRunSessions(ctx, origin.ID)
	if len(runs) != 1 || runs[0].EndedAt != 0 {
		t.Fatalf("origin runs after back: %+v", runs)
	}
	// Every switch is audited.
	for action, want := range map[string]int{"live.link_enter": 2, "live.link_leave": 2} {
		evs, _ := e.st.ListAudit(ctx, store.AuditFilter{Action: action})
		if len(evs) != want {
			t.Errorf("%s: %d events", action, len(evs))
		}
	}
}

func TestLinks_Authorization(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	other := e.user("other@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	origin, target := linkPair(t, owner)
	secret := other.createPres(&model.Presentation{Title: "Board only", Slides: []model.Slide{{Type: model.Content, Title: "Numbers"}}})
	// viewer may present the origin but only view the target.
	e.grant(origin.ID, "viewer@x.se", auth.ShareEditor)
	e.grant(target.ID, "viewer@x.se", auth.ShareViewer)

	enter := func(c *client, id string, body any) resp {
		return c.do("POST", "/api/v1/presentations/"+id+"/live/enter", body)
	}
	leave := func(c *client, id, to string) resp {
		return c.do("POST", "/api/v1/presentations/"+id+"/live/leave", map[string]any{"to": to, "via": "link"})
	}
	// Strangers and viewers cannot enter (404, existence not revealed).
	if r := enter(other, target.ID, map[string]any{"via": "link"}); r.code != 404 {
		t.Fatalf("stranger enter: %d", r.code)
	}
	if r := enter(viewer, target.ID, map[string]any{"via": "link"}); r.code != 404 {
		t.Fatalf("viewer enter: %d", r.code)
	}
	// Handing the audience to a presentation one may not present fails
	// like an unknown one, and is audited as denied.
	if r := leave(viewer, origin.ID, target.ID); r.code != 404 {
		t.Fatalf("viewer leave to read-only target: %d", r.code)
	}
	if r := leave(owner, origin.ID, secret.ID); r.code != 404 {
		t.Fatalf("leave to someone else's: %d", r.code)
	}
	if r := leave(owner, origin.ID, "nope"); r.code != 404 {
		t.Fatalf("leave to unknown: %d", r.code)
	}
	denied, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "live.link_leave"})
	if len(denied) != 3 || denied[0].Outcome != "denied" {
		t.Fatalf("denied leaves audited: %+v", denied)
	}
	if s := e.lm.Loaded(origin.ID); s != nil && s.State().Forward != nil {
		t.Fatal("a refused leave changed the session")
	}
	// Malformed requests.
	for _, body := range []any{
		map[string]any{"via": "teleport"},
		map[string]any{"via": "link", "slide": "../x"},
		map[string]any{"via": "link", "stack": []map[string]string{{"id": origin.ID, "via": "?"}}},
		map[string]any{"via": "link", "stack": make([]map[string]string, 65)},
	} {
		if r := enter(owner, target.ID, body); r.code != 400 {
			t.Errorf("enter %v: %d %s", body, r.code, r.body)
		}
	}
	if r := leave(owner, origin.ID, origin.ID); r.code != 400 {
		t.Fatalf("leave to itself: %d", r.code)
	}
	// Steps of the way back the caller may not present are dropped: a
	// forged step cannot reveal another user's title.
	var in enterResult
	r := enter(owner, target.ID, map[string]any{"via": "link", "stack": []map[string]string{
		{"id": secret.ID, "via": "link"}, {"id": "zzzzzzzzzzzzzzzz", "via": "link"}, {"id": origin.ID, "slide": "o1", "via": "link"}}})
	if r.code != 200 {
		t.Fatalf("enter: %d %s", r.code, r.body)
	}
	r.json(t, &in)
	if len(in.Frame.State.LinkStack) != 1 || in.Frame.State.LinkStack[0].ID != origin.ID || strings.Contains(string(r.body), "Board only") {
		t.Fatalf("stack: %+v", in.Frame.State.LinkStack)
	}
	// Archived presentations take no audience.
	arch := owner.createPres(&model.Presentation{Title: "Old", Archived: true, Slides: []model.Slide{{Type: model.Content, Title: "x"}}})
	if r := enter(owner, arch.ID, map[string]any{"via": "link"}); r.code != 409 {
		t.Fatalf("enter archived: %d", r.code)
	}
	if r := leave(owner, origin.ID, arch.ID); r.code != 409 {
		t.Fatalf("leave to archived: %d", r.code)
	}
	// Participants and anonymous callers have no way to move a session.
	phone := e.join(origin.Code)
	if r := phone.do("POST", "/api/v1/presentations/"+origin.ID+"/live/leave", map[string]any{"to": target.ID, "via": "link"}); r.code != 401 {
		t.Fatalf("participant leave: %d", r.code)
	}
	if r := e.client().do("POST", "/api/v1/links/resolve", map[string]any{"refs": []any{}}); r.code != 401 {
		t.Fatalf("anonymous resolve: %d", r.code)
	}
}

func TestLinks_Resolve(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	other := e.user("other@x.se", auth.RolePresenter)
	origin, target := linkPair(t, owner)
	shared := other.createPres(&model.Presentation{Title: "Shared view", Slides: []model.Slide{{ID: "s1", Type: model.Content, Title: "One"}}})
	e.grant(shared.ID, "owner@x.se", auth.ShareViewer)
	secret := other.createPres(&model.Presentation{Title: "Secret", Slides: []model.Slide{{ID: "s1", Type: model.Content, Title: "One"}}})
	arch := owner.createPres(&model.Presentation{Title: "Old", Archived: true, Slides: []model.Slide{{Type: model.Content, Title: "x"}}})
	refs := []model.LinkRef{
		{Presentation: target.ID, Slide: "t2"},
		{Presentation: target.ID},
		{Presentation: target.ID, Slide: "gone"},
		{Presentation: shared.ID, Slide: "s1"},
		{Presentation: secret.ID, Slide: "s1"},
		{Presentation: "zzzzzzzzzzzzzzzz"},
		{Presentation: "../bad"},
		{Presentation: arch.ID},
		{Presentation: origin.ID, Slide: "o2"},
	}
	var out struct {
		Links []linkInfo `json:"links"`
	}
	r := owner.do("POST", "/api/v1/links/resolve", map[string]any{"refs": refs})
	if r.code != 200 {
		t.Fatalf("resolve: %d %s", r.code, r.body)
	}
	r.json(t, &out)
	want := []struct {
		status, title, slide string
		index                int
	}{
		{linkOK, "Deep dive", "Which part?", 1},
		{linkOK, "Deep dive", "", -1},
		{linkSlideMissing, "Deep dive", "", -1},
		{linkReadOnly, "Shared view", "One", 0},
		{linkUnavailable, "", "", -1},
		{linkUnavailable, "", "", -1},
		{linkUnavailable, "", "", -1},
		{linkArchived, "Old", "", -1},
		{linkOK, "Intro", "Thanks", 1},
	}
	if len(out.Links) != len(want) {
		t.Fatalf("links: %+v", out.Links)
	}
	for i, w := range want {
		g := out.Links[i]
		if g.Status != w.status || g.Title != w.title || g.SlideTitle != w.slide || g.SlideIndex != w.index {
			t.Errorf("%d: got %+v, want %+v", i, g, w)
		}
	}
	if strings.Contains(string(r.body), "Secret") {
		t.Fatal("resolve revealed an unshared title")
	}
	big := make([]model.LinkRef, maxResolveRefs+1)
	if r := owner.do("POST", "/api/v1/links/resolve", map[string]any{"refs": big}); r.code != 400 {
		t.Fatalf("too many refs: %d", r.code)
	}
}

func TestLinks_ExportImportRoundTrip(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	other := e.user("other@x.se", auth.RolePresenter)
	origin, target := linkPair(t, owner)
	link := origin.Slides[0].Links[0]
	type imported struct {
		model.Presentation
		Warnings []linkWarning `json:"warnings"`
	}
	for _, f := range []struct{ format, ct string }{{"yaml", "application/yaml"}, {"json", "application/json"}, {"md", "text/markdown"}} {
		doc := owner.do("GET", "/api/v1/presentations/"+origin.ID+"/document?format="+f.format, nil)
		if doc.code != 200 || !bytes.Contains(doc.body, []byte(target.ID)) {
			t.Fatalf("%s export: %d %s", f.format, doc.code, doc.body)
		}
		// Back into the same account: the link resolves, no warning.
		var same imported
		r := owner.raw("POST", "/api/v1/presentations/import", bytes.NewReader(doc.body), map[string]string{"Content-Type": f.ct})
		if r.code != 201 {
			t.Fatalf("%s import: %d %s", f.format, r.code, r.body)
		}
		r.json(t, &same)
		if len(same.Warnings) != 0 || len(same.Slides[0].Links) != 1 || same.Slides[0].Links[0] != link {
			t.Fatalf("%s same-account import: %+v %+v", f.format, same.Warnings, same.Slides[0].Links)
		}
		// Into another account (or server): the link is kept as a broken
		// reference with a warning naming it.
		var away imported
		r = other.raw("POST", "/api/v1/presentations/import", bytes.NewReader(doc.body), map[string]string{"Content-Type": f.ct})
		if r.code != 201 {
			t.Fatalf("%s import elsewhere: %d %s", f.format, r.code, r.body)
		}
		r.json(t, &away)
		if len(away.Slides[0].Links) != 1 || away.Slides[0].Links[0] != link {
			t.Fatalf("%s: link dropped: %+v", f.format, away.Slides[0].Links)
		}
		if len(away.Warnings) != 1 {
			t.Fatalf("%s warnings: %+v", f.format, away.Warnings)
		}
		w := away.Warnings[0]
		if w.Code != "unresolved_link" || w.Field != "slides[0].links[0]" || w.Presentation != target.ID || w.Slide != "t2" || w.Title != "Deep dive" {
			t.Fatalf("%s warning: %+v", f.format, w)
		}
		// The stored copy keeps the reference too.
		var got model.Presentation
		other.do("GET", "/api/v1/presentations/"+away.ID, nil).json(t, &got)
		if len(got.Slides[0].Links) != 1 || got.Slides[0].Links[0].Presentation != target.ID {
			t.Fatalf("%s stored: %+v", f.format, got.Slides[0].Links)
		}
	}
	// Invalid links are refused like any invalid field.
	bad := &model.Presentation{Title: "Bad", Slides: []model.Slide{{Type: model.Content, Title: "x", Links: []model.SlideLink{{Presentation: "not valid!"}}}}}
	b, _ := json.Marshal(bad)
	if r := owner.raw("POST", "/api/v1/presentations/import", bytes.NewReader(b), map[string]string{"Content-Type": "application/json"}); r.code != 400 {
		t.Fatalf("invalid link: %d", r.code)
	}
}

// setNext saves p with the given next presentation.
func setNext(c *client, p *model.Presentation, n *model.ChainNext) resp {
	c.e.t.Helper()
	r := c.do("GET", "/api/v1/presentations/"+p.ID, nil)
	var cur model.Presentation
	r.json(c.e.t, &cur)
	cur.Settings.Next = n
	return c.do("PUT", "/api/v1/presentations/"+p.ID, cur)
}

func TestChain_Loops(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	deck := func(title string) *model.Presentation {
		return owner.createPres(&model.Presentation{Title: title, Slides: []model.Slide{{Type: model.Content, Title: title}}})
	}
	a, b, c := deck("A"), deck("B"), deck("C")
	mustCode(t, setNext(owner, a, &model.ChainNext{Presentation: b.ID, Title: "B", Start: model.ChainAuto}), 200, "a→b")
	mustCode(t, setNext(owner, b, &model.ChainNext{Presentation: c.ID}), 200, "b→c")

	// The editor asks before saving: c→a comes back to c.
	var chk struct {
		Loop bool     `json:"loop"`
		Path []string `json:"path"`
	}
	r := owner.do("POST", "/api/v1/links/chain", map[string]string{"from": c.ID, "to": a.ID})
	mustCode(t, r, 200, "chain check")
	r.json(t, &chk)
	if !chk.Loop || strings.Join(chk.Path, ",") != "A,B,C" {
		t.Fatalf("check: %+v", chk)
	}
	r = owner.do("POST", "/api/v1/links/chain", map[string]string{"from": a.ID, "to": c.ID})
	r.json(t, &chk)
	if chk.Loop || strings.Join(chk.Path, ",") != "C" {
		t.Fatalf("no loop: %+v", chk)
	}
	mustCode(t, owner.do("POST", "/api/v1/links/chain", map[string]string{"from": "x/y", "to": a.ID}), 400, "bad id")

	// Saving refuses the loop unless it is confirmed; a presentation
	// cannot be its own next one either.
	r = setNext(owner, c, &model.ChainNext{Presentation: a.ID})
	if r.code != 400 || !strings.Contains(string(r.body), "settings.next") {
		t.Fatalf("loop saved: %d %s", r.code, r.body)
	}
	mustCode(t, setNext(owner, c, &model.ChainNext{Presentation: c.ID}), 400, "self")
	mustCode(t, setNext(owner, c, &model.ChainNext{Presentation: c.ID, AllowLoop: true}), 400, "self, confirmed")
	mustCode(t, setNext(owner, c, &model.ChainNext{Presentation: a.ID, AllowLoop: true}), 200, "confirmed loop")
	// Unrelated edits save without walking the chain again.
	mustCode(t, setNext(owner, c, &model.ChainNext{Presentation: a.ID, AllowLoop: true}), 200, "unchanged")

	// The collaborative patch path checks it too.
	r = owner.do("GET", "/api/v1/presentations/"+b.ID, nil)
	var cur model.Presentation
	r.json(t, &cur)
	cur.Settings.Next = &model.ChainNext{Presentation: a.ID}
	pr, _ := owner.patch(b.ID, collab.Patch{Settings: &collab.SettingsPatch{Base: cur.Revision, Title: cur.Title, Settings: cur.Settings}})
	if pr.code != 400 {
		t.Fatalf("patched loop: %d %s", pr.code, pr.body)
	}

	// A chain through a presentation the user cannot read stops there: it
	// reveals nothing about what follows.
	other := e.user("other@x.se", auth.RolePresenter)
	r = other.do("POST", "/api/v1/links/chain", map[string]string{"from": c.ID, "to": a.ID})
	r.json(t, &chk)
	if chk.Loop || len(chk.Path) != 0 {
		t.Fatalf("unreadable chain: %+v", chk)
	}

	// Exports keep the next presentation; importing it elsewhere warns.
	r = owner.do("GET", "/api/v1/presentations/"+a.ID+"/document?format=json", nil)
	mustCode(t, r, 200, "export")
	r = other.do("POST", "/api/v1/presentations/import", json.RawMessage(r.body))
	mustCode(t, r, 201, "import")
	var imp struct {
		model.Presentation
		Warnings []linkWarning `json:"warnings"`
	}
	r.json(t, &imp)
	if imp.Settings.Next == nil || imp.Settings.Next.Presentation != b.ID || len(imp.Warnings) != 1 || imp.Warnings[0].Field != "settings.next" || imp.Warnings[0].Title != "B" {
		t.Fatalf("import: %+v %+v", imp.Settings.Next, imp.Warnings)
	}
}

func TestChain_AutoHopLimit(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	a := owner.createPres(&model.Presentation{Title: "A", Slides: []model.Slide{{Type: model.Content, Title: "A"}}})
	b := owner.createPres(&model.Presentation{Title: "B", Slides: []model.Slide{{Type: model.Content, Title: "B"}}})
	stack := func(n int) []map[string]string {
		out := []map[string]string{{"id": b.ID, "via": "link"}}
		for i := 0; i < n; i++ {
			out = append(out, map[string]string{"id": a.ID, "via": "auto"})
		}
		return out
	}
	r := owner.do("POST", "/api/v1/presentations/"+b.ID+"/live/enter", map[string]any{"via": "auto", "stack": stack(model.MaxAutoHops + 1)})
	if r.code != 409 || !strings.Contains(string(r.body), "chain_limit") {
		t.Fatalf("too many automatic starts: %d %s", r.code, r.body)
	}
	mustCode(t, owner.do("POST", "/api/v1/presentations/"+b.ID+"/live/enter", map[string]any{"via": "auto", "stack": stack(model.MaxAutoHops)}), 200, "within the limit")
	// The presenter can always continue by hand.
	mustCode(t, owner.do("POST", "/api/v1/presentations/"+b.ID+"/live/enter", map[string]any{"via": "chain", "stack": stack(model.MaxAutoHops + 1)}), 200, "by hand")
}
