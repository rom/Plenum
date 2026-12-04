package server

import (
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

func countdownSurvey() *model.Presentation {
	return &model.Presentation{Title: "Timed survey", Settings: model.Settings{Pace: "audience"},
		Slides: []model.Slide{
			{ID: "q1", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}},
				Timer: 30, TimerStart: model.TimerStartAuto},
			{ID: "q2", Type: model.OpenText, Title: "Why?", Timer: 30},
		}}
}

func TestCountdown_SecuritySelfPacedDeadlineOverHTTP(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(countdownSurvey())
	e.admin.control(p.ID, live.Control{Action: "start"})
	ph := e.join(p.Code)
	path := "/api/v1/live/" + p.Code + "/countdown"
	var v live.CountdownView
	r := ph.do("POST", path, map[string]string{"slide_id": "q1"})
	if r.code != 200 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("open: %d %s", r.code, r.body)
	}
	r.json(t, &v)
	if v.Deadline != clk.now().UnixMilli()+30000 || !v.Lock || v.ServerTime != clk.now().UnixMilli() {
		t.Fatalf("countdown = %+v", v)
	}
	// Tampered bodies: a client start time or deadline is refused, never used.
	for _, body := range []any{
		map[string]any{"slide_id": "q1", "started_at": 0},
		map[string]any{"slide_id": "q1", "deadline": clk.now().Add(time.Hour).UnixMilli()},
		`{"slide_id":"q1"}{}`,
		"nope",
	} {
		if r := ph.do("POST", path, body); r.code != 400 {
			t.Fatalf("tampered %v: %d %s", body, r.code, r.body)
		}
	}
	for _, c := range []struct {
		slide string
		code  int
		err   string
	}{{"q2", 409, "not_current"}, {"nope", 409, "not_current"}} {
		if r := ph.do("POST", path, map[string]string{"slide_id": c.slide}); r.code != c.code || r.errCode() != c.err {
			t.Fatalf("open %s: %d %s", c.slide, r.code, r.body)
		}
	}
	// Without a participant token: rejoin.
	if r := e.client().do("POST", path, map[string]string{"slide_id": "q1"}); r.code != 401 {
		t.Fatalf("anonymous open: %d", r.code)
	}
	var mine live.MyAnswers
	ph.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Countdowns["q1"] == nil || mine.Countdowns["q1"].Deadline != v.Deadline {
		t.Fatalf("me countdowns = %+v", mine.Countdowns)
	}
	clk.add(33*time.Second + time.Millisecond)
	if r := ph.respond("q1", model.Answer{Choices: []string{"a"}}); r.code != 409 || r.errCode() != "time_up" {
		t.Fatalf("late answer: %d %s", r.code, r.body)
	}
	// Opening again does not restart the clock.
	r = ph.do("POST", path, map[string]string{"slide_id": "q1"})
	var again live.CountdownView
	r.json(t, &again)
	if again.Deadline != v.Deadline {
		t.Fatalf("reopen moved the deadline: %d → %d", v.Deadline, again.Deadline)
	}
	// Another participant opening now has the full time.
	ph2 := e.join(p.Code)
	ph2.do("POST", path, map[string]string{"slide_id": "q1"})
	clk.add(20 * time.Second)
	if r := ph2.respond("q1", model.Answer{Choices: []string{"b"}}); r.code != 200 {
		t.Fatalf("answer in time: %d %s", r.code, r.body)
	}
	// The manual countdown has no participant clock: answers stay open.
	if r := ph.respond("q2", model.Answer{Text: "because"}); r.code != 200 {
		t.Fatalf("manual countdown answer: %d %s", r.code, r.body)
	}
}

func TestCountdown_LogicCountdownOptionsOverHTTP(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(simpleDeck("Deck"))
	slides := []map[string]any{
		{"type": "content", "title": "Break", "timer": 300, "timer_start": "auto", "timer_end": "lock", "timer_show": "phones"},
		{"type": "word_cloud", "title": "W", "timer": 60, "timer_end": "show", "timer_show": "both", "timer_start": "manual"},
	}
	r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "Deck", "slides": slides})
	if r.code != 200 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	var got model.Presentation
	r.json(t, &got)
	if s := got.Slides[0]; s.Timer != 300 || s.TimerStart != "auto" || s.TimerEnd != "" || s.TimerShow != "phones" {
		t.Fatalf("content countdown = %+v", s)
	}
	if s := got.Slides[1]; s.TimerStart != "" || s.TimerEnd != "show" || s.TimerShow != "" {
		t.Fatalf("word cloud countdown = %+v", s)
	}
	for _, bad := range []map[string]any{
		{"type": "content", "title": "B", "timer": 60, "timer_start": "soon"},
		{"type": "word_cloud", "title": "W", "timer": 60, "timer_end": "explode"},
		{"type": "word_cloud", "title": "W", "timer": 60, "timer_show": "nowhere"},
		{"type": "word_cloud", "title": "W", "timer": 60, "timer_show": 1},
	} {
		r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": "Deck", "slides": []map[string]any{bad}})
		if r.code != 400 {
			t.Fatalf("%v: %d %s", bad, r.code, r.body)
		}
	}
	// Live: the automatic countdown on the content slide runs on start
	// and reaches phones but not the big screen.
	e.admin.control(p.ID, live.Control{Action: "start"})
	var snap live.PresenterFrame
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Timer == nil || !snap.Timer.Running || snap.Timer.Lock {
		t.Fatalf("console countdown = %+v", snap.Timer)
	}
	ph := e.join(p.Code)
	var pf live.ParticipantFrame
	ph.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &pf)
	if pf.Timer == nil || !pf.Timer.Running {
		t.Fatalf("phone countdown = %+v", pf.Timer)
	}
	if r := ph.do("POST", "/api/v1/live/"+p.Code+"/countdown", map[string]string{"slide_id": got.Slides[0].ID}); r.code != 409 {
		t.Fatalf("participant clock in presenter pace: %d", r.code)
	}
}

func TestCountdown_LogicRemoteTimerControls(t *testing.T) {
	re := newRemoteEnv(t)
	deck := re.pres
	deck.Slides[1].Timer = 30 // the word cloud
	if r := re.owner.do("PUT", "/api/v1/presentations/"+deck.ID, deck); r.code != 200 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	tok := re.link.Token
	for _, a := range []live.Control{{Action: "start"}, {Action: "goto", Index: 1}, {Action: "timer_start"}, {Action: "timer_add"}, {Action: "timer_pause"}, {Action: "timer_stop"}} {
		if r := re.remote("POST", "/api/v1/remote/control", tok, a); r.code != 200 {
			t.Fatalf("%s: %d %s", a.Action, r.code, r.body)
		}
	}
	var f live.PresenterFrame
	re.remote("GET", "/api/v1/remote", tok, nil).json(t, &f)
	if f.Timer == nil || f.Timer.Running || f.Timer.Remaining != 30000 {
		t.Fatalf("remote timer = %+v", f.Timer)
	}
	if !strings.Contains(re.logText(), "live.timer_add") {
		t.Fatal("remote timer control not audited")
	}
}
