package app

// Crash tests for LMS grade passback: a real server (the crash child) is
// killed with SIGKILL while it sends a queued grade, before the score
// reaches the platform and after the platform accepted it but before the
// outcome is recorded. After a restart on the same database the grade is
// sent and recorded as sent; a score posted twice is the same score (an
// AGS score replaces the learner's result, it does not add to it).
//
// The fake LMS is plain HTTP in this process: it hands out tokens without
// checking the client assertion (launch and token security are tested in
// internal/server) and records every score.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/failpoint"
	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/store"
)

type crashLMS struct {
	*httptest.Server
	mu     sync.Mutex
	scores map[string][]lti.Score // by user id
}

func newCrashLMS(t *testing.T) *crashLMS {
	l := &crashLMS{scores: map[string][]lti.Score{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600})
	})
	mux.HandleFunc("POST /lineitems/1/scores", func(w http.ResponseWriter, r *http.Request) {
		var sc lti.Score
		if err := json.NewDecoder(r.Body).Decode(&sc); err != nil || sc.UserID == "" || sc.ScoreGiven == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		l.mu.Lock()
		l.scores[sc.UserID] = append(l.scores[sc.UserID], sc)
		l.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	l.Server = httptest.NewServer(mux)
	t.Cleanup(l.Close)
	return l
}

func (l *crashLMS) of(user string) []lti.Score {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]lti.Score(nil), l.scores[user]...)
}

func TestCrash_LTIGradeResumes(t *testing.T) {
	if testing.Short() {
		t.Skip("starts and kills server processes")
	}
	for _, b := range crashBackends(t) {
		t.Run(b.name, func(t *testing.T) {
			cfgPath := crashConfig(t, b, "durable")
			f, err := os.OpenFile(cfgPath, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = f.WriteString("lti:\n  enabled: true\n")
			f.Close()
			lms := newCrashLMS(t)
			owner := t
			c := startCrashChild(t, owner, cfgPath) // creates the schema
			ctx := context.Background()
			st, err := store.Open(ctx, b.name, b.dsn, store.Options{MaxOpenConns: 2})
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err := st.CreateLTIPlatform(ctx, &store.LTIPlatform{ID: "plat", Name: "LMS", Issuer: lms.URL, ClientID: "client",
				Deployments: []string{"1"}, AuthURL: lms.URL + "/auth", JWKSURL: lms.URL + "/jwks", TokenURL: lms.URL + "/token",
				InstructorAccess: store.LTIAccessNone, Enabled: true}); err != nil {
				t.Fatal(err)
			}
			if err := st.PutLTILink(ctx, &store.LTILink{ID: "link", PlatformID: "plat", PresentationID: "pres", ResourceLinkID: "rl",
				LineItemURL: lms.URL + "/lineitems/1", AGSScopes: []string{lti.ScopeScore}, Gradable: true}); err != nil {
				t.Fatal(err)
			}
			// queue puts a grade for user in the queue, due at once.
			queue := func(user string, score float64) {
				t.Helper()
				if err := st.TouchLTILearner(ctx, &store.LTILearner{LinkID: "link", ParticipantID: "p-" + user, PresentationID: "pres",
					PlatformID: "plat", UserSub: user}); err != nil {
					t.Fatal(err)
				}
				now := time.Now().UnixMilli()
				if err := st.SetLTIGrade(ctx, "link", "p-"+user, store.LTIGradePending, now, store.LTIGrade{ScoreGiven: score, ScoreMaximum: 10,
					ActivityProgress: lti.ActivityCompleted, GradingProgress: lti.GradingFullyGraded, QueuedAt: now}); err != nil {
					t.Fatal(err)
				}
			}
			learner := func(user string) *store.LTILearner {
				t.Helper()
				l, err := st.GetLTILearner(ctx, "link", "p-"+user)
				if err != nil {
					t.Fatal(err)
				}
				return l
			}
			waitSent := func(user string) {
				t.Helper()
				deadline := time.Now().Add(30 * time.Second)
				for learner(user).Status != store.LTIGradeSent {
					if time.Now().After(deadline) {
						t.Fatalf("%s: grade not sent after the restart: %+v", user, learner(user))
					}
					time.Sleep(50 * time.Millisecond)
				}
			}
			cases := []struct {
				name, fp, user string
				posted         int // scores at the LMS when the server dies
			}{
				{"killed-before-score", failpoint.LTIBeforeScore, "u1", 0},
				{"killed-after-score-before-record", failpoint.LTIAfterScore, "u2", 1},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					c.arm(t, tc.fp)
					queue(tc.user, 7)
					c.waitHit(t, tc.fp) // the worker claimed it (runs every 5 s)
					c.kill()
					l := learner(tc.user)
					if l.Status != store.LTIGradePending || l.Grade.Attempts != 1 || l.NextAt <= time.Now().UnixMilli() {
						t.Fatalf("after the crash: %+v, want pending, claimed, one attempt counted", l)
					}
					if n := len(lms.of(tc.user)); n != tc.posted {
						t.Fatalf("scores at the LMS after the crash = %d, want %d", n, tc.posted)
					}
					// The dead node's claim expires (fast-forwarded here
					// instead of waiting two minutes).
					if err := st.SetLTIGrade(ctx, "link", l.ParticipantID, l.Status, time.Now().Add(-time.Second).UnixMilli(), l.Grade); err != nil {
						t.Fatal(err)
					}
					c = startCrashChild(t, owner, cfgPath)
					waitSent(tc.user)
					scores := lms.of(tc.user)
					if len(scores) != tc.posted+1 {
						t.Fatalf("scores at the LMS = %d, want %d", len(scores), tc.posted+1)
					}
					for _, sc := range scores {
						if *sc.ScoreGiven != 7 || *sc.ScoreMaximum != 10 || sc.ActivityProgress != lti.ActivityCompleted {
							t.Fatalf("score = %+v", sc)
						}
					}
					if l := learner(tc.user); l.Grade.Attempts != 2 || l.Grade.SentAt == 0 || l.Grade.LastError != "" {
						t.Fatalf("recorded = %+v", l)
					}
				})
			}
			// Grades queued while the server is down are sent when it
			// starts.
			c.kill()
			queue("u3", 4)
			c = startCrashChild(t, owner, cfgPath)
			waitSent("u3")
			if s := lms.of("u3"); len(s) != 1 || *s[0].ScoreGiven != 4 {
				t.Fatalf("queued while down: %+v", s)
			}
			c.kill()
		})
	}
}
