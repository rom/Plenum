package server

// The scheduler opens and closes the occurrences of scheduled sessions.
// It runs on every node, without a leader:
//
//   - Occurrences are created idempotently (unique schedule + key, INSERT
//     … ON CONFLICT DO NOTHING), so any number of nodes, restarts and clock
//     skew create each one once.
//   - Opening and closing touch the live session, so only the node that
//     runs (or can take) the presentation's session does them; a node
//     whose live manager says the session runs elsewhere leaves the work
//     to that node's scheduler.
//   - Every status change is a conditional update from the expected status
//     (scheduled → opening → open → closed); exactly one node wins it. A
//     claim whose node died is taken over after claimStale; opening is
//     idempotent (the session of an occurrence has the occurrence's id).
//
// Each occurrence is one session (run) of the presentation with its own
// results, so the results, report, breakdown and trend analytics work per
// occurrence as for any session.

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/schedule"
	"github.com/rom/plenum/internal/store"
)

const (
	// claimStale is when an "opening" claim counts as abandoned.
	claimStale = 2 * time.Minute
	// schedulerBatch bounds the occurrences handled per kind and tick.
	schedulerBatch = 500
	// materialiseMax bounds the occurrences created per schedule and tick.
	materialiseMax = 200
)

// runScheduler runs the scheduler until ctx ends.
func (s *Server) runScheduler(ctx context.Context) {
	if !s.cfg().Scheduler.Enabled {
		return
	}
	t := time.NewTicker(s.cfg().Scheduler.Interval)
	defer t.Stop()
	s.schedulerTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.schedKick:
		}
		s.schedulerTick(ctx)
	}
}

// kickScheduler runs a tick soon (after an edit) instead of waiting for
// the interval.
func (s *Server) kickScheduler() {
	select {
	case s.schedKick <- struct{}{}:
	default:
	}
}

// schedulerTick does one round of work. It is safe to run concurrently on
// several nodes (and in tests, several times on one).
func (s *Server) schedulerTick(ctx context.Context) {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	now := s.now()
	list, err := s.store.ListSchedules(ctx)
	if err != nil {
		s.log.Error("scheduler: listing schedules failed", "err", err)
		return
	}
	byID := make(map[string]*store.Schedule, len(list))
	for _, x := range list {
		byID[x.ID] = x
	}
	// Schedules relative to another one's occurrences come last, so they
	// see the occurrences their parent got in this tick.
	slices.SortStableFunc(list, func(a, b *store.Schedule) int {
		return boolInt(a.AnchorPresentation != "") - boolInt(b.AnchorPresentation != "")
	})
	for _, x := range list {
		if err := s.materialise(ctx, x, now); err != nil {
			s.log.Error("scheduler: creating occurrences failed", "presentation", x.PresentationID, "err", err)
		}
	}
	s.openDue(ctx, byID, now)
	s.closeDue(ctx, byID, now)
	s.sendReminders(ctx, byID, now)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// materialise creates the occurrences of x from the start of its current
// version (or the catch-up window) to the lookahead.
func (s *Server) materialise(ctx context.Context, x *store.Schedule, now time.Time) error {
	if err := s.store.DeleteStaleOccurrences(ctx, x.ID, x.Version); err != nil {
		return err
	}
	if x.Paused {
		return nil
	}
	sp, err := parseSpec(x)
	if err != nil {
		return err
	}
	from := later(time.UnixMilli(x.UpdatedAt), now.Add(-s.cfg().Scheduler.CatchUpWindow))
	to := now.Add(s.cfg().Scheduler.Lookahead)
	put := func(key int64, start time.Time) error {
		o := &store.Occurrence{ScheduleID: x.ID, PresentationID: x.PresentationID, Key: key, Version: x.Version, StartsAt: start.UnixMilli()}
		if e := sp.End(start); !e.IsZero() {
			o.EndsAt = e.UnixMilli()
		}
		if sp.ReminderMinutes > 0 {
			o.RemindAt = start.Add(-time.Duration(sp.ReminderMinutes) * time.Minute).UnixMilli()
		}
		_, err := s.store.InsertOccurrence(ctx, o)
		return err
	}
	off := time.Duration(sp.Start.OffsetMinutes) * time.Minute
	switch {
	case !sp.Relative():
		for _, t := range sp.Between(from, to, materialiseMax) {
			if err := put(t.UnixMilli(), t); err != nil {
				return err
			}
		}
	case sp.Start.Anchor == schedule.AnchorOccurrence:
		parent, err := s.store.ScheduleOf(ctx, sp.Start.Presentation)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		pl, err := s.store.OccurrencesOf(ctx, parent.ID, from.Add(-off).UnixMilli(), to.Add(-off).UnixMilli(), materialiseMax)
		if err != nil {
			return err
		}
		for _, po := range pl {
			if po.Status == store.OccSkipped || po.Status == store.OccMissed {
				continue
			}
			if err := put(po.Key, time.UnixMilli(po.StartsAt).Add(off)); err != nil {
				return err
			}
		}
	case sp.Start.Anchor == schedule.AnchorSessionEnd:
		runs, err := s.store.ListRunSessions(ctx, sp.Start.Presentation)
		if err != nil {
			return err
		}
		for _, rs := range runs {
			// The first session of the anchor that ended after this
			// version was saved. The key is the version: once per edit.
			if rs.EndedAt > x.UpdatedAt {
				start := time.UnixMilli(rs.EndedAt).Add(off)
				if !start.Before(now.Add(-s.cfg().Scheduler.CatchUpWindow)) {
					return put(-x.Version, start)
				}
				return nil
			}
		}
	}
	return nil
}

// scheduledSession returns the live session of a presentation for the
// scheduler. A session that sat idle may be unloaded by the live manager
// right after it was returned; KeepAlive and a second lookup make sure the
// scheduler acts on the session that stays loaded.
func (s *Server) scheduledSession(ctx context.Context, pid string) (*live.Session, error) {
	sess, err := s.live.Get(ctx, pid)
	if err != nil {
		return nil, err
	}
	sess.KeepAlive()
	return s.live.Get(ctx, pid)
}

// catchUp returns the policy for missed occurrences of sp.
func (s *Server) catchUp(sp *schedule.Spec) string {
	if sp.CatchUp != "" {
		return sp.CatchUp
	}
	return s.cfg().Scheduler.CatchUp
}

// openDue opens the occurrences whose start has come.
func (s *Server) openDue(ctx context.Context, byID map[string]*store.Schedule, now time.Time) {
	due, err := s.store.OccurrencesWithStatus(ctx, now.UnixMilli(), schedulerBatch, store.OccScheduled, store.OccOpening)
	if err != nil {
		s.log.Error("scheduler: reading due occurrences failed", "err", err)
		return
	}
	// The latest due occurrence of each schedule (catch-up "late" opens
	// only that one).
	latest := map[string]int64{}
	for _, o := range due {
		latest[o.ScheduleID] = max(latest[o.ScheduleID], o.StartsAt)
	}
	nowMS := now.UnixMilli()
	for i := range due {
		o := &due[i]
		x := byID[o.ScheduleID]
		if x == nil || x.Paused || x.Version != o.Version {
			continue
		}
		if o.Status == store.OccOpening && o.ClaimedAt > nowMS-claimStale.Milliseconds() {
			continue // another node is opening it
		}
		sp, err := parseSpec(x)
		if err != nil {
			continue
		}
		late := now.Sub(time.UnixMilli(o.StartsAt)) > s.cfg().Scheduler.Grace
		over := o.EndsAt > 0 && o.EndsAt <= nowMS
		if over || late && (s.catchUp(sp) == schedule.CatchUpSkip || o.StartsAt < latest[o.ScheduleID]) {
			if ok, _ := s.store.MoveOccurrence(ctx, o.ID, o.Status, store.OccMissed, nowMS); ok {
				s.audit(ctx, nil, "scheduler", "schedule.missed", "presentation", o.PresentationID, "success",
					map[string]any{"occurrence": o.Key, "starts_at": o.StartsAt})
			}
			continue
		}
		s.openOccurrence(ctx, o, sp, now)
	}
}

// openOccurrence starts the session of an occurrence: a new session (run)
// with the occurrence's id, after closing whatever ran before.
func (s *Server) openOccurrence(ctx context.Context, o *store.Occurrence, sp *schedule.Spec, now time.Time) {
	nowMS := now.UnixMilli()
	p, err := s.store.GetPresentation(ctx, o.PresentationID)
	if err != nil || p.Archived {
		if err == nil || errors.Is(err, store.ErrNotFound) {
			// Deleted, in the trash or archived: nothing to open.
			s.store.MoveOccurrence(ctx, o.ID, o.Status, store.OccMissed, nowMS)
		}
		return
	}
	sess, err := s.scheduledSession(ctx, p.ID)
	if err != nil {
		// Runs on another node (whose scheduler opens it) or is moving.
		if !errors.As(err, new(*live.OwnedElsewhere)) && !errors.Is(err, live.ErrBusy) {
			s.log.Error("scheduler: loading the session failed", "presentation", p.ID, "err", err)
		}
		return
	}
	won, err := s.store.ClaimOccurrence(ctx, o, s.sched.node, nowMS, nowMS-claimStale.Milliseconds())
	if err != nil || !won {
		return
	}
	// An occurrence still open (no end, or an overlapping window) ends now.
	if open, err := s.store.OccurrencesWithStatus(ctx, nowMS, schedulerBatch, store.OccOpen); err == nil {
		for i := range open {
			if open[i].PresentationID == p.ID && open[i].ID != o.ID {
				s.closeOccurrence(ctx, &open[i], p, sess, now, "next_occurrence")
			}
		}
	}
	if err := s.startRun(ctx, p, sess, o, sp, now); err != nil {
		s.log.Error("scheduler: opening an occurrence failed", "presentation", p.ID, "err", err)
		return // the claim goes stale and is retried
	}
	selfPaced := p.Settings.Pace == "audience"
	if selfPaced || sp.AutoStart {
		if err := sess.Control(live.Control{Action: "start"}); err != nil {
			s.log.Error("scheduler: starting the session failed", "presentation", p.ID, "err", err)
		}
	}
	if ok, err := s.store.MarkOccurrenceOpen(ctx, o.ID, s.sched.node, o.ID, nowMS); err != nil || !ok {
		return
	}
	s.audit(ctx, nil, "scheduler", "schedule.open", "presentation", p.ID, "success",
		map[string]any{"occurrence": o.Key, "session": o.ID, "late_ms": nowMS - o.StartsAt, "auto_start": selfPaced || sp.AutoStart})
	if !selfPaced && !sp.AutoStart {
		s.notifyPresenter(ctx, p, o, sp)
	}
}

// startRun begins the session (run) of occurrence o unless it exists (a
// retried claim): results are reset into the history, the previous run is
// closed, and the presentation goes back to its first slide, waiting.
func (s *Server) startRun(ctx context.Context, p *model.Presentation, sess *live.Session, o *store.Occurrence, sp *schedule.Spec, now time.Time) error {
	runMu.Lock()
	list, err := s.store.ListRunSessions(ctx, p.ID)
	if err != nil {
		runMu.Unlock()
		return err
	}
	if slices.ContainsFunc(list, func(rs store.RunSession) bool { return rs.ID == o.ID }) {
		runMu.Unlock()
		return nil
	}
	_ = sess.Control(live.Control{Action: "stop"})
	_ = sess.Control(live.Control{Action: "goto", Index: 0})
	if err := sess.Control(live.Control{Action: "reset_all"}); err != nil {
		runMu.Unlock()
		return err
	}
	if len(list) > 0 {
		if err := s.closeRun(ctx, &list[len(list)-1], now.UnixMilli()); err != nil {
			runMu.Unlock()
			return err
		}
	}
	label := time.UnixMilli(o.StartsAt).In(sp.Location()).Format("2006-01-02 15:04")
	if sp.Label != "" {
		label = sp.Label + " " + label
	}
	rs := store.RunSession{ID: o.ID, PresentationID: p.ID, StartedAt: now.UnixMilli(), Label: label}
	err = s.store.CreateRunSession(ctx, &rs)
	runMu.Unlock()
	if err != nil {
		return err
	}
	if p.Settings.Draw != nil && p.Settings.Draw.Enabled {
		s.drawForRun(ctx, nil, p, rs.ID)
	}
	return nil
}

// closeDue closes occurrences whose window ended, and records those whose
// session the presenter ended.
func (s *Server) closeDue(ctx context.Context, byID map[string]*store.Schedule, now time.Time) {
	nowMS := now.UnixMilli()
	open, err := s.store.OccurrencesWithStatus(ctx, nowMS, schedulerBatch, store.OccOpen)
	if err != nil {
		s.log.Error("scheduler: reading open occurrences failed", "err", err)
		return
	}
	for i := range open {
		o := &open[i]
		if o.EndsAt > 0 && o.EndsAt <= nowMS {
			p, err := s.store.GetPresentation(ctx, o.PresentationID)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					s.store.MoveOccurrence(ctx, o.ID, store.OccOpen, store.OccClosed, nowMS)
				}
				continue
			}
			sess, err := s.scheduledSession(ctx, p.ID)
			if err != nil {
				continue // the owner node closes it
			}
			s.closeOccurrence(ctx, o, p, sess, now, "window_end")
			continue
		}
		if o.EndsAt == 0 {
			// No end: the occurrence is over once the presenter ended
			// its session (or a new session replaced it).
			runs, err := s.store.ListRunSessions(ctx, o.PresentationID)
			if err != nil {
				continue
			}
			idx := slices.IndexFunc(runs, func(rs store.RunSession) bool { return rs.ID == o.SessionID })
			if idx < 0 || runs[idx].EndedAt > 0 || runs[idx].Closed {
				if ok, _ := s.store.MoveOccurrence(ctx, o.ID, store.OccOpen, store.OccClosed, nowMS); ok {
					s.audit(ctx, nil, "scheduler", "schedule.close", "presentation", o.PresentationID, "success",
						map[string]any{"occurrence": o.Key, "reason": "session_end"})
				}
			}
		}
	}
}

// closeOccurrence stops answering, ends the occurrence's session and sends
// LMS grades, like a presenter pressing "End". The live steps are
// idempotent and come first, so a node that dies half way leaves an open
// occurrence that the next tick closes again.
func (s *Server) closeOccurrence(ctx context.Context, o *store.Occurrence, p *model.Presentation, sess *live.Session, now time.Time, reason string) {
	nowMS := now.UnixMilli()
	runMu.Lock()
	running := false
	if list, err := s.store.ListRunSessions(ctx, p.ID); err == nil && len(list) > 0 {
		last := &list[len(list)-1]
		running = last.ID == o.SessionID
		if running && last.EndedAt == 0 && !last.Closed {
			last.EndedAt = nowMS
			if err := s.store.UpdateRunSession(ctx, last); err != nil {
				s.log.Error("scheduler: ending the session failed", "presentation", p.ID, "err", err)
			}
		}
	}
	if running {
		// Only the occurrence's own session is stopped: a session the
		// presenter started since then is left alone.
		_ = sess.Control(live.Control{Action: "stop"})
	}
	runMu.Unlock()
	ok, err := s.store.MoveOccurrence(ctx, o.ID, store.OccOpen, store.OccClosed, nowMS)
	if err != nil || !ok {
		return
	}
	s.audit(ctx, nil, "scheduler", "schedule.close", "presentation", p.ID, "success", map[string]any{"occurrence": o.Key, "reason": reason})
	if running {
		s.ltiAutoGrades(ctx, nil, p, sess, "occurrence_end")
	}
}

// ---- e-mail ----

// formatWhen formats a start for e-mails: local time and zone name.
func formatWhen(t time.Time, sp *schedule.Spec) string {
	return t.In(sp.Location()).Format("2006-01-02 15:04") + " (" + sp.Timezone + ")"
}

// sendReminders sends the reminders that are due. Each is claimed in the
// database first, so it goes out once whatever the number of nodes.
func (s *Server) sendReminders(ctx context.Context, byID map[string]*store.Schedule, now time.Time) {
	if !s.mailer.enabled.Load() {
		return
	}
	due, err := s.store.DueReminders(ctx, now.UnixMilli(), 50)
	if err != nil {
		s.log.Error("scheduler: reading reminders failed", "err", err)
		return
	}
	for i := range due {
		o := &due[i]
		x := byID[o.ScheduleID]
		if x == nil || x.Paused || x.Version != o.Version {
			continue
		}
		sp, err := parseSpec(x)
		if err != nil {
			continue
		}
		p, err := s.store.GetPresentation(ctx, o.PresentationID)
		if err != nil || p.Archived {
			continue
		}
		recs, err := s.store.ScheduleRecipients(ctx, x.ID)
		if err != nil {
			continue
		}
		if won, err := s.store.ClaimReminder(ctx, o.ID, now.UnixMilli()); err != nil || !won {
			continue
		}
		when := formatWhen(time.UnixMilli(o.StartsAt), sp)
		for j := range recs {
			cal, unsub := s.recipientLinks(&recs[j])
			msg := mail.Render(mail.KindScheduleReminder, mailLang(recs[j].Lang), mail.Data{Product: s.cfg().Branding.ProductName,
				Title: p.Title, When: when, Link: s.link("/j/" + p.Code), Calendar: cal, Unsubscribe: unsub})
			msg.To = recs[j].Email
			s.sched.mail.send(msg)
		}
		s.audit(ctx, nil, "scheduler", "schedule.remind", "presentation", p.ID, "success", map[string]any{"occurrence": o.Key, "recipients": len(recs)})
	}
}

// inviteRecipient sends a new recipient the invitation with the next start.
func (s *Server) inviteRecipient(r interface{ Context() context.Context }, p *model.Presentation, x *store.Schedule, rec *store.ScheduleRecipient) {
	sp, err := parseSpec(x)
	if err != nil {
		return
	}
	ctx := r.Context()
	when := ""
	if cur, err := s.store.CurrentOccurrences(ctx, []string{p.ID}); err == nil {
		if o, ok := cur[p.ID]; ok {
			when = formatWhen(time.UnixMilli(o.StartsAt), sp)
		}
	}
	if when == "" {
		if next := sp.Next(s.now(), 1); len(next) > 0 {
			when = formatWhen(next[0], sp)
		}
	}
	cal, unsub := s.recipientLinks(rec)
	msg := mail.Render(mail.KindScheduleInvite, mailLang(rec.Lang), mail.Data{Product: s.cfg().Branding.ProductName,
		Title: p.Title, When: when, Link: s.link("/j/" + p.Code), Calendar: cal, Unsubscribe: unsub})
	msg.To = rec.Email
	if s.sched.mail.send(msg) {
		_ = s.store.MarkRecipientInvited(ctx, rec.ID, s.now().UnixMilli())
	}
}

// notifyPresenter tells the owner that a presenter-paced occurrence opened
// its waiting room.
func (s *Server) notifyPresenter(ctx context.Context, p *model.Presentation, o *store.Occurrence, sp *schedule.Spec) {
	if !s.mailer.enabled.Load() {
		return
	}
	u, err := s.store.GetUser(ctx, p.OwnerID)
	if err != nil || u.Disabled {
		return
	}
	msg := mail.Render(mail.KindScheduleStart, mailLang(p.Settings.Language), mail.Data{Product: s.cfg().Branding.ProductName,
		Title: p.Title, When: formatWhen(time.UnixMilli(o.StartsAt), sp), Link: s.link("/present/" + p.ID)})
	msg.To = u.Email
	s.sched.mail.send(msg)
}

// mailPump paces schedule e-mails (scheduler.mails_per_minute per node) so
// a reminder to hundreds of recipients does not overflow the outbox. The
// queue is bounded; its goroutine runs only while there is mail.
type mailPump struct {
	s       *Server
	mu      sync.Mutex
	queue   []mail.Message
	running bool
	gap     time.Duration
	sent    int64
	dropped int64
}

const mailQueueMax = 5000

func (m *mailPump) init(s *Server) {
	m.s = s
	m.gap = time.Minute / time.Duration(max(s.cfg().Scheduler.MailsPerMinute, 1))
}

// send queues msg and reports whether it was accepted.
func (m *mailPump) send(msg mail.Message) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.queue) >= mailQueueMax {
		m.dropped++
		m.s.log.Warn("schedule e-mail dropped: queue full")
		return false
	}
	m.queue = append(m.queue, msg)
	if !m.running {
		m.running = true
		m.s.mailer.pending.Add(1)
		go m.run()
	}
	return true
}

func (m *mailPump) run() {
	defer m.s.mailer.pending.Done()
	for {
		m.mu.Lock()
		if len(m.queue) == 0 {
			m.running = false
			m.mu.Unlock()
			return
		}
		msg := m.queue[0]
		m.queue = m.queue[1:]
		m.mu.Unlock()
		// The outbox drops when it is full: wait for room a few times.
		for attempt := 0; attempt < 20 && !m.s.mailer.outbox.Enqueue(msg); attempt++ {
			time.Sleep(m.gap + 100*time.Millisecond)
		}
		m.mu.Lock()
		m.sent++
		m.mu.Unlock()
		time.Sleep(m.gap)
	}
}
