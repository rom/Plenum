package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func TestNormalizeCode_Boundary(t *testing.T) {
	cases := map[string]string{
		"123456": "123456", "123 456": "123456", "123-456": "123456", "12 34": "1234",
		"123": "", "1234567890123": "", "12a456": "12A456", "12_456": "", "": "", "１２３４５６": "123456", "123456\n": "",
	}
	for in, want := range cases {
		if got := normalizeCode(in); got != want {
			t.Errorf("normalizeCode(%q)=%q want %q", in, got, want)
		}
	}
}

func TestJoin_Negative(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	c := e.client()
	for _, code := range []string{"000000", "abc", "", p.Code + "0"} {
		if r := c.do("POST", "/api/v1/join", map[string]string{"code": code}); r.code != 404 {
			t.Errorf("code %q: %d", code, r.code)
		}
	}
	if r := c.do("POST", "/api/v1/join", `{"code":1}`); r.code != 400 {
		t.Fatal("wrong type accepted")
	}
	// Archived presentations cannot be joined.
	p.Archived = true
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, p)
	if r := c.do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code != 404 {
		t.Fatalf("archived: %d", r.code)
	}
}

// Regression (cluster load test, docs/LOADTEST.md): every participant POST
// used to look the join code up in the database, so under load the
// connection pool, not the CPU, limited answers per second, and lease
// renewals waited behind it. A loaded session is now found in memory.
func TestRespond_LoadedSessionSkipsCodeQuery(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	if r := a.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Without the presentations table, a code lookup would fail with 500.
	e.sqlExec("ALTER TABLE presentations RENAME TO presentations_hidden")
	r := a.respond("mc", model.Answer{Choices: []string{"b"}})
	react := a.do("POST", "/api/v1/live/"+p.Code+"/react", map[string]string{"emoji": "heart"})
	e.sqlExec("ALTER TABLE presentations_hidden RENAME TO presentations")
	if r.code != 200 {
		t.Fatalf("answer needed the database: %d %s", r.code, r.body)
	}
	if react.code >= 500 {
		t.Fatalf("reaction needed the database: %d %s", react.code, react.body)
	}
	// Archiving closes the in-memory path too.
	cur := *p
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Archived = true
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, &cur); r.code != 200 {
		t.Fatalf("archive: %d %s", r.code, r.body)
	}
	if r := a.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 404 {
		t.Fatalf("archived: %d %s", r.code, r.body)
	}
	// A deleted presentation is discarded from memory and its code is gone.
	cur.Archived = false
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Archived = false
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, &cur)
	if r := a.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
		t.Fatalf("unarchived: %d %s", r.code, r.body)
	}
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+p.ID, nil); r.code >= 300 {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if e.srv.live.LoadedByCode(p.Code) != nil {
		t.Fatal("deleted session still indexed by code")
	}
	if r := a.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 404 {
		t.Fatalf("deleted: %d %s", r.code, r.body)
	}
}

func TestJoin_TokenReuse(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	q := e.admin.createPres(quizDeck())
	a := e.join(p.Code)
	// Rejoining with the token keeps the identity (no double voting).
	var j joinResponse
	a.do("POST", "/api/v1/join", map[string]string{"code": p.Code, "token": a.token}).json(t, &j)
	if j.Participant != a.id {
		t.Fatal("token not honoured")
	}
	// A token for another presentation or a forged one gives a new identity.
	e.client().do("POST", "/api/v1/join", map[string]string{"code": q.Code, "token": a.token}).json(t, &j)
	if j.Participant == a.id {
		t.Fatal("token valid across presentations")
	}
	e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code, "token": a.token + "x"}).json(t, &j)
	if j.Participant == a.id {
		t.Fatal("forged token accepted")
	}
	for _, tok := range []string{"", "x", p.ID + ":", p.ID + ":bad id!.sig", "a.b.c"} {
		if _, ok := e.srv.verifyParticipant(tok, p.ID); ok {
			t.Errorf("token %q accepted", tok)
		}
	}
}

func TestJoin_RateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true; c.RateLimit.JoinPerMinutePerIP = 1 })
	p := e.admin.createPres(quizDeck())
	limited := false
	for i := 0; i < 30; i++ {
		if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("joins not rate limited")
	}
}

func TestParticipant_VoteFlow(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	a := e.join(p.Code)
	if r := a.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 409 || r.errCode() != "closed" {
		t.Fatalf("vote before start: %d %s", r.code, r.body)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatal(r.code)
	}
	var rc live.Receipt
	r := a.respond("mc", model.Answer{Choices: []string{"a"}})
	r.json(t, &rc)
	if r.code != 200 || rc.SlideID != "mc" {
		t.Fatal(r.code)
	}
	if r := a.respond("wc", model.Answer{Words: []string{"x"}}); r.errCode() != "not_current" {
		t.Fatal(r.errCode())
	}
	if r := a.respond("mc", model.Answer{Choices: []string{"zz"}}); r.code != 400 || r.errCode() != "invalid" {
		t.Fatal(r.code)
	}
	e.admin.control(p.ID, live.Control{Action: "lock"})
	if r := a.respond("mc", model.Answer{Choices: []string{"b"}}); r.errCode() != "locked" {
		t.Fatal(r.errCode())
	}
	e.admin.control(p.ID, live.Control{Action: "unlock"})
	// State and "me" restore the confirmation after a reload.
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Answers["mc"].Choices[0] != "a" {
		t.Fatalf("%+v", mine)
	}
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if !st.Active || st.Slide.ID != "mc" {
		t.Fatalf("%+v", st)
	}
	// Word cloud with profanity + limit.
	e.admin.control(p.ID, live.Control{Action: "next"})
	a.respond("wc", model.Answer{Words: []string{"one", "two", "three"}})
	if r := a.respond("wc", model.Answer{Words: []string{"four"}}); r.errCode() != "limit" {
		t.Fatal(r.errCode())
	}
	// Quiz: answer once.
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 3})
	a.respond("qz", model.Answer{Choices: []string{"a"}})
	if r := a.respond("qz", model.Answer{Choices: []string{"a"}}); r.errCode() != "already_answered" {
		t.Fatal(r.errCode())
	}
	e.admin.control(p.ID, live.Control{Action: "reveal"})
	b := e.join(p.Code)
	if r := b.respond("qz", model.Answer{Choices: []string{"a"}}); r.errCode() != "time_up" {
		t.Fatal(r.errCode())
	}
	// Nickname, Q&A, upvote, reactions.
	var nick map[string]string
	a.do("POST", "/api/v1/live/"+p.Code+"/nickname", map[string]string{"nickname": "Ada"}).json(t, &nick)
	if nick["nickname"] != "Ada" {
		t.Fatal(nick)
	}
	if r := a.do("POST", "/api/v1/live/"+p.Code+"/nickname", map[string]string{"nickname": "shit head"}); r.code != 422 {
		t.Fatal(r.code)
	}
	var q live.QuestionView
	r = b.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "When is lunch?", "anonymous": true})
	r.json(t, &q)
	if r.code != 201 || q.Nickname != "" {
		t.Fatal(r.code)
	}
	var vote map[string]any
	a.do("POST", "/api/v1/live/"+p.Code+"/questions/"+q.ID+"/vote", map[string]bool{"on": true}).json(t, &vote)
	if vote["votes"].(float64) != 1 {
		t.Fatal(vote)
	}
	if r := a.do("POST", "/api/v1/live/"+p.Code+"/questions/nope/vote", map[string]bool{"on": true}); r.code != 404 {
		t.Fatal(r.code)
	}
	if r := a.do("POST", "/api/v1/live/"+p.Code+"/react", map[string]string{"kind": "clap"}); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := a.do("POST", "/api/v1/live/"+p.Code+"/react", map[string]string{"kind": "bomb"}); r.code != 400 {
		t.Fatal(r.code)
	}
	if r := a.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "   "}); r.code != 400 {
		t.Fatal(r.code)
	}
	// QA disabled.
	p2 := quizDeck()
	p2.Settings.QAEnabled = false
	pp := e.admin.createPres(p2)
	c := e.join(pp.Code)
	if r := c.do("POST", "/api/v1/live/"+pp.Code+"/questions", map[string]any{"text": "hi"}); r.errCode() != "qa_disabled" {
		t.Fatal(r.errCode())
	}
}

func TestParticipant_AuthNegative(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	anon := e.client()
	for _, path := range []string{"/state", "/me", "/stream"} {
		if r := anon.do("GET", "/api/v1/live/"+p.Code+path, nil); r.code != 401 || r.errCode() != "rejoin" {
			t.Errorf("%s without token: %d", path, r.code)
		}
	}
	if r := anon.do("POST", "/api/v1/live/"+p.Code+"/respond", map[string]any{"slide_id": "mc"}); r.code != 401 {
		t.Fatal(r.code)
	}
	a := e.join(p.Code)
	// Query-string tokens are only accepted for GET (EventSource), never for writes.
	r := anon.raw("POST", "/api/v1/live/"+p.Code+"/respond?t="+a.token, strings.NewReader(`{"slide_id":"mc","answer":{}}`), map[string]string{"Content-Type": "application/json"})
	if r.code != 401 {
		t.Fatal("query token accepted for POST")
	}
	if r := anon.do("GET", "/api/v1/live/"+p.Code+"/state?t="+a.token, nil); r.code != 200 {
		t.Fatal("query token for GET")
	}
	if r := a.do("GET", "/api/v1/live/999999/state", nil); r.code != 404 {
		t.Fatal(r.code)
	}
	// Valid signature but participant unknown to the session → rejoin.
	ghost := e.client()
	ghost.headers[participantHeader] = e.srv.partSigner.Sign(p.ID + ":ghostghost")
	if r := ghost.do("GET", "/api/v1/live/"+p.Code+"/me", nil); r.code != 401 || r.errCode() != "rejoin" {
		t.Fatal(r.code)
	}
}

func TestParticipant_MalformedInput(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	path := "/api/v1/live/" + p.Code + "/respond"
	cases := []struct {
		body string
		code int
	}{
		{`{"slide_id":"mc","answer":{"choices":"a"}}`, 400},
		{`{"slide_id":"mc","answer":{"choices":["a"]},"x":1}`, 400},
		{`{"slide_id":"mc"`, 400},
		{`[]`, 400},
		{`null`, 409},
		{`{"slide_id":"mc","answer":{"choices":["a"]}}{"again":1}`, 400},
		{`{"slide_id":"mc","answer":{"choices":["a","a"]}}`, 400},
		{"{\"slide_id\":\"mc\",\"answer\":{\"choices\":[\"\xff\xfe\"]}}", 400},
		{`{"slide_id":"` + strings.Repeat("x", 70000) + `"}`, 413},
	}
	for i, c := range cases {
		if r := a.do("POST", path, c.body); r.code != c.code {
			t.Errorf("case %d: got %d want %d (%s)", i, r.code, c.code, r.body)
		}
	}
}

func TestParticipant_RespondRateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.RateLimit.Enabled = true
		c.RateLimit.RespondPerMinute = 3
		c.RateLimit.QAPerMinute = 1
		c.RateLimit.UpvotePerMinute = 1
	})
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	got := map[string]bool{}
	for i := 0; i < 25; i++ {
		if r := a.respond("mc", model.Answer{Choices: []string{"a"}}); r.code == 429 {
			got["respond"] = true
		}
		if r := a.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "q"}); r.code == 429 {
			got["qa"] = true
		}
		if r := a.do("POST", "/api/v1/live/"+p.Code+"/questions/x/vote", map[string]bool{"on": true}); r.code == 429 {
			got["vote"] = true
		}
		if r := a.do("POST", "/api/v1/live/"+p.Code+"/nickname", map[string]string{"nickname": "n"}); r.code == 429 {
			got["nick"] = true
		}
	}
	// Reactions have a burst of 20 and refill at 2/s; send them in a tight
	// loop so that slower durable answers above cannot refill the bucket.
	for i := 0; i < 40 && !got["react"]; i++ {
		if r := a.do("POST", "/api/v1/live/"+p.Code+"/react", map[string]string{"kind": "like"}); r.code == 429 {
			got["react"] = true
		}
	}
	for _, k := range []string{"respond", "qa", "vote", "nick", "react"} {
		if !got[k] {
			t.Errorf("%s not rate limited", k)
		}
	}
}

// sse reads Server-Sent Events frames.
type sse struct {
	res    *http.Response
	frames chan string
}

func openSSE(t *testing.T, e *env, c *client, path string) *sse {
	t.Helper()
	req, _ := http.NewRequest("GET", e.ts.URL+path, nil)
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	// A client with retryBusy (cluster tests) retries a 503 "busy" for a
	// bounded time, as real clients do.
	for deadline := time.Now().Add(5 * time.Second); c.retryBusy && res.StatusCode == http.StatusServiceUnavailable && time.Now().Before(deadline); {
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if (resp{code: res.StatusCode, body: b}).errCode() != "busy" {
			t.Fatalf("stream: 503 %s", b)
		}
		time.Sleep(50 * time.Millisecond)
		if res, err = c.hc.Do(req); err != nil {
			t.Fatal(err)
		}
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	s := &sse{res: res, frames: make(chan string, 64)}
	go func() {
		defer close(s.frames)
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") {
				s.frames <- strings.TrimPrefix(line, "data: ")
			} else if strings.HasPrefix(line, "event: bye") {
				s.frames <- "BYE"
			}
		}
	}()
	t.Cleanup(func() { res.Body.Close() })
	return s
}

// waitFor returns the first frame satisfying ok.
func (s *sse) waitFor(t *testing.T, ok func(string) bool) string {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case f, open := <-s.frames:
			if !open {
				t.Fatal("stream closed")
			}
			if ok(f) {
				return f
			}
		case <-deadline:
			t.Fatal("timed out waiting for frame")
		}
	}
}

func TestSSE_ParticipantAndPresenter(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	a := e.join(p.Code)
	ps := openSSE(t, e, a.client, "/api/v1/live/"+p.Code+"/stream")
	first := ps.waitFor(t, func(string) bool { return true })
	var f live.ParticipantFrame
	json.Unmarshal([]byte(first), &f)
	if f.Type != "state" || f.Active || f.Code != p.Code {
		t.Fatalf("%+v", f)
	}
	pr := openSSE(t, e, e.admin, "/api/v1/presentations/"+p.ID+"/live/stream")
	pr.waitFor(t, func(s string) bool { return strings.Contains(s, `"type":"presenter"`) })
	e.admin.control(p.ID, live.Control{Action: "start"})
	ps.waitFor(t, func(s string) bool { return strings.Contains(s, `"active":true`) && strings.Contains(s, `"id":"mc"`) })
	a.respond("mc", model.Answer{Choices: []string{"b"}})
	got := pr.waitFor(t, func(s string) bool { return strings.Contains(s, `"respondents":{"mc":1}`) })
	var pf live.PresenterFrame
	json.Unmarshal([]byte(got), &pf)
	if pf.Results.Options[1].Count != 1 || pf.Online != 1 {
		t.Fatalf("%+v", pf.Results)
	}
	// Deleting the presentation ends streams with a bye event.
	e.admin.do("DELETE", "/api/v1/presentations/"+p.ID, nil)
	ps.waitFor(t, func(s string) bool { return s == "BYE" })
}

func TestSSE_MaxStreams(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Server.MaxStreams = 1 })
	p := e.admin.createPres(quizDeck())
	a := e.join(p.Code)
	openSSE(t, e, a.client, "/api/v1/live/"+p.Code+"/stream").waitFor(t, func(string) bool { return true })
	if r := a.do("GET", "/api/v1/live/"+p.Code+"/stream", nil); r.code != 503 || r.header.Get("Retry-After") == "" {
		t.Fatalf("stream limit: %d", r.code)
	}
}

func TestSSE_ClientDisconnect_Resilience(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	a := e.join(p.Code)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", e.ts.URL+"/api/v1/live/"+p.Code+"/stream?t="+a.token, nil)
			if res, err := http.DefaultClient.Do(req); err == nil {
				buf := make([]byte, 64)
				res.Body.Read(buf)
				res.Body.Close()
			}
		}()
	}
	wg.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for e.srv.streams.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := e.srv.streams.Load(); n != 0 {
		t.Fatalf("%d streams leaked", n)
	}
	if st := e.lm.Stats(); st.Subscribers != 0 {
		t.Fatalf("%d subscribers leaked", st.Subscribers)
	}
}

func TestQR(t *testing.T) {
	e := newEnv(t)
	r := e.client().do("GET", "/api/v1/qr/123456.svg", nil)
	if r.code != 200 || r.header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(string(r.body), "<svg") {
		t.Fatal(r.code)
	}
	if !strings.Contains(r.header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("QR must be sandboxed")
	}
	if r := e.client().do("GET", "/api/v1/qr/<script>", nil); r.code != 404 {
		t.Fatal(r.code)
	}
}
