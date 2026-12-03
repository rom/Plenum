package server

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

const everydayYAML = `title: Everyday
settings:
  pace: presenter
slides:
  - id: mc
    type: multiple_choice
    title: Pick one
    timer: 45
    options: [{id: a, label: A}, {id: b, label: B}]
  - id: skip
    type: content
    title: Backup slide
    hidden: true
  - id: chart
    type: content
    title: Sales
    data_chart:
      type: column
      labels: ["=1+1", Q2]
      series: [{name: Revenue, values: [10, -2.5]}]
  - id: qz
    type: quiz
    title: Quiz
    time_limit: 15
    timer: 30
    options: [{id: a, label: Yes}, {id: b, label: No}]
    correct: [a]
`

func TestEveryday_LogicYAMLRoundTrip(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(everydayYAML), map[string]string{"Content-Type": "application/yaml"})
	if r.code != 201 {
		t.Fatalf("import: %d %s", r.code, r.body)
	}
	var p model.Presentation
	r.json(t, &p)
	if p.Slides[0].Timer != 45 || !p.Slides[1].Hidden || p.Slides[3].Timer != 0 || p.Slides[3].TimeLimit != 15 {
		t.Fatalf("imported = %+v", p.Slides)
	}
	doc := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/document?format=yaml", nil)
	if !strings.Contains(string(doc.body), "timer: 45") || !strings.Contains(string(doc.body), "hidden: true") {
		t.Fatalf("export lacks hidden/timer:\n%s", doc.body)
	}
	again := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(string(doc.body)), map[string]string{"Content-Type": "application/yaml"})
	var q model.Presentation
	again.json(t, &q)
	if q.Slides[0].Timer != 45 || !q.Slides[1].Hidden {
		t.Fatalf("re-imported = %+v", q.Slides)
	}
}

func TestEveryday_NegativeTimerValidation(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(simpleDeck("Deck"))
	for _, v := range []any{-5, 0.5, 9, model.MaxTimer + 1, "30", 1e12} {
		body := map[string]any{"title": "Deck", "slides": []map[string]any{{"id": p.Slides[0].ID, "type": "word_cloud", "title": "W", "timer": v}}}
		r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, body)
		if r.code != 400 {
			t.Errorf("timer %v: %d %s", v, r.code, r.body)
		}
	}
	body := map[string]any{"title": "Deck", "slides": []map[string]any{{"type": "word_cloud", "title": "W", "timer": 10, "hidden": true}}}
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, body); r.code != 200 {
		t.Fatalf("valid timer: %d %s", r.code, r.body)
	}
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "Deck", "slides": []map[string]any{{"type": "word_cloud", "title": "W", "hidden": "yes"}}}); r.code != 400 {
		t.Fatalf("hidden as string: %d", r.code)
	}
}

func TestEveryday_LogicTimerAndHiddenLive(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(everydayYAML), map[string]string{"Content-Type": "application/yaml"})
	var p model.Presentation
	r.json(t, &p)
	e.admin.control(p.ID, live.Control{Action: "start"})
	var snap live.PresenterFrame
	e.admin.control(p.ID, live.Control{Action: "timer_start"}).json(t, &snap)
	if snap.Timer == nil || !snap.Timer.Running || snap.Timer.Duration != 45 || snap.Next == nil || snap.Next.ID != "chart" {
		t.Fatalf("presenter frame = %+v next=%+v", snap.Timer, snap.Next)
	}
	if len(snap.HiddenSlides) != 1 || snap.HiddenSlides[0] != 1 {
		t.Fatalf("hidden slides = %v", snap.HiddenSlides)
	}
	ph := e.join(p.Code)
	var pf live.ParticipantFrame
	ph.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &pf)
	if pf.Timer == nil || !pf.Timer.Running || pf.Slide.Timer != 45 {
		t.Fatalf("participant timer = %+v", pf.Timer)
	}
	for _, a := range []string{"timer_pause", "timer_add", "timer_start", "timer_stop"} {
		if r := e.admin.control(p.ID, live.Control{Action: a}); r.code != 200 {
			t.Fatalf("%s: %d %s", a, r.code, r.body)
		}
	}
	if r := e.admin.control(p.ID, live.Control{Action: "timer_pause"}); r.code != 400 || r.errCode() != "bad_action" {
		t.Fatalf("pause when stopped: %d", r.code)
	}
	e.admin.control(p.ID, live.Control{Action: "next"}).json(t, &snap)
	if snap.State.SlideIndex != 2 {
		t.Fatalf("next did not skip the hidden slide: %d", snap.State.SlideIndex)
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := e.admin.control(p.ID, live.Control{Action: "timer_start"}); r.code != 400 {
		t.Fatalf("timer on quiz: %d", r.code)
	}
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 1}).json(t, &snap)
	if snap.Slide == nil || snap.Slide.ID != "skip" {
		t.Fatal("goto a hidden slide must work")
	}
}

func TestEveryday_SecurityTimerControlsNeedPresenter(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(everydayYAML), map[string]string{"Content-Type": "application/yaml"})
	var p model.Presentation
	r.json(t, &p)
	e.admin.control(p.ID, live.Control{Action: "start"})
	other := e.user("other@example.com", "presenter")
	if r := other.control(p.ID, live.Control{Action: "timer_start"}); r.code != 404 {
		t.Fatalf("foreign timer control: %d", r.code)
	}
	ph := e.join(p.Code)
	if r := ph.do("POST", "/api/v1/presentations/"+p.ID+"/live", live.Control{Action: "timer_stop"}); r.code != 401 {
		t.Fatalf("participant timer control: %d", r.code)
	}
}

func TestEveryday_LogicChartsInResultsAndExport(t *testing.T) {
	e := newEnv(t)
	r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(everydayYAML), map[string]string{"Content-Type": "application/yaml"})
	var p model.Presentation
	r.json(t, &p)
	var res struct {
		Slides []slideResults `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	found := false
	for _, s := range res.Slides {
		if s.Slide.ID == "chart" && s.Slide.DataChart != nil && s.Slide.DataChart.Series[0].Values[1] == -2.5 {
			found = true
		}
	}
	if !found {
		t.Fatal("results lack the data chart slide")
	}
	csv := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil)
	body := string(csv.body)
	for _, want := range []string{"# Chart 3", "Label,Revenue", "'=1+1,10", "Q2,-2.5"} {
		if !strings.Contains(body, want) {
			t.Fatalf("CSV lacks %q:\n%s", want, body)
		}
	}
	x := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/xlsx", nil)
	if x.code != 200 || !strings.Contains(string(x.body), "sheet") {
		t.Fatalf("xlsx: %d", x.code)
	}
}
