package store

import (
	"strconv"
	"strings"
)

// dialect hides the small SQL differences between SQLite, PostgreSQL and
// MySQL/MariaDB. All queries are written with "?" placeholders and the type
// tokens below; the dialect rewrites them.
type dialect struct {
	name string
}

// Type tokens used in DDL.
var typeTokens = map[string]map[string]string{
	"sqlite": {
		"{KEY}": "TEXT", "{EMAIL}": "TEXT", "{TEXT}": "TEXT", "{DOC}": "TEXT",
		"{BLOB}": "BLOB", "{INT}": "INTEGER", "{BIGINT}": "INTEGER", "{BOOL}": "INTEGER",
		"{TABLEOPTS}": "",
	},
	"postgres": {
		"{KEY}": "VARCHAR(64)", "{EMAIL}": "VARCHAR(320)", "{TEXT}": "TEXT", "{DOC}": "TEXT",
		"{BLOB}": "BYTEA", "{INT}": "INTEGER", "{BIGINT}": "BIGINT", "{BOOL}": "SMALLINT",
		"{TABLEOPTS}": "",
	},
	"mysql": {
		"{KEY}": "VARCHAR(64)", "{EMAIL}": "VARCHAR(320)", "{TEXT}": "TEXT", "{DOC}": "MEDIUMTEXT",
		"{BLOB}": "LONGBLOB", "{INT}": "INT", "{BIGINT}": "BIGINT", "{BOOL}": "SMALLINT",
		"{TABLEOPTS}": " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
	},
}

func (d dialect) ddl(stmt string) string {
	for tok, v := range typeTokens[d.name] {
		stmt = strings.ReplaceAll(stmt, tok, v)
	}
	return stmt
}

// rebind converts "?" placeholders to "$n" for PostgreSQL. Queries never
// contain literal question marks, so a simple scan is sufficient.
func (d dialect) rebind(q string) string {
	if d.name != "postgres" {
		return q
	}
	var b strings.Builder
	b.Grow(len(q) + 16)
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(q[i])
	}
	return b.String()
}

// upsert builds an INSERT that updates the given columns on key conflict.
func (d dialect) upsert(table string, cols, keys, update []string) string {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
	q := "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES (" + ph + ")"
	sets := make([]string, len(update))
	if d.name == "mysql" {
		for i, c := range update {
			sets[i] = c + "=VALUES(" + c + ")"
		}
		return q + " ON DUPLICATE KEY UPDATE " + strings.Join(sets, ",")
	}
	for i, c := range update {
		sets[i] = c + "=excluded." + c
	}
	return q + " ON CONFLICT (" + strings.Join(keys, ",") + ") DO UPDATE SET " + strings.Join(sets, ",")
}

// insertIgnore builds an INSERT that silently skips duplicates.
func (d dialect) insertIgnore(table string, cols []string) string {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
	switch d.name {
	case "mysql":
		return "INSERT IGNORE INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES (" + ph + ")"
	default:
		return "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES (" + ph + ") ON CONFLICT DO NOTHING"
	}
}

func (d dialect) isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "unique") || strings.Contains(s, "duplicate") || strings.Contains(s, "23505") || strings.Contains(s, "1062")
}

// migrations are applied in order; each entry is one schema version.
var migrations = [][]string{
	{
		`CREATE TABLE users (
			id {KEY} PRIMARY KEY,
			email {EMAIL} NOT NULL,
			name {TEXT} NOT NULL,
			role {KEY} NOT NULL,
			password_hash {TEXT} NOT NULL,
			totp_secret {TEXT} NOT NULL,
			totp_last {BIGINT} NOT NULL,
			mfa_enabled {BOOL} NOT NULL,
			oidc_subject {EMAIL} NOT NULL,
			disabled {BOOL} NOT NULL,
			failed_logins {INT} NOT NULL,
			locked_until {BIGINT} NOT NULL,
			created_at {BIGINT} NOT NULL,
			last_login {BIGINT} NOT NULL
		){TABLEOPTS}`,
		`CREATE UNIQUE INDEX users_email ON users (email)`,
		`CREATE INDEX users_oidc ON users (oidc_subject)`,
		`CREATE TABLE auth_sessions (
			id {KEY} PRIMARY KEY,
			user_id {KEY} NOT NULL,
			created_at {BIGINT} NOT NULL,
			expires_at {BIGINT} NOT NULL,
			mfa_ok {BOOL} NOT NULL,
			csrf {KEY} NOT NULL,
			user_agent {TEXT} NOT NULL
		){TABLEOPTS}`,
		`CREATE INDEX auth_sessions_user ON auth_sessions (user_id)`,
		`CREATE TABLE presentations (
			id {KEY} PRIMARY KEY,
			owner_id {KEY} NOT NULL,
			title {TEXT} NOT NULL,
			code {KEY} NOT NULL,
			doc {DOC} NOT NULL,
			created_at {BIGINT} NOT NULL,
			updated_at {BIGINT} NOT NULL,
			archived {BOOL} NOT NULL
		){TABLEOPTS}`,
		`CREATE UNIQUE INDEX presentations_code ON presentations (code)`,
		`CREATE INDEX presentations_owner ON presentations (owner_id)`,
		`CREATE TABLE live_state (
			presentation_id {KEY} PRIMARY KEY,
			state {DOC} NOT NULL,
			updated_at {BIGINT} NOT NULL
		){TABLEOPTS}`,
		`CREATE TABLE responses (
			presentation_id {KEY} NOT NULL,
			slide_id {KEY} NOT NULL,
			round {INT} NOT NULL,
			participant_id {KEY} NOT NULL,
			answer {DOC} NOT NULL,
			score {INT} NOT NULL,
			created_at {BIGINT} NOT NULL,
			PRIMARY KEY (presentation_id, slide_id, round, participant_id)
		){TABLEOPTS}`,
		`CREATE INDEX responses_created ON responses (created_at)`,
		`CREATE TABLE text_entries (
			id {KEY} PRIMARY KEY,
			presentation_id {KEY} NOT NULL,
			slide_id {KEY} NOT NULL,
			round {INT} NOT NULL,
			participant_id {KEY} NOT NULL,
			body {TEXT} NOT NULL,
			status {KEY} NOT NULL,
			created_at {BIGINT} NOT NULL
		){TABLEOPTS}`,
		`CREATE INDEX text_entries_pres ON text_entries (presentation_id, slide_id, round)`,
		`CREATE TABLE participants (
			presentation_id {KEY} NOT NULL,
			id {KEY} NOT NULL,
			nickname {TEXT} NOT NULL,
			created_at {BIGINT} NOT NULL,
			PRIMARY KEY (presentation_id, id)
		){TABLEOPTS}`,
		`CREATE TABLE qa_questions (
			id {KEY} PRIMARY KEY,
			presentation_id {KEY} NOT NULL,
			participant_id {KEY} NOT NULL,
			nickname {TEXT} NOT NULL,
			body {TEXT} NOT NULL,
			status {KEY} NOT NULL,
			created_at {BIGINT} NOT NULL
		){TABLEOPTS}`,
		`CREATE INDEX qa_questions_pres ON qa_questions (presentation_id)`,
		`CREATE TABLE qa_votes (
			question_id {KEY} NOT NULL,
			participant_id {KEY} NOT NULL,
			presentation_id {KEY} NOT NULL,
			PRIMARY KEY (question_id, participant_id)
		){TABLEOPTS}`,
		`CREATE INDEX qa_votes_pres ON qa_votes (presentation_id)`,
		`CREATE TABLE media (
			id {KEY} PRIMARY KEY,
			owner_id {KEY} NOT NULL,
			mime {KEY} NOT NULL,
			size {BIGINT} NOT NULL,
			data {BLOB} NOT NULL,
			created_at {BIGINT} NOT NULL
		){TABLEOPTS}`,
		`CREATE TABLE audit_log (
			id {KEY} PRIMARY KEY,
			ts {BIGINT} NOT NULL,
			actor_id {KEY} NOT NULL,
			actor {EMAIL} NOT NULL,
			action {KEY} NOT NULL,
			target_type {KEY} NOT NULL,
			target_id {KEY} NOT NULL,
			ip {KEY} NOT NULL,
			outcome {KEY} NOT NULL,
			detail {TEXT} NOT NULL
		){TABLEOPTS}`,
		`CREATE INDEX audit_log_ts ON audit_log (ts)`,
	},
	foldersMigration,
	// Sharing presentations with colleagues, and one-time e-mail links
	// (password reset, invitations).
	{
		`CREATE TABLE presentation_access (
			presentation_id {KEY} NOT NULL,
			user_id {KEY} NOT NULL,
			role {KEY} NOT NULL,
			created_at {BIGINT} NOT NULL,
			granted_by {KEY} NOT NULL,
			PRIMARY KEY (presentation_id, user_id)
		){TABLEOPTS}`,
		`CREATE INDEX presentation_access_user ON presentation_access (user_id)`,
		`CREATE TABLE user_tokens (
			id {KEY} PRIMARY KEY,
			user_id {KEY} NOT NULL,
			purpose {KEY} NOT NULL,
			verifier_hash {KEY} NOT NULL,
			created_at {BIGINT} NOT NULL,
			expires_at {BIGINT} NOT NULL,
			used_at {BIGINT} NOT NULL
		){TABLEOPTS}`,
		`CREATE INDEX user_tokens_user ON user_tokens (user_id)`,
	},
	// Presentation sessions (runs) for analytics over time.
	runSessionsMigration,
	// Collaborative editing (presentation revisions) and the organisation
	// template gallery.
	collabMigration,
	// SAML login state and SCIM provisioning (users, groups).
	samlSCIMMigration,
	// Organisational units, groups, delegated administration, group grants
	// and participant sign-in records (exam mode). See units.go.
	unitsMigration,
	// Compliance: audit hash chain, legal holds, per-presentation
	// retention, trash (soft delete) and four-eyes deletion requests.
	complianceMigration,
	// Cluster mode: one lease per running presentation (see leases.go).
	leasesMigration,
	// Durable answer receipts: idempotency keys of stored answers.
	answerKeysMigration,
	// Q&A moderation: replies, labels, assignment, follow-up status and
	// merged duplicates (see qa.go).
	qaModerationMigration,
	// Content catalogue (migration 12): items, versions, search terms,
	// provenance, random draws and runtime settings; moves org_templates.
	catalogueMigration,
	// Saved report definitions and usage indexes (migration 13).
	reportsMigration,
	// LMS integration with LTI 1.3 (migration 14, see lti.go).
	ltiMigration,
	// Result sharing links (migration 15, see resultshares.go).
	resultSharesMigration,
	// Presenter-chosen join codes (quarantine holds) and QR join links
	// (migration 16, see joincodes.go).
	joinCodesMigration,
	// Scheduled and recurring sessions (migration 17, see schedules.go).
	schedulesMigration,
	// Areas of quadrant brainstorming notes (migration 18, see results.go).
	entryTagMigration,
	// Short-lived OAuth states of the signed-in Google Slides import
	// (migration 19, see oauthstates.go).
	oauthStatesMigration,
	// Admin settings laid over the configuration file (migration 20, see
	// settings.go).
	settingsMigration,
	// Start times of per-participant countdowns in self-paced surveys
	// (migration 21, see countdowns.go).
	countdownStartsMigration,
	// Each user's appearance (colour theme of the application; migration
	// 22, see users.go).
	uiThemeMigration,
	// The organisation's sound library: uploads shared with everybody
	// (migration 23, see orgsounds.go).
	orgSoundsMigration,
	// Translation groups of catalogue items (migration 24, see
	// catalogue_translations.go).
	catalogueTranslationsMigration,
	// The algorithm of each user's authenticator app (migration 25, see
	// users.go).
	totpAlgoMigration,
	// The colour of a dashboard folder (migration 26, see folders.go).
	folderColorMigration,
	// When each user finished or skipped the welcome tour, and the audit
	// log by actor for the sign-in history (migration 27, see users.go and
	// signins.go).
	tourMigration,
	// The avatar a quiz participant picked (migration 28, see results.go).
	participantAvatarMigration,
	// Version history of presentations (migration 29, see versions.go).
	versionsMigration,
	// Co-host capabilities of a share grant (migration 30, see
	// sharing.go).
	cohostCapsMigration,
}
