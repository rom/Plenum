package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

const aiTestKey = "sk-server-test-KEY-42"

// fakeLLM is an in-process OpenAI-compatible endpoint. It records every
// request body and answers with reply (as the assistant message) or with
// status when it is not 200.
type fakeLLM struct {
	srv    *httptest.Server
	mu     sync.Mutex
	bodies []string
	reply  string
	status int
	delay  time.Duration
	hits   atomic.Int32
}

func newFakeLLM(t *testing.T, reply string) *fakeLLM {
	f := &fakeLLM{reply: reply, status: 200}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies = append(f.bodies, string(b))
		status, reply, delay := f.status, f.reply, f.delay
		f.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+aiTestKey {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeLLM) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.bodies, "\n")
}

func withAI(f *fakeLLM, mod ...func(*config.AI)) envOpt {
	return func(c *config.Config) {
		c.AI.Enabled = true
		c.AI.Timeout = 5 * time.Second
		c.AI.Providers = []config.AIProvider{{Name: "lan", Kind: config.AIOpenAI, BaseURL: f.srv.URL + "/v1", Model: "test-model", APIKey: aiTestKey, Residency: "local"}}
		for _, m := range mod {
			m(&c.AI)
		}
	}
}

const aiSummaryReply = `{"overview":"Onboarding is the main worry.","themes":[{"title":"Onboarding","summary":"Slow and outdated.","quotes":["onboarding is far too slow"],"count":2}]}`

const aiFollowReply = `{"suggestions":[{"type":"multiple_choice","title":"What should we fix first?","options":["Docs","Mentors"],"rationale":"Turns the worry into a decision."}]}`

const aiQuestionsReply = `{"slides":[{"type":"multiple_choice","title":"Which goal matters most?","options":["Growth","Quality"]},{"type":"word_cloud","title":"One word for 2027"}]}`

type aiResp struct {
	AI struct {
		Source, Reason, Provider, Residency string
	} `json:"ai"`
	Overview    string             `json:"overview"`
	Themes      []map[string]any   `json:"themes"`
	Items       int                `json:"items"`
	Suggestions []map[string]any   `json:"suggestions"`
	Pres        model.Presentation `json:"presentation"`
}

func aiCall(t *testing.T, c *client, method, path string, body any) (resp, aiResp) {
	t.Helper()
	r := c.do(method, path, body)
	var out aiResp
	if r.code == 200 {
		r.json(t, &out)
	}
	return r, out
}

// privacyDeck has nicknames, moderation of Q&A, an open-text slide, a
// word cloud and a form with an e-mail field.
func privacyDeck() *model.Presentation {
	return &model.Presentation{Title: "Retro", Settings: model.Settings{QAEnabled: true, QAModeration: false, Nicknames: true, Language: "sv"},
		Slides: []model.Slide{
			{ID: "ot", Type: model.OpenText, Title: "What worries you?", MaxEntries: 5},
			{ID: "wc", Type: model.WordCloud, Title: "One word"},
			{ID: "fm", Type: model.Form, Title: "Contact", Fields: []model.FormField{
				{ID: "mail", Label: "E-mail", Kind: model.Email}, {ID: "note", Label: "Note", Kind: model.ShortText}}},
			{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "Alpha"}, {ID: "b", Label: "Beta"}}},
		}}
}

// fillPrivacyDeck answers every slide, sets a nickname, hides one entry and
// one question, and returns the presentation.
func fillPrivacyDeck(t *testing.T, e *env) *model.Presentation {
	p, _ := fillPrivacyDeckIDs(t, e)
	return p
}

func fillPrivacyDeckIDs(t *testing.T, e *env) (*model.Presentation, []string) {
	t.Helper()
	p := e.admin.createPres(privacyDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a, b := e.join(p.Code), e.join(p.Code)
	a.do("POST", "/api/v1/live/"+p.Code+"/nickname", map[string]string{"nickname": "Ada Lovelace"})
	for _, txt := range []string{"Onboarding is far too slow", "write to ada@example.com or +46 70 123 45 67", "SECRET-HIDDEN-ENTRY"} {
		if r := a.respond("ot", model.Answer{Text: txt}); r.code != 200 {
			t.Fatalf("respond: %d %s", r.code, r.body)
		}
	}
	b.respond("ot", model.Answer{Text: "onboarding is far too slow for us"})
	var res struct {
		Slides []slideResults `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	for _, s := range res.Slides {
		for _, en := range s.Results.Entries {
			if en.Body == "SECRET-HIDDEN-ENTRY" {
				if r := e.admin.control(p.ID, live.Control{Action: "entry_status", Target: en.ID, Status: store.StatusHidden}); r.code != 200 {
					t.Fatalf("hide: %d %s", r.code, r.body)
				}
			}
		}
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	a.respond("wc", model.Answer{Words: []string{"docs"}})
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := a.respond("fm", model.Answer{Fields: map[string]model.FieldValue{"mail": {Text: "form-only@example.org"}, "note": {Text: "more mentors"}}}); r.code != 200 {
		t.Fatalf("form: %d %s", r.code, r.body)
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	a.respond("mc", model.Answer{Choices: []string{"a"}})
	var q live.QuestionView
	a.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "When do new staff get a mentor?"}).json(t, &q)
	var hq live.QuestionView
	b.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "SECRET-HIDDEN-QUESTION"}).json(t, &hq)
	e.admin.control(p.ID, live.Control{Action: "question_status", Target: hq.ID, Status: store.StatusHidden})
	return p, []string{a.id, b.id}
}

func aiAudits(t *testing.T, e *env, action string) []store.AuditEvent {
	t.Helper()
	evs, err := e.st.ListAudit(context.Background(), store.AuditFilter{Action: action})
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func TestAI_NegativeDisabledByDefault(t *testing.T) {
	e := newEnv(t)
	var st map[string]any
	e.admin.do("GET", "/api/v1/ai", nil).json(t, &st)
	if st["enabled"] != false || len(st["providers"].([]any)) != 0 {
		t.Fatalf("status: %v", st)
	}
	p := fillPrivacyDeck(t, e)
	r, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
	if r.code != 200 || out.AI.Source != "fallback" || out.AI.Reason != "disabled" || len(out.Themes) == 0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if len(aiAudits(t, e, "ai.summary")) != 0 {
		t.Fatal("disabled AI must not be audited as an AI call")
	}
	var ov map[string]any
	e.admin.do("GET", "/api/v1/admin/overview", nil).json(t, &ov)
	if ai := ov["ai"].(map[string]any); ai["enabled"] != false {
		t.Fatalf("overview: %v", ai)
	}
	if r := e.client().do("GET", "/api/v1/ai", nil); r.code != 401 {
		t.Fatalf("anonymous status: %d", r.code)
	}
}

func TestAISummary_SecurityPrivacyOfPrompt(t *testing.T) {
	f := newFakeLLM(t, aiSummaryReply)
	e := newEnv(t, withAI(f))
	p, ids := fillPrivacyDeckIDs(t, e)
	r, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
	if r.code != 200 || out.AI.Source != "ai" || out.AI.Provider != "lan" || out.AI.Residency != "local" || len(out.Themes) != 1 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if q := out.Themes[0]["quotes"].([]any); len(q) != 1 {
		t.Fatalf("quotes: %v", q)
	}
	sent := f.sent()
	for _, bad := range []string{"Ada Lovelace", "ada@example.com", "123 45 67", "SECRET-HIDDEN", "form-only@example.org", aiTestKey} {
		if strings.Contains(sent, bad) {
			t.Errorf("prompt contains %q", bad)
		}
	}
	for _, id := range ids {
		if id == "" || strings.Contains(sent, id) {
			t.Error("prompt contains a participant id")
		}
	}
	for _, want := range []string{"Onboarding is far too slow", "docs", "more mentors", "When do new staff get a mentor?", "participant_data", "[email]"} {
		if !strings.Contains(sent, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	evs := aiAudits(t, e, "ai.summary")
	if len(evs) != 1 || evs[0].Outcome != "success" || evs[0].TargetID != p.ID || evs[0].ActorID == "" {
		t.Fatalf("audit: %+v", evs)
	}
	if d := evs[0].Detail; strings.Contains(d, "Onboarding") || !strings.Contains(d, `"input_chars"`) || !strings.Contains(d, `"provider":"lan"`) {
		t.Fatalf("audit detail: %s", d)
	}
	if logs := e.logText(); strings.Contains(logs, "Onboarding is far") || strings.Contains(logs, aiTestKey) {
		t.Fatal("logs contain prompt content or the key")
	}
	// One slide only.
	_, one := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary?slide=wc", nil)
	if one.Items != 1 {
		t.Fatalf("slide filter: %+v", one)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/ai/summary?slide=nope", nil); r.code != 404 {
		t.Fatalf("unknown slide: %d", r.code)
	}
}

func TestAISummary_SecurityModeratedFormTextNotSent(t *testing.T) {
	f := newFakeLLM(t, aiSummaryReply)
	e := newEnv(t, withAI(f))
	d := privacyDeck()
	d.Settings.TextModeration = true
	p := e.admin.createPres(d)
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 2})
	a := e.join(p.Code)
	a.respond("fm", model.Answer{Fields: map[string]model.FieldValue{"note": {Text: "UNMODERATED-NOTE"}}})
	_, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
	if out.AI.Reason != "empty" || f.hits.Load() != 0 {
		t.Fatalf("moderated form text must not be sent: %+v hits %d", out.AI, f.hits.Load())
	}
}

func TestAISummary_ResilienceFallbacks(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(*fakeLLM)
		mod    func(*config.AI)
		reason string
	}{
		{"server error", func(f *fakeLLM) { f.status = 500 }, nil, "unavailable"},
		{"rate limited upstream", func(f *fakeLLM) { f.status = 429 }, nil, "rate_limited"},
		{"auth", func(f *fakeLLM) { f.status = 401 }, nil, "auth"},
		{"malformed", func(f *fakeLLM) { f.reply = "Here are the themes: onboarding" }, nil, "invalid_output"},
		{"oversized", func(f *fakeLLM) { f.reply = strings.Repeat("x", 3000) }, func(a *config.AI) { a.MaxOutputChars = 1000 }, "output_too_large"},
		{"timeout", func(f *fakeLLM) { f.delay = 2 * time.Second }, func(a *config.AI) { a.Timeout = 100 * time.Millisecond }, "timeout"},
		{"input too large", nil, func(a *config.AI) { a.MaxInputChars = 3000 }, "input_too_large"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeLLM(t, aiSummaryReply)
			if c.setup != nil {
				c.setup(f)
			}
			opts := []func(*config.AI){}
			if c.mod != nil {
				opts = append(opts, c.mod)
			}
			e := newEnv(t, withAI(f, opts...))
			p := fillPrivacyDeck(t, e)
			r, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
			if r.code != 200 || out.AI.Source != "fallback" || out.AI.Reason != c.reason || len(out.Themes) == 0 {
				t.Fatalf("%d %s", r.code, r.body)
			}
			evs := aiAudits(t, e, "ai.summary")
			if len(evs) != 1 || evs[0].Outcome != "fallback" || !strings.Contains(evs[0].Detail, c.reason) {
				t.Fatalf("audit: %+v", evs)
			}
		})
	}
}

func TestAI_LogicPerPresentationOptOut(t *testing.T) {
	f := newFakeLLM(t, aiSummaryReply)
	e := newEnv(t, withAI(f))
	d := privacyDeck()
	d.Settings.AIOptOut = true
	p := e.admin.createPres(d)
	if !p.Settings.AIOptOut {
		t.Fatal("opt-out not stored")
	}
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.join(p.Code).respond("ot", model.Answer{Text: "private thoughts"})
	for _, path := range []string{"/ai/summary", "/ai/followups"} {
		_, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+path, nil)
		if out.AI.Source != "fallback" || out.AI.Reason != "opted_out" {
			t.Fatalf("%s: %+v", path, out.AI)
		}
	}
	if f.hits.Load() != 0 {
		t.Fatal("provider called for an opted-out presentation")
	}
	if evs := aiAudits(t, e, "ai.summary"); len(evs) != 1 || !strings.Contains(evs[0].Detail, "opted_out") {
		t.Fatalf("audit: %+v", evs)
	}
}

func TestAI_SecurityPerUserRateLimit(t *testing.T) {
	f := newFakeLLM(t, aiSummaryReply)
	e := newEnv(t, withAI(f, func(a *config.AI) { a.RateLimitPerHour = 1 }))
	p := fillPrivacyDeck(t, e)
	_, first := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
	_, second := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
	if first.AI.Source != "ai" || second.AI.Source != "fallback" || second.AI.Reason != "rate_limited" || f.hits.Load() != 1 {
		t.Fatalf("first %+v second %+v hits %d", first.AI, second.AI, f.hits.Load())
	}
	// Another user has their own budget.
	other := e.user("other@x.se", auth.RoleAdmin)
	if _, out := aiCall(t, other, "POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil); out.AI.Source != "ai" {
		t.Fatalf("other user: %+v", out.AI)
	}
}

func TestAI_SecurityCSRFAndRoles(t *testing.T) {
	f := newFakeLLM(t, aiQuestionsReply)
	e := newEnv(t, withAI(f))
	p := fillPrivacyDeck(t, e)
	noCSRF := *e.admin
	noCSRF.csrf = ""
	for _, path := range []string{"/api/v1/presentations/" + p.ID + "/ai/summary", "/api/v1/presentations/" + p.ID + "/ai/followups", "/api/v1/ai/questions"} {
		if r := noCSRF.do("POST", path, "# A\n- b"); r.code != 403 || r.errCode() != "csrf" {
			t.Errorf("%s without CSRF: %d", path, r.code)
		}
	}
	analyst := e.user("ana@x.se", auth.RoleAnalyst)
	if r := analyst.raw("POST", "/api/v1/ai/questions", strings.NewReader("# A\n- b"), map[string]string{"Content-Type": "text/plain"}); r.code != 403 {
		t.Fatalf("analyst questions: %d", r.code)
	}
	stranger := e.user("str@x.se", auth.RolePresenter)
	if r := stranger.do("POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil); r.code != 404 {
		t.Fatalf("IDOR: %d", r.code)
	}
	if f.hits.Load() != 0 {
		t.Fatal("provider called for a refused request")
	}
}

func TestAIQuestions_LogicAndFallback(t *testing.T) {
	f := newFakeLLM(t, aiQuestionsReply)
	e := newEnv(t, withAI(f))
	outline := "# Strategy 2027\n- Growth\n- Quality\n\nContact: boss@example.com\n\n# What worries you?"
	post := func() (resp, aiResp) {
		r := e.admin.raw("POST", "/api/v1/ai/questions?language=sv&qa=1&rating=0", strings.NewReader(outline), map[string]string{"Content-Type": "text/plain"})
		var out aiResp
		if r.code == 200 {
			r.json(t, &out)
		}
		return r, out
	}
	r, out := post()
	if r.code != 200 || out.AI.Source != "ai" || len(out.Pres.Slides) != 3 || out.Pres.Slides[2].Type != model.QA || out.Pres.Settings.Language != "sv" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if !strings.Contains(out.Pres.Slides[0].Notes, "AI") || strings.Contains(f.sent(), "boss@example.com") {
		t.Fatalf("notes %q / e-mail sent", out.Pres.Slides[0].Notes)
	}
	if err := model.Normalize(&out.Pres); err != nil {
		t.Fatal(err)
	}
	if evs := aiAudits(t, e, "ai.questions"); len(evs) != 1 || evs[0].Outcome != "success" || evs[0].TargetType != "convert" {
		t.Fatalf("audit: %+v", evs)
	}
	// Invalid output: the deterministic generator answers instead.
	f.mu.Lock()
	f.reply = `{"slides":[{"type":"form","title":"x"}]}`
	f.mu.Unlock()
	r, out = post()
	if r.code != 200 || out.AI.Source != "fallback" || out.AI.Reason != "invalid_output" || len(out.Pres.Slides) < 2 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Broken input is still a client error.
	if r := e.admin.raw("POST", "/api/v1/ai/questions", strings.NewReader("PK\x03\x04garbage"), nil); r.code != 422 {
		t.Fatalf("bad pptx: %d", r.code)
	}
}

func TestAIQuestions_EdgeDisabledUsesDeterministic(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/ai/questions?title=X&language=zz", strings.NewReader("# Goals?\n- A\n- B"), map[string]string{"Content-Type": "text/plain"})
	var out aiResp
	r.json(t, &out)
	if r.code != 200 || out.AI.Source != "fallback" || out.AI.Reason != "disabled" || len(out.Pres.Slides) == 0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if len(aiAudits(t, e, "ai.questions")) != 0 {
		t.Fatal("audited while disabled")
	}
}

func TestAIFollowUps_LogicAndFallback(t *testing.T) {
	f := newFakeLLM(t, aiFollowReply)
	e := newEnv(t, withAI(f))
	p := fillPrivacyDeck(t, e)
	r, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/followups", nil)
	if r.code != 200 || out.AI.Source != "ai" || len(out.Suggestions) != 1 || out.Suggestions[0]["rationale"] == "" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	sent := f.sent()
	if !strings.Contains(sent, "Alpha: 1 (100%)") || strings.Contains(sent, "Ada Lovelace") || strings.Contains(sent, "SECRET-HIDDEN") {
		t.Fatalf("prompt: %s", sent)
	}
	f.mu.Lock()
	f.status = 503
	f.mu.Unlock()
	_, out = aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+"/ai/followups", nil)
	if out.AI.Source != "fallback" || len(out.Suggestions) == 0 {
		t.Fatalf("fallback: %+v", out)
	}
	if evs := aiAudits(t, e, "ai.followups"); len(evs) != 2 {
		t.Fatalf("audit: %d", len(evs))
	}
}

func TestAI_EdgeEmptyPresentation(t *testing.T) {
	f := newFakeLLM(t, aiFollowReply)
	e := newEnv(t, withAI(f))
	p := e.admin.createPres(privacyDeck())
	for _, path := range []string{"/ai/summary", "/ai/followups"} {
		_, out := aiCall(t, e.admin, "POST", "/api/v1/presentations/"+p.ID+path, nil)
		if out.AI.Source != "fallback" || out.AI.Reason != "empty" {
			t.Fatalf("%s: %+v", path, out.AI)
		}
	}
	if f.hits.Load() != 0 {
		t.Fatal("empty data must not be sent")
	}
}

func TestAI_LogicStatusAndOverview(t *testing.T) {
	f := newFakeLLM(t, "{}")
	e := newEnv(t, withAI(f))
	var st struct {
		Enabled   bool                `json:"enabled"`
		Providers []map[string]string `json:"providers"`
		Residency []string            `json:"residency"`
	}
	e.admin.do("GET", "/api/v1/ai", nil).json(t, &st)
	if !st.Enabled || len(st.Providers) != 1 || st.Providers[0]["residency"] != "local" || st.Residency[0] != "local" {
		t.Fatalf("status: %+v", st)
	}
	r := e.admin.do("GET", "/api/v1/admin/overview", nil)
	if strings.Contains(string(r.body), aiTestKey) || !strings.Contains(string(r.body), `"model":"test-model"`) {
		t.Fatalf("overview: %s", r.body)
	}
}

func TestAI_ConcurrencyParallelSummaries(t *testing.T) {
	f := newFakeLLM(t, aiSummaryReply)
	e := newEnv(t, withAI(f, func(a *config.AI) { a.RateLimitPerHour = 1000; a.MaxConcurrent = 2 }))
	p := fillPrivacyDeck(t, e)
	f.mu.Lock()
	f.delay = 100 * time.Millisecond
	f.mu.Unlock()
	var wg sync.WaitGroup
	var ai, busy atomic.Int32
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/ai/summary", nil)
			var out aiResp
			_ = json.Unmarshal(r.body, &out)
			switch out.AI.Source + "/" + out.AI.Reason {
			case "ai/":
				ai.Add(1)
			case "fallback/busy":
				busy.Add(1)
			}
		}()
	}
	wg.Wait()
	if ai.Load() < 1 || ai.Load()+busy.Load() != 6 {
		t.Fatalf("ai %d busy %d", ai.Load(), busy.Load())
	}
}
