package server

// Durable grade passback: claims, restarts, shutdown, cluster nodes and
// failure reasons (the crash tests with a killed process are in
// internal/app/crash_test.go).

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/failpoint"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

// ltiLearners returns the learners of a presentation by platform user id.
func ltiLearners(t *testing.T, le *ltiEnv, presID string) map[string]store.LTILearner {
	t.Helper()
	ls, err := le.st.ListLTILearners(context.Background(), presID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.LTILearner{}
	for _, l := range ls {
		out[l.UserSub] = l
	}
	return out
}

// ltiMakeDue makes every pending grade due now (as if its backoff or
// claim had run out), keeping the rest of its state.
func ltiMakeDue(t *testing.T, le *ltiEnv, presID string) {
	t.Helper()
	for _, l := range ltiLearners(t, le, presID) {
		if l.Status == store.LTIGradePending {
			if err := le.st.SetLTIGrade(context.Background(), l.LinkID, l.ParticipantID, l.Status, time.Now().Add(-time.Second).UnixMilli(), l.Grade); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// ltiScoresBy returns the scores posted per platform user id.
func ltiScoresBy(le *ltiEnv) map[string][]float64 {
	out := map[string][]float64{}
	for _, li := range le.plat.LineItems() {
		for _, sc := range le.plat.Scores(li.ID) {
			out[sc.UserID] = append(out[sc.UserID], *sc.ScoreGiven)
		}
	}
	return out
}

// A worker starts by sending what is already due (grades left pending by
// a previous run), without waiting for its first interval.
func TestLTI_GradeWorkerResumesAtStart(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	teacher.control(pres.ID, live.Control{Action: "stop"})
	old := ltiGradeInterval
	ltiGradeInterval = time.Hour
	t.Cleanup(func() { ltiGradeInterval = old })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { le.srv.runLTIGrades(ctx); close(done) }()
	eventuallyT(t, "grades sent at start", func() bool {
		ls := ltiLearners(t, le, pres.ID)
		return ls["a"].Status == store.LTIGradeSent && ls["b"].Status == store.LTIGradeSent
	})
	cancel()
	<-done
}

// A grade queued again while its older score is being sent is not marked
// sent with the old score: the newer one is sent next, and an attempt that
// sees the change before posting does not post at all.
func TestLTI_GradeQueuedAgainDuringSend(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	teacher.control(pres.ID, live.Control{Action: "stop"})
	ctx := context.Background()
	requeue := func() {
		for _, l := range ltiLearners(t, le, pres.ID) {
			g := l.Grade
			g.ScoreGiven, g.Attempts, g.QueuedAt = 1, 0, time.Now().UnixMilli()
			_ = le.st.SetLTIGrade(ctx, l.LinkID, l.ParticipantID, store.LTIGradePending, time.Now().UnixMilli(), g)
		}
	}
	var once sync.Once
	le.plat.SetScoreHook(func() { once.Do(requeue) })
	le.srv.ltiGradeTick(ctx)
	le.plat.SetScoreHook(nil)
	ls := ltiLearners(t, le, pres.ID)
	for sub, l := range ls {
		if l.Status != store.LTIGradePending || l.Grade.ScoreGiven != 1 || l.Grade.Attempts != 0 {
			t.Fatalf("%s: the newer grade was overwritten: %+v", sub, l)
		}
	}
	if n := len(ltiScoresBy(le)["a"]) + len(ltiScoresBy(le)["b"]); n != 1 {
		t.Fatalf("old scores posted = %d, want 1 (the second attempt saw the change first)", n)
	}
	ltiMakeDue(t, le, pres.ID)
	if sent, _ := le.srv.ltiGradeTick(ctx); sent != 2 {
		t.Fatalf("newer grades sent = %d", sent)
	}
	for sub, scores := range ltiScoresBy(le) {
		if scores[len(scores)-1] != 1 {
			t.Fatalf("%s: the LMS ends with %v", sub, scores)
		}
	}
	// Changed between the claim and the post (failpoint): nothing posted.
	requeue()
	ltiMakeDue(t, le, pres.ID)
	failpoint.Enable(failpoint.LTIBeforeScore, requeue)
	t.Cleanup(func() { failpoint.Disable(failpoint.LTIBeforeScore) })
	before := ltiScoresBy(le)
	sent, failed := le.srv.ltiGradeTick(ctx)
	failpoint.Disable(failpoint.LTIBeforeScore)
	after := ltiScoresBy(le)
	if sent != 0 || failed != 0 || len(after["a"]) != len(before["a"]) || len(after["b"]) != len(before["b"]) {
		t.Fatalf("superseded attempts posted: sent %d failed %d", sent, failed)
	}
}

// Each failure gets a reason for the grades view; "Retry failed" queues
// failed grades again with their score.
func TestLTI_GradeFailureReasonsAndRetry(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	teacher.control(pres.ID, live.Control{Action: "stop"})
	ctx := context.Background()
	status := func() ltiStatus {
		var st ltiStatus
		teacher.do("GET", "/api/v1/presentations/"+pres.ID+"/lti", nil).json(t, &st)
		return st
	}
	retry := func(body map[string]any, want int) ltiStatus {
		t.Helper()
		r := teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades/retry", body)
		if r.code != http.StatusAccepted {
			t.Fatalf("retry: %d %s", r.code, r.body)
		}
		var st ltiStatus
		r.json(t, &st)
		if st.Counts["pending"] != want {
			t.Fatalf("retry queued %+v, want %d", st.Counts, want)
		}
		return st
	}
	expectReason := func(reason string) {
		t.Helper()
		st := status()
		if st.Counts["failed"] != 2 || st.MaxAttempts != le.cfg.LTI.GradeMaxAttempts {
			t.Fatalf("status = %+v", st)
		}
		for _, l := range st.Learners {
			if l.Status != "failed" || l.Grade.Reason != reason || l.Grade.LastError == "" {
				t.Fatalf("learner = %+v, want reason %s", l, reason)
			}
		}
	}
	// 409: the platform holds a newer score.
	le.plat.FailNext(2, http.StatusConflict)
	if _, failed := le.srv.ltiGradeTick(ctx); failed != 2 {
		t.Fatalf("409 failed = %d", failed)
	}
	expectReason(store.LTIReasonNewer)
	retry(map[string]any{}, 2)
	if evs := le.audited(t, "lti.grades_retry"); len(evs) != 1 {
		t.Fatalf("retry audit = %d", len(evs))
	}
	if sent, _ := le.srv.ltiGradeTick(ctx); sent != 2 {
		t.Fatalf("retried sent = %d", sent)
	}
	for sub, scores := range ltiScoresBy(le) {
		if len(scores) != 1 || scores[0] != 1000 {
			t.Fatalf("%s: scores %v (retry must keep the stored score)", sub, scores)
		}
	}
	// 400: refused.
	links, _ := le.st.ListLTILinks(ctx, pres.ID)
	teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{})
	le.plat.FailNext(2, http.StatusBadRequest)
	le.srv.ltiGradeTick(ctx)
	expectReason(store.LTIReasonRejected)
	retry(map[string]any{"link_id": "another-link"}, 0)
	retry(map[string]any{"link_id": links[0].ID}, 2)
	// Unavailable until the attempts run out.
	le.cfg.LTI.GradeMaxAttempts = 2
	le.plat.FailNext(4, http.StatusServiceUnavailable)
	le.srv.ltiGradeTick(ctx)
	for _, l := range status().Learners {
		if l.Status != "pending" || l.Grade.Reason != store.LTIReasonUnavailable || l.Grade.Attempts != 1 || l.NextAt <= time.Now().UnixMilli() {
			t.Fatalf("retrying = %+v", l)
		}
	}
	ltiMakeDue(t, le, pres.ID)
	le.srv.ltiGradeTick(ctx)
	expectReason(store.LTIReasonUnavailable)
	// The registration was switched off.
	retry(map[string]any{}, 2)
	p, _ := le.st.GetLTIPlatform(ctx, le.pid)
	p.Enabled = false
	_ = le.st.UpdateLTIPlatform(ctx, p)
	le.srv.ltiGradeTick(ctx)
	expectReason(store.LTIReasonLink)
	// Not for others' presentations, and a bad body is refused.
	other := le.user("other@example.org", "presenter")
	if r := other.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades/retry", map[string]any{}); r.code != http.StatusNotFound && r.code != http.StatusForbidden {
		t.Fatalf("other presenter: %d", r.code)
	}
	if r := teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades/retry", "nope"); r.code != http.StatusBadRequest {
		t.Fatalf("bad body: %d", r.code)
	}
}

// A node that died while sending holds its claim until it expires; then
// the grade is sent with the cut-short attempt counted, and a grade whose
// attempts were all cut short fails instead of looping.
func TestLTI_GradeClaimOfDeadNode(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	teacher.control(pres.ID, live.Control{Action: "stop"})
	ctx := context.Background()
	due, _ := le.st.DueLTIGrades(ctx, time.Now().UnixMilli(), 10)
	for _, l := range due {
		claimed := l.Grade
		claimed.Attempts++
		if ok, err := le.st.ClaimLTIGrade(ctx, &l, time.Now().Add(ltiClaimFor).UnixMilli(), claimed); !ok || err != nil {
			t.Fatalf("dead node's claim: %v %v", ok, err)
		}
	}
	if sent, failed := le.srv.ltiGradeTick(ctx); sent+failed != 0 {
		t.Fatal("sent a grade another node holds")
	}
	ltiMakeDue(t, le, pres.ID) // the claim expired
	if sent, _ := le.srv.ltiGradeTick(ctx); sent != 2 {
		t.Fatalf("after the claim expired sent = %d", sent)
	}
	for sub, l := range ltiLearners(t, le, pres.ID) {
		if l.Status != store.LTIGradeSent || l.Grade.Attempts != 2 {
			t.Fatalf("%s: %+v", sub, l)
		}
	}
	// All attempts cut short.
	for _, l := range ltiLearners(t, le, pres.ID) {
		g := l.Grade
		g.Attempts = le.cfg.LTI.GradeMaxAttempts
		_ = le.st.SetLTIGrade(ctx, l.LinkID, l.ParticipantID, store.LTIGradePending, time.Now().Add(-time.Second).UnixMilli(), g)
	}
	before := ltiScoresBy(le)
	if _, failed := le.srv.ltiGradeTick(ctx); failed != 2 {
		t.Fatalf("interrupted failed = %d", failed)
	}
	for sub, l := range ltiLearners(t, le, pres.ID) {
		if l.Status != store.LTIGradeFailed || l.Grade.Reason != store.LTIReasonInterrupted || len(ltiScoresBy(le)[sub]) != len(before[sub]) {
			t.Fatalf("%s: %+v", sub, l)
		}
	}
}

// Shutting down mid-send gives the claim back at once (the attempt not
// counted), so the next start sends the grade without waiting for the
// claim to expire.
func TestLTI_GradeShutdownReleasesClaim(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	teacher.control(pres.ID, live.Control{Action: "stop"})
	ctx, cancel := context.WithCancel(context.Background())
	le.plat.SetScoreHook(func() {
		cancel()
		time.Sleep(200 * time.Millisecond)
	})
	if sent, failed := le.srv.ltiGradeTick(ctx); sent+failed != 0 {
		t.Fatalf("sent %d failed %d while shutting down", sent, failed)
	}
	le.plat.SetScoreHook(nil)
	now := time.Now().UnixMilli()
	for sub, l := range ltiLearners(t, le, pres.ID) {
		if l.Status != store.LTIGradePending || l.Grade.Attempts != 0 || l.NextAt > now {
			t.Fatalf("%s after shutdown: %+v", sub, l)
		}
	}
	if sent, _ := le.srv.ltiGradeTick(context.Background()); sent != 2 {
		t.Fatalf("after restart sent = %d", sent)
	}
}

// ltiSecondNode is another server on the same database (and secret), as a
// second cluster node would be.
func ltiSecondNode(t *testing.T, le *ltiEnv) *Server {
	t.Helper()
	st, err := store.Open(context.Background(), "sqlite", "file:"+le.db, store.Options{MaxOpenConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	lm := live.NewManager(live.Config{BroadcastInterval: le.cfg.Live.BroadcastInterval, HeartbeatInterval: time.Second,
		PersistInterval: le.cfg.Live.PersistInterval, IdleUnloadAfter: time.Hour, MaxParticipants: 100,
		MaxOpenTextPerSlide: 100, MaxQuestionsPerSession: 100}, st, moderation.New(nil, nil), log)
	srv := New(Deps{Config: le.cfg, Source: testSource(le.cfg), Store: st, Live: lm, Log: log,
		Secret: []byte("0123456789abcdef0123456789abcdef"), Version: "test"})
	srv.SetLTIHTTPClient(le.plat.Client())
	t.Cleanup(func() {
		lm.Close()
		st.Close()
	})
	return srv
}

// Two nodes sending at the same time post each grade once.
func TestLTI_GradeClusterSingleSender(t *testing.T) {
	le := newLTIEnv(t, nil)
	teacher, pres, _, _ := ltiGradableSetup(t, le)
	other := ltiSecondNode(t, le)
	var posts atomic.Int32
	le.plat.SetScoreHook(func() {
		posts.Add(1)
		time.Sleep(30 * time.Millisecond) // widen the race
	})
	for round := 1; round <= 3; round++ {
		if round == 1 {
			teacher.control(pres.ID, live.Control{Action: "stop"})
		} else {
			teacher.do("POST", "/api/v1/presentations/"+pres.ID+"/lti/grades", map[string]any{})
		}
		var wg sync.WaitGroup
		for _, srv := range []*Server{le.srv, other, le.srv, other} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 3; i++ {
					srv.ltiGradeTick(context.Background())
				}
			}()
		}
		wg.Wait()
		if n := posts.Load(); n != int32(2*round) {
			t.Fatalf("round %d: %d score posts, want %d", round, n, 2*round)
		}
		for sub, l := range ltiLearners(t, le, pres.ID) {
			if l.Status != store.LTIGradeSent || l.Grade.Attempts != 1 {
				t.Fatalf("round %d, %s: %+v", round, sub, l)
			}
		}
	}
}

func TestLTI_GradeReason(t *testing.T) {
	if r := ltiGradeReason(errLTIPermanent); r != store.LTIReasonLink {
		t.Fatal(r)
	}
	if r := ltiGradeReason(context.DeadlineExceeded); r != store.LTIReasonUnavailable {
		t.Fatal(r)
	}
}
