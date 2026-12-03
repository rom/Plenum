package server

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/catalogue"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// rehearsalDeck covers the main slide families, including v0.7 types.
func rehearsalDeck() *model.Presentation {
	p := quizDeck()
	p.Settings.QAEnabled, p.Settings.Reactions, p.Settings.Nicknames = true, true, true
	p.Slides = append(p.Slides,
		model.Slide{ID: "yn", Type: model.YesNo, Title: "Coffee?"},
		model.Slide{ID: "np", Type: model.NPS, Title: "Recommend?"},
		model.Slide{ID: "fb", Type: model.FillBlanks, Title: "Complete", Cloze: "I like ___ and ___."},
		model.Slide{ID: "ca", Type: model.Categorize, Title: "Sort", Categories: []model.Option{{ID: "f", Label: "Fruit"}, {ID: "v", Label: "Veg"}},
			Options: []model.Option{{ID: "t", Label: "Tomato"}, {ID: "c", Label: "Carrot"}}},
		model.Slide{ID: "ma", Type: model.Quiz, QuizKind: model.QuizMatch, Title: "Match", TimeLimit: 10,
			Options: []model.Option{{ID: "se", Label: "Sweden", Match: "Stockholm"}, {ID: "no", Label: "Norway", Match: "Oslo"}}},
		model.Slide{ID: "qa", Type: model.QA, Title: "Questions"},
	)
	return p
}

type runInfo struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Mode      live.Mode `json:"mode"`
	AllowJoin bool      `json:"allow_join"`
}

func (c *client) rehearse(pid string, body map[string]any) (runInfo, resp) {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+pid+"/rehearsals", body)
	var out runInfo
	if r.code == 201 {
		r.json(c.e.t, &out)
	}
	return out, r
}

// stepRehearsals advances every run's simulated audience by d (in 200ms
// steps of a clock that runs ahead of the real one).
func (e *env) stepRehearsals(d time.Duration) {
	b := e.srv.startedSandbox()
	now := time.Now()
	for el := time.Duration(0); el < d; el += 200 * time.Millisecond {
		b.Step(now.Add(el))
	}
}

// allText reads a response body, unpacking ZIP files (XLSX, PPTX, audit
// exports), so a marker can be searched for.
func allText(t *testing.T, b []byte) string {
	t.Helper()
	if !bytes.HasPrefix(b, []byte("PK")) {
		return string(b)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		x, _ := io.ReadAll(rc)
		rc.Close()
		sb.Write(x)
	}
	return sb.String()
}

func countRows(t *testing.T, e *env, table string) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+e.db+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRehearsal_SecurityIsolation is the key guarantee: after a rehearsal
// with many synthetic answers (and a real phone that joined it), no
// result, export, analytics, breakdown, catalogue, usage or DSAR path
// shows any of it, nothing is stored, and the audit log records that the
// rehearsal happened. A real session of the same presentation runs at the
// same time and keeps exactly its own data.
func TestRehearsal_SecurityIsolation(t *testing.T) {
	e := newEnv(t)
	const marker = "zqxrehearsalmarker"
	src := e.admin.createPres(quizDeck())
	it, r := e.admin.saveItem(src.ID, map[string]any{"slide_ids": []string{"qz"}})
	mustCode(t, r, 201, "save to catalogue")
	p := e.admin.createPres(rehearsalDeck())
	slides, r := e.admin.insert(p.ID, map[string]any{"id": it.ID})
	mustCode(t, r, 200, "insert")
	doc := *p
	doc.Slides = append(doc.Slides, slides...)
	r = e.admin.do("PUT", "/api/v1/presentations/"+p.ID, doc)
	mustCode(t, r, 200, "save deck")
	r.json(t, p)
	catSlide := p.Slides[len(p.Slides)-1].ID

	// A real session runs concurrently: one real answer.
	mustCode(t, e.admin.control(p.ID, live.Control{Action: "start"}), 200, "start real")
	realPhone := e.join(p.Code)
	mustCode(t, realPhone.respond("mc", model.Answer{Choices: []string{"b"}}), 200, "real answer")

	run, r := e.admin.rehearse(p.ID, map[string]any{"mode": "rehearsal", "participants": 60, "skill": 0.5, "seed": 42})
	mustCode(t, r, 201, "start rehearsal")
	if run.Code == p.Code || !strings.HasPrefix(run.Code, p.Code) || len(run.Code) != 12 || !run.AllowJoin {
		t.Fatalf("rehearsal code %+v", run)
	}
	base := "/api/v1/rehearsals/" + run.ID
	e.stepRehearsals(15 * time.Second)

	// A real phone joins the rehearsal and is told so.
	c := e.client()
	jr := c.do("POST", "/api/v1/join", map[string]string{"code": run.Code})
	mustCode(t, jr, 200, "join rehearsal")
	var j joinResponse
	jr.json(t, &j)
	if j.Rehearsal != live.ModeRehearsal {
		t.Fatalf("join response %+v", j)
	}
	c.headers[participantHeader] = j.Token
	phone := &participant{client: c, code: run.Code, token: j.Token, id: j.Participant}
	var pf live.ParticipantFrame
	phone.do("GET", "/api/v1/live/"+run.Code+"/state", nil).json(t, &pf)
	if pf.Rehearsal != live.ModeRehearsal {
		t.Fatalf("participant frame %+v", pf.Rehearsal)
	}
	// Its token is worthless in the real session and vice versa.
	if r := phone.do("GET", "/api/v1/live/"+p.Code+"/me", nil); r.code != 401 {
		t.Fatalf("rehearsal token in real session: %d", r.code)
	}
	if r := realPhone.do("GET", "/api/v1/live/"+run.Code+"/me", nil); r.code != 401 {
		t.Fatalf("real token in rehearsal: %d", r.code)
	}
	mustCode(t, phone.do("POST", "/api/v1/live/"+run.Code+"/nickname", map[string]string{"nickname": marker}), 200, "nick")
	mustCode(t, phone.do("POST", "/api/v1/live/"+run.Code+"/questions", map[string]any{"text": "Question " + marker}), 201, "ask")
	if r := phone.do("GET", "/api/v1/live/"+run.Code+"/export", nil); r.code != 404 {
		t.Fatalf("participant export in rehearsal: %d", r.code)
	}

	// The presenter walks through every slide.
	for i, sl := range p.Slides {
		mustCode(t, e.admin.do("POST", base+"/live", live.Control{Action: "goto", Index: i}), 200, "goto")
		switch sl.ID {
		case "mc":
			mustCode(t, phone.respond("mc", model.Answer{Choices: []string{"a"}}), 200, "phone mc")
		case "ot":
			mustCode(t, phone.respond("ot", model.Answer{Text: "Open " + marker}), 200, "phone ot")
		case "wc":
			mustCode(t, phone.respond("wc", model.Answer{Words: []string{marker}}), 200, "phone wc")
		}
		e.stepRehearsals(20 * time.Second)
	}
	var snap live.PresenterFrame
	live1 := e.admin.do("GET", base+"/live", nil)
	if !strings.Contains(string(live1.body), marker) {
		t.Fatal("positive control: the marker should be visible in the running rehearsal")
	}
	live1.json(t, &snap)
	if snap.Rehearsal == nil || snap.Rehearsal.Joined != 60 || snap.Participants != 61 {
		t.Fatalf("rehearsal snapshot %+v participants %d", snap.Rehearsal, snap.Participants)
	}
	if snap.ID == p.ID {
		t.Fatal("rehearsal keyed like the real session")
	}
	// The real session is untouched while the rehearsal runs.
	var realSnap live.PresenterFrame
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &realSnap)
	if realSnap.Participants != 1 || realSnap.Respondents["mc"] != 1 || realSnap.Rehearsal != nil || len(realSnap.Questions) != 0 {
		t.Fatalf("real session polluted: %d participants, %v", realSnap.Participants, realSnap.Respondents)
	}

	// End: the summary, then nothing.
	var sum live.Summary
	r = e.admin.do("DELETE", base, nil)
	mustCode(t, r, 200, "end")
	r.json(t, &sum)
	if sum.Stats.Answers < 300 || sum.Synthetic != 60 || sum.RealParticipants != 1 || len(sum.Slides) != len(p.Slides) || len(sum.Busiest) == 0 {
		t.Fatalf("summary %+v", sum)
	}
	mustCode(t, e.admin.do("GET", base+"/live", nil), 404, "ended run")
	mustCode(t, phone.do("GET", "/api/v1/live/"+run.Code+"/state", nil), 404, "ended code")
	e.lm.Flush()

	// Nothing of the rehearsal reached the database.
	for table, want := range map[string]int{"responses": 1, "text_entries": 0, "qa_questions": 0, "qa_votes": 0, "participants": 1} {
		if n := countRows(t, e, table); n != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	if n := countRows(t, e, "answer_keys"); n > 1 {
		t.Errorf("answer_keys: %d rows", n)
	}

	pb := "/api/v1/presentations/" + p.ID
	check := func(path string, method string, body any) string {
		t.Helper()
		r := e.admin.do(method, path, body)
		if r.code != 200 {
			t.Fatalf("%s: %d %s", path, r.code, r.body)
		}
		txt := allText(t, r.body)
		if strings.Contains(strings.ToLower(txt), marker) {
			t.Fatalf("%s shows rehearsal data", path)
		}
		// The run id may only appear in audit records ("it happened").
		if !strings.Contains(path, "export") || strings.Contains(path, "results") || strings.Contains(path, "insights") {
			if strings.Contains(txt, run.ID) {
				t.Fatalf("%s mentions the run", path)
			}
		}
		return txt
	}
	// Results API: exactly the one real answer.
	var res struct {
		Slides []slideResults `json:"slides"`
	}
	e.admin.do("GET", pb+"/results", nil).json(t, &res)
	for _, sr := range res.Slides {
		want := 0
		if sr.Slide.ID == "mc" {
			want = 1
		}
		if sr.Results != nil && sr.Results.Respondents != want {
			t.Fatalf("results %s: %d respondents", sr.Slide.ID, sr.Results.Respondents)
		}
	}
	check(pb+"/results", "GET", nil)
	for _, f := range []string{"csv", "xlsx", "pdf", "pptx", "md"} {
		check(pb+"/results/export/"+f, "GET", nil)
	}
	check(pb+"/analytics", "GET", nil)
	check(pb+"/insights", "GET", nil)
	check(pb+"/insights/export/csv", "GET", nil)
	check(pb+"/breakdown/options", "GET", nil)
	check(pb+"/qa/followup", "GET", nil)
	check(pb+"/reports/build", "POST", map[string]any{"format": "md", "sections": []string{"summary", "questions", "quiz", "qa", "themes"}})
	// Catalogue statistics: only the real session counts (nobody answered
	// the catalogue slide there).
	var cs struct {
		Stats catalogue.Stats `json:"stats"`
	}
	e.admin.do("GET", "/api/v1/catalogue/"+it.ID+"/stats", nil).json(t, &cs)
	if cs.Stats.Responses != 0 {
		t.Fatalf("catalogue stats count rehearsal answers on %s: %+v", catSlide, cs.Stats)
	}
	// Usage dashboard: one session with one participant.
	var u usageReport
	e.admin.do("GET", "/api/v1/admin/usage?interval=day", nil).json(t, &u)
	parts := 0
	for _, row := range u.Totals {
		parts += row.Participants
	}
	if parts > 1 {
		t.Fatalf("usage counts rehearsal participants: %+v", u.Totals)
	}
	// DSAR exports.
	check("/api/v1/account/export", "GET", nil)
	// The audit export records the rehearsal, nothing of its content.
	audit := check("/api/v1/admin/audit/export", "GET", nil)
	if !strings.Contains(audit, "rehearsal.start") || !strings.Contains(audit, "rehearsal.end") {
		t.Fatal("audit log does not record the rehearsal")
	}
}

func TestRehearsal_SecurityPermissions(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Rehearsal.StartsPerHour = 4 })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(rehearsalDeck())
	pb := "/api/v1/presentations/" + p.ID
	for email, role := range map[string]string{"viewer@x.se": "viewer", "mod@x.se": "moderator", "editor@x.se": "editor"} {
		e.user(email, auth.RolePresenter)
		if r := owner.do("POST", pb+"/access", map[string]any{"email": email, "role": role}); r.code != 201 && r.code != 200 {
			t.Fatalf("share %s: %d %s", role, r.code, r.body)
		}
	}
	login := func(email string) *client {
		c := e.client()
		mustCode(t, c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword}), 200, "login")
		c.refreshCSRF()
		return c
	}
	viewer, mod, editor := login("viewer@x.se"), login("mod@x.se"), login("editor@x.se")
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	for name, c := range map[string]*client{"viewer": viewer, "moderator": mod, "stranger": stranger} {
		for _, mode := range []string{"rehearsal", "demo"} {
			if _, r := c.rehearse(p.ID, map[string]any{"mode": mode}); r.code != 404 {
				t.Errorf("%s may start a %s: %d", name, mode, r.code)
			}
		}
	}
	anon := e.client()
	if _, r := anon.rehearse(p.ID, map[string]any{}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	// Editors and owners may (they can present).
	run, r := editor.rehearse(p.ID, map[string]any{"mode": "demo", "participants": 5, "allow_join": false})
	mustCode(t, r, 201, "editor demo")
	if run.Mode != live.ModeDemo || run.AllowJoin {
		t.Fatalf("%+v", run)
	}
	// Phones cannot join a run that does not allow it.
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": run.Code}); r.code != 404 {
		t.Fatalf("join closed run: %d", r.code)
	}
	// Only the person who started a run can drive it.
	rb := "/api/v1/rehearsals/" + run.ID
	for name, c := range map[string]*client{"owner": owner, "viewer": viewer, "moderator": mod, "stranger": stranger, "anonymous": anon} {
		for _, req := range [][2]string{{"GET", rb + "/live"}, {"POST", rb + "/live"}, {"POST", rb + "/sim"}, {"DELETE", rb}, {"GET", rb + "/live/stream"}} {
			var body any
			if req[0] == "POST" {
				body = map[string]any{"action": "next"}
			}
			if r := c.do(req[0], req[1], body); r.code != 404 && r.code != 401 {
				t.Errorf("%s %s %s: %d", name, req[0], req[1], r.code)
			}
		}
	}
	var mine []rehearsalInfo
	editor.do("GET", "/api/v1/rehearsals", nil).json(t, &mine)
	var others []rehearsalInfo
	owner.do("GET", "/api/v1/rehearsals", nil).json(t, &others)
	if len(mine) != 1 || len(others) != 0 {
		t.Fatalf("lists: %d / %d", len(mine), len(others))
	}
	// Losing the present right ends access to a running run.
	mustCode(t, owner.do("PUT", pb+"/access/"+userID(t, e, "editor@x.se"), map[string]any{"role": "viewer"}), 200, "downgrade")
	mustCode(t, editor.do("GET", rb+"/live", nil), 404, "downgraded editor")
	mustCode(t, owner.do("PUT", pb+"/access/"+userID(t, e, "editor@x.se"), map[string]any{"role": "editor"}), 200, "upgrade")

	// Simulator controls, projector and Q&A moderation work on the copy.
	var f live.PresenterFrame
	editor.do("POST", rb+"/sim", map[string]any{"paused": true, "speed": 4}).json(t, &f)
	if !f.Rehearsal.Paused || f.Rehearsal.Speed != 4 {
		t.Fatalf("sim %+v", f.Rehearsal)
	}
	mustCode(t, editor.do("POST", rb+"/sim", map[string]any{"speed": 50}), 400, "speed")
	mustCode(t, editor.do("POST", rb+"/sim", "{"), 400, "bad json")
	editor.do("POST", rb+"/projector", map[string]any{"enabled": true, "scale": 120}).json(t, &f)
	if !f.Settings.ProjectorMode || f.Settings.ProjectorScale != 120 {
		t.Fatal("projector")
	}
	mustCode(t, editor.do("POST", rb+"/projector", map[string]any{"scale": 999}), 400, "scale")
	mustCode(t, editor.do("POST", rb+"/projector", map[string]any{}), 400, "projector without changes")
	var real model.Presentation
	owner.do("GET", pb, nil).json(t, &real)
	if real.Settings.ProjectorMode {
		t.Fatal("rehearsal projector changed the real presentation")
	}
	mustCode(t, editor.do("POST", rb+"/qa", map[string]any{"action": "label_create", "name": "Later"}), 200, "qa label")
	mustCode(t, editor.do("POST", rb+"/qa", map[string]any{"action": "assign", "target": "x"}), 400, "qa assign")
	mustCode(t, editor.do("POST", rb+"/live", map[string]any{"action": "nope"}), 400, "bad control")

	// Admin can turn demo mode off; rehearsals still work.
	var st map[string]any
	editor.do("GET", "/api/v1/rehearsal", nil).json(t, &st)
	if st["demo_enabled"] != true || st["enabled"] != true {
		t.Fatalf("settings %v", st)
	}
	mustCode(t, owner.do("PUT", "/api/v1/admin/rehearsal/settings", map[string]any{"demo_enabled": false}), 403, "non-admin")
	mustCode(t, e.admin.do("PUT", "/api/v1/admin/rehearsal/settings", map[string]any{"demo_enabled": false}), 200, "admin")
	mustCode(t, e.admin.do("PUT", "/api/v1/admin/rehearsal/settings", "{"), 400, "bad json")
	e.admin.do("GET", "/api/v1/admin/rehearsal/settings", nil).json(t, &st)
	if st["demo_enabled"] != false {
		t.Fatal("demo setting")
	}
	if _, r := owner.rehearse(p.ID, map[string]any{"mode": "demo"}); r.code != 403 || r.errCode() != "demo_disabled" {
		t.Fatalf("demo disabled: %d %s", r.code, r.body)
	}
	// Validation.
	for _, body := range []map[string]any{{"mode": "live"}, {"participants": -1}, {"participants": 100000}, {"skill": 2}, {"speed": 0.1}} {
		if _, r := owner.rehearse(p.ID, body); r.code != 400 {
			t.Errorf("%v: %d", body, r.code)
		}
	}
	// Rate limit on starting runs (4 per hour, burst 1).
	codes := []int{}
	for i := 0; i < 3; i++ {
		_, r := owner.rehearse(p.ID, map[string]any{"participants": 1})
		codes = append(codes, r.code)
	}
	if codes[len(codes)-1] != 429 {
		t.Fatalf("rate limit: %v", codes)
	}
	// Ending.
	mustCode(t, editor.do("DELETE", rb, nil), 200, "end")
	mustCode(t, editor.do("DELETE", rb, nil), 404, "end twice")
	audit := e.admin.do("GET", "/api/v1/admin/audit?action=rehearsal.start", nil)
	if !strings.Contains(string(audit.body), "rehearsal.start") {
		t.Fatalf("audit %s", audit.body)
	}
}

func userID(t *testing.T, e *env, email string) string {
	t.Helper()
	u, err := e.st.GetUserByEmail(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestRehearsal_BoundaryLimits(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Rehearsal.MaxSyntheticPerRun = 10
		c.Rehearsal.MaxSyntheticPerServer = 15
		c.Rehearsal.StartsPerHour = 0
	})
	p := e.admin.createPres(rehearsalDeck())
	_, r := e.admin.rehearse(p.ID, map[string]any{"participants": 10})
	mustCode(t, r, 201, "first")
	if _, r = e.admin.rehearse(p.ID, map[string]any{"participants": 10}); r.code != 503 || r.errCode() != "rehearsal_busy" {
		t.Fatalf("server cap: %d %s", r.code, r.body)
	}
	if _, r = e.admin.rehearse(p.ID, map[string]any{"participants": 11}); r.code != 400 {
		t.Fatalf("per run cap: %d", r.code)
	}
	run, r := e.admin.rehearse(p.ID, map[string]any{"participants": 5})
	mustCode(t, r, 201, "fits")
	// Deleting the presentation ends the run on next access.
	mustCode(t, e.admin.do("DELETE", "/api/v1/presentations/"+p.ID, nil), 204, "delete")
	mustCode(t, e.admin.do("GET", "/api/v1/rehearsals/"+run.ID+"/live", nil), 404, "deleted presentation")

	off := newEnv(t, func(c *config.Config) { c.Rehearsal.Enabled = false })
	q := off.admin.createPres(rehearsalDeck())
	if _, r := off.admin.rehearse(q.ID, nil); r.code != 403 || r.errCode() != "rehearsal_disabled" {
		t.Fatalf("disabled: %d %s", r.code, r.body)
	}
	var st map[string]any
	off.admin.do("GET", "/api/v1/rehearsal", nil).json(t, &st)
	if st["enabled"] != false || st["demo_enabled"] != false {
		t.Fatalf("%v", st)
	}
}

// firstFrame opens an SSE stream with c and returns its first data line
// (or the status code when the stream is refused).
func firstFrame(t *testing.T, c *client, path string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", c.e.ts.URL+path, nil)
	res, err := c.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", res.StatusCode
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if line := sc.Text(); strings.HasPrefix(line, "data: ") {
			return line, 200
		}
	}
	t.Fatal("no frame")
	return "", 0
}

func TestRehearsal_Streams(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(rehearsalDeck())
	run, r := e.admin.rehearse(p.ID, map[string]any{"participants": 3, "seed": 1})
	mustCode(t, r, 201, "start")
	if f, _ := firstFrame(t, e.admin, "/api/v1/rehearsals/"+run.ID+"/live/stream"); !strings.Contains(f, `"rehearsal":{"mode":"rehearsal"`) {
		t.Fatalf("presenter frame %s", f)
	}
	ph := e.join(run.Code)
	if f, _ := firstFrame(t, ph.client, "/api/v1/live/"+run.Code+"/stream?t="+url.QueryEscape(ph.token)); !strings.Contains(f, `"rehearsal":"rehearsal"`) {
		t.Fatalf("phone frame %s", f)
	}
	if _, code := firstFrame(t, e.client(), "/api/v1/live/"+run.Code+"/stream"); code != 401 {
		t.Fatalf("stream without token: %d", code)
	}
	if _, code := firstFrame(t, e.client(), "/api/v1/rehearsals/"+run.ID+"/live/stream"); code != 401 {
		t.Fatalf("anonymous presenter stream: %d", code)
	}
}

func TestRehearsal_WebSocketAndBadInput(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(rehearsalDeck())
	run, r := e.admin.rehearse(p.ID, map[string]any{"participants": 5, "seed": 3})
	mustCode(t, r, 201, "start")
	path := "/api/v1/rehearsals/" + run.ID + "/live/ws"
	ws, code := e.dialWS(path, nil, e.admin.hc)
	if code != 101 {
		t.Fatalf("presenter ws: %d", code)
	}
	if f := readFrame(t, ws, "presenter"); f["rehearsal"] == nil {
		t.Fatalf("ws frame without rehearsal: %v", f)
	}
	if _, code := e.dialWS(path, nil, nil); code != 401 {
		t.Fatalf("anonymous ws: %d", code)
	}
	other := e.user("other-ws@x.se", auth.RolePresenter)
	if _, code := e.dialWS(path, nil, other.hc); code != 404 {
		t.Fatalf("stranger ws: %d", code)
	}
	base := "/api/v1/rehearsals/" + run.ID
	for _, c := range []struct {
		path string
		body any
		want int
	}{
		{base + "/live", map[string]any{"action": "explode"}, 400},
		{base + "/live", "not an object", 400},
		{base + "/projector", map[string]any{"scale": 10}, 400},
		{base + "/projector", "x", 400},
		{base + "/qa", map[string]any{"action": "assign", "target": "q"}, 400},
		{base + "/qa", map[string]any{"action": "delete", "target": "missing"}, 404},
		{base + "/qa", "x", 400},
		{base + "/sim", "x", 400},
	} {
		if r := e.admin.do("POST", c.path, c.body); r.code != c.want {
			t.Errorf("%s %v: %d %s", c.path, c.body, r.code, r.body)
		}
	}
	// Ending a run another user started is not possible; the starter can.
	mustCode(t, other.do("DELETE", base, nil), 404, "stranger end")
	mustCode(t, e.admin.do("DELETE", base, nil), 200, "end")
	mustCode(t, e.admin.do("GET", base+"/live", nil), 404, "after end")
}
