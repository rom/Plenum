package store

import (
	"context"
	"errors"
	"time"
)

// Join codes chosen by presenters, and QR join links (migration 16 once
// the LTI and result sharing migrations are in).
//
// presentations.code is unique, so no two presentations ever share a code.
// join_code_holds adds a quarantine: a code a presentation gave up stays
// blocked for every other presentation for a while (live.code_quarantine),
// so nobody can take over a well-known code the moment it is released and
// catch its audience, and participants who joined with the old code keep
// working with it meanwhile. A presentation that takes a code also writes
// a hold row for it: the primary key on code then serialises two
// presentations racing for the same released code, on every database.
//
// join_links stores, per presentation, the random nonce from which the
// server derives the QR join token (an HMAC with the server secret, see
// the server's joinlink.go) and a hash of that token for the lookup. The
// token itself is never stored.
var joinCodesMigration = []string{
	`CREATE TABLE join_code_holds (
		code {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		released_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX join_code_holds_pres ON join_code_holds (presentation_id)`,
	`CREATE TABLE join_links (
		presentation_id {KEY} PRIMARY KEY,
		nonce {KEY} NOT NULL,
		token_hash {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX join_links_hash ON join_links (token_hash)`,
}

// ErrCodeTaken means a join code belongs to another presentation, or
// another presentation gave it up too recently.
var ErrCodeTaken = errors.New("this join code is already in use")

// SetPresentationCode gives presentation presID the join code code (in
// canonical form) and puts its previous code in quarantine. It returns the
// previous code; setting the current code again changes nothing.
// quarantine is how long released codes stay blocked for others.
func (s *Store) SetPresentationCode(ctx context.Context, presID, code string, quarantine time.Duration) (string, error) {
	now := s.ms()
	cutoff := now - quarantine.Milliseconds()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	ex := func(q string, args ...any) error {
		_, err := tx.ExecContext(ctx, s.d.rebind(q), args...)
		return err
	}
	// Expired holds are dead weight; clearing them keeps the table small.
	// This write comes first on purpose: on SQLite (WAL) a transaction
	// that reads and only then writes fails with SQLITE_BUSY at once,
	// without waiting, if another connection committed in between.
	// Writing first takes the write lock (honouring busy_timeout) before
	// any snapshot is taken.
	if err := ex(`DELETE FROM join_code_holds WHERE released_at<?`, cutoff); err != nil {
		return "", err
	}
	var old string
	if err := tx.QueryRowContext(ctx, s.d.rebind(`SELECT code FROM presentations WHERE id=?`), presID).Scan(&old); err != nil {
		return "", notFound(err)
	}
	if old == code {
		return old, nil
	}
	// Take a hold on the new code: fails while another presentation's
	// unexpired hold exists.
	if err := ex(`DELETE FROM join_code_holds WHERE code=? AND (presentation_id=? OR released_at<?)`, code, presID, cutoff); err != nil {
		return "", err
	}
	if err := ex(`INSERT INTO join_code_holds (code,presentation_id,released_at) VALUES (?,?,?)`, code, presID, now); err != nil {
		if s.d.isUniqueViolation(err) {
			return "", ErrCodeTaken
		}
		return "", err
	}
	if err := ex(`UPDATE presentations SET code=? WHERE id=?`, code, presID); err != nil {
		if s.d.isUniqueViolation(err) {
			return "", ErrCodeTaken
		}
		return "", err
	}
	// Quarantine the old code (it is ours, so any hold on it is stale).
	if err := ex(`DELETE FROM join_code_holds WHERE code=?`, old); err != nil {
		return "", err
	}
	if err := ex(`INSERT INTO join_code_holds (code,presentation_id,released_at) VALUES (?,?,?)`, old, presID, now); err != nil {
		if s.d.isUniqueViolation(err) {
			return "", ErrCodeTaken
		}
		return "", err
	}
	if err := tx.Commit(); err != nil {
		if s.d.isUniqueViolation(err) {
			return "", ErrCodeTaken
		}
		return "", err
	}
	return old, nil
}

// CodeAvailable reports whether presentation presID could take code now:
// no other presentation has it and no other presentation gave it up within
// quarantine.
func (s *Store) CodeAvailable(ctx context.Context, presID, code string, quarantine time.Duration) (bool, error) {
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM presentations WHERE code=? AND id<>?`, code, presID).Scan(&n); err != nil || n > 0 {
		return false, err
	}
	cutoff := s.ms() - quarantine.Milliseconds()
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM join_code_holds WHERE code=? AND presentation_id<>? AND released_at>=?`,
		code, presID, cutoff).Scan(&n); err != nil {
		return false, err
	}
	return n == 0, nil
}

// HeldCodeOwner returns the presentation that held code within quarantine
// (the previous code of a presentation that changed it), or ErrNotFound.
// Callers use it only after the code was not found as a current code, and
// only for participants who already hold a token for that presentation.
func (s *Store) HeldCodeOwner(ctx context.Context, code string, quarantine time.Duration) (string, error) {
	var id string
	err := s.queryRow(ctx, `SELECT presentation_id FROM join_code_holds WHERE code=? AND released_at>=?`,
		code, s.ms()-quarantine.Milliseconds()).Scan(&id)
	return id, notFound(err)
}

// codeHeld reports whether any hold exists for code (random codes skip
// such codes, whatever their age).
func (s *Store) codeHeld(ctx context.Context, code string) bool {
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM join_code_holds WHERE code=?`, code).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// JoinLinkNonce returns the nonce of a presentation's QR join link
// (ErrNotFound when none was issued yet).
func (s *Store) JoinLinkNonce(ctx context.Context, presID string) (string, error) {
	var nonce string
	err := s.queryRow(ctx, `SELECT nonce FROM join_links WHERE presentation_id=?`, presID).Scan(&nonce)
	return nonce, notFound(err)
}

// SetJoinLink replaces the QR join link of a presentation: every earlier
// link stops working.
func (s *Store) SetJoinLink(ctx context.Context, presID, nonce, tokenHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM join_links WHERE presentation_id=?`), presID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO join_links (presentation_id,nonce,token_hash,created_at) VALUES (?,?,?,?)`),
		presID, nonce, tokenHash, s.ms()); err != nil {
		return s.conflict(err)
	}
	return s.conflict(tx.Commit())
}

// PresentationForJoinLink returns the presentation whose QR join token
// hashes to tokenHash, or ErrNotFound.
func (s *Store) PresentationForJoinLink(ctx context.Context, tokenHash string) (string, error) {
	var id string
	err := s.queryRow(ctx, `SELECT presentation_id FROM join_links WHERE token_hash=?`, tokenHash).Scan(&id)
	return id, notFound(err)
}

// deleteJoinLink removes a deleted presentation's QR join link. Its code
// holds stay until they expire.
func (s *Store) deleteJoinLink(ctx context.Context, presID string) error {
	_, err := s.exec(ctx, `DELETE FROM join_links WHERE presentation_id=?`, presID)
	return err
}
