package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type followUpOut struct {
	SlideID      string              `json:"slide_id"`
	Index        int                 `json:"index"`
	Anchor       string              `json:"anchor"`
	Replayed     bool                `json:"replayed"`
	Activated    bool                `json:"activated"`
	Revision     int64               `json:"revision"`
	Slide        *model.Slide        `json:"slide"`
	Presentation model.Presentation  `json:"presentation"`
	Live         live.PresenterFrame `json:"live"`
}

func followUpPath(id string) string { return "/api/v1/presentations/" + id + "/live/followup" }

func mcFollowUp(req, after string) map[string]any {
	return map[string]any{"request_id": req, "after": after, "type": "multiple_choice", "title": "Which first?", "options": []string{"Docs", "Mentors", "Tools"}, "multi_select": true}
}

func (c *client) followUp(id string, body any) (resp, followUpOut) {
	c.e.t.Helper()
	r := c.do("POST", followUpPath(id), body)
	var out followUpOut
	if r.code == 200 {
		r.json(c.e.t, &out)
	}
	return r, out
}

func ids(p *model.Presentation) string {
	var out []string
	for _, s := range p.Slides {
		out = append(out, s.ID)
	}
	return strings.Join(out, ",")
}

func orderRev(p *model.Presentation) int64 {
	if p.Collab == nil {
		return 0
	}
	return p.Collab.Order.Rev
}

func storedPres(t *testing.T, e *env, id string) *model.Presentation {
	t.Helper()
	p, err := e.st.GetPresentation(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFollowUp_LogicInsertAfterCurrentAndActivate(t *testing.T) {
	e, owner, _, p := sharedEditors(t)
	if r := owner.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatalf("start: %d", r.code)
	}
	owner.control(p.ID, live.Control{Action: "goto", Index: 2})
	owner.control(p.ID, live.Control{Action: "lock"})
	part := e.join(p.Code)
	if r := part.respond("s3", model.Answer{}); r.code == 200 {
		t.Fatal("locked slide accepted an answer")
	}
	owner.control(p.ID, live.Control{Action: "goto", Index: 0})
	// Without "after" the live session's current slide is the anchor.
	body := mcFollowUp("req-1", "")
	body["after_index"] = 0
	r, out := owner.followUp(p.ID, body)
	if r.code != 200 || out.Index != 1 || out.Anchor != collab.AnchorFound || out.Replayed || out.Activated {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if out.Slide == nil || out.Slide.Type != model.MultipleChoice || len(out.Slide.Options) != 3 || !out.Slide.MultiSelect || out.Slide.MaxChoices != 3 || out.Slide.Notes != "" {
		t.Fatalf("slide %+v", out.Slide)
	}
	st := storedPres(t, e, p.ID)
	if ids(st) != "s1,"+out.SlideID+",s2,s3" || st.Revision != out.Revision || st.Collab.SlideStamp(out.SlideID).Rev != st.Revision {
		t.Fatalf("stored %s rev %d", ids(st), st.Revision)
	}
	// The running session picked it up without a restart: same slide,
	// one more slide, participants still joined.
	if out.Live.SlideCount != 4 || out.Live.State.SlideIndex != 0 || !out.Live.State.Active || out.Live.Participants != 1 || out.Live.Next == nil || out.Live.Next.ID != out.SlideID {
		t.Fatalf("live %+v", out.Live.State)
	}
	// Activate a second one: the console goes to it and voting is open.
	body = map[string]any{"request_id": "req-2", "after": out.SlideID, "type": "open_text", "title": "Why?", "max_entries": 2, "activate": true}
	r, out2 := owner.followUp(p.ID, body)
	if r.code != 200 || out2.Index != 2 || !out2.Activated || out2.Live.Slide == nil || out2.Live.Slide.ID != out2.SlideID || out2.Live.State.Locked || out2.Slide.MaxEntries != 2 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := part.respond(out2.SlideID, model.Answer{Text: "because"}); r.code != 200 {
		t.Fatalf("answer on the new slide: %d %s", r.code, r.body)
	}
	if evs := aiAudits(t, e, "presentation.followup"); len(evs) != 2 || !strings.Contains(evs[0].Detail+evs[1].Detail, `"activated":true`) {
		t.Fatalf("audit: %+v", evs)
	}
}

func TestFollowUp_LogicActivateStartsStoppedSession(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(collabDeck())
	body := mcFollowUp("r1", "s3")
	body["activate"] = true
	r, out := owner.followUp(p.ID, body)
	if r.code != 200 || !out.Activated || !out.Live.State.Active || out.Live.State.SlideIndex != 3 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	runs, _ := e.st.ListRunSessions(context.Background(), p.ID)
	if len(runs) != 1 {
		t.Fatalf("run sessions: %d", len(runs))
	}
}

// A co-editor's unsaved changes are based on the revision before the
// insert; saving them afterwards merges, and both survive.
func TestFollowUp_ConcurrencyEditorChangeAndInsertBothSurvive(t *testing.T) {
	e, owner, ed, base := sharedEditors(t)
	presence, stop := ed.sseFrames(t, "/api/v1/presentations/"+base.ID+"/presence/stream")
	defer stop()
	waitFrame(t, presence, func(f map[string]any) bool { return f["type"] == "presence" })

	_, out := owner.followUp(base.ID, mcFollowUp("req-a", "s1"))
	if out.SlideID == "" {
		t.Fatal("no insert")
	}
	// The editor is told live, with the inserted slide named.
	f := waitFrame(t, presence, func(f map[string]any) bool {
		l, _ := f["last"].(map[string]any)
		return l != nil && l["followup"] != nil
	})
	if l := f["last"].(map[string]any); l["followup"] != out.SlideID || l["order"] != true {
		t.Fatalf("presence %v", l)
	}
	// The editor saves edits made on the old base: a changed slide, a new
	// slide, a deleted slide and a new order of the slides it knew.
	edit := slideEdit(base, "s2", "Editor two")
	r, merged := ed.patch(base.ID, collab.Patch{Revision: base.Revision,
		Slides:  []collab.SlidePatch{edit, {Slide: model.Slide{ID: "n1", Type: model.Content, Title: "New"}}},
		Deleted: []collab.Deletion{{ID: "s3", Base: base.Collab.SlideStamp("s3").Rev}},
		Order:   &collab.OrderPatch{Base: orderRev(base), IDs: []string{"s2", "s1", "n1"}}})
	if r.code != 200 || len(merged.Conflicts) != 0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The follow-up stays after s1 (its stored predecessor).
	if got := ids(&merged.Presentation); got != "s2,s1,"+out.SlideID+",n1" {
		t.Fatalf("order %s", got)
	}
	if merged.Presentation.Slides[0].Title != "Editor two" {
		t.Fatal("editor's change lost")
	}
	// And the other way round: an insert after the editor saved.
	_, out2 := owner.followUp(base.ID, mcFollowUp("req-b", "n1"))
	if got := ids(storedPres(t, e, base.ID)); got != "s2,s1,"+out.SlideID+",n1,"+out2.SlideID {
		t.Fatalf("order %s", got)
	}
	// The live session has everything.
	if sess := e.lm.Loaded(base.ID); sess == nil || len(sess.Presentation().Slides) != 5 {
		t.Fatal("session not updated")
	}
}

func TestFollowUp_ConcurrencyRacingEditorsAndInserts(t *testing.T) {
	e, owner, ed, base := sharedEditors(t)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("e%d", i)
			if r := ed.do("PATCH", "/api/v1/presentations/"+base.ID, collab.Patch{Slides: []collab.SlidePatch{{Slide: model.Slide{ID: id, Type: model.Content, Title: id}}}}); r.code != 200 {
				t.Errorf("patch %s: %d %s", id, r.code, r.body)
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			if r, _ := owner.followUp(base.ID, mcFollowUp(fmt.Sprintf("race-%d", i), "s2")); r.code != 200 {
				t.Errorf("followup %d: %d %s", i, r.code, r.body)
			}
		}(i)
	}
	wg.Wait()
	st := storedPres(t, e, base.ID)
	if len(st.Slides) != 3+12 {
		t.Fatalf("lost slides: %s", ids(st))
	}
	if st.Slides[0].ID != "s1" || st.Slides[1].ID != "s2" {
		t.Fatalf("order %s", ids(st))
	}
}

func TestFollowUp_IdempotentPerRequestID(t *testing.T) {
	e, owner, ed, p := sharedEditors(t)
	// A double click: the same request twice at once inserts once.
	var wg sync.WaitGroup
	outs := make([]followUpOut, 4)
	for i := range outs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, out := owner.followUp(p.ID, mcFollowUp("dbl", "s1"))
			if r.code != 200 {
				t.Errorf("%d %s", r.code, r.body)
			}
			outs[i] = out
		}(i)
	}
	wg.Wait()
	replays := 0
	for _, o := range outs {
		if o.SlideID != outs[0].SlideID {
			t.Fatal("different slides for one request")
		}
		if o.Replayed {
			replays++
		}
	}
	st := storedPres(t, e, p.ID)
	if replays != 3 || len(st.Slides) != 4 {
		t.Fatalf("replays %d, slides %s", replays, ids(st))
	}
	// A retry with activate does not activate again.
	body := mcFollowUp("dbl", "s1")
	body["activate"] = true
	if _, o := owner.followUp(p.ID, body); !o.Replayed || o.Activated || o.Index != 1 {
		t.Fatalf("%+v", o)
	}
	// The same request id from another user is another request.
	if _, o := ed.followUp(p.ID, mcFollowUp("dbl", "s1")); o.Replayed || o.SlideID == outs[0].SlideID {
		t.Fatalf("other user: %+v", o)
	}
	// An editor deletes the inserted slide; a late retry does not bring
	// it back.
	cur := storedPres(t, e, p.ID)
	ed.patch(p.ID, collab.Patch{Deleted: []collab.Deletion{{ID: outs[0].SlideID, Base: cur.Collab.SlideStamp(outs[0].SlideID).Rev}}})
	if _, o := owner.followUp(p.ID, mcFollowUp("dbl", "s1")); !o.Replayed || o.Index != -1 || o.Slide != nil {
		t.Fatalf("retry after delete: %+v", o)
	}
	// After a restart (no session memory) the derived id still
	// recognises a retry of an insert that is in the deck.
	_, o := owner.followUp(p.ID, mcFollowUp("later", "s1"))
	e.lm.Discard(p.ID)
	if _, o2 := owner.followUp(p.ID, mcFollowUp("later", "s1")); !o2.Replayed || o2.SlideID != o.SlideID {
		t.Fatalf("after restart: %+v", o2)
	}
	if n := len(storedPres(t, e, p.ID).Slides); n != 5 {
		t.Fatalf("slides %d", n)
	}
}

func TestFollowUp_EdgeAnchorMovedOrDeleted(t *testing.T) {
	e, owner, ed, base := sharedEditors(t)
	// The editor moves s1 to the end after the console saw it first.
	ed.patch(base.ID, collab.Patch{Order: &collab.OrderPatch{Base: orderRev(base), IDs: []string{"s2", "s3", "s1"}}})
	body := mcFollowUp("m1", "s1")
	body["after_index"] = 0
	r, out := owner.followUp(base.ID, body)
	if r.code != 200 || out.Anchor != collab.AnchorMoved || out.Index != 3 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The editor deletes s2, the console's current slide: the question
	// goes last, and the answer says so.
	cur := storedPres(t, e, base.ID)
	ed.patch(base.ID, collab.Patch{Deleted: []collab.Deletion{{ID: "s2", Base: cur.Collab.SlideStamp("s2").Rev}}})
	r, out2 := owner.followUp(base.ID, mcFollowUp("m2", "s2"))
	if r.code != 200 || out2.Anchor != collab.AnchorMissing || out2.Index != 3 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if got := ids(storedPres(t, e, base.ID)); got != "s3,s1,"+out.SlideID+","+out2.SlideID {
		t.Fatalf("order %s", got)
	}
}

func TestFollowUp_SecurityRolesAndCSRF(t *testing.T) {
	e, _, _, p := sharedEditors(t)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	mod := e.user("mod@x.se", auth.RolePresenter)
	e.grant(p.ID, "mod@x.se", auth.ShareModerator)
	analyst := e.user("ana@x.se", auth.RoleAnalyst)
	e.grant(p.ID, "ana@x.se", auth.ShareEditor)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	for name, c := range map[string]*client{"viewer": viewer, "moderator": mod, "analyst editor": analyst, "stranger": stranger} {
		if r, _ := c.followUp(p.ID, mcFollowUp("x", "s1")); r.code != 404 {
			t.Errorf("%s: %d", name, r.code)
		}
	}
	// The moderator's own console routes do not offer it either.
	if r := mod.do("POST", "/api/v1/presentations/"+p.ID+"/qa", map[string]any{"action": "followup_insert"}); r.code == 200 {
		t.Error("moderator Q&A route accepted an insert")
	}
	csrf := e.client()
	csrf.do("POST", "/api/v1/auth/login", map[string]string{"email": "owner@x.se", "password": testPassword})
	if r := csrf.do("POST", followUpPath(p.ID), mcFollowUp("x", "s1")); r.code != 403 || r.errCode() != "csrf" {
		t.Fatalf("csrf: %d", r.code)
	}
	if n := len(storedPres(t, e, p.ID).Slides); n != 3 {
		t.Fatalf("unauthorised insert: %d slides", n)
	}
}

func TestFollowUp_MalformedAndLimits(t *testing.T) {
	e, owner, _, p := sharedEditors(t)
	opts := func(n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprint("Option ", i))
		}
		return out
	}
	cases := map[string]any{
		"bad request id": map[string]any{"request_id": "../x", "type": "open_text", "title": "Q"},
		"no request id":  map[string]any{"type": "open_text", "title": "Q"},
		"bad after":      map[string]any{"request_id": "a", "after": "no!", "type": "open_text", "title": "Q"},
		"wrong type":     map[string]any{"request_id": "a", "type": "word_cloud", "title": "Q"},
		"no title":       map[string]any{"request_id": "a", "type": "open_text", "title": "  "},
		"one option":     map[string]any{"request_id": "a", "type": "multiple_choice", "title": "Q", "options": opts(1)},
		"nine options":   map[string]any{"request_id": "a", "type": "multiple_choice", "title": "Q", "options": opts(9)},
		"empty option":   map[string]any{"request_id": "a", "type": "multiple_choice", "title": "Q", "options": []string{"A", " "}},
		"duplicate":      map[string]any{"request_id": "a", "type": "multiple_choice", "title": "Q", "options": []string{"Yes", "yes"}},
		"text options":   map[string]any{"request_id": "a", "type": "open_text", "title": "Q", "options": []string{"A", "B"}},
		"max entries":    map[string]any{"request_id": "a", "type": "open_text", "title": "Q", "max_entries": 11},
		"ai source":      map[string]any{"request_id": "a", "type": "open_text", "title": "Q", "ai": map[string]any{"source": "human"}},
		"unknown field":  map[string]any{"request_id": "a", "type": "open_text", "title": "Q", "slides": []any{}},
	}
	for name, body := range cases {
		if r := owner.do("POST", followUpPath(p.ID), body); r.code != 400 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	if r := owner.do("POST", followUpPath(p.ID), `{"request_id":"a","title":"`+strings.Repeat("x", 20000)+`"}`); r.code != 413 {
		t.Errorf("large body: %d", r.code)
	}
	// A full deck refuses another slide.
	full := collabDeck()
	for len(full.Slides) < model.MaxSlides {
		full.Slides = append(full.Slides, model.Slide{ID: fmt.Sprint("f", len(full.Slides)), Type: model.Content, Title: "x"})
	}
	fp := owner.createPres(full)
	if r, _ := owner.followUp(fp.ID, mcFollowUp("a", "s1")); r.code != 400 {
		t.Fatalf("full deck: %d", r.code)
	}
	if n := len(storedPres(t, e, p.ID).Slides); n != 3 {
		t.Fatalf("invalid insert stored: %d", n)
	}
}

func TestFollowUp_LogicAIAssistedIsAudited(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	deck := collabDeck()
	deck.Settings.Language = "sv"
	p := owner.createPres(deck)
	body := mcFollowUp("ai-1", "s3")
	body["ai"] = map[string]any{"source": "ai", "provider": "lan", "edited": true}
	r, out := owner.followUp(p.ID, body)
	if r.code != 200 || !strings.Contains(out.Slide.Notes, "AI") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	evs := aiAudits(t, e, "presentation.followup")
	if len(evs) != 1 {
		t.Fatalf("audit %d", len(evs))
	}
	var d map[string]any
	json.Unmarshal([]byte(evs[0].Detail), &d)
	if d["assisted_by"] != "ai" || d["ai_provider"] != "lan" || d["ai_edited"] != true || d["via"] != "console" {
		t.Fatalf("detail %v", d)
	}
	// A plain insert is not marked.
	owner.followUp(p.ID, mcFollowUp("plain", "s3"))
	evs = aiAudits(t, e, "presentation.followup")
	if len(evs) != 2 || strings.Contains(evs[0].Detail, "assisted_by") == strings.Contains(evs[1].Detail, "assisted_by") {
		t.Fatalf("audit %+v", evs)
	}
}

func TestFollowUp_LogicRemote(t *testing.T) {
	re := newRemoteEnv(t)
	tok := re.link.Token
	var info struct{ Allowed bool }
	if r := re.remote("GET", "/api/v1/remote/followup", tok, nil); r.code != 200 {
		t.Fatalf("info: %d", r.code)
	} else {
		r.json(t, &info)
	}
	if !info.Allowed {
		t.Fatal("owner's remote may not insert")
	}
	body := map[string]any{"request_id": "phone-1", "type": "open_text", "title": "Anything else?", "activate": true}
	r := re.remote("POST", "/api/v1/remote/followup", tok, body)
	var out followUpOut
	r.json(t, &out)
	if r.code != 200 || !out.Activated || out.Index != 1 || out.Live.Slide.ID != out.SlideID {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := re.remote("POST", "/api/v1/remote/followup", tok, body); r.code != 200 || !strings.Contains(string(r.body), `"replayed":true`) {
		t.Fatalf("retry: %d %s", r.code, r.body)
	}
	evs := aiAudits(t, re.env, "presentation.followup")
	if len(evs) != 1 || !strings.Contains(evs[0].Detail, `"via":"remote"`) {
		t.Fatalf("audit %+v", evs)
	}
	// Invalid links and bad input.
	if r := re.remote("POST", "/api/v1/remote/followup", tok+"x", body); r.code != 401 {
		t.Fatalf("bad token: %d", r.code)
	}
	if r := re.remote("POST", "/api/v1/remote/followup", tok, map[string]any{"request_id": "p2", "type": "quiz", "title": "x"}); r.code != 400 {
		t.Fatalf("bad type: %d", r.code)
	}
	// A moderator cannot even create a remote link.
	mod := re.user("mod@example.com", auth.RolePresenter)
	re.grant(re.pres.ID, "mod@example.com", auth.ShareModerator)
	if r := mod.do("POST", "/api/v1/presentations/"+re.pres.ID+"/remote", map[string]any{}); r.code != 404 {
		t.Fatalf("moderator remote link: %d", r.code)
	}
}

// The remote check needs edit rights as well as presenting.
func TestFollowUp_SecurityRemoteNeedsEditRights(t *testing.T) {
	re := newRemoteEnv(t)
	ctx := context.Background()
	owner, err := re.st.GetUserByEmail(ctx, "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	rc := &remoteCtx{pres: re.pres, user: owner}
	if !re.srv.remoteMayFollowUp(ctx, rc) {
		t.Fatal("owner refused")
	}
	analyst := *owner
	analyst.Role = auth.RoleAnalyst
	if re.srv.remoteMayFollowUp(ctx, &remoteCtx{pres: re.pres, user: &analyst}) {
		t.Fatal("a user who cannot edit may insert from the remote")
	}
	other := &store.User{ID: "someoneelse", Role: auth.RolePresenter}
	if re.srv.remoteMayFollowUp(ctx, &remoteCtx{pres: re.pres, user: other}) {
		t.Fatal("a stranger may insert from the remote")
	}
}

func TestAIFollowUps_LogicFocusedOnSlide(t *testing.T) {
	reply := `{"suggestions":[{"type":"word_cloud","title":"One word","rationale":"x"},{"type":"open_text","title":"Why Alpha?","rationale":"Digs into the winner."},{"type":"multiple_choice","title":"Alpha or Beta again?","options":["Alpha","Beta"],"rationale":"Checks the change."}]}`
	f := newFakeLLM(t, reply)
	e := newEnv(t, withAI(f))
	p := fillPrivacyDeck(t, e)
	path := "/api/v1/presentations/" + p.ID + "/ai/followups?slide=mc"
	r, out := aiCall(t, e.admin, "POST", path, nil)
	if r.code != 200 || out.AI.Source != "ai" || len(out.Suggestions) != 2 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	sent := f.sent()
	if !strings.Contains(sent, "Current question: Pick") || !strings.Contains(sent, "Alpha: 1 (100%)") || strings.Contains(sent, "Onboarding") ||
		strings.Contains(sent, "mentor") || strings.Contains(sent, `\"word_cloud\"`) {
		t.Fatalf("prompt: %s", sent)
	}
	// With qa=1 visible Q&A questions are added (never hidden ones).
	aiCall(t, e.admin, "POST", path+"&qa=1", nil)
	if sent := f.sent(); !strings.Contains(sent, "mentor") || strings.Contains(sent, "SECRET-HIDDEN") {
		t.Fatalf("qa prompt: %s", sent)
	}
	if r, _ := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/followups?slide=nope", nil); r.code != 404 {
		t.Fatalf("unknown slide: %d", r.code)
	}
	// The opt-out holds for the focused mode too.
	var cur model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Settings.AIOptOut = true
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur)
	hits := f.hits.Load()
	if _, out := aiCall(t, e.admin, "POST", path, nil); out.AI.Source != "fallback" || out.AI.Reason != "opted_out" || f.hits.Load() != hits {
		t.Fatalf("opt-out: %+v", out.AI)
	}
	for _, s := range out.Suggestions {
		if s["slide"].(map[string]any)["type"] == "word_cloud" {
			t.Fatal("word cloud suggested in focused mode")
		}
	}
}

// In cluster mode the insert is routed to the owner node like other
// presenter actions, and a retry through another node is still one insert.
func TestFollowUp_ClusterRoutedToOwner(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 3)
		a, b, cn := c.nodes[0], c.nodes[1], c.nodes[2]
		p := c.start(a)
		part := c.join(b, p.Code)
		body := map[string]any{"request_id": "cl-1", "after": "mc", "type": "open_text", "title": "Say more", "activate": true}
		r := c.client(b).do("POST", followUpPath(p.ID), body)
		var out followUpOut
		r.json(t, &out)
		if r.code != 200 || !out.Activated || out.Index != 1 {
			t.Fatalf("via b: %d %s", r.code, r.body)
		}
		if r := c.client(cn).do("POST", followUpPath(p.ID), body); r.code != 200 || !strings.Contains(string(r.body), `"replayed":true`) {
			t.Fatalf("retry via c: %d %s", r.code, r.body)
		}
		sess := a.lm.Loaded(p.ID)
		if sess == nil || len(sess.Presentation().Slides) != 6 || sess.State().SlideIndex != 1 {
			t.Fatal("owner session not updated")
		}
		if b.lm.Loaded(p.ID) != nil || cn.lm.Loaded(p.ID) != nil {
			t.Fatal("session loaded on an edge node")
		}
		if r := part.on(cn).respond(out.SlideID, model.Answer{Text: "more"}); r.code != 200 {
			t.Fatalf("answer via c: %d %s", r.code, r.body)
		}
		if st, _ := a.st.GetPresentation(context.Background(), p.ID); len(st.Slides) != 6 {
			t.Fatalf("stored %d", len(st.Slides))
		}
	})
}
