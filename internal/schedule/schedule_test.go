package schedule

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

var sthlm, _ = time.LoadLocation("Europe/Stockholm")

func abs(at string) Spec {
	return Spec{Timezone: "Europe/Stockholm", Start: Start{Kind: KindAbsolute, At: at}}
}

func starts(sp Spec, n int) []string {
	var out []string
	sp.Each(func(t time.Time) bool {
		out = append(out, t.In(sp.Location()).Format("2006-01-02 15:04 MST"))
		return len(out) < n
	})
	return out
}

func TestLocalTime_DST(t *testing.T) {
	cases := []struct {
		name, at, wantUTC string
	}{
		{"normal winter", "2027-01-10T09:00", "2027-01-10T08:00:00Z"},
		{"normal summer", "2027-06-10T09:00", "2027-06-10T07:00:00Z"},
		// 2027-03-28 02:00 CET → 03:00 CEST: 02:30 does not exist and
		// moves forward by the gap (RFC 5545), to 03:30 CEST.
		{"gap", "2027-03-28T02:30", "2027-03-28T01:30:00Z"},
		{"gap start", "2027-03-28T02:00", "2027-03-28T01:00:00Z"},
		{"after gap", "2027-03-28T03:00", "2027-03-28T01:00:00Z"},
		// 2027-10-31 03:00 CEST → 02:00 CET: 02:30 exists twice; the
		// first (CEST) one counts.
		{"overlap", "2027-10-31T02:30", "2027-10-31T00:30:00Z"},
		{"after overlap", "2027-10-31T03:00", "2027-10-31T02:00:00Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, err := parseLocal(c.at)
			if err != nil {
				t.Fatal(err)
			}
			got := wallTime(sthlm, w).UTC().Format(time.RFC3339)
			if got != c.wantUTC {
				t.Fatalf("%s: got %s want %s", c.at, got, c.wantUTC)
			}
		})
	}
	// A zone east of UTC with a half-hour offset, and the southern
	// hemisphere (DST in January).
	syd, _ := time.LoadLocation("Australia/Sydney")
	if got := LocalTime(syd, 2027, 1, 15, 9, 0).UTC().Format(time.RFC3339); got != "2027-01-14T22:00:00Z" {
		t.Fatalf("sydney: %s", got)
	}
	// Sydney: 2027-04-04 03:00 AEDT → 02:00 AEST; 02:30 is ambiguous.
	if got := LocalTime(syd, 2027, 4, 4, 2, 30).UTC().Format(time.RFC3339); got != "2027-04-03T15:30:00Z" {
		t.Fatalf("sydney overlap: %s", got)
	}
	ny, _ := time.LoadLocation("America/New_York")
	// 2027-03-14 02:00 EST → 03:00 EDT.
	if got := LocalTime(ny, 2027, 3, 14, 2, 15).Format("15:04 MST"); got != "03:15 EDT" {
		t.Fatalf("new york gap: %s", got)
	}
}

func TestEach_DailyKeepsLocalTimeAcrossDST(t *testing.T) {
	sp := abs("2027-03-26T09:00")
	sp.Recurrence = &Recurrence{Freq: Daily}
	if err := sp.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	got := starts(sp, 4)
	want := []string{"2027-03-26 09:00 CET", "2027-03-27 09:00 CET", "2027-03-28 09:00 CEST", "2027-03-29 09:00 CEST"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v", got)
	}
	// The UTC gap between the 27th and the 28th is 23 hours.
	var ts []time.Time
	sp.Each(func(t time.Time) bool { ts = append(ts, t); return len(ts) < 3 })
	if d := ts[2].Sub(ts[1]); d != 23*time.Hour {
		t.Fatalf("gap %v", d)
	}
}

func TestEach_DailyInGapEveryDay(t *testing.T) {
	sp := abs("2027-03-27T02:30")
	sp.Recurrence = &Recurrence{Freq: Daily, Count: 3}
	if err := sp.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(starts(sp, 10), "|")
	if got != "2027-03-27 02:30 CET|2027-03-28 03:30 CEST|2027-03-29 02:30 CEST" {
		t.Fatalf("got %s", got)
	}
}

func TestEach_Weekly(t *testing.T) {
	// 2027-01-06 is a Wednesday.
	sp := abs("2027-01-06T18:30")
	sp.Recurrence = &Recurrence{Freq: Weekly, Interval: 2, Weekdays: []string{"fr", "MO", "WE", "MO"}, Count: 5}
	if err := sp.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	if strings.Join(sp.Recurrence.Weekdays, ",") != "MO,WE,FR" {
		t.Fatalf("weekdays %v", sp.Recurrence.Weekdays)
	}
	got := strings.Join(starts(sp, 10), "|")
	// The Monday of the first week (Jan 4) is before the start.
	want := "2027-01-06 18:30 CET|2027-01-08 18:30 CET|2027-01-18 18:30 CET|2027-01-20 18:30 CET|2027-01-22 18:30 CET"
	if got != want {
		t.Fatalf("got %s", got)
	}
	// Default weekday: the start's.
	sp2 := abs("2027-01-06T18:30")
	sp2.Recurrence = &Recurrence{Freq: Weekly, Until: "2027-01-20"}
	if err := sp2.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := starts(sp2, 10); len(got) != 3 || sp2.Recurrence.Weekdays[0] != "WE" {
		t.Fatalf("got %v %v", got, sp2.Recurrence.Weekdays)
	}
}

func TestEach_MonthlySkipsShortMonths(t *testing.T) {
	sp := abs("2027-01-31T10:00")
	sp.Recurrence = &Recurrence{Freq: Monthly, Until: "2027-08-31"}
	if err := sp.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	got := starts(sp, 20)
	want := []string{"2027-01-31 10:00 CET", "2027-03-31 10:00 CEST", "2027-05-31 10:00 CEST", "2027-07-31 10:00 CEST", "2027-08-31 10:00 CEST"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v", got)
	}
	// Every 3 months, count 3.
	sp.Recurrence = &Recurrence{Freq: Monthly, Interval: 3, Count: 3}
	sp.Start.At = "2027-02-15T08:00"
	if got := starts(sp, 20); strings.Join(got, "|") != "2027-02-15 08:00 CET|2027-05-15 08:00 CEST|2027-08-15 08:00 CEST" {
		t.Fatalf("got %v", got)
	}
	// A rule that never matches ends (Feb 30th) without looping forever.
	sp.Start.At = "2027-01-30T08:00"
	sp.Recurrence = &Recurrence{Freq: Monthly, Interval: 12}
	if got := starts(sp, 5); len(got) != 5 {
		t.Fatalf("got %v", got)
	}
	sp.Recurrence = &Recurrence{Freq: Monthly, Interval: 12, Until: "2030-01-01"}
	sp.Start.At = "2027-02-28T08:00"
	if got := starts(sp, 50); len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestEach_Single(t *testing.T) {
	sp := abs("2027-05-01T12:00")
	if got := starts(sp, 5); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	rel := Spec{Timezone: "UTC", Start: Start{Kind: KindRelative, Anchor: AnchorSessionEnd, Presentation: model.NewID()}}
	if got := starts(rel, 5); len(got) != 0 {
		t.Fatalf("relative expanded: %v", got)
	}
	bad := Spec{Timezone: "UTC", Start: Start{Kind: KindAbsolute, At: "nope"}}
	if got := starts(bad, 5); len(got) != 0 {
		t.Fatal("bad start expanded")
	}
}

func TestBetweenAndNext(t *testing.T) {
	sp := abs("2027-01-01T09:00")
	sp.Recurrence = &Recurrence{Freq: Daily}
	from := time.Date(2027, 1, 10, 0, 0, 0, 0, sthlm)
	to := time.Date(2027, 1, 13, 9, 0, 0, 0, sthlm)
	got := sp.Between(from, to, 10)
	if len(got) != 3 || got[0].Day() != 10 || got[2].Day() != 12 {
		t.Fatalf("got %v", got)
	}
	if got := sp.Between(from, to, 2); len(got) != 2 {
		t.Fatalf("limit: %v", got)
	}
	if got := sp.Next(from, 4); len(got) != 4 || got[3].Day() != 13 {
		t.Fatalf("next: %v", got)
	}
}

func TestNormalize_SavedAnchorResolves(t *testing.T) {
	now := time.Date(2027, 3, 1, 10, 0, 30, 0, time.UTC)
	sp := Spec{Timezone: "Europe/Stockholm", Start: Start{Kind: KindRelative, Anchor: AnchorSaved, OffsetMinutes: 15}}
	if err := sp.Normalize(now); err != nil {
		t.Fatal(err)
	}
	// 10:15:30 UTC → rounded up to 10:16 UTC = 11:16 CET.
	if sp.Start.Kind != KindAbsolute || sp.Start.At != "2027-03-01T11:16" || sp.Start.Anchor != "" {
		t.Fatalf("%+v", sp.Start)
	}
	// It can repeat once resolved.
	sp2 := Spec{Timezone: "UTC", Start: Start{Kind: KindRelative, Anchor: AnchorSaved, OffsetMinutes: 120}, Recurrence: &Recurrence{Freq: Daily, Count: 2}}
	if err := sp2.Normalize(now); err != nil || sp2.Start.At != "2027-03-01T12:01" {
		t.Fatalf("%v %+v", err, sp2.Start)
	}
}

func TestNormalize_Negative(t *testing.T) {
	pid := model.NewID()
	base := func() Spec { return abs("2027-05-01T12:00") }
	cases := map[string]struct {
		mut   func(*Spec)
		field string
	}{
		"no zone":        {func(s *Spec) { s.Timezone = "" }, "timezone"},
		"local zone":     {func(s *Spec) { s.Timezone = "Local" }, "timezone"},
		"bad zone":       {func(s *Spec) { s.Timezone = "Mars/Olympus" }, "timezone"},
		"traversal zone": {func(s *Spec) { s.Timezone = "../../etc/passwd" }, "timezone"},
		"long zone":      {func(s *Spec) { s.Timezone = strings.Repeat("A", 65) }, "timezone"},
		"kind":           {func(s *Spec) { s.Start.Kind = "soon" }, "start.kind"},
		"bad at":         {func(s *Spec) { s.Start.At = "2027-05-01 12:00" }, "start.at"},
		"year":           {func(s *Spec) { s.Start.At = "1999-05-01T12:00" }, "start.at"},
		"anchor":         {func(s *Spec) { s.Start = Start{Kind: KindRelative, Anchor: "publish"} }, "start.anchor"},
		"saved negative": {func(s *Spec) { s.Start = Start{Kind: KindRelative, Anchor: AnchorSaved, OffsetMinutes: -1} }, "start.offset_minutes"},
		"saved huge": {func(s *Spec) {
			s.Start = Start{Kind: KindRelative, Anchor: AnchorSaved, OffsetMinutes: MaxOffsetMinutes + 1}
		}, "start.offset_minutes"},
		"end negative": {func(s *Spec) {
			s.Start = Start{Kind: KindRelative, Anchor: AnchorSessionEnd, Presentation: pid, OffsetMinutes: -5}
		}, "start.offset_minutes"},
		"occ too early": {func(s *Spec) {
			s.Start = Start{Kind: KindRelative, Anchor: AnchorOccurrence, Presentation: pid, OffsetMinutes: -MaxAnchorOffset - 1}
		}, "start.offset_minutes"},
		"anchor no pres":  {func(s *Spec) { s.Start = Start{Kind: KindRelative, Anchor: AnchorOccurrence} }, "start.presentation"},
		"anchor bad pres": {func(s *Spec) { s.Start = Start{Kind: KindRelative, Anchor: AnchorOccurrence, Presentation: "x'--"} }, "start.presentation"},
		"anchor repeats": {func(s *Spec) {
			s.Start = Start{Kind: KindRelative, Anchor: AnchorOccurrence, Presentation: pid}
			s.Recurrence = &Recurrence{Freq: Daily}
		}, "recurrence"},
		"anchor end_at": {func(s *Spec) {
			s.Start = Start{Kind: KindRelative, Anchor: AnchorSessionEnd, Presentation: pid}
			s.EndAt = "2027-05-01T13:00"
		}, "end_at"},
		"duration":          {func(s *Spec) { s.DurationMinutes = -1 }, "duration_minutes"},
		"duration long":     {func(s *Spec) { s.DurationMinutes = MaxDurationMinutes + 1 }, "duration_minutes"},
		"reminder":          {func(s *Spec) { s.ReminderMinutes = MaxReminderMinutes + 1 }, "reminder_minutes"},
		"catch up":          {func(s *Spec) { s.CatchUp = "always" }, "catch_up"},
		"end and duration":  {func(s *Spec) { s.EndAt = "2027-05-01T13:00"; s.DurationMinutes = 5 }, "end_at"},
		"end before":        {func(s *Spec) { s.EndAt = "2027-05-01T11:00" }, "end_at"},
		"end equal":         {func(s *Spec) { s.EndAt = "2027-05-01T12:00" }, "end_at"},
		"end bad":           {func(s *Spec) { s.EndAt = "tomorrow" }, "end_at"},
		"end too far":       {func(s *Spec) { s.EndAt = "2027-05-20T12:00" }, "end_at"},
		"end repeating":     {func(s *Spec) { s.EndAt = "2027-05-01T13:00"; s.Recurrence = &Recurrence{Freq: Daily} }, "end_at"},
		"freq":              {func(s *Spec) { s.Recurrence = &Recurrence{Freq: "yearly"} }, "recurrence.freq"},
		"interval":          {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Daily, Interval: 100} }, "recurrence.interval"},
		"interval negative": {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Daily, Interval: -1} }, "recurrence.interval"},
		"count":             {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Daily, Count: MaxCount + 1} }, "recurrence.count"},
		"count and until":   {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Daily, Count: 2, Until: "2027-06-01"} }, "recurrence.until"},
		"until bad":         {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Daily, Until: "June"} }, "recurrence.until"},
		"until before":      {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Daily, Until: "2027-04-30"} }, "recurrence.until"},
		"weekday":           {func(s *Spec) { s.Recurrence = &Recurrence{Freq: Weekly, Weekdays: []string{"XX"}} }, "recurrence.weekdays"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			sp := base()
			c.mut(&sp)
			err := sp.Normalize(time.Now())
			var ve *model.ValidationError
			if !errors.As(err, &ve) || ve.Field != c.field {
				t.Fatalf("got %v, want field %s", err, c.field)
			}
		})
	}
}

func TestNormalize_Cleans(t *testing.T) {
	pid := model.NewID()
	sp := Spec{Timezone: " UTC ", Label: "  Week‮ ly\n", Start: Start{Kind: KindRelative, Anchor: AnchorOccurrence, Presentation: pid, OffsetMinutes: -30, At: "x"}}
	if err := sp.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	if sp.Timezone != "UTC" || sp.Start.At != "" || strings.ContainsAny(sp.Label, "\n‮") || !sp.Relative() || sp.Repeats() {
		t.Fatalf("%+v", sp)
	}
	a := abs("2027-05-01T12:00")
	a.Start.Presentation, a.Start.OffsetMinutes = pid, 9
	a.Recurrence = &Recurrence{Freq: Daily, Weekdays: []string{"MO"}}
	if err := a.Normalize(time.Now()); err != nil || a.Start.Presentation != "" || a.Recurrence.Weekdays != nil || a.Recurrence.Interval != 1 || !a.Repeats() {
		t.Fatalf("%v %+v", err, a)
	}
}

func TestEnd(t *testing.T) {
	sp := abs("2027-03-28T01:30")
	sp.EndAt = "2027-03-28T03:30"
	if err := sp.Normalize(time.Now()); err != nil {
		t.Fatal(err)
	}
	var start time.Time
	sp.Each(func(t time.Time) bool { start = t; return false })
	// Across the gap the window is one hour long.
	if d := sp.End(start).Sub(start); d != time.Hour {
		t.Fatalf("window %v", d)
	}
	sp.EndAt, sp.DurationMinutes = "", 45
	if d := sp.End(start).Sub(start); d != 45*time.Minute {
		t.Fatalf("duration %v", d)
	}
	sp.DurationMinutes = 0
	if !sp.End(start).IsZero() {
		t.Fatal("open-ended has an end")
	}
	if (&Spec{Timezone: "nope"}).Location() != time.UTC {
		t.Fatal("bad zone not UTC")
	}
}

func TestICS(t *testing.T) {
	start := time.Date(2027, 3, 28, 1, 30, 0, 0, time.UTC)
	long := strings.Repeat("åäö ", 40)
	out := string(ICS("Acme; Polls", []Event{
		{UID: "a@plenum", Start: start, End: start.Add(30 * time.Minute), Summary: "Retro, week 3; team\nB", Description: long, URL: "https://x.example/j/123"},
		{UID: "b@plenum", Start: start, Summary: "Cancelled", Cancelled: true, URL: "https://x\r\nATTACH:evil"},
	}, start))
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "PRODID:-//Acme\\; Polls//Plenum//EN", "DTSTART:20270328T013000Z", "DTEND:20270328T020000Z",
		"SUMMARY:Retro\\, week 3\\; team\\nB", "URL:https://x.example/j/123", "STATUS:CANCELLED", "DTEND:20270328T023000Z", "END:VCALENDAR\r\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "ATTACH") {
		t.Fatal("URL injection")
	}
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Fatalf("line longer than 75 octets: %q", l)
		}
		if strings.ContainsRune(l, '\n') || strings.ContainsRune(l, '\r') {
			t.Fatalf("bare line break in %q", l)
		}
	}
	// Folding keeps UTF-8 sequences whole.
	unfolded := strings.ReplaceAll(out, "\r\n ", "")
	if !strings.Contains(unfolded, "DESCRIPTION:"+long) {
		t.Fatal("folding broke the text")
	}
}
