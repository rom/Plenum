package server

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"time"

	"github.com/rom/plenum/internal/audit"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/version"
)

type userInput struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Password string `json:"password"`
	Disabled *bool  `json:"disabled"`
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list users")
		return
	}
	if list == nil {
		list = []*store.User{}
	}
	writeJSON(w, http.StatusOK, list)
}

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e && len(e) <= 255
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	in.Email = store.NormalizeEmail(in.Email)
	if !validEmail(in.Email) {
		writeError(w, http.StatusBadRequest, "invalid email address")
		return
	}
	if !config.ValidRoles[in.Role] {
		writeError(w, http.StatusBadRequest, "role must be admin, presenter or auditor")
		return
	}
	u := &store.User{Email: in.Email, Name: slides.CleanText(in.Name, 100), Role: in.Role}
	if in.Password != "" {
		if err := auth.CheckPasswordPolicy(in.Password, s.cfg.Auth.PasswordMinLength); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not hash password")
			return
		}
		u.PasswordHash = h
	}
	if err := s.store.CreateUser(r.Context(), u); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "a user with that email already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not create user")
		return
	}
	s.audit(r, "user.create", "user", u.ID, "success", map[string]any{"email": u.Email, "role": u.Role})
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.UserByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	var in userInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	me := principal(r).User
	changes := map[string]any{}
	if in.Role != "" && in.Role != u.Role {
		if !config.ValidRoles[in.Role] {
			writeError(w, http.StatusBadRequest, "invalid role")
			return
		}
		if u.ID == me.ID {
			writeError(w, http.StatusBadRequest, "you cannot change your own role")
			return
		}
		changes["role"] = map[string]string{"from": u.Role, "to": in.Role}
		u.Role = in.Role
	}
	if in.Name != "" {
		u.Name = slides.CleanText(in.Name, 100)
	}
	if in.Email != "" {
		e := store.NormalizeEmail(in.Email)
		if !validEmail(e) {
			writeError(w, http.StatusBadRequest, "invalid email address")
			return
		}
		u.Email = e
	}
	if in.Disabled != nil && *in.Disabled != u.Disabled {
		if u.ID == me.ID {
			writeError(w, http.StatusBadRequest, "you cannot disable yourself")
			return
		}
		u.Disabled = *in.Disabled
		changes["disabled"] = u.Disabled
	}
	if in.Password != "" {
		if err := auth.CheckPasswordPolicy(in.Password, s.cfg.Auth.PasswordMinLength); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not hash password")
			return
		}
		u.PasswordHash, u.FailedLogins, u.LockedUntil = h, 0, 0
		changes["password"] = "reset"
	}
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "email already in use")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not update user")
		return
	}
	if changes["disabled"] == true || changes["password"] != nil || changes["role"] != nil {
		_ = s.store.DeleteUserSessionsForUser(r.Context(), u.ID)
	}
	s.audit(r, "user.update", "user", u.ID, "success", changes)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == principal(r).User.ID {
		writeError(w, http.StatusBadRequest, "you cannot delete yourself")
		return
	}
	u, err := s.store.UserByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	// Delete owned presentations explicitly (portable cascade).
	ps, _ := s.store.ListPresentations(r.Context(), id)
	for _, p := range ps {
		_ = s.store.DeletePresentation(r.Context(), p.ID)
	}
	_ = s.store.DeleteUserSessionsForUser(r.Context(), id)
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete user")
		return
	}
	s.audit(r, "user.delete", "user", id, "success", map[string]any{"email": u.Email})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleResetMFA(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.UserByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	u.TOTPEnabled, u.TOTPSecret, u.RecoveryCodes = false, "", ""
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		writeError(w, http.StatusInternalServerError, "could not reset MFA")
		return
	}
	_ = s.store.DeleteUserSessionsForUser(r.Context(), u.ID)
	s.audit(r, "user.mfa_reset", "user", u.ID, "success", nil)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.AuditFilter{Action: q.Get("action"), ActorID: q.Get("actor")}
	parse := func(k string) int64 {
		v, _ := strconv.ParseInt(q.Get(k), 10, 64)
		if v < 0 {
			return 0
		}
		return v
	}
	f.Since, f.Until, f.Limit = parse("since"), parse("until"), int(parse("limit"))
	list, err := s.store.ListAudit(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read audit log")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAuditVerify(w http.ResponseWriter, r *http.Request) {
	res, err := audit.Verify(r.Context(), s.store)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "verification failed")
		return
	}
	s.audit(r, "audit.verify", "audit", "", map[bool]string{true: "success", false: "failure"}[res.OK], map[string]any{"checked": res.Checked})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	users, _ := s.store.CountUsers(ctx)
	pres, _ := s.store.CountPresentations(ctx)
	resp, _ := s.store.CountResponses(ctx)
	logins, _ := s.store.CountActiveUserSessions(ctx, store.Now())
	schema, _ := s.store.SchemaVersion(ctx)
	dbOK := s.store.Ping(ctx) == nil
	m := &s.engine.M
	writeJSON(w, http.StatusOK, map[string]any{
		"version":    map[string]string{"version": version.Version, "commit": version.Commit, "date": version.Date},
		"uptime_sec": int64(time.Since(s.started).Seconds()),
		"database":   map[string]any{"driver": s.store.Dialect, "ok": dbOK, "schema": schema, "latest_schema": store.LatestSchemaVersion()},
		"counts":     map[string]int{"users": users, "presentations": pres, "responses": resp, "login_sessions": logins},
		"live": map[string]any{
			"rooms": s.engine.ActiveRooms(), "streams": m.Streams.Load(), "votes": m.Votes.Load(), "joins": m.Joins.Load(),
			"questions": m.Questions.Load(), "broadcasts": m.Broadcasts.Load(), "dropped": m.Dropped.Load(),
			"flush_errors": m.FlushErrors.Load(),
		},
		"runtime":   runtimeStats(),
		"hardening": hardeningStatus,
	})
}

// hardeningStatus is filled in by the CLI after the sandbox is applied.
var hardeningStatus = map[string]any{}

// SetHardeningStatus records the applied sandbox for the overview API.
func SetHardeningStatus(m map[string]any) { hardeningStatus = m }

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Monitoring.MetricsEnabled {
		writeError(w, http.StatusNotFound, "metrics disabled")
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	s.metrics.write(w)
	m := &s.engine.M
	rooms := s.engine.ActiveRooms()
	parts, subs := 0, 0
	for _, x := range rooms {
		parts += x.Participants
		subs += x.Subscribers
	}
	writeGauge(w, "plenum_live_rooms", "Live sessions loaded in memory.", len(rooms))
	writeGauge(w, "plenum_live_participants", "Participants in loaded sessions.", parts)
	writeGauge(w, "plenum_live_subscribers", "Open live streams.", subs)
	writeGauge(w, "plenum_live_streams", "Open streams counted per IP.", m.Streams.Load())
	writeCounter(w, "plenum_votes_total", "Accepted answers.", m.Votes.Load())
	writeCounter(w, "plenum_joins_total", "Audience joins.", m.Joins.Load())
	writeCounter(w, "plenum_questions_total", "Q&A questions asked.", m.Questions.Load())
	writeCounter(w, "plenum_broadcasts_total", "Snapshot broadcasts.", m.Broadcasts.Load())
	writeCounter(w, "plenum_dropped_messages_total", "Snapshots dropped for slow clients.", m.Dropped.Load())
	writeCounter(w, "plenum_db_flushed_writes_total", "Batched response writes.", m.FlushedWrites.Load())
	writeCounter(w, "plenum_db_flush_errors_total", "Failed response writes.", m.FlushErrors.Load())
	rt := runtimeStats()
	writeGauge(w, "plenum_goroutines", "Goroutines.", rt["goroutines"])
	writeGauge(w, "plenum_heap_alloc_bytes", "Heap bytes allocated.", rt["heap_alloc"])
	writeGauge(w, "plenum_uptime_seconds", "Process uptime.", int64(time.Since(s.started).Seconds()))
}
