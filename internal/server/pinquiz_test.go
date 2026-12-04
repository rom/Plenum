package server

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// TestPinQuiz_Round plays a pin-on-image quiz over HTTP: the deck is
// validated, phones never see the correct areas before the reveal, the
// server scores the pins and the export lists them.
func TestPinQuiz_Round(t *testing.T) {
	e := newEnv(t)
	slide := model.Slide{ID: "pq", Type: model.Quiz, QuizKind: model.QuizPin, Title: "Where is Oslo?", Image: "/media/abcdefgh",
		ImageAlt: "A map of Norway", Areas: []model.Area{{Shape: model.AreaCircle, X: 0.4, Y: 0.6, W: 0.1, H: 0.1}}}

	noAlt := slide
	noAlt.ImageAlt = ""
	r := e.admin.do("POST", "/api/v1/presentations/import", &model.Presentation{Title: "No alt", Slides: []model.Slide{noAlt}})
	if r.code != 400 || !strings.Contains(string(r.body), "image_alt") {
		t.Fatalf("a pin quiz without alt text: %d %s", r.code, r.body)
	}

	p := e.admin.createPres(&model.Presentation{Title: "Map quiz", Slides: []model.Slide{slide, {ID: "lb", Type: model.Leaderboard, Title: "Top"}}})
	e.admin.control(p.ID, live.Control{Action: "start"})
	a, b := e.join(p.Code), e.join(p.Code)

	st := a.do("GET", "/api/v1/live/"+p.Code+"/state", nil)
	if st.code != 200 || strings.Contains(string(st.body), `"areas"`) || !strings.Contains(string(st.body), "A map of Norway") {
		t.Fatalf("phone state before the reveal: %d %s", st.code, st.body)
	}
	if r := a.respond("pq", model.Answer{Pins: []model.Point{{X: 1.5, Y: 0.5}}}); r.code != 400 {
		t.Fatalf("pin outside the image: %d", r.code)
	}
	if r := a.respond("pq", model.Answer{Pins: []model.Point{{X: 0.41, Y: 0.62}}}); r.code != 200 {
		t.Fatalf("respond: %d %s", r.code, r.body)
	}
	if r := b.respond("pq", model.Answer{Pins: []model.Point{{X: 0.9, Y: 0.1}}}); r.code != 200 {
		t.Fatalf("respond: %d %s", r.code, r.body)
	}
	if r := a.respond("pq", model.Answer{Pins: []model.Point{{X: 0.9, Y: 0.1}}}); r.code == 200 {
		t.Fatal("a second pin was accepted")
	}

	e.admin.control(p.ID, live.Control{Action: "reveal"})
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if !mine.Quiz["pq"].Correct || mine.Score <= 0 {
		t.Fatalf("verdict after the reveal: %+v", mine)
	}
	b.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Quiz["pq"].Correct || mine.Score != 0 {
		t.Fatalf("wrong pin scored: %+v", mine)
	}
	if st := a.do("GET", "/api/v1/live/"+p.Code+"/state", nil); !strings.Contains(string(st.body), `"areas"`) {
		t.Fatalf("areas missing after the reveal: %s", st.body)
	}

	csv := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil)
	for _, want := range []string{"x 41 %, y 62 %", "Area 1: circle at x 40 %, y 60 %", "Outside every area"} {
		if csv.code != 200 || !strings.Contains(string(csv.body), want) {
			t.Fatalf("export lacks %q: %d %s", want, csv.code, csv.body)
		}
	}
}
