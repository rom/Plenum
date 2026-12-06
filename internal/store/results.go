package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/rom/plenum/internal/model"
)

// Response is a participant's current answer to a choice/scale/ranking/quiz
// slide in a given round.
type Response struct {
	PresentationID string       `json:"-"`
	SlideID        string       `json:"slide_id"`
	Round          int          `json:"round"`
	ParticipantID  string       `json:"participant_id"`
	Answer         model.Answer `json:"answer"`
	Score          int          `json:"score"`
	CreatedAt      int64        `json:"created_at"`
}

// Entry is a single word-cloud word or open-text answer, a quadrant
// brainstorming note or a prediction reflection.
type Entry struct {
	ID             string `json:"id"`
	PresentationID string `json:"-"`
	SlideID        string `json:"slide_id"`
	Round          int    `json:"round"`
	ParticipantID  string `json:"-"`
	Body           string `json:"body"`
	Status         string `json:"status"`
	CreatedAt      int64  `json:"created_at"`
	// Tag is the area id of a quadrant brainstorming note ("" otherwise).
	Tag string `json:"tag,omitempty"`
}

// entryTagMigration (schema version 19; 14-18 belong to parallel v0.7
// work and are ordered before it when merged) adds the area of quadrant
// brainstorming notes to text entries.
var entryTagMigration = []string{
	`ALTER TABLE text_entries ADD COLUMN tag {KEY} NOT NULL DEFAULT ''`,
}

// participantAvatarMigration (migration 28) stores the avatar a quiz
// participant picked ("Ask for an avatar", a library avatar id).
var participantAvatarMigration = []string{
	`ALTER TABLE participants ADD COLUMN avatar {KEY} NOT NULL DEFAULT ''`,
}

// Entry and question statuses.
const (
	StatusVisible  = "visible"
	StatusPending  = "pending"
	StatusHidden   = "hidden"
	StatusAnswered = "answered"
)

// Participant is an anonymous audience member of one presentation.
type Participant struct {
	PresentationID string
	ID             string
	Nickname       string
	CreatedAt      int64
	// Avatar is the library avatar the participant picked ("" none).
	Avatar string
}

// Question is a Q&A question.
type Question struct {
	ID             string `json:"id"`
	PresentationID string `json:"-"`
	ParticipantID  string `json:"-"`
	Nickname       string `json:"nickname,omitempty"`
	Body           string `json:"body"`
	Status         string `json:"status"`
	CreatedAt      int64  `json:"created_at"`
	// Moderation (see qa.go): the user the question is assigned to, the
	// follow-up status ("" = derived from Status), and the primary
	// question it was merged into with the time of the merge.
	Assignee   string `json:"assignee,omitempty"`
	Followup   string `json:"followup,omitempty"`
	MergedInto string `json:"merged_into,omitempty"`
	MergedAt   int64  `json:"merged_at,omitempty"`
}

// QAVote is an upvote.
type QAVote struct {
	QuestionID     string
	ParticipantID  string
	PresentationID string
}

// Op is a write that can be batched into one transaction.
type Op interface {
	apply(ctx context.Context, tx *sql.Tx, d dialect) error
}

// PutResponse upserts a response.
type PutResponse struct{ R Response }

func (o PutResponse) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	ans, err := json.Marshal(o.R.Answer)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, d.rebind(d.upsert("responses",
		[]string{"presentation_id", "slide_id", "round", "participant_id", "answer", "score", "created_at"},
		[]string{"presentation_id", "slide_id", "round", "participant_id"},
		[]string{"answer", "score", "created_at"})),
		o.R.PresentationID, o.R.SlideID, o.R.Round, o.R.ParticipantID, string(ans), o.R.Score, o.R.CreatedAt)
	return err
}

// PutEntry inserts or updates (status) a text entry.
type PutEntry struct{ E Entry }

func (o PutEntry) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	e := o.E
	_, err := tx.ExecContext(ctx, d.rebind(d.upsert("text_entries",
		[]string{"id", "presentation_id", "slide_id", "round", "participant_id", "body", "status", "created_at", "tag"},
		[]string{"id"}, []string{"status"})),
		e.ID, e.PresentationID, e.SlideID, e.Round, e.ParticipantID, e.Body, e.Status, e.CreatedAt, e.Tag)
	return err
}

// PutParticipant upserts a participant (nickname and avatar changes).
type PutParticipant struct{ P Participant }

func (o PutParticipant) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	p := o.P
	_, err := tx.ExecContext(ctx, d.rebind(d.upsert("participants",
		[]string{"presentation_id", "id", "nickname", "created_at", "avatar"},
		[]string{"presentation_id", "id"}, []string{"nickname", "avatar"})),
		p.PresentationID, p.ID, p.Nickname, p.CreatedAt, p.Avatar)
	return err
}

// PutQuestion upserts a Q&A question (status and moderation changes).
type PutQuestion struct{ Q Question }

func (o PutQuestion) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	q := o.Q
	_, err := tx.ExecContext(ctx, d.rebind(d.upsert("qa_questions",
		[]string{"id", "presentation_id", "participant_id", "nickname", "body", "status", "created_at", "assignee", "followup", "merged_into", "merged_at"},
		[]string{"id"}, []string{"status", "assignee", "followup", "merged_into", "merged_at"})),
		q.ID, q.PresentationID, q.ParticipantID, q.Nickname, q.Body, q.Status, q.CreatedAt, q.Assignee, q.Followup, q.MergedInto, q.MergedAt)
	return err
}

// DeleteQuestion removes a question with its votes, replies and labels.
type DeleteQuestion struct{ ID string }

func (o DeleteQuestion) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	for _, t := range questionChildren {
		if _, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM `+t+` WHERE question_id=?`), o.ID); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM qa_questions WHERE id=?`), o.ID)
	return err
}

// SetVote adds (On) or removes an upvote.
type SetVote struct {
	V  QAVote
	On bool
}

func (o SetVote) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	if o.On {
		_, err := tx.ExecContext(ctx, d.rebind(d.insertIgnore("qa_votes", []string{"question_id", "participant_id", "presentation_id"})),
			o.V.QuestionID, o.V.ParticipantID, o.V.PresentationID)
		return err
	}
	_, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM qa_votes WHERE question_id=? AND participant_id=?`), o.V.QuestionID, o.V.ParticipantID)
	return err
}

// Apply executes ops in a single transaction. If the batch fails, each op is
// retried in its own transaction so that one bad row cannot lose a whole
// batch; the returned error reports how many ops ultimately failed.
func (s *Store) Apply(ctx context.Context, ops []Op) error {
	if len(ops) == 0 {
		return nil
	}
	if err := s.applyTx(ctx, ops); err == nil {
		return nil
	}
	var failed []int
	var last error
	for i, op := range ops {
		if err := s.applyTx(ctx, []Op{op}); err != nil {
			failed = append(failed, i)
			last = err
		}
	}
	if len(failed) > 0 {
		return &ApplyError{Failed: failed, Total: len(ops), Err: last}
	}
	return nil
}

func (s *Store) applyTx(ctx context.Context, ops []Op) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, op := range ops {
		if err := op.apply(ctx, tx, s.d); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// Results bundles all stored participant data of a presentation.
type Results struct {
	Responses    []Response
	Entries      []Entry
	Participants []Participant
	Questions    []Question
	Votes        []QAVote
	// Q&A moderation (see qa.go).
	Replies    []QAReply
	Labels     []QALabel
	LabelLinks []QALabelLink
	// Keys are the idempotency keys of stored answers (answer_keys).
	Keys []AnswerKey
	// Countdowns are the starts of per-participant countdowns
	// (countdown_starts).
	Countdowns []CountdownStart
}

// LoadResponses loads the stored answers (not text entries) of a
// presentation.
func (s *Store) LoadResponses(ctx context.Context, pid string) ([]Response, error) {
	rows, err := s.query(ctx, `SELECT slide_id,round,participant_id,answer,score,created_at FROM responses WHERE presentation_id=? ORDER BY created_at, participant_id`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Response
	for rows.Next() {
		x := Response{PresentationID: pid}
		var ans string
		if err := rows.Scan(&x.SlideID, &x.Round, &x.ParticipantID, &ans, &x.Score, &x.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(ans), &x.Answer); err != nil {
			continue // skip corrupt row rather than failing the session
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// LoadResults loads all participant data of a presentation.
func (s *Store) LoadResults(ctx context.Context, pid string) (*Results, error) {
	resp, err := s.LoadResponses(ctx, pid)
	if err != nil {
		return nil, err
	}
	r := &Results{Responses: resp}
	rows, err := s.query(ctx, `SELECT id,slide_id,round,participant_id,body,status,created_at,tag FROM text_entries WHERE presentation_id=? ORDER BY created_at, id`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		e := Entry{PresentationID: pid}
		if err := rows.Scan(&e.ID, &e.SlideID, &e.Round, &e.ParticipantID, &e.Body, &e.Status, &e.CreatedAt, &e.Tag); err != nil {
			rows.Close()
			return nil, err
		}
		r.Entries = append(r.Entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.query(ctx, `SELECT id,nickname,created_at,avatar FROM participants WHERE presentation_id=? ORDER BY created_at, id`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		p := Participant{PresentationID: pid}
		if err := rows.Scan(&p.ID, &p.Nickname, &p.CreatedAt, &p.Avatar); err != nil {
			rows.Close()
			return nil, err
		}
		r.Participants = append(r.Participants, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.query(ctx, `SELECT id,participant_id,nickname,body,status,created_at,assignee,followup,merged_into,merged_at FROM qa_questions WHERE presentation_id=? ORDER BY created_at, id`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		q := Question{PresentationID: pid}
		if err := rows.Scan(&q.ID, &q.ParticipantID, &q.Nickname, &q.Body, &q.Status, &q.CreatedAt, &q.Assignee, &q.Followup, &q.MergedInto, &q.MergedAt); err != nil {
			rows.Close()
			return nil, err
		}
		r.Questions = append(r.Questions, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.query(ctx, `SELECT question_id,participant_id FROM qa_votes WHERE presentation_id=? ORDER BY question_id, participant_id`, pid)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		v := QAVote{PresentationID: pid}
		if err := rows.Scan(&v.QuestionID, &v.ParticipantID); err != nil {
			rows.Close()
			return nil, err
		}
		r.Votes = append(r.Votes, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if r.Keys, err = s.loadAnswerKeys(ctx, pid); err != nil {
		return nil, err
	}
	if r.Countdowns, err = s.loadCountdownStarts(ctx, pid); err != nil {
		return nil, err
	}
	if err := s.loadQA(ctx, pid, r); err != nil {
		return nil, err
	}
	return r, nil
}

// PurgeBefore deletes participant data created before cutoff (Unix ms) and
// returns the number of rows removed. Used by the retention job.
func (s *Store) PurgeBefore(ctx context.Context, cutoff int64) (int64, error) {
	var total int64
	stmts := []string{
		`DELETE FROM responses WHERE created_at<?`,
		`DELETE FROM answer_keys WHERE created_at<?`,
		`DELETE FROM countdown_starts WHERE started_at<?`,
		`DELETE FROM text_entries WHERE created_at<?`,
	}
	// Votes, replies and labels of the questions that go (see qa.go).
	stmts = append(stmts, s.purgeChildren(func(string) string { return "" })...)
	stmts = append(stmts,
		`DELETE FROM qa_questions WHERE created_at<?`,
		`DELETE FROM participants WHERE created_at<?`,
		// Sessions that ended before the cutoff have no answers left.
		`DELETE FROM presentation_sessions WHERE ended_at>0 AND ended_at<?`,
		`DELETE FROM participant_sso WHERE created_at<?`,
		`DELETE FROM lti_learners WHERE created_at<?`,
	)
	// Frozen result snapshots built from answers older than the cutoff.
	res, err := s.exec(ctx, eraseSnapshotsSQL+` AND data_since>0 AND data_since<?`, "", s.ms(), cutoff)
	if err != nil {
		return 0, err
	}
	total, _ = res.RowsAffected()
	for _, q := range stmts {
		res, err := s.exec(ctx, q, cutoff)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// Counts summarises table sizes for the overview API.
type Counts struct {
	Users         int `json:"users"`
	Presentations int `json:"presentations"`
	Responses     int `json:"responses"`
	Entries       int `json:"entries"`
	Questions     int `json:"questions"`
	Participants  int `json:"participants"`
	Media         int `json:"media"`
	AuditEvents   int `json:"audit_events"`
}

// Count returns row counts of the main tables.
func (s *Store) Count(ctx context.Context) (Counts, error) {
	var c Counts
	targets := []struct {
		table string
		dst   *int
	}{
		{"users", &c.Users}, {"presentations", &c.Presentations}, {"responses", &c.Responses},
		{"text_entries", &c.Entries}, {"qa_questions", &c.Questions}, {"participants", &c.Participants},
		{"media", &c.Media}, {"audit_log", &c.AuditEvents},
	}
	for _, t := range targets {
		if err := s.queryRow(ctx, `SELECT COUNT(*) FROM `+t.table).Scan(t.dst); err != nil {
			return c, err
		}
	}
	return c, nil
}
