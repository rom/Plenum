package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func newTypesDeck() *model.Presentation {
	correct := 437.0
	return &model.Presentation{Title: "New types", Settings: model.Settings{ResultsOnPhones: true},
		Slides: []model.Slide{
			{ID: "nu", Type: model.Number, Title: "Beans?", MaxValue: 1000, CorrectValue: &correct, Unit: "beans"},
			{ID: "pt", Type: model.Points, Title: "Spend", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
			{ID: "mx", Type: model.Matrix, Title: "Place", Options: []model.Option{{ID: "a", Label: "A"}}, XLabel: "Effort", YLabel: "Impact",
				Quadrants: []string{"Quick wins", "Big bets", "Fill-ins", "Money pit"}},
			{ID: "pn", Type: model.Pin, Title: "Where?", MaxPins: 2},
			{ID: "fm", Type: model.Form, Title: "Sign up", Fields: []model.FormField{
				{ID: "name", Label: "Name", Kind: model.ShortText, Required: true},
				{ID: "mail", Label: "E-mail", Kind: model.Email},
			}},
		}}
}

func TestParticipant_InteractiveTypesFlow(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(newTypesDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)

	// Number: raw JSON payloads as a phone sends them.
	send := func(slide, answer string) resp {
		return a.do("POST", "/api/v1/live/"+p.Code+"/respond", `{"slide_id":"`+slide+`","answer":`+answer+`}`)
	}
	if r := send("nu", `{"number":436.5}`); r.code != 400 || r.errCode() != "invalid" {
		t.Fatalf("off-step number: %d %s", r.code, r.body)
	}
	for _, bad := range []string{`{"number":"437"}`, `{"number":1e999}`, `{"number":NaN}`, `{"number":5,"extra":1}`} {
		if r := send("nu", bad); r.code != 400 {
			t.Errorf("%s: %d", bad, r.code)
		}
	}
	if r := send("nu", `{"number":400}`); r.code != 200 {
		t.Fatalf("number: %d %s", r.code, r.body)
	}
	var st live.ParticipantFrame
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if st.Slide.CorrectValue != nil || st.Results == nil || st.Results.Number.Correct != nil {
		t.Fatalf("correct value leaked: %+v", st.Results)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "reveal"}); r.code != 200 {
		t.Fatalf("reveal: %d", r.code)
	}
	a.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if st.Slide.CorrectValue == nil || *st.Results.Number.Correct != 437 {
		t.Fatalf("after reveal: %+v", st.Slide)
	}
	if r := send("nu", `{"number":437}`); r.code != 409 || r.errCode() != "locked" {
		t.Fatalf("answer after reveal: %d %s", r.code, r.body)
	}

	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send("pt", `{"points":{"a":70,"b":31}}`); r.code != 400 {
		t.Fatalf("over budget: %d", r.code)
	}
	if r := send("pt", `{"points":{"a":70,"b":30}}`); r.code != 200 {
		t.Fatalf("points: %d %s", r.code, r.body)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "reveal"}); r.code != 400 {
		t.Fatalf("reveal on points: %d", r.code)
	}

	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send("mx", `{"positions":{"a":{"x":11,"y":2}}}`); r.code != 400 {
		t.Fatalf("matrix out of range: %d", r.code)
	}
	if r := send("mx", `{"positions":{"a":{"x":2.5,"y":9}}}`); r.code != 200 {
		t.Fatalf("matrix: %d %s", r.code, r.body)
	}

	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send("pn", `{"pins":[{"x":0.1,"y":0.2},{"x":0.3,"y":0.4},{"x":0.5,"y":0.6}]}`); r.code != 400 {
		t.Fatalf("too many pins: %d", r.code)
	}
	if r := send("pn", `{"pins":[{"x":0.1,"y":0.2}]}`); r.code != 200 {
		t.Fatalf("pin: %d %s", r.code, r.body)
	}

	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := send("fm", `{"fields":{"mail":"a@b.se"}}`); r.code != 400 || !strings.Contains(string(r.body), "fields.name") {
		t.Fatalf("missing required: %d %s", r.code, r.body)
	}
	if r := send("fm", `{"fields":{"name":{"x":1}}}`); r.code != 400 {
		t.Fatalf("object value: %d", r.code)
	}
	if r := send("fm", `{"fields":{"name":"Ödön","mail":"odon@example.fi"}}`); r.code != 200 {
		t.Fatalf("form: %d %s", r.code, r.body)
	}
	// Resubmitting replaces the earlier submission.
	if r := send("fm", `{"fields":{"name":"Ödön Ö"}}`); r.code != 200 {
		t.Fatalf("form resubmit: %d", r.code)
	}
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Answers["fm"].Fields["name"].Text != "Ödön Ö" || *mine.Answers["nu"].Number != 400 || mine.Answers["pt"].Points["a"] != 70 {
		t.Fatalf("mine %+v", mine.Answers)
	}

	// Results API and export include the new types.
	var res struct {
		Slides []struct {
			Slide   model.Slide   `json:"slide"`
			Results *live.Results `json:"results"`
		} `json:"slides"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &res)
	if res.Slides[0].Results.Number.Count != 1 || res.Slides[1].Results.Points[0].Total != 70 || res.Slides[4].Results.Fields[0].Texts[0] != "Ödön Ö" {
		t.Fatalf("results %+v", res.Slides)
	}
	r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil)
	csv := string(r.body)
	for _, want := range []string{"# Form 5", "Participant,Round,Time (UTC),Name,E-mail", "Ödön Ö", "400 beans", "A: 70; B: 30", "A: (25, 90)"} {
		if !strings.Contains(csv, want) {
			t.Errorf("csv missing %q:\n%s", want, csv)
		}
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/xlsx", nil); r.code != 200 || !bytes.HasPrefix(r.body, []byte("PK")) {
		t.Fatalf("xlsx %d", r.code)
	}
}

func TestPresentation_InteractiveYAMLRoundTrip(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(newTypesDeck())
	r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/document?format=yaml", nil)
	if r.code != 200 || !strings.Contains(string(r.body), "correct_value: 437") || !strings.Contains(string(r.body), "kind: email") {
		t.Fatalf("yaml export: %d\n%s", r.code, r.body)
	}
	r2 := e.admin.raw("POST", "/api/v1/presentations/import", bytes.NewReader(r.body), map[string]string{"Content-Type": "application/yaml"})
	if r2.code != 201 {
		t.Fatalf("re-import: %d %s", r2.code, r2.body)
	}
	var q model.Presentation
	r2.json(t, &q)
	if len(q.Slides) != 5 || q.Slides[2].Quadrants[0] != "Quick wins" || q.Slides[4].Fields[1].Kind != model.Email || *q.Slides[0].CorrectValue != 437 {
		t.Fatalf("%+v", q.Slides)
	}
	// Invalid settings for the new types are refused with a field path.
	bad := newTypesDeck()
	bad.Slides[0].MinValue, bad.Slides[0].MaxValue = 10, 5
	if r := e.admin.do("POST", "/api/v1/presentations/import", bad); r.code != 400 || !strings.Contains(string(r.body), "slides[0].max_value") {
		t.Fatalf("bad number range: %d %s", r.code, r.body)
	}
}
