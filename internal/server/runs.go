package server

// Sessions (runs) across presentations and the results of one run.
//
// A run is a presentation session of the analytics history (see
// analytics.go and store/runsessions.go). Answers are not tagged with a
// run: an answer belongs to the latest run that started at or before it
// (the first run also takes anything older), and a new run always follows
// a reset of all results, so earlier runs keep their answers in earlier
// rounds. The results of one run are therefore the stored answers inside
// its time window, in the latest round of each question within it; they
// are restored into a detached, read-only live session so the results
// page and every export format work for a run exactly as for the live
// results.

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Sessions list limits.
const (
	defaultRunPage = 25
	maxRunPage     = 100
	maxRunQuery    = 200
)

// runWindow is the time range of run i of list: from its start (the first
// run also takes anything older) to the start of the next (0: open).
func runWindow(list []store.RunSession, i int) (from, to int64) {
	if i > 0 {
		from = list[i].StartedAt
	}
	if i+1 < len(list) {
		to = list[i+1].StartedAt
	}
	return from, to
}

func inWindow(ms, from, to int64) bool { return ms >= from && (to == 0 || ms < to) }

// runResults keeps the stored results inside a run's window: answers and
// text entries in the latest round of each slide within the window, the
// participants who joined or answered then, and the Q&A questions asked
// then with their votes, replies and labels. rounds is the round shown of
// every slide (-1 for slides without answers in the run).
func runResults(p *model.Presentation, res *store.Results, from, to int64) (*store.Results, map[string]int) {
	rounds := map[string]int{}
	for _, sl := range p.Slides {
		rounds[sl.ID] = -1
	}
	for _, r := range res.Responses {
		if inWindow(r.CreatedAt, from, to) {
			rounds[r.SlideID] = max(rounds[r.SlideID], r.Round)
		}
	}
	for _, e := range res.Entries {
		if inWindow(e.CreatedAt, from, to) {
			rounds[e.SlideID] = max(rounds[e.SlideID], e.Round)
		}
	}
	out := &store.Results{Labels: res.Labels}
	pids := map[string]bool{}
	for _, r := range res.Responses {
		if inWindow(r.CreatedAt, from, to) && r.Round == rounds[r.SlideID] {
			out.Responses = append(out.Responses, r)
			pids[r.ParticipantID] = true
		}
	}
	for _, e := range res.Entries {
		if inWindow(e.CreatedAt, from, to) && e.Round == rounds[e.SlideID] {
			out.Entries = append(out.Entries, e)
			pids[e.ParticipantID] = true
		}
	}
	qs := map[string]bool{}
	for _, q := range res.Questions {
		if inWindow(q.CreatedAt, from, to) {
			out.Questions = append(out.Questions, q)
			qs[q.ID] = true
			pids[q.ParticipantID] = true
		}
	}
	for _, v := range res.Votes {
		if qs[v.QuestionID] {
			out.Votes = append(out.Votes, v)
		}
	}
	for _, r := range res.Replies {
		if qs[r.QuestionID] {
			out.Replies = append(out.Replies, r)
		}
	}
	for _, l := range res.LabelLinks {
		if qs[l.QuestionID] {
			out.LabelLinks = append(out.LabelLinks, l)
		}
	}
	for _, pt := range res.Participants {
		if pids[pt.ID] || inWindow(pt.CreatedAt, from, to) {
			out.Participants = append(out.Participants, pt)
		}
	}
	return out, rounds
}

// runSource is where a results request takes its results from: the live
// session, or one run restored into a detached session.
type runSource struct {
	sess *live.Session
	// stored is nil for the live results (the caller loads them).
	stored *store.Results
	run    *store.RunSession
}

// resultsSource resolves the optional run query parameter of a results
// request on p (already access checked). It writes an error and returns
// false when the run is malformed or not a run of p.
func (s *Server) resultsSource(w http.ResponseWriter, r *http.Request, p *model.Presentation) (*runSource, bool) {
	sid := r.URL.Query().Get("run")
	if sid == "" {
		sess, err := s.live.Get(r.Context(), p.ID)
		if err != nil {
			s.fail(w, r, err)
			return nil, false
		}
		return &runSource{sess: sess}, true
	}
	if !model.ValidID(sid) {
		writeErr(w, http.StatusBadRequest, "invalid", "run must be a session id")
		return nil, false
	}
	src, err := s.runSession(r.Context(), p, sid)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	if src == nil {
		writeErr(w, http.StatusNotFound, "not_found", "unknown session")
		return nil, false
	}
	return src, true
}

// runSession restores run sid of p into a detached session (nil when p
// has no such run).
func (s *Server) runSession(ctx context.Context, p *model.Presentation, sid string) (*runSource, error) {
	s.live.Flush()
	res, err := s.store.LoadResults(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	list, err := s.runSessions(ctx, p, res)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID != sid {
			continue
		}
		from, to := runWindow(list, i)
		stored, rounds := runResults(p, res, from, to)
		st, err := s.live.StoredState(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if i+1 < len(list) {
			// Word cloud moderation, phases and puzzles of the presenter
			// state belong to the current run.
			st = live.State{SlideIndex: st.SlideIndex, Teams: st.Teams, MergeWords: st.MergeWords, QuizSeed: st.QuizSeed}
		}
		st.Rounds = rounds
		rs := list[i]
		return &runSource{sess: s.live.Detached(p, st, stored), stored: stored, run: &rs}, nil
	}
	return nil, nil
}

// runRef is the run a results response or export is for.
type runRef struct {
	ID        string `json:"id"`
	Seq       int    `json:"seq"`
	Label     string `json:"label"`
	StartedAt int64  `json:"started_at"`
	EndedAt   int64  `json:"ended_at"`
}

func (src *runSource) ref() *runRef {
	if src.run == nil {
		return nil
	}
	return &runRef{ID: src.run.ID, Seq: src.run.Seq, Label: src.run.Label, StartedAt: src.run.StartedAt, EndedAt: src.run.EndedAt}
}

// fileSuffix names the run in a download ("" for the live results).
func (src *runSource) fileSuffix() string {
	if src.run == nil {
		return ""
	}
	return "-session-" + strconv.Itoa(src.run.Seq)
}

// auditDetail adds the run to an export's audit detail.
func (src *runSource) auditDetail(d map[string]any) map[string]any {
	if src.run != nil {
		d["session"] = src.run.ID
	}
	return d
}

// ---- the Sessions list ----

// runItem is one run in the Sessions list.
type runItem struct {
	ID                string `json:"id"`
	Seq               int    `json:"seq"`
	Label             string `json:"label"`
	Cohort            string `json:"cohort"`
	PresentationID    string `json:"presentation_id"`
	PresentationTitle string `json:"presentation_title"`
	Access            string `json:"access"`
	StartedAt         int64  `json:"started_at"`
	EndedAt           int64  `json:"ended_at"`
	DurationMS        int64  `json:"duration_ms"`
	// Status is live (being presented now), ended, or open (not ended,
	// not presented now: a new session not started yet, or a server that
	// stopped while presenting).
	Status       string `json:"status"`
	Participants int    `json:"participants"`
	Responses    int    `json:"responses"`
	CanPresent   bool   `json:"can_present"`
}

// runFilter is the Sessions list query.
type runFilter struct {
	query, pres, status, sort string
	from, to                  int64
	page, limit               int
}

func parseRunFilter(r *http.Request) (runFilter, error) {
	q := r.URL.Query()
	f := runFilter{query: strings.ToLower(textutil.Line(q.Get("q"), maxRunQuery)), pres: q.Get("presentation"), status: q.Get("status"),
		sort: cmpOr(q.Get("sort"), "newest"), page: 1, limit: defaultRunPage}
	bad := func(field, msg string) error { return &model.ValidationError{Field: field, Message: msg} }
	if f.pres != "" && !model.ValidID(f.pres) {
		return f, bad("presentation", "invalid presentation")
	}
	switch f.status {
	case "", "live", "ended", "open":
	default:
		return f, bad("status", "status must be live, ended or open")
	}
	switch f.sort {
	case "newest", "oldest", "title", "longest":
	default:
		return f, bad("sort", "sort must be newest, oldest, title or longest")
	}
	for _, d := range []struct {
		key string
		dst *int64
		add int
	}{{"from", &f.from, 0}, {"to", &f.to, 1}} {
		if v := q.Get(d.key); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				return f, bad(d.key, "dates are YYYY-MM-DD")
			}
			*d.dst = t.AddDate(0, 0, d.add).UnixMilli()
		}
	}
	for _, n := range []struct {
		key string
		dst *int
		max int
	}{{"page", &f.page, 1 << 20}, {"limit", &f.limit, maxRunPage}} {
		if v := q.Get(n.key); v != "" {
			i, err := strconv.Atoi(v)
			if err != nil || i < 1 || i > n.max {
				return f, bad(n.key, n.key+" must be between 1 and "+strconv.Itoa(n.max))
			}
			*n.dst = i
		}
	}
	return f, nil
}

func (f runFilter) match(it *runItem) bool {
	switch {
	case f.pres != "" && it.PresentationID != f.pres,
		f.status != "" && it.Status != f.status,
		f.from != 0 && it.StartedAt < f.from,
		f.to != 0 && it.StartedAt >= f.to:
		return false
	}
	if f.query == "" {
		return true
	}
	for _, s := range []string{it.PresentationTitle, it.Label, it.Cohort} {
		if strings.Contains(strings.ToLower(s), f.query) {
			return true
		}
	}
	return false
}

// resultPresentations lists the presentations whose results the caller
// may see, with how they reach each (owner, share role or role): their
// own and those shared with them, or with scope=all every presentation
// for roles that may read any presentation's results.
func (s *Server) resultPresentations(r *http.Request) (map[string]*model.Presentation, map[string]auth.Subject, error) {
	ctx := r.Context()
	u := principalFrom(ctx).user
	pres := map[string]*model.Presentation{}
	subs := map[string]auth.Subject{}
	add := func(p *model.Presentation, share string) {
		sub := auth.Subject{Role: u.Role, UserID: u.ID, OwnerID: p.OwnerID, Share: share}
		if auth.Allowed(sub, auth.ActResults) {
			pres[p.ID], subs[p.ID] = p, sub
		}
	}
	owner := u.ID
	if auth.Can(u.Role, auth.PermResultsAny) && r.URL.Query().Get("scope") == "all" {
		owner = ""
	}
	own, err := s.store.ListPresentations(ctx, owner)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range own {
		add(p, "")
	}
	if owner == "" {
		return pres, subs, nil
	}
	shared, err := s.store.ListSharedWith(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	viaGroups, err := s.store.ListSharedViaGroups(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, sp := range mergeShared(shared, viaGroups) {
		if _, ok := pres[sp.ID]; !ok {
			add(sp.Presentation, sp.Access)
		}
	}
	return pres, subs, nil
}

// handleListRuns is the Sessions list: every run of the presentations
// whose results the caller may see, filtered, sorted and paged. Figures
// are counts only (participants who answered, answers given).
func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	f, err := parseRunFilter(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pres, subs, err := s.resultPresentations(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ids := make([]string, 0, len(pres))
	for id := range pres {
		if f.pres == "" || id == f.pres {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	runs, err := s.store.ListRunSessionsOf(r.Context(), ids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	active := map[string]bool{}
	for _, a := range s.live.Sessions() {
		active[a.PresentationID] = a.Active
	}
	now := s.now().UnixMilli()
	items := []runItem{}
	for i, rs := range runs {
		p := pres[rs.PresentationID]
		latest := i+1 == len(runs) || runs[i+1].PresentationID != rs.PresentationID
		it := runItem{ID: rs.ID, Seq: rs.Seq, Label: rs.Label, Cohort: rs.Cohort, PresentationID: p.ID, PresentationTitle: p.Title,
			Access: accessLabel(subs[p.ID]), StartedAt: rs.StartedAt, EndedAt: rs.EndedAt, Status: "ended",
			CanPresent: auth.Allowed(subs[p.ID], auth.ActPresent)}
		switch {
		case rs.EndedAt > 0:
			it.DurationMS = max(0, rs.EndedAt-rs.StartedAt)
		case latest && !rs.Closed && active[p.ID]:
			it.Status, it.DurationMS = "live", max(0, now-rs.StartedAt)
		case latest && !rs.Closed:
			it.Status = "open"
		}
		if f.match(&it) {
			items = append(items, it)
		}
	}
	sortRuns(items, f.sort)
	total := len(items)
	start := min((f.page-1)*f.limit, total)
	page := items[start:min(start+f.limit, total)]
	if err := s.runFigures(r.Context(), runs, page); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "total": total, "page": f.page, "limit": f.limit,
		"scope_all": auth.Can(principalFrom(r.Context()).user.Role, auth.PermResultsAny)})
}

func sortRuns(items []runItem, by string) {
	sort.SliceStable(items, func(a, b int) bool {
		x, y := items[a], items[b]
		switch by {
		case "oldest":
			if x.StartedAt != y.StartedAt {
				return x.StartedAt < y.StartedAt
			}
		case "title":
			if tx, ty := strings.ToLower(x.PresentationTitle), strings.ToLower(y.PresentationTitle); tx != ty {
				return tx < ty
			}
			if x.Seq != y.Seq {
				return x.Seq > y.Seq
			}
		case "longest":
			if x.DurationMS != y.DurationMS {
				return x.DurationMS > y.DurationMS
			}
		}
		if x.StartedAt != y.StartedAt {
			return x.StartedAt > y.StartedAt
		}
		return x.ID < y.ID
	})
}

// runFigures counts the participants and answers of the runs on a page,
// with one activity query for all their presentations.
func (s *Server) runFigures(ctx context.Context, all []store.RunSession, page []runItem) error {
	if len(page) == 0 {
		return nil
	}
	s.live.Flush()
	byPres := map[string][]store.RunSession{}
	for _, rs := range all {
		byPres[rs.PresentationID] = append(byPres[rs.PresentationID], rs)
	}
	type win struct{ from, to int64 }
	wins := make([]win, len(page))
	since := int64(-1)
	var ids []string
	seen := map[string]bool{}
	for k, it := range page {
		list := byPres[it.PresentationID]
		for i := range list {
			if list[i].ID == it.ID {
				wins[k].from, wins[k].to = runWindow(list, i)
			}
		}
		if since < 0 || wins[k].from < since {
			since = wins[k].from
		}
		if !seen[it.PresentationID] {
			seen[it.PresentationID] = true
			ids = append(ids, it.PresentationID)
		}
	}
	acts, err := s.store.ListActivity(ctx, ids, since)
	if err != nil {
		return err
	}
	pids := make([]map[string]bool, len(page))
	onPage := map[string][]int{}
	for k := range page {
		pids[k] = map[string]bool{}
		onPage[page[k].PresentationID] = append(onPage[page[k].PresentationID], k)
	}
	for _, a := range acts {
		for _, k := range onPage[a.PresentationID] {
			if inWindow(a.CreatedAt, wins[k].from, wins[k].to) {
				page[k].Responses++
				pids[k][a.ParticipantID] = true
			}
		}
	}
	for k := range page {
		page[k].Participants = len(pids[k])
	}
	return nil
}
