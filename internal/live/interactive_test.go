package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func f64(v float64) *float64 { return &v }
func bln(v bool) *bool       { return &v }

// newDeck has one slide of every newer interactive type.
func newDeck() *model.Presentation {
	p := &model.Presentation{ID: "pres2", Title: "New", Code: "654321", Settings: model.Settings{},
		Slides: []model.Slide{
			{ID: "pt", Type: model.Points, Title: "PT", Options: []model.Option{opt("a", "A"), opt("b", "B"), opt("c", "C")}, Budget: 100},
			{ID: "nu", Type: model.Number, Title: "NU", MinValue: 0, MaxValue: 1000, Step: 1, CorrectValue: f64(437), Unit: "beans"},
			{ID: "mx", Type: model.Matrix, Title: "MX", Options: []model.Option{opt("x", "X"), opt("y", "Y")}, XLabel: "Effort", YLabel: "Impact"},
			{ID: "pn", Type: model.Pin, Title: "PN", MaxPins: 3},
			{ID: "fm", Type: model.Form, Title: "FM", Fields: []model.FormField{
				{ID: "name", Label: "Name", Kind: model.ShortText, Required: true},
				{ID: "mail", Label: "Mail", Kind: model.Email},
				{ID: "team", Label: "Team", Kind: model.SingleChoice, Options: []model.Option{opt("r", "Red"), opt("b", "Blue")}},
				{ID: "ok", Label: "OK", Kind: model.Checkbox},
				{ID: "age", Label: "Age", Kind: model.NumberField},
				{ID: "stars", Label: "Stars", Kind: model.Rating},
				{ID: "day", Label: "Day", Kind: model.Date},
			}},
			{ID: "nx", Type: model.Number, Title: "No correct"},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func respondOK(t *testing.T, s *Session, pid, slide string, a model.Answer) {
	t.Helper()
	if _, err := s.Respond(pid, slide, a); err != nil {
		t.Fatalf("%s %s: %v", pid, slide, err)
	}
}

func TestRespond_PointsLogic(t *testing.T) {
	_, s, ck, _ := started(t, newDeck())
	pids := join(t, s, 3)
	respondOK(t, s, pids[0], "pt", model.Answer{Points: map[string]int{"a": 60, "b": 40}})
	ck.add(time.Millisecond)
	respondOK(t, s, pids[1], "pt", model.Answer{Points: map[string]int{"b": 100}})
	// A second answer replaces the first.
	respondOK(t, s, pids[2], "pt", model.Answer{Points: map[string]int{"c": 10}})
	respondOK(t, s, pids[2], "pt", model.Answer{Points: map[string]int{"c": 30, "a": 30}})
	if _, err := s.Respond(pids[0], "pt", model.Answer{Points: map[string]int{"a": 101}}); !model.IsValidation(err) {
		t.Fatalf("over budget: %v", err)
	}
	r := s.Snapshot().Results
	if r.Respondents != 3 || len(r.Points) != 3 {
		t.Fatalf("%+v", r)
	}
	// B: 140/3 = 46.7, A: 90/3 = 30, C: 30/3 = 10; sorted by total.
	want := []PointsResult{{ID: "b", Label: "B", Average: 46.7, Total: 140, Count: 2}, {ID: "a", Label: "A", Average: 30, Total: 90, Count: 2}, {ID: "c", Label: "C", Average: 10, Total: 30, Count: 1}}
	if !reflect.DeepEqual(r.Points, want) {
		t.Fatalf("got %+v", r.Points)
	}
}

func TestRespond_NumberRevealSecurity(t *testing.T) {
	p := newDeck()
	p.Settings.ResultsOnPhones = true
	_, s, _, _ := started(t, p)
	goTo(t, s, "nu")
	pids := join(t, s, 4)
	for i, v := range []float64{400, 500, 437, 10} {
		respondOK(t, s, pids[i], "nu", model.Answer{Number: f64(v)})
	}
	// Before the reveal: no correct value anywhere participants can see.
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "437") || strings.Contains(string(b), "correct_value") {
		t.Fatalf("correct value leaked before reveal: %s", b)
	}
	// The presenter (console, export) sees it; the screen shows it only
	// once state.revealed is set, as for quizzes.
	pr := s.Snapshot()
	if pr.Results.Number.Correct == nil || *pr.Results.Number.Correct != 437 || pr.State.Revealed {
		t.Fatalf("presenter: %+v", pr.Results.Number)
	}
	if r, _ := s.ResultsFor("nu"); r.Number.Correct == nil {
		t.Fatal("ResultsFor must include the correct value")
	}
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	f := s.ParticipantSnapshot()
	if f.Slide.CorrectValue == nil || *f.Slide.CorrectValue != 437 || f.Results == nil || *f.Results.Number.Correct != 437 || !f.ResultsVisible {
		t.Fatalf("after reveal: %+v", f)
	}
	// Guesses close once the answer is shown.
	if _, err := s.Respond(pids[3], "nu", model.Answer{Number: f64(437)}); !errors.Is(err, ErrLocked) {
		t.Fatalf("answer after reveal: %v", err)
	}
	// Leaving and coming back hides it again.
	goTo(t, s, "mx")
	goTo(t, s, "nu")
	if f := s.ParticipantSnapshot(); f.Slide.CorrectValue != nil {
		t.Fatal("reveal must not survive navigation")
	}
	// Reveal needs a correct value.
	goTo(t, s, "nx")
	if err := s.Control(Control{Action: "reveal"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("reveal without a correct value: %v", err)
	}
	goTo(t, s, "pt")
	if err := s.Control(Control{Action: "reveal"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("reveal on points: %v", err)
	}
}

func TestRespond_NumberAudiencePaceSecurity(t *testing.T) {
	p := newDeck()
	p.Settings.Pace = "audience"
	_, s, _, _ := started(t, p)
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "correct_value") || strings.Contains(string(b), "437") {
		t.Fatalf("audience frame: %s", b)
	}
	// The phone's own window (read-ahead) has the question, not its answer.
	b, _ = json.Marshal(aheadAll(t, s, join(t, s, 1)[0]))
	if strings.Contains(string(b), "correct_value") || strings.Contains(string(b), "437") || !strings.Contains(string(b), `"max_value":1000`) {
		t.Fatalf("audience window: %s", b)
	}
}

func TestTallyNumber_Logic(t *testing.T) {
	sl := &model.Slide{ID: "n", Type: model.Number, Title: "n", MinValue: 0, MaxValue: 100, Step: 0.5}
	d := newSlideData(0)
	for i, v := range []float64{1, 2, 2, 3.5, 10} {
		d.responses[fmt.Sprint("p", i)] = &store.Response{ParticipantID: fmt.Sprint("p", i), Answer: model.Answer{Number: f64(v)}}
	}
	d.responses["bad"] = &store.Response{ParticipantID: "bad", Answer: model.Answer{Number: f64(math.NaN())}}
	d.responses["none"] = &store.Response{ParticipantID: "none"}
	r := tally(sl, d, nil, true, true).Number
	if r.Count != 5 || r.Mean != 3.7 || r.Median != 2 || r.Min != 1 || r.Max != 10 || r.Correct != nil {
		t.Fatalf("%+v", r)
	}
	// 1..10 in steps of 0.5 is 19 values: one bar per value.
	if len(r.Bins) != 19 || r.Bins[0] != (Bin{From: 1, To: 1, Count: 1}) || r.Bins[2].Count != 2 || r.Bins[18] != (Bin{From: 10, To: 10, Count: 1}) {
		t.Fatalf("bins %+v", r.Bins)
	}
	// Even count: the median is the mean of the middle pair.
	delete(d.responses, "p4")
	if r := tally(sl, d, nil, true, true).Number; r.Median != 2 || r.Mean != 2.13 {
		t.Fatalf("even median %+v", r)
	}
	empty := tally(sl, newSlideData(0), nil, true, true).Number
	if empty.Count != 0 || empty.Bins == nil || len(empty.Bins) != 0 {
		t.Fatalf("empty %+v", empty)
	}
}

func TestNumberBins_Boundary(t *testing.T) {
	// 20 distinct step values → per-value bins; 21 → ranged bins.
	vals := make([]float64, 20)
	for i := range vals {
		vals[i] = float64(i)
	}
	if b := numberBins(vals, 1); len(b) != 20 || b[19].From != 19 {
		t.Fatalf("20 values: %+v", b)
	}
	vals = append(vals, 20)
	b := numberBins(vals, 1)
	total := 0
	for i, x := range b {
		total += x.Count
		if x.To <= x.From || (i > 0 && x.From != b[i-1].To) {
			t.Fatalf("bins not contiguous: %+v", b)
		}
	}
	if total != 21 || len(b) < 3 || len(b) > MaxBins+5 || b[0].From > 0 || b[len(b)-1].To < 20 {
		t.Fatalf("21 values: %+v", b)
	}
	// Wide spread of estimates, with the maximum exactly on a boundary.
	b = numberBins([]float64{0, 120, 450, 1000}, 1)
	if b[len(b)-1].To != 1000 || b[len(b)-1].Count != 1 {
		t.Fatalf("upper edge: %+v", b)
	}
	// Non-positive steps fall back to ranged bins; the width is never
	// below the step.
	if b := numberBins([]float64{1, 2}, 0); len(b) == 0 {
		t.Fatal("no bins without a step")
	}
	if b := numberBins([]float64{0, 8400}, 400); b[0].To-b[0].From < 400 {
		t.Fatalf("width below step: %+v", b)
	}
	for in, want := range map[float64]float64{0: 1, -1: 1, 0.3: 0.5, 7: 10, 2.2: 2.5, 12: 20, 1: 1} {
		if got := niceWidth(in); math.Abs(got-want) > 1e-9 {
			t.Errorf("niceWidth(%v) = %v want %v", in, got, want)
		}
	}
	if decimals(0.25) != 2 || decimals(5) != 0 || decimals(1e-9) != 6 {
		t.Error("decimals")
	}
}

func TestTallyMatrixAndPins_Logic(t *testing.T) {
	_, s, ck, _ := started(t, newDeck())
	pids := join(t, s, 3)
	goTo(t, s, "mx")
	respondOK(t, s, pids[0], "mx", model.Answer{Positions: map[string]model.Point{"x": {X: 2, Y: 8}, "y": {X: 10, Y: 0}}})
	respondOK(t, s, pids[1], "mx", model.Answer{Positions: map[string]model.Point{"x": {X: 3, Y: 9}}})
	r := s.Snapshot().Results.Matrix
	if !reflect.DeepEqual(r, []MatrixResult{{ID: "x", Label: "X", X: 2.5, Y: 8.5, Count: 2, XQ1: 2.3, XQ3: 2.8, YQ1: 8.3, YQ3: 8.8}, {ID: "y", Label: "Y", X: 10, Y: 0, Count: 1, XQ1: 10, XQ3: 10}}) {
		t.Fatalf("%+v", r)
	}
	goTo(t, s, "pn")
	respondOK(t, s, pids[0], "pn", model.Answer{Pins: []model.Point{{X: 0, Y: 0}, {X: 1, Y: 1}}})
	ck.add(time.Millisecond)
	respondOK(t, s, pids[1], "pn", model.Answer{Pins: []model.Point{{X: 0.01, Y: 0.02}}})
	if _, err := s.Respond(pids[2], "pn", model.Answer{Pins: make([]model.Point, 4)}); err == nil {
		t.Fatal("too many pins accepted")
	}
	res := s.Snapshot().Results
	if len(res.Pins) != 3 || len(res.Heat) != HeatSize*HeatSize || res.Heat[0] != 2 || res.Heat[HeatSize*HeatSize-1] != 1 {
		t.Fatalf("%+v", res)
	}
	// Oldest first, so the latest pin is last.
	if res.Pins[2] != (model.Point{X: 0.01, Y: 0.02}) {
		t.Fatalf("order %+v", res.Pins)
	}
	if p, h := tallyPins(nil); p != nil || h != nil {
		t.Fatal("empty pins")
	}
}

func TestTallyPins_Size(t *testing.T) {
	d := newSlideData(0)
	for i := 0; i < MaxPinsShown/2+10; i++ {
		pid := fmt.Sprintf("p%05d", i)
		d.responses[pid] = &store.Response{ParticipantID: pid, CreatedAt: int64(i), Answer: model.Answer{Pins: []model.Point{{X: 0.5, Y: 0.5}, {X: 0.25, Y: 0.75}}}}
	}
	d.responses["weird"] = &store.Response{ParticipantID: "weird", Answer: model.Answer{Pins: []model.Point{{X: 2, Y: -1}, {X: math.NaN()}}}}
	r := tally(&model.Slide{Type: model.Pin}, d, nil, true, true)
	total := 0
	for _, h := range r.Heat {
		total += h
	}
	if len(r.Pins) != MaxPinsShown || total != (MaxPinsShown/2+10)*2 {
		t.Fatalf("pins %d heat %d", len(r.Pins), total)
	}
}

func TestRespond_FormLogic(t *testing.T) {
	p := newDeck()
	p.Settings.Profanity = "mask"
	p.Settings.ResultsOnPhones = true
	_, s, ck, _ := started(t, p)
	goTo(t, s, "fm")
	pids := join(t, s, 3)
	respondOK(t, s, pids[0], "fm", model.Answer{Fields: map[string]model.FieldValue{
		"name": {Text: "Åsa"}, "mail": {Text: "asa@example.se"}, "team": {Text: "r"}, "ok": {Bool: bln(true)}, "age": {Number: f64(30)}, "stars": {Number: f64(5)}, "day": {Text: "2026-12-24"}}})
	ck.add(time.Millisecond)
	respondOK(t, s, pids[1], "fm", model.Answer{Fields: map[string]model.FieldValue{
		"name": {Text: "what the fuck"}, "team": {Choices: []string{"b"}}, "ok": {Bool: bln(false)}, "age": {Number: f64(50)}, "stars": {Number: f64(4)}}})
	if _, err := s.Respond(pids[2], "fm", model.Answer{Fields: map[string]model.FieldValue{"mail": {Text: "x@y.se"}}}); !model.IsValidation(err) {
		t.Fatalf("missing required field: %v", err)
	}
	r := s.Snapshot().Results
	if r.Respondents != 2 || len(r.Fields) != 7 || r.Moderated {
		t.Fatalf("%+v", r)
	}
	byID := map[string]FieldResult{}
	for _, f := range r.Fields {
		byID[f.ID] = f
	}
	if n := byID["name"]; n.Count != 2 || len(n.Texts) != 2 || n.Texts[0] != "what the f***" || n.Texts[1] != "Åsa" {
		t.Fatalf("name %+v", n)
	}
	if m := byID["mail"]; m.Count != 1 || !m.Hidden || m.Texts != nil {
		t.Fatalf("e-mail must never be shown: %+v", m)
	}
	if tm := byID["team"]; tm.Options[0].Count != 1 || tm.Options[0].Percent != 50 || tm.Options[1].Label != "Blue" {
		t.Fatalf("team %+v", tm)
	}
	if ok := byID["ok"]; ok.Options[0].ID != "true" || ok.Options[0].Count != 1 || ok.Options[1].Count != 1 {
		t.Fatalf("checkbox %+v", ok)
	}
	if a := byID["age"]; a.Stats == nil || a.Stats.Min != 30 || a.Stats.Max != 50 || a.Stats.Average != 40 || a.Options != nil {
		t.Fatalf("age %+v", a)
	}
	if st := byID["stars"]; len(st.Options) != 5 || st.Options[4].Count != 1 || st.Options[3].Count != 1 || st.Stats.Average != 4.5 {
		t.Fatalf("stars %+v", st)
	}
	if d := byID["day"]; len(d.Texts) != 1 || d.Texts[0] != "2026-12-24" {
		t.Fatalf("day %+v", d)
	}
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "asa@example.se") {
		t.Fatal("e-mail address reached participants")
	}
	// Mine returns the participant's own form for editing.
	if m, _ := s.Mine(pids[0]); m.Answers["fm"].Fields["mail"].Text != "asa@example.se" {
		t.Fatalf("mine %+v", m.Answers["fm"])
	}
}

func TestRespond_FormProfanityBlock(t *testing.T) {
	p := newDeck()
	p.Settings.Profanity = "block"
	_, s, _, _ := started(t, p)
	goTo(t, s, "fm")
	pid := join(t, s, 1)[0]
	if _, err := s.Respond(pid, "fm", model.Answer{Fields: map[string]model.FieldValue{"name": {Text: "shit"}}}); !errors.Is(err, ErrRejected) {
		t.Fatalf("want ErrRejected, got %v", err)
	}
	if d := s.data("fm"); len(d.responses) != 0 {
		t.Fatal("rejected form stored")
	}
}

func TestRespond_FormModerationSecurity(t *testing.T) {
	p := newDeck()
	p.Settings.TextModeration = true
	p.Settings.ResultsOnPhones = true
	_, s, _, _ := started(t, p)
	goTo(t, s, "fm")
	pid := join(t, s, 1)[0]
	respondOK(t, s, pid, "fm", model.Answer{Fields: map[string]model.FieldValue{"name": {Text: "unreviewed text"}, "team": {Text: "r"}}})
	s.Control(Control{Action: "show_results"})
	f := s.ParticipantSnapshot()
	b, _ := json.Marshal(f)
	if strings.Contains(string(b), "unreviewed text") || !f.Results.Moderated {
		t.Fatalf("moderated text reached participants: %s", b)
	}
	for _, fr := range f.Results.Fields {
		if fr.ID == "name" && (!fr.Hidden || fr.Count != 1) {
			t.Fatalf("%+v", fr)
		}
		if fr.ID == "team" && fr.Options[0].Count != 1 {
			t.Fatal("choices are still shown")
		}
	}
	// Presenter frames carry the text with the moderated flag, so the
	// console can read it while the public screen hides it.
	pr := s.Snapshot().Results
	if !pr.Moderated || pr.Fields[0].Texts[0] != "unreviewed text" {
		t.Fatalf("presenter %+v", pr.Fields[0])
	}
	s.moderateForm(nil, true) // a nil result is a no-op
}

func TestTallyForm_SizeCaps(t *testing.T) {
	fields := make([]model.FormField, 8)
	for i := range fields {
		fields[i] = model.FormField{ID: fmt.Sprint("f", i), Label: "L", Kind: model.ShortText}
	}
	sl := &model.Slide{Type: model.Form, Fields: fields}
	d := newSlideData(0)
	for i := 0; i < 100; i++ {
		vals := map[string]model.FieldValue{}
		for _, f := range fields {
			vals[f.ID] = model.FieldValue{Text: "x"}
		}
		pid := fmt.Sprintf("p%03d", i)
		d.responses[pid] = &store.Response{ParticipantID: pid, CreatedAt: int64(i), Answer: model.Answer{Fields: vals}}
	}
	r := tally(sl, d, nil, true, true)
	total := 0
	for _, f := range r.Fields {
		if len(f.Texts) > MaxFormTexts || f.Count != 100 {
			t.Fatalf("%+v", f)
		}
		total += len(f.Texts)
	}
	if total != MaxFormTextTotal {
		t.Fatalf("total texts %d", total)
	}
}

func TestTallyInteractive_Determinism(t *testing.T) {
	p := newDeck()
	_, s, _, _ := started(t, p)
	pids := join(t, s, 30)
	for i, pid := range pids {
		goTo(t, s, "pt")
		respondOK(t, s, pid, "pt", model.Answer{Points: map[string]int{"a": i % 7, "b": 3, "c": 1}})
		goTo(t, s, "pn")
		respondOK(t, s, pid, "pn", model.Answer{Pins: []model.Point{{X: float64(i) / 30, Y: 0.5}}})
		goTo(t, s, "fm")
		respondOK(t, s, pid, "fm", model.Answer{Fields: map[string]model.FieldValue{"name": {Text: fmt.Sprint("n", i)}}})
	}
	for _, id := range []string{"pt", "pn", "fm"} {
		a, _ := s.ResultsFor(id)
		first, _ := json.Marshal(a)
		for k := 0; k < 20; k++ {
			b, _ := s.ResultsFor(id)
			again, _ := json.Marshal(b)
			if string(first) != string(again) {
				t.Fatalf("%s results not deterministic", id)
			}
		}
	}
}

func TestRespond_InteractiveRestore(t *testing.T) {
	// Answers survive a restart: restored responses aggregate the same.
	p := newDeck()
	st := newFake(p)
	raw := `{"fields":{"name":"Bo","age":7,"ok":true,"team":["b"]}}`
	var a model.Answer
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}
	st.results = &store.Results{Participants: []store.Participant{{ID: "u1"}}, Responses: []store.Response{{SlideID: "fm", ParticipantID: "u1", Answer: a}}}
	m, _ := newMgr(t, st, cfg())
	s, err := m.Get(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := s.ResultsFor("fm")
	if r.Respondents != 1 || r.Fields[0].Texts[0] != "Bo" || r.Fields[4].Stats.Average != 7 || r.Fields[2].Options[1].Count != 1 {
		t.Fatalf("%+v", r.Fields)
	}
}
