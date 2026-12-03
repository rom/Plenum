package server

// Organisation usage dashboard: sessions, participants and active
// presenters per unit over time. Only aggregates are returned (counts per
// unit and period, never people or presentations), and unit admins see
// only the units they administer.

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/model"
)

// MaxUsageDays bounds the range of a usage query.
const MaxUsageDays = 731

// usageRow is one unit in one period.
type usageRow struct {
	UnitID       string `json:"unit_id"`
	Unit         string `json:"unit"`
	Period       string `json:"period"`
	Sessions     int    `json:"sessions"`
	Participants int    `json:"participants"`
	Presenters   int    `json:"presenters"`
}

type usageReport struct {
	From     string     `json:"from"`
	To       string     `json:"to"`
	Interval string     `json:"interval"`
	Periods  []string   `json:"periods"`
	Units    []usageRef `json:"units"`
	Rows     []usageRow `json:"rows"`
	Totals   []usageRow `json:"totals"`
}

type usageRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// period returns the label of the period containing t (UTC).
func period(t time.Time, interval string) string {
	switch interval {
	case "day":
		return t.Format("2006-01-02")
	case "week":
		y, w := t.ISOWeek()
		return strconv.Itoa(y) + "-W" + twoDigits(w)
	}
	return t.Format("2006-01")
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// usage computes the report for the query of r within the caller's scope.
func (s *Server) usage(w http.ResponseWriter, r *http.Request) (*usageReport, bool) {
	q := r.URL.Query()
	now := s.now().UTC()
	interval := cmpOr(q.Get("interval"), "month")
	if interval != "day" && interval != "week" && interval != "month" {
		writeErr(w, http.StatusBadRequest, "invalid", "interval must be day, week or month")
		return nil, false
	}
	parse := func(v string, def time.Time) (time.Time, bool) {
		if v == "" {
			return def, true
		}
		t, err := time.Parse("2006-01-02", v)
		return t, err == nil
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	to, ok1 := parse(q.Get("to"), today)
	from, ok2 := parse(q.Get("from"), time.Date(today.Year()-1, today.Month(), 1, 0, 0, 0, 0, time.UTC))
	end := to.AddDate(0, 0, 1)
	if !ok1 || !ok2 || !from.Before(end) || end.Sub(from) > MaxUsageDays*24*time.Hour {
		writeErr(w, http.StatusBadRequest, "invalid", "from and to must be dates (YYYY-MM-DD), from before to, at most 731 days apart")
		return nil, false
	}
	a := actorFrom(r.Context())
	t, err := s.loadUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	filter := q.Get("unit")
	if filter != "" && (!model.ValidID(filter) || !a.InScope(t.path(filter))) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, false
	}
	homes, err := s.store.UserUnits(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	// unitOf maps an owner to the reported unit, or false when out of
	// scope. Owners without a unit are reported as "" to global admins.
	unitOf := func(owner string) (string, bool) {
		u := homes[owner]
		p := t.path(u)
		if !a.InScope(p) {
			return "", false
		}
		if filter != "" && !contains(p, filter) {
			return "", false
		}
		return u, true
	}
	ctx := r.Context()
	fromMs, toMs := from.UnixMilli(), end.UnixMilli()
	sessions, err := s.store.UsageSessions(ctx, fromMs, toMs)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	counts, err := s.store.UsageParticipants(ctx, fromMs, toMs)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	type key struct{ unit, period string }
	rows := map[key]*usageRow{}
	presenters := map[key]map[string]bool{}
	units := map[string]bool{}
	get := func(unit, per string) *usageRow {
		k := key{unit, per}
		if rows[k] == nil {
			rows[k] = &usageRow{UnitID: unit, Period: per}
			presenters[k] = map[string]bool{}
		}
		units[unit] = true
		return rows[k]
	}
	for _, us := range sessions {
		unit, ok := unitOf(us.OwnerID)
		if !ok {
			continue
		}
		per := period(time.UnixMilli(us.StartedAt).UTC(), interval)
		get(unit, per).Sessions++
		presenters[key{unit, per}][us.OwnerID] = true
	}
	for _, c := range counts {
		unit, ok := unitOf(c.OwnerID)
		if !ok {
			continue
		}
		get(unit, period(time.UnixMilli(c.Day).UTC(), interval)).Participants += c.Count
	}
	out := &usageReport{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Interval: interval,
		Periods: []string{}, Units: []usageRef{}, Rows: []usageRow{}, Totals: []usageRow{}}
	seen := map[string]bool{}
	for d := from; d.Before(end); d = d.AddDate(0, 0, 1) {
		if p := period(d, interval); !seen[p] {
			seen[p] = true
			out.Periods = append(out.Periods, p)
		}
	}
	for id := range units {
		name := ""
		if u, ok := t.byID[id]; ok {
			name = u.Name
		}
		out.Units = append(out.Units, usageRef{ID: id, Name: name})
	}
	sort.Slice(out.Units, func(i, j int) bool { return out.Units[i].Name < out.Units[j].Name })
	totals := map[string]*usageRow{}
	totalPresenters := map[string]map[string]bool{}
	for k, row := range rows {
		row.Presenters = len(presenters[k])
		row.Unit = ""
		if u, ok := t.byID[row.UnitID]; ok {
			row.Unit = u.Name
		}
		out.Rows = append(out.Rows, *row)
		tot := totals[k.period]
		if tot == nil {
			tot = &usageRow{Period: k.period}
			totals[k.period] = tot
			totalPresenters[k.period] = map[string]bool{}
		}
		tot.Sessions += row.Sessions
		tot.Participants += row.Participants
		for id := range presenters[k] {
			totalPresenters[k.period][id] = true
		}
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].Period != out.Rows[j].Period {
			return out.Rows[i].Period < out.Rows[j].Period
		}
		return out.Rows[i].Unit < out.Rows[j].Unit
	})
	for _, p := range out.Periods {
		if tot := totals[p]; tot != nil {
			tot.Presenters = len(totalPresenters[p])
			out.Totals = append(out.Totals, *tot)
		} else {
			out.Totals = append(out.Totals, usageRow{Period: p})
		}
	}
	return out, true
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	if u, ok := s.usage(w, r); ok {
		writeJSON(w, http.StatusOK, u)
	}
}

func (s *Server) handleUsageExport(w http.ResponseWriter, r *http.Request) {
	format, ok := tableFormat(w, r)
	if !ok {
		return
	}
	u, ok := s.usage(w, r)
	if !ok {
		return
	}
	sh := export.Sheet{Name: "Usage", Rows: [][]string{{"Period", "Unit", "Sessions", "Participants", "Active presenters"}}}
	for _, row := range u.Rows {
		sh.Rows = append(sh.Rows, []string{row.Period, row.Unit, strconv.Itoa(row.Sessions), strconv.Itoa(row.Participants), strconv.Itoa(row.Presenters)})
	}
	tot := export.Sheet{Name: "Totals", Rows: [][]string{{"Period", "Sessions", "Participants", "Active presenters"}}}
	for _, row := range u.Totals {
		tot.Rows = append(tot.Rows, []string{row.Period, strconv.Itoa(row.Sessions), strconv.Itoa(row.Participants), strconv.Itoa(row.Presenters)})
	}
	scope := "organisation"
	if a := actorFrom(r.Context()); !a.Global() {
		scope = "units"
	}
	meta := export.TableMeta{Title: "Plenum usage " + u.From + " – " + u.To, Subtitle: export.TableSubtitle("en", "usage")}
	s.writeTables(w, r, format, "plenum-usage-"+u.From+"-"+u.To, "admin.usage_export", "organisation", "", meta, []export.Sheet{sh, tot},
		map[string]any{"from": u.From, "to": u.To, "interval": u.Interval, "unit": r.URL.Query().Get("unit"), "scope": scope})
}
