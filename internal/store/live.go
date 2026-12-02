package store

import (
	"context"
	"encoding/json"
)

// LiveSession is one run of a presentation with an audience.
type LiveSession struct {
	ID             string          `json:"id"`
	PresentationID string          `json:"presentation_id"`
	OwnerID        string          `json:"owner_id"`
	Code           string          `json:"code"`
	Status         string          `json:"status"` // active | ended
	State          json.RawMessage `json:"state"`
	StartedAt      int64           `json:"started_at"`
	EndedAt        int64           `json:"ended_at"`
	Participants   int             `json:"participants"`
	Title          string          `json:"title,omitempty"`
}

// Participant is an anonymous audience member identified by a bearer token.
type Participant struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	TokenHash string `json:"-"`
	Nickname  string `json:"nickname"`
	CreatedAt int64  `json:"created_at"`
}

// Response is one submission to an interactive slide.
type Response struct {
	ID            string          `json:"id"`
	SessionID     string          `json:"session_id"`
	SlideID       string          `json:"slide_id"`
	ParticipantID string          `json:"participant_id"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     int64           `json:"created_at"`
}

// Question is an audience Q&A entry.
type Question struct {
	ID            string `json:"id"`
	SessionID     string `json:"session_id"`
	SlideID       string `json:"slide_id"`
	ParticipantID string `json:"-"`
	Text          string `json:"text"`
	Status        string `json:"status"` // pending | approved | answered | hidden
	Upvotes       int    `json:"upvotes"`
	CreatedAt     int64  `json:"created_at"`
	AnsweredAt    int64  `json:"answered_at"`
}

const liveCols = `l.id, l.presentation_id, l.owner_id, l.code, l.status, l.state, l.started_at, l.ended_at,
	(SELECT COUNT(*) FROM participants p WHERE p.session_id=l.id), COALESCE(pr.title,'')`

func scanLive(r scanner) (*LiveSession, error) {
	var l LiveSession
	var st string
	if err := r.Scan(&l.ID, &l.PresentationID, &l.OwnerID, &l.Code, &l.Status, &st, &l.StartedAt, &l.EndedAt, &l.Participants, &l.Title); err != nil {
		return nil, mapErr(err)
	}
	l.State = json.RawMessage(st)
	return &l, nil
}

// CreateLiveSession inserts a running session.
func (s *Store) CreateLiveSession(ctx context.Context, l *LiveSession) error {
	if l.ID == "" {
		l.ID = NewID()
	}
	l.StartedAt = Now()
	l.Status = "active"
	_, err := s.exec(ctx, `INSERT INTO live_sessions (id, presentation_id, owner_id, code, status, state, started_at, ended_at) VALUES (?,?,?,?,?,?,?,0)`,
		l.ID, l.PresentationID, l.OwnerID, l.Code, l.Status, string(l.State), l.StartedAt)
	return err
}

// SaveLiveState persists the presenter-controlled state blob.
func (s *Store) SaveLiveState(ctx context.Context, id string, state json.RawMessage) error {
	_, err := s.exec(ctx, `UPDATE live_sessions SET state=? WHERE id=?`, string(state), id)
	return err
}

// EndLiveSession marks a session as ended.
func (s *Store) EndLiveSession(ctx context.Context, id string) error {
	_, err := s.exec(ctx, `UPDATE live_sessions SET status='ended', ended_at=? WHERE id=? AND status='active'`, Now(), id)
	return err
}

// LiveSessionByID loads a session.
func (s *Store) LiveSessionByID(ctx context.Context, id string) (*LiveSession, error) {
	return scanLive(s.queryRow(ctx, `SELECT `+liveCols+` FROM live_sessions l LEFT JOIN presentations pr ON pr.id=l.presentation_id WHERE l.id=?`, id))
}

// ActiveLiveSessionByCode finds the running session for a join code.
func (s *Store) ActiveLiveSessionByCode(ctx context.Context, code string) (*LiveSession, error) {
	return scanLive(s.queryRow(ctx, `SELECT `+liveCols+` FROM live_sessions l LEFT JOIN presentations pr ON pr.id=l.presentation_id WHERE l.code=? AND l.status='active'`, code))
}

// ListLiveSessions lists sessions, optionally filtered by presentation, owner or status.
func (s *Store) ListLiveSessions(ctx context.Context, presentationID, ownerID, status string) ([]*LiveSession, error) {
	q := `SELECT ` + liveCols + ` FROM live_sessions l LEFT JOIN presentations pr ON pr.id=l.presentation_id WHERE 1=1`
	var args []any
	if presentationID != "" {
		q += ` AND l.presentation_id=?`
		args = append(args, presentationID)
	}
	if ownerID != "" {
		q += ` AND l.owner_id=?`
		args = append(args, ownerID)
	}
	if status != "" {
		q += ` AND l.status=?`
		args = append(args, status)
	}
	q += ` ORDER BY l.started_at DESC`
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*LiveSession{}
	for rows.Next() {
		l, err := scanLive(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ExpireLiveSessions ends active sessions that started before the cutoff.
func (s *Store) ExpireLiveSessions(ctx context.Context, startedBefore int64) (int64, error) {
	res, err := s.exec(ctx, `UPDATE live_sessions SET status='ended', ended_at=? WHERE status='active' AND started_at < ?`, Now(), startedBefore)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CreateParticipant registers an audience member.
func (s *Store) CreateParticipant(ctx context.Context, p *Participant) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	p.CreatedAt = Now()
	_, err := s.exec(ctx, `INSERT INTO participants (id, session_id, token_hash, nickname, created_at) VALUES (?,?,?,?,?)`,
		p.ID, p.SessionID, p.TokenHash, p.Nickname, p.CreatedAt)
	return err
}

// ParticipantByTokenHash loads a participant.
func (s *Store) ParticipantByTokenHash(ctx context.Context, h string) (*Participant, error) {
	var p Participant
	err := s.queryRow(ctx, `SELECT id, session_id, token_hash, nickname, created_at FROM participants WHERE token_hash=?`, h).
		Scan(&p.ID, &p.SessionID, &p.TokenHash, &p.Nickname, &p.CreatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &p, nil
}

// UpdateParticipantNickname sets a nickname (used by quizzes).
func (s *Store) UpdateParticipantNickname(ctx context.Context, id, nick string) error {
	_, err := s.exec(ctx, `UPDATE participants SET nickname=? WHERE id=?`, nick, id)
	return err
}

// Participants lists audience members of a session.
func (s *Store) Participants(ctx context.Context, sessionID string) ([]*Participant, error) {
	rows, err := s.query(ctx, `SELECT id, session_id, token_hash, nickname, created_at FROM participants WHERE session_id=?`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Participant
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.ID, &p.SessionID, &p.TokenHash, &p.Nickname, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &p)
	}
	return out, rows.Err()
}

// InsertResponse stores a submission.
func (s *Store) InsertResponse(ctx context.Context, r *Response) error {
	if r.ID == "" {
		r.ID = NewID()
	}
	if r.CreatedAt == 0 {
		r.CreatedAt = Now()
	}
	_, err := s.exec(ctx, `INSERT INTO responses (id, session_id, slide_id, participant_id, payload, created_at) VALUES (?,?,?,?,?,?)`,
		r.ID, r.SessionID, r.SlideID, r.ParticipantID, string(r.Payload), r.CreatedAt)
	return err
}

// DeleteResponsesFor removes a participant's earlier answers to a slide (vote change).
func (s *Store) DeleteResponsesFor(ctx context.Context, sessionID, slideID, participantID string) error {
	_, err := s.exec(ctx, `DELETE FROM responses WHERE session_id=? AND slide_id=? AND participant_id=?`, sessionID, slideID, participantID)
	return err
}

// ClearSlideResponses resets results for one slide.
func (s *Store) ClearSlideResponses(ctx context.Context, sessionID, slideID string) error {
	_, err := s.exec(ctx, `DELETE FROM responses WHERE session_id=? AND slide_id=?`, sessionID, slideID)
	return err
}

// Responses returns all responses of a session (optionally one slide), oldest first.
func (s *Store) Responses(ctx context.Context, sessionID, slideID string) ([]*Response, error) {
	q := `SELECT id, session_id, slide_id, participant_id, payload, created_at FROM responses WHERE session_id=?`
	args := []any{sessionID}
	if slideID != "" {
		q += ` AND slide_id=?`
		args = append(args, slideID)
	}
	q += ` ORDER BY created_at`
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Response{}
	for rows.Next() {
		var r Response
		var p string
		if err := rows.Scan(&r.ID, &r.SessionID, &r.SlideID, &r.ParticipantID, &p, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Payload = json.RawMessage(p)
		out = append(out, &r)
	}
	return out, rows.Err()
}

// CountResponses returns the total number of responses stored.
func (s *Store) CountResponses(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM responses`).Scan(&n)
	return n, err
}

// InsertQuestion stores a Q&A question.
func (s *Store) InsertQuestion(ctx context.Context, q *Question) error {
	if q.ID == "" {
		q.ID = NewID()
	}
	q.CreatedAt = Now()
	_, err := s.exec(ctx, `INSERT INTO questions (id, session_id, slide_id, participant_id, body, status, upvotes, created_at, answered_at) VALUES (?,?,?,?,?,?,0,?,0)`,
		q.ID, q.SessionID, q.SlideID, q.ParticipantID, q.Text, q.Status, q.CreatedAt)
	return err
}

// Questions lists questions of a session.
func (s *Store) Questions(ctx context.Context, sessionID string) ([]*Question, error) {
	rows, err := s.query(ctx, `SELECT id, session_id, slide_id, participant_id, body, status, upvotes, created_at, answered_at FROM questions WHERE session_id=? ORDER BY created_at`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Question{}
	for rows.Next() {
		var q Question
		if err := rows.Scan(&q.ID, &q.SessionID, &q.SlideID, &q.ParticipantID, &q.Text, &q.Status, &q.Upvotes, &q.CreatedAt, &q.AnsweredAt); err != nil {
			return nil, err
		}
		out = append(out, &q)
	}
	return out, rows.Err()
}

// SetQuestionStatus moderates a question.
func (s *Store) SetQuestionStatus(ctx context.Context, sessionID, id, status string) error {
	var answered int64
	if status == "answered" {
		answered = Now()
	}
	res, err := s.exec(ctx, `UPDATE questions SET status=?, answered_at=? WHERE id=? AND session_id=?`, status, answered, id, sessionID)
	if err != nil {
		return err
	}
	return mustAffect(res)
}

// UpvoteQuestion records one upvote per participant. Returns ErrConflict on a repeat vote.
func (s *Store) UpvoteQuestion(ctx context.Context, questionID, participantID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO question_votes (question_id, participant_id, created_at) VALUES (?,?,?)`), questionID, participantID, Now()); err != nil {
		return mapErr(err)
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE questions SET upvotes=upvotes+1 WHERE id=?`), questionID); err != nil {
		return err
	}
	return tx.Commit()
}

// VotedQuestions returns question IDs a participant has upvoted in a session.
func (s *Store) VotedQuestions(ctx context.Context, sessionID, participantID string) (map[string]bool, error) {
	rows, err := s.query(ctx, `SELECT v.question_id FROM question_votes v JOIN questions q ON q.id=v.question_id WHERE q.session_id=? AND v.participant_id=?`, sessionID, participantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// PurgeEndedSessions deletes ended sessions (and all their audience data)
// that ended before the cutoff. Returns the number of sessions removed.
func (s *Store) PurgeEndedSessions(ctx context.Context, endedBefore int64) (int64, error) {
	rows, err := s.query(ctx, `SELECT id FROM live_sessions WHERE status='ended' AND ended_at > 0 AND ended_at < ?`, endedBefore)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := s.DeleteLiveSession(ctx, id); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

// DeleteLiveSession removes one session and all of its audience data.
func (s *Store) DeleteLiveSession(ctx context.Context, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM question_votes WHERE question_id IN (SELECT id FROM questions WHERE session_id=?)`,
		`DELETE FROM questions WHERE session_id=?`,
		`DELETE FROM responses WHERE session_id=?`,
		`DELETE FROM participants WHERE session_id=?`,
	} {
		if _, err := tx.ExecContext(ctx, s.q(q), id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, s.q(`DELETE FROM live_sessions WHERE id=?`), id)
	if err != nil {
		return err
	}
	if err := mustAffect(res); err != nil {
		return err
	}
	return tx.Commit()
}
