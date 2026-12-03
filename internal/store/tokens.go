package store

import "context"

// Token purposes.
const (
	TokenPasswordReset = "reset"
	TokenInvite        = "invite"
)

// UserToken is a one-time e-mail link (password reset or invitation). ID
// is the public selector; only a hash of the secret verifier is stored.
type UserToken struct {
	ID           string
	UserID       string
	Purpose      string
	VerifierHash string
	CreatedAt    int64
	ExpiresAt    int64
	UsedAt       int64
}

// CreateUserToken stores a token.
func (s *Store) CreateUserToken(ctx context.Context, t *UserToken) error {
	if t.CreatedAt == 0 {
		t.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO user_tokens (id,user_id,purpose,verifier_hash,created_at,expires_at,used_at) VALUES (?,?,?,?,?,?,?)`,
		t.ID, t.UserID, t.Purpose, t.VerifierHash, t.CreatedAt, t.ExpiresAt, t.UsedAt)
	return s.conflict(err)
}

// GetUserToken loads a token by selector (used, expired or not).
func (s *Store) GetUserToken(ctx context.Context, id string) (*UserToken, error) {
	var t UserToken
	err := s.queryRow(ctx, `SELECT id,user_id,purpose,verifier_hash,created_at,expires_at,used_at FROM user_tokens WHERE id=?`, id).
		Scan(&t.ID, &t.UserID, &t.Purpose, &t.VerifierHash, &t.CreatedAt, &t.ExpiresAt, &t.UsedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &t, nil
}

// ConsumeUserToken marks a token used. It succeeds for exactly one caller,
// and only while the token is unused and unexpired at now (Unix ms);
// otherwise it returns ErrNotFound.
func (s *Store) ConsumeUserToken(ctx context.Context, id string, now int64) error {
	return affected(s.exec(ctx, `UPDATE user_tokens SET used_at=? WHERE id=? AND used_at=0 AND expires_at>?`, now, id, now))
}

// DeleteUserTokens removes a user's tokens of one purpose ("" for all).
func (s *Store) DeleteUserTokens(ctx context.Context, userID, purpose string) error {
	if purpose == "" {
		_, err := s.exec(ctx, `DELETE FROM user_tokens WHERE user_id=?`, userID)
		return err
	}
	_, err := s.exec(ctx, `DELETE FROM user_tokens WHERE user_id=? AND purpose=?`, userID, purpose)
	return err
}

// PurgeUserTokens deletes tokens that expired or were used before cutoff.
func (s *Store) PurgeUserTokens(ctx context.Context, cutoff int64) (int64, error) {
	res, err := s.exec(ctx, `DELETE FROM user_tokens WHERE expires_at<=? OR (used_at>0 AND used_at<=?)`, cutoff, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
