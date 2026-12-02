package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
)

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxSession
	ctxReqID
	ctxPattern
)

// Principal is the authenticated caller.
type Principal struct {
	User    *store.User
	Session *store.UserSession
	Token   string
}

func principal(r *http.Request) *Principal {
	p, _ := r.Context().Value(ctxUser).(*Principal)
	return p
}

// statusWriter records status and size for access logs/metrics.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach Flush/SetWriteDeadline.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

var reqCounter atomic.Uint64

// clientIP returns the caller IP, honouring X-Forwarded-For only from trusted proxies.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || len(s.trusted) == 0 || !s.isTrusted(ip) {
		return host
	}
	// Walk X-Forwarded-For from the right, skipping trusted hops.
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		cand := net.ParseIP(strings.TrimSpace(parts[i]))
		if cand == nil {
			break
		}
		if !s.isTrusted(cand) {
			return cand.String()
		}
	}
	return host
}

func (s *Server) isTrusted(ip net.IP) bool {
	for _, n := range s.trusted {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// securityHeaders applies defence-in-depth headers to every response.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'", // Svelte transitions inject inline styles
		"img-src 'self' data: blob: https:",
		"font-src 'self' data: https:",
		"media-src 'self' https:",
		"connect-src 'self'",
		"frame-src https://www.youtube-nocookie.com https://player.vimeo.com",
		"frame-ancestors 'self'",
		"form-action 'self'",
		"base-uri 'none'",
		"object-src 'none'",
	}, "; ")
	if s.cfg.Server.DevCORSOrigin != "" {
		csp = strings.Replace(csp, "connect-src 'self'", "connect-src 'self' "+s.cfg.Server.DevCORSOrigin, 1)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if s.cfg.SecureCookies() {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		if o := s.cfg.Server.DevCORSOrigin; o != "" && r.Header.Get("Origin") == o {
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token, Authorization")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// observe adds request IDs, panic recovery, access logging and metrics.
func (s *Server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := fmt.Sprintf("%x-%x", start.UnixNano()&0xffffffff, reqCounter.Add(1))
		sw := &statusWriter{ResponseWriter: w}
		sw.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), ctxReqID, id)
		// The mux sets Pattern on the (copied) request it receives, so the
		// matched route is reported back through a holder in the context.
		pattern := new(string)
		ctx = context.WithValue(ctx, ctxPattern, pattern)
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				s.log.Error("panic", "req", id, "err", rec, "stack", string(debug.Stack()))
				if sw.status == 0 {
					writeError(sw, http.StatusInternalServerError, "internal error")
				}
			}
			dur := time.Since(start)
			s.metrics.observe(r.Method, routeLabel(r, *pattern), sw.status, dur)
			if !strings.HasPrefix(r.URL.Path, "/assets/") && r.URL.Path != "/healthz" {
				s.log.Debug("http", "req", id, "method", r.Method, "path", r.URL.Path, "status", sw.status,
					"bytes", sw.bytes, "dur_ms", dur.Milliseconds(), "ip", s.clientIP(r))
			}
		}()
		next.ServeHTTP(sw, r.WithContext(ctx))
	})
}

// recordPattern stores the pattern matched by the mux for observe().
func recordPattern(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p, ok := r.Context().Value(ctxPattern).(*string); ok {
				*p = r.Pattern
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func routeLabel(r *http.Request, pattern string) string {
	if pattern != "" {
		return pattern
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return "api_unmatched"
	}
	return "static"
}

// --- JSON helpers ---

type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, apiError{Error: msg})
}

func writeErrorCode(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{Error: msg, Code: code})
}

// errBodyTooLarge and friends classify decode failures.
var errUnsupportedMedia = errors.New("content-type must be application/json")

// decode reads a size-limited JSON body that must have a JSON content type
// (which also forces a CORS preflight for cross-site requests).
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) error {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "application/json" {
		return errUnsupportedMedia
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.Server.MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return err // report 413, not "trailing data"
		}
		return errors.New("trailing data after JSON body")
	}
	return nil
}

func (s *Server) badRequest(w http.ResponseWriter, err error) {
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &mbe):
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
	case errors.Is(err, errUnsupportedMedia):
		writeError(w, http.StatusUnsupportedMediaType, err.Error())
	default:
		writeError(w, http.StatusBadRequest, "invalid request: "+trimErr(err))
	}
}

func trimErr(err error) string {
	m := err.Error()
	if len(m) > 300 {
		m = m[:300]
	}
	return m
}

// --- authentication ---

// authenticate resolves the session cookie (if any) and attaches the principal.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.cfg.Auth.CookieName)
		if err != nil || c.Value == "" || len(c.Value) > 128 {
			next.ServeHTTP(w, r)
			return
		}
		us, err := s.store.UserSessionByHash(r.Context(), auth.HashToken(c.Value))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		now := store.Now()
		if now > us.ExpiresAt || now-us.LastSeen > s.cfg.Auth.SessionIdleTTL.Milliseconds() {
			_ = s.store.DeleteUserSession(r.Context(), us.IDHash)
			next.ServeHTTP(w, r)
			return
		}
		u, err := s.store.UserByID(r.Context(), us.UserID)
		if err != nil || u.Disabled {
			next.ServeHTTP(w, r)
			return
		}
		if now-us.LastSeen > 60_000 { // throttle last_seen writes
			_ = s.store.TouchUserSession(r.Context(), us.IDHash, now, us.MFAPassed)
			us.LastSeen = now
		}
		ctx := context.WithValue(r.Context(), ctxUser, &Principal{User: u, Session: us, Token: c.Value})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// csrfSafe reports whether a request passes CSRF checks. State-changing
// requests from a cookie session must echo the per-session CSRF token in
// X-CSRF-Token (synchronizer token pattern), in addition to SameSite cookies.
func csrfSafe(r *http.Request, p *Principal) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	tok := r.Header.Get("X-CSRF-Token")
	return tok != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(p.Session.CSRF)) == 1
}

// needsMFA reports whether the principal must still complete MFA.
func (s *Server) needsMFA(p *Principal) bool {
	if p.Session.MFAPassed {
		return false
	}
	if p.User.TOTPEnabled {
		return true
	}
	for _, r := range s.cfg.Auth.MFA.RequiredRoles {
		if r == p.User.Role {
			return true // enrollment required
		}
	}
	return false
}

// requireAuth enforces login, MFA, CSRF and a permission.
func (s *Server) requireAuth(perm auth.Permission, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			writeErrorCode(w, http.StatusUnauthorized, "unauthenticated", "login required")
			return
		}
		if s.needsMFA(p) {
			writeErrorCode(w, http.StatusUnauthorized, "mfa_required", "multi-factor authentication required")
			return
		}
		if !csrfSafe(r, p) {
			writeErrorCode(w, http.StatusForbidden, "csrf", "missing or invalid CSRF token")
			return
		}
		if perm != "" && !auth.Can(p.User.Role, perm) {
			s.audit(r, "authz.denied", "permission", string(perm), "denied", nil)
			writeErrorCode(w, http.StatusForbidden, "forbidden", "insufficient permissions")
			return
		}
		if !s.apiLimiter.allow("u:" + p.User.ID) {
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		h(w, r)
	}
}

// requireLogin enforces login and CSRF but allows MFA-pending sessions
// (used for the MFA verification and enrollment endpoints only).
func (s *Server) requireLogin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			writeErrorCode(w, http.StatusUnauthorized, "unauthenticated", "login required")
			return
		}
		if !csrfSafe(r, p) {
			writeErrorCode(w, http.StatusForbidden, "csrf", "missing or invalid CSRF token")
			return
		}
		h(w, r)
	}
}

// requireMonitoring allows either a monitoring bearer token or a user with system:read.
func (s *Server) requireMonitoring(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tok := s.cfg.Monitoring.Token; tok != "" {
			if b, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok &&
				subtle.ConstantTimeCompare([]byte(b), []byte(tok)) == 1 {
				h(w, r)
				return
			}
		}
		s.requireAuth(auth.PermSystemRead, h)(w, r)
	}
}

func (s *Server) audit(r *http.Request, action, targetType, targetID, outcome string, details map[string]any) {
	ev := struct {
		actorID, actor string
	}{}
	if p := principal(r); p != nil {
		ev.actorID, ev.actor = p.User.ID, p.User.Email
	}
	if details == nil {
		details = map[string]any{}
	}
	if id, ok := r.Context().Value(ctxReqID).(string); ok {
		details["request_id"] = id
	}
	_ = s.auditLog.Record(r.Context(), auditEvent(ev.actorID, ev.actor, action, targetType, targetID, s.clientIP(r), outcome, details))
}

func slogLevel(l string) slog.Level {
	switch l {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}
