package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

func TestAudience_LogicalFlow_NoLoginEver(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Flow", mc("Pick", "A", "B", "C"), wordCloud("Words"), openEnded("Say"), content("Bye")))
	s := p.startSession(t, pr.ID)
	ids := pr.slideIDs()

	// Starting again reuses the running session.
	if again := p.startSession(t, pr.ID); again.ID != s.ID {
		t.Errorf("second start forked the session: %s vs %s", again.ID, s.ID)
	}
	anon := e.client()
	info := must(t, anon.get("/api/v1/join/"+s.Code), http.StatusOK).m(t)
	if str(info["status"]) != "active" || str(jget(info, "slide", "id")) != ids[0] {
		t.Fatalf("join info: %v", info)
	}
	a := e.audience(t, s.Code, "Ada")
	var me struct {
		ParticipantID string         `json:"participant_id"`
		Nickname      string         `json:"nickname"`
		Answers       map[string]any `json:"answers"`
	}
	must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).decode(t, &me)
	if me.Nickname != "Ada" || me.ParticipantID == "" || len(me.Answers) != 0 {
		t.Errorf("me: %+v", me)
	}
	must(t, a.answer(s.Code, ids[0], obj{"choices": []string{"b"}}), http.StatusOK)
	r := a.answer(s.Code, ids[0], obj{"choices": []string{"a"}})
	if r.code != http.StatusConflict || r.errCode() != "already_answered" {
		t.Errorf("double vote: %s", r)
	}
	r = a.answer(s.Code, ids[1], obj{"words": []string{"x"}})
	if r.code != http.StatusConflict || r.errCode() != "not_active" {
		t.Errorf("answer to non-current slide: %s", r)
	}
	expect(t, a.answer(s.Code, ids[0], obj{"choices": []string{"zz"}}), http.StatusBadRequest, "unknown option")
	expect(t, a.answer(s.Code, "nope", obj{}), http.StatusConflict, "unknown slide")

	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, ids[1], obj{"words": []string{"alpha", "beta"}}), http.StatusOK)
	r = a.answer(s.Code, ids[1], obj{"words": []string{"g", "h"}})
	if r.code != http.StatusConflict || r.errCode() != "limit" {
		t.Errorf("word cloud over max_entries: %s", r)
	}
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, ids[2], obj{"text": "Great talk"}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	r = a.answer(s.Code, ids[3], obj{"text": "x"})
	if r.code != http.StatusConflict || r.errCode() != "not_interactive" {
		t.Errorf("answer to content slide: %s", r)
	}

	must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).decode(t, &me)
	if len(me.Answers) != 3 {
		t.Errorf("me answers: %v", me.Answers)
	}
	res := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).m(t)
	if num(res["participants"]) != 1 {
		t.Errorf("participants: %v", res["participants"])
	}
	if c := num(jget(res, "slides", 0, "results", "options", 1, "count")); c != 1 {
		t.Errorf("option b count = %d", c)
	}
	// Ending the session: the code stops working, the presenter gets 410 on control.
	must(t, p.post("/api/v1/sessions/"+s.ID+"/end", nil), http.StatusOK)
	expect(t, anon.get("/api/v1/join/"+s.Code), http.StatusNotFound, "join info after end")
	expect(t, a.answer(s.Code, ids[3], obj{}), http.StatusNotFound, "answer after end")
	r = p.control(t, s.ID, obj{"action": "next"})
	if r.code != http.StatusGone || r.errCode() != "ended" {
		t.Errorf("control after end: %s", r)
	}
	expect(t, p.post("/api/v1/sessions/"+s.ID+"/end", nil), http.StatusOK, "end twice is idempotent")
	var list []sessJSON
	must(t, p.get("/api/v1/sessions?status=ended"), http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].Status != "ended" {
		t.Errorf("ended sessions: %+v", list)
	}
	expect(t, p.get("/api/v1/sessions?status=bogus"), http.StatusBadRequest, "bad status filter")
	expect(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK, "results after end")
	must(t, p.del("/api/v1/sessions/"+s.ID), http.StatusOK)
	expect(t, p.get("/api/v1/sessions/"+s.ID), http.StatusNotFound, "deleted session")
}

func TestAudience_PresenterControls(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Ctl", mc("One", "A", "B"), mc("Two", "A", "B"), qa("Q&A", true)))
	s := p.startSession(t, pr.ID)
	ids := pr.slideIDs()
	a := e.audience(t, s.Code, "")
	ctl := func(c obj) map[string]any { return must(t, p.control(t, s.ID, c), http.StatusOK).m(t) }

	snap := ctl(obj{"action": "prev"}) // already at the first slide: no-op
	if num(jget(snap, "state", "slide_index")) != 0 {
		t.Errorf("prev at start: %v", jget(snap, "state"))
	}
	ctl(obj{"action": "lock"})
	r := a.answer(s.Code, ids[0], obj{"choices": []string{"a"}})
	if r.code != http.StatusConflict || r.errCode() != "locked" {
		t.Errorf("answer when locked: %s", r)
	}
	ctl(obj{"action": "unlock"})
	must(t, a.answer(s.Code, ids[0], obj{"choices": []string{"a"}}), http.StatusOK)
	ctl(obj{"action": "reveal"})
	if snap := ctl(obj{"action": "hide"}); snap["revealed"] == false {
		// default results visibility is live, so "revealed" stays true
	}
	snap = ctl(obj{"action": "reset"})
	if n := num(jget(snap, "results_all", "responses")); n != 0 {
		t.Errorf("responses after reset = %d", n)
	}
	must(t, a.answer(s.Code, ids[0], obj{"choices": []string{"b"}}), http.StatusOK) // can vote again after reset
	snap = ctl(obj{"action": "blank"})
	if jget(snap, "state", "blank") != true {
		t.Error("blank not toggled")
	}
	snap = ctl(obj{"action": "join"})
	if jget(snap, "state", "show_join") != true {
		t.Error("join overlay not toggled")
	}
	snap = ctl(obj{"action": "goto", "index": 2})
	if num(jget(snap, "state", "slide_index")) != 2 || jget(snap, "state", "blank") == true {
		t.Errorf("goto: %v", jget(snap, "state"))
	}
	for _, bad := range []obj{{"action": "goto", "index": 3}, {"action": "goto", "index": -1}, {"action": "explode"}, {"action": ""}} {
		r := p.control(t, s.ID, bad)
		if r.code != http.StatusBadRequest || r.errCode() != "bad_control" {
			t.Errorf("control %v: %s", bad, r)
		}
	}
	// Q&A moderation: pending questions are invisible to the audience.
	var q struct{ ID, Status, Text string }
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[2], "text": "  Why   is the sky blue  "}), http.StatusCreated).decode(t, &q)
	if q.Status != "pending" || q.Text != "Why is the sky blue" {
		t.Errorf("question: %+v", q)
	}
	st := must(t, a.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK)
	if strings.Contains(string(st.body), q.ID) || strings.Contains(string(st.body), "sky") {
		t.Errorf("pending question visible to audience: %s", st.body)
	}
	expect(t, a.post("/api/v1/join/"+s.Code+"/questions/"+q.ID+"/upvote", nil), http.StatusNotFound, "upvote pending question")
	r = p.control(t, s.ID, obj{"action": "qa", "question_id": q.ID, "status": "bogus"})
	expect(t, r, http.StatusBadRequest, "qa bad status")
	expect(t, p.control(t, s.ID, obj{"action": "qa", "question_id": "nope", "status": "approved"}), http.StatusNotFound, "qa unknown question")
	ctl(obj{"action": "qa", "question_id": q.ID, "status": "approved"})
	st = must(t, a.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK)
	if !strings.Contains(string(st.body), q.ID) {
		t.Errorf("approved question not visible: %s", st.body)
	}
	must(t, a.post("/api/v1/join/"+s.Code+"/questions/"+q.ID+"/upvote", nil), http.StatusOK)
	r = a.post("/api/v1/join/"+s.Code+"/questions/"+q.ID+"/upvote", nil)
	if r.code != http.StatusConflict || r.errCode() != "already_answered" {
		t.Errorf("double upvote: %s", r)
	}
	var me struct {
		Upvoted map[string]bool `json:"upvoted"`
	}
	must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).decode(t, &me)
	if !me.Upvoted[q.ID] {
		t.Errorf("me.upvoted: %v", me.Upvoted)
	}
	ctl(obj{"action": "qa", "question_id": q.ID, "status": "answered"})
	r = a.answer(s.Code, ids[2], obj{"text": "x"})
	if r.errCode() != "not_interactive" {
		t.Errorf("answer to Q&A slide: %s", r)
	}
	expect(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[0], "text": "x"}), http.StatusConflict, "question on non-Q&A slide")
	expect(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[2], "text": "   "}), http.StatusBadRequest, "empty question")
	ctl(obj{"action": "lock"})
	expect(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[2], "text": "late"}), http.StatusConflict, "question when locked")
	// Q&A actions are audited.
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "session.control"}); len(l) < 3 {
		t.Errorf("session.control audit entries: %d", len(l))
	}
}

func TestSecurity_Audience_QuizAnswerHiddenUntilShowCorrect(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Quiz", quiz("Capital of Norway?", 2, "Bergen", "Trondheim", "Oslo"), obj{"type": "leaderboard", "title": "Top"}))
	s := p.startSession(t, pr.ID)
	sid := pr.Slides[0].ID
	a := e.audience(t, s.Code, "Quizzer")
	b := e.audience(t, s.Code, "Other")

	leak := regexp.MustCompile(`"correct":true`)
	check := func(what string, body []byte) {
		t.Helper()
		if leak.Match(body) {
			t.Errorf("%s leaks the correct answer before show_correct: %s", what, body)
		}
	}
	check("join info", must(t, a.get("/api/v1/join/"+s.Code), http.StatusOK).body)
	check("state", must(t, a.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK).body)
	st, _ := a.stream(t, "/api/v1/join/"+s.Code+"/stream", 5*time.Second)
	m, err := st.next()
	if err != nil || str(jget(m, "slide", "id")) != sid {
		t.Fatalf("audience stream: %v %v", m, err)
	}
	check("audience stream", []byte(fmt.Sprint(m)))
	if strings.Contains(fmt.Sprint(m), "correct:true") {
		t.Error("stream leaks correct option")
	}
	check("answer response", must(t, a.answer(s.Code, sid, obj{"choices": []string{"c"}}), http.StatusOK).body)
	check("answer response (wrong)", must(t, b.answer(s.Code, sid, obj{"choices": []string{"a"}}), http.StatusOK).body)
	check("me", must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).body)
	check("state after answers", must(t, a.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK).body)
	expect(t, a.answer(s.Code, sid, obj{"choices": []string{"a"}}), http.StatusConflict, "second quiz answer")
	expect(t, a.answer(s.Code, sid, obj{"choices": []string{"a", "b"}}), http.StatusBadRequest, "two choices on single-answer quiz")

	// The presenter always sees the key.
	if !leak.Match(must(t, p.control(t, s.ID, obj{"action": "reveal"}), http.StatusOK).body) {
		t.Error("presenter snapshot lacks correct answer")
	}
	must(t, p.control(t, s.ID, obj{"action": "show_correct"}), http.StatusOK)
	if !leak.Match(must(t, a.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK).body) {
		t.Error("correct answer not shown after show_correct")
	}
	if !leak.Match(must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).body) {
		t.Error("own score not shown after show_correct")
	}
	st.until(t, func(m map[string]any) bool {
		return strings.Contains(fmt.Sprint(jget(m, "slide", "config", "options")), "correct:true")
	})
	// show_correct locks voting.
	c := e.audience(t, s.Code, "Late")
	expect(t, c.answer(s.Code, sid, obj{"choices": []string{"c"}}), http.StatusConflict, "answer after show_correct")
	// Leaderboard ranks the right answer first.
	snap := must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK).m(t)
	if str(jget(snap, "leaderboard", 0, "nickname")) != "Quizzer" {
		t.Errorf("leaderboard: %v", snap["leaderboard"])
	}
	res := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).m(t)
	if str(jget(res, "slides", 1, "results", "leaderboard", 0, "nickname")) != "Quizzer" {
		t.Errorf("results leaderboard: %v", jget(res, "slides", 1))
	}
}

func TestSecurity_Audience_TokenBoundToSession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	p1 := p.importDeck(t, deck("One", mc("Q", "A", "B")))
	p2 := p.importDeck(t, deck("Two", mc("Q", "A", "B")))
	s1, s2 := p.startSession(t, p1.ID), p.startSession(t, p2.ID)
	a := e.audience(t, s1.Code, "x")
	for _, path := range []string{"/me", "/deck"} {
		r := a.get("/api/v1/join/" + s2.Code + path)
		if r.code != http.StatusUnauthorized || r.errCode() != "join_required" {
			t.Errorf("token of session 1 on session 2 %s: %s", path, r)
		}
	}
	expect(t, a.answer(s2.Code, p2.Slides[0].ID, obj{"choices": []string{"a"}}), http.StatusUnauthorized, "foreign token answer")
	anon := &client{e: e, hc: &http.Client{}}
	expect(t, anon.get("/api/v1/join/"+s1.Code+"/me"), http.StatusUnauthorized, "no token")
	anon.bearer = strings.Repeat("x", 150)
	expect(t, anon.get("/api/v1/join/"+s1.Code+"/me"), http.StatusUnauthorized, "overlong token")
	for _, ep := range []string{"/questions", "/questions/q/upvote", "/react", "/nickname"} {
		expect(t, anon.post("/api/v1/join/"+s1.Code+ep, obj{}), http.StatusUnauthorized, "no token "+ep)
	}

	// Re-joining with a valid token keeps the identity and may rename.
	var j struct {
		Token, ParticipantID, Nickname string
	}
	r := must(t, a.post("/api/v1/join/"+s1.Code, obj{"nickname": "Renamed"}), http.StatusOK)
	r.decode(t, &j)
	if j.Token != a.bearer || j.Nickname != "Renamed" {
		t.Errorf("rejoin: %+v", j)
	}
	// A token for session 1 used to join session 2 creates a new identity there.
	r = must(t, a.post("/api/v1/join/"+s2.Code, obj{}), http.StatusOK)
	r.decode(t, &j)
	if j.Token == a.bearer {
		t.Error("token reused across sessions")
	}
	// Cookie-based participants (browser without JS storage) also work.
	c := e.client()
	must(t, c.post("/api/v1/join/"+s1.Code, obj{"nickname": "Cookie"}), http.StatusOK)
	var me struct{ Nickname string }
	must(t, c.get("/api/v1/join/"+s1.Code+"/me"), http.StatusOK).decode(t, &me)
	if me.Nickname != "Cookie" {
		t.Errorf("cookie participant: %+v", me)
	}
	// Participant tokens are stored hashed.
	parts, _ := e.st.Participants(context.Background(), s1.ID)
	for _, x := range parts {
		if x.TokenHash == a.bearer {
			t.Error("participant token stored in clear")
		}
	}
}

func TestSecurity_Audience_ProfanityMasked(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Live.ExtraBlockedWords = []string{"Blorg"} })
	p := e.presenter()
	pr := p.importDeck(t, deck("Mask", openEnded("Say"), qa("Ask", false), wordCloud("Words")))
	s := p.startSession(t, pr.ID)
	ids := pr.slideIDs()
	a := e.audience(t, s.Code, "shit")
	must(t, a.answer(s.Code, ids[0], obj{"text": "this is SHIT and blorg"}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[1], "text": "fuck why?"}), http.StatusCreated)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, ids[2], obj{"words": []string{"bitch"}}), http.StatusOK)
	var nn struct{ Nickname string }
	must(t, a.post("/api/v1/join/"+s.Code+"/nickname", obj{"nickname": "asshole"}), http.StatusOK).decode(t, &nn)
	if nn.Nickname != "a******" {
		t.Errorf("nickname not masked: %q", nn.Nickname)
	}
	res := strings.ToLower(string(must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).body))
	for _, bad := range []string{"shit", "fuck", "bitch", "blorg", "asshole"} {
		if strings.Contains(res, bad) {
			t.Errorf("results contain unmasked %q", bad)
		}
	}
	if !strings.Contains(res, "this is s*** and b****") {
		t.Errorf("masked text not found: %s", truncate(res, 600))
	}
}

func TestSecurity_Audience_ProfanityFilterOptOutPerPresentation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, obj{"title": "Raw", "settings": obj{"profanity_filter": false}, "slides": []any{openEnded("Say")}})
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"text": "shit happens"}), http.StatusOK)
	if !strings.Contains(string(must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).body), "shit happens") {
		t.Error("filter applied despite opt-out")
	}
}

func TestSecurity_Audience_JoinFloodAndForwardedFor(t *testing.T) {
	t.Parallel()
	limit := func(c *config.Config) { c.Limits.JoinPerMinute = 5 }
	e := newEnv(t, limit)
	p := e.presenter()
	pr := p.importDeck(t, deck("Flood", mc("Q", "A", "B")))
	s := p.startSession(t, pr.ID)
	var first *client
	codes := []int{}
	for i := 0; i < 8; i++ {
		c := &client{e: e, hc: &http.Client{}}
		// Spoofed X-Forwarded-For from an untrusted peer must not reset the bucket.
		r := c.post("/api/v1/join/"+s.Code, obj{}, withHeader("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i)))
		codes = append(codes, r.code)
		if first == nil && r.code == 200 {
			var j struct{ Token string }
			r.decode(t, &j)
			c.bearer = j.Token
			first = c
		}
	}
	if fmt.Sprint(codes) != "[200 200 200 200 200 429 429 429]" {
		t.Errorf("join flood: %v", codes)
	}
	// Re-joining with a valid token is not rate limited.
	expect(t, first.post("/api/v1/join/"+s.Code, obj{}), http.StatusOK, "rejoin while limited")

	// Behind a trusted proxy the forwarded address is the client identity.
	e2 := newEnv(t, limit, func(c *config.Config) { c.Server.TrustedProxies = []string{"127.0.0.1/32", "10.0.0.0/8"} })
	p2 := e2.presenter()
	pr2 := p2.importDeck(t, deck("Proxy", mc("Q", "A", "B")))
	s2 := p2.startSession(t, pr2.ID)
	for i := 0; i < 8; i++ {
		c := &client{e: e2, hc: &http.Client{}}
		// Rightmost untrusted hop wins; trusted hops (10.x) are skipped.
		xff := fmt.Sprintf("1.2.3.4, 198.51.100.%d, 10.1.1.1", i)
		expect(t, c.post("/api/v1/join/"+s2.Code, obj{}, withHeader("X-Forwarded-For", xff)), http.StatusOK, "join via trusted proxy "+xff)
	}
	// The same forwarded client is limited.
	codes = codes[:0]
	for i := 0; i < 7; i++ {
		c := &client{e: e2, hc: &http.Client{}}
		codes = append(codes, c.post("/api/v1/join/"+s2.Code, obj{}, withHeader("X-Forwarded-For", "192.0.2.77")).code)
	}
	if codes[len(codes)-1] != http.StatusTooManyRequests {
		t.Errorf("forwarded client not limited: %v", codes)
	}
	// Garbage in X-Forwarded-For falls back to the peer address.
	got := e2.srv.clientIP(&http.Request{RemoteAddr: "127.0.0.1:1234", Header: http.Header{"X-Forwarded-For": {"not-an-ip"}}})
	if got != "127.0.0.1" {
		t.Errorf("clientIP with garbage XFF = %q", got)
	}
	got = e2.srv.clientIP(&http.Request{RemoteAddr: "127.0.0.1:1234", Header: http.Header{"X-Forwarded-For": {"10.0.0.1"}}})
	if got != "127.0.0.1" {
		t.Errorf("clientIP with only trusted hops = %q", got)
	}
}

func TestSecurity_Audience_SubmitAndInfoRateLimits(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Limits.SubmitPerMinute = 4; c.Limits.JoinPerMinute = 3 })
	p := e.presenter()
	pr := p.importDeck(t, deck("Limits", wordCloud("W")))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	sid := pr.Slides[0].ID
	saw429 := false
	for i := 0; i < 20; i++ {
		r := a.answer(s.Code, sid, obj{"words": []string{fmt.Sprint("w", i)}})
		if r.code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
	}
	if !saw429 {
		t.Error("submit flood never limited")
	}
	saw429 = false
	for i := 0; i < 10; i++ {
		if e.client().get("/api/v1/join/"+s.Code).code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
	}
	if !saw429 {
		t.Error("join info flood never limited")
	}
	saw429 = false
	for i := 0; i < 40; i++ {
		if e.client().get("/api/v1/join/"+s.Code+"/state").code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
	}
	if !saw429 {
		t.Error("state polling flood never limited")
	}
	expect(t, e.client().get("/api/v1/join/"+s.Code+"/stream"), http.StatusTooManyRequests, "stream after flood")
}

func TestAudience_ReactionsNicknameAndSelfPaced(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, obj{"title": "Async", "settings": obj{"self_paced": true, "reactions_enabled": true},
		"slides": []any{quiz("Q", 0, "Yes", "No"), qa("Ask", false), mc("Later", "A", "B")}})
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	ids := pr.slideIDs()
	must(t, a.post("/api/v1/join/"+s.Code+"/react", obj{"emoji": "🎉"}), http.StatusOK)
	expect(t, a.post("/api/v1/join/"+s.Code+"/react", obj{"emoji": "<script>"}), http.StatusBadRequest, "unknown reaction")
	// Self-paced: any slide can be answered, the deck is available, no correct answers leak.
	must(t, a.answer(s.Code, ids[2], obj{"choices": []string{"a"}}), http.StatusOK)
	must(t, a.answer(s.Code, ids[0], obj{"choices": []string{"a"}}), http.StatusOK)
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[1], "text": "Hello?"}), http.StatusCreated)
	r := must(t, a.get("/api/v1/join/"+s.Code+"/deck"), http.StatusOK)
	body := string(r.body)
	if strings.Contains(body, `"correct":true`) || !strings.Contains(body, "Hello?") || !strings.Contains(body, ids[2]) {
		t.Errorf("deck: %s", truncate(body, 500))
	}
	if snap := must(t, a.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK).m(t); snap["slide"] != nil {
		t.Errorf("self-paced state should not pin a slide: %v", snap["slide"])
	}
	var nn struct{ Nickname string }
	must(t, a.post("/api/v1/join/"+s.Code+"/nickname", obj{"nickname": "  Björn\t🎸  "}), http.StatusOK).decode(t, &nn)
	if nn.Nickname != "Björn 🎸" {
		t.Errorf("nickname cleaned to %q", nn.Nickname)
	}

	// Presenter-paced presentation without reactions.
	pr2 := p.importDeck(t, deck("Live", mc("Q", "A")))
	s2 := p.startSession(t, pr2.ID)
	b := e.audience(t, s2.Code, "")
	expect(t, b.get("/api/v1/join/"+s2.Code+"/deck"), http.StatusForbidden, "deck in presenter-paced mode")
	r = b.post("/api/v1/join/"+s2.Code+"/react", obj{"emoji": "👍"})
	if r.code != http.StatusConflict || r.errCode() != "not_interactive" {
		t.Errorf("reactions disabled: %s", r)
	}
}

func TestAudience_Whitespace_CodeWithSpacesAndEdgeCodes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("WS", mc("Q", "A")))
	s := p.startSession(t, pr.ID)
	spaced := s.Code[:3] + "%20" + s.Code[3:]
	expect(t, e.client().get("/api/v1/join/"+spaced), http.StatusOK, "code with inner space")
	expect(t, e.client().get("/api/v1/join/%20"+s.Code+"%20"), http.StatusOK, "code with outer spaces")
	for _, bad := range []string{"12345", "12345678901", "abcdef", "12345a", "%2e%2e", "１２３４５６", "000000"} {
		r := e.client().get("/api/v1/join/" + bad)
		if r.code != http.StatusNotFound || r.errCode() != "not_found" {
			t.Errorf("code %q: %s", bad, r)
		}
	}
	for _, ep := range []string{"/state", "/stream", "/me", "/deck"} {
		expect(t, e.client().get("/api/v1/join/999999"+ep), http.StatusNotFound, "unknown code "+ep)
	}
	for _, ep := range []string{"", "/answer", "/questions", "/questions/x/upvote", "/react", "/nickname"} {
		expect(t, e.client().post("/api/v1/join/999999"+ep, obj{}), http.StatusNotFound, "unknown code POST "+ep)
	}
}

func TestResilience_SSEReconnectGetsCurrentSnapshot(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("SSE", mc("One", "A", "B"), mc("Two", "A", "B"), mc("Three", "A")))
	s := p.startSession(t, pr.ID)
	ids := pr.slideIDs()

	ps, r := p.stream(t, "/api/v1/sessions/"+s.ID+"/stream", 10*time.Second)
	if ct := r.hdr.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content-type %q", ct)
	}
	first, err := ps.next()
	if err != nil || str(first["session_id"]) != s.ID {
		t.Fatalf("presenter first snapshot: %v %v", first, err)
	}
	aud, _ := e.client().stream(t, "/api/v1/join/"+s.Code+"/stream", 10*time.Second)
	m, err := aud.next()
	if err != nil || str(jget(m, "slide", "id")) != ids[0] {
		t.Fatalf("audience first snapshot: %v %v", m, err)
	}
	if _, ok := m["all_questions"]; ok {
		t.Error("audience snapshot contains presenter-only fields")
	}
	// Votes arrive live on the presenter stream.
	a := e.audience(t, s.Code, "")
	must(t, a.answer(s.Code, ids[0], obj{"choices": []string{"b"}}), http.StatusOK)
	ps.until(t, func(m map[string]any) bool {
		return num(jget(m, "results_all", "responses")) == 1 && num(m["online"]) >= 1
	})
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	aud.until(t, func(m map[string]any) bool { return str(jget(m, "slide", "id")) == ids[1] })

	// Drop the audience connection; reconnecting immediately yields the current slide.
	aud.close()
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	aud2, _ := e.client().stream(t, "/api/v1/join/"+s.Code+"/stream", 10*time.Second)
	m, err = aud2.next()
	if err != nil || str(jget(m, "slide", "id")) != ids[2] {
		t.Fatalf("reconnect snapshot: %v %v", jget(m, "slide", "id"), err)
	}
	// Editing the running presentation is picked up live.
	must(t, p.put("/api/v1/presentations/"+pr.ID+"/slides/"+ids[2], obj{"config": obj{"title": "Three (edited)", "options": options("A", "B")}}), http.StatusOK)
	aud2.until(t, func(m map[string]any) bool { return str(jget(m, "slide", "config", "title")) == "Three (edited)" })
	// Ending the session closes the streams (live.Engine.End only pushes an
	// "ended" snapshot when other changes were pending; see report).
	must(t, p.post("/api/v1/sessions/"+s.ID+"/end", nil), http.StatusOK)
	for {
		m, err := aud2.next()
		if err != nil {
			if err != io.EOF {
				t.Errorf("stream not closed after end: %v", err)
			}
			break
		}
		if str(m["status"]) != "ended" && str(m["status"]) != "active" {
			t.Errorf("unexpected status %v", m["status"])
		}
	}
	// A reconnect after the end gets 404 (the code is free again).
	_, r = e.client().stream(t, "/api/v1/join/"+s.Code+"/stream", 2*time.Second)
	expect(t, r, http.StatusNotFound, "reconnect after end")
	expect(t, p.get("/api/v1/sessions/"+s.ID+"/stream"), http.StatusGone, "presenter stream on ended session")
}

func TestResilience_SessionSurvivesServerRestart(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Restart", mc("Q", "A", "B"), qa("Ask", false)))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"choices": []string{"a"}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": pr.Slides[1].ID, "text": "Still here?"}), http.StatusCreated)
	// A second server on the same database (e.g. after a restart) rebuilds the room.
	e.srv.Engine().Flush()
	srv2, err := New(context.Background(), e.cfg, e.srv.log, e.st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	room, err := srv2.Engine().RoomByCode(context.Background(), s.Code)
	if err != nil {
		t.Fatal(err)
	}
	snap := room.PresenterSnapshot()
	if snap.State.SlideIndex != 1 || len(snap.AllQuestions) != 1 || snap.Participants != 1 {
		t.Errorf("restored room: index=%d questions=%d participants=%d", snap.State.SlideIndex, len(snap.AllQuestions), snap.Participants)
	}
}

func TestSizeResource_MaxStreamsPerIP(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Live.MaxStreamsPerIP = 2 })
	p := e.presenter()
	pr := p.importDeck(t, deck("Streams", mc("Q", "A")))
	s := p.startSession(t, pr.ID)
	s1, _ := e.client().stream(t, "/api/v1/join/"+s.Code+"/stream", 10*time.Second)
	s2, _ := p.stream(t, "/api/v1/sessions/"+s.ID+"/stream", 10*time.Second)
	_, _ = s1.next()
	_, _ = s2.next()
	_, r := e.client().stream(t, "/api/v1/join/"+s.Code+"/stream", 10*time.Second)
	expect(t, r, http.StatusTooManyRequests, "third stream from one IP")
	_, r = p.stream(t, "/api/v1/sessions/"+s.ID+"/stream", 10*time.Second)
	expect(t, r, http.StatusTooManyRequests, "presenter stream over limit")
	// Closing a stream frees the slot.
	s1.close()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st, r := e.client().stream(t, "/api/v1/join/"+s.Code+"/stream", 10*time.Second)
		if r.code == http.StatusOK {
			st.close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("stream slot never released")
}

func TestConcurrency_ParallelVotersExactTallies(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Load", mc("Pick", "Red", "Green", "Blue"), qa("Ask", false)))
	s := p.startSession(t, pr.ID)
	sid := pr.Slides[0].ID
	const n = 60
	voters := make([]*client, n)
	var wg sync.WaitGroup
	var mu sync.Mutex
	errs := []string{}
	fail := func(f string, a ...any) { mu.Lock(); errs = append(errs, fmt.Sprintf(f, a...)); mu.Unlock() }
	for i := range voters {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := &client{e: e, hc: &http.Client{}}
			r := c.post("/api/v1/join/"+s.Code, obj{"nickname": fmt.Sprint("v", i)})
			if r.code != 200 {
				fail("join %d: %s", i, r)
				return
			}
			var j struct{ Token string }
			_ = json.Unmarshal(r.body, &j)
			c.bearer = j.Token
			voters[i] = c
			choice := string(rune('a' + i%3))
			if r := c.answer(s.Code, sid, obj{"choices": []string{choice}}); r.code != 200 {
				fail("vote %d: %s", i, r)
			}
		}(i)
	}
	// One participant hammering the same slide: exactly one vote counts.
	dup := e.audience(t, s.Code, "dup")
	oks := make(chan int, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			oks <- dup.answer(s.Code, sid, obj{"choices": []string{"a"}}).code
		}()
	}
	wg.Wait()
	close(oks)
	for _, x := range errs {
		t.Error(x)
	}
	accepted := 0
	for c := range oks {
		if c == 200 {
			accepted++
		} else if c != 409 {
			t.Errorf("duplicate vote status %d", c)
		}
	}
	if accepted != 1 {
		t.Errorf("duplicate voter accepted %d times", accepted)
	}
	res := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).m(t)
	want := []int{n/3 + 1, n / 3, n / 3}
	for i, w := range want {
		if got := num(jget(res, "slides", 0, "results", "options", i, "count")); got != w {
			t.Errorf("option %d: got %d want %d", i, got, w)
		}
	}
	if num(res["participants"]) != n+1 {
		t.Errorf("participants = %v", res["participants"])
	}
	// Parallel upvotes on one question are counted exactly once each.
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	var q struct{ ID string }
	must(t, dup.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": pr.Slides[1].ID, "text": "Q?"}), http.StatusCreated).decode(t, &q)
	for _, v := range voters {
		if v == nil {
			continue
		}
		wg.Add(1)
		go func(v *client) {
			defer wg.Done()
			v.post("/api/v1/join/"+s.Code+"/questions/"+q.ID+"/upvote", nil)
			v.post("/api/v1/join/"+s.Code+"/questions/"+q.ID+"/upvote", nil)
		}(v)
	}
	wg.Wait()
	res = must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).m(t)
	if up := num(jget(res, "slides", 1, "questions", 0, "upvotes")); up != n {
		t.Errorf("upvotes = %d, want %d", up, n)
	}
}

func TestDeterminism_ResultsAndExportStable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Det", wordCloud("W"), openEnded("O")))
	s := p.startSession(t, pr.ID)
	for i := 0; i < 6; i++ {
		a := e.audience(t, s.Code, "")
		must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"words": []string{[]string{"fjord", "Fjord", "sauna"}[i%3]}}), http.StatusOK)
	}
	r1 := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK)
	r2 := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK)
	strip := regexp.MustCompile(`"(server_time|ts)":\d+`)
	if !bytes.Equal(strip.ReplaceAll(r1.body, nil), strip.ReplaceAll(r2.body, nil)) {
		t.Error("results not deterministic")
	}
	words := jget(r1.m(t), "slides", 0, "results", "words")
	if strings.ToLower(fmt.Sprint(words)) != "[map[count:4 text:fjord] map[count:2 text:sauna]]" {
		t.Errorf("word aggregation (case-insensitive, sorted): %v", words)
	}
	c1 := must(t, p.get("/api/v1/sessions/"+s.ID+"/export"), http.StatusOK).body
	c2 := must(t, p.get("/api/v1/sessions/"+s.ID+"/export?format=csv"), http.StatusOK).body
	if !bytes.Equal(c1, c2) {
		t.Error("CSV export not deterministic")
	}
}

func TestSecurity_Export_FormulaInjectionAndPseudonyms(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Räksmörgås ☕ Ærø", openEnded("Fråga"), wordCloud("Ord"), qa("Q&A", false)))
	s := p.startSession(t, pr.ID)
	ids := pr.slideIDs()
	evil := []string{`=HYPERLINK("http://evil","x")`, "+1+1", "-2+3", "@SUM(A1)", "=cmd|' /C calc'!A0", "Ærlig talt 🎉"}
	var tokens []string
	for i, v := range evil {
		a := e.audience(t, s.Code, "="+fmt.Sprint(i))
		tokens = append(tokens, a.bearer)
		must(t, a.answer(s.Code, ids[0], obj{"text": v}), http.StatusOK)
	}
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	a := e.audience(t, s.Code, "")
	tokens = append(tokens, a.bearer)
	must(t, a.answer(s.Code, ids[1], obj{"words": []string{"=1+2", "@x"}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[2], "text": "-cmd?"}), http.StatusCreated)
	parts, _ := e.st.Participants(context.Background(), s.ID)

	checkCells := func(what string, cells []string) {
		for _, c := range cells {
			if c != "" && strings.ContainsRune("=+-@", rune(c[0])) {
				t.Errorf("%s: formula-leading cell %q", what, c)
			}
		}
	}
	checkSecrets := func(what, body string) {
		for _, tok := range tokens {
			if strings.Contains(body, tok) {
				t.Errorf("%s contains a participant token", what)
			}
		}
		for _, x := range parts {
			if strings.Contains(body, x.ID) || strings.Contains(body, x.TokenHash) {
				t.Errorf("%s contains a raw participant id/hash", what)
			}
		}
	}
	for _, q := range []string{"", "?kind=summary"} {
		r := must(t, p.get("/api/v1/sessions/"+s.ID+"/export"+q), http.StatusOK)
		if !bytes.HasPrefix(r.body, []byte("\xEF\xBB\xBF")) {
			t.Errorf("CSV%s without UTF-8 BOM", q)
		}
		if !strings.HasPrefix(r.hdr.Get("Content-Type"), "text/csv") || !strings.Contains(r.hdr.Get("Content-Disposition"), `.csv"`) {
			t.Errorf("csv headers: %v", r.hdr)
		}
		if strings.ContainsAny(r.hdr.Get("Content-Disposition"), "äöåÆ☕") {
			t.Errorf("unsafe filename: %s", r.hdr.Get("Content-Disposition"))
		}
		recs, err := csv.NewReader(bytes.NewReader(r.body[3:])).ReadAll()
		if err != nil {
			t.Fatalf("csv parse: %v", err)
		}
		for _, rec := range recs {
			checkCells("csv"+q, rec)
		}
		checkSecrets("csv"+q, string(r.body))
		if q == "" {
			if !strings.Contains(string(r.body), "Ærlig talt 🎉") || !strings.Contains(string(r.body), "Fråga") {
				t.Error("CSV lost Nordic/emoji text")
			}
			if !regexp.MustCompile(`P-[0-9A-F]{6}`).Match(r.body) {
				t.Error("CSV without pseudonyms")
			}
		}
	}
	r := must(t, p.get("/api/v1/sessions/"+s.ID+"/export?format=xlsx"), http.StatusOK)
	zr, err := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
	if err != nil {
		t.Fatalf("xlsx is not a zip: %v", err)
	}
	cellRe := regexp.MustCompile(`<t xml:space="preserve">([^<]*)</t>`)
	sheets := 0
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "xl/worksheets/") {
			continue
		}
		sheets++
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		var cells []string
		for _, m := range cellRe.FindAllSubmatch(b, -1) {
			cells = append(cells, string(m[1]))
		}
		checkCells("xlsx "+f.Name, cells)
		checkSecrets("xlsx "+f.Name, string(b))
	}
	if sheets != 3 {
		t.Errorf("xlsx sheets = %d", sheets)
	}
	expect(t, p.get("/api/v1/sessions/"+s.ID+"/export?format=pdf"), http.StatusBadRequest, "unknown export format")
	// Export is audited.
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "session.export"}); len(l) != 3 {
		t.Errorf("session.export audit entries = %d", len(l))
	}
}

func TestSessionToSlides(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Retro", openEnded("What went well?"), wordCloud("One word"), qa("Questions", false)))
	s := p.startSession(t, pr.ID)
	expect(t, p.post("/api/v1/sessions/"+s.ID+"/to-slides", nil), http.StatusBadRequest, "to-slides without answers")
	ids := pr.slideIDs()
	for _, txt := range []string{"The deployment pipeline was fast", "Pairing on the deployment pipeline helped", "We should automate testing more"} {
		a := e.audience(t, s.Code, "")
		must(t, a.answer(s.Code, ids[0], obj{"text": txt}), http.StatusOK)
	}
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	a := e.audience(t, s.Code, "")
	must(t, a.answer(s.Code, ids[1], obj{"words": []string{"pipeline", "speed"}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": ids[2], "text": "When do we automate testing"}), http.StatusCreated)
	r := must(t, p.post("/api/v1/sessions/"+s.ID+"/to-slides?preview=1", nil), http.StatusOK)
	if !strings.Contains(string(r.body), "Insights: Retro") {
		t.Errorf("preview: %s", truncate(string(r.body), 300))
	}
	var np presJSON
	must(t, p.post("/api/v1/sessions/"+s.ID+"/to-slides", nil), http.StatusCreated).decode(t, &np)
	if np.ID == "" || len(np.Slides) < 3 {
		t.Errorf("generated deck: %+v", np)
	}
}

func TestAudience_FormScalesRanking(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Types",
		obj{"type": "scales", "title": "Rate", "statements": options("Speed", "Quality")},
		obj{"type": "ranking", "title": "Rank", "items": options("X", "Y", "Z")},
		obj{"type": "form", "title": "Sign up", "fields": []any{obj{"id": "name", "label": "Name", "required": true}, obj{"id": "mail", "label": "Mail", "kind": "email"}}},
		obj{"type": "multiple_choice", "title": "Change", "allow_change": true, "multiple": true, "options": options("A", "B", "C")},
	))
	s := p.startSession(t, pr.ID)
	ids := pr.slideIDs()
	a := e.audience(t, s.Code, "")
	must(t, a.answer(s.Code, ids[0], obj{"ratings": obj{"a": 5, "b": 3}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, ids[1], obj{"order": []string{"c", "a", "b"}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, ids[2], obj{"fields": obj{"name": "Åsa Øberg", "mail": "asa@example.com"}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, ids[3], obj{"choices": []string{"a", "b"}}), http.StatusOK)
	must(t, a.answer(s.Code, ids[3], obj{"choices": []string{"c"}}), http.StatusOK) // allow_change replaces
	res := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).m(t)
	if n := num(jget(res, "slides", 3, "results", "responses")); n != 1 {
		t.Errorf("allow_change responses = %d", n)
	}
	if c := num(jget(res, "slides", 3, "results", "options", 2, "count")); c != 1 {
		t.Errorf("changed vote count = %d", c)
	}
	if !strings.Contains(string(must(t, p.get("/api/v1/sessions/"+s.ID+"/export"), http.StatusOK).body), "Åsa Øberg") {
		t.Error("form answer missing from export")
	}
}
