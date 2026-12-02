package live

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

// Slide configs used across tests.
const (
	cfgPoll       = `{"title":"Favourite fjord? ÅÄÖ 🐟","options":[{"label":"Geiranger"},{"label":"Nærøy"},{"label":"Sogne"},{"label":"Hardanger"}],"show_results_to_audience":true,"notes":"SECRET-NOTES-POLL"}`
	cfgPollChange = `{"title":"Change","options":[{"label":"A"},{"label":"B"}],"allow_change":true,"show_results_to_audience":true}`
	cfgPollHidden = `{"title":"Hidden","options":[{"label":"A"},{"label":"B"}],"show_results_to_audience":true,"hide_results_until_reveal":true}`
	cfgQuiz       = `{"title":"Capital of Finland?","options":[{"id":"hel","label":"Helsinki","correct":true},{"id":"tur","label":"Turku"}],"time_limit":10,"notes":"SECRET-NOTES-QUIZ"}`
	cfgWords      = `{"title":"Words 💬","max_entries":3}`
	cfgOpen       = `{"title":"Open","max_entries":2}`
	cfgQA         = `{"title":"Q&A","moderation":true,"allow_upvotes":true}`
	cfgQAOpen     = `{"title":"Q&A open","allow_upvotes":false}`
	cfgBoard      = `{"title":"Leaderboard"}`
	cfgContent    = `{"title":"Hello","notes":"SECRET-NOTES-CONTENT"}`
)

type slideDef struct{ typ, cfg string }

type fixture struct {
	t     testing.TB
	st    *store.Store
	e     *Engine
	owner *store.User
	cfg   config.Live
}

func testLiveConfig() config.Live {
	c := config.Default().Live
	c.BroadcastInterval = 20 * time.Millisecond
	c.HeartbeatInterval = time.Hour
	c.MaxParticipants = 0
	return c
}

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newFixture(t testing.TB) *fixture { return newFixtureCfg(t, testLiveConfig()) }

func newFixtureCfg(t testing.TB, c config.Live) *fixture {
	t.Helper()
	ctx := context.Background()
	dsn := "file:" + filepath.Join(t.TempDir(), "live.db") + "?_pragma=foreign_keys(1)"
	st, err := store.Open(ctx, config.Database{Driver: "sqlite", DSN: dsn, MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	u := &store.User{Email: "owner@example.com", Role: "presenter"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, st: st, owner: u, cfg: c}
	f.e = NewEngine(st, discard(), c)
	t.Cleanup(func() {
		f.e.Close()
		_ = st.Close()
	})
	return f
}

// restart simulates a server restart: close the engine and start a fresh
// one on the same database.
func (f *fixture) restart() {
	f.e.Close()
	f.e = NewEngine(f.st, discard(), f.cfg)
}

func (f *fixture) deck(settings string, defs ...slideDef) (*store.Presentation, []*store.Slide) {
	f.t.Helper()
	ctx := context.Background()
	if settings == "" {
		settings = "{}"
	}
	p := &store.Presentation{OwnerID: f.owner.ID, Title: "Deck ÆØÅ 🎉", Settings: json.RawMessage(settings)}
	if err := f.st.CreatePresentation(ctx, p); err != nil {
		f.t.Fatal(err)
	}
	var out []*store.Slide
	for _, d := range defs {
		sl := &store.Slide{PresentationID: p.ID, Position: -1, Type: d.typ, Config: json.RawMessage(d.cfg)}
		if err := f.st.CreateSlide(ctx, sl); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, sl)
	}
	return p, out
}

func (f *fixture) start(p *store.Presentation) *Room {
	f.t.Helper()
	ctx := context.Background()
	ls, err := f.e.Start(ctx, p, f.owner.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	r, err := f.e.Room(ctx, ls.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *fixture) join(r *Room) (*store.Participant, string) {
	f.t.Helper()
	p, tok, err := r.Join(context.Background(), "", "")
	if err != nil {
		f.t.Fatal(err)
	}
	return p, tok
}

func ctl(t testing.TB, r *Room, c Control) {
	t.Helper()
	if err := r.Apply(context.Background(), c); err != nil {
		t.Fatalf("apply %+v: %v", c, err)
	}
}

func mustJSON(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// drain returns the last snapshot payload received within d.
func waitFor(t testing.TB, ch <-chan []byte, d time.Duration, pred func(string) bool) string {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				t.Fatal("channel closed while waiting")
			}
			if pred(string(m)) {
				return string(m)
			}
		case <-deadline:
			t.Fatal("timed out waiting for message")
		}
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
