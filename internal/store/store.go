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
	// Clock replaces the wall clock of stored timestamps (tests that move
	// time; nil: time.Now).
	Clock func() time.Time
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
	if opts.Clock != nil {
		s.now = opts.Clock
	}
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

// closeWait bounds how long Close waits for connections that were in use
// when it was called.
var closeWait = 5 * time.Second

// Close releases the connection pool. sql.DB.Close closes idle connections
// at once but a connection still in use is only closed when its query or
// transaction finishes, after Close has returned. Close therefore waits
// (up to closeWait) until every connection is really closed: for SQLite
// the last close checkpoints the WAL and removes the -wal and -shm files,
// and the caller may delete or copy the database file next.
func (s *Store) Close() error {
	err := s.db.Close()
	deadline := time.Now().Add(closeWait)
	for s.db.Stats().OpenConnections > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	return err
}

// Driver returns the configured driver name.
func (s *Store) Driver() string { return s.d.name }

// Ping checks database connectivity.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Stats exposes pool statistics.
func (s *Store) Stats() sql.DBStats { return s.db.Stats() }

// ErrSchemaTooNew is returned by Open when the database was migrated by a
// newer Plenum release than this binary. Schema changes are forward-only:
// an older binary does not know what the newer migrations changed (for
// example the audit hash chain columns, which an older binary would leave
// empty and so break the chain), so it refuses to run rather than write
// rows the newer schema does not expect. Restore the pre-upgrade backup or
// run the newer binary (see docs/UPGRADING.md).
var ErrSchemaTooNew = errors.New("store: database schema is newer than this binary")

// migrateLockKey identifies the cross-node migration lock (PostgreSQL
// advisory lock key; MySQL lock name). Any constant works as long as every
// Plenum release uses the same one.
const (
	migrateLockKey  int64 = 0x706c656e756d // "plenum"
	migrateLockName       = "plenum_schema_migrate"
)

func (s *Store) migrate(ctx context.Context) error {
	// Several nodes of a cluster may start at once during a rolling
	// upgrade. Serialise them on the shared database so exactly one applies
	// each migration and the others then see it as done.
	// The migrations run on the locked connection itself, so a pool
	// limited to one connection cannot deadlock.
	db, unlock, err := s.lockMigrations(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := db.ExecContext(ctx, s.d.ddl(`CREATE TABLE IF NOT EXISTS schema_migrations (version {INT} NOT NULL){TABLEOPTS}`)); err != nil {
		return fmt.Errorf("store: migrations table: %w", err)
	}
	var current int
	row := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`)
	if err := row.Scan(&current); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if current > len(migrations) {
		return fmt.Errorf("%w: the database is at schema version %d but this binary only knows versions up to %d; "+
			"run the newer Plenum release or restore the backup taken before the upgrade (docs/UPGRADING.md)",
			ErrSchemaTooNew, current, len(migrations))
	}
	for v := current; v < len(migrations); v++ {
		tx, err := db.BeginTx(ctx, nil)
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

// migrator is the part of *sql.DB and *sql.Conn that migrate uses.
type migrator interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// lockMigrations takes a database-wide lock for the duration of migrate on
// PostgreSQL (session advisory lock) and MySQL/MariaDB (GET_LOCK). SQLite
// needs none: a SQLite file is never shared by several nodes, and its own
// write lock serialises local processes.
func (s *Store) lockMigrations(ctx context.Context) (migrator, func(), error) {
	var lockQ, unlockQ string
	var arg any
	switch s.d.name {
	case "postgres":
		lockQ, unlockQ, arg = `SELECT pg_advisory_lock($1)`, `SELECT CASE WHEN pg_advisory_unlock($1) THEN 1 ELSE 0 END`, migrateLockKey
	case "mysql":
		lockQ, unlockQ, arg = `SELECT GET_LOCK(?, 300)`, `SELECT RELEASE_LOCK(?)`, migrateLockName
	default:
		return s.db, func() {}, nil
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("store: migration lock: %w", err)
	}
	var got sql.NullInt64
	if s.d.name == "postgres" {
		_, err = conn.ExecContext(ctx, lockQ, arg)
		got = sql.NullInt64{Int64: 1, Valid: true}
	} else {
		err = conn.QueryRowContext(ctx, lockQ, arg).Scan(&got)
	}
	if err == nil && (!got.Valid || got.Int64 != 1) {
		err = errors.New("timed out waiting for another node to finish migrating")
	}
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("store: migration lock: %w", err)
	}
	return conn, func() {
		// Closing the connection releases a session lock as well; unlock
		// explicitly so a pooled connection does not keep it.
		var released sql.NullInt64
		_ = conn.QueryRowContext(context.Background(), unlockQ, arg).Scan(&released)
		conn.Close()
	}, nil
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
