package store

// Saved report definitions (per presentation) and the aggregate queries of
// the analytics: answers of selected questions and organisation usage.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/rom/plenum/internal/model"
)

// reportsMigration adds saved report definitions and the indexes the usage
// dashboard needs (time ranges over participants and sessions).
var reportsMigration = []string{
	`CREATE TABLE report_definitions (
		id {KEY} PRIMARY KEY,
		presentation_id {KEY} NOT NULL,
		name {TEXT} NOT NULL,
		spec {DOC} NOT NULL,
		created_by {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL,
		updated_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX report_definitions_pres ON report_definitions (presentation_id)`,
	`CREATE INDEX participants_created ON participants (created_at)`,
	`CREATE INDEX presentation_sessions_started ON presentation_sessions (started_at)`,
}

// MaxReportDefinitions bounds the saved reports per presentation.
const MaxReportDefinitions = 50

// ErrTooManyReports is returned when a presentation already has
// MaxReportDefinitions saved reports.
var ErrTooManyReports = errors.New("too many saved reports")

// ReportDefinition is a saved report: a name and a JSON specification
// (sections, sessions, breakdowns, format) validated by the server.
type ReportDefinition struct {
	ID             string `json:"id"`
	PresentationID string `json:"-"`
	Name           string `json:"name"`
	Spec           string `json:"-"`
	CreatedBy      string `json:"created_by"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
}

const reportCols = `id,presentation_id,name,spec,created_by,created_at,updated_at`

func scanReport(sc interface{ Scan(...any) error }) (*ReportDefinition, error) {
	var d ReportDefinition
	if err := sc.Scan(&d.ID, &d.PresentationID, &d.Name, &d.Spec, &d.CreatedBy, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	return &d, nil
}

// ListReportDefinitions returns the saved reports of a presentation by
// name.
func (s *Store) ListReportDefinitions(ctx context.Context, pid string) ([]ReportDefinition, error) {
	rows, err := s.query(ctx, `SELECT `+reportCols+` FROM report_definitions WHERE presentation_id=? ORDER BY name, id`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReportDefinition{}
	for rows.Next() {
		d, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// GetReportDefinition returns one saved report of a presentation.
func (s *Store) GetReportDefinition(ctx context.Context, pid, id string) (*ReportDefinition, error) {
	d, err := scanReport(s.queryRow(ctx, `SELECT `+reportCols+` FROM report_definitions WHERE presentation_id=? AND id=?`, pid, id))
	if err != nil {
		return nil, notFound(err)
	}
	return d, nil
}

// CreateReportDefinition stores a new saved report.
func (s *Store) CreateReportDefinition(ctx context.Context, d *ReportDefinition) error {
	n, err := s.count(ctx, `SELECT COUNT(*) FROM report_definitions WHERE presentation_id=?`, d.PresentationID)
	if err != nil {
		return err
	}
	if n >= MaxReportDefinitions {
		return ErrTooManyReports
	}
	if d.ID == "" {
		d.ID = model.NewID()
	}
	d.CreatedAt = s.ms()
	d.UpdatedAt = d.CreatedAt
	_, err = s.exec(ctx, `INSERT INTO report_definitions (`+reportCols+`) VALUES (?,?,?,?,?,?,?)`,
		d.ID, d.PresentationID, d.Name, d.Spec, d.CreatedBy, d.CreatedAt, d.UpdatedAt)
	return err
}

// UpdateReportDefinition changes the name and specification of a saved
// report.
func (s *Store) UpdateReportDefinition(ctx context.Context, d *ReportDefinition) error {
	d.UpdatedAt = s.ms()
	return affected(s.exec(ctx, `UPDATE report_definitions SET name=?, spec=?, updated_at=? WHERE presentation_id=? AND id=?`,
		d.Name, d.Spec, d.UpdatedAt, d.PresentationID, d.ID))
}

// DeleteReportDefinition removes a saved report.
func (s *Store) DeleteReportDefinition(ctx context.Context, pid, id string) error {
	return affected(s.exec(ctx, `DELETE FROM report_definitions WHERE presentation_id=? AND id=?`, pid, id))
}

// LoadSlideResponses loads the stored responses of some slides of a
// presentation (all rounds), for analyses that join two questions.
func (s *Store) LoadSlideResponses(ctx context.Context, pid string, slides ...string) ([]Response, error) {
	if len(slides) == 0 {
		return nil, nil
	}
	args := []any{pid}
	for _, sl := range slides {
		args = append(args, sl)
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(slides)), ",")
	rows, err := s.query(ctx, `SELECT slide_id,round,participant_id,answer,score,created_at FROM responses WHERE presentation_id=? AND slide_id IN (`+ph+`) ORDER BY created_at, participant_id`, args...)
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
			continue // skip a corrupt row, as LoadResults does
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// UsageSession is a presentation session (run) for the usage dashboard.
type UsageSession struct {
	PresentationID string
	OwnerID        string
	StartedAt      int64
}

// UsageSessions lists the sessions started in [from, to) with the owners of
// their presentations (presentations in the trash included).
func (s *Store) UsageSessions(ctx context.Context, from, to int64) ([]UsageSession, error) {
	rows, err := s.query(ctx, `SELECT ps.presentation_id, p.owner_id, ps.started_at FROM presentation_sessions ps
		JOIN presentations p ON p.id=ps.presentation_id WHERE ps.started_at>=? AND ps.started_at<? ORDER BY ps.started_at`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageSession
	for rows.Next() {
		var u UsageSession
		if err := rows.Scan(&u.PresentationID, &u.OwnerID, &u.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UsageCount is the number of participants who joined presentations of one
// owner on one (UTC) day.
type UsageCount struct {
	OwnerID string
	Day     int64 // Unix ms at 00:00 UTC
	Count   int
}

const dayMs = 24 * 60 * 60 * 1000

// UsageParticipants counts the participants who joined in [from, to) per
// presentation owner and UTC day, aggregated in the database (portable
// SQL: the day is created_at minus its remainder modulo one day, grouped
// by column position so that the expression is not repeated).
func (s *Store) UsageParticipants(ctx context.Context, from, to int64) ([]UsageCount, error) {
	rows, err := s.query(ctx, `SELECT p.owner_id, pa.created_at - (pa.created_at % ?) AS d, COUNT(*) FROM participants pa
		JOIN presentations p ON p.id=pa.presentation_id WHERE pa.created_at>=? AND pa.created_at<? GROUP BY 1, 2`,
		int64(dayMs), from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageCount
	for rows.Next() {
		var u UsageCount
		if err := rows.Scan(&u.OwnerID, &u.Day, &u.Count); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) deleteReportDefinitions(ctx context.Context, pid string) error {
	_, err := s.exec(ctx, `DELETE FROM report_definitions WHERE presentation_id=?`, pid)
	return err
}
