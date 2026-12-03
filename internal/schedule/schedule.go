// Package schedule defines timed starts and recurring schedules of
// presentations: the definition (start, time zone, recurrence, opening
// window), its validation, timezone-correct expansion into occurrences
// (including daylight saving time transitions) and calendar (ICS) export.
//
// It is pure logic: the store keeps definitions and occurrences, and the
// server's scheduler opens and closes them (see docs/ARCHITECTURE.md
// "Scheduled sessions").
package schedule

import (
	"fmt"
	"slices"
	"strings"
	"time"

	// The IANA time zone database is embedded as a fallback so schedules
	// stay timezone-correct on minimal images without /usr/share/zoneinfo.
	_ "time/tzdata"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Start kinds.
const (
	KindAbsolute = "absolute"
	KindRelative = "relative"
)

// Relative anchors. The set is deliberately small:
//
//   - AnchorSaved: offset after the moment the schedule is saved. It is
//     resolved when saving and stored as an absolute start.
//   - AnchorOccurrence: offset after (or before) every occurrence of
//     another presentation's schedule, which must not itself be anchored to
//     an occurrence (no chains, so no cycles).
//   - AnchorSessionEnd: offset after the end of the next session of another
//     presentation that ends after the schedule was saved (once).
const (
	AnchorSaved      = "saved"
	AnchorOccurrence = "occurrence"
	AnchorSessionEnd = "session_end"
)

// Recurrence frequencies.
const (
	Daily   = "daily"
	Weekly  = "weekly"
	Monthly = "monthly"
)

// Catch-up policies for occurrences missed while no node was running.
const (
	CatchUpSkip = "skip"
	CatchUpLate = "late"
)

// Bounds.
const (
	MaxOffsetMinutes   = 366 * 24 * 60 // a "saved" anchor: up to a year ahead
	MaxAnchorOffset    = 7 * 24 * 60   // occurrence and session-end anchors
	MaxDurationMinutes = 7 * 24 * 60
	MaxReminderMinutes = 7 * 24 * 60
	MaxInterval        = 99
	MaxCount           = 1000
	MaxLabel           = 80
	// maxCandidates bounds the dates visited while expanding a rule, so
	// a rule that rarely matches (the 31st every 11 months) stays cheap.
	maxCandidates = 200000
)

// LocalLayout is the format of local date-times ("2026-12-24T10:00").
const LocalLayout = "2006-01-02T15:04"

// DateLayout is the format of local dates ("2027-06-30").
const DateLayout = "2006-01-02"

// Spec is a schedule definition.
type Spec struct {
	// Timezone is the IANA time zone the local times are in.
	Timezone   string      `json:"timezone"`
	Start      Start       `json:"start"`
	Recurrence *Recurrence `json:"recurrence,omitempty"`
	// DurationMinutes closes answering that long after each start; 0
	// leaves closing to the presenter. EndAt is an absolute local end of
	// a single (non-recurring, absolute) start instead.
	DurationMinutes int    `json:"duration_minutes,omitempty"`
	EndAt           string `json:"end_at,omitempty"`
	// AutoStart starts the first slide of a presenter-paced presentation
	// at the start time. Without it the session opens its waiting room
	// and the presenter is notified; self-paced presentations always open.
	AutoStart bool `json:"auto_start,omitempty"`
	// ReminderMinutes sends recipients a reminder that long before each
	// start (0: none).
	ReminderMinutes int `json:"reminder_minutes,omitempty"`
	// CatchUp overrides the server's policy for missed occurrences.
	CatchUp string `json:"catch_up,omitempty"`
	// Label prefixes the label of each occurrence's session.
	Label string `json:"label,omitempty"`
}

// Start is when (the first occurrence of) a schedule starts.
type Start struct {
	Kind string `json:"kind"`
	// At is the local start of an absolute start (LocalLayout).
	At string `json:"at,omitempty"`
	// Anchor, OffsetMinutes and Presentation describe a relative start.
	Anchor        string `json:"anchor,omitempty"`
	OffsetMinutes int    `json:"offset_minutes,omitempty"`
	Presentation  string `json:"presentation,omitempty"`
}

// Recurrence repeats an absolute start (a subset of RFC 5545 RRULE).
type Recurrence struct {
	Freq     string `json:"freq"`
	Interval int    `json:"interval,omitempty"`
	// Weekdays (MO…SU) of a weekly rule; default: the start's weekday.
	Weekdays []string `json:"weekdays,omitempty"`
	// Count limits the number of occurrences; Until is the last local
	// date (inclusive). At most one of them is set.
	Count int    `json:"count,omitempty"`
	Until string `json:"until,omitempty"`
}

// Weekday codes in RFC 5545 order of the week (Monday first).
var weekdayCodes = []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

func verr(field, format string, a ...any) error {
	return &model.ValidationError{Field: field, Message: fmt.Sprintf(format, a...)}
}

// Normalize validates sp and cleans it. A start relative to "saved" is
// resolved against now (rounded up to the minute) and stored as an
// absolute start, so later saves do not move it.
func (sp *Spec) Normalize(now time.Time) error {
	sp.Timezone = strings.TrimSpace(sp.Timezone)
	loc, err := LoadLocation(sp.Timezone)
	if err != nil {
		return verr("timezone", "unknown time zone")
	}
	sp.Label = textutil.Line(sp.Label, MaxLabel)
	switch sp.CatchUp {
	case "", CatchUpSkip, CatchUpLate:
	default:
		return verr("catch_up", "must be skip or late")
	}
	if sp.DurationMinutes < 0 || sp.DurationMinutes > MaxDurationMinutes {
		return verr("duration_minutes", "must be between 0 and %d", MaxDurationMinutes)
	}
	if sp.ReminderMinutes < 0 || sp.ReminderMinutes > MaxReminderMinutes {
		return verr("reminder_minutes", "must be between 0 and %d", MaxReminderMinutes)
	}
	st := &sp.Start
	st.Kind, st.Anchor = strings.TrimSpace(st.Kind), strings.TrimSpace(st.Anchor)
	switch st.Kind {
	case KindAbsolute:
		st.Anchor, st.OffsetMinutes, st.Presentation = "", 0, ""
	case KindRelative:
		switch st.Anchor {
		case AnchorSaved:
			if st.OffsetMinutes < 0 || st.OffsetMinutes > MaxOffsetMinutes {
				return verr("start.offset_minutes", "must be between 0 and %d", MaxOffsetMinutes)
			}
			t := now.Add(time.Duration(st.OffsetMinutes) * time.Minute).In(loc)
			if t.Second() != 0 || t.Nanosecond() != 0 {
				t = t.Truncate(time.Minute).Add(time.Minute)
			}
			*st = Start{Kind: KindAbsolute, At: t.Format(LocalLayout)}
		case AnchorOccurrence, AnchorSessionEnd:
			lo := 0
			if st.Anchor == AnchorOccurrence {
				lo = -MaxAnchorOffset
			}
			if st.OffsetMinutes < lo || st.OffsetMinutes > MaxAnchorOffset {
				return verr("start.offset_minutes", "must be between %d and %d", lo, MaxAnchorOffset)
			}
			if !model.ValidID(st.Presentation) {
				return verr("start.presentation", "choose the presentation the start is relative to")
			}
			st.At = ""
			if sp.Recurrence != nil {
				return verr("recurrence", "a start relative to another presentation cannot repeat on its own")
			}
			if sp.EndAt != "" {
				return verr("end_at", "use a duration with a relative start")
			}
		default:
			return verr("start.anchor", "must be saved, occurrence or session_end")
		}
	default:
		return verr("start.kind", "must be absolute or relative")
	}
	if st.Kind == KindAbsolute {
		if _, err := parseLocal(st.At); err != nil {
			return verr("start.at", "must be a local date and time (YYYY-MM-DDTHH:MM) between 2000 and 2100")
		}
	}
	if sp.EndAt != "" {
		if sp.Recurrence != nil {
			return verr("end_at", "use a duration with a repeating schedule")
		}
		if sp.DurationMinutes != 0 {
			return verr("end_at", "set either an end or a duration")
		}
		end, err := parseLocal(sp.EndAt)
		if err != nil {
			return verr("end_at", "must be a local date and time (YYYY-MM-DDTHH:MM)")
		}
		start, _ := parseLocal(st.At)
		if !wallTime(loc, end).After(wallTime(loc, start)) {
			return verr("end_at", "must be after the start")
		}
		if wallTime(loc, end).Sub(wallTime(loc, start)) > MaxDurationMinutes*time.Minute {
			return verr("end_at", "must be at most %d days after the start", MaxDurationMinutes/(24*60))
		}
	}
	if sp.Recurrence != nil {
		if err := sp.Recurrence.normalize(st.At); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recurrence) normalize(at string) error {
	switch r.Freq {
	case Daily, Weekly, Monthly:
	default:
		return verr("recurrence.freq", "must be daily, weekly or monthly")
	}
	if r.Interval == 0 {
		r.Interval = 1
	}
	if r.Interval < 1 || r.Interval > MaxInterval {
		return verr("recurrence.interval", "must be between 1 and %d", MaxInterval)
	}
	if r.Count < 0 || r.Count > MaxCount {
		return verr("recurrence.count", "must be between 0 and %d", MaxCount)
	}
	start, _ := parseLocal(at)
	if r.Until != "" {
		if r.Count != 0 {
			return verr("recurrence.until", "set either a count or an end date")
		}
		u, err := time.Parse(DateLayout, r.Until)
		if err != nil || u.Year() > 2100 {
			return verr("recurrence.until", "must be a date (YYYY-MM-DD)")
		}
		if u.Before(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)) {
			return verr("recurrence.until", "must not be before the start")
		}
	}
	if r.Freq != Weekly {
		r.Weekdays = nil
		return nil
	}
	seen := map[string]bool{}
	for _, d := range r.Weekdays {
		d = strings.ToUpper(strings.TrimSpace(d))
		if !slices.Contains(weekdayCodes, d) {
			return verr("recurrence.weekdays", "unknown weekday %q", d)
		}
		seen[d] = true
	}
	if len(seen) == 0 {
		seen[weekdayCodes[mondayIndex(start.Weekday())]] = true
	}
	r.Weekdays = r.Weekdays[:0]
	for _, c := range weekdayCodes {
		if seen[c] {
			r.Weekdays = append(r.Weekdays, c)
		}
	}
	return nil
}

// LoadLocation loads an IANA time zone. "Local" and the empty name are
// refused: a schedule must not depend on the server's settings.
func LoadLocation(name string) (*time.Location, error) {
	if name == "" || name == "Local" || len(name) > 64 {
		return nil, fmt.Errorf("schedule: unknown time zone %q", name)
	}
	return time.LoadLocation(name)
}

// parseLocal parses a local date-time as wall clock fields (in UTC).
func parseLocal(s string) (time.Time, error) {
	t, err := time.Parse(LocalLayout, s)
	if err != nil {
		return t, err
	}
	if t.Year() < 2000 || t.Year() > 2100 {
		return t, fmt.Errorf("schedule: year out of range")
	}
	return t, nil
}

// wallTime resolves wall clock fields (carried in a UTC time) in loc.
func wallTime(loc *time.Location, w time.Time) time.Time {
	return LocalTime(loc, w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute())
}

// LocalTime returns the instant of a local wall clock time in loc,
// following RFC 5545: a time that does not exist (the gap when clocks go
// forward) moves forward by the length of the gap, and a time that exists
// twice (when clocks go back) is the first of the two.
func LocalTime(loc *time.Location, y int, mo time.Month, d, h, mi int) time.Time {
	wall := time.Date(y, mo, d, h, mi, 0, 0, time.UTC)
	t0 := time.Date(y, mo, d, h, mi, 0, 0, loc)
	var best time.Time
	for _, probe := range []time.Duration{-6 * time.Hour, 0, 6 * time.Hour} {
		_, off := t0.Add(probe).Zone()
		c := wall.Add(-time.Duration(off) * time.Second)
		lc := c.In(loc)
		if lc.Year() == wall.Year() && lc.Month() == wall.Month() && lc.Day() == wall.Day() &&
			lc.Hour() == wall.Hour() && lc.Minute() == wall.Minute() {
			if best.IsZero() || c.Before(best) {
				best = c
			}
		}
	}
	if !best.IsZero() {
		return best.In(loc)
	}
	// In a gap: interpret with the offset in force before the transition.
	_, before := t0.Add(-6 * time.Hour).Zone()
	return wall.Add(-time.Duration(before) * time.Second).In(loc)
}

func mondayIndex(d time.Weekday) int { return (int(d) + 6) % 7 }

// Location returns the schedule's time zone (UTC if it is invalid, which
// Normalize prevents).
func (sp *Spec) Location() *time.Location {
	loc, err := LoadLocation(sp.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// Relative reports whether occurrences are derived from another
// presentation (AnchorOccurrence or AnchorSessionEnd).
func (sp *Spec) Relative() bool { return sp.Start.Kind == KindRelative }

// Repeats reports whether the schedule has a recurrence rule.
func (sp *Spec) Repeats() bool { return sp.Recurrence != nil && sp.Start.Kind == KindAbsolute }

// End returns when an occurrence that starts at start closes (the zero
// time: when the presenter stops).
func (sp *Spec) End(start time.Time) time.Time {
	if sp.DurationMinutes > 0 {
		return start.Add(time.Duration(sp.DurationMinutes) * time.Minute)
	}
	if sp.EndAt != "" && !sp.Repeats() && sp.Start.Kind == KindAbsolute {
		if w, err := parseLocal(sp.EndAt); err == nil {
			return wallTime(sp.Location(), w)
		}
	}
	return time.Time{}
}

// Each calls fn with the starts of an absolute schedule in order, from the
// first, until fn returns false or the rule ends. It does nothing for a
// relative start (its occurrences come from its anchor).
func (sp *Spec) Each(fn func(t time.Time) bool) {
	if sp.Start.Kind != KindAbsolute {
		return
	}
	w, err := parseLocal(sp.Start.At)
	if err != nil {
		return
	}
	loc := sp.Location()
	at := func(y int, m time.Month, d int) time.Time { return LocalTime(loc, y, m, d, w.Hour(), w.Minute()) }
	r := sp.Recurrence
	if r == nil {
		fn(at(w.Year(), w.Month(), w.Day()))
		return
	}
	var until time.Time
	if r.Until != "" {
		until, _ = time.Parse(DateLayout, r.Until)
	}
	iv := max(r.Interval, 1)
	n := 0
	// emit reports whether to go on; date carries the local date in UTC.
	emit := func(date time.Time) bool {
		if !until.IsZero() && date.After(until) {
			return false
		}
		n++
		if !fn(at(date.Year(), date.Month(), date.Day())) {
			return false
		}
		return r.Count == 0 || n < r.Count
	}
	d0 := time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, time.UTC)
	switch r.Freq {
	case Daily:
		for k := 0; k < maxCandidates; k++ {
			if !emit(d0.AddDate(0, 0, k*iv)) {
				return
			}
		}
	case Weekly:
		days := make([]int, 0, 7)
		for _, c := range r.Weekdays {
			days = append(days, slices.Index(weekdayCodes, c))
		}
		if len(days) == 0 {
			days = append(days, mondayIndex(d0.Weekday()))
		}
		slices.Sort(days)
		monday := d0.AddDate(0, 0, -mondayIndex(d0.Weekday()))
		for k := 0; k*len(days) < maxCandidates; k++ {
			for _, wd := range days {
				date := monday.AddDate(0, 0, 7*k*iv+wd)
				if date.Before(d0) {
					continue
				}
				if !emit(date) {
					return
				}
			}
		}
	case Monthly:
		for k := 0; k < maxCandidates/31; k++ {
			first := time.Date(d0.Year(), d0.Month()+time.Month(k*iv), 1, 0, 0, 0, 0, time.UTC)
			date := time.Date(first.Year(), first.Month(), d0.Day(), 0, 0, 0, 0, time.UTC)
			if date.Month() != first.Month() {
				// RFC 5545: a month without that day has no occurrence.
				if !until.IsZero() && first.After(until) {
					return
				}
				continue
			}
			if !emit(date) {
				return
			}
		}
	}
}

// Between returns at most limit starts with from <= start < to.
func (sp *Spec) Between(from, to time.Time, limit int) []time.Time {
	var out []time.Time
	sp.Each(func(t time.Time) bool {
		if !t.Before(to) || len(out) >= limit {
			return false
		}
		if !t.Before(from) {
			out = append(out, t)
		}
		return true
	})
	return out
}

// Next returns up to limit starts at or after from.
func (sp *Spec) Next(from time.Time, limit int) []time.Time {
	return sp.Between(from, time.Date(2101, 1, 1, 0, 0, 0, 0, time.UTC), limit)
}
