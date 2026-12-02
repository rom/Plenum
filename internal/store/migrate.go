package store

import (
	"context"
	"fmt"
	"strings"
)

// migrations are applied in order and recorded in schema_migrations.
// Type tokens: {{ID}} {{TEXT}} {{SERIAL}} {{ENGINE}}. Never edit an applied
// migration — append a new one.
var migrations = []string{
	// 1: core schema
	`CREATE TABLE users (
		id VARCHAR(40) PRIMARY KEY,
		email VARCHAR(255) NOT NULL UNIQUE,
		name VARCHAR(255) NOT NULL DEFAULT '',
		role VARCHAR(32) NOT NULL,
		password_hash VARCHAR(255) NOT NULL DEFAULT '',
		totp_secret VARCHAR(255) NOT NULL DEFAULT '',
		totp_enabled INTEGER NOT NULL DEFAULT 0,
		recovery_codes {{TEXT}},
		oidc_issuer VARCHAR(255) NOT NULL DEFAULT '',
		oidc_subject VARCHAR(255) NOT NULL DEFAULT '',
		disabled INTEGER NOT NULL DEFAULT 0,
		failed_logins INTEGER NOT NULL DEFAULT 0,
		locked_until BIGINT NOT NULL DEFAULT 0,
		created_at BIGINT NOT NULL,
		updated_at BIGINT NOT NULL,
		last_login_at BIGINT NOT NULL DEFAULT 0
	){{ENGINE}};
	CREATE INDEX idx_users_oidc ON users(oidc_issuer, oidc_subject);
	CREATE TABLE user_sessions (
		id_hash VARCHAR(64) PRIMARY KEY,
		user_id VARCHAR(40) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		csrf VARCHAR(64) NOT NULL,
		mfa_passed INTEGER NOT NULL DEFAULT 0,
		created_at BIGINT NOT NULL,
		expires_at BIGINT NOT NULL,
		last_seen BIGINT NOT NULL,
		ip VARCHAR(64) NOT NULL DEFAULT '',
		user_agent VARCHAR(255) NOT NULL DEFAULT ''
	){{ENGINE}};
	CREATE INDEX idx_user_sessions_user ON user_sessions(user_id);
	CREATE TABLE themes (
		id VARCHAR(40) PRIMARY KEY,
		owner_id VARCHAR(40) NOT NULL DEFAULT '',
		name VARCHAR(255) NOT NULL,
		config {{TEXT}} NOT NULL,
		created_at BIGINT NOT NULL,
		updated_at BIGINT NOT NULL
	){{ENGINE}};
	CREATE TABLE presentations (
		id VARCHAR(40) PRIMARY KEY,
		owner_id VARCHAR(40) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		title VARCHAR(255) NOT NULL,
		theme_id VARCHAR(40) NOT NULL DEFAULT '',
		settings {{TEXT}} NOT NULL,
		created_at BIGINT NOT NULL,
		updated_at BIGINT NOT NULL
	){{ENGINE}};
	CREATE INDEX idx_presentations_owner ON presentations(owner_id);
	CREATE TABLE slides (
		id VARCHAR(40) PRIMARY KEY,
		presentation_id VARCHAR(40) NOT NULL REFERENCES presentations(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		type VARCHAR(32) NOT NULL,
		config {{TEXT}} NOT NULL,
		created_at BIGINT NOT NULL,
		updated_at BIGINT NOT NULL
	){{ENGINE}};
	CREATE INDEX idx_slides_presentation ON slides(presentation_id, position);
	CREATE TABLE assets (
		id VARCHAR(40) PRIMARY KEY,
		owner_id VARCHAR(40) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		kind VARCHAR(16) NOT NULL,
		filename VARCHAR(255) NOT NULL,
		mime VARCHAR(64) NOT NULL,
		size BIGINT NOT NULL,
		sha256 VARCHAR(64) NOT NULL,
		created_at BIGINT NOT NULL
	){{ENGINE}};
	CREATE INDEX idx_assets_owner ON assets(owner_id);
	CREATE TABLE live_sessions (
		id VARCHAR(40) PRIMARY KEY,
		presentation_id VARCHAR(40) NOT NULL REFERENCES presentations(id) ON DELETE CASCADE,
		owner_id VARCHAR(40) NOT NULL,
		code VARCHAR(16) NOT NULL,
		status VARCHAR(16) NOT NULL,
		state {{TEXT}} NOT NULL,
		started_at BIGINT NOT NULL,
		ended_at BIGINT NOT NULL DEFAULT 0
	){{ENGINE}};
	CREATE INDEX idx_live_code ON live_sessions(code, status);
	CREATE INDEX idx_live_presentation ON live_sessions(presentation_id);
	CREATE TABLE participants (
		id VARCHAR(40) PRIMARY KEY,
		session_id VARCHAR(40) NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
		token_hash VARCHAR(64) NOT NULL UNIQUE,
		nickname VARCHAR(64) NOT NULL DEFAULT '',
		created_at BIGINT NOT NULL
	){{ENGINE}};
	CREATE INDEX idx_participants_session ON participants(session_id);
	CREATE TABLE responses (
		id VARCHAR(40) PRIMARY KEY,
		session_id VARCHAR(40) NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
		slide_id VARCHAR(40) NOT NULL,
		participant_id VARCHAR(40) NOT NULL,
		payload {{TEXT}} NOT NULL,
		created_at BIGINT NOT NULL
	){{ENGINE}};
	CREATE INDEX idx_responses_slide ON responses(session_id, slide_id);
	CREATE INDEX idx_responses_participant ON responses(session_id, slide_id, participant_id);
	CREATE TABLE questions (
		id VARCHAR(40) PRIMARY KEY,
		session_id VARCHAR(40) NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
		slide_id VARCHAR(40) NOT NULL,
		participant_id VARCHAR(40) NOT NULL,
		body {{TEXT}} NOT NULL,
		status VARCHAR(16) NOT NULL,
		upvotes INTEGER NOT NULL DEFAULT 0,
		created_at BIGINT NOT NULL,
		answered_at BIGINT NOT NULL DEFAULT 0
	){{ENGINE}};
	CREATE INDEX idx_questions_session ON questions(session_id, slide_id);
	CREATE TABLE question_votes (
		question_id VARCHAR(40) NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
		participant_id VARCHAR(40) NOT NULL,
		created_at BIGINT NOT NULL,
		PRIMARY KEY (question_id, participant_id)
	){{ENGINE}};
	CREATE TABLE audit_log (
		id {{SERIAL}},
		ts BIGINT NOT NULL,
		actor_id VARCHAR(40) NOT NULL DEFAULT '',
		actor VARCHAR(255) NOT NULL DEFAULT '',
		action VARCHAR(64) NOT NULL,
		target_type VARCHAR(32) NOT NULL DEFAULT '',
		target_id VARCHAR(64) NOT NULL DEFAULT '',
		ip VARCHAR(64) NOT NULL DEFAULT '',
		outcome VARCHAR(16) NOT NULL DEFAULT 'success',
		details {{TEXT}},
		prev_hash VARCHAR(64) NOT NULL DEFAULT '',
		hash VARCHAR(64) NOT NULL DEFAULT ''
	){{ENGINE}};
	CREATE INDEX idx_audit_ts ON audit_log(ts);
	CREATE INDEX idx_audit_action ON audit_log(action);`,
}

func (s *Store) render(stmt string) string {
	var text, serial, engine string
	switch s.Dialect {
	case "postgres":
		text, serial = "TEXT", "BIGSERIAL PRIMARY KEY"
	case "mysql":
		text, serial = "MEDIUMTEXT", "BIGINT AUTO_INCREMENT PRIMARY KEY"
		engine = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"
	default:
		text, serial = "TEXT", "INTEGER PRIMARY KEY AUTOINCREMENT"
	}
	r := strings.NewReplacer("{{TEXT}}", text, "{{SERIAL}}", serial, "{{ENGINE}}", engine)
	return r.Replace(stmt)
}

// Migrate applies all pending schema migrations inside transactions where
// the dialect supports transactional DDL.
func (s *Store) Migrate(ctx context.Context) (applied int, err error) {
	if _, err := s.DB.ExecContext(ctx, s.render(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, applied_at BIGINT NOT NULL){{ENGINE}}`)); err != nil {
		return 0, fmt.Errorf("create schema_migrations: %w", err)
	}
	var current int
	if err := s.queryRow(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&current); err != nil {
		return 0, err
	}
	for i := current; i < len(migrations); i++ {
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return applied, err
		}
		for _, stmt := range strings.Split(s.render(migrations[i]), ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				_ = tx.Rollback()
				return applied, fmt.Errorf("migration %d: %w", i+1, err)
			}
		}
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`), i+1, Now()); err != nil {
			_ = tx.Rollback()
			return applied, err
		}
		if err := tx.Commit(); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

// SchemaVersion returns the latest applied migration.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.queryRow(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&v)
	return v, err
}

// LatestSchemaVersion is the number of known migrations.
func LatestSchemaVersion() int { return len(migrations) }
