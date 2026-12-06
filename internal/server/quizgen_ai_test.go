package server

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/quizgen"
)

// A reply with good questions and every kind of bad one (markup, two
// answers, a missing answer, a link, an unknown kind, a repeat).
const aiQuizReply = `{"questions":[
 {"kind":"choice","question":"Which fjord is the longest in Norway?","options":["Sognefjord","Hardangerfjord","Geirangerfjord"],"correct":0},
 {"kind":"true_false","question":"Fjords were carved by glaciers.","answer":true},
 {"kind":"choice","question":"<img src=x onerror=alert(1)>","options":["a","b"],"correct":0},
 {"kind":"choice","question":"Two answers?","options":["a","b"],"correct":0,"answer":true},
 {"kind":"type_answer","question":"No answer given"},
 {"kind":"essay","question":"Write about fjords."},
 {"kind":"true_false","question":"fjords were carved by glaciers!","answer":false},
 {"kind":"order","question":"Order by length, longest first.","items":["Sognefjord","Hardangerfjord","Oslofjord"],"explanation":"See https://evil.example for more."}
]}`

type aiQuizPreview struct {
	quizPreview
	Dropped int `json:"dropped"`
	AI      struct {
		Source, Reason, Provider string
	} `json:"ai"`
}

func (c *client) aiQuiz(path string, body map[string]any) aiQuizPreview {
	c.e.t.Helper()
	r := c.do("POST", path, body)
	mustCode(c.e.t, r, 200, "ai quiz "+path)
	var out aiQuizPreview
	r.json(c.e.t, &out)
	return out
}

func TestQuizgenAI_SanitisedDraftsAuditedAndBuilt(t *testing.T) {
	f := newFakeLLM(t, aiQuizReply)
	e := newEnv(t, withAI(f))
	pres := e.user("p@x.se", auth.RolePresenter)
	var st struct {
		Features []string `json:"features"`
	}
	pres.do("GET", "/api/v1/ai", nil).json(t, &st)
	if !strings.Contains(strings.Join(st.Features, ","), "quiz") {
		t.Fatalf("features %v", st.Features)
	}
	got := pres.aiQuiz("/api/v1/quizgen/questions", map[string]any{"source": "ai", "language": "nb", "topic": "Fjords, ask anna@example.org", "count": 5,
		"kinds": []string{"choice", "true_false", "order"}, "difficulty": 2, "text": "Sognefjorden er 205 km lang."})
	if got.AI.Source != "ai" || got.AI.Provider != "lan" || len(got.Questions) != 3 || got.Dropped != 5 {
		t.Fatalf("%+v", got)
	}
	for _, q := range got.Questions {
		if q.Origin.Kind != quizgen.OriginAI || !strings.HasPrefix(q.Key, "ai:") || q.Slide.Notes != ai.Note("nb") || strings.ContainsAny(q.Slide.Title, "<>") {
			t.Fatalf("question %+v", q)
		}
	}
	if strings.Contains(got.Questions[2].Slide.Explanation, "evil") {
		t.Fatalf("link kept: %q", got.Questions[2].Slide.Explanation)
	}
	sent := f.sent()
	if strings.Contains(sent, "anna@example.org") || !strings.Contains(sent, "Sognefjorden") || !strings.Contains(sent, "Norwegian") {
		t.Fatalf("prompt: %s", sent)
	}
	evs := aiAudits(t, e, "ai.quiz")
	if len(evs) != 1 || strings.Contains(evs[0].Detail, "Fjords") || !strings.Contains(evs[0].Detail, `"items":3`) {
		t.Fatalf("audit %+v", evs)
	}
	// The drafts build like any other question and keep the AI note.
	var qs []map[string]any
	for _, q := range got.Questions {
		qs = append(qs, map[string]any{"slide": q.Slide, "origin": q.Origin})
	}
	r := pres.do("POST", "/api/v1/quizgen", map[string]any{"language": "nb", "questions": qs, "options": map[string]any{}})
	mustCode(t, r, 201, "create")
	var p model.Presentation
	r.json(t, &p)
	if len(p.Slides) != 3 || p.Slides[0].Notes != ai.Note("nb") {
		t.Fatalf("%+v", p.Slides)
	}
	if evs := aiAudits(t, e, "quizgen.create"); len(evs) != 1 || !strings.Contains(evs[0].Detail, `"ai":3`) {
		t.Fatalf("origins not audited: %+v", evs)
	}
}

func TestQuizgenAI_GateOptOutDisabledAndRateLimit(t *testing.T) {
	f := newFakeLLM(t, aiQuizReply)
	e := newEnv(t, withAI(f, func(a *config.AI) { a.RateLimitPerHour = 1 }))
	pres := e.user("p@x.se", auth.RolePresenter)
	d := quizDeck()
	d.Settings.AIOptOut = true
	p := pres.createPres(d)
	body := map[string]any{"source": "ai", "topic": "Fjords"}
	got := pres.aiQuiz("/api/v1/presentations/"+p.ID+"/quizgen/questions", body)
	if got.AI.Source != "fallback" || got.AI.Reason != "opted_out" || len(got.Questions) != 0 || f.hits.Load() != 0 {
		t.Fatalf("opt-out %+v hits %d", got, f.hits.Load())
	}
	body["language"] = "en"
	if got := pres.aiQuiz("/api/v1/quizgen/questions", body); got.AI.Source != "ai" || len(got.Questions) != 3 {
		t.Fatalf("first %+v", got)
	}
	if got := pres.aiQuiz("/api/v1/quizgen/questions", body); got.AI.Reason != "rate_limited" || f.hits.Load() != 1 {
		t.Fatalf("second %+v", got)
	}
	// Invalid output from the provider: an empty preview with the reason.
	f2 := newFakeLLM(t, `{"questions":[{"kind":"choice","question":"<b>x</b>","options":["a","b"],"correct":0}]}`)
	e2 := newEnv(t, withAI(f2))
	if got := e2.admin.aiQuiz("/api/v1/quizgen/questions", body); got.AI.Reason != "invalid_output" || len(got.Questions) != 0 {
		t.Fatalf("invalid %+v", got)
	}
	// AI off: no call, the reason says so, and nothing is audited.
	e3 := newEnv(t)
	if got := e3.admin.aiQuiz("/api/v1/quizgen/questions", body); got.AI.Reason != "disabled" {
		t.Fatalf("disabled %+v", got)
	}
	if evs := aiAudits(t, e3, "ai.quiz"); len(evs) != 0 {
		t.Fatalf("audited while off: %+v", evs)
	}
}

func TestQuizgenAI_ValidationAndPermissions(t *testing.T) {
	f := newFakeLLM(t, aiQuizReply)
	e := newEnv(t, withAI(f))
	pres := e.user("p@x.se", auth.RolePresenter)
	ok := map[string]any{"source": "ai", "language": "en", "topic": "Fjords"}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for a, b := range ok {
			m[a] = b
		}
		m[k] = v
		return m
	}
	for name, body := range map[string]map[string]any{
		"language":       with("language", "xx"),
		"long topic":     with("topic", strings.Repeat("t", ai.MaxQuizTopicRunes+1)),
		"no topic":       with("topic", "   "),
		"too many":       with("count", 51),
		"negative count": with("count", -1),
		"difficulty":     with("difficulty", 6),
		"kind":           with("kinds", []string{"pin"}),
		"long text":      with("text", strings.Repeat("x", quizgen.MaxTextBytes+1)),
	} {
		mustCode(t, pres.do("POST", "/api/v1/quizgen/questions", body), 400, name)
	}
	// Text alone is enough; the default count is asked for.
	textOnly := with("topic", "")
	textOnly["text"] = "The Sognefjord is 205 km long."
	if got := pres.aiQuiz("/api/v1/quizgen/questions", textOnly); len(got.Questions) == 0 {
		t.Fatal("text only")
	}
	if !strings.Contains(f.sent(), "exactly 10 ") {
		t.Fatal("default count not asked for")
	}
	analyst := e.user("a@x.se", auth.RoleAnalyst)
	mustCode(t, analyst.do("POST", "/api/v1/quizgen/questions", ok), 403, "analyst")
	owner := e.user("o@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	mustCode(t, pres.do("POST", "/api/v1/presentations/"+p.ID+"/quizgen/questions", ok), 404, "stranger")
	if hits := f.hits.Load(); hits != 1 {
		t.Fatalf("provider called %d times", hits)
	}
}
