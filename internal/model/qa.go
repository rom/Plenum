package model

import (
	"strings"
	"time"
)

// Q&A moderation: written replies, labels, assignment, merging duplicates,
// a follow-up status per question and opening hours for collecting
// questions before and after the live session (see internal/live/qa.go).

// Bounds of Q&A moderation data.
const (
	MaxReplyRunes         = 2000
	MaxRepliesPerQuestion = 20
	MaxQALabels           = 30
	MaxLabelsPerQuestion  = 5
	MaxQALabelRunes       = 40
	MaxMergeBatch         = 50
)

// Follow-up statuses of a question (the post-event list).
const (
	FollowOpen       = "open"
	FollowInProgress = "in_progress"
	FollowAnswered   = "answered"
	FollowWontAnswer = "wont_answer"
)

// FollowStatuses lists the follow-up statuses in workflow order.
var FollowStatuses = []string{FollowOpen, FollowInProgress, FollowAnswered, FollowWontAnswer}

// ValidFollowStatus reports whether s is a follow-up status.
func ValidFollowStatus(s string) bool { return oneOf(s, FollowStatuses) }

// Reply visibilities: public replies are shown to participants under the
// question; private ones are notes for moderators and speakers only.
const (
	ReplyPublic  = "public"
	ReplyPrivate = "private"
)

// LabelColor is one entry of the fixed label palette. Text (FG) on the
// chip background (BG) meets WCAG AA for normal text (checked by tests), so
// a label stays readable whatever theme surrounds it.
type LabelColor struct {
	Key string `json:"key"`
	BG  string `json:"bg"`
	FG  string `json:"fg"`
}

// LabelColors is the label palette. Only these keys are accepted.
var LabelColors = []LabelColor{
	{"blue", "#DBEAFE", "#1E3A8A"},
	{"green", "#DCFCE7", "#14532D"},
	{"purple", "#EDE9FE", "#4C1D95"},
	{"orange", "#FFEDD5", "#7C2D12"},
	{"red", "#FEE2E2", "#7F1D1D"},
	{"teal", "#CCFBF1", "#134E4A"},
	{"pink", "#FCE7F3", "#831843"},
	{"yellow", "#FEF9C3", "#713F12"},
	{"gray", "#E5E7EB", "#1F2937"},
}

// LabelColorOf returns the palette entry of key (the first colour when the
// key is unknown).
func LabelColorOf(key string) (LabelColor, bool) {
	for _, c := range LabelColors {
		if c.Key == key {
			return c, true
		}
	}
	return LabelColors[0], false
}

// normalizeQAWindow validates the Q&A opening hours. Both ends are
// optional RFC 3339 times, stored in UTC; closes must be after opens.
func normalizeQAWindow(s *Settings) error {
	var opens, closes time.Time
	for _, f := range []struct {
		field string
		v     *string
		t     *time.Time
	}{{"settings.qa_opens_at", &s.QAOpensAt, &opens}, {"settings.qa_closes_at", &s.QAClosesAt, &closes}} {
		v := strings.TrimSpace(*f.v)
		if v == "" {
			*f.v = ""
			continue
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return verr(f.field, "must be a date and time (RFC 3339)")
		}
		if t.Year() < 2000 || t.Year() > 2200 {
			return verr(f.field, "is out of range")
		}
		*f.t = t.UTC()
		*f.v = f.t.Format(time.RFC3339)
	}
	if !opens.IsZero() && !closes.IsZero() && !closes.After(opens) {
		return verr("settings.qa_closes_at", "must be after the opening time")
	}
	return nil
}

// QAWindowSet reports whether opening hours are configured.
func (s Settings) QAWindowSet() bool { return s.QAOpensAt != "" || s.QAClosesAt != "" }

// QAWindow reports where now lies relative to the opening hours: -1 before
// they open, 0 inside (or when none are set), 1 after they close.
func (s Settings) QAWindow(now time.Time) int {
	if t, err := time.Parse(time.RFC3339, s.QAOpensAt); err == nil && now.Before(t) {
		return -1
	}
	if t, err := time.Parse(time.RFC3339, s.QAClosesAt); err == nil && !now.Before(t) {
		return 1
	}
	return 0
}
