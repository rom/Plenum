package store

import "context"

// The organisation's sound library: uploaded audio files that a user
// shared with everybody in the organisation, so colleagues can pick them
// again in the sound browser. A row only points at the uploaded media (the
// bytes stay in media, served publicly by unguessable id like every
// upload); it adds a title and whether the sound is an effect or music.
// Deleting the media removes the row. The name of the person who shared it
// is read from users at listing time, so it is never copied here and
// disappears with the account.
var orgSoundsMigration = []string{
	`CREATE TABLE org_sounds (
		media_id {KEY} PRIMARY KEY,
		title {TEXT} NOT NULL,
		kind {KEY} NOT NULL,
		added_by {KEY} NOT NULL,
		created_at {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX org_sounds_created ON org_sounds (created_at)`,
}

// MaxOrgSounds is how many sounds the organisation library holds.
const MaxOrgSounds = 500

// OrgSound is one shared sound.
type OrgSound struct {
	MediaID   string `json:"id"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	AddedBy   string `json:"added_by"`
	CreatedAt int64  `json:"created_at"`
	// From the media and users tables when listing.
	MIME        string `json:"mime"`
	Size        int64  `json:"size"`
	AddedByName string `json:"added_by_name"`
}

// AddOrgSound shares an uploaded sound (ErrConflict if it is shared already).
func (s *Store) AddOrgSound(ctx context.Context, o *OrgSound) error {
	if o.CreatedAt == 0 {
		o.CreatedAt = s.ms()
	}
	_, err := s.exec(ctx, `INSERT INTO org_sounds (media_id,title,kind,added_by,created_at) VALUES (?,?,?,?,?)`,
		o.MediaID, o.Title, o.Kind, o.AddedBy, o.CreatedAt)
	return s.conflict(err)
}

const orgSoundCols = `o.media_id,o.title,o.kind,o.added_by,o.created_at,m.mime,m.size,COALESCE(u.name,'')`

func scanOrgSound(sc interface{ Scan(...any) error }) (OrgSound, error) {
	var o OrgSound
	err := sc.Scan(&o.MediaID, &o.Title, &o.Kind, &o.AddedBy, &o.CreatedAt, &o.MIME, &o.Size, &o.AddedByName)
	return o, err
}

// ListOrgSounds lists the shared sounds whose media still exists, newest first.
func (s *Store) ListOrgSounds(ctx context.Context) ([]OrgSound, error) {
	rows, err := s.query(ctx, `SELECT `+orgSoundCols+` FROM org_sounds o JOIN media m ON m.id=o.media_id
		LEFT JOIN users u ON u.id=o.added_by ORDER BY o.created_at DESC, o.media_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrgSound{}
	for rows.Next() {
		o, err := scanOrgSound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GetOrgSound loads one shared sound.
func (s *Store) GetOrgSound(ctx context.Context, mediaID string) (*OrgSound, error) {
	o, err := scanOrgSound(s.queryRow(ctx, `SELECT `+orgSoundCols+` FROM org_sounds o JOIN media m ON m.id=o.media_id
		LEFT JOIN users u ON u.id=o.added_by WHERE o.media_id=?`, mediaID))
	if err != nil {
		return nil, notFound(err)
	}
	return &o, nil
}

// CountOrgSounds counts the shared sounds.
func (s *Store) CountOrgSounds(ctx context.Context) (int, error) {
	var n int
	err := s.queryRow(ctx, `SELECT COUNT(*) FROM org_sounds`).Scan(&n)
	return n, err
}

// RemoveOrgSound stops sharing a sound (the upload itself stays).
func (s *Store) RemoveOrgSound(ctx context.Context, mediaID string) error {
	return affected(s.exec(ctx, `DELETE FROM org_sounds WHERE media_id=?`, mediaID))
}

// forgetOrgSound drops the share of deleted media, if any.
func (s *Store) forgetOrgSound(ctx context.Context, mediaID string) error {
	_, err := s.exec(ctx, `DELETE FROM org_sounds WHERE media_id=?`, mediaID)
	return err
}
