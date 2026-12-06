package store

import "context"

// signInIndex lets an account's sign-in history (Account → Recent sign-ins
// and the notice after signing in) be read from the audit log without
// scanning it: part of migration 27.
const signInIndex = `CREATE INDEX audit_log_actor ON audit_log (actor, ts)`

// ListSignIns returns the newest successful sign-ins (auth.login audit
// events) of the account with this e-mail address, newest first.
func (s *Store) ListSignIns(ctx context.Context, email string, limit int) ([]AuditEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	rows, err := s.query(ctx, `SELECT `+auditCols+` FROM audit_log WHERE actor=? AND action='auth.login' AND outcome='success' ORDER BY ts DESC, seq DESC LIMIT ?`,
		NormalizeEmail(email), limit)
	if err != nil {
		return nil, err
	}
	return scanAudit(rows)
}

// CountFailedSignIns counts the failed password and two-step verification
// attempts for the account with this e-mail address after the time after
// (Unix ms).
func (s *Store) CountFailedSignIns(ctx context.Context, email string, after int64) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM audit_log WHERE actor=? AND ts>? AND outcome='failure' AND action IN ('auth.login','auth.mfa')`,
		NormalizeEmail(email), after).Scan(&n)
	return n, err
}
