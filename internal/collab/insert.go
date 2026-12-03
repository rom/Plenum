package collab

import (
	"crypto/sha256"
	"encoding/base32"

	"github.com/rom/plenum/internal/model"
)

// Inserting one slide from the presenter console ("Ask follow-up") is a
// structural change of its own, not a save of the whole document: the
// server re-reads the stored presentation and inserts the new slide next to
// an anchor slide by id. Every other part (other slides, settings, the
// relative order of existing slides) is taken from the stored version, so
// whatever co-editors saved in the meantime survives, and editors whose
// unsaved changes are based on an older revision merge them as usual: the
// new slide is a part they have never seen, which Apply keeps after its
// stored predecessor.

// Anchor outcomes of InsertAfter.
const (
	// AnchorFound: the anchor slide is where the client last saw it.
	AnchorFound = "found"
	// AnchorMoved: the anchor slide was moved concurrently; the new slide
	// follows it at its new position.
	AnchorMoved = "moved"
	// AnchorMissing: the anchor slide was deleted concurrently (or none
	// was given); the new slide goes last.
	AnchorMissing = "missing"
)

// InsertAfter returns a copy of cur with s inserted directly after the
// slide with id after, the index s got, and how the anchor was found.
// seenAt is the anchor's index as the client last saw it (-1 when unknown);
// it only decides between AnchorFound and AnchorMoved. When the anchor no
// longer exists s is appended. cur is not modified.
func InsertAfter(cur *model.Presentation, s model.Slide, after string, seenAt int) (*model.Presentation, int, string) {
	next := Clone(cur)
	_, at := next.SlideByID(after)
	anchor := AnchorFound
	switch {
	case after == "" || at < 0:
		at = len(next.Slides) - 1
		anchor = AnchorMissing
	case seenAt >= 0 && seenAt != at:
		anchor = AnchorMoved
	}
	pos := at + 1
	next.Slides = append(next.Slides, model.Slide{})
	copy(next.Slides[pos+1:], next.Slides[pos:])
	next.Slides[pos] = s
	return next, pos, anchor
}

var idEnc = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// FollowUpID derives the id of a slide inserted with a client request id.
// The same user retrying the same request always names the same slide, so
// the insert is idempotent even after a restart; different users or
// presentations never collide.
func FollowUpID(presID, userID, requestID string) string {
	h := sha256.New()
	for _, p := range []string{"followup", presID, userID, requestID} {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return idEnc.EncodeToString(h.Sum(nil)[:10])
}
