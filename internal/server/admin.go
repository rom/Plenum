package server

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"  // register decoders for upload validation
	_ "image/jpeg" //
	_ "image/png"  //
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
	"github.com/rom/plenum/internal/theme"
)

// ---- users (RBAC administration) ----

type userInput struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Password string `json:"password"`
	Disabled bool   `json:"disabled"`
	// Invite e-mails the new user a link to choose their own password
	// (instead of the admin picking one). Language selects the e-mail's
	// language.
	Invite   bool   `json:"invite,omitempty"`
	Language string `json:"language,omitempty"`
	// UnitID is the home unit (required for unit admins, see org.go).
	UnitID string `json:"unit_id,omitempty"`
}

// handleListUsers lists the accounts the caller may manage: everyone for
// admins, the accounts in their units for unit admins.
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.scopedUsers(r.Context(), actorFrom(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func validEmail(e string) bool {
	if len(e) < 3 || len(e) > 320 {
		return false
	}
	at := -1
	for i, c := range e {
		if c == '@' {
			if at >= 0 {
				return false
			}
			at = i
		}
		if c <= ' ' || c == '<' || c == '>' || c == '"' || c == ',' || c == ';' {
			return false
		}
	}
	return at > 0 && at < len(e)-1
}

// CreateUser creates an operator account (used by the API and the CLI).
func CreateUser(ctx context.Context, st *store.Store, minLen int, in userInput) (*store.User, error) {
	email := store.NormalizeEmail(in.Email)
	if !validEmail(email) {
		return nil, &model.ValidationError{Field: "email", Message: "enter a valid e-mail address"}
	}
	if !auth.ValidRole(in.Role) {
		return nil, &model.ValidationError{Field: "role", Message: "unknown role"}
	}
	u := &store.User{ID: model.NewID(), Email: email, Name: textutil.Line(in.Name, 120), Role: in.Role, Disabled: in.Disabled}
	if in.Password != "" {
		if err := auth.CheckPolicy(in.Password, minLen); err != nil {
			return nil, err
		}
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			return nil, err
		}
		u.PasswordHash = h
	}
	if err := st.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// NewUserInput is the exported constructor of userInput for the CLI.
func NewUserInput(email, name, role, password string) userInput {
	return userInput{Email: email, Name: name, Role: role, Password: password}
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	actor := actorFrom(r.Context())
	if auth.ValidRole(in.Role) && !auth.CanAssignRole(actor, in.Role) {
		writeErr(w, http.StatusForbidden, "forbidden", "you cannot give that role")
		return
	}
	if err := s.checkUnitForUser(r.Context(), actor, in.UnitID); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Invite {
		if !s.passwordResetEnabled() {
			writeErr(w, http.StatusConflict, "mail_disabled", "e-mail is not configured, so invitations cannot be sent")
			return
		}
		if in.Password != "" || in.Disabled {
			s.fail(w, r, &model.ValidationError{Field: "password", Message: "leave the password empty and the account enabled when sending an invitation"})
			return
		}
	}
	u, err := CreateUser(r.Context(), s.store, s.cfg().Auth.PasswordMinLength, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.UnitID != "" {
		if err := s.store.SetUserUnit(r.Context(), u.ID, in.UnitID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.audit(r.Context(), r, "", "user.create", "user", u.ID, "success", map[string]any{"email": u.Email, "role": u.Role, "invite": in.Invite, "unit_id": in.UnitID})
	if in.Invite {
		if err := s.sendInvite(r.Context(), r, u, in.Language); err != nil {
			s.log.Error("invitation failed", "err", err)
		} else {
			s.audit(r.Context(), r, "", "user.invite", "user", u.ID, "success", map[string]any{"email": u.Email})
		}
	}
	writeJSON(w, http.StatusCreated, adminUser{User: u, UnitID: in.UnitID, AdminUnits: []string{}})
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.scopedUser(w, r, auth.UserUpdate)
	if !ok {
		return
	}
	var err error
	var in userInput
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Role != "" && !auth.ValidRole(in.Role) {
		s.fail(w, r, &model.ValidationError{Field: "role", Message: "unknown role"})
		return
	}
	if actor := actorFrom(r.Context()); !actor.Global() {
		if in.Role != "" && in.Role != u.Role && !auth.CanAssignRole(actor, in.Role) || in.Password != "" {
			s.audit(r.Context(), r, "", "access.denied", "user", u.ID, "denied", map[string]any{"role": in.Role, "password": in.Password != ""})
			writeErr(w, http.StatusForbidden, "forbidden", "you cannot give that role or set passwords")
			return
		}
	}
	me := principalFrom(r.Context()).user
	demoting := u.Role == auth.RoleAdmin && ((in.Role != "" && in.Role != auth.RoleAdmin) || in.Disabled)
	if demoting {
		if u.ID == me.ID {
			writeErr(w, http.StatusConflict, "self", "you cannot demote or disable yourself")
			return
		}
		if n, err := s.store.CountAdmins(r.Context()); err != nil || n <= 1 {
			writeErr(w, http.StatusConflict, "last_admin", "at least one administrator must remain")
			return
		}
	}
	before := map[string]any{"role": u.Role, "disabled": u.Disabled}
	if in.Name != "" {
		u.Name = textutil.Line(in.Name, 120)
	}
	if in.Role != "" {
		u.Role = in.Role
	}
	u.Disabled = in.Disabled
	if in.Password != "" {
		if err := auth.CheckPolicy(in.Password, s.cfg().Auth.PasswordMinLength); err != nil {
			s.fail(w, r, err)
			return
		}
		if u.PasswordHash, err = auth.HashPassword(in.Password); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		s.fail(w, r, err)
		return
	}
	if u.Disabled || in.Password != "" {
		_ = s.store.DeleteUserSessions(r.Context(), u.ID)
		_ = s.store.DeleteUserTokens(r.Context(), u.ID, "")
	}
	s.audit(r.Context(), r, "", "user.update", "user", u.ID, "success",
		map[string]any{"before": before, "role": u.Role, "disabled": u.Disabled, "password_reset": in.Password != ""})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleResetMFA(w http.ResponseWriter, r *http.Request) {
	u, ok := s.scopedUser(w, r, auth.UserResetMFA)
	if !ok {
		return
	}
	u.MFAEnabled, u.TOTPSecret, u.TOTPLast, u.TOTPAlgo = false, "", 0, ""
	if err := s.store.UpdateUser(r.Context(), u); err != nil {
		s.fail(w, r, err)
		return
	}
	_ = s.store.DeleteUserSessions(r.Context(), u.ID)
	s.audit(r.Context(), r, "", "user.mfa_reset", "user", u.ID, "success", nil)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	me := principalFrom(r.Context()).user
	if id == me.ID {
		writeErr(w, http.StatusConflict, "self", "you cannot delete yourself")
		return
	}
	u, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if u.Role == auth.RoleAdmin {
		if n, err := s.store.CountAdmins(r.Context()); err != nil || n <= 1 {
			writeErr(w, http.StatusConflict, "last_admin", "at least one administrator must remain")
			return
		}
	}
	if s.interceptUserDelete(w, r, u) {
		return
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "user.delete", "user", id, "success", map[string]any{"email": u.Email})
	w.WriteHeader(http.StatusNoContent)
}

// ---- audit ----

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.AuditFilter{ActorID: q.Get("actor"), Action: q.Get("action"), TargetID: q.Get("target")}
	if v, err := strconv.ParseInt(q.Get("before"), 10, 64); err == nil {
		f.Before = v
	}
	if v, err := strconv.Atoi(q.Get("limit")); err == nil {
		f.Limit = v
	}
	evs, err := s.store.ListAudit(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, evs)
}

// ---- overview / health ----

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.log.Warn("readiness: database unavailable", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "database": "down"})
		return
	}
	if !s.live.Clustered() {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "database": "up"})
		return
	}
	// Cluster mode: the bus must be connected too, and a draining node
	// stops taking traffic.
	out := map[string]string{"status": "ready", "database": "up", "bus": "up", "node": s.cfg().Cluster.NodeID}
	code := http.StatusOK
	if err := s.live.BusErr(); err != nil {
		s.log.Warn("readiness: cluster bus unavailable", "err", err)
		out["status"], out["bus"], code = "unavailable", "down", http.StatusServiceUnavailable
	}
	if s.live.Draining() {
		out["status"], code = "draining", http.StatusServiceUnavailable
	}
	writeJSON(w, code, out)
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.cfg().Metrics.Enabled {
		writeErr(w, http.StatusNotFound, "disabled", "metrics disabled")
		return
	}
	if tok := s.cfg().Metrics.Token; tok != "" && r.Header.Get("Authorization") != "Bearer "+tok {
		writeErr(w, http.StatusUnauthorized, "unauthenticated", "metrics token required")
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_ = s.metrics.Write(w)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	counts, err := s.store.Count(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ver, _ := s.store.SchemaVersion(r.Context())
	sessions, _ := s.store.CountSessions(r.Context())
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	cfg := s.cfg().Redacted()
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.version, "go": runtime.Version(), "uptime_seconds": int64(time.Since(s.started).Seconds()),
		"goroutines": runtime.NumGoroutine(), "memory_bytes": ms.Alloc, "streams": s.streams.Load(),
		"database": map[string]any{"driver": s.store.Driver(), "schema_version": ver, "pool": s.store.Stats()},
		"counts":   counts, "operator_sessions": sessions, "live": s.live.Stats(), "sessions": s.live.Sessions(),
		"hardening": s.hardening.Load(), "ai": s.aiOverview(),
		"config": map[string]any{"public_url": cfg.Server.PublicURL, "data_region": cfg.Privacy.DataRegion,
			"retention_days": cfg.Privacy.RetentionDays, "audit_retention_days": cfg.Privacy.AuditRetentionDays,
			"profanity_filter": cfg.Moderation.ProfanityFilter, "oidc": cfg.Auth.OIDC.Enabled, "local_login": cfg.Auth.LocalEnabled,
			"require_mfa_roles": cfg.Auth.RequireMFARoles, "rate_limit": cfg.RateLimit.Enabled},
		"sso": s.ssoStatus(), "cluster": s.clusterOverview(r.Context()), "rate_limits": s.rateLimitOverview(r.Context()),
	})
}

// handleInfo is public: what the login and join pages need to render.
func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	b := s.cfg().Branding
	oidcName := ""
	if s.d().oidc != nil {
		oidcName = s.d().oidc.Name()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"product_name": b.ProductName, "logo_url": b.LogoURL, "primary_color": b.PrimaryColor, "accent_color": b.AccentColor,
		"default_theme": b.DefaultTheme, "default_font": b.DefaultFont, "app_theme": b.AppTheme, "background_image": b.BackgroundImage,
		"support_url": b.SupportURL, "privacy_url": b.PrivacyURL, "public_url": s.cfg().Server.PublicURL,
		"local_login": s.cfg().Auth.LocalEnabled, "oidc": oidcName, "saml": s.samlName(), "version": s.version,
		"themes": theme.Names(), "fonts": model.Fonts, "frames": model.Frames, "layouts": model.Layouts,
		"languages": model.Langs, "slide_types": model.SlideTypes, "data_region": s.cfg().Privacy.DataRegion,
		"mail": s.mailer.enabled.Load(), "password_reset": s.passwordResetEnabled(),
		"realtime": s.realtimeInfo(), "video": s.videoInfo(), "audio": s.audioInfo(),
		"embed": s.cfg().Integrations.Embed.Enabled, "answer_durability": s.live.Durability(), "lti": s.d().lti != nil,
		"integrations": s.integrationFlags(),
	})
}

func (s *Server) handleThemeCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(theme.CSS()))
}

func (s *Server) handleThemes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, theme.All())
}

// ---- media ----

// sniffImage validates image bytes by decoding the header with Go's image
// decoders; only PNG, JPEG, GIF and WebP are accepted (never SVG, which can
// carry scripts).
func sniffImage(b []byte) (string, error) {
	if len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP" {
		w, h, ok := webpSize(b)
		if !ok {
			return "", errors.New("unsupported image format (use PNG, JPEG, GIF or WebP)")
		}
		if err := checkDims(w, h); err != nil {
			return "", err
		}
		return "image/webp", nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return "", errors.New("unsupported image format (use PNG, JPEG, GIF or WebP)")
	}
	if err := checkDims(cfg.Width, cfg.Height); err != nil {
		return "", err
	}
	return "image/" + format, nil
}

func checkDims(w, h int) error {
	if w <= 0 || h <= 0 || w > 12000 || h > 12000 || w*h > 60_000_000 {
		return errors.New("image dimensions are too large")
	}
	return nil
}

// webpSize reads the canvas size from the first chunk of a WebP file
// (VP8 lossy, VP8L lossless or VP8X extended).
func webpSize(b []byte) (w, h int, ok bool) {
	if len(b) < 30 {
		return 0, 0, false
	}
	le16 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 }
	le24 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 | int(b[o+2])<<16 }
	switch string(b[12:16]) {
	case "VP8 ":
		if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, false
		}
		return le16(26) & 0x3fff, le16(28) & 0x3fff, true
	case "VP8L":
		if b[20] != 0x2f {
			return 0, 0, false
		}
		v := int(b[21]) | int(b[22])<<8 | int(b[23])<<16 | int(b[24])<<24
		return v&0x3fff + 1, (v>>14)&0x3fff + 1, true
	case "VP8X":
		return le24(24) + 1, le24(27) + 1, true
	}
	return 0, 0, false
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(w, r, s.cfg().Media.MaxBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mime, err := sniffImage(body)
	if err != nil {
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", err.Error())
		return
	}
	m := &store.Media{ID: model.NewID(), OwnerID: principalFrom(r.Context()).user.ID, MIME: mime, Data: body}
	if err := s.store.PutMedia(r.Context(), m); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "media.upload", "media", m.ID, "success", map[string]any{"bytes": m.Size, "mime": mime})
	writeJSON(w, http.StatusCreated, map[string]any{"id": m.ID, "url": "/media/" + m.ID, "mime": mime, "size": m.Size})
}

func (s *Server) handleListMedia(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	owner := u.ID
	if u.Role == auth.RoleAdmin && r.URL.Query().Get("scope") == "all" {
		owner = ""
	}
	list, err := s.store.ListMedia(r.Context(), owner)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	m, err := s.store.GetMedia(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	if m.OwnerID != u.ID && u.Role != auth.RoleAdmin {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.DeleteMedia(r.Context(), m.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.videos.evict(m.ID)
	s.audit(r.Context(), r, "", "media.delete", "media", m.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// handleMedia serves uploaded images publicly (participants see them) with
// a restrictive sandbox.
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if s.serveCachedVideo(w, r, id) {
		return
	}
	m, err := s.store.GetMedia(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if isVideoMIME(m.MIME) {
		s.serveStoredVideo(w, r, m)
		return
	}
	h := w.Header()
	h.Set("Content-Type", m.MIME)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-site")
	h.Set("Content-Length", strconv.Itoa(len(m.Data)))
	_, _ = w.Write(m.Data)
}
