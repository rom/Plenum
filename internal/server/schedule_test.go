package server

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/schedule"
	"github.com/rom/plenum/internal/store"
)

// testClock is a movable clock shared by the server, the live manager and
// the store of a scheduling test.
type testClock struct{ ns atomic.Int64 }

func newTestClock() *testClock {
	c := &testClock{}
	// A whole minute, so local start times (minute precision) are exact.
	c.ns.Store(time.Now().Truncate(time.Minute).Add(time.Minute).UnixNano())
	return c
}

func (c *testClock) now() time.Time      { return time.Unix(0, c.ns.Load()) }
func (c *testClock) add(d time.Duration) { c.ns.Add(int64(d)) }
func (c *testClock) set(t time.Time)     { c.ns.Store(t.UnixNano()) }
func (c *testClock) local(d time.Duration) string {
	return c.now().Add(d).UTC().Format(schedule.LocalLayout)
}

// newSchedEnv is newEnv with one clock for everything.
func newSchedEnv(t *testing.T, clk *testClock, opts ...envOpt) *env {
	t.Helper()
	cfg := config.Default()
	cfg.Live.BroadcastInterval = 20 * time.Millisecond
	cfg.Live.PersistInterval = 50 * time.Millisecond
	cfg.RateLimit.Enabled = false
	cfg.Auth.PasswordMinLength = 12
	cfg.Scheduler.MailsPerMinute = 10000
	for _, o := range opts {
		o(cfg)
	}
	dbPath := filepath.Join(t.TempDir(), "s.db")
	st, err := store.Open(context.Background(), "sqlite", "file:"+dbPath, store.Options{MaxOpenConns: 4, Clock: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	return schedEnvOn(t, clk, cfg, st, dbPath)
}

func schedEnvOn(t *testing.T, clk *testClock, cfg *config.Config, st *store.Store, dbPath string) *env {
	logs := &bytes.Buffer{}
	sw := &syncWriter{w: logs}
	log := slog.New(slog.NewTextHandler(sw, &slog.HandlerOptions{Level: slog.LevelDebug}))
	lm := live.NewManager(live.Config{BroadcastInterval: cfg.Live.BroadcastInterval, HeartbeatInterval: time.Second,
		PersistInterval: cfg.Live.PersistInterval, IdleUnloadAfter: time.Hour, MaxParticipants: cfg.Live.MaxParticipants,
		MaxOpenTextPerSlide: 100, MaxQuestionsPerSession: 100, Clock: clk.now}, st, moderation.New(nil, nil), log)
	mem := &mail.Memory{}
	var mailer mail.Sender
	if cfg.Mail.Host != "" {
		mailer = mem
	}
	srv := New(Deps{Config: cfg, Source: testSource(cfg), Store: st, Live: lm, Log: log, Secret: []byte("0123456789abcdef0123456789abcdef"), Version: "test", Mailer: mailer})
	srv.now = clk.now
	ts := httptest.NewServer(srv)
	e := &env{t: t, cfg: cfg, st: st, lm: lm, srv: srv, ts: ts, logs: logs, db: dbPath, logMu: &sw.mu, mail: mem}
	t.Cleanup(func() {
		ts.CloseClientConnections()
		ts.Close()
		srv.FlushMail(5 * time.Second)
		lm.Close()
		st.Close()
	})
	if _, err := st.GetUserByEmail(context.Background(), "admin@example.com"); err == nil {
		e.admin = e.login("admin@example.com")
	} else {
		e.admin = e.user("admin@example.com", auth.RoleAdmin)
	}
	return e
}

func surveyDeck() *model.Presentation {
	return &model.Presentation{Title: "Weekly pulse", Settings: model.Settings{Pace: "audience", Language: "sv"},
		Slides: []model.Slide{{ID: "mc", Type: model.MultipleChoice, Title: "Mood", Options: []model.Option{{ID: "a", Label: "Good"}, {ID: "b", Label: "Bad"}}}}}
}

func presenterDeck() *model.Presentation {
	return &model.Presentation{Title: "Lecture", Slides: []model.Slide{
		{ID: "intro", Type: model.Content, Title: "Welcome"},
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}}}}
}

func putSchedule(t *testing.T, c *client, pid string, sp any) scheduleResponse {
	t.Helper()
	r := c.do("PUT", "/api/v1/presentations/"+pid+"/schedule", sp)
	if r.code != 200 {
		t.Fatalf("put schedule: %d %s", r.code, r.body)
	}
	var out scheduleResponse
	r.json(t, &out)
	return out
}

func getSchedule(t *testing.T, c *client, pid string) scheduleResponse {
	t.Helper()
	r := c.do("GET", "/api/v1/presentations/"+pid+"/schedule", nil)
	if r.code != 200 {
		t.Fatalf("get schedule: %d %s", r.code, r.body)
	}
	var out scheduleResponse
	r.json(t, &out)
	return out
}

func (e *env) tick() { e.srv.schedulerTick(context.Background()) }

func (e *env) occurrences(pid string) []store.Occurrence {
	e.t.Helper()
	x, err := e.st.ScheduleOf(context.Background(), pid)
	if err != nil {
		e.t.Fatal(err)
	}
	list, err := e.st.OccurrencesOf(context.Background(), x.ID, 0, 1<<62, 1000)
	if err != nil {
		e.t.Fatal(err)
	}
	return list
}

func (e *env) runs(pid string) []store.RunSession {
	e.t.Helper()
	list, err := e.st.ListRunSessions(context.Background(), pid)
	if err != nil {
		e.t.Fatal(err)
	}
	return list
}

func (e *env) active(pid string) bool {
	sess, err := e.lm.Get(context.Background(), pid)
	if err != nil {
		e.t.Fatal(err)
	}
	return sess.State().Active
}

// TestSchedule_SelfPacedOpensAndCloses: a single timed start of a survey
// with a duration. Before the start phones see a countdown and cannot
// answer; at the start it opens by itself as a new session; at the end
// answering closes and the occurrence is analysable on its own.
func TestSchedule_SelfPacedOpensAndCloses(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	out := putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "Europe/Stockholm", Label: "Pulse",
		Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorSaved, OffsetMinutes: 10}, DurationMinutes: 30})
	if out.Schedule == nil || out.Schedule.Spec.Start.Kind != schedule.KindAbsolute || len(out.Occurrences) != 1 || !out.Occurrences[0].Planned {
		t.Fatalf("%+v", out)
	}
	start := clk.now().Add(10 * time.Minute)
	if out.Occurrences[0].StartsAt != start.UnixMilli() || out.Occurrences[0].EndsAt != start.Add(30*time.Minute).UnixMilli() {
		t.Fatalf("times: %+v", out.Occurrences[0])
	}
	e.tick()
	occ := e.occurrences(p.ID)
	if len(occ) != 1 || occ[0].Status != store.OccScheduled {
		t.Fatalf("%+v", occ)
	}
	// Before the start: countdown, no answers.
	part := e.join(p.Code)
	var j joinResponse
	r := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code})
	r.json(t, &j)
	if j.Schedule == nil || j.Schedule.Status != "upcoming" || j.Schedule.StartsAt != start.UnixMilli() || j.Schedule.ServerTime != clk.now().UnixMilli() {
		t.Fatalf("join schedule: %+v", j.Schedule)
	}
	if r := part.respond("mc", model.Answer{Choices: []string{"a"}}); r.code == 200 {
		t.Fatal("answer accepted before the start")
	}
	// The dashboard shows the next start.
	var list []presSummary
	e.admin.do("GET", "/api/v1/presentations", nil).json(t, &list)
	if len(list) != 1 || list[0].Next == nil || list[0].Next.StartsAt != start.UnixMilli() || list[0].Next.Status != "upcoming" {
		t.Fatalf("dashboard: %+v", list)
	}
	// Start.
	clk.set(start.Add(5 * time.Second))
	e.tick()
	occ = e.occurrences(p.ID)
	if occ[0].Status != store.OccOpen || occ[0].SessionID != occ[0].ID || !e.active(p.ID) {
		t.Fatalf("not open: %+v", occ)
	}
	runs := e.runs(p.ID)
	if len(runs) != 1 || runs[0].ID != occ[0].ID || !strings.HasPrefix(runs[0].Label, "Pulse ") || runs[0].EndedAt != 0 {
		t.Fatalf("runs: %+v", runs)
	}
	var info struct{ Schedule *participantSchedule }
	part.do("GET", "/api/v1/live/"+p.Code+"/schedule", nil).json(t, &info)
	if info.Schedule == nil || info.Schedule.Status != "open" || info.Schedule.EndsAt == 0 {
		t.Fatalf("participant info: %+v", info.Schedule)
	}
	if r := part.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
		t.Fatalf("answer: %d %s", r.code, r.body)
	}
	// A second tick changes nothing.
	e.tick()
	if len(e.runs(p.ID)) != 1 {
		t.Fatal("second session")
	}
	// End.
	clk.add(30 * time.Minute)
	e.tick()
	occ = e.occurrences(p.ID)
	if occ[0].Status != store.OccClosed || e.active(p.ID) {
		t.Fatalf("not closed: %+v", occ)
	}
	if runs := e.runs(p.ID); runs[0].EndedAt == 0 {
		t.Fatalf("session not ended: %+v", runs)
	}
	if r := part.respond("mc", model.Answer{Choices: []string{"b"}}); r.code == 200 {
		t.Fatal("answer accepted after the end")
	}
	// The occurrence is a session of the analytics.
	var an struct {
		Sessions []struct {
			ID           string `json:"id"`
			Participants int    `json:"participants"`
		} `json:"sessions"`
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/analytics", nil).json(t, &an)
	if len(an.Sessions) != 1 || an.Sessions[0].ID != occ[0].ID || an.Sessions[0].Participants != 1 {
		t.Fatalf("analytics: %+v", an)
	}
	// After the last occurrence the phone shows no countdown.
	var info2 struct{ Schedule *participantSchedule }
	part.do("GET", "/api/v1/live/"+p.Code+"/schedule", nil).json(t, &info2)
	if info2.Schedule != nil {
		t.Fatalf("%+v", info2.Schedule)
	}
	logs := e.logText()
	for _, a := range []string{"schedule.save", "schedule.open", "schedule.close"} {
		if !strings.Contains(logs, a) {
			t.Errorf("no audit %s", a)
		}
	}
}

// TestSchedule_PresenterPaced: a presenter-paced start opens the waiting
// room and notifies the presenter; with auto_start the first slide starts.
func TestSchedule_PresenterPaced(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk, withMail)
	p := e.admin.createPres(presenterDeck())
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}})
	// The presenter has the deck on slide 2 and running before the start.
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "next"})
	clk.add(time.Hour)
	e.tick()
	sess, _ := e.lm.Get(context.Background(), p.ID)
	if st := sess.State(); st.Active || st.SlideIndex != 0 {
		t.Fatalf("waiting room: %+v", st)
	}
	if runs := e.runs(p.ID); len(runs) != 2 || !runs[0].Closed || runs[1].ID != e.occurrences(p.ID)[0].ID {
		t.Fatalf("runs: %+v", runs)
	}
	e.srv.FlushMail(5 * time.Second)
	if msgs := e.mail.To("admin@example.com"); len(msgs) != 1 || !strings.Contains(msgs[0].Subject, "Lecture") || !strings.Contains(msgs[0].Text, "/present/"+p.ID) {
		t.Fatalf("presenter mail: %+v", msgs)
	}
	// Without an end the occurrence lasts until the presenter ends it.
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.tick()
	if e.occurrences(p.ID)[0].Status != store.OccOpen {
		t.Fatal("closed early")
	}
	e.admin.control(p.ID, live.Control{Action: "stop"})
	e.tick()
	if e.occurrences(p.ID)[0].Status != store.OccClosed {
		t.Fatal("not closed after stop")
	}

	q := e.admin.createPres(presenterDeck())
	putSchedule(t, e.admin, q.ID, schedule.Spec{Timezone: "UTC", AutoStart: true, Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}})
	clk.add(time.Hour)
	e.tick()
	if !e.active(q.ID) {
		t.Fatal("auto start did not start")
	}
}

// TestSchedule_Recurring: a weekly schedule creates one session per
// occurrence with its own results; trends compare them; a skipped one does
// not open; editing replaces future occurrences only.
func TestSchedule_Recurring(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	first := clk.now().Add(time.Hour)
	sp := schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: first.UTC().Format(schedule.LocalLayout)},
		Recurrence: &schedule.Recurrence{Freq: schedule.Daily, Count: 4}, DurationMinutes: 20}
	out := putSchedule(t, e.admin, p.ID, sp)
	if len(out.Occurrences) != 4 {
		t.Fatalf("%+v", out.Occurrences)
	}
	// Skip the third before anything is stored.
	third := out.Occurrences[2].Key
	r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/occurrences/"+strconv.FormatInt(third, 10)+"/skip", nil)
	if r.code != 200 {
		t.Fatalf("skip: %d %s", r.code, r.body)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/occurrences/123/skip", nil); r.code != 404 {
		t.Fatalf("skip unknown: %d", r.code)
	}
	choices := []string{"a", "b", "b", "a"}
	for day := 0; day < 4; day++ {
		clk.set(first.Add(time.Duration(day)*24*time.Hour + time.Second))
		e.tick()
		if day == 2 {
			if e.active(p.ID) {
				t.Fatal("skipped occurrence opened")
			}
			continue
		}
		if !e.active(p.ID) {
			t.Fatalf("day %d not open: %+v", day, e.occurrences(p.ID))
		}
		for i := 0; i < 3; i++ {
			if r := e.join(p.Code).respond("mc", model.Answer{Choices: []string{choices[day]}}); r.code != 200 {
				t.Fatalf("answer: %d %s", r.code, r.body)
			}
		}
		clk.add(20 * time.Minute)
		e.tick()
		if e.active(p.ID) {
			t.Fatalf("day %d still open", day)
		}
	}
	runs := e.runs(p.ID)
	if len(runs) != 3 {
		t.Fatalf("runs: %+v", runs)
	}
	e.admin = e.login("admin@example.com") // days have passed
	var trend struct {
		Points []struct {
			Total int `json:"total"`
		} `json:"points"`
	}
	r = e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/analytics/trend?slide=mc", nil)
	r.json(t, &trend)
	if r.code != 200 || len(trend.Points) != 3 {
		t.Fatalf("trend: %d %s", r.code, r.body)
	}
	// Each occurrence can be compared like any session.
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/analytics/compare?a=session:"+runs[0].ID+"&b=session:"+runs[2].ID, nil); r.code != 200 {
		t.Fatalf("compare: %d %s", r.code, r.body)
	}
	statuses := []string{}
	for _, o := range e.occurrences(p.ID) {
		statuses = append(statuses, o.Status)
	}
	if strings.Join(statuses, ",") != "closed,closed,skipped,closed" {
		t.Fatalf("statuses %v", statuses)
	}
	// Restoring a past skipped occurrence is possible but it is missed.
	r = e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/occurrences/"+strconv.FormatInt(third, 10)+"/restore", nil)
	if r.code != 200 {
		t.Fatalf("restore: %d %s", r.code, r.body)
	}
	e.tick()
	if o, _ := e.st.GetOccurrence(context.Background(), e.occurrences(p.ID)[0].ScheduleID, third); o.Status != store.OccMissed {
		t.Fatalf("%+v", o)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/occurrences/"+strconv.FormatInt(third, 10)+"/skip", nil); r.code != 409 {
		t.Fatalf("skip a missed one: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/occurrences/x/skip", nil); r.code != 404 {
		t.Fatalf("bad key: %d", r.code)
	}
}

// TestSchedule_EditAndPause: an edit drops occurrences of the old
// definition that have not opened; a paused schedule opens nothing and
// catches up by policy when resumed.
func TestSchedule_EditAndPause(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	base := schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)},
		Recurrence: &schedule.Recurrence{Freq: schedule.Daily}}
	putSchedule(t, e.admin, p.ID, base)
	e.tick()
	before := e.occurrences(p.ID)
	if len(before) != 8 { // lookahead 8 days
		t.Fatalf("%d occurrences", len(before))
	}
	base.Start.At = clk.local(2 * time.Hour)
	putSchedule(t, e.admin, p.ID, base)
	e.tick()
	after := e.occurrences(p.ID)
	if len(after) != 8 || after[0].StartsAt != clk.now().Add(2*time.Hour).UnixMilli() || after[0].Version != 2 {
		t.Fatalf("%+v", after[0])
	}
	// Pause, let the start pass, resume: missed (skip policy).
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/pause", nil); r.code != 200 {
		t.Fatalf("pause: %d", r.code)
	}
	clk.add(2*time.Hour + time.Second)
	e.tick()
	if e.active(p.ID) || e.occurrences(p.ID)[0].Status != store.OccScheduled {
		t.Fatal("opened while paused")
	}
	var join joinResponse
	e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}).json(t, &join)
	if join.Schedule != nil {
		t.Fatal("paused schedule shown to participants")
	}
	clk.add(10 * time.Minute)
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/resume", nil); r.code != 200 {
		t.Fatalf("resume: %d", r.code)
	}
	e.tick()
	if e.active(p.ID) || e.occurrences(p.ID)[0].Status != store.OccMissed {
		t.Fatalf("%+v", e.occurrences(p.ID)[0])
	}
	// Delete.
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+p.ID+"/schedule", nil); r.code != 200 {
		t.Fatalf("delete: %d", r.code)
	}
	if out := getSchedule(t, e.admin, p.ID); out.Schedule != nil || len(out.Occurrences) != 0 {
		t.Fatalf("%+v", out)
	}
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+p.ID+"/schedule", nil); r.code != 404 {
		t.Fatalf("delete twice: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/pause", nil); r.code != 404 {
		t.Fatalf("pause without schedule: %d", r.code)
	}
}

// TestSchedule_CatchUpAfterDowntime: occurrences whose start passed while
// no scheduler ran are created and recorded as missed (skip) or the latest
// one opens late (late); one inside the grace period opens normally.
func TestSchedule_CatchUpAfterDowntime(t *testing.T) {
	for _, policy := range []string{"skip", "late"} {
		t.Run(policy, func(t *testing.T) {
			clk := newTestClock()
			e := newSchedEnv(t, clk, func(c *config.Config) { c.Scheduler.CatchUpWindow = 72 * time.Hour })
			p := e.admin.createPres(surveyDeck())
			putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "UTC", CatchUp: policy, DurationMinutes: 240,
				Start:      schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)},
				Recurrence: &schedule.Recurrence{Freq: schedule.Daily, Interval: 1}})
			// Down for two days: three starts passed; the window of the
			// latest (4 hours) is still open.
			clk.add(49*time.Hour + 30*time.Minute)
			e.tick()
			occ := e.occurrences(p.ID)
			if occ[0].Status != store.OccMissed || occ[1].Status != store.OccMissed {
				t.Fatalf("older: %+v %+v", occ[0], occ[1])
			}
			want := store.OccMissed
			if policy == "late" {
				want = store.OccOpen
			}
			if occ[2].Status != want || occ[3].Status != store.OccScheduled || e.active(p.ID) != (policy == "late") {
				t.Fatalf("latest: %+v active=%v", occ[2], e.active(p.ID))
			}
		})
	}
	// Within the grace period an occurrence opens normally.
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}})
	clk.add(time.Hour + 4*time.Minute)
	e.tick()
	if !e.active(p.ID) {
		t.Fatal("not opened within the grace period")
	}
}

// TestSchedule_RestartMidOpening: a node that died after claiming an
// occurrence leaves it "opening"; another scheduler (a restarted node on
// the same database) takes it over after claimStale without a second
// session, and a restarted node never creates duplicate occurrences.
func TestSchedule_RestartMidOpening(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)},
		Recurrence: &schedule.Recurrence{Freq: schedule.Weekly, Weekdays: []string{"MO", "WE", "FR"}}})
	e.tick()
	n := len(e.occurrences(p.ID))
	ctx := context.Background()
	o := e.occurrences(p.ID)[0]
	clk.set(time.UnixMilli(o.StartsAt))
	if ok, _ := e.st.ClaimOccurrence(ctx, &o, "dead-node", clk.now().UnixMilli(), 0); !ok {
		t.Fatal("claim")
	}
	e.tick()
	if e.occurrences(p.ID)[0].Status != store.OccOpening || len(e.runs(p.ID)) != 0 {
		t.Fatal("took over a fresh claim")
	}
	clk.add(claimStale + time.Second)
	// A "restarted" server on the same database.
	e2 := schedEnvOn(t, clk, e.cfg, e.st, e.db)
	_ = e2
	e.tick()
	e.tick()
	occ := e.occurrences(p.ID)
	if occ[0].Status != store.OccOpen || len(e.runs(p.ID)) != 1 || len(occ) < n {
		t.Fatalf("%+v %+v", occ[0], e.runs(p.ID))
	}
	keys := map[int64]bool{}
	for _, o := range occ {
		if keys[o.Key] {
			t.Fatal("duplicate occurrence")
		}
		keys[o.Key] = true
	}
	// Opening again is idempotent (a retried claim finds the session).
	if err := e.srv.startRun(ctx, p, mustSession(t, e, p.ID), &occ[0], &schedule.Spec{Timezone: "UTC"}, clk.now()); err != nil || len(e.runs(p.ID)) != 1 {
		t.Fatalf("%v %d", err, len(e.runs(p.ID)))
	}
}

func mustSession(t *testing.T, e *env, pid string) *live.Session {
	sess, err := e.lm.Get(context.Background(), pid)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

// TestSchedule_ConcurrentSchedulers: many schedulers (as on many nodes)
// ticking at once create every occurrence once and open it once.
func TestSchedule_ConcurrentSchedulers(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "Europe/Helsinki", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.now().Add(time.Hour).In(mustLoc("Europe/Helsinki")).Format(schedule.LocalLayout)},
		Recurrence: &schedule.Recurrence{Freq: schedule.Daily}})
	others := []*Server{e.srv}
	for i := 0; i < 3; i++ {
		others = append(others, schedEnvOn(t, clk, e.cfg, e.st, e.db).srv)
	}
	clk.add(time.Hour + time.Second)
	var wg sync.WaitGroup
	for _, srv := range others {
		for k := 0; k < 3; k++ {
			wg.Add(1)
			go func() { defer wg.Done(); srv.schedulerTick(context.Background()) }()
		}
	}
	wg.Wait()
	occ := e.occurrences(p.ID)
	open := 0
	for _, o := range occ {
		if o.Status == store.OccOpen {
			open++
		}
	}
	// Each server has its own live manager here (unlike a real cluster,
	// where leases decide), so several may hold the session in memory;
	// the database still records exactly one opening and one session.
	keys := map[int64]bool{}
	for _, o := range occ {
		keys[o.Key] = true
	}
	if len(occ) != 9 || len(keys) != 9 || open != 1 || len(e.runs(p.ID)) != 1 {
		t.Fatalf("%d occurrences, %d open, %d runs", len(occ), open, len(e.runs(p.ID)))
	}
}

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

// TestSchedule_DSTOccurrences: a daily 09:00 schedule keeps 09:00 local
// time across the change to summer time.
func TestSchedule_DSTOccurrences(t *testing.T) {
	clk := newTestClock()
	clk.set(time.Date(2030, 3, 29, 12, 0, 0, 0, time.UTC)) // Friday before the change
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "Europe/Stockholm", Start: schedule.Start{Kind: schedule.KindAbsolute, At: "2030-03-30T09:00"},
		Recurrence: &schedule.Recurrence{Freq: schedule.Daily, Count: 3}})
	e.tick()
	occ := e.occurrences(p.ID)
	loc := mustLoc("Europe/Stockholm")
	var got []string
	for _, o := range occ {
		got = append(got, time.UnixMilli(o.StartsAt).In(loc).Format("01-02 15:04 MST"))
	}
	if strings.Join(got, "|") != "03-30 09:00 CET|03-31 09:00 CEST|04-01 09:00 CEST" {
		t.Fatalf("%v", got)
	}
	// The calendar has the same instants in UTC.
	r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/schedule/calendar.ics", nil)
	body := string(r.body)
	if r.code != 200 || !strings.Contains(r.header.Get("Content-Type"), "text/calendar") || !strings.Contains(body, "DTSTART:20300330T080000Z") ||
		!strings.Contains(body, "DTSTART:20300331T070000Z") || strings.Count(body, "BEGIN:VEVENT") != 3 {
		t.Fatalf("%d %s", r.code, body)
	}
	one := e.admin.do("GET", fmt.Sprintf("/api/v1/presentations/%s/schedule/calendar.ics?occurrence=%d", p.ID, occ[1].Key), nil)
	if strings.Count(string(one.body), "BEGIN:VEVENT") != 1 {
		t.Fatalf("%s", one.body)
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/schedule/calendar.ics?occurrence=7", nil); r.code != 404 {
		t.Fatalf("unknown occurrence: %d", r.code)
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/schedule/calendar.ics?occurrence=x", nil); r.code != 400 {
		t.Fatalf("bad occurrence: %d", r.code)
	}
}

// TestSchedule_RelativeAnchors: a start relative to another presentation's
// session end, and one relative to each occurrence of another schedule.
func TestSchedule_RelativeAnchors(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	a := e.admin.createPres(presenterDeck())
	b := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, b.ID, schedule.Spec{Timezone: "UTC", DurationMinutes: 15,
		Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorSessionEnd, Presentation: a.ID, OffsetMinutes: 5}})
	e.tick()
	if len(e.occurrences(b.ID)) != 0 {
		t.Fatal("occurrence before the anchor ended")
	}
	e.admin.control(a.ID, live.Control{Action: "start"})
	clk.add(10 * time.Minute)
	e.admin.control(a.ID, live.Control{Action: "stop"})
	end := clk.now()
	e.tick()
	occ := e.occurrences(b.ID)
	if len(occ) != 1 || occ[0].StartsAt != end.Add(5*time.Minute).UnixMilli() || occ[0].Key != -1 {
		t.Fatalf("%+v", occ)
	}
	clk.add(5 * time.Minute)
	e.tick()
	if !e.active(b.ID) {
		t.Fatal("follow-up survey did not open")
	}
	// A second session of A does not create another occurrence.
	e.admin.control(a.ID, live.Control{Action: "start"})
	e.admin.do("POST", "/api/v1/presentations/"+a.ID+"/sessions", map[string]string{})
	clk.add(time.Minute)
	e.admin.control(a.ID, live.Control{Action: "stop"})
	e.tick()
	if len(e.occurrences(b.ID)) != 1 {
		t.Fatal("fired twice")
	}

	// Relative to each occurrence of a parent schedule, 10 minutes before.
	parent := e.admin.createPres(presenterDeck())
	child := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, parent.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(2 * time.Hour)},
		Recurrence: &schedule.Recurrence{Freq: schedule.Weekly, Count: 3}})
	out := putSchedule(t, e.admin, child.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorOccurrence,
		Presentation: parent.ID, OffsetMinutes: -10}})
	if len(out.Occurrences) != 3 || out.Occurrences[0].StartsAt != clk.now().Add(110*time.Minute).UnixMilli() {
		t.Fatalf("planned: %+v", out.Occurrences)
	}
	e.tick()
	po, co := e.occurrences(parent.ID), e.occurrences(child.ID)
	if len(po) != 2 || len(co) != 2 || co[0].Key != po[0].Key || co[0].StartsAt != po[0].StartsAt-600000 {
		t.Fatalf("parent %+v child %+v", po, co)
	}
	// A chain is refused.
	grand := e.admin.createPres(surveyDeck())
	r := e.admin.do("PUT", "/api/v1/presentations/"+grand.ID+"/schedule", schedule.Spec{Timezone: "UTC",
		Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorOccurrence, Presentation: child.ID}})
	if r.code != 400 || !strings.Contains(string(r.body), "start.presentation") {
		t.Fatalf("chain: %d %s", r.code, r.body)
	}
	// An anchor without a schedule.
	r = e.admin.do("PUT", "/api/v1/presentations/"+grand.ID+"/schedule", schedule.Spec{Timezone: "UTC",
		Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorOccurrence, Presentation: a.ID}})
	if r.code != 400 {
		t.Fatalf("no schedule: %d %s", r.code, r.body)
	}
	// Itself.
	r = e.admin.do("PUT", "/api/v1/presentations/"+grand.ID+"/schedule", schedule.Spec{Timezone: "UTC",
		Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorSessionEnd, Presentation: grand.ID}})
	if r.code != 400 {
		t.Fatalf("self: %d %s", r.code, r.body)
	}
}

// TestSchedule_SecurityAuthz: who may read and change schedules, anchors
// to other people's presentations, and validation.
func TestSchedule_SecurityAuthz(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk, withMail)
	owner := e.user("owner@example.org", auth.RolePresenter)
	viewer := e.user("viewer@example.org", auth.RolePresenter)
	stranger := e.user("stranger@example.org", auth.RolePresenter)
	p := owner.createPres(surveyDeck())
	e.grant(p.ID, "viewer@example.org", auth.ShareViewer)
	spec := schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}}
	putSchedule(t, owner, p.ID, spec)
	base := "/api/v1/presentations/" + p.ID + "/schedule"
	// A viewer may read the schedule and calendar but change nothing and
	// not see recipients.
	if out := getSchedule(t, viewer, p.ID); out.Schedule == nil || out.CanEdit || out.Recipients != 0 {
		t.Fatalf("%+v", out)
	}
	if r := viewer.do("GET", base+"/calendar.ics", nil); r.code != 200 {
		t.Fatalf("viewer ics: %d", r.code)
	}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"PUT", base, spec}, {"DELETE", base, nil}, {"POST", base + "/pause", nil}, {"POST", base + "/resume", nil},
		{"POST", base + "/occurrences/1/skip", nil}, {"GET", base + "/recipients", nil},
		{"POST", base + "/recipients", map[string]any{"emails": []string{"x@example.org"}}}, {"DELETE", base + "/recipients/abc", nil},
	} {
		if r := viewer.do(c.method, c.path, c.body); r.code != 404 {
			t.Errorf("viewer %s %s: %d", c.method, c.path, r.code)
		}
		if r := stranger.do(c.method, c.path, c.body); r.code != 404 {
			t.Errorf("stranger %s %s: %d", c.method, c.path, r.code)
		}
	}
	if r := stranger.do("GET", base, nil); r.code != 404 {
		t.Fatalf("stranger read: %d", r.code)
	}
	if r := stranger.do("GET", base+"/calendar.ics", nil); r.code != 404 {
		t.Fatalf("stranger ics: %d", r.code)
	}
	// Without the CSRF token nothing changes.
	noCSRF := *owner
	noCSRF.csrf = ""
	if r := noCSRF.do("PUT", base, spec); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
	// Anchors on presentations the caller cannot present.
	theirs := stranger.createPres(presenterDeck())
	r := owner.do("PUT", base, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorSessionEnd, Presentation: theirs.ID}})
	if r.code != 400 || !strings.Contains(string(r.body), "start.presentation") {
		t.Fatalf("foreign anchor: %d %s", r.code, r.body)
	}
	r = owner.do("PUT", base, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindRelative, Anchor: schedule.AnchorSessionEnd, Presentation: model.NewID()}})
	if r.code != 400 {
		t.Fatalf("unknown anchor: %d %s", r.code, r.body)
	}
	// Validation.
	for name, body := range map[string]any{
		"past":       schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(-time.Hour)}},
		"zone":       schedule.Spec{Timezone: "Nowhere/City", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}},
		"ended rule": schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(-72 * time.Hour)}, Recurrence: &schedule.Recurrence{Freq: schedule.Daily, Count: 2}},
		"unknown":    map[string]any{"timezone": "UTC", "start": map[string]any{"kind": "absolute", "at": clk.local(time.Hour)}, "evil": 1},
		"huge":       strings.Repeat(" ", maxScheduleBody+1),
	} {
		if r := owner.do("PUT", base, body); r.code != 400 && r.code != 413 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	// Unknown presentations.
	if r := owner.do("GET", "/api/v1/presentations/nope/schedule", nil); r.code != 404 {
		t.Fatalf("%d", r.code)
	}
	if r := owner.do("GET", "/api/v1/presentations/"+model.NewID()+"/schedule/recipients", nil); r.code != 404 {
		t.Fatalf("%d", r.code)
	}
}

// TestSchedule_RecipientsAndReminders: invitations, one reminder per
// occurrence however often (and wherever) the scheduler runs, calendar and
// unsubscribe links, and no e-mail without mail configuration.
func TestSchedule_RecipientsAndReminders(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk, withMail)
	p := e.admin.createPres(surveyDeck())
	base := "/api/v1/presentations/" + p.ID + "/schedule"
	if r := e.admin.do("POST", base+"/recipients", map[string]any{"emails": []string{"a@example.org"}}); r.code != 404 {
		t.Fatalf("recipients without schedule: %d", r.code)
	}
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "Europe/Oslo", ReminderMinutes: 60,
		Start:      schedule.Start{Kind: schedule.KindAbsolute, At: clk.now().Add(3 * time.Hour).In(mustLoc("Europe/Oslo")).Format(schedule.LocalLayout)},
		Recurrence: &schedule.Recurrence{Freq: schedule.Daily, Count: 2}})
	for _, bad := range []any{
		map[string]any{"emails": []string{}},
		map[string]any{"emails": []string{"not an address"}},
		map[string]any{"emails": []string{"Eve <eve@example.org>"}},
		map[string]any{"emails": []string{"a@example.org\r\nBcc: x@example.org"}},
		map[string]any{"emails": make([]string, maxRecipientsPerRequest+1)},
	} {
		if r := e.admin.do("POST", base+"/recipients", bad); r.code != 400 {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	r := e.admin.do("POST", base+"/recipients", map[string]any{"emails": []string{"Ann@Example.org", "bo@example.org", "ann@example.org"}, "lang": "nb"})
	if r.code != 200 {
		t.Fatalf("add: %d %s", r.code, r.body)
	}
	var rl struct {
		Recipients []store.ScheduleRecipient `json:"recipients"`
	}
	r.json(t, &rl)
	if len(rl.Recipients) != 2 || rl.Recipients[0].Email != "ann@example.org" || rl.Recipients[0].Lang != "nb" {
		t.Fatalf("%+v", rl)
	}
	e.srv.FlushMail(5 * time.Second)
	inv := e.mail.To("ann@example.org")
	if len(inv) != 1 || !strings.Contains(inv[0].Subject, "Weekly pulse") || !strings.Contains(inv[0].Text, "/j/"+p.Code) ||
		!strings.Contains(inv[0].Text, "(Europe/Oslo)") || !strings.Contains(inv[0].Text, "/unsubscribe#t=") {
		t.Fatalf("invitation: %+v", inv)
	}
	// The audit log never has the addresses.
	if strings.Contains(e.logText(), "ann@example.org") {
		t.Fatal("address in the logs")
	}
	calLink := linkAfter(t, inv[0].Text, "/api/v1/schedule/calendar.ics?t=")
	unsubTok := linkAfter(t, inv[0].Text, "/unsubscribe#t=")
	// Calendar link.
	anon := e.client()
	cal := anon.do("GET", "/api/v1/schedule/calendar.ics?t="+url.QueryEscape(calLink), nil)
	if cal.code != 200 || strings.Count(string(cal.body), "BEGIN:VEVENT") != 2 || cal.header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("calendar: %d %s", cal.code, cal.body)
	}
	// Tokens are not interchangeable and cannot be forged.
	for _, tok := range []string{unsubTok, flipLast(calLink), "", "x.y"} {
		if r := anon.do("GET", "/api/v1/schedule/calendar.ics?t="+url.QueryEscape(tok), nil); r.code != 404 {
			t.Errorf("calendar with %q: %d", tok, r.code)
		}
	}
	if r := anon.do("POST", "/api/v1/schedule/unsubscribe", map[string]string{"token": calLink}); r.code != 404 {
		t.Fatalf("unsubscribe with calendar token: %d", r.code)
	}
	// Reminders: none before the time; at the time exactly one per
	// recipient, even when several schedulers run.
	clk.add(time.Hour)
	e.tick()
	e.srv.FlushMail(5 * time.Second)
	if n := len(e.mail.To("bo@example.org")); n != 1 {
		t.Fatalf("early reminder: %d", n)
	}
	other := schedEnvOn(t, clk, e.cfg, e.st, e.db)
	clk.add(time.Hour + time.Minute)
	var wg sync.WaitGroup
	for _, srv := range []*Server{e.srv, other.srv, e.srv} {
		wg.Add(1)
		go func() { defer wg.Done(); srv.schedulerTick(context.Background()) }()
	}
	wg.Wait()
	e.srv.FlushMail(5 * time.Second)
	other.srv.FlushMail(5 * time.Second)
	reminders := 0
	for _, m := range append(e.mail.To("bo@example.org"), other.mail.To("bo@example.org")...) {
		if strings.HasPrefix(m.Subject, "Påminnelse") {
			reminders++
		}
	}
	if reminders != 1 {
		t.Fatalf("%d reminders", reminders)
	}
	// Unsubscribe: the address is deleted; the link then is invalid.
	cross := e.client()
	cross.headers["Origin"] = "https://evil.example"
	if r := cross.do("POST", "/api/v1/schedule/unsubscribe", map[string]string{"token": unsubTok}); r.code != 403 {
		t.Fatalf("cross-origin unsubscribe: %d", r.code)
	}
	if r := anon.do("POST", "/api/v1/schedule/unsubscribe", map[string]string{"token": unsubTok}); r.code != 200 {
		t.Fatalf("unsubscribe: %d %s", r.code, r.body)
	}
	if r := anon.do("POST", "/api/v1/schedule/unsubscribe", map[string]string{"token": unsubTok}); r.code != 404 {
		t.Fatalf("second unsubscribe: %d", r.code)
	}
	e.admin.do("GET", base+"/recipients", nil).json(t, &rl)
	if len(rl.Recipients) != 1 || rl.Recipients[0].Email != "bo@example.org" {
		t.Fatalf("%+v", rl)
	}
	// Remove the other one.
	if r := e.admin.do("DELETE", base+"/recipients/"+rl.Recipients[0].ID, nil); r.code != 200 {
		t.Fatalf("delete: %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/recipients/"+rl.Recipients[0].ID, nil); r.code != 404 {
		t.Fatalf("delete twice: %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/recipients/bad'id", nil); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
}

func linkAfter(t *testing.T, text, marker string) string {
	t.Helper()
	i := strings.Index(text, marker)
	if i < 0 {
		t.Fatalf("no %s in %s", marker, text)
	}
	rest := text[i+len(marker):]
	if j := strings.IndexAny(rest, "\n "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// TestSchedule_NoMailWithoutConfig: without mail nothing is sent and
// recipients can still be managed.
func TestSchedule_NoMailWithoutConfig(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	out := putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "UTC", ReminderMinutes: 5, Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}})
	if out.Mail {
		t.Fatal("mail reported as configured")
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/schedule/recipients", map[string]any{"emails": []string{"a@example.org"}}); r.code != 200 {
		t.Fatalf("%d", r.code)
	}
	clk.add(56 * time.Minute)
	e.tick()
	e.srv.FlushMail(time.Second)
	if n := len(e.mail.Messages()); n != 0 {
		t.Fatalf("%d messages", n)
	}
	if o := e.occurrences(p.ID)[0]; o.RemindedAt != 0 {
		t.Fatal("reminder marked as sent")
	}
}

// TestSchedule_DeletedOrTrashed: an occurrence of a presentation in the
// trash does not open; deleting a presentation deletes its schedule.
func TestSchedule_DeletedOrTrashed(t *testing.T) {
	clk := newTestClock()
	e := newSchedEnv(t, clk)
	p := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, p.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}})
	e.tick()
	// In the trash.
	if err := e.st.TrashPresentation(context.Background(), &store.TrashItem{TargetID: p.ID, OwnerID: p.OwnerID, Label: p.Title}); err != nil {
		t.Fatal(err)
	}
	clk.add(time.Hour)
	e.tick()
	if o := e.occurrences(p.ID)[0]; o.Status != store.OccMissed {
		t.Fatalf("%+v", o)
	}
	// Deleting the presentation removes the schedule.
	q := e.admin.createPres(surveyDeck())
	putSchedule(t, e.admin, q.ID, schedule.Spec{Timezone: "UTC", Start: schedule.Start{Kind: schedule.KindAbsolute, At: clk.local(time.Hour)}})
	if err := e.st.DeletePresentation(context.Background(), q.ID); err != nil {
		t.Fatal(err)
	}
	e.tick()
	if _, err := e.st.ScheduleOf(context.Background(), q.ID); err == nil {
		t.Fatal("schedule kept")
	}
}
