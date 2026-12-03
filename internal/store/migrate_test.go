package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMigrate_NewerSchemaIsTypedAndActionable(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "n.db")
	s, err := Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, len(migrations)+1); err != nil {
		t.Fatal(err)
	}
	s.Close()
	_, err = Open(ctx, "sqlite", dsn, Options{})
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("want ErrSchemaTooNew, got %v", err)
	}
	for _, want := range []string{"version " + strconv.Itoa(len(migrations)+1), "up to " + strconv.Itoa(len(migrations)), "UPGRADING.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
	// A database at exactly this binary's version opens (no off-by-one).
	again := "file:" + filepath.Join(t.TempDir(), "ok.db")
	for i := 0; i < 2; i++ {
		s2, err := Open(ctx, "sqlite", again, Options{})
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		s2.Close()
	}
}

func TestLockMigrations_SQLiteNoop(t *testing.T) {
	s, err := Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "l.db"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, unlock, err := s.lockMigrations(ctx)
	if err != nil || db == nil {
		t.Fatal(err)
	}
	unlock()
}

// Nodes of a cluster that start together during a rolling upgrade migrate
// a fresh (or older) shared database concurrently: the migration lock lets
// exactly one apply each version and the others see it as done.
func TestMigrate_ConcurrentNodes(t *testing.T) {
	type target struct{ driver, dsn string }
	var targets []target
	if dsn := os.Getenv("PLENUM_TEST_POSTGRES_DSN"); dsn != "" {
		// An isolated schema, so this test never disturbs the shared tables
		// that other tests use.
		name, _ := driverName("postgres")
		db, err := sql.Open(name, dsn)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{`DROP SCHEMA IF EXISTS plenum_migrate_lock CASCADE`, `CREATE SCHEMA plenum_migrate_lock`} {
			if _, err := db.Exec(q); err != nil {
				db.Close()
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			db.Exec(`DROP SCHEMA IF EXISTS plenum_migrate_lock CASCADE`)
			db.Close()
		})
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		targets = append(targets, target{"postgres", dsn + sep + "search_path=plenum_migrate_lock"})
	}
	if dsn := os.Getenv("PLENUM_TEST_MYSQL_DSN"); dsn != "" {
		resetExternal(t, "mysql", dsn)
		targets = append(targets, target{"mysql", dsn})
	}
	if len(targets) == 0 {
		t.Skip("needs PLENUM_TEST_POSTGRES_DSN or PLENUM_TEST_MYSQL_DSN")
	}
	for _, tg := range targets {
		t.Run(tg.driver, func(t *testing.T) {
			const nodes = 4
			type result struct {
				s   *Store
				err error
			}
			res := make(chan result, nodes)
			for i := 0; i < nodes; i++ {
				go func() {
					s, err := Open(ctx, tg.driver, tg.dsn, Options{MaxOpenConns: 4})
					res <- result{s, err}
				}()
			}
			for i := 0; i < nodes; i++ {
				r := <-res
				if r.err != nil {
					t.Errorf("node %d: %v", i, r.err)
					continue
				}
				defer r.s.Close()
			}
			s, err := Open(ctx, tg.driver, tg.dsn, Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			var rows, max int
			if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&rows, &max); err != nil {
				t.Fatal(err)
			}
			if rows != len(migrations) || max != len(migrations) {
				t.Fatalf("schema_migrations has %d rows, max %d; want %d each", rows, max, len(migrations))
			}
			// The lock is released: it can be taken again at once.
			_, unlock, err := s.lockMigrations(ctx)
			if err != nil {
				t.Fatal(err)
			}
			unlock()
		})
	}
}
