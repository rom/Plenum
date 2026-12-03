package store

import (
	"context"
	"database/sql"
)

// Q&A moderation data (see internal/live/qa.go): per-question assignment,
// follow-up status and merge pointer (new columns of qa_questions), written
// replies, and per-presentation labels with their links to questions.
//
// Everything is plain portable SQL: VARCHAR keys with empty-string defaults rather
// than NULLs, no enums, no JSON columns, and child rows in their own
// tables so they can be deleted with the question.
var qaModerationMigration = []string{
	`ALTER TABLE qa_questions ADD COLUMN assignee {KEY} NOT NULL DEFAULT ''`,
	`ALTER TABLE qa_questions ADD COLUMN followup {KEY} NOT NULL DEFAULT ''`,
	`ALTER TABLE qa_questions ADD COLUMN merged_into {KEY} NOT NULL DEFAULT ''`,
	`ALTER TABLE qa_questions ADD COLUMN merged_at {BIGINT} NOT NULL DEFAULT 0`,
	`CREATE TABLE qa_replies (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		question_id {KEY} NOT NULL,
		author_id {KEY} NOT NULL,
		author_name {TEXT} NOT NULL,
		body {TEXT} NOT NULL,
		visibility {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX qa_replies_pres ON qa_replies (presentation_id)`,
	`CREATE INDEX qa_replies_question ON qa_replies (question_id)`,
	`CREATE TABLE qa_labels (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		name {TEXT} NOT NULL,
		color {KEY} NOT NULL,
		position {INT} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX qa_labels_pres ON qa_labels (presentation_id)`,
	`CREATE TABLE qa_question_labels (
		question_id {KEY} NOT NULL,
		label_id {KEY} NOT NULL,
		presentation_id {KEY} NOT NULL,
		PRIMARY KEY (question_id, label_id)
	){TABLEOPTS}`,
	`CREATE INDEX qa_question_labels_pres ON qa_question_labels (presentation_id)`,
}

// QAReply is a written answer (public) or a moderator note (private).
type QAReply struct {
	ID             string `json:"id"`
	PresentationID string `json:"-"`
	QuestionID     string `json:"question_id"`
	AuthorID       string `json:"author_id"`
	AuthorName     string `json:"author_name"`
	Body           string `json:"body"`
	Visibility     string `json:"visibility"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
}

// QALabel is a per-presentation label ("management", "security").
type QALabel struct {
	ID             string `json:"id"`
	PresentationID string `json:"-"`
	Name           string `json:"name"`
	Color          string `json:"color"`
	Position       int    `json:"position"`
	CreatedAt      int64  `json:"created_at"`
}

// QALabelLink attaches a label to a question.
type QALabelLink struct {
	QuestionID string
	LabelID    string
}

// PutQAReply inserts or updates a reply.
type PutQAReply struct{ R QAReply }

func (o PutQAReply) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	r := o.R
	_, err := tx.ExecContext(ctx, d.rebind(d.upsert("qa_replies",
		[]string{"id", "presentation_id", "question_id", "author_id", "author_name", "body", "visibility", "created_at", "updated_at"},
		[]string{"id"}, []string{"body", "visibility", "updated_at"})),
		r.ID, r.PresentationID, r.QuestionID, r.AuthorID, r.AuthorName, r.Body, r.Visibility, r.CreatedAt, r.UpdatedAt)
	return err
}

// DeleteQAReply removes one reply.
type DeleteQAReply struct{ ID string }

func (o DeleteQAReply) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	_, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM qa_replies WHERE id=?`), o.ID)
	return err
}

// PutQALabel inserts or updates a label.
type PutQALabel struct{ L QALabel }

func (o PutQALabel) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	l := o.L
	_, err := tx.ExecContext(ctx, d.rebind(d.upsert("qa_labels",
		[]string{"id", "presentation_id", "name", "color", "position", "created_at"},
		[]string{"id"}, []string{"name", "color", "position"})),
		l.ID, l.PresentationID, l.Name, l.Color, l.Position, l.CreatedAt)
	return err
}

// DeleteQALabel removes a label and detaches it from every question.
type DeleteQALabel struct{ ID string }

func (o DeleteQALabel) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	if _, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM qa_question_labels WHERE label_id=?`), o.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM qa_labels WHERE id=?`), o.ID)
	return err
}

// SetQuestionLabels replaces the labels of a question.
type SetQuestionLabels struct {
	PresentationID string
	QuestionID     string
	Labels         []string
}

func (o SetQuestionLabels) apply(ctx context.Context, tx *sql.Tx, d dialect) error {
	if _, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM qa_question_labels WHERE question_id=?`), o.QuestionID); err != nil {
		return err
	}
	for _, l := range o.Labels {
		if _, err := tx.ExecContext(ctx, d.rebind(d.insertIgnore("qa_question_labels", []string{"question_id", "label_id", "presentation_id"})),
			o.QuestionID, l, o.PresentationID); err != nil {
			return err
		}
	}
	return nil
}

// loadQA adds replies, labels and label links to r.
func (s *Store) loadQA(ctx context.Context, pid string, r *Results) error {
	rows, err := s.query(ctx, `SELECT id,question_id,author_id,author_name,body,visibility,created_at,updated_at FROM qa_replies WHERE presentation_id=? ORDER BY created_at, id`, pid)
	if err != nil {
		return err
	}
	for rows.Next() {
		x := QAReply{PresentationID: pid}
		if err := rows.Scan(&x.ID, &x.QuestionID, &x.AuthorID, &x.AuthorName, &x.Body, &x.Visibility, &x.CreatedAt, &x.UpdatedAt); err != nil {
			rows.Close()
			return err
		}
		r.Replies = append(r.Replies, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.query(ctx, `SELECT id,name,color,position,created_at FROM qa_labels WHERE presentation_id=? ORDER BY position, created_at, id`, pid)
	if err != nil {
		return err
	}
	for rows.Next() {
		l := QALabel{PresentationID: pid}
		if err := rows.Scan(&l.ID, &l.Name, &l.Color, &l.Position, &l.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		r.Labels = append(r.Labels, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.query(ctx, `SELECT question_id,label_id FROM qa_question_labels WHERE presentation_id=? ORDER BY question_id, label_id`, pid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l QALabelLink
		if err := rows.Scan(&l.QuestionID, &l.LabelID); err != nil {
			return err
		}
		r.LabelLinks = append(r.LabelLinks, l)
	}
	return rows.Err()
}

// questionChildren are the tables whose rows belong to a question.
var questionChildren = []string{"qa_votes", "qa_replies", "qa_question_labels"}

// purgeChildren returns statements deleting the child rows of questions
// created before a cutoff that match where (a condition on the question
// table, aliased q in the MySQL form). The single argument is the cutoff,
// followed by the arguments of where.
func (s *Store) purgeChildren(where func(col string) string) []string {
	out := make([]string, 0, len(questionChildren))
	for _, t := range questionChildren {
		if s.d.name == "mysql" {
			// MySQL refuses some subqueries on a table it deletes from in
			// a join; a multi-table delete is portable across versions.
			out = append(out, `DELETE c FROM `+t+` c JOIN qa_questions q ON q.id=c.question_id WHERE q.created_at<?`+where("q.presentation_id"))
			continue
		}
		out = append(out, `DELETE FROM `+t+` WHERE question_id IN (SELECT id FROM qa_questions WHERE created_at<?`+where("presentation_id")+`)`)
	}
	return out
}
