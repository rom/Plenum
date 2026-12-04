package server

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func TestAhead_SecuritySelfPacedWindowOverHTTP(t *testing.T) {
	e := newSchedEnv(t, newTestClock())
	in := &model.Presentation{Title: "Long survey", Settings: model.Settings{Pace: "audience"}}
	for _, id := range []string{"q1", "q2", "q3", "q4", "q5"} {
		in.Slides = append(in.Slides, model.Slide{ID: id, Type: model.MultipleChoice, Title: "Secret question " + id,
			Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}})
	}
	p := e.admin.createPres(in)
	e.admin.control(p.ID, live.Control{Action: "start"})
	ph := e.join(p.Code)
	// The shared frame names no question.
	st := ph.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if st.code != 200 || strings.Contains(string(st.body), "Secret question") || !strings.Contains(string(st.body), `"deck"`) {
		t.Fatalf("state: %d %s", st.code, st.body)
	}
	path := "/api/v1/live/" + p.Code + "/ahead"
	var v live.AheadView
	r := ph.do("POST", path, map[string]string{"at": ""})
	if r.code != 200 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("ahead: %d %s", r.code, r.body)
	}
	r.json(t, &v)
	if len(v.Slides) != 3 || v.Slides[2].ID != "q3" || len(v.Order) != 5 || strings.Contains(string(r.body), "Secret question q4") {
		t.Fatalf("first window: %s", r.body)
	}
	ph.do("POST", path, map[string]string{"at": "q3"}).json(t, &v)
	if len(v.Slides) != 5 {
		t.Fatalf("at q3: %d slides", len(v.Slides))
	}
	for _, body := range []any{map[string]any{"at": "q1", "depth": 99}, "nope"} {
		if r := ph.do("POST", path, body); r.code != 400 {
			t.Fatalf("tampered %v: %d %s", body, r.code, r.body)
		}
	}
	if r := e.client().do("POST", path, map[string]string{"at": ""}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	// Presenter pace: there is no window, the frame carries the slide.
	q := e.admin.createPres(&model.Presentation{Title: "Live", Slides: in.Slides})
	e.admin.control(q.ID, live.Control{Action: "start"})
	ph2 := e.join(q.Code)
	if r := ph2.do("POST", "/api/v1/live/"+q.Code+"/ahead", map[string]string{"at": ""}); r.code != 409 || r.errCode() != "not_current" {
		t.Fatalf("presenter pace: %d %s", r.code, r.body)
	}
}
