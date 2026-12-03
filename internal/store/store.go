// Package store persists Plenum data in SQLite, PostgreSQL or MySQL/MariaDB.
//
// All timestamps are stored as Unix milliseconds and all documents as JSON
// text so the schema stays portable across the three databases.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	// SQL drivers.
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned on unique constraint violations.
var ErrConflict = errors.New("conflict")

// Options tune the connection pool.
type Options struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	// SyncFull makes SQLite sync its write-ahead log on every commit
	// (synchronous=FULL), so a committed transaction also survives a power
	// loss, not only a crash of the process. Durable answer receipts need
	// it. PostgreSQL and MySQL are durable at commit by default.
	SyncFull bool
}

// Store is a handle to the database. It is safe for concurrent use.
type Store struct {
	db *sql.DB
	d  dialect
	// now is replaceable in tests.
	now func() time.Time
	// auditMu serialises audit chain writers (see appendChained).
	auditMu sync.Mutex
}

func driverName(driver string) (string, error) {
	switch driver {
	case "sqlite":
		return "sqlite", nil
	case "postgres":
		return "pgx", nil
	case "mysql":
		return "mysql", nil
	}
	return "", fmt.Errorf("store: unsupported driver %q", driver)
}

// sqliteDSN adds pragmas for safe concurrent use if the operator did not
// specify them.
func sqliteDSN(dsn string, syncFull bool) string {
	add := func(p string) {
		if !strings.Contains(dsn, p[:strings.Index(p, "(")]) {
			if strings.Contains(dsn, "?") {
				dsn += "&" + p
			} else {
				dsn += "?" + p
			}
		}
	}
	add("_pragma=journal_mode(WAL)")
	add("_pragma=busy_timeout(10000)")
	add("_pragma=foreign_keys(1)")
	if syncFull {
		add("_pragma=synchronous(FULL)")
	} else {
		add("_pragma=synchronous(NORMAL)")
	}
	return dsn
}

// Open connects to the database and applies migrations.
func Open(ctx context.Context, driver, dsn string, opts Options) (*Store, error) {
	name, err := driverName(driver)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		dsn = sqliteDSN(dsn, opts.SyncFull)
	}
	db, err := sql.Open(name, dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	if opts.MaxOpenConns > 0 {
		db.SetMaxOpenConns(opts.MaxOpenConns)
	}
	db.SetMaxIdleConns(opts.MaxIdleConns)
	if opts.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(opts.ConnMaxLifetime)
	}
	s := &Store{db: db, d: dialect{name: driver}, now: time.Now}
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	// The chain columns come with complianceMigration; a store opened at
	// an older schema (only done by upgrade tests) has nothing to chain.
	if !registered(complianceMigration) {
		return s, nil
	}
	if err := s.initAuditChain(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: audit chain: %w", err)
	}
	if registered(catalogueMigration) {
		if err := s.reindexCatalogue(ctx); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: catalogue index: %w", err)
		}
	}
	return s, nil
}

// Close releases the connection pool.
func (s *Store) Close() error { return s.db.Close() }

// Driver returns the configured driver name.
func (s *Store) Driver() string { return s.d.name }

// Ping checks database connectivity.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Stats exposes pool statistics.
func (s *Store) Stats() sql.DBStats { return s.db.Stats() }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, s.d.ddl(`CREATE TABLE IF NOT EXISTS schema_migrations (version {INT} NOT NULL){TABLEOPTS}`)); err != nil {
		return fmt.Errorf("store: migrations table: %w", err)
	}
	var current int
	row := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`)
	if err := row.Scan(&current); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if current > len(migrations) {
		return fmt.Errorf("store: database schema version %d is newer than this binary (%d)", current, len(migrations))
	}
	for v := current; v < len(migrations); v++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		for _, stmt := range migrations[v] {
			if _, err := tx.ExecContext(ctx, s.d.ddl(stmt)); err != nil {
				tx.Rollback()
				return fmt.Errorf("store: migration %d: %w", v+1, err)
			}
		}
		if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO schema_migrations (version) VALUES (?)`), v+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// SchemaVersion returns the applied schema version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&v)
	return v, err
}

func (s *Store) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return s.db.ExecContext(ctx, s.d.rebind(q), args...)
}

func (s *Store) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, s.d.rebind(q), args...)
}

func (s *Store) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return s.db.QueryRowContext(ctx, s.d.rebind(q), args...)
}

func (s *Store) ms() int64 { return s.now().UnixMilli() }

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Store) conflict(err error) error {
	if s.d.isUniqueViolation(err) {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	return err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only called with JSON-safe types
	}
	return string(b)
}

// registered reports whether m is in the migrations list (by identity).
func registered(m []string) bool {
	for _, x := range migrations {
		if len(x) > 0 && len(m) > 0 && &x[0] == &m[0] {
			return true
		}
	}
	return false
}
