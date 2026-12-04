package store

// Short-lived OAuth 2.0 authorization states of outbound integrations
// (the signed-in Google Slides import). A row binds the state to the
// operator's login session and holds what the callback needs (the file to
// import); it is taken exactly once and purged when it expires. Only a
// hash of the state value is stored; no token is ever stored.

import (
	"context"
	"encoding/json"
)

// oauthStatesMigration adds OAuth authorization states.
var oauthStatesMigration = []string{
	`CREATE TABLE oauth_states (
		id {KEY} PRIMARY KEY,
		purpose {KEY} NOT NULL,
		user_id {KEY} NOT NULL,
		session_id {KEY} NOT NULL,
		doc {TEXT} NOT NULL,
		created_at {BIGINT} NOT NULL,
		expires_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX oauth_states_expires ON oauth_states (expires_at)`,
	`CREATE INDEX oauth_states_user ON oauth_states (user_id)`,
}

// MaxOAuthStates bounds the pending states per user, so a script cannot
// fill the table.
const MaxOAuthStates = 20

// OAuthState is a pending authorization. ID is the hash of the state
// value sent to the provider.
type OAuthState struct {
	ID        string
	Purpose   string
	UserID    string
	SessionID string
	Doc       json.RawMessage
	CreatedAt int64
	ExpiresAt int64
}

// PutOAuthState stores a state. It returns ErrConflict when the user
// already has MaxOAuthStates pending states.
func (s *Store) PutOAuthState(ctx context.Context, st *OAuthState) error {
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM oauth_states WHERE user_id=? AND expires_at>?`, st.UserID, st.CreatedAt).Scan(&n); err != nil {
		return err
	}
	if n >= MaxOAuthStates {
		return ErrConflict
	}
	doc := string(st.Doc)
	if doc == "" {
		doc = "{}"
	}
	_, err := s.exec(ctx, `INSERT INTO oauth_states (id,purpose,user_id,session_id,doc,created_at,expires_at) VALUES (?,?,?,?,?,?,?)`,
		st.ID, st.Purpose, st.UserID, st.SessionID, doc, st.CreatedAt, st.ExpiresAt)
	return s.conflict(err)
}

// TakeOAuthState reads and deletes a state that has not expired at now;
// of concurrent callers only one gets it. A state that exists but was
// issued for another purpose is not taken.
func (s *Store) TakeOAuthState(ctx context.Context, id, purpose string, now int64) (*OAuthState, error) {
	st := &OAuthState{ID: id}
	var doc string
	err := s.queryRow(ctx, `SELECT purpose,user_id,session_id,doc,created_at,expires_at FROM oauth_states WHERE id=? AND purpose=? AND expires_at>?`,
		id, purpose, now).Scan(&st.Purpose, &st.UserID, &st.SessionID, &doc, &st.CreatedAt, &st.ExpiresAt)
	if err != nil {
		return nil, notFound(err)
	}
	if err := affected(s.exec(ctx, `DELETE FROM oauth_states WHERE id=?`, id)); err != nil {
		return nil, err
	}
	st.Doc = json.RawMessage(doc)
	return st, nil
}

// DeleteUserOAuthStates removes the pending states of a user (account
// deletion, sign-out everywhere).
func (s *Store) DeleteUserOAuthStates(ctx context.Context, userID string) error {
	_, err := s.exec(ctx, `DELETE FROM oauth_states WHERE user_id=?`, userID)
	return err
}

// PurgeOAuthStates deletes states that expired before now.
func (s *Store) PurgeOAuthStates(ctx context.Context, now int64) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM oauth_states WHERE expires_at<?`, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
