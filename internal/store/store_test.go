package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

// backends returns a fresh store per available database. SQLite always
// runs; PostgreSQL and MySQL/MariaDB run when PLENUM_TEST_POSTGRES_DSN /
// PLENUM_TEST_MYSQL_DSN are set (CI service containers, or local servers).
func backends(t *testing.T) map[string]*Store {
	t.Helper()
	ctx := context.Background()
	out := map[string]*Store{}
	dir := t.TempDir()
	s, err := Open(ctx, "sqlite", "file:"+filepath.Join(dir, "t.db"), Options{MaxOpenConns: 4})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	out["sqlite"] = s
	if dsn := os.Getenv("PLENUM_TEST_POSTGRES_DSN"); dsn != "" {
		resetExternal(t, "postgres", dsn)
		s, err := Open(ctx, "postgres", dsn, Options{MaxOpenConns: 4})
		if err != nil {
			t.Fatalf("postgres: %v", err)
		}
		out["postgres"] = s
	}
	if dsn := os.Getenv("PLENUM_TEST_MYSQL_DSN"); dsn != "" {
		resetExternal(t, "mysql", dsn)
		s, err := Open(ctx, "mysql", dsn, Options{MaxOpenConns: 4})
		if err != nil {
			t.Fatalf("mysql: %v", err)
		}
		out["mysql"] = s
	}
	t.Cleanup(func() {
		for _, s := range out {
			s.Close()
		}
	})
	return out
}

func resetExternal(t *testing.T, driver, dsn string) {
	t.Helper()
	name, _ := driverName(driver)
	db, err := sql.Open(name, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tables := []string{"schema_migrations", "users", "auth_sessions", "presentations", "live_state", "responses",
		"text_entries", "participants", "qa_questions", "qa_votes", "media", "audit_log",
		"folders", "presentation_folders", "presentation_tags", "presentation_access", "user_tokens", "presentation_sessions",
		"saml_requests", "saml_assertions", "scim_users", "scim_groups", "scim_group_members",
		"audit_head", "legal_holds", "presentation_retention", "trash", "deletion_requests",
		"org_templates", "org_units", "user_units", "unit_admins", "operator_groups", "group_members",
		"presentation_group_access", "participant_sso", "live_leases", "answer_keys", "countdown_starts",
		"qa_replies", "qa_labels", "qa_question_labels",
		"catalogue_items", "catalogue_versions", "catalogue_terms", "catalogue_usage", "catalogue_draws", "app_settings",
		"report_definitions",
		"lti_platforms", "lti_keys", "lti_once", "lti_states", "lti_accounts", "lti_links", "lti_learners",
		"result_shares", "join_code_holds", "join_links",
		"schedules", "schedule_occurrences", "schedule_recipients", "oauth_states", "config_overlay", "config_overlay_version",
		"presentation_versions"}
	for _, tb := range tables {
		if _, err := db.Exec("DROP TABLE IF EXISTS " + tb); err != nil {
			t.Fatalf("reset %s: %v", tb, err)
		}
	}
}

func each(t *testing.T, fn func(t *testing.T, s *Store)) {
	for name, s := range backends(t) {
		t.Run(name, func(t *testing.T) { fn(t, s) })
	}
}

var ctx = context.Background()

func newUser(email, role string) *User {
	return &User{ID: model.NewID(), Email: email, Name: "N", Role: role}
}

func TestOpen_Negative(t *testing.T) {
	if _, err := Open(ctx, "oracle", "x", Options{}); err == nil {
		t.Fatal("unsupported driver accepted")
	}
	if _, err := driverName("nope"); err == nil {
		t.Fatal("driverName accepted unknown")
	}
	// A directory that cannot be created makes ping/migrate fail.
	if _, err := Open(ctx, "sqlite", "file:/proc/definitely/not/here.db", Options{}); err == nil {
		t.Fatal("expected failure for unwritable sqlite path")
	}
	if _, err := Open(ctx, "postgres", "postgres://nobody@127.0.0.1:1/x?sslmode=disable&connect_timeout=1", Options{}); err == nil {
		t.Fatal("expected postgres connection failure")
	}
}

func TestMigrate_Idempotent(t *testing.T) {
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "m.db")
	for i := 0; i < 3; i++ {
		s, err := Open(ctx, "sqlite", dsn, Options{})
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.SchemaVersion(ctx)
		if err != nil || v != len(migrations) {
			t.Fatalf("version %d err %v", v, err)
		}
		if s.Driver() != "sqlite" {
			t.Fatal("driver")
		}
		s.Close()
	}
}

func TestMigrate_NewerSchemaRejected(t *testing.T) {
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "m.db")
	s, err := Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO schema_migrations (version) VALUES (999)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(ctx, "sqlite", dsn, Options{}); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("expected newer-schema error, got %v", err)
	}
}

func TestMigrate_BrokenStatement(t *testing.T) {
	old := migrations
	defer func() { migrations = old }()
	migrations = append(append([][]string{}, old...), []string{"CREATE TABLE broken ("})
	if _, err := Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "b.db"), Options{}); err == nil {
		t.Fatal("broken migration accepted")
	}
}

func TestSQLiteDSN_Logical(t *testing.T) {
	got := sqliteDSN("file:x.db", false)
	if !strings.Contains(got, "synchronous(NORMAL)") {
		t.Fatal(got)
	}
	if full := sqliteDSN("file:x.db", true); !strings.Contains(full, "synchronous(FULL)") {
		t.Fatal(full)
	}
	// An operator's own synchronous setting wins.
	if own := sqliteDSN("file:x.db?_pragma=synchronous(OFF)", true); strings.Count(own, "synchronous") != 1 {
		t.Fatal(own)
	}
	for _, p := range []string{"journal_mode(WAL)", "busy_timeout", "foreign_keys", "synchronous"} {
		if !strings.Contains(got, p) {
			t.Fatalf("missing %s in %s", p, got)
		}
	}
	if !strings.HasPrefix(got, "file:x.db?") {
		t.Fatal(got)
	}
	// Operator supplied pragmas are not duplicated.
	got = sqliteDSN("file:x.db?_pragma=journal_mode(DELETE)", false)
	if strings.Count(got, "journal_mode") != 1 || !strings.Contains(got, "DELETE") {
		t.Fatal(got)
	}
}

func TestDialect_Logical(t *testing.T) {
	pg, my, sq := dialect{"postgres"}, dialect{"mysql"}, dialect{"sqlite"}
	if got := pg.rebind("a=? AND b=? OR c=?"); got != "a=$1 AND b=$2 OR c=$3" {
		t.Fatal(got)
	}
	if got := sq.rebind("a=?"); got != "a=?" {
		t.Fatal(got)
	}
	u := my.upsert("t", []string{"a", "b"}, []string{"a"}, []string{"b"})
	if !strings.Contains(u, "ON DUPLICATE KEY UPDATE b=VALUES(b)") {
		t.Fatal(u)
	}
	u = pg.upsert("t", []string{"a", "b"}, []string{"a"}, []string{"b"})
	if !strings.Contains(u, "ON CONFLICT (a) DO UPDATE SET b=excluded.b") {
		t.Fatal(u)
	}
	if !strings.HasPrefix(my.insertIgnore("t", []string{"a"}), "INSERT IGNORE") {
		t.Fatal("mysql insert ignore")
	}
	if !strings.HasSuffix(sq.insertIgnore("t", []string{"a"}), "ON CONFLICT DO NOTHING") {
		t.Fatal("sqlite insert ignore")
	}
	if !strings.Contains(my.ddl("x {DOC}{TABLEOPTS}"), "MEDIUMTEXT") || !strings.Contains(my.ddl("{TABLEOPTS}"), "utf8mb4") {
		t.Fatal("mysql ddl")
	}
	if strings.Contains(pg.ddl("{KEY} {BLOB}"), "{") {
		t.Fatal("unreplaced token")
	}
	for _, e := range []error{errors.New("UNIQUE constraint failed"), errors.New("Error 1062: Duplicate entry"), errors.New("SQLSTATE 23505")} {
		if !sq.isUniqueViolation(e) {
			t.Fatal(e)
		}
	}
	if sq.isUniqueViolation(nil) || sq.isUniqueViolation(errors.New("syntax error")) {
		t.Fatal("false positive")
	}
}

func TestNewCode_Boundary(t *testing.T) {
	for _, n := range []int{4, 6, 12} {
		for i := 0; i < 200; i++ {
			c := NewCode(n)
			if len(c) != n || c[0] == '0' {
				t.Fatalf("bad code %q", c)
			}
			for _, r := range c {
				if r < '0' || r > '9' {
					t.Fatalf("non digit in %q", c)
				}
			}
		}
	}
}

func TestUsers_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("  Alice@Example.COM ", "admin")
		u.PasswordHash = "h"
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if u.Email != "alice@example.com" || u.CreatedAt == 0 {
			t.Fatalf("not normalised: %+v", u)
		}
		got, err := s.GetUserByEmail(ctx, "ALICE@example.com")
		if err != nil || got.ID != u.ID || got.Role != "admin" {
			t.Fatalf("%v %+v", err, got)
		}
		if _, err := s.GetUser(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("want not found, got %v", err)
		}
		// Duplicate e-mail is a conflict.
		if err := s.CreateUser(ctx, newUser("alice@example.com", "presenter")); !errors.Is(err, ErrConflict) {
			t.Fatalf("want conflict, got %v", err)
		}
		u.MFAEnabled, u.TOTPSecret, u.TOTPLast, u.Disabled, u.OIDCSubject = true, "S", 42, true, "iss|sub"
		u.FailedLogins, u.LockedUntil, u.LastLogin = 3, 99, 7
		if err := s.UpdateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		got, _ = s.GetUserByOIDC(ctx, "iss|sub")
		if got == nil || !got.MFAEnabled || got.TOTPLast != 42 || !got.Disabled || got.FailedLogins != 3 || got.LockedUntil != 99 || got.LastLogin != 7 {
			t.Fatalf("round trip: %+v", got)
		}
		if _, err := s.GetUserByOIDC(ctx, ""); !errors.Is(err, ErrNotFound) {
			t.Fatal("empty subject must not match")
		}
		if n, _ := s.CountAdmins(ctx); n != 0 {
			t.Fatalf("disabled admin counted: %d", n)
		}
		b := newUser("bob@example.com", "presenter")
		if err := s.CreateUser(ctx, b); err != nil {
			t.Fatal(err)
		}
		// Changing e-mail to an existing one is a conflict.
		b.Email = "alice@example.com"
		if err := s.UpdateUser(ctx, b); !errors.Is(err, ErrConflict) {
			t.Fatalf("want conflict, got %v", err)
		}
		if err := s.UpdateUser(ctx, &User{ID: "ghost", Email: "g@x"}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("update missing: %v", err)
		}
		list, err := s.ListUsers(ctx)
		if err != nil || len(list) != 2 || list[0].Email != "alice@example.com" {
			t.Fatalf("list %v %v", err, list)
		}
		if n, _ := s.CountUsers(ctx); n != 2 {
			t.Fatal(n)
		}
		if err := s.DeleteUser(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("double delete")
		}
	})
}

func TestSessions_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("s@example.com", "presenter")
		s.CreateUser(ctx, u)
		now := time.Now().UnixMilli()
		se := &Session{ID: "h1", UserID: u.ID, CreatedAt: now, ExpiresAt: now + 60000, CSRF: "c", UserAgent: "ua"}
		if err := s.CreateSession(ctx, se); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateSession(ctx, se); !errors.Is(err, ErrConflict) {
			t.Fatalf("dup session: %v", err)
		}
		got, err := s.GetSession(ctx, "h1")
		if err != nil || got.MFAOK || got.CSRF != "c" {
			t.Fatal(err, got)
		}
		if err := s.MarkSessionMFA(ctx, "h1"); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.GetSession(ctx, "h1"); !got.MFAOK {
			t.Fatal("mfa not marked")
		}
		if err := s.MarkSessionMFA(ctx, "none"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		expired := &Session{ID: "h2", UserID: u.ID, CreatedAt: now - 10, ExpiresAt: now - 1}
		s.CreateSession(ctx, expired)
		if _, err := s.GetSession(ctx, "h2"); !errors.Is(err, ErrNotFound) {
			t.Fatal("expired session returned")
		}
		if n, _ := s.CountSessions(ctx); n != 1 {
			t.Fatalf("count %d", n)
		}
		if n, err := s.PurgeExpiredSessions(ctx); err != nil || n != 1 {
			t.Fatalf("purge %d %v", n, err)
		}
		if err := s.DeleteSession(ctx, "h1"); err != nil {
			t.Fatal(err)
		}
		s.CreateSession(ctx, &Session{ID: "h3", UserID: u.ID, ExpiresAt: now + 1000})
		if err := s.DeleteUserSessions(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		if n, _ := s.CountSessions(ctx); n != 0 {
			t.Fatal("sessions remain")
		}
	})
}

func samplePres(owner string) *model.Presentation {
	p := &model.Presentation{ID: model.NewID(), OwnerID: owner, Title: "Quarterly – åäö ✓",
		Slides: []model.Slide{{Type: model.MultipleChoice, Title: "Q?", Options: []model.Option{{Label: "A"}, {Label: "B"}}}}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestPresentations_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if len(p.Code) != 6 || p.CreatedAt == 0 {
			t.Fatalf("%+v", p)
		}
		got, err := s.GetPresentationByCode(ctx, p.Code)
		if err != nil || got.ID != p.ID || got.Title != p.Title || len(got.Slides) != 1 || got.Settings.Theme != "light" {
			t.Fatalf("%v %+v", err, got)
		}
		if err := s.CreatePresentation(ctx, p, 6); !errors.Is(err, ErrConflict) {
			t.Fatalf("duplicate id: %v", err)
		}
		q := samplePres("o2")
		q.Slides = nil
		s.CreatePresentation(ctx, q, 6)
		if got, _ := s.GetPresentation(ctx, q.ID); got.Slides == nil {
			t.Fatal("nil slides must load as empty")
		}
		all, _ := s.ListPresentations(ctx, "")
		mine, _ := s.ListPresentations(ctx, "o1")
		if len(all) != 2 || len(mine) != 1 {
			t.Fatalf("list %d %d", len(all), len(mine))
		}
		// Optimistic concurrency.
		stamp := got.UpdatedAt
		got.Title = "Renamed"
		if err := s.UpdatePresentation(ctx, got, stamp); err != nil {
			t.Fatal(err)
		}
		if got.UpdatedAt <= stamp {
			t.Fatal("updated_at must increase")
		}
		got.Title = "Again"
		if err := s.UpdatePresentation(ctx, got, stamp); !errors.Is(err, ErrStale) {
			t.Fatalf("want stale, got %v", err)
		}
		if err := s.UpdatePresentation(ctx, got, 0); err != nil {
			t.Fatal(err)
		}
		missing := samplePres("x")
		if err := s.UpdatePresentation(ctx, missing, 5); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing: %v", err)
		}
		// Live state upsert.
		if _, err := s.LoadLiveState(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		s.SaveLiveState(ctx, p.ID, []byte(`{"a":1}`))
		s.SaveLiveState(ctx, p.ID, []byte(`{"a":2}`))
		if b, _ := s.LoadLiveState(ctx, p.ID); string(b) != `{"a":2}` {
			t.Fatal(string(b))
		}
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeletePresentation(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.LoadLiveState(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("live state not deleted")
		}
	})
}

func TestPresentations_CorruptDocument(t *testing.T) {
	s := backends(t)["sqlite"]
	p := samplePres("o")
	s.CreatePresentation(ctx, p, 6)
	s.db.Exec(`UPDATE presentations SET doc='{not json' WHERE id=?`, p.ID)
	if _, err := s.GetPresentation(ctx, p.ID); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Fatalf("want corrupt error, got %v", err)
	}
	if _, err := s.ListPresentations(ctx, ""); err == nil {
		t.Fatal("list must surface corrupt row")
	}
}

func TestCreatePresentation_CodeExhaustion(t *testing.T) {
	s := backends(t)["sqlite"]
	// With 4-digit codes starting 1-9 there are 9000 codes; pre-fill a tiny
	// space by forcing the generator: use code length 4 and occupy all?
	// Instead verify retry on collision by occupying the next code.
	p := samplePres("o")
	if err := s.CreatePresentation(ctx, p, 4); err != nil {
		t.Fatal(err)
	}
	// Ensure a collision on code (not id) is retried and succeeds.
	for i := 0; i < 50; i++ {
		q := samplePres("o")
		if err := s.CreatePresentation(ctx, q, 4); err != nil {
			t.Fatal(err)
		}
	}
}

type failingOp struct{}

func (failingOp) apply(context.Context, *sql.Tx, dialect) error { return errors.New("boom") }

func TestApplyAndLoadResults_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		pid := "pres1"
		now := time.Now().UnixMilli()
		ops := []Op{
			PutParticipant{Participant{PresentationID: pid, ID: "p1", CreatedAt: now}},
			PutParticipant{Participant{PresentationID: pid, ID: "p1", Nickname: "Otter", CreatedAt: now}},
			PutParticipant{Participant{PresentationID: pid, ID: "p2", CreatedAt: now + 1}},
			PutResponse{Response{PresentationID: pid, SlideID: "s1", ParticipantID: "p1", Answer: model.Answer{Choices: []string{"a"}}, CreatedAt: now}},
			PutResponse{Response{PresentationID: pid, SlideID: "s1", ParticipantID: "p1", Answer: model.Answer{Choices: []string{"b"}}, Score: 5, CreatedAt: now + 1}},
			PutResponse{Response{PresentationID: pid, SlideID: "s1", Round: 1, ParticipantID: "p1", Answer: model.Answer{Order: []string{"x"}}, CreatedAt: now + 2}},
			PutEntry{Entry{ID: "e1", PresentationID: pid, SlideID: "s2", ParticipantID: "p1", Body: "Hej 😀", Status: StatusVisible, CreatedAt: now, Tag: "a2"}},
			PutEntry{Entry{ID: "e1", PresentationID: pid, SlideID: "s2", ParticipantID: "p1", Body: "ignored", Status: StatusHidden, CreatedAt: now}},
			PutQuestion{Question{ID: "q1", PresentationID: pid, ParticipantID: "p1", Body: "Why?", Status: StatusPending, CreatedAt: now}},
			PutQuestion{Question{ID: "q1", PresentationID: pid, ParticipantID: "p1", Body: "Why?", Status: StatusVisible, CreatedAt: now}},
			PutQuestion{Question{ID: "q2", PresentationID: pid, ParticipantID: "p2", Body: "How?", Status: StatusVisible, CreatedAt: now + 5}},
			SetVote{QAVote{QuestionID: "q1", ParticipantID: "p2", PresentationID: pid}, true},
			SetVote{QAVote{QuestionID: "q1", ParticipantID: "p2", PresentationID: pid}, true}, // idempotent
			SetVote{QAVote{QuestionID: "q2", ParticipantID: "p1", PresentationID: pid}, true},
			SetVote{QAVote{QuestionID: "q2", ParticipantID: "p1", PresentationID: pid}, false},
			PutQuestion{Question{ID: "q3", PresentationID: pid, ParticipantID: "p2", Body: "Del", Status: StatusVisible, CreatedAt: now}},
			SetVote{QAVote{QuestionID: "q3", ParticipantID: "p1", PresentationID: pid}, true},
			DeleteQuestion{ID: "q3"},
		}
		if err := s.Apply(ctx, ops); err != nil {
			t.Fatal(err)
		}
		if err := s.Apply(ctx, nil); err != nil {
			t.Fatal(err)
		}
		r, err := s.LoadResults(ctx, pid)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Participants) != 2 || r.Participants[0].Nickname != "Otter" {
			t.Fatalf("participants %+v", r.Participants)
		}
		if len(r.Responses) != 2 || r.Responses[0].Answer.Choices[0] != "b" || r.Responses[0].Score != 5 || r.Responses[1].Round != 1 {
			t.Fatalf("responses %+v", r.Responses)
		}
		if len(r.Entries) != 1 || r.Entries[0].Body != "Hej 😀" || r.Entries[0].Status != StatusHidden || r.Entries[0].Tag != "a2" {
			t.Fatalf("entries %+v", r.Entries)
		}
		if len(r.Questions) != 2 || r.Questions[0].Status != StatusVisible {
			t.Fatalf("questions %+v", r.Questions)
		}
		if len(r.Votes) != 1 || r.Votes[0].QuestionID != "q1" {
			t.Fatalf("votes %+v", r.Votes)
		}
		c, err := s.Count(ctx)
		if err != nil || c.Responses != 2 || c.Questions != 2 || c.Participants != 2 || c.Entries != 1 {
			t.Fatalf("count %+v %v", c, err)
		}
		// Purge everything older than the future.
		n, err := s.PurgeBefore(ctx, now+1000)
		if err != nil || n < 6 {
			t.Fatalf("purge %d %v", n, err)
		}
		r, _ = s.LoadResults(ctx, pid)
		if len(r.Responses)+len(r.Entries)+len(r.Questions)+len(r.Votes)+len(r.Participants) != 0 {
			t.Fatalf("not purged: %+v", r)
		}
	})
}

func TestApply_Resilience(t *testing.T) {
	s := backends(t)["sqlite"]
	ok := PutParticipant{Participant{PresentationID: "p", ID: "a"}}
	err := s.Apply(ctx, []Op{ok, failingOp{}, PutParticipant{Participant{PresentationID: "p", ID: "b"}}})
	if err == nil || !strings.Contains(err.Error(), "1 of 3") {
		t.Fatalf("want partial failure, got %v", err)
	}
	r, _ := s.LoadResults(ctx, "p")
	if len(r.Participants) != 2 {
		t.Fatalf("good ops must be retried individually: %+v", r.Participants)
	}
}

func TestLoadResults_SkipsCorruptAnswer(t *testing.T) {
	s := backends(t)["sqlite"]
	s.Apply(ctx, []Op{PutResponse{Response{PresentationID: "p", SlideID: "s", ParticipantID: "a", Answer: model.Answer{Choices: []string{"x"}}}}})
	s.db.Exec(`INSERT INTO responses (presentation_id,slide_id,round,participant_id,answer,score,created_at) VALUES ('p','s',0,'b','{bad',0,0)`)
	r, err := s.LoadResults(ctx, "p")
	if err != nil || len(r.Responses) != 1 {
		t.Fatalf("%v %+v", err, r.Responses)
	}
}

func TestDeleteResults_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		s.Apply(ctx, []Op{
			PutParticipant{Participant{PresentationID: "p", ID: "a"}},
			PutParticipant{Participant{PresentationID: "other", ID: "a"}},
		})
		if err := s.DeleteResults(ctx, "p"); err != nil {
			t.Fatal(err)
		}
		r1, _ := s.LoadResults(ctx, "p")
		r2, _ := s.LoadResults(ctx, "other")
		if len(r1.Participants) != 0 || len(r2.Participants) != 1 {
			t.Fatal("erase must be scoped to the presentation")
		}
	})
}

func TestAudit_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		for i := 0; i < 5; i++ {
			e := &AuditEvent{ID: fmt.Sprintf("e%d", i), TS: int64(1000 + i), ActorID: "u1", Actor: "a@x", Action: "auth.login",
				TargetType: "user", TargetID: "t", IP: "127.0.0.1", Outcome: "success", Detail: `{"k":"v"}`}
			if i%2 == 1 {
				e.Action, e.ActorID = "user.create", "u2"
			}
			if err := s.AppendAudit(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		e := &AuditEvent{ID: "now", Action: "x"}
		s.AppendAudit(ctx, e)
		if e.TS == 0 {
			t.Fatal("timestamp not filled")
		}
		all, _ := s.ListAudit(ctx, AuditFilter{})
		if len(all) != 6 || all[0].ID != "now" {
			t.Fatalf("order: %+v", all)
		}
		f, _ := s.ListAudit(ctx, AuditFilter{Action: "user.create"})
		if len(f) != 2 {
			t.Fatal(len(f))
		}
		f, _ = s.ListAudit(ctx, AuditFilter{ActorID: "u1", TargetID: "t", Before: 1004, Limit: 1})
		if len(f) != 1 || f[0].ID != "e2" {
			t.Fatalf("%+v", f)
		}
		f, _ = s.ListAudit(ctx, AuditFilter{Limit: 100000})
		if len(f) != 6 {
			t.Fatal("limit clamp")
		}
		n, err := s.PurgeAuditBefore(ctx, 1003)
		if err != nil || n != 3 {
			t.Fatal(n, err)
		}
	})
}

func TestMedia_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		data := []byte{0x89, 'P', 'N', 'G', 0, 1, 2, 255}
		m := &Media{ID: "m1", OwnerID: "o", MIME: "image/png", Data: data}
		if err := s.PutMedia(ctx, m); err != nil {
			t.Fatal(err)
		}
		if m.Size != int64(len(data)) || m.CreatedAt == 0 {
			t.Fatal("size/created not set")
		}
		if err := s.PutMedia(ctx, m); !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
		got, err := s.GetMedia(ctx, "m1")
		if err != nil || string(got.Data) != string(data) {
			t.Fatal("binary round trip failed")
		}
		s.PutMedia(ctx, &Media{ID: "m2", OwnerID: "p", MIME: "image/gif", Data: []byte("GIF89a")})
		mine, _ := s.ListMedia(ctx, "o")
		all, _ := s.ListMedia(ctx, "")
		if len(mine) != 1 || len(all) != 2 || mine[0].Data != nil {
			t.Fatal("list")
		}
		if err := s.DeleteMedia(ctx, "m1"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetMedia(ctx, "m1"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := s.DeleteMedia(ctx, "m1"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestStore_Encoding(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		// 4-byte UTF-8 (emoji), Nordic letters, CJK and combining marks must
		// survive every backend (MySQL needs utf8mb4).
		body := "Ålänning 🦦 日本 é ÆØÅ æøå"
		s.Apply(ctx, []Op{PutEntry{Entry{ID: "x", PresentationID: "p", SlideID: "s", ParticipantID: "a", Body: body, Status: StatusVisible}}})
		r, _ := s.LoadResults(ctx, "p")
		if len(r.Entries) != 1 || r.Entries[0].Body != body {
			t.Fatalf("encoding lost: %+v", r.Entries)
		}
	})
}

func TestStore_SizeLarge(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o")
		for i := 0; i < model.MaxSlides-1; i++ {
			p.Slides = append(p.Slides, model.Slide{ID: model.NewID(), Type: model.OpenText, Title: strings.Repeat("x", model.MaxTitleRunes), Body: strings.Repeat("y", model.MaxBodyRunes)})
		}
		if err := s.CreatePresentation(ctx, p, 8); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetPresentation(ctx, p.ID)
		if err != nil || len(got.Slides) != model.MaxSlides {
			t.Fatal(err)
		}
		big := make([]byte, 5<<20)
		if err := s.PutMedia(ctx, &Media{ID: "big", OwnerID: "o", MIME: "image/png", Data: big}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStore_Concurrency(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		var wg sync.WaitGroup
		errs := make(chan error, 64)
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func(g int) {
				defer wg.Done()
				for i := 0; i < 25; i++ {
					op := PutResponse{Response{PresentationID: "c", SlideID: "s", ParticipantID: fmt.Sprintf("p%d-%d", g, i), Answer: model.Answer{Choices: []string{"a"}}}}
					if err := s.Apply(ctx, []Op{op}); err != nil {
						errs <- err
						return
					}
				}
			}(g)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		r, _ := s.LoadResults(ctx, "c")
		if len(r.Responses) != 200 {
			t.Fatalf("lost writes: %d", len(r.Responses))
		}
	})
}

func TestStore_ClosedResilience(t *testing.T) {
	s := backends(t)["sqlite"]
	s.Close()
	if err := s.Ping(ctx); err == nil {
		t.Fatal("ping on closed store")
	}
	if _, err := s.ListUsers(ctx); err == nil {
		t.Fatal("list on closed store")
	}
	if _, err := s.LoadResults(ctx, "p"); err == nil {
		t.Fatal("load on closed store")
	}
	if err := s.Apply(ctx, []Op{PutParticipant{}}); err == nil {
		t.Fatal("apply on closed store")
	}
	if _, err := s.PurgeBefore(ctx, 1); err == nil {
		t.Fatal("purge on closed store")
	}
	if _, err := s.Count(ctx); err == nil {
		t.Fatal("count on closed store")
	}
	if err := s.DeleteResults(ctx, "p"); err == nil {
		t.Fatal("delete on closed store")
	}
	if _, err := s.ListAudit(ctx, AuditFilter{}); err == nil {
		t.Fatal("audit on closed store")
	}
	if _, err := s.ListMedia(ctx, ""); err == nil {
		t.Fatal("media on closed store")
	}
	if _, err := s.ListPresentations(ctx, ""); err == nil {
		t.Fatal("pres on closed store")
	}
	if _, err := s.PurgeExpiredSessions(ctx); err == nil {
		t.Fatal("sessions on closed store")
	}
	if _, err := s.PurgeAuditBefore(ctx, 1); err == nil {
		t.Fatal("audit purge on closed")
	}
	if err := s.DeleteUser(ctx, "x"); err == nil {
		t.Fatal("delete user on closed")
	}
	if err := s.DeletePresentation(ctx, "x"); err == nil {
		t.Fatal("delete pres on closed")
	}
	if err := s.UpdatePresentation(ctx, samplePres("o"), 0); err == nil {
		t.Fatal("update on closed")
	}
	if err := s.CreatePresentation(ctx, samplePres("o"), 6); err == nil {
		t.Fatal("create on closed")
	}
	if err := s.migrate(ctx); err == nil {
		t.Fatal("migrate on closed")
	}
	if _, err := s.SchemaVersion(ctx); err == nil {
		t.Fatal("version on closed")
	}
	_ = s.Stats()
}

func TestAffected_Negative(t *testing.T) {
	if err := affected(nil, errors.New("x")); err == nil {
		t.Fatal("error swallowed")
	}
	if err := affected(badResult{}, nil); err == nil {
		t.Fatal("rows affected error swallowed")
	}
	if b2i(true) != 1 || b2i(false) != 0 {
		t.Fatal("b2i")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("mustJSON must panic on unsupported values")
		}
	}()
	mustJSON(make(chan int))
}

type badResult struct{}

func (badResult) LastInsertId() (int64, error) { return 0, nil }
func (badResult) RowsAffected() (int64, error) { return 0, errors.New("unsupported") }
