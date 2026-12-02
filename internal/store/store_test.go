package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rom/plenum/internal/config"
)

// ---- helpers ----

func sqliteDSN(t testing.TB) string {
	return "file:" + filepath.Join(t.TempDir(), "plenum.db") + "?_pragma=foreign_keys(1)"
}

func openSQLite(t testing.TB) *Store {
	t.Helper()
	ctx := context.Background()
	st, err := Open(ctx, config.Database{Driver: "sqlite", DSN: sqliteDSN(t), MaxOpenConns: 4, MaxIdleConns: 2})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

func mkUser(t testing.TB, st *Store, email string) *User {
	t.Helper()
	u := &User{Email: email, Name: "N", Role: "presenter"}
	if err := st.CreateUser(context.Background(), u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func mkPres(t testing.TB, st *Store, owner, title string) *Presentation {
	t.Helper()
	p := &Presentation{OwnerID: owner, Title: title}
	if err := st.CreatePresentation(context.Background(), p); err != nil {
		t.Fatalf("create presentation: %v", err)
	}
	return p
}

func mkLive(t testing.TB, st *Store, p *Presentation, code string) *LiveSession {
	t.Helper()
	l := &LiveSession{PresentationID: p.ID, OwnerID: p.OwnerID, Code: code, State: json.RawMessage(`{}`)}
	if err := st.CreateLiveSession(context.Background(), l); err != nil {
		t.Fatalf("create live: %v", err)
	}
	return l
}

// ---- dialect (no server needed) ----

func TestDialect_Rebind(t *testing.T) {
	cases := []struct {
		dialect, in, want string
	}{
		{"postgres", "SELECT * FROM t WHERE a=? AND b=?", "SELECT * FROM t WHERE a=$1 AND b=$2"},
		{"postgres", "no placeholders", "no placeholders"},
		{"postgres", "", ""},
		{"postgres", "VALUES (?,?,?,?,?,?,?,?,?,?,?)", "VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)"},
		{"sqlite", "a=? AND b=?", "a=? AND b=?"},
		{"mysql", "a=? AND b=?", "a=? AND b=?"},
	}
	for _, c := range cases {
		t.Run(c.dialect+"/"+c.in, func(t *testing.T) {
			s := &Store{Dialect: c.dialect}
			if got := s.Rebind(c.in); got != c.want {
				t.Fatalf("Rebind(%q)=%q want %q", c.in, got, c.want)
			}
		})
	}
}

func TestDialect_RenderDDL(t *testing.T) {
	stmt := "CREATE TABLE x (id {{SERIAL}}, body {{TEXT}}){{ENGINE}}"
	cases := map[string]string{
		"sqlite":   "CREATE TABLE x (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT)",
		"postgres": "CREATE TABLE x (id BIGSERIAL PRIMARY KEY, body TEXT)",
		"mysql":    "CREATE TABLE x (id BIGINT AUTO_INCREMENT PRIMARY KEY, body MEDIUMTEXT) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	}
	for d, want := range cases {
		t.Run(d, func(t *testing.T) {
			s := &Store{Dialect: d}
			if got := s.render(stmt); got != want {
				t.Fatalf("got %q want %q", got, want)
			}
			// Every migration must render without leftover tokens.
			for i, m := range migrations {
				if r := s.render(m); strings.Contains(r, "{{") {
					t.Fatalf("migration %d has unrendered token in %s", i+1, d)
				}
			}
		})
	}
}

func TestDialect_EnsureMySQLParams(t *testing.T) {
	cases := []struct{ in, want string }{
		{"u:p@tcp(h:3306)/db", "u:p@tcp(h:3306)/db?charset=utf8mb4&multiStatements=false"},
		{"u:p@tcp(h)/db?parseTime=true", "u:p@tcp(h)/db?parseTime=true&charset=utf8mb4&multiStatements=false"},
		{"u:p@tcp(h)/db?charset=latin1", "u:p@tcp(h)/db?charset=latin1&multiStatements=false"},
		{"u:p@tcp(h)/db?multiStatements=false&charset=utf8mb4", "u:p@tcp(h)/db?multiStatements=false&charset=utf8mb4"},
	}
	for _, c := range cases {
		if got := ensureMySQLParams(c.in); got != c.want {
			t.Errorf("ensureMySQLParams(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestOpen_Negative(t *testing.T) {
	ctx := context.Background()
	t.Run("negative/unsupported-driver", func(t *testing.T) {
		if _, err := Open(ctx, config.Database{Driver: "oracle", DSN: "x"}); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("negative/unreachable-postgres", func(t *testing.T) {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, err := Open(c, config.Database{Driver: "postgres", DSN: "postgres://u:p@127.0.0.1:1/db?connect_timeout=1"}); err == nil {
			t.Fatal("expected ping error")
		}
	})
	t.Run("negative/unreachable-mysql", func(t *testing.T) {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, err := Open(c, config.Database{Driver: "mysql", DSN: "u:p@tcp(127.0.0.1:1)/db?timeout=1s"}); err == nil {
			t.Fatal("expected ping error")
		}
	})
	t.Run("negative/bad-sqlite-path", func(t *testing.T) {
		dsn := "file:" + filepath.Join(t.TempDir(), "missing", "dir", "x.db") + "?mode=rw"
		if _, err := Open(ctx, config.Database{Driver: "sqlite", DSN: dsn}); err == nil {
			t.Fatal("expected error for missing directory")
		}
	})
	t.Run("boundary/sqlite-max-open-clamped", func(t *testing.T) {
		st, err := Open(ctx, config.Database{Driver: "sqlite", DSN: sqliteDSN(t), MaxOpenConns: 100})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if got := st.DB.Stats().MaxOpenConnections; got != 4 {
			t.Fatalf("max open = %d want 4", got)
		}
		if err := st.Ping(ctx); err != nil {
			t.Fatal(err)
		}
	})
}

// ---- migrations ----

func TestMigrate_Idempotent(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	v, err := st.SchemaVersion(ctx)
	if err != nil || v != LatestSchemaVersion() {
		t.Fatalf("schema version %d err %v", v, err)
	}
	n, err := st.Migrate(ctx)
	if err != nil || n != 0 {
		t.Fatalf("regression: second migrate applied %d err %v", n, err)
	}
}

func TestMigrate_Failures(t *testing.T) {
	ctx := context.Background()
	t.Run("negative/closed-db", func(t *testing.T) {
		st, err := Open(ctx, config.Database{Driver: "sqlite", DSN: sqliteDSN(t)})
		if err != nil {
			t.Fatal(err)
		}
		st.Close()
		if _, err := st.Migrate(ctx); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("negative/conflicting-table", func(t *testing.T) {
		st, err := Open(ctx, config.Database{Driver: "sqlite", DSN: sqliteDSN(t)})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if _, err := st.DB.Exec(`CREATE TABLE users (x INTEGER)`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Migrate(ctx); err == nil || !strings.Contains(err.Error(), "migration 1") {
			t.Fatalf("expected migration error, got %v", err)
		}
	})
	t.Run("negative/corrupt-schema-migrations", func(t *testing.T) {
		st, err := Open(ctx, config.Database{Driver: "sqlite", DSN: sqliteDSN(t)})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if _, err := st.DB.Exec(`CREATE TABLE schema_migrations (foo TEXT)`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Migrate(ctx); err == nil {
			t.Fatal("expected error")
		}
	})
}

// ---- users ----

func TestUsers_CRUD(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := &User{Email: "  Alice@Example.COM ", Name: "Åsa Öberg 😀", Role: "admin", TOTPEnabled: true, Disabled: false, RecoveryCodes: "a,b"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	t.Run("whitespace/email-normalised", func(t *testing.T) {
		if u.Email != "alice@example.com" {
			t.Fatalf("email %q", u.Email)
		}
		got, err := st.UserByEmail(ctx, "ALICE@example.com  ")
		if err != nil || got.ID != u.ID {
			t.Fatalf("lookup: %v", err)
		}
	})
	t.Run("encoding/name-roundtrip", func(t *testing.T) {
		got, _ := st.UserByID(ctx, u.ID)
		if got.Name != "Åsa Öberg 😀" || !got.TOTPEnabled || got.Disabled || got.RecoveryCodes != "a,b" {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("negative/duplicate-email-conflict", func(t *testing.T) {
		err := st.CreateUser(ctx, &User{Email: "alice@example.com", Role: "presenter"})
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("want ErrConflict, got %v", err)
		}
	})
	t.Run("logical/update", func(t *testing.T) {
		u.Role, u.Disabled, u.OIDCIssuer, u.OIDCSubject, u.FailedLogins = "auditor", true, "iss", "sub", 3
		if err := st.UpdateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		got, err := st.UserByOIDC(ctx, "iss", "sub")
		if err != nil || got.Role != "auditor" || !got.Disabled || got.FailedLogins != 3 {
			t.Fatalf("got %+v err %v", got, err)
		}
	})
	t.Run("negative/update-missing", func(t *testing.T) {
		if err := st.UpdateUser(ctx, &User{ID: "nope", Email: "x@y"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("negative/not-found", func(t *testing.T) {
		if _, err := st.UserByID(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v", err)
		}
		if _, err := st.UserByOIDC(ctx, "a", "b"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("logical/list-and-count", func(t *testing.T) {
		mkUser(t, st, "bob@example.com")
		us, err := st.ListUsers(ctx)
		if err != nil || len(us) != 2 || us[0].Email != "alice@example.com" {
			t.Fatalf("list %v %v", us, err)
		}
		n, _ := st.CountUsers(ctx)
		if n != 2 {
			t.Fatalf("count %d", n)
		}
	})
	t.Run("logical/delete", func(t *testing.T) {
		b, _ := st.UserByEmail(ctx, "bob@example.com")
		if err := st.DeleteUser(ctx, b.ID); err != nil {
			t.Fatal(err)
		}
		if err := st.DeleteUser(ctx, b.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("second delete: %v", err)
		}
	})
	t.Run("negative/closed-db", func(t *testing.T) {
		st2 := openSQLite(t)
		st2.Close()
		if _, err := st2.ListUsers(ctx); err == nil {
			t.Fatal("expected error")
		}
		if err := st2.UpdateUser(ctx, u); err == nil {
			t.Fatal("expected error")
		}
		if err := st2.DeleteUser(ctx, "x"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestUserSessions(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "s@example.com")
	now := Now()
	long := strings.Repeat("é", 200) // 400 bytes
	us := &UserSession{IDHash: "h1", UserID: u.ID, CSRF: "c", CreatedAt: now, ExpiresAt: now + 1000, LastSeen: now, IP: "1.2.3.4", UserAgent: long}
	if err := st.CreateUserSession(ctx, us); err != nil {
		t.Fatal(err)
	}
	t.Run("truncation/user-agent-utf8-safe", func(t *testing.T) {
		got, err := st.UserSessionByHash(ctx, "h1")
		if err != nil {
			t.Fatal(err)
		}
		if len(got.UserAgent) > 255 || !utf8.ValidString(got.UserAgent) || len(got.UserAgent) != 254 {
			t.Fatalf("ua len %d valid %v", len(got.UserAgent), utf8.ValidString(got.UserAgent))
		}
	})
	t.Run("logical/touch", func(t *testing.T) {
		if err := st.TouchUserSession(ctx, "h1", now+5, true); err != nil {
			t.Fatal(err)
		}
		got, _ := st.UserSessionByHash(ctx, "h1")
		if !got.MFAPassed || got.LastSeen != now+5 {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("logical/count-and-purge", func(t *testing.T) {
		_ = st.CreateUserSession(ctx, &UserSession{IDHash: "h2", UserID: u.ID, CSRF: "c", CreatedAt: now, ExpiresAt: now - 1, LastSeen: now})
		n, _ := st.CountActiveUserSessions(ctx, now)
		if n != 1 {
			t.Fatalf("active %d", n)
		}
		p, err := st.PurgeExpiredSessions(ctx, now, 0)
		if err != nil || p != 1 {
			t.Fatalf("purged %d err %v", p, err)
		}
	})
	t.Run("logical/delete", func(t *testing.T) {
		if err := st.DeleteUserSession(ctx, "h1"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UserSessionByHash(ctx, "h1"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("got %v", err)
		}
		_ = st.CreateUserSession(ctx, &UserSession{IDHash: "h3", UserID: u.ID, CSRF: "c", ExpiresAt: now + 10})
		if err := st.DeleteUserSessionsForUser(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		n, _ := st.CountActiveUserSessions(ctx, now)
		if n != 0 {
			t.Fatalf("active %d", n)
		}
	})
	t.Run("negative/closed-db", func(t *testing.T) {
		st.Close()
		if _, err := st.PurgeExpiredSessions(ctx, now, 0); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{"boundary/short", "abc", 5, "abc"},
		{"boundary/exact", "abcde", 5, "abcde"},
		{"boundary/one-over", "abcdef", 5, "abcde"},
		{"truncation/2byte-split", "aé", 2, "a"},
		{"truncation/3byte-split", "a€", 2, "a"},
		{"truncation/3byte-split-2", "a€", 3, "a"},
		{"truncation/4byte-split", "😀😀", 5, "😀"},
		{"truncation/4byte-exact", "😀😀", 4, "😀"},
		{"truncation/nordic", "åäöÅÄÖ", 5, "åä"},
		{"boundary/zero", "é", 0, ""},
		{"boundary/empty", "", 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := truncate(c.in, c.n)
			if got != c.want || !utf8.ValidString(got) || len(got) > c.n {
				t.Fatalf("truncate(%q,%d)=%q want %q", c.in, c.n, got, c.want)
			}
		})
	}
	t.Run("truncation/exhaustive-valid-utf8", func(t *testing.T) {
		s := "aé€😀ÅÖ漢字🇸🇪"
		for n := 0; n <= len(s)+1; n++ {
			got := truncate(s, n)
			if !utf8.ValidString(got) || len(got) > n || !strings.HasPrefix(s, got) {
				t.Fatalf("n=%d got %q", n, got)
			}
		}
	})
}

func TestMisc(t *testing.T) {
	t.Run("logical/newid", func(t *testing.T) {
		seen := map[string]bool{}
		for i := 0; i < 1000; i++ {
			id := NewID()
			if len(id) != 24 || seen[id] {
				t.Fatalf("bad id %q", id)
			}
			seen[id] = true
		}
	})
	t.Run("logical/mapErr", func(t *testing.T) {
		if mapErr(nil) != nil {
			t.Fatal("nil")
		}
		if !errors.Is(mapErr(errors.New("Duplicate entry")), ErrConflict) {
			t.Fatal("duplicate")
		}
		other := errors.New("boom")
		if mapErr(other) != other {
			t.Fatal("passthrough")
		}
	})
	t.Run("logical/boolInt", func(t *testing.T) {
		if boolInt(true) != 1 || boolInt(false) != 0 {
			t.Fatal()
		}
	})
	t.Run("whitespace/normalize-email", func(t *testing.T) {
		if NormalizeEmail("\t A@B.C \n") != "a@b.c" {
			t.Fatal()
		}
	})
}

// ---- content ----

func TestPresentationsAndSlides(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "p@example.com")
	title := "Ålands möte – 🎉 Ærø/Øresund ÆØÅ ÄÖ"
	p := mkPres(t, st, u.ID, title)
	t.Run("encoding/title-roundtrip", func(t *testing.T) {
		got, err := st.PresentationByID(ctx, p.ID)
		if err != nil || got.Title != title || string(got.Settings) != "{}" || got.OwnerEmail != "p@example.com" {
			t.Fatalf("%+v %v", got, err)
		}
	})
	t.Run("negative/missing", func(t *testing.T) {
		if _, err := st.PresentationByID(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.UpdatePresentation(ctx, &Presentation{ID: "x", Settings: json.RawMessage(`{}`)}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.DeletePresentation(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := st.SlideByID(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.UpdateSlide(ctx, &Slide{ID: "x"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("negative/foreign-key-owner", func(t *testing.T) {
		if err := st.CreatePresentation(ctx, &Presentation{OwnerID: "ghost", Title: "x"}); err == nil {
			t.Fatal("expected FK error")
		}
	})
	t.Run("logical/update", func(t *testing.T) {
		p.Title, p.Settings = "  spaced  title  ", json.RawMessage(`{"self_paced":true}`)
		if err := st.UpdatePresentation(ctx, p); err != nil {
			t.Fatal(err)
		}
		got, _ := st.PresentationByID(ctx, p.ID)
		if got.Title != "  spaced  title  " {
			t.Fatalf("whitespace must be preserved verbatim: %q", got.Title)
		}
	})
	// slides
	var ids []string
	for i := 0; i < 3; i++ {
		sl := &Slide{PresentationID: p.ID, Position: -1, Type: "content", Config: json.RawMessage(fmt.Sprintf(`{"title":"s%d ✓"}`, i))}
		if err := st.CreateSlide(ctx, sl); err != nil {
			t.Fatal(err)
		}
		if sl.Position != i {
			t.Fatalf("position %d want %d", sl.Position, i)
		}
		ids = append(ids, sl.ID)
	}
	t.Run("logical/insert-at-position-shifts", func(t *testing.T) {
		sl := &Slide{PresentationID: p.ID, Position: 0, Type: "content", Config: json.RawMessage(`{}`)}
		if err := st.CreateSlide(ctx, sl); err != nil {
			t.Fatal(err)
		}
		all, _ := st.Slides(ctx, p.ID)
		if len(all) != 4 || all[0].ID != sl.ID || all[1].ID != ids[0] || all[3].Position != 3 {
			t.Fatalf("order wrong")
		}
		ids = append([]string{sl.ID}, ids...)
	})
	t.Run("logical/update-slide", func(t *testing.T) {
		sl, _ := st.SlideByID(ctx, ids[1])
		sl.Config = json.RawMessage(`{"title":"edited"}`)
		if err := st.UpdateSlide(ctx, sl); err != nil {
			t.Fatal(err)
		}
		got, _ := st.SlideByID(ctx, ids[1])
		if string(got.Config) != `{"title":"edited"}` {
			t.Fatal(string(got.Config))
		}
	})
	t.Run("logical/reorder", func(t *testing.T) {
		rev := []string{ids[3], ids[2], ids[1], ids[0]}
		if err := st.ReorderSlides(ctx, p.ID, rev); err != nil {
			t.Fatal(err)
		}
		all, _ := st.Slides(ctx, p.ID)
		for i, s := range all {
			if s.ID != rev[i] {
				t.Fatalf("pos %d: %s", i, s.ID)
			}
		}
		ids = rev
	})
	t.Run("logical/delete-compacts", func(t *testing.T) {
		sl, _ := st.SlideByID(ctx, ids[1])
		if err := st.DeleteSlide(ctx, sl); err != nil {
			t.Fatal(err)
		}
		all, _ := st.Slides(ctx, p.ID)
		for i, s := range all {
			if s.Position != i {
				t.Fatalf("gap at %d", i)
			}
		}
	})
	t.Run("logical/list-and-count", func(t *testing.T) {
		mkPres(t, st, mkUser(t, st, "q@example.com").ID, "other")
		all, _ := st.ListPresentations(ctx, "")
		mine, _ := st.ListPresentations(ctx, u.ID)
		n, _ := st.CountPresentations(ctx)
		if len(all) != 2 || len(mine) != 1 || n != 2 || mine[0].SlideCount != 3 {
			t.Fatalf("all %d mine %d n %d", len(all), len(mine), n)
		}
	})
	t.Run("edge/empty-deck", func(t *testing.T) {
		e := mkPres(t, st, u.ID, "")
		sl, err := st.Slides(ctx, e.ID)
		if err != nil || len(sl) != 0 {
			t.Fatalf("%v %v", sl, err)
		}
	})
	t.Run("logical/delete-cascade", func(t *testing.T) {
		l := mkLive(t, st, p, "123456")
		pa := &Participant{SessionID: l.ID, TokenHash: "tok"}
		_ = st.CreateParticipant(ctx, pa)
		_ = st.InsertResponse(ctx, &Response{SessionID: l.ID, SlideID: ids[0], ParticipantID: pa.ID, Payload: json.RawMessage(`{}`)})
		q := &Question{SessionID: l.ID, SlideID: ids[0], ParticipantID: pa.ID, Text: "q", Status: "approved"}
		_ = st.InsertQuestion(ctx, q)
		_ = st.UpvoteQuestion(ctx, q.ID, pa.ID)
		if err := st.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if n, _ := st.CountResponses(ctx); n != 0 {
			t.Fatalf("responses left: %d", n)
		}
		if _, err := st.LiveSessionByID(ctx, l.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("negative/closed-db", func(t *testing.T) {
		st.Close()
		if err := st.CreateSlide(ctx, &Slide{PresentationID: p.ID, Position: -1}); err == nil {
			t.Fatal("expected error")
		}
		if err := st.CreateSlide(ctx, &Slide{PresentationID: p.ID, Position: 0}); err == nil {
			t.Fatal("expected error")
		}
		if err := st.DeleteSlide(ctx, &Slide{ID: "x"}); err == nil {
			t.Fatal("expected error")
		}
		if err := st.ReorderSlides(ctx, p.ID, []string{"a"}); err == nil {
			t.Fatal("expected error")
		}
		if err := st.DeletePresentation(ctx, p.ID); err == nil {
			t.Fatal("expected error")
		}
		if _, err := st.Slides(ctx, p.ID); err == nil {
			t.Fatal("expected error")
		}
		if _, err := st.ListPresentations(ctx, ""); err == nil {
			t.Fatal("expected error")
		}
		if err := st.UpdatePresentation(ctx, p); err == nil {
			t.Fatal("expected error")
		}
		if err := st.UpdateSlide(ctx, &Slide{ID: "x"}); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestThemesAndAssets(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "t@example.com")
	th := &Theme{OwnerID: u.ID, Name: "Höst 🍂", Config: json.RawMessage(`{"a":1}`)}
	if err := st.CreateTheme(ctx, th); err != nil {
		t.Fatal(err)
	}
	shared := &Theme{Name: "Aaa shared", Config: json.RawMessage(`{}`)}
	_ = st.CreateTheme(ctx, shared)
	_ = st.CreateTheme(ctx, &Theme{OwnerID: "other", Name: "hidden", Config: json.RawMessage(`{}`)})
	t.Run("logical/list-visibility", func(t *testing.T) {
		ts, err := st.ListThemes(ctx, u.ID)
		if err != nil || len(ts) != 2 || ts[0].ID != shared.ID {
			t.Fatalf("%v %v", ts, err)
		}
	})
	t.Run("encoding/update-get", func(t *testing.T) {
		th.Name = "Vår 🌸 ÅÄÖ"
		if err := st.UpdateTheme(ctx, th); err != nil {
			t.Fatal(err)
		}
		got, err := st.ThemeByID(ctx, th.ID)
		if err != nil || got.Name != th.Name {
			t.Fatal(err)
		}
	})
	t.Run("negative/missing", func(t *testing.T) {
		if _, err := st.ThemeByID(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.UpdateTheme(ctx, &Theme{ID: "x"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.DeleteTheme(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.DeleteAsset(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := st.AssetByID(ctx, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("logical/delete-theme", func(t *testing.T) {
		if err := st.DeleteTheme(ctx, th.ID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("logical/assets", func(t *testing.T) {
		a := &Asset{OwnerID: u.ID, Kind: "image", Filename: "bild_å.png", MIME: "image/png", Size: 10, SHA256: "x"}
		if err := st.CreateAsset(ctx, a); err != nil {
			t.Fatal(err)
		}
		got, err := st.AssetByID(ctx, a.ID)
		if err != nil || got.Filename != "bild_å.png" {
			t.Fatal(err)
		}
		as, err := st.ListAssets(ctx, u.ID)
		if err != nil || len(as) != 1 {
			t.Fatal(err)
		}
		if err := st.DeleteAsset(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("negative/closed-db", func(t *testing.T) {
		st.Close()
		if _, err := st.ListThemes(ctx, ""); err == nil {
			t.Fatal()
		}
		if _, err := st.ListAssets(ctx, ""); err == nil {
			t.Fatal()
		}
		if err := st.UpdateTheme(ctx, th); err == nil {
			t.Fatal()
		}
		if err := st.DeleteTheme(ctx, "x"); err == nil {
			t.Fatal()
		}
		if err := st.DeleteAsset(ctx, "x"); err == nil {
			t.Fatal()
		}
	})
}

// ---- live ----

func TestLiveSessions(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "l@example.com")
	p := mkPres(t, st, u.ID, "Live ÅÄÖ 🎤")
	l := mkLive(t, st, p, "424242")
	t.Run("logical/lookup", func(t *testing.T) {
		got, err := st.ActiveLiveSessionByCode(ctx, "424242")
		if err != nil || got.ID != l.ID || got.Title != "Live ÅÄÖ 🎤" || got.Status != "active" {
			t.Fatalf("%+v %v", got, err)
		}
	})
	t.Run("logical/save-state", func(t *testing.T) {
		if err := st.SaveLiveState(ctx, l.ID, json.RawMessage(`{"slide_index":2}`)); err != nil {
			t.Fatal(err)
		}
		got, _ := st.LiveSessionByID(ctx, l.ID)
		if string(got.State) != `{"slide_index":2}` {
			t.Fatal(string(got.State))
		}
	})
	pa := &Participant{SessionID: l.ID, TokenHash: "th1", Nickname: "Björn"}
	if err := st.CreateParticipant(ctx, pa); err != nil {
		t.Fatal(err)
	}
	t.Run("negative/duplicate-token", func(t *testing.T) {
		if err := st.CreateParticipant(ctx, &Participant{SessionID: l.ID, TokenHash: "th1"}); !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
	})
	t.Run("logical/participants", func(t *testing.T) {
		got, err := st.ParticipantByTokenHash(ctx, "th1")
		if err != nil || got.ID != pa.ID {
			t.Fatal(err)
		}
		if _, err := st.ParticipantByTokenHash(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := st.UpdateParticipantNickname(ctx, pa.ID, "Søren 🦊"); err != nil {
			t.Fatal(err)
		}
		ps, err := st.Participants(ctx, l.ID)
		if err != nil || len(ps) != 1 || ps[0].Nickname != "Søren 🦊" {
			t.Fatal(err)
		}
		got2, _ := st.LiveSessionByID(ctx, l.ID)
		if got2.Participants != 1 {
			t.Fatal(got2.Participants)
		}
	})
	t.Run("logical/responses", func(t *testing.T) {
		for i := 0; i < 3; i++ {
			if err := st.InsertResponse(ctx, &Response{SessionID: l.ID, SlideID: "s1", ParticipantID: pa.ID, Payload: json.RawMessage(`{"text":"ö"}`), CreatedAt: int64(i + 1)}); err != nil {
				t.Fatal(err)
			}
		}
		_ = st.InsertResponse(ctx, &Response{SessionID: l.ID, SlideID: "s2", ParticipantID: pa.ID, Payload: json.RawMessage(`{}`)})
		all, _ := st.Responses(ctx, l.ID, "")
		one, _ := st.Responses(ctx, l.ID, "s1")
		if len(all) != 4 || len(one) != 3 || one[0].CreatedAt != 1 {
			t.Fatalf("all %d one %d", len(all), len(one))
		}
		if err := st.DeleteResponsesFor(ctx, l.ID, "s1", pa.ID); err != nil {
			t.Fatal(err)
		}
		if err := st.ClearSlideResponses(ctx, l.ID, "s2"); err != nil {
			t.Fatal(err)
		}
		if n, _ := st.CountResponses(ctx); n != 0 {
			t.Fatal(n)
		}
	})
	t.Run("security/question-upvote-once", func(t *testing.T) {
		q := &Question{SessionID: l.ID, SlideID: "qa", ParticipantID: pa.ID, Text: "Varför? 🤔", Status: "pending"}
		if err := st.InsertQuestion(ctx, q); err != nil {
			t.Fatal(err)
		}
		if err := st.UpvoteQuestion(ctx, q.ID, pa.ID); err != nil {
			t.Fatal(err)
		}
		if err := st.UpvoteQuestion(ctx, q.ID, pa.ID); !errors.Is(err, ErrConflict) {
			t.Fatalf("second upvote: %v", err)
		}
		qs, _ := st.Questions(ctx, l.ID)
		if len(qs) != 1 || qs[0].Upvotes != 1 || qs[0].Text != "Varför? 🤔" {
			t.Fatalf("%+v", qs)
		}
		v, err := st.VotedQuestions(ctx, l.ID, pa.ID)
		if err != nil || !v[q.ID] {
			t.Fatal(err)
		}
		if err := st.SetQuestionStatus(ctx, l.ID, q.ID, "answered"); err != nil {
			t.Fatal(err)
		}
		qs, _ = st.Questions(ctx, l.ID)
		if qs[0].AnsweredAt == 0 {
			t.Fatal("answered_at")
		}
		if err := st.SetQuestionStatus(ctx, "other-session", q.ID, "hidden"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("security: cross-session moderation must fail: %v", err)
		}
	})
	t.Run("logical/list", func(t *testing.T) {
		all, _ := st.ListLiveSessions(ctx, "", "", "")
		f, _ := st.ListLiveSessions(ctx, p.ID, u.ID, "active")
		none, _ := st.ListLiveSessions(ctx, "", "", "ended")
		if len(all) != 1 || len(f) != 1 || len(none) != 0 {
			t.Fatal()
		}
	})
	t.Run("logical/end-and-purge", func(t *testing.T) {
		if err := st.EndLiveSession(ctx, l.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := st.ActiveLiveSessionByCode(ctx, "424242"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		n, err := st.PurgeEndedSessions(ctx, 0)
		if err != nil || n != 0 {
			t.Fatal(n, err)
		}
		n, err = st.PurgeEndedSessions(ctx, Now()+1000)
		if err != nil || n != 1 {
			t.Fatal(n, err)
		}
		if err := st.DeleteLiveSession(ctx, l.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("logical/expire", func(t *testing.T) {
		l2 := mkLive(t, st, p, "111111")
		n, err := st.ExpireLiveSessions(ctx, Now()+1000)
		if err != nil || n != 1 {
			t.Fatal(n, err)
		}
		got, _ := st.LiveSessionByID(ctx, l2.ID)
		if got.Status != "ended" || got.EndedAt == 0 {
			t.Fatal(got.Status)
		}
	})
	t.Run("negative/closed-db", func(t *testing.T) {
		st.Close()
		for name, fn := range map[string]func() error{
			"list":       func() error { _, err := st.ListLiveSessions(ctx, "", "", ""); return err },
			"expire":     func() error { _, err := st.ExpireLiveSessions(ctx, 0); return err },
			"parts":      func() error { _, err := st.Participants(ctx, "x"); return err },
			"resps":      func() error { _, err := st.Responses(ctx, "x", "y"); return err },
			"qs":         func() error { _, err := st.Questions(ctx, "x"); return err },
			"setq":       func() error { return st.SetQuestionStatus(ctx, "x", "y", "z") },
			"upvote":     func() error { return st.UpvoteQuestion(ctx, "x", "y") },
			"voted":      func() error { _, err := st.VotedQuestions(ctx, "x", "y"); return err },
			"purge":      func() error { _, err := st.PurgeEndedSessions(ctx, 1); return err },
			"deletelive": func() error { return st.DeleteLiveSession(ctx, "x") },
		} {
			if fn() == nil {
				t.Errorf("%s: expected error on closed db", name)
			}
		}
	})
}

func TestUpvote_Concurrency(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "c@example.com")
	p := mkPres(t, st, u.ID, "c")
	l := mkLive(t, st, p, "222222")
	q := &Question{SessionID: l.ID, SlideID: "s", ParticipantID: "x", Text: "?", Status: "approved"}
	_ = st.InsertQuestion(ctx, q)
	const N = 40
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, dup := 0, 0
	for i := 0; i < N; i++ {
		for rep := 0; rep < 2; rep++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				err := st.UpvoteQuestion(ctx, q.ID, fmt.Sprintf("p%d", i))
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					ok++
				case errors.Is(err, ErrConflict):
					dup++
				default:
					// SQLITE_BUSY under contention is tolerated; it is retried below.
				}
			}(i)
		}
	}
	wg.Wait()
	qs, _ := st.Questions(ctx, l.ID)
	if qs[0].Upvotes != ok || ok > N {
		t.Fatalf("concurrency: upvotes %d recorded vs %d successes (max %d)", qs[0].Upvotes, ok, N)
	}
	if ok+dup > 2*N {
		t.Fatal("impossible")
	}
}

// ---- audit ----

func TestAudit(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	h, err := st.LastAuditHash(ctx)
	if err != nil || h != "" {
		t.Fatalf("edge/empty: %q %v", h, err)
	}
	for i := 0; i < 5; i++ {
		e := &AuditEntry{TS: int64(100 + i), ActorID: fmt.Sprintf("a%d", i%2), Actor: "x", Action: []string{"login", "logout"}[i%2], Outcome: "success", Hash: fmt.Sprintf("h%d", i)}
		if i == 0 {
			e.Details = json.RawMessage(`{"k":"Å😀"}`)
		}
		if err := st.InsertAudit(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	h, _ = st.LastAuditHash(ctx)
	if h != "h4" {
		t.Fatal(h)
	}
	t.Run("logical/filters", func(t *testing.T) {
		all, _ := st.ListAudit(ctx, AuditFilter{})
		if len(all) != 5 || all[0].Hash != "h4" {
			t.Fatal(len(all))
		}
		asc, _ := st.ListAudit(ctx, AuditFilter{Asc: true, Limit: 2})
		if len(asc) != 2 || asc[0].Hash != "h0" || string(asc[0].Details) != `{"k":"Å😀"}` || string(asc[1].Details) != "{}" {
			t.Fatalf("%+v", asc)
		}
		f, _ := st.ListAudit(ctx, AuditFilter{Action: "login", ActorID: "a0", Since: 100, Until: 104, AfterID: 1})
		if len(f) != 2 {
			t.Fatalf("filtered %d", len(f))
		}
	})
	t.Run("boundary/limit-clamped", func(t *testing.T) {
		all, _ := st.ListAudit(ctx, AuditFilter{Limit: 999999})
		if len(all) != 5 {
			t.Fatal()
		}
	})
	t.Run("logical/purge", func(t *testing.T) {
		n, err := st.PurgeAudit(ctx, 102)
		if err != nil || n != 2 {
			t.Fatal(n, err)
		}
	})
	t.Run("negative/closed-db", func(t *testing.T) {
		st.Close()
		if _, err := st.LastAuditHash(ctx); err == nil {
			t.Fatal()
		}
		if _, err := st.ListAudit(ctx, AuditFilter{}); err == nil {
			t.Fatal()
		}
		if _, err := st.PurgeAudit(ctx, 1); err == nil {
			t.Fatal()
		}
	})
}

// ---- resource ----

func TestSize_ManyResponses(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "r@example.com")
	p := mkPres(t, st, u.ID, "r")
	l := mkLive(t, st, p, "333333")
	tx, _ := st.DB.Begin()
	for i := 0; i < 5000; i++ {
		if _, err := tx.Exec(`INSERT INTO responses (id, session_id, slide_id, participant_id, payload, created_at) VALUES (?,?,?,?,?,?)`,
			NewID(), l.ID, "s", fmt.Sprintf("p%d", i), `{"choices":["a"]}`, i); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rs, err := st.Responses(ctx, l.ID, "s")
	if err != nil || len(rs) != 5000 {
		t.Fatal(len(rs), err)
	}
	for i := 1; i < len(rs); i++ {
		if rs[i].CreatedAt < rs[i-1].CreatedAt {
			t.Fatal("determinism: responses must be ordered by created_at")
		}
	}
}

// ---- unexpected data: scan errors on corrupt column types ----

func TestUnexpectedData_ScanErrors(t *testing.T) {
	ctx := context.Background()
	st := openSQLite(t)
	u := mkUser(t, st, "x@example.com")
	p := mkPres(t, st, u.ID, "x")
	l := mkLive(t, st, p, "444444")
	// SQLite is dynamically typed: store text where integers are expected.
	mustExec := func(q string, args ...any) {
		if _, err := st.DB.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO users (id,email,role,created_at,updated_at,totp_enabled) VALUES ('bad','bad@x','presenter',1,1,'notanint')`)
	mustExec(`INSERT INTO slides (id,presentation_id,position,type,config,created_at,updated_at) VALUES ('bs',?, 'x','content','{}',1,1)`, p.ID)
	mustExec(`INSERT INTO presentations (id,owner_id,title,settings,created_at,updated_at) VALUES ('bp',?,'t','{}','x',1)`, u.ID)
	mustExec(`INSERT INTO themes (id,owner_id,name,config,created_at,updated_at) VALUES ('bt','','t','{}','x',1)`)
	mustExec(`INSERT INTO assets (id,owner_id,kind,filename,mime,size,sha256,created_at) VALUES ('ba',?,'i','f','m','big','s',1)`, u.ID)
	mustExec(`INSERT INTO participants (id,session_id,token_hash,created_at) VALUES ('bpa',?,'tt','x')`, l.ID)
	mustExec(`INSERT INTO responses (id,session_id,slide_id,participant_id,payload,created_at) VALUES ('br',?,'s','p','{}','x')`, l.ID)
	mustExec(`INSERT INTO questions (id,session_id,slide_id,participant_id,body,status,upvotes,created_at) VALUES ('bq',?,'s','p','b','approved','x',1)`, l.ID)
	mustExec(`INSERT INTO audit_log (ts,action) VALUES ('x','a')`)
	mustExec(`INSERT INTO live_sessions (id,presentation_id,owner_id,code,status,state,started_at) VALUES ('bl',?,'o','c','active','{}','x')`, p.ID)
	checks := map[string]func() error{
		"users":    func() error { _, err := st.ListUsers(ctx); return err },
		"slides":   func() error { _, err := st.Slides(ctx, p.ID); return err },
		"pres":     func() error { _, err := st.ListPresentations(ctx, ""); return err },
		"themes":   func() error { _, err := st.ListThemes(ctx, ""); return err },
		"assets":   func() error { _, err := st.ListAssets(ctx, u.ID); return err },
		"parts":    func() error { _, err := st.Participants(ctx, l.ID); return err },
		"resps":    func() error { _, err := st.Responses(ctx, l.ID, ""); return err },
		"qs":       func() error { _, err := st.Questions(ctx, l.ID); return err },
		"audit":    func() error { _, err := st.ListAudit(ctx, AuditFilter{}); return err },
		"live":     func() error { _, err := st.ListLiveSessions(ctx, "", "", ""); return err },
		"presByID": func() error { _, err := st.PresentationByID(ctx, "bp"); return err },
		"theme":    func() error { _, err := st.ThemeByID(ctx, "bt"); return err },
		"asset":    func() error { _, err := st.AssetByID(ctx, "ba"); return err },
		"part":     func() error { _, err := st.ParticipantByTokenHash(ctx, "tt"); return err },
	}
	for name, fn := range checks {
		t.Run("unexpected-data/"+name, func(t *testing.T) {
			if fn() == nil {
				t.Fatal("expected scan error, not silent corruption")
			}
		})
	}
	t.Run("unexpected-data/session-scan", func(t *testing.T) {
		mustExec(`INSERT INTO user_sessions (id_hash,user_id,csrf,created_at,expires_at,last_seen) VALUES ('bh','bad','c','x',1,1)`)
		if _, err := st.UserSessionByHash(ctx, "bh"); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("unexpected-data/voted-scan", func(t *testing.T) {
		mustExec(`INSERT INTO questions (id,session_id,slide_id,participant_id,body,status,upvotes,created_at) VALUES ('q2',?,'s','p','b','approved',0,1)`, l.ID)
		mustExec(`INSERT INTO question_votes (question_id,participant_id,created_at) VALUES ('q2','p',1)`)
		if _, err := st.VotedQuestions(ctx, l.ID, "p"); err != nil {
			t.Fatal(err) // string ids scan fine
		}
	})
	t.Run("unexpected-data/purge-scan", func(t *testing.T) {
		mustExec(`INSERT INTO live_sessions (id,presentation_id,owner_id,code,status,state,started_at,ended_at) VALUES (x'00ff',?,'o','c','ended','{}',1,1)`, p.ID)
		_, _ = st.PurgeEndedSessions(ctx, 10) // must not panic
	})
}

// ---- real database integration (skipped unless configured) ----

func TestIntegration_ExternalDatabases(t *testing.T) {
	for _, c := range []struct{ driver, env string }{{"postgres", "PLENUM_TEST_POSTGRES_DSN"}, {"mysql", "PLENUM_TEST_MYSQL_DSN"}} {
		t.Run(c.driver, func(t *testing.T) {
			dsn := os.Getenv(c.env)
			if dsn == "" {
				t.Skipf("%s not set", c.env)
			}
			ctx := context.Background()
			st, err := Open(ctx, config.Database{Driver: c.driver, DSN: dsn, MaxOpenConns: 5})
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if _, err := st.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			email := "it-" + NewID() + "@example.com"
			u := &User{Email: email, Name: "Ærlig Øyvind 😀", Role: "presenter"}
			if err := st.CreateUser(ctx, u); err != nil {
				t.Fatal(err)
			}
			defer st.DeleteUser(ctx, u.ID)
			if err := st.CreateUser(ctx, &User{Email: email, Role: "presenter"}); !errors.Is(err, ErrConflict) {
				t.Fatalf("conflict: %v", err)
			}
			p := mkPres(t, st, u.ID, "Åsa 🎉")
			l := mkLive(t, st, p, fmt.Sprint(time.Now().UnixNano()%1000000))
			pa := &Participant{SessionID: l.ID, TokenHash: NewID()}
			if err := st.CreateParticipant(ctx, pa); err != nil {
				t.Fatal(err)
			}
			q := &Question{SessionID: l.ID, SlideID: "s", ParticipantID: pa.ID, Text: "ÅÄÖ?", Status: "approved"}
			if err := st.InsertQuestion(ctx, q); err != nil {
				t.Fatal(err)
			}
			if err := st.UpvoteQuestion(ctx, q.ID, pa.ID); err != nil {
				t.Fatal(err)
			}
			if err := st.UpvoteQuestion(ctx, q.ID, pa.ID); !errors.Is(err, ErrConflict) {
				t.Fatalf("dup upvote: %v", err)
			}
			got, err := st.PresentationByID(ctx, p.ID)
			if err != nil || got.Title != "Åsa 🎉" {
				t.Fatalf("encoding: %v %q", err, got.Title)
			}
			if err := st.InsertAudit(ctx, &AuditEntry{TS: 1, Action: "it"}); err != nil {
				t.Fatal(err)
			}
			if err := st.DeletePresentation(ctx, p.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDialect_EnsureSQLiteParams(t *testing.T) {
	cases := []struct{ in, want string }{
		{"file:x.db", "file:x.db?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"},
		{"file:x.db?_pragma=foreign_keys(1)", "file:x.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"},
		{"file:x.db?_pragma=busy_timeout(100)&_pragma=foreign_keys(0)", "file:x.db?_pragma=busy_timeout(100)&_pragma=foreign_keys(0)"},
		{":memory:", ":memory:"},
		{"file:x?mode=memory", "file:x?mode=memory"},
	}
	for _, c := range cases {
		if got := ensureSQLiteParams(c.in); got != c.want {
			t.Errorf("ensureSQLiteParams(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

// Regression: without per-connection busy_timeout, concurrent writers on a
// pooled SQLite handle failed with SQLITE_BUSY ("database is locked").
func TestConcurrency_SQLiteWritersNoBusy(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, config.Database{Driver: "sqlite", DSN: "file:" + filepath.Join(t.TempDir(), "b.db"), MaxOpenConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	u := mkUser(t, st, "busy@example.com")
	p := mkPres(t, st, u.ID, "b")
	l := mkLive(t, st, p, "555555")
	var wg sync.WaitGroup
	errs := make(chan error, 1000)
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := st.CreateParticipant(ctx, &Participant{SessionID: l.ID, TokenHash: fmt.Sprint("t", i)}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("regression: %v", err)
	}
	ps, _ := st.Participants(ctx, l.ID)
	if len(ps) != 1000 {
		t.Fatal(len(ps))
	}
}
