package store

// Admin settings: configuration values set in the admin interface, laid
// over the configuration file (see config.Source). One row per key holds
// the value as JSON (secrets sealed by the server before they get here);
// a single version row numbers every change, so concurrent editors cannot
// overwrite each other unnoticed and other nodes notice a change by
// reading one integer.

import (
	"context"
	"database/sql"
	"errors"
)

// settingsMigration adds the admin settings overlay (migration 20). The
// two runtime toggles that lived in app_settings (approved-only catalogue,
// demo runs) become ordinary settings: catalogue.approved_only and
// rehearsal.demo_enabled.
var settingsMigration = []string{
	`CREATE TABLE config_overlay (
		name {KEY} PRIMARY KEY,
		value {DOC} NOT NULL,
		secret {BOOL} NOT NULL DEFAULT 0,
		updated_by {KEY} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE TABLE config_overlay_version (
		id {INT} PRIMARY KEY,
		version {BIGINT} NOT NULL,
		updated_by {KEY} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`INSERT INTO config_overlay_version (id,version,updated_by,updated_at) VALUES (1,0,'',0)`,
	`INSERT INTO config_overlay (name,value,secret,updated_by,updated_at)
		SELECT 'catalogue.approved_only','true',0,updated_by,updated_at FROM app_settings WHERE name='catalogue.approved_only' AND value='1'`,
	`INSERT INTO config_overlay (name,value,secret,updated_by,updated_at)
		SELECT 'rehearsal.demo_enabled','false',0,updated_by,updated_at FROM app_settings WHERE name='rehearsal.demo_disabled' AND value='1'`,
	`UPDATE config_overlay_version SET version=1 WHERE id=1 AND EXISTS (SELECT 1 FROM config_overlay)`,
	`DELETE FROM app_settings WHERE name IN ('catalogue.approved_only','rehearsal.demo_disabled')`,
}

// OverlayEntry is one admin-set value.
type OverlayEntry struct {
	Name string
	// Value is JSON, or a sealed blob when Secret is set.
	Value     string
	Secret    bool
	UpdatedBy string
	UpdatedAt int64
}

// ConfigOverlay is the whole set with its version.
type ConfigOverlay struct {
	Version   int64
	UpdatedBy string
	UpdatedAt int64
	Entries   []OverlayEntry
}

// AnyVersion makes UpdateConfigOverlay skip the version check (the
// command-line reset).
const AnyVersion int64 = -1

// ConfigOverlayVersion returns the current version (0: never changed).
func (s *Store) ConfigOverlayVersion(ctx context.Context) (int64, error) {
	var v int64
	err := s.queryRow(ctx, `SELECT version FROM config_overlay_version WHERE id=1`).Scan(&v)
	return v, err
}

// GetConfigOverlay reads every admin-set value and the version they
// belong to, consistently.
func (s *Store) GetConfigOverlay(ctx context.Context) (*ConfigOverlay, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: s.d.name != "sqlite"})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	o := &ConfigOverlay{}
	if err := tx.QueryRowContext(ctx, s.d.rebind(`SELECT version,updated_by,updated_at FROM config_overlay_version WHERE id=1`)).
		Scan(&o.Version, &o.UpdatedBy, &o.UpdatedAt); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.d.rebind(`SELECT name,value,secret,updated_by,updated_at FROM config_overlay ORDER BY name`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e OverlayEntry
		var sec int
		if err := rows.Scan(&e.Name, &e.Value, &sec, &e.UpdatedBy, &e.UpdatedAt); err != nil {
			return nil, err
		}
		e.Secret = sec == 1
		o.Entries = append(o.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return o, tx.Commit()
}

// UpdateConfigOverlay stores put and removes del in one transaction, if
// the version is still expect (AnyVersion: always). It returns the new
// version, or ErrStale when someone else changed the settings first.
// Removing keys that are not set is not an error; a call that changes
// nothing still counts as a change.
func (s *Store) UpdateConfigOverlay(ctx context.Context, expect int64, put []OverlayEntry, del []string, by string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := s.ms()
	q := `UPDATE config_overlay_version SET version=version+1,updated_by=?,updated_at=? WHERE id=1`
	args := []any{by, now}
	if expect != AnyVersion {
		q += ` AND version=?`
		args = append(args, expect)
	}
	res, err := tx.ExecContext(ctx, s.d.rebind(q), args...)
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n != 1 {
		return 0, ErrStale
	}
	for _, name := range del {
		if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM config_overlay WHERE name=?`), name); err != nil {
			return 0, err
		}
	}
	up := s.d.upsert("config_overlay", []string{"name", "value", "secret", "updated_by", "updated_at"}, []string{"name"},
		[]string{"value", "secret", "updated_by", "updated_at"})
	for _, e := range put {
		if e.Name == "" {
			return 0, errors.New("store: overlay entry without a name")
		}
		if _, err := tx.ExecContext(ctx, s.d.rebind(up), e.Name, e.Value, b2i(e.Secret), by, now); err != nil {
			return 0, err
		}
	}
	var v int64
	if err := tx.QueryRowContext(ctx, s.d.rebind(`SELECT version FROM config_overlay_version WHERE id=1`)).Scan(&v); err != nil {
		return 0, err
	}
	return v, tx.Commit()
}
