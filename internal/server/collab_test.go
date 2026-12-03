package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// collabDeck is a three-slide presentation for editing tests.
func collabDeck() *model.Presentation {
	return &model.Presentation{Title: "Shared deck", Slides: []model.Slide{
		{ID: "s1", Type: model.Content, Title: "One"},
		{ID: "s2", Type: model.Content, Title: "Two"},
		{ID: "s3", Type: model.MultipleChoice, Title: "Three", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
	}}
}

type patchResult struct {
	Presentation model.Presentation `json:"presentation"`
	Conflicts    []collab.Conflict  `json:"conflicts"`
}

func (c *client) patch(id string, p collab.Patch) (resp, patchResult) {
	c.e.t.Helper()
	r := c.do("PATCH", "/api/v1/presentations/"+id, p)
	var out patchResult
	if r.code == 200 || r.code == 409 {
		r.json(c.e.t, &out)
	}
	return r, out
}

func slideEdit(p *model.Presentation, id, title string) collab.SlidePatch {
	s, _ := p.SlideByID(id)
	cp := *s
	cp.Title = title
	return collab.SlidePatch{Base: p.Collab.SlideStamp(id).Rev, Slide: cp}
}

// sharedEditors creates an owner and an editor of one presentation.
func sharedEditors(t *testing.T) (*env, *client, *client, *model.Presentation) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	ed := e.user("editor@x.se", auth.RolePresenter)
	p := owner.createPres(collabDeck())
	e.grant(p.ID, "editor@x.se", auth.ShareEditor)
	var cur model.Presentation
	owner.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	return e, owner, ed, &cur
}

func TestUpdatePresentation_LogicRevisionBumpsAndStale(t *testing.T) {
	e, owner, ed, p := sharedEditors(t)
	_ = e
	if p.Revision != 1 {
		t.Fatalf("new presentation revision %d", p.Revision)
	}
	doc := *p
	doc.Title = "Owner's title"
	r := owner.do("PUT", "/api/v1/presentations/"+p.ID, doc)
	var saved model.Presentation
	r.json(t, &saved)
	if r.code != 200 || saved.Revision != 2 || saved.Collab == nil || saved.Collab.Settings.Rev != 2 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The editor still has revision 1: 409 with the current document.
	doc2 := *p
	doc2.Title = "Editor's title"
	r = ed.do("PUT", "/api/v1/presentations/"+p.ID, doc2)
	var stale struct {
		Presentation model.Presentation `json:"presentation"`
	}
	r.json(t, &stale)
	if r.code != 409 || r.errCode() != "stale" || stale.Presentation.Title != "Owner's title" || stale.Presentation.Revision != 2 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// An unchanged save writes nothing and keeps the revision.
	r = owner.do("PUT", "/api/v1/presentations/"+p.ID, saved)
	var same model.Presentation
	r.json(t, &same)
	if r.code != 200 || same.Revision != 2 {
		t.Fatalf("no-op save: %d rev %d", r.code, same.Revision)
	}
	// The legacy expect_updated_at check still works.
	body := map[string]any{"title": "x", "slides": saved.Slides, "settings": saved.Settings, "expect_updated_at": 1}
	if r := owner.do("PUT", "/api/v1/presentations/"+p.ID, body); r.code != 409 {
		t.Fatalf("expect_updated_at: %d", r.code)
	}
	// Without a revision the save overwrites.
	body = map[string]any{"title": "Forced", "slides": saved.Slides, "settings": saved.Settings}
	if r := ed.do("PUT", "/api/v1/presentations/"+p.ID, body); r.code != 200 {
		t.Fatalf("unconditional: %d %s", r.code, r.body)
	}
}

func TestPatchPresentation_LogicMergeAndConflict(t *testing.T) {
	_, owner, ed, base := sharedEditors(t)
	// Owner edits slide 1, editor edits slide 2 from the same base.
	r, out := owner.patch(base.ID, collab.Patch{Revision: 1, Slides: []collab.SlidePatch{slideEdit(base, "s1", "Owner one")}})
	if r.code != 200 || out.Presentation.Revision != 2 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	r, out = ed.patch(base.ID, collab.Patch{Revision: 1, Slides: []collab.SlidePatch{slideEdit(base, "s2", "Editor two")}})
	if r.code != 200 || out.Presentation.Slides[0].Title != "Owner one" || out.Presentation.Slides[1].Title != "Editor two" || out.Presentation.Revision != 3 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Both change slide 3: conflict naming the owner; the editor's other
	// change still merges.
	owner.patch(base.ID, collab.Patch{Slides: []collab.SlidePatch{slideEdit(base, "s3", "Owner three")}})
	r, out = ed.patch(base.ID, collab.Patch{Slides: []collab.SlidePatch{slideEdit(base, "s3", "Editor three")},
		Settings: &collab.SettingsPatch{Base: 1, Title: "Editor's deck", Settings: base.Settings}})
	if r.code != 409 || r.errCode() != "conflict" || len(out.Conflicts) != 1 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	c := out.Conflicts[0]
	if c.SlideID != "s3" || c.Name != "Test" || c.Theirs == nil || c.Theirs.Title != "Owner three" {
		t.Fatalf("%+v", c)
	}
	if out.Presentation.Title != "Editor's deck" || out.Presentation.Slides[2].Title != "Owner three" {
		t.Fatalf("merged %+v", out.Presentation)
	}
	// Keep mine.
	mine := slideEdit(base, "s3", "Editor three")
	mine.Base = c.Rev
	if r, out = ed.patch(base.ID, collab.Patch{Slides: []collab.SlidePatch{mine}}); r.code != 200 || out.Presentation.Slides[2].Title != "Editor three" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// An empty patch changes nothing.
	if r, out2 := ed.patch(base.ID, collab.Patch{}); r.code != 200 || out2.Presentation.Revision != out.Presentation.Revision {
		t.Fatalf("empty patch: %d", r.code)
	}
}

func TestPatchPresentation_MalformedAndInvalid(t *testing.T) {
	_, owner, _, base := sharedEditors(t)
	if r := owner.do("PATCH", "/api/v1/presentations/"+base.ID, `{"slides":[{"slide":{"id":"../x"}}]}`); r.code != 400 {
		t.Fatalf("bad id: %d", r.code)
	}
	if r := owner.do("PATCH", "/api/v1/presentations/"+base.ID, `{"nope":1}`); r.code != 400 {
		t.Fatalf("unknown field: %d", r.code)
	}
	// A merged document must still be valid.
	bad := slideEdit(base, "s3", "")
	if r, _ := owner.patch(base.ID, collab.Patch{Slides: []collab.SlidePatch{bad}}); r.code != 400 {
		t.Fatalf("invalid slide: %d", r.code)
	}
	if r := owner.do("PATCH", "/api/v1/presentations/nope!", `{}`); r.code != 404 {
		t.Fatalf("bad presentation id: %d", r.code)
	}
}

func TestPatchPresentation_ConcurrencyRacingEditors(t *testing.T) {
	e, owner, ed, base := sharedEditors(t)
	co := e.user("co@x.se", auth.RolePresenter)
	e.grant(base.ID, "co@x.se", auth.ShareCoOwner)
	clients := []*client{owner, ed, co}
	// Each editor appends its own slides and edits its own slide, all at
	// once; nothing may be lost and revisions must be unique.
	var wg sync.WaitGroup
	var mu sync.Mutex
	revs := map[int64]bool{}
	for i, c := range clients {
		for j := 0; j < 5; j++ {
			wg.Add(1)
			go func(i, j int, c *client) {
				defer wg.Done()
				id := fmt.Sprintf("n%d%d", i, j)
				r := c.do("PATCH", "/api/v1/presentations/"+base.ID, collab.Patch{Slides: []collab.SlidePatch{{Slide: model.Slide{ID: id, Type: model.Content, Title: id}}}})
				if r.code != 200 {
					t.Errorf("%s: %d %s", id, r.code, r.body)
					return
				}
				var out patchResult
				_ = json.Unmarshal(r.body, &out)
				mu.Lock()
				if revs[out.Presentation.Revision] {
					t.Errorf("revision %d reused", out.Presentation.Revision)
				}
				revs[out.Presentation.Revision] = true
				mu.Unlock()
			}(i, j, c)
		}
	}
	// Full-document saves race too: with a revision, they either win or
	// get 409.
	for k := 0; k < 3; k++ {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()
			doc := *base
			doc.Title = fmt.Sprint("put ", k)
			r := owner.do("PUT", "/api/v1/presentations/"+base.ID, doc)
			if r.code != 200 && r.code != 409 {
				t.Errorf("put: %d", r.code)
			}
		}(k)
	}
	wg.Wait()
	final, err := e.st.GetPresentation(context.Background(), base.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(final.Slides) != 3+15 {
		t.Fatalf("lost slides: %d", len(final.Slides))
	}
}

func TestPatchPresentation_SecurityRBAC(t *testing.T) {
	e, _, _, base := sharedEditors(t)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	e.grant(base.ID, "viewer@x.se", auth.ShareViewer)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	analyst := e.user("ana@x.se", auth.RoleAnalyst)
	e.grant(base.ID, "ana@x.se", auth.ShareEditor)
	p := collab.Patch{Slides: []collab.SlidePatch{slideEdit(base, "s1", "Hacked")}}
	for name, c := range map[string]*client{"viewer": viewer, "stranger": stranger, "analyst editor": analyst} {
		if r, _ := c.patch(base.ID, p); r.code != 404 {
			t.Errorf("%s: PATCH %d", name, r.code)
		}
	}
	// CSRF: a cookie without the token is refused.
	ed := e.client()
	ed.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@x.se", "password": testPassword})
	if r := ed.do("PATCH", "/api/v1/presentations/"+base.ID, p); r.code != 403 || r.errCode() != "csrf" {
		t.Fatalf("csrf: %d", r.code)
	}
	cur, _ := e.st.GetPresentation(context.Background(), base.ID)
	if cur.Slides[0].Title != "One" {
		t.Fatal("unauthorised patch applied")
	}
	// Presence: strangers get 404 on every presence route; viewers may
	// watch but heartbeats never give them a lease.
	pre := "/api/v1/presentations/" + base.ID + "/presence"
	for _, rt := range []struct{ m, path string }{{"GET", pre}, {"GET", pre + "/stream"}, {"POST", pre}} {
		var body any
		if rt.m == "POST" {
			body = map[string]any{"conn": "abc", "slide": "s1", "editing": true}
		}
		if code := stranger.status(rt.m, rt.path, body); code != 404 {
			t.Errorf("stranger %s %s: %d", rt.m, rt.path, code)
		}
	}
	if code := viewer.status("GET", pre+"/stream", nil); code != 200 {
		t.Fatalf("viewer stream: %d", code)
	}
}

// sseFrames opens an SSE stream and delivers its JSON frames.
func (c *client) sseFrames(t *testing.T, path string) (<-chan map[string]any, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", c.e.ts.URL+path, nil)
	res, err := c.hc.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		cancel()
		t.Fatalf("stream %s: %d", path, res.StatusCode)
	}
	ch := make(chan map[string]any, 64)
	go func() {
		defer close(ch)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var f map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &f) == nil {
				ch <- f
			}
		}
	}()
	return ch, cancel
}

// waitFrame returns the first frame for which ok is true.
func waitFrame(t *testing.T, ch <-chan map[string]any, ok func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case f, open := <-ch:
			if !open {
				t.Fatal("stream ended")
			}
			if ok(f) {
				return f
			}
		case <-deadline:
			t.Fatal("timed out waiting for frame")
		}
	}
}

func members(f map[string]any) []map[string]any {
	var out []map[string]any
	list, _ := f["members"].([]any)
	for _, m := range list {
		out = append(out, m.(map[string]any))
	}
	return out
}

func TestPresence_LogicJoinBeatUpdateLeave(t *testing.T) {
	e, owner, ed, base := sharedEditors(t)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	e.grant(base.ID, "viewer@x.se", auth.ShareViewer)
	path := "/api/v1/presentations/" + base.ID + "/presence"
	och, ostop := owner.sseFrames(t, path+"/stream")
	defer ostop()
	hello := waitFrame(t, och, func(f map[string]any) bool { return f["type"] == "hello" })
	oconn := hello["you"].(string)
	if hello["mode"] != "edit" {
		t.Fatalf("%+v", hello)
	}
	ech, estop := ed.sseFrames(t, path+"/stream")
	ehello := waitFrame(t, ech, func(f map[string]any) bool { return f["type"] == "hello" })
	econn := ehello["you"].(string)
	vch, vstop := viewer.sseFrames(t, path+"/stream")
	defer vstop()
	if h := waitFrame(t, vch, func(f map[string]any) bool { return f["type"] == "hello" }); h["mode"] != "view" {
		t.Fatalf("viewer mode %v", h["mode"])
	}
	f := waitFrame(t, och, func(f map[string]any) bool { return len(members(f)) == 3 })
	if m := members(f)[0]; m["initials"] != "T" || m["name"] != "Test" {
		t.Fatalf("%+v", m)
	}
	// The owner starts editing slide s2: everybody sees the soft lock.
	r := owner.do("POST", path, map[string]any{"conn": oconn, "slide": "s2", "editing": true})
	if r.code != 200 {
		t.Fatalf("beat %d %s", r.code, r.body)
	}
	waitFrame(t, vch, func(f map[string]any) bool { l, _ := f["leases"].([]any); return len(l) == 1 })
	// The editor asks for the same slide and is told who has it.
	r = ed.do("POST", path, map[string]any{"conn": econn, "slide": "s2", "editing": true})
	var lease struct {
		Lease *collab.Lease `json:"lease"`
	}
	r.json(t, &lease)
	if lease.Lease == nil || lease.Lease.ConnID != oconn {
		t.Fatalf("%s", r.body)
	}
	// The editor's connection id is not the owner's to use.
	if r := owner.do("POST", path, map[string]any{"conn": econn, "slide": "s1"}); r.code != 409 {
		t.Fatalf("foreign conn: %d", r.code)
	}
	if r := owner.do("POST", path, map[string]any{"conn": "bad id!", "slide": "s1"}); r.code != 400 {
		t.Fatalf("bad conn: %d", r.code)
	}
	// A save is announced with the new revision and the changed slide.
	owner.patch(base.ID, collab.Patch{Slides: []collab.SlidePatch{slideEdit(base, "s1", "New")}})
	up := waitFrame(t, vch, func(f map[string]any) bool { return f["last"] != nil })
	last := up["last"].(map[string]any)
	if up["revision"].(float64) != 2 || last["slides"].([]any)[0] != "s1" || last["by_name"] != "Test" {
		t.Fatalf("%+v", up)
	}
	// Snapshot for the polling fallback.
	var snap collab.Frame
	owner.do("GET", path, nil).json(t, &snap)
	if len(snap.Members) != 3 || snap.Revision != 2 {
		t.Fatalf("%+v", snap)
	}
	// The editor leaves.
	estop()
	waitFrame(t, och, func(f map[string]any) bool { return len(members(f)) == 2 })
}

func TestPresence_SecurityRevokedAccessEndsStream(t *testing.T) {
	old := presenceInterval
	presenceInterval = 30 * time.Millisecond
	defer func() { presenceInterval = old }()
	e, owner, ed, base := sharedEditors(t)
	_ = owner
	ch, stop := ed.sseFrames(t, "/api/v1/presentations/"+base.ID+"/presence/stream")
	defer stop()
	waitFrame(t, ch, func(f map[string]any) bool { return f["type"] == "hello" })
	if err := e.st.DeleteGrant(context.Background(), base.ID, e.uid("editor@x.se")); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, open := <-ch:
			if !open {
				return
			}
		case <-deadline:
			t.Fatal("stream kept open after the grant was revoked")
		}
	}
}

func TestPresence_ResilienceExpiredMemberGetsBye(t *testing.T) {
	_, owner, _, base := sharedEditors(t)
	ch, stop := owner.sseFrames(t, "/api/v1/presentations/"+base.ID+"/presence/stream")
	defer stop()
	waitFrame(t, ch, func(f map[string]any) bool { return f["type"] == "presence" })
	owner.e.srv.collab.Close() // ends every stream like an expiry does
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, open := <-ch:
			if !open {
				return
			}
		case <-deadline:
			t.Fatal("stream not closed")
		}
	}
}

func TestPresence_SizeStreamLimits(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.MaxStreams = 1 })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(collabDeck())
	_, stop := owner.sseFrames(t, "/api/v1/presentations/"+p.ID+"/presence/stream")
	defer stop()
	if code := owner.status("GET", "/api/v1/presentations/"+p.ID+"/presence/stream", nil); code != 503 {
		t.Fatalf("max_streams: %d", code)
	}
	// A full room answers 503 too.
	e.srv.collab = collab.NewHub(collab.Options{MaxMembers: 1})
	e.cfg.Server.MaxStreams = 10
	_, stop2 := owner.sseFrames(t, "/api/v1/presentations/"+p.ID+"/presence/stream")
	defer stop2()
	if code := owner.status("GET", "/api/v1/presentations/"+p.ID+"/presence/stream", nil); code != 503 {
		t.Fatalf("room full: %d", code)
	}
}

func TestPresence_LogicWebSocket(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.WebSocket.Enabled = true })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(collabDeck())
	path := "/api/v1/presentations/" + p.ID + "/presence/ws"
	c, code := e.dialWS(path, nil, owner.hc)
	if code != 101 {
		t.Fatalf("dial %d", code)
	}
	if f := readFrame(t, c, "hello"); f["mode"] != "edit" {
		t.Fatalf("%+v", f)
	}
	if f := readFrame(t, c, "presence"); len(members(f)) != 1 {
		t.Fatalf("%+v", f)
	}
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	if _, code := e.dialWS(path, nil, stranger.hc); code != 404 {
		t.Fatalf("stranger ws: %d", code)
	}
	hdr := http.Header{"Origin": []string{"https://evil.example"}}
	if _, code := e.dialWS(path, hdr, owner.hc); code != 403 {
		t.Fatalf("foreign origin: %d", code)
	}
	e.cfg.Server.WebSocket.Enabled = false
	if _, code := e.dialWS(path, nil, owner.hc); code != 404 {
		t.Fatalf("disabled: %d", code)
	}
}

func TestCommitPres_ResilienceStaleRetry(t *testing.T) {
	// Another process saving between load and write makes the CAS fail;
	// PATCH reloads and merges again instead of failing.
	e, owner, _, base := sharedEditors(t)
	cur, _ := e.st.GetPresentation(context.Background(), base.ID)
	cur.Title = "Other process"
	if err := e.st.UpdatePresentationRev(context.Background(), cur, cur.Revision); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpdatePresentationRev(context.Background(), cur, 1); err != store.ErrStale {
		t.Fatalf("stale CAS: %v", err)
	}
	r, out := owner.patch(base.ID, collab.Patch{Slides: []collab.SlidePatch{slideEdit(base, "s2", "Merged")}})
	if r.code != 200 || out.Presentation.Title != "Other process" || out.Presentation.Slides[1].Title != "Merged" {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestDisplayName_Edge(t *testing.T) {
	if displayName(&store.User{Name: " Åsa "}) != "Åsa" || displayName(&store.User{Email: "bo@x.se"}) != "bo" || displayName(&store.User{Email: "odd"}) != "odd" {
		t.Fatal("display names")
	}
}
