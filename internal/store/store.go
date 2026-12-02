// Package store implements persistence for SQLite, PostgreSQL and MariaDB/MySQL.
//
// All SQL is written with '?' placeholders and portable types; the dialect
// layer rewrites placeholders and DDL type tokens per driver. All queries are
// parameterised — string concatenation of user input into SQL is forbidden.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/config"

	_ "github.com/go-sql-driver/mysql" // MariaDB / MySQL
	_ "github.com/jackc/pgx/v5/stdlib" // PostgreSQL
	_ "modernc.org/sqlite"             // SQLite (pure Go, no cgo)
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned on uniqueness violations.
var ErrConflict = errors.New("conflict")

// Store wraps a *sql.DB with dialect awareness.
type Store struct {
	DB      *sql.DB
	Dialect string
}

// Open connects to the configured database and verifies connectivity.
func Open(ctx context.Context, c config.Database) (*Store, error) {
	driver := c.Driver
	dsn := c.DSN
	switch driver {
	case "postgres":
		driver = "pgx"
	case "mysql":
		dsn = ensureMySQLParams(dsn)
	case "sqlite":
		dsn = ensureSQLiteParams(dsn)
	default:
		return nil, fmt.Errorf("unsupported driver %q", c.Driver)
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	maxOpen := c.MaxOpenConns
	if c.Driver == "sqlite" {
		// SQLite allows one writer; WAL lets readers proceed concurrently.
		if maxOpen <= 0 || maxOpen > 4 {
			maxOpen = 4
		}
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(c.MaxIdleConns)
	db.SetConnMaxLifetime(c.ConnMaxLifetime)
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	s := &Store{DB: db, Dialect: c.Driver}
	if c.Driver == "sqlite" {
		for _, p := range []string{"PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL"} {
			if _, err := db.ExecContext(ctx, p); err != nil {
				return nil, fmt.Errorf("sqlite pragma: %w", err)
			}
		}
	}
	return s, nil
}

// ensureMySQLParams enables utf8mb4 and disables multi-statements (timestamps are BIGINT unix ms, so parseTime is not needed).
func ensureMySQLParams(dsn string) string {
	add := func(k, v string) {
		if strings.Contains(dsn, k+"=") {
			return
		}
		if strings.Contains(dsn, "?") {
			dsn += "&" + k + "=" + v
		} else {
			dsn += "?" + k + "=" + v
		}
	}
	add("charset", "utf8mb4")
	add("multiStatements", "false")
	return dsn
}

// ensureSQLiteParams adds per-connection pragmas to a SQLite DSN. A PRAGMA
// executed with db.Exec only reaches one pooled connection, so without this
// the other connections have busy_timeout=0 and fail with SQLITE_BUSY under
// concurrent writes (lost participants/votes during a join storm).
func ensureSQLiteParams(dsn string) string {
	if strings.Contains(dsn, ":memory:") || strings.Contains(dsn, "mode=memory") {
		return dsn
	}
	add := func(name, val string) {
		if strings.Contains(dsn, "_pragma="+name) {
			return
		}
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "_pragma=" + name + "(" + val + ")"
	}
	add("busy_timeout", "5000")
	add("foreign_keys", "1")
	return dsn
}

// Close closes the database pool.
func (s *Store) Close() error { return s.DB.Close() }

// Ping checks database health.
func (s *Store) Ping(ctx context.Context) error { return s.DB.PingContext(ctx) }

// q rewrites '?' placeholders into the dialect's form.
func (s *Store) q(query string) string {
	if s.Dialect != "postgres" {
		return query
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	res, err := s.DB.ExecContext(ctx, s.q(query), args...)
	return res, mapErr(err)
}

func (s *Store) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return s.DB.QueryRowContext(ctx, s.q(query), args...)
}

func (s *Store) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.DB.QueryContext(ctx, s.q(query), args...)
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	m := strings.ToLower(err.Error())
	if strings.Contains(m, "unique") || strings.Contains(m, "duplicate") {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	return err
}

// NewID returns a random 24-hex-character identifier.
func NewID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// Now returns the current time in unix milliseconds.
func Now() int64 { return time.Now().UnixMilli() }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Rebind converts a '?'-placeholder query into the dialect's syntax
// (exported for packages that run their own transactions).
func (s *Store) Rebind(query string) string { return s.q(query) }
