package server

// Scheduled and recurring sessions: the presenter API (definition, pause,
// skip, recipients, calendar), the recipients' calendar and unsubscribe
// links, and the participant waiting page. The scheduler that opens and
// closes occurrences is in scheduler.go; see docs/ARCHITECTURE.md
// "Scheduled sessions".

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/schedule"
	"github.com/rom/plenum/internal/store"
)

const (
	// maxScheduleBody bounds a schedule definition request.
	maxScheduleBody = 8 << 10
	// maxRecipientsPerRequest bounds one "add recipients" request.
	maxRecipientsPerRequest = 100
	// schedulePreview is how many upcoming occurrences the API lists.
	schedulePreview = 20
	// scheduleHistory is how many past occurrences the API lists.
	scheduleHistory = 20
	// pastStartSlack lets a single start that is just now (or a minute ago)
	// be saved; it opens at once.
	pastStartSlack = time.Minute
)

// scheduleState holds the signers of recipients' links and the limits of
// the schedule endpoints.
type scheduleState struct {
	node        string
	unsubscribe *auth.Signer       // unsubscribe links (payload: recipient id)
	calendar    *auth.Signer       // calendar links (payload: recipient id)
	invites     *ratelimit.Limiter // invitations per user
	public      *ratelimit.Limiter // recipient links per address (nil: off)
	mail        mailPump
}

func (s *Server) initSchedule(secret []byte) {
	st := &s.sched
	st.node = s.cfg().Cluster.NodeID
	if !s.cfg().Cluster.Enabled || st.node == "" {
		st.node = "n-" + model.NewID()
	}
	st.unsubscribe = auth.NewSigner(secret, "schedule-unsubscribe")
	st.calendar = auth.NewSigner(secret, "schedule-calendar")
	// Invitations: at most 300 addresses per user and hour, so a
	// presenter cannot use Plenum to send bulk mail.
	st.invites = s.rl.New("schedule_invite", 5, 300, 100000)
	if s.cfg().RateLimit.Enabled {
		st.public = s.rl.New("schedule_link", 30, 10, 100000)
	}
	st.mail.init(s)
}

// ---- views ----

type scheduleView struct {
	ID        string        `json:"id"`
	Version   int64         `json:"version"`
	Paused    bool          `json:"paused"`
	UpdatedAt int64         `json:"updated_at"`
	Spec      schedule.Spec `json:"spec"`
}

type occurrenceView struct {
	Key       int64  `json:"key"`
	StartsAt  int64  `json:"starts_at"`
	EndsAt    int64  `json:"ends_at,omitempty"`
	Status    string `json:"status"`
	SessionID string `json:"session_id,omitempty"`
	OpenedAt  int64  `json:"opened_at,omitempty"`
	ClosedAt  int64  `json:"closed_at,omitempty"`
	// Planned is set for an upcoming occurrence that is computed from the
	// definition but not stored yet.
	Planned bool `json:"planned,omitempty"`
}

type scheduleResponse struct {
	Schedule    *scheduleView    `json:"schedule"`
	Occurrences []occurrenceView `json:"occurrences"`
	Recipients  int              `json:"recipients"`
	Mail        bool             `json:"mail"`
	CanEdit     bool             `json:"can_edit"`
	CatchUp     string           `json:"catch_up_default"`
	Enabled     bool             `json:"scheduler_enabled"`
	ServerTime  int64            `json:"server_time"`
}

func parseSpec(x *store.Schedule) (*schedule.Spec, error) {
	var sp schedule.Spec
	if err := json.Unmarshal([]byte(x.Spec), &sp); err != nil {
		return nil, err
	}
	return &sp, nil
}

func occView(o store.Occurrence) occurrenceView {
	return occurrenceView{Key: o.Key, StartsAt: o.StartsAt, EndsAt: o.EndsAt, Status: o.Status, SessionID: o.SessionID,
		OpenedAt: o.OpenedAt, ClosedAt: o.ClosedAt}
}

// plannedStarts computes the upcoming starts of a schedule (not stored
// yet): from its rule, or from the parent's for a start relative to
// another presentation's occurrences.
func (s *Server) plannedStarts(r *http.Request, x *store.Schedule, sp *schedule.Spec, from time.Time, n int) []time.Time {
	if !sp.Relative() {
		return sp.Next(from, n)
	}
	if sp.Start.Anchor != schedule.AnchorOccurrence {
		return nil
	}
	parent, err := s.store.ScheduleOf(r.Context(), sp.Start.Presentation)
	if err != nil || parent.Paused {
		return nil
	}
	psp, err := parseSpec(parent)
	if err != nil {
		return nil
	}
	off := time.Duration(sp.Start.OffsetMinutes) * time.Minute
	var out []time.Time
	for _, t := range psp.Next(from.Add(-off), n) {
		out = append(out, t.Add(off))
	}
	return out
}

// occurrenceList merges stored occurrences with the planned ones.
func (s *Server) occurrenceList(r *http.Request, x *store.Schedule, sp *schedule.Spec) ([]occurrenceView, error) {
	now := s.now()
	ctx := r.Context()
	past, err := s.store.RecentOccurrences(ctx, x.ID, now.UnixMilli(), scheduleHistory)
	if err != nil {
		return nil, err
	}
	slices.Reverse(past)
	future, err := s.store.OccurrencesOf(ctx, x.ID, now.UnixMilli(), 1<<62, schedulePreview)
	if err != nil {
		return nil, err
	}
	out := make([]occurrenceView, 0, len(past)+schedulePreview)
	seen := map[int64]bool{}
	for _, o := range append(past, future...) {
		out = append(out, occView(o))
		seen[o.Key] = true
	}
	if x.Paused {
		return out, nil
	}
	from := later(now, time.UnixMilli(x.UpdatedAt))
	for _, t := range s.plannedStarts(r, x, sp, from, schedulePreview) {
		k := t.UnixMilli()
		if seen[k] || sp.Relative() && seen[k-int64(sp.Start.OffsetMinutes)*60000] {
			continue
		}
		v := occurrenceView{Key: k, StartsAt: k, Status: store.OccScheduled, Planned: true}
		if sp.Relative() {
			// A child's key is its parent occurrence's key.
			v.Key = k - int64(sp.Start.OffsetMinutes)*60000
		}
		if e := sp.End(t); !e.IsZero() {
			v.EndsAt = e.UnixMilli()
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b occurrenceView) int {
		switch {
		case a.StartsAt < b.StartsAt:
			return -1
		case a.StartsAt > b.StartsAt:
			return 1
		}
		return 0
	})
	// Keep the history plus a bounded number of upcoming ones.
	upcoming := 0
	keep := out[:0]
	for _, v := range out {
		if v.StartsAt >= now.UnixMilli() {
			if upcoming >= schedulePreview {
				continue
			}
			upcoming++
		}
		keep = append(keep, v)
	}
	return keep, nil
}

func (s *Server) writeSchedule(w http.ResponseWriter, r *http.Request, p *model.Presentation, sub auth.Subject) {
	resp := scheduleResponse{Occurrences: []occurrenceView{}, Mail: s.mailer.enabled.Load(), CanEdit: auth.Allowed(sub, auth.ActPresent),
		CatchUp: s.cfg().Scheduler.CatchUp, Enabled: s.cfg().Scheduler.Enabled, ServerTime: s.now().UnixMilli()}
	x, err := s.store.ScheduleOf(r.Context(), p.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusOK, resp)
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}
	sp, err := parseSpec(x)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	resp.Schedule = &scheduleView{ID: x.ID, Version: x.Version, Paused: x.Paused, UpdatedAt: x.UpdatedAt, Spec: *sp}
	if resp.Occurrences, err = s.occurrenceList(r, x, sp); err != nil {
		s.fail(w, r, err)
		return
	}
	if resp.CanEdit {
		rec, err := s.store.ScheduleRecipients(r.Context(), x.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		resp.Recipients = len(rec)
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---- presenter API ----

func (s *Server) handleGetSchedule(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActRead)
	if !ok {
		return
	}
	s.writeSchedule(w, r, p, sub)
}

// handlePutSchedule creates or replaces the schedule of a presentation.
func (s *Server) handlePutSchedule(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActPresent)
	if !ok {
		return
	}
	var sp schedule.Spec
	if err := decode(w, r, maxScheduleBody, &sp); err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.now()
	if err := sp.Normalize(now); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.checkAnchor(r, p, &sp); err != nil {
		s.fail(w, r, err)
		return
	}
	if !sp.Repeats() && !sp.Relative() {
		// A single start must not be in the past: it would open at once
		// and reset whatever runs now.
		if first := sp.Next(time.Time{}, 1); len(first) == 0 || first[0].Before(now.Add(-pastStartSlack)) {
			s.fail(w, r, &model.ValidationError{Field: "start.at", Message: "the start is in the past"})
			return
		}
	} else if sp.Repeats() && len(sp.Next(now, 1)) == 0 {
		s.fail(w, r, &model.ValidationError{Field: "recurrence", Message: "the schedule has no start in the future"})
		return
	}
	doc, _ := json.Marshal(sp)
	x := &store.Schedule{PresentationID: p.ID, Spec: string(doc), CreatedBy: principalFrom(r.Context()).user.ID}
	if sp.Relative() {
		x.AnchorPresentation = sp.Start.Presentation
	}
	if err := s.store.SaveSchedule(r.Context(), x); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "schedule.save", "presentation", p.ID, "success", map[string]any{"version": x.Version,
		"kind": sp.Start.Kind, "anchor": sp.Start.Anchor, "repeats": sp.Repeats(), "timezone": sp.Timezone})
	s.kickScheduler()
	s.writeSchedule(w, r, p, sub)
}

// checkAnchor verifies the presentation a relative start depends on: the
// caller must be allowed to present it (its timing is not public), it is
// another presentation, and an occurrence anchor's schedule is not itself
// anchored to occurrences (no chains, so no cycles).
func (s *Server) checkAnchor(r *http.Request, p *model.Presentation, sp *schedule.Spec) error {
	if !sp.Relative() {
		return nil
	}
	bad := &model.ValidationError{Field: "start.presentation", Message: "choose another presentation you can present"}
	if sp.Start.Presentation == p.ID {
		return bad
	}
	ap, err := s.store.GetPresentation(r.Context(), sp.Start.Presentation)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return bad
		}
		return err
	}
	sub, err := s.subjectFor(r.Context(), principalFrom(r.Context()).user, ap)
	if err != nil {
		return err
	}
	if !auth.Allowed(sub, auth.ActPresent) {
		return bad
	}
	if sp.Start.Anchor != schedule.AnchorOccurrence {
		return nil
	}
	parent, err := s.store.ScheduleOf(r.Context(), ap.ID)
	if errors.Is(err, store.ErrNotFound) {
		return &model.ValidationError{Field: "start.presentation", Message: "that presentation has no schedule"}
	} else if err != nil {
		return err
	}
	psp, err := parseSpec(parent)
	if err != nil {
		return err
	}
	if psp.Relative() {
		return &model.ValidationError{Field: "start.presentation", Message: "that presentation's schedule is itself relative to another one"}
	}
	return nil
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActPresent)
	if !ok {
		return
	}
	if err := s.store.DeleteSchedule(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "schedule.delete", "presentation", p.ID, "success", nil)
	s.writeSchedule(w, r, p, sub)
}

// handlePauseSchedule pauses (POST …/pause) or resumes (…/resume) it.
func (s *Server) handlePauseSchedule(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActPresent)
	if !ok {
		return
	}
	paused := strings.HasSuffix(r.URL.Path, "/pause")
	x, err := s.store.ScheduleOf(r.Context(), p.ID)
	if err == nil {
		err = s.store.SetSchedulePaused(r.Context(), x.ID, paused)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	action := "schedule.resume"
	if paused {
		action = "schedule.pause"
	}
	s.audit(r.Context(), r, "", action, "presentation", p.ID, "success", nil)
	s.kickScheduler()
	s.writeSchedule(w, r, p, sub)
}

// handleSkipOccurrence skips (…/skip) one upcoming occurrence, or restores
// (…/restore) a skipped one. The key is the occurrence's key as listed.
func (s *Server) handleSkipOccurrence(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActPresent)
	if !ok {
		return
	}
	key, err := strconv.ParseInt(r.PathValue("key"), 10, 64)
	x, xerr := s.store.ScheduleOf(r.Context(), p.ID)
	if err != nil || xerr != nil {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	skip := strings.HasSuffix(r.URL.Path, "/skip")
	ctx := r.Context()
	o, err := s.store.GetOccurrence(ctx, x.ID, key)
	switch {
	case errors.Is(err, store.ErrNotFound) && skip:
		// Not stored yet: it must be one the definition plans.
		sp, perr := parseSpec(x)
		if perr != nil {
			s.fail(w, r, perr)
			return
		}
		var planned *occurrenceView
		list, lerr := s.occurrenceList(r, x, sp)
		if lerr != nil {
			s.fail(w, r, lerr)
			return
		}
		for i := range list {
			if list[i].Key == key && list[i].Planned {
				planned = &list[i]
			}
		}
		if planned == nil {
			writeErr(w, http.StatusNotFound, "not_found", "no such upcoming occurrence")
			return
		}
		o = &store.Occurrence{ScheduleID: x.ID, PresentationID: p.ID, Key: key, Version: x.Version, StartsAt: planned.StartsAt,
			EndsAt: planned.EndsAt, Status: store.OccSkipped}
		if _, err := s.store.InsertOccurrence(ctx, o); err != nil {
			s.fail(w, r, err)
			return
		}
		// A scheduler may have stored it in the meantime.
		if o, err = s.store.GetOccurrence(ctx, x.ID, key); err != nil {
			s.fail(w, r, err)
			return
		}
	case err != nil:
		s.fail(w, r, err)
		return
	}
	from, to := store.OccScheduled, store.OccSkipped
	if !skip {
		from, to = to, from
	}
	if o.Status != to {
		moved, err := s.store.MoveOccurrence(ctx, o.ID, from, to, s.now().UnixMilli())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !moved {
			writeErr(w, http.StatusConflict, "status", "this occurrence can no longer be changed")
			return
		}
	}
	action := "schedule.restore"
	if skip {
		action = "schedule.skip"
	}
	s.audit(ctx, r, "", action, "presentation", p.ID, "success", map[string]any{"occurrence": key})
	s.writeSchedule(w, r, p, sub)
}

// handleScheduleICS downloads the calendar of the schedule (or of one
// occurrence with ?occurrence=key).
func (s *Server) handleScheduleICS(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	x, err := s.store.ScheduleOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var only *int64
	if v := r.URL.Query().Get("occurrence"); v != "" {
		k, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid", "occurrence must be a key")
			return
		}
		only = &k
	}
	s.writeICS(w, r, p, x, only)
}

func (s *Server) writeICS(w http.ResponseWriter, r *http.Request, p *model.Presentation, x *store.Schedule, only *int64) {
	sp, err := parseSpec(x)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.occurrenceList(r, x, sp)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	host := "plenum"
	if s.publicURL != nil && s.publicURL.Host != "" {
		host = s.publicURL.Host
	}
	join := s.link("/j/" + p.Code)
	var events []schedule.Event
	for _, o := range list {
		if only != nil && o.Key != *only {
			continue
		}
		e := schedule.Event{UID: x.ID + "-" + strconv.FormatInt(o.Key, 10) + "@" + host, Start: time.UnixMilli(o.StartsAt),
			Summary: p.Title, URL: join, Description: join, Cancelled: o.Status == store.OccSkipped || o.Status == store.OccMissed}
		if o.EndsAt > 0 {
			e.End = time.UnixMilli(o.EndsAt)
		}
		events = append(events, e)
	}
	if only != nil && len(events) == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "no such occurrence")
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+safeFilename(p.Title)+`.ics"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(schedule.ICS(s.cfg().Branding.ProductName, events, s.now()))
}

// ---- recipients ----

func (s *Server) scheduleForRecipients(w http.ResponseWriter, r *http.Request) (*model.Presentation, *store.Schedule, bool) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return nil, nil, false
	}
	x, err := s.store.ScheduleOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	return p, x, true
}

func (s *Server) handleListRecipients(w http.ResponseWriter, r *http.Request) {
	_, x, ok := s.scheduleForRecipients(w, r)
	if !ok {
		return
	}
	list, err := s.store.ScheduleRecipients(r.Context(), x.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if list == nil {
		list = []store.ScheduleRecipient{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"recipients": list, "mail": s.mailer.enabled.Load(), "max": store.MaxScheduleRecipients})
}

// handleAddRecipients adds addresses and sends each new one an invitation
// (when mail is configured).
func (s *Server) handleAddRecipients(w http.ResponseWriter, r *http.Request) {
	p, x, ok := s.scheduleForRecipients(w, r)
	if !ok {
		return
	}
	var in struct {
		Emails []string `json:"emails"`
		Lang   string   `json:"lang"`
	}
	if err := decode(w, r, 64<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.Emails) == 0 || len(in.Emails) > maxRecipientsPerRequest {
		s.fail(w, r, &model.ValidationError{Field: "emails", Message: "add between 1 and 100 addresses at a time"})
		return
	}
	lang := in.Lang
	if lang == "" {
		lang = p.Settings.Language
	}
	lang = mailLang(lang)
	clean := make([]string, 0, len(in.Emails))
	for _, e := range in.Emails {
		e = strings.ToLower(strings.TrimSpace(e))
		a, err := mail.ParseAddress(e)
		if err != nil || a.Address != e || len(e) > 254 || strings.ContainsAny(e, "\r\n,;<>\"") {
			s.fail(w, r, &model.ValidationError{Field: "emails", Message: "not an e-mail address: " + truncate(e, 80)})
			return
		}
		clean = append(clean, e)
	}
	me := principalFrom(r.Context()).user
	added := 0
	for _, e := range clean {
		rec := &store.ScheduleRecipient{ScheduleID: x.ID, PresentationID: p.ID, Email: e, Lang: lang}
		isNew, err := s.store.AddScheduleRecipient(r.Context(), rec)
		if errors.Is(err, store.ErrTooManyRecipients) {
			writeErr(w, http.StatusConflict, "limit", "this schedule has too many recipients")
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !isNew {
			continue
		}
		added++
		if s.mailer.enabled.Load() && s.sched.invites.Allow(me.ID) {
			s.inviteRecipient(r, p, x, rec)
		}
	}
	// Addresses are personal data: the audit log records counts only.
	s.audit(r.Context(), r, "", "schedule.recipients_add", "presentation", p.ID, "success", map[string]any{"added": added})
	s.handleListRecipients(w, r)
}

// later returns the later of two times.
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func (s *Server) handleDeleteRecipient(w http.ResponseWriter, r *http.Request) {
	p, x, ok := s.scheduleForRecipients(w, r)
	if !ok {
		return
	}
	rid := r.PathValue("rid")
	if !model.ValidID(rid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.DeleteScheduleRecipient(r.Context(), x.ID, rid); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "schedule.recipient_remove", "presentation", p.ID, "success", nil)
	s.handleListRecipients(w, r)
}

// recipientLinks returns the calendar and unsubscribe links of a recipient.
// The tokens are signed recipient ids: removing the recipient revokes them.
func (s *Server) recipientLinks(rec *store.ScheduleRecipient) (calendar, unsubscribe string) {
	return s.link("/api/v1/schedule/calendar.ics?t=" + s.sched.calendar.Sign(rec.ID)),
		s.link("/unsubscribe#t=" + s.sched.unsubscribe.Sign(rec.ID))
}

// recipientFromToken resolves a recipient link; a removed recipient, a
// forged token and a token of the other kind are all "not found".
func (s *Server) recipientFromToken(w http.ResponseWriter, r *http.Request, sig *auth.Signer, tok string) (*store.ScheduleRecipient, bool) {
	if s.sched.public != nil && !s.sched.public.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests, wait a moment")
		return nil, false
	}
	id, err := sig.Verify(tok)
	if err != nil || !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "this link is not valid any more")
		return nil, false
	}
	rec, err := s.store.ScheduleRecipient(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "this link is not valid any more")
		} else {
			s.fail(w, r, err)
		}
		return nil, false
	}
	return rec, true
}

// handleRecipientCalendar serves a recipient's calendar link.
func (s *Server) handleRecipientCalendar(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.recipientFromToken(w, r, s.sched.calendar, r.URL.Query().Get("t"))
	if !ok {
		return
	}
	p, err := s.store.GetPresentation(r.Context(), rec.PresentationID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	x, err := s.store.ScheduleOf(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex")
	s.writeICS(w, r, p, x, nil)
}

// handleUnsubscribe removes the recipient of an unsubscribe link. The
// answer does not say which presentation or address it was.
func (s *Server) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	rec, ok := s.recipientFromToken(w, r, s.sched.unsubscribe, in.Token)
	if !ok {
		return
	}
	if err := s.store.DeleteScheduleRecipient(r.Context(), rec.ScheduleID, rec.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "recipient", "schedule.unsubscribe", "presentation", rec.PresentationID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"unsubscribed": true})
}

// ---- participants ----

// participantSchedule is what a phone shows while it waits for a
// scheduled start: the start (countdown) and, while open, the end.
type participantSchedule struct {
	Status     string `json:"status"` // upcoming or open
	StartsAt   int64  `json:"starts_at"`
	EndsAt     int64  `json:"ends_at,omitempty"`
	ServerTime int64  `json:"server_time"`
}

// scheduleInfo returns the current or next occurrence of a presentation
// (nil without one, or for a rehearsal run).
func (s *Server) scheduleInfo(r *http.Request, sess *live.Session) *participantSchedule {
	if sess.Rehearsal() != "" {
		return nil
	}
	cur, err := s.store.CurrentOccurrences(r.Context(), []string{sess.ID()})
	if err != nil {
		return nil
	}
	o, ok := cur[sess.ID()]
	if !ok {
		return nil
	}
	ps := &participantSchedule{Status: "upcoming", StartsAt: o.StartsAt, EndsAt: o.EndsAt, ServerTime: s.now().UnixMilli()}
	if o.Status != store.OccScheduled {
		ps.Status = "open"
	}
	return ps
}

// handleParticipantSchedule lets a waiting phone refresh the countdown.
func (s *Server) handleParticipantSchedule(w http.ResponseWriter, r *http.Request, sess *live.Session, _ string) {
	writeJSON(w, http.StatusOK, map[string]any{"schedule": s.scheduleInfo(r, sess)})
}
