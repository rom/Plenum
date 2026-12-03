package server

// Rehearsal and demo runs (see internal/live/rehearsal.go): a presentation
// played to a simulated audience in a node-local, memory-only sandbox. The
// handlers here start, drive and end runs; the participant endpoints find
// a run's session through its join code like any other session.

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"sync"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// settingDemoDisabled turns demo runs off for the organisation ("1").
const settingDemoDisabled = "rehearsal.demo_disabled"

// rehearsalState is the server's sandbox, created on first use.
type rehearsalState struct {
	once sync.Once
	mu   sync.Mutex
	b    *live.Sandbox
}

// sandbox returns the node's sandbox, starting it on first use.
func (s *Server) sandbox() *live.Sandbox {
	s.reh.once.Do(func() {
		c := s.cfg.Rehearsal
		b := live.NewSandbox(live.SandboxConfig{
			Engine: live.Config{BroadcastInterval: s.cfg.Live.BroadcastInterval, HeartbeatInterval: s.cfg.Live.HeartbeatInterval,
				MaxOpenTextPerSlide: s.cfg.Live.MaxOpenTextPerSlide, MaxQuestionsPerSession: s.cfg.Live.MaxQuestionsPerSession,
				ProfanityMode: moderation.Mode(s.cfg.Moderation.ProfanityFilter)},
			MaxSynthetic: c.MaxSyntheticPerServer, MaxPerRun: c.MaxSyntheticPerRun, MaxRuns: c.MaxRuns,
			MaxDuration: c.MaxDuration, RealJoiners: c.RealJoiners,
		}, moderation.New(s.cfg.Moderation.ExtraWords, s.cfg.Moderation.AllowWords), s.log)
		b.OnExpire = func(run *live.Run, sum *live.Summary) {
			s.audit(context.Background(), nil, "system", "rehearsal.end", "presentation", run.PresentationID, "success",
				map[string]any{"run": run.ID, "mode": string(run.Mode), "reason": "expired", "seconds": int(sum.Seconds),
					"synthetic": sum.Synthetic, "real_participants": sum.RealParticipants})
		}
		if s.cl != nil {
			// Keep the real presentation's lease (and with it the routing of
			// this run's requests) on this node while the run lasts.
			b.OnTick = func(run *live.Run) {
				if sess := s.live.Loaded(run.PresentationID); sess != nil {
					sess.KeepAlive()
				}
			}
		}
		s.reh.mu.Lock()
		s.reh.b = b
		s.reh.mu.Unlock()
	})
	return s.startedSandbox()
}

// startedSandbox returns the sandbox if it was ever used, else nil (the
// participant endpoints must not start it).
func (s *Server) startedSandbox() *live.Sandbox {
	s.reh.mu.Lock()
	defer s.reh.mu.Unlock()
	return s.reh.b
}

// CloseRehearsals ends every run on this node (shutdown).
func (s *Server) CloseRehearsals() {
	if b := s.startedSandbox(); b != nil {
		b.Close()
	}
}

// rehearsalByCode returns the session of a joinable run with this code.
func (s *Server) rehearsalByCode(code string) *live.Session {
	b := s.startedSandbox()
	if b == nil {
		return nil
	}
	return b.ByCode(normalizeCode(code))
}

func (s *Server) demoEnabled(ctx context.Context) bool {
	v, err := s.store.GetSetting(ctx, settingDemoDisabled)
	return err == nil && v != "1"
}

// rehearsalCode picks a join code for a run that no real presentation and
// no other run uses. It starts with the real code (when that leaves room
// for at least two random digits) so that, in cluster mode, any node can
// route a phone to the node that owns the presentation, and it is 12
// digits long: longer than any default code, and its random part keeps it
// unguessable even for people who know the real code.
func (s *Server) rehearsalCode(ctx context.Context, b *live.Sandbox, real string) (string, error) {
	prefix := real
	if len(prefix) > 10 || len(prefix) < 4 {
		prefix = ""
	}
	for i := 0; i < 20; i++ {
		var c string
		if prefix == "" {
			c = store.NewCode(12)
		} else {
			c = prefix + store.NewCode(13 - len(prefix))[1:]
		}
		if b.CodeTaken(c) {
			continue
		}
		_, err := s.store.GetPresentationByCode(ctx, c)
		if errors.Is(err, store.ErrNotFound) {
			return c, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", live.ErrSandboxRuns
}

type rehearsalInfo struct {
	ID             string    `json:"id"`
	PresentationID string    `json:"presentation_id"`
	Title          string    `json:"title"`
	Code           string    `json:"code"`
	Mode           live.Mode `json:"mode"`
	AllowJoin      bool      `json:"allow_join"`
	Participants   int       `json:"participants"`
	StartedAt      int64     `json:"started_at"`
	ExpiresAt      int64     `json:"expires_at"`
}

func infoOf(run *live.Run) rehearsalInfo {
	p := run.Session().Presentation()
	return rehearsalInfo{ID: run.ID, PresentationID: run.PresentationID, Title: p.Title, Code: run.Code, Mode: run.Mode,
		AllowJoin: run.AllowJoin, Participants: run.Session().Snapshot().Rehearsal.Synthetic,
		StartedAt: run.Started.UnixMilli(), ExpiresAt: run.Expires.UnixMilli()}
}

// handleRehearsalSettings tells the web app what may be offered.
func (s *Server) handleRehearsalSettings(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Rehearsal
	writeJSON(w, http.StatusOK, map[string]any{"enabled": c.Enabled, "demo_enabled": c.Enabled && s.demoEnabled(r.Context()),
		"max_participants": c.MaxSyntheticPerRun, "default_participants": min(live.DefaultSimParticipants, c.MaxSyntheticPerRun),
		"default_skill": live.DefaultSimSkill, "real_joiners": c.RealJoiners})
}

func (s *Server) handleGetDemoSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"demo_enabled": s.demoEnabled(r.Context())})
}

func (s *Server) handlePutDemoSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DemoEnabled bool `json:"demo_enabled"`
	}
	if err := decode(w, r, 256, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	v := "1"
	if in.DemoEnabled {
		v = "0"
	}
	if err := s.store.PutSetting(r.Context(), settingDemoDisabled, v, principalFrom(r.Context()).user.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "rehearsal.settings", "setting", settingDemoDisabled, "success", map[string]any{"demo_enabled": in.DemoEnabled})
	writeJSON(w, http.StatusOK, map[string]any{"demo_enabled": in.DemoEnabled})
}

type startRehearsalInput struct {
	Mode         live.Mode `json:"mode"`
	Participants *int      `json:"participants"`
	Skill        *float64  `json:"skill"`
	Speed        *float64  `json:"speed"`
	Seed         *uint64   `json:"seed"`
	AllowJoin    *bool     `json:"allow_join"`
}

// handleStartRehearsal starts a rehearsal or demo run of a presentation.
// Anyone who may present it may rehearse it; viewers and moderators may
// not.
func (s *Server) handleStartRehearsal(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	c := s.cfg.Rehearsal
	if !c.Enabled {
		writeErr(w, http.StatusForbidden, "rehearsal_disabled", "rehearsals are turned off on this server")
		return
	}
	var in startRehearsalInput
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Mode == "" {
		in.Mode = live.ModeRehearsal
	}
	if in.Mode != live.ModeRehearsal && in.Mode != live.ModeDemo {
		s.fail(w, r, &model.ValidationError{Field: "mode", Message: "must be rehearsal or demo"})
		return
	}
	if in.Mode == live.ModeDemo && !s.demoEnabled(r.Context()) {
		writeErr(w, http.StatusForbidden, "demo_disabled", "demo mode is turned off for this organisation")
		return
	}
	opt := live.SimOptions{Participants: min(live.DefaultSimParticipants, c.MaxSyntheticPerRun), Skill: live.DefaultSimSkill, Speed: 1}
	if in.Participants != nil {
		if *in.Participants < 0 || *in.Participants > c.MaxSyntheticPerRun {
			s.fail(w, r, &model.ValidationError{Field: "participants", Message: "must be between 0 and the server's maximum"})
			return
		}
		opt.Participants = *in.Participants
	}
	if in.Skill != nil {
		if math.IsNaN(*in.Skill) || *in.Skill < 0 || *in.Skill > 1 {
			s.fail(w, r, &model.ValidationError{Field: "skill", Message: "must be between 0 and 1"})
			return
		}
		opt.Skill = *in.Skill
	}
	if in.Speed != nil {
		if math.IsNaN(*in.Speed) || *in.Speed < live.MinSimSpeed || *in.Speed > live.MaxSimSpeed {
			s.fail(w, r, &model.ValidationError{Field: "speed", Message: "must be between 0.5 and 8"})
			return
		}
		opt.Speed = *in.Speed
	}
	if in.Seed != nil {
		opt.Seed = *in.Seed
	} else {
		opt.Seed = randSeed()
	}
	allow := in.AllowJoin == nil || *in.AllowJoin
	u := principalFrom(r.Context()).user
	if s.rehLim != nil && !s.rehLim.Allow(u.ID) {
		w.Header().Set("Retry-After", "120")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "you have started many rehearsals; please wait a little")
		return
	}
	if s.cl != nil {
		// Take (or confirm) the presentation's lease so this node stays
		// the one that requests for the run are routed to.
		if _, err := s.live.Get(r.Context(), p.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	b := s.sandbox()
	code, err := s.rehearsalCode(r.Context(), b, p.Code)
	if err != nil {
		s.failRehearsal(w, r, err)
		return
	}
	run, err := b.Start(r.Context(), live.StartOptions{Presentation: p, Mode: in.Mode, Owner: u.ID, Code: code, AllowJoin: allow, Sim: opt})
	if err != nil {
		s.failRehearsal(w, r, err)
		return
	}
	s.metrics.Add("plenum_rehearsals_started_total", "Rehearsal and demo runs started, by mode.", 1, "mode", string(in.Mode))
	s.audit(r.Context(), r, "", "rehearsal.start", "presentation", p.ID, "success",
		map[string]any{"run": run.ID, "mode": string(in.Mode), "participants": opt.Participants, "allow_join": allow})
	writeJSON(w, http.StatusCreated, infoOf(run))
}

func (s *Server) failRehearsal(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, live.ErrSandboxBusy), errors.Is(err, live.ErrSandboxRuns):
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusServiceUnavailable, "rehearsal_busy", err.Error())
	default:
		s.fail(w, r, err)
	}
}

// handleListRehearsals lists the caller's own runs on this node.
func (s *Server) handleListRehearsals(w http.ResponseWriter, r *http.Request) {
	out := []rehearsalInfo{}
	if b := s.startedSandbox(); b != nil {
		me := principalFrom(r.Context()).user.ID
		for _, run := range b.List() {
			if run.Owner == me {
				out = append(out, infoOf(run))
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// rehearsalRun authorises a request for a run: only the person who started
// it, and only while they may still present the presentation. Anything
// else is "not found".
func (s *Server) rehearsalRun(w http.ResponseWriter, r *http.Request) (*live.Run, *model.Presentation, bool) {
	var run *live.Run
	if b := s.startedSandbox(); b != nil {
		run = b.Get(r.PathValue("rid"))
	}
	u := principalFrom(r.Context()).user
	if run == nil || run.Owner != u.ID {
		writeErr(w, http.StatusNotFound, "not_found", "this rehearsal has ended")
		return nil, nil, false
	}
	p, err := s.store.GetPresentation(r.Context(), run.PresentationID)
	if errors.Is(err, store.ErrNotFound) {
		s.startedSandbox().End(run.ID)
		writeErr(w, http.StatusNotFound, "not_found", "this rehearsal has ended")
		return nil, nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	sub, err := s.subjectFor(r.Context(), u, p)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	if !auth.Allowed(sub, auth.ActPresent) {
		writeErr(w, http.StatusNotFound, "not_found", "this rehearsal has ended")
		return nil, nil, false
	}
	return run, p, true
}

func (s *Server) handleRehearsalSnapshot(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, run.Session().Snapshot())
}

func (s *Server) handleRehearsalStream(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	s.stream(w, r, run.Session(), live.AudiencePresenter)
}

func (s *Server) handleRehearsalWS(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	s.wsStream(w, r, run.Session(), live.AudiencePresenter)
}

// handleRehearsalControl applies presenter commands to the run. Nothing is
// audited per command: the run leaves no data behind.
func (s *Server) handleRehearsalControl(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	var c live.Control
	if err := decode(w, r, 4096, &c); err != nil {
		s.fail(w, r, err)
		return
	}
	sess := run.Session()
	if err := sess.Control(c); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// handleRehearsalProjector changes projector mode and text size of the
// run's copy only.
func (s *Server) handleRehearsalProjector(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	var in projectorInput
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	sess := run.Session()
	p := sess.Presentation()
	if in.Enabled != nil {
		p.Settings.ProjectorMode = *in.Enabled
	}
	if in.Scale != nil {
		if *in.Scale < model.ProjectorScaleMin || *in.Scale > model.ProjectorScaleMax {
			s.fail(w, r, &model.ValidationError{Field: "scale", Message: "must be between 80 and 160"})
			return
		}
		p.Settings.ProjectorScale = *in.Scale
	}
	sess.UpdatePresentation(&p)
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// handleRehearsalQA applies Q&A moderation in the run.
func (s *Server) handleRehearsalQA(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	var a live.QAAction
	if err := decode(w, r, maxQABody, &a); err != nil {
		s.fail(w, r, err)
		return
	}
	if !validQAAction(a.Action) || a.Action == "assign" {
		s.fail(w, r, live.ErrBadAction)
		return
	}
	me := principalFrom(r.Context()).user
	sess := run.Session()
	id, err := sess.Moderate(a, live.QAActor{ID: me.ID, Name: displayName(me)})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "frame": sess.Snapshot()})
}

// handleRehearsalSim pauses, resumes or speeds up the simulated audience.
func (s *Server) handleRehearsalSim(w http.ResponseWriter, r *http.Request) {
	run, _, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	var in struct {
		Paused *bool    `json:"paused"`
		Speed  *float64 `json:"speed"`
	}
	if err := decode(w, r, 256, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Speed != nil && (math.IsNaN(*in.Speed) || *in.Speed < live.MinSimSpeed || *in.Speed > live.MaxSimSpeed) {
		s.fail(w, r, &model.ValidationError{Field: "speed", Message: "must be between 0.5 and 8"})
		return
	}
	if in.Paused != nil {
		run.Simulator().SetPaused(*in.Paused)
	}
	if in.Speed != nil {
		run.Simulator().SetSpeed(*in.Speed)
	}
	writeJSON(w, http.StatusOK, run.Session().Snapshot())
}

// handleEndRehearsal ends a run, discarding everything, and returns the
// summary (shown to the presenter once, never stored).
func (s *Server) handleEndRehearsal(w http.ResponseWriter, r *http.Request) {
	run, p, ok := s.rehearsalRun(w, r)
	if !ok {
		return
	}
	sum := s.startedSandbox().End(run.ID)
	if sum == nil {
		writeErr(w, http.StatusNotFound, "not_found", "this rehearsal has ended")
		return
	}
	s.audit(r.Context(), r, "", "rehearsal.end", "presentation", p.ID, "success",
		map[string]any{"run": run.ID, "mode": string(run.Mode), "reason": "ended", "seconds": int(sum.Seconds),
			"synthetic": sum.Synthetic, "real_participants": sum.RealParticipants, "title": textutil.Line(p.Title, 80)})
	writeJSON(w, http.StatusOK, sum)
}

func randSeed() uint64 {
	var b [8]byte
	_, _ = crand.Read(b[:])
	return binary.LittleEndian.Uint64(b[:])
}
