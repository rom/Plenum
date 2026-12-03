package store

// Scheduled and recurring sessions (migration 17, see docs/ARCHITECTURE.md
// "Scheduled sessions").
//
// A presentation has at most one schedule: a definition (JSON, see
// internal/schedule) with a version that increases with every edit. Its
// occurrences are rows keyed by (schedule_id, okey), where okey is the
// nominal start in Unix ms (or, for a start relative to another
// presentation's session end, minus the schedule version). Every node's
// scheduler inserts the occurrences it computes with INSERT … ON CONFLICT
// DO NOTHING (INSERT IGNORE on MySQL), so restarts, clock skew and several
// nodes can never create an occurrence twice. Status changes are
// conditional updates from the expected status: exactly one node wins
// each transition.
//
// Recipients of reminders are kept in their own table and are never linked
// to answers or participants.

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/rom/plenum/internal/model"
)

var schedulesMigration = []string{
	`CREATE TABLE schedules (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		spec {DOC} NOT NULL,
		version {BIGINT} NOT NULL,
		paused {BOOL} NOT NULL,
		anchor_presentation {KEY} NOT NULL,
		created_by {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX schedules_presentation ON schedules (presentation_id)`,
	`CREATE INDEX schedules_anchor ON schedules (anchor_presentation)`,
	`CREATE TABLE schedule_occurrences (
		id {KEY} PRIMARY KEY,
		schedule_id {KEY} NOT NULL,
		presentation_id {KEY} NOT NULL,
		okey {BIGINT} NOT NULL,
		version {BIGINT} NOT NULL,
		starts_at {BIGINT} NOT NULL,
		ends_at {BIGINT} NOT NULL,
		remind_at {BIGINT} NOT NULL,
		status {KEY} NOT NULL,
		claimed_by {KEY} NOT NULL,
		claimed_at {BIGINT} NOT NULL,
		session_id {KEY} NOT NULL,
		reminded_at {BIGINT} NOT NULL,
		opened_at {BIGINT} NOT NULL,
		closed_at {BIGINT} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX schedule_occurrences_key ON schedule_occurrences (schedule_id, okey)`,
	`CREATE INDEX schedule_occurrences_due ON schedule_occurrences (status, starts_at)`,
	`CREATE INDEX schedule_occurrences_pres ON schedule_occurrences (presentation_id, starts_at)`,
	`CREATE TABLE schedule_recipients (
		id {KEY} PRIMARY KEY,
		schedule_id {KEY} NOT NULL,
		presentation_id {KEY} NOT NULL,
		email {EMAIL} NOT NULL,
		lang {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		invited_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE UNIQUE INDEX schedule_recipients_email ON schedule_recipients (schedule_id, email)`,
}

// Occurrence statuses.
const (
	OccScheduled = "scheduled" // waiting for its start
	OccOpening   = "opening"   // claimed by a node that is opening it
	OccOpen      = "open"      // its session runs
	OccClosed    = "closed"    // its session ended
	OccSkipped   = "skipped"   // skipped by a presenter (can be restored)
	OccMissed    = "missed"    // its start passed while nothing could open it
)

// MaxScheduleRecipients bounds the reminder recipients of one schedule.
const MaxScheduleRecipients = 500

// ErrTooManyRecipients is returned by AddScheduleRecipient at the limit.
var ErrTooManyRecipients = errors.New("too many recipients")

// Schedule is a stored schedule definition.
type Schedule struct {
	ID             string `json:"id"`
	PresentationID string `json:"presentation_id"`
	// Spec is the JSON definition (schedule.Spec).
	Spec    string `json:"-"`
	Version int64  `json:"version"`
	Paused  bool   `json:"paused"`
	// AnchorPresentation is the presentation a relative start depends on.
	AnchorPresentation string `json:"anchor_presentation,omitempty"`
	CreatedBy          string `json:"-"`
	CreatedAt          int64  `json:"created_at"`
	// UpdatedAt is when this version was saved: no occurrence before it
	// is created.
	UpdatedAt int64 `json:"updated_at"`
}

// Occurrence is one planned run of a schedule.
type Occurrence struct {
	ID             string `json:"id"`
	ScheduleID     string `json:"-"`
	PresentationID string `json:"presentation_id"`
	Key            int64  `json:"key"`
	Version        int64  `json:"-"`
	StartsAt       int64  `json:"starts_at"`
	EndsAt         int64  `json:"ends_at"`
	RemindAt       int64  `json:"-"`
	Status         string `json:"status"`
	ClaimedBy      string `json:"-"`
	ClaimedAt      int64  `json:"-"`
	// SessionID is the session (run) of the occurrence once it opened.
	SessionID  string `json:"session_id,omitempty"`
	RemindedAt int64  `json:"reminded_at,omitempty"`
	OpenedAt   int64  `json:"opened_at,omitempty"`
	ClosedAt   int64  `json:"closed_at,omitempty"`
	CreatedAt  int64  `json:"-"`
}

// ScheduleRecipient is an address that gets invitations and reminders.
type ScheduleRecipient struct {
	ID             string `json:"id"`
	ScheduleID     string `json:"-"`
	PresentationID string `json:"-"`
	Email          string `json:"email"`
	Lang           string `json:"lang"`
	CreatedAt      int64  `json:"created_at"`
	InvitedAt      int64  `json:"invited_at,omitempty"`
}

const scheduleCols = `id,presentation_id,spec,version,paused,anchor_presentation,created_by,created_at,updated_at`

func scanSchedule(sc interface{ Scan(...any) error }) (*Schedule, error) {
	var x Schedule
	var paused int
	if err := sc.Scan(&x.ID, &x.PresentationID, &x.Spec, &x.Version, &paused, &x.AnchorPresentation, &x.CreatedBy, &x.CreatedAt, &x.UpdatedAt); err != nil {
		return nil, err
	}
	x.Paused = paused != 0
	return &x, nil
}

// ScheduleOf returns the schedule of a presentation (ErrNotFound if none).
func (s *Store) ScheduleOf(ctx context.Context, presID string) (*Schedule, error) {
	x, err := scanSchedule(s.queryRow(ctx, `SELECT `+scheduleCols+` FROM schedules WHERE presentation_id=?`, presID))
	return x, notFound(err)
}

// ListSchedules returns every schedule (the scheduler's work list).
func (s *Store) ListSchedules(ctx context.Context) ([]*Schedule, error) {
	rows, err := s.query(ctx, `SELECT `+scheduleCols+` FROM schedules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Schedule
	for rows.Next() {
		x, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SaveSchedule creates the schedule of x.PresentationID or replaces its
// definition, increasing the version. Occurrences of older versions that
// have not opened yet are deleted (the scheduler recreates what the new
// definition still wants); opened, closed, skipped and missed ones stay as
// history. Paused is kept on update. x is filled with the stored row.
func (s *Store) SaveSchedule(ctx context.Context, x *Schedule) error {
	now := s.ms()
	for attempt := 0; attempt < 3; attempt++ {
		cur, err := s.ScheduleOf(ctx, x.PresentationID)
		switch {
		case err == nil:
			if _, err := s.exec(ctx, `UPDATE schedules SET spec=?, version=version+1, anchor_presentation=?, updated_at=? WHERE id=?`,
				x.Spec, x.AnchorPresentation, now, cur.ID); err != nil {
				return err
			}
			got, err := s.ScheduleOf(ctx, x.PresentationID)
			if err != nil {
				return err
			}
			*x = *got
			_, err = s.exec(ctx, `DELETE FROM schedule_occurrences WHERE schedule_id=? AND status=? AND version<>?`, x.ID, OccScheduled, x.Version)
			return err
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if x.ID == "" {
			x.ID = model.NewID()
		}
		x.Version, x.CreatedAt, x.UpdatedAt = 1, now, now
		_, err = s.exec(ctx, `INSERT INTO schedules (`+scheduleCols+`) VALUES (?,?,?,?,?,?,?,?,?)`,
			x.ID, x.PresentationID, x.Spec, x.Version, b2i(x.Paused), x.AnchorPresentation, x.CreatedBy, x.CreatedAt, x.UpdatedAt)
		if err == nil || !s.d.isUniqueViolation(err) {
			return err
		}
		x.ID = "" // somebody created it first: update theirs
	}
	return ErrConflict
}

// SetSchedulePaused pauses or resumes a schedule.
func (s *Store) SetSchedulePaused(ctx context.Context, id string, paused bool) error {
	if _, err := s.exec(ctx, `UPDATE schedules SET paused=? WHERE id=?`, b2i(paused), id); err != nil {
		return err
	}
	var one int
	return notFound(s.queryRow(ctx, `SELECT 1 FROM schedules WHERE id=?`, id).Scan(&one))
}

// DeleteSchedule removes the schedule of a presentation with its
// occurrences and recipients. Sessions that occurrences opened stay.
func (s *Store) DeleteSchedule(ctx context.Context, presID string) error {
	for _, q := range []string{
		`DELETE FROM schedule_recipients WHERE presentation_id=?`,
		`DELETE FROM schedule_occurrences WHERE presentation_id=?`,
	} {
		if _, err := s.exec(ctx, q, presID); err != nil {
			return err
		}
	}
	return affected(s.exec(ctx, `DELETE FROM schedules WHERE presentation_id=?`, presID))
}

// deleteSchedule is DeleteSchedule for DeletePresentation (no schedule is
// fine).
func (s *Store) deleteSchedule(ctx context.Context, presID string) error {
	if err := s.DeleteSchedule(ctx, presID); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

const occCols = `id,schedule_id,presentation_id,okey,version,starts_at,ends_at,remind_at,status,claimed_by,claimed_at,session_id,reminded_at,opened_at,closed_at,created_at`

func scanOccurrences(rows *sql.Rows, err error) ([]Occurrence, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Occurrence
	for rows.Next() {
		var o Occurrence
		if err := rows.Scan(&o.ID, &o.ScheduleID, &o.PresentationID, &o.Key, &o.Version, &o.StartsAt, &o.EndsAt, &o.RemindAt, &o.Status,
			&o.ClaimedBy, &o.ClaimedAt, &o.SessionID, &o.RemindedAt, &o.OpenedAt, &o.ClosedAt, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// InsertOccurrence stores an occurrence unless one with the same schedule
// and key exists, and reports whether it was created. It is the only way
// occurrences come into being.
func (s *Store) InsertOccurrence(ctx context.Context, o *Occurrence) (bool, error) {
	if o.ID == "" {
		o.ID = model.NewID()
	}
	if o.Status == "" {
		o.Status = OccScheduled
	}
	o.CreatedAt = s.ms()
	q := s.d.insertIgnore("schedule_occurrences", strings.Split(occCols, ","))
	res, err := s.exec(ctx, q, o.ID, o.ScheduleID, o.PresentationID, o.Key, o.Version, o.StartsAt, o.EndsAt, o.RemindAt, o.Status,
		o.ClaimedBy, o.ClaimedAt, o.SessionID, o.RemindedAt, o.OpenedAt, o.ClosedAt, o.CreatedAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// GetOccurrence returns an occurrence of a schedule by key.
func (s *Store) GetOccurrence(ctx context.Context, scheduleID string, key int64) (*Occurrence, error) {
	list, err := scanOccurrences(s.query(ctx, `SELECT `+occCols+` FROM schedule_occurrences WHERE schedule_id=? AND okey=?`, scheduleID, key))
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// OccurrencesOf lists the occurrences of a schedule that start in
// [from, to), oldest first, at most limit.
func (s *Store) OccurrencesOf(ctx context.Context, scheduleID string, from, to int64, limit int) ([]Occurrence, error) {
	return scanOccurrences(s.query(ctx, `SELECT `+occCols+` FROM schedule_occurrences
		WHERE schedule_id=? AND starts_at>=? AND starts_at<? ORDER BY starts_at, okey LIMIT `+itoa(max(limit, 1)), scheduleID, from, to))
}

// RecentOccurrences lists the latest occurrences of a schedule that
// started before now, newest first.
func (s *Store) RecentOccurrences(ctx context.Context, scheduleID string, before int64, limit int) ([]Occurrence, error) {
	return scanOccurrences(s.query(ctx, `SELECT `+occCols+` FROM schedule_occurrences
		WHERE schedule_id=? AND starts_at<? ORDER BY starts_at DESC, okey DESC LIMIT `+itoa(max(limit, 1)), scheduleID, before))
}

// OccurrencesWithStatus lists occurrences in one of the statuses that start
// at or before until, oldest first.
func (s *Store) OccurrencesWithStatus(ctx context.Context, until int64, limit int, statuses ...string) ([]Occurrence, error) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",")
	args := make([]any, 0, len(statuses)+1)
	for _, st := range statuses {
		args = append(args, st)
	}
	args = append(args, until)
	return scanOccurrences(s.query(ctx, `SELECT `+occCols+` FROM schedule_occurrences
		WHERE status IN (`+ph+`) AND starts_at<=? ORDER BY starts_at, id LIMIT `+itoa(max(limit, 1)), args...))
}

// CurrentOccurrences returns, per presentation in ids, the occurrence that
// is open or the next one that has not started (nothing for presentations
// without one; a paused schedule shows nothing).
func (s *Store) CurrentOccurrences(ctx context.Context, ids []string) (map[string]Occurrence, error) {
	out := map[string]Occurrence{}
	for len(ids) > 0 {
		n := min(len(ids), 200)
		chunk := ids[:n]
		ids = ids[n:]
		args := []any{OccScheduled, OccOpening, OccOpen}
		for _, id := range chunk {
			args = append(args, id)
		}
		list, err := scanOccurrences(s.query(ctx, `SELECT `+occCols+` FROM schedule_occurrences
			WHERE status IN (?,?,?) AND schedule_id IN (SELECT id FROM schedules WHERE paused=0) AND presentation_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")+`)
			ORDER BY starts_at, okey`, args...))
		if err != nil {
			return nil, err
		}
		for _, o := range list {
			cur, seen := out[o.PresentationID]
			// An open one wins over a later scheduled one.
			if !seen || (o.Status != OccScheduled && cur.Status == OccScheduled) {
				out[o.PresentationID] = o
			}
		}
	}
	return out, nil
}

// ClaimOccurrence lets node open an occurrence: it moves it from
// scheduled (or from opening, when the previous claim is older than
// staleBefore, i.e. its node died) to opening, but only while the schedule
// is not paused and still has the occurrence's version. It reports whether
// node won the claim.
func (s *Store) ClaimOccurrence(ctx context.Context, o *Occurrence, node string, now, staleBefore int64) (bool, error) {
	res, err := s.exec(ctx, `UPDATE schedule_occurrences SET status=?, claimed_by=?, claimed_at=?
		WHERE id=? AND (status=? OR (status=? AND claimed_at<?))
		AND version=(SELECT version FROM schedules WHERE id=? AND paused=0)`,
		OccOpening, node, now, o.ID, OccScheduled, OccOpening, staleBefore, o.ScheduleID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if n == 1 {
		o.Status, o.ClaimedBy, o.ClaimedAt = OccOpening, node, now
	}
	return n == 1, err
}

// MarkOccurrenceOpen records that the claimed occurrence's session runs.
func (s *Store) MarkOccurrenceOpen(ctx context.Context, id, node, sessionID string, now int64) (bool, error) {
	res, err := s.exec(ctx, `UPDATE schedule_occurrences SET status=?, session_id=?, opened_at=? WHERE id=? AND status=? AND claimed_by=?`,
		OccOpen, sessionID, now, id, OccOpening, node)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// MoveOccurrence changes the status of an occurrence from one status to
// another and reports whether it did (exactly one caller wins). Moving to
// closed records the closing time.
func (s *Store) MoveOccurrence(ctx context.Context, id, from, to string, now int64) (bool, error) {
	q := `UPDATE schedule_occurrences SET status=? WHERE id=? AND status=?`
	args := []any{to, id, from}
	if to == OccClosed {
		q = `UPDATE schedule_occurrences SET status=?, closed_at=? WHERE id=? AND status=?`
		args = []any{to, now, id, from}
	}
	res, err := s.exec(ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// DeleteStaleOccurrences removes occurrences of a schedule that were made
// for an older version and have not opened (left behind by a node that
// read the definition just before an edit).
func (s *Store) DeleteStaleOccurrences(ctx context.Context, scheduleID string, version int64) error {
	_, err := s.exec(ctx, `DELETE FROM schedule_occurrences WHERE schedule_id=? AND status=? AND version<>?`, scheduleID, OccScheduled, version)
	return err
}

// DueReminders lists scheduled occurrences whose reminder is due at now
// and that have not started.
func (s *Store) DueReminders(ctx context.Context, now int64, limit int) ([]Occurrence, error) {
	return scanOccurrences(s.query(ctx, `SELECT `+occCols+` FROM schedule_occurrences
		WHERE status=? AND reminded_at=0 AND remind_at>0 AND remind_at<=? AND starts_at>? ORDER BY remind_at, id LIMIT `+itoa(max(limit, 1)),
		OccScheduled, now, now))
}

// ClaimReminder marks the reminder of an occurrence as sent and reports
// whether this caller should send it.
func (s *Store) ClaimReminder(ctx context.Context, id string, now int64) (bool, error) {
	res, err := s.exec(ctx, `UPDATE schedule_occurrences SET reminded_at=? WHERE id=? AND reminded_at=0`, now, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ---- recipients ----

const recipientCols = `id,schedule_id,presentation_id,email,lang,created_at,invited_at`

// AddScheduleRecipient adds an address (lower-cased) and reports whether
// it is new.
func (s *Store) AddScheduleRecipient(ctx context.Context, r *ScheduleRecipient) (bool, error) {
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	var n int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM schedule_recipients WHERE schedule_id=?`, r.ScheduleID).Scan(&n); err != nil {
		return false, err
	}
	if n >= MaxScheduleRecipients {
		return false, ErrTooManyRecipients
	}
	if r.ID == "" {
		r.ID = model.NewID()
	}
	r.CreatedAt = s.ms()
	res, err := s.exec(ctx, s.d.insertIgnore("schedule_recipients", strings.Split(recipientCols, ",")),
		r.ID, r.ScheduleID, r.PresentationID, r.Email, r.Lang, r.CreatedAt, r.InvitedAt)
	if err != nil {
		return false, err
	}
	k, err := res.RowsAffected()
	return k == 1, err
}

// ScheduleRecipients lists the recipients of a schedule by address.
func (s *Store) ScheduleRecipients(ctx context.Context, scheduleID string) ([]ScheduleRecipient, error) {
	rows, err := s.query(ctx, `SELECT `+recipientCols+` FROM schedule_recipients WHERE schedule_id=? ORDER BY email`, scheduleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScheduleRecipient
	for rows.Next() {
		var r ScheduleRecipient
		if err := rows.Scan(&r.ID, &r.ScheduleID, &r.PresentationID, &r.Email, &r.Lang, &r.CreatedAt, &r.InvitedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ScheduleRecipient returns one recipient by id.
func (s *Store) ScheduleRecipient(ctx context.Context, id string) (*ScheduleRecipient, error) {
	var r ScheduleRecipient
	err := s.queryRow(ctx, `SELECT `+recipientCols+` FROM schedule_recipients WHERE id=?`, id).
		Scan(&r.ID, &r.ScheduleID, &r.PresentationID, &r.Email, &r.Lang, &r.CreatedAt, &r.InvitedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &r, nil
}

// DeleteScheduleRecipient removes a recipient of a schedule.
func (s *Store) DeleteScheduleRecipient(ctx context.Context, scheduleID, id string) error {
	return affected(s.exec(ctx, `DELETE FROM schedule_recipients WHERE schedule_id=? AND id=?`, scheduleID, id))
}

// MarkRecipientInvited records when the invitation was sent.
func (s *Store) MarkRecipientInvited(ctx context.Context, id string, at int64) error {
	_, err := s.exec(ctx, `UPDATE schedule_recipients SET invited_at=? WHERE id=?`, at, id)
	return err
}
