// Package server exposes Plenum over HTTP: the participant API (no login,
// join by code), the operator API (RBAC, MFA, OIDC), realtime streams
// (Server-Sent Events), health/metrics endpoints and the embedded web app.
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/harden"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/metrics"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/store"
)

// Template is a ready-made presentation.
type Template struct {
	ID           string              `json:"id"`
	Presentation *model.Presentation `json:"presentation"`
}

// Deps are the collaborators of the server.
type Deps struct {
	Config    *config.Config
	Store     *store.Store
	Live      *live.Manager
	Log       *slog.Logger
	Secret    []byte
	Web       fs.FS // built web app (may be nil)
	Templates []Template
	Version   string
	// Mailer overrides the e-mail sender (tests); nil means SMTP from the
	// configuration, or a logging no-op when mail is not configured.
	Mailer mail.Sender
	// Integrations are the add-in and meeting app sources (may be nil).
	Integrations fs.FS
}

type limiters struct {
	join, respond, qa, upvote, login, api, react *ratelimit.Limiter
	codeMiss                                     *ratelimit.Limiter // nil when disabled
	forgot, search                               *ratelimit.Limiter // nil when disabled
	forgotAddr                                   *ratelimit.Limiter // always on
}

// Server implements http.Handler.
type Server struct {
	cfg        *config.Config
	store      *store.Store
	live       *live.Manager
	log        *slog.Logger
	partSigner *auth.Signer
	oidcSigner *auth.Signer
	oidc       *auth.OIDC
	lim        limiters
	metrics    *metrics.Registry
	trusted    []*net.IPNet
	web        fs.FS
	templates  []Template
	version    string
	started    time.Time
	publicURL  *url.URL
	hardening  atomic.Pointer[harden.Report]
	streams    atomic.Int64
	handler    http.Handler
	csp        string
	now        func() time.Time
	mailer     mailState
	wsConns    connCounter
	remote     *auth.Signer
	ai         *ai.Client
	aiLim      *ratelimit.Limiter
	videos     *videoCache
	embed      *auth.Signer
	integ      integState
	collab     *collab.Hub  // editors' presence and soft locks
	rbac       *auth.Policy // role permissions plus configured grants
	saml       *auth.SAML
	samlSigner *auth.Signer
	scim       *scimState
	ssoErr     error
	// groups is the group directory (see store.GroupDirectory).
	groups store.GroupDirectory
	// partSSO signs participant sign-in state and cookies; partPseudo
	// derives participant pseudonyms (exam mode, participant_sso.go).
	partSSO, partPseudo *auth.Signer
}

// New builds a server.
func New(d Deps) *Server {
	cfg := d.Config
	s := &Server{
		cfg: cfg, store: d.Store, live: d.Live, log: d.Log,
		partSigner: auth.NewSigner(d.Secret, "participant"),
		oidcSigner: auth.NewSigner(d.Secret, "oidc-state"),
		remote:     auth.NewSigner(d.Secret, "remote"),
		embed:      auth.NewSigner(d.Secret, "embed"),
		partSSO:    auth.NewSigner(d.Secret, "participant-sso"),
		partPseudo: auth.NewSigner(d.Secret, "participant-pseudonym"),
		groups:     d.Store,
		metrics:    metrics.New(), web: d.Web, templates: d.Templates, version: d.Version,
		started: time.Now(), now: time.Now, videos: newVideoCache(cfg.Media.Video.CacheBytes),
	}
	s.collab, s.rbac = collab.NewHub(collab.Options{}), auth.NewPolicy(cfg.RBAC.Grants)
	s.publicURL, _ = url.Parse(cfg.Server.PublicURL)
	for _, c := range cfg.Server.TrustedProxies {
		if _, n, err := net.ParseCIDR(c); err == nil {
			s.trusted = append(s.trusted, n)
		}
	}
	if cfg.Auth.OIDC.Enabled {
		s.oidc = auth.NewOIDC(cfg.Auth.OIDC)
	}
	rl := cfg.RateLimit
	if rl.Enabled {
		const keys = 200000
		s.lim = limiters{
			join:    ratelimit.New(rl.JoinPerMinutePerIP, int(rl.JoinPerMinutePerIP/4)+10, keys),
			respond: ratelimit.New(rl.RespondPerMinute, int(rl.RespondPerMinute/3)+5, keys),
			qa:      ratelimit.New(rl.QAPerMinute, int(rl.QAPerMinute/2)+2, keys),
			upvote:  ratelimit.New(rl.UpvotePerMinute, int(rl.UpvotePerMinute/3)+5, keys),
			react:   ratelimit.New(120, 20, keys),
			login:   ratelimit.New(rl.LoginPerMinutePerIP, int(rl.LoginPerMinutePerIP/2)+2, keys),
			api:     ratelimit.New(rl.APIPerMinutePerIP, int(rl.APIPerMinutePerIP/4)+20, keys),
		}
		if rl.CodeMissesPerMinutePerIP > 0 {
			s.lim.codeMiss = ratelimit.New(rl.CodeMissesPerMinutePerIP, int(rl.CodeMissesPerMinutePerIP), keys)
		}
		s.lim.forgot = ratelimit.New(rl.LoginPerMinutePerIP, int(rl.LoginPerMinutePerIP/2)+2, keys)
		s.lim.search = ratelimit.New(60, 30, keys)
	}
	s.initMail(d)
	s.initAI()
	s.initSSO(d)
	s.csp = buildCSP(cfg)
	s.initIntegrations(d.Integrations)
	s.registerCollectors()
	s.handler = s.routes()
	return s
}

// SetHardening records the sandbox report for the overview API.
func (s *Server) SetHardening(r *harden.Report) { s.hardening.Store(r) }

func buildCSP(cfg *config.Config) string {
	img := []string{"'self'", "data:", "blob:"}
	img = append(img, cfg.Branding.ImageOrigins...)
	font := []string{"'self'", "data:"}
	font = append(font, cfg.Branding.FontOrigins...)
	style := []string{"'self'", "'unsafe-inline'"}
	style = append(style, cfg.Branding.FontOrigins...)
	directives := []string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src " + strings.Join(style, " "),
		"img-src " + strings.Join(img, " "),
		"font-src " + strings.Join(font, " "),
		"connect-src 'self'",
		"media-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors " + strings.Join(cfg.Server.FrameAncestors, " "),
		"manifest-src 'self'",
		"worker-src 'self'",
	}
	if frames := frameSources(cfg.Media.Video.EmbedOrigins()); frames != "" {
		directives = append(directives, frames)
	}
	return strings.Join(directives, "; ")
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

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

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// middleware wraps every request: panic recovery, security headers,
// request id, access log (path only, never query strings, which may carry
// participant tokens) and metrics.
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		rid := newRequestID()
		h := sw.Header()
		h.Set("X-Request-Id", rid)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", s.csp)
		if s.cfg.Server.HSTS {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic", "path", r.URL.Path, "panic", rec, "stack", string(debug.Stack()), "request_id", rid)
				if sw.status == 0 {
					writeErr(sw, http.StatusInternalServerError, "internal", "internal error")
				}
			}
			route := routeLabel(r)
			d := time.Since(start)
			s.metrics.Add("plenum_http_requests_total", "HTTP requests by route and status.", 1, "route", route, "code", strconv.Itoa(sw.status))
			if !strings.HasSuffix(route, "/stream") {
				s.metrics.Observe("plenum_http_request_duration_seconds", "HTTP request latency.", d.Seconds(), "route", route)
			}
			lvl := slog.LevelDebug
			if sw.status >= 500 {
				lvl = slog.LevelError
			}
			s.log.Log(r.Context(), lvl, "http", "method", r.Method, "path", r.URL.Path, "status", sw.status,
				"bytes", sw.bytes, "duration_ms", d.Milliseconds(), "request_id", rid)
		}()
		if s.lim.api != nil && strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/v1/live/") {
			if !s.lim.api.Allow(s.clientIP(r)) {
				sw.Header().Set("Retry-After", "5")
				writeErr(sw, http.StatusTooManyRequests, "rate_limited", "too many requests")
				return
			}
		}
		next.ServeHTTP(sw, r)
	})
}

func routeLabel(r *http.Request) string {
	if r.Pattern != "" {
		if i := strings.IndexByte(r.Pattern, ' '); i >= 0 {
			return r.Pattern[i+1:]
		}
		return r.Pattern
	}
	return "other"
}

// clientIP returns the caller's address, honouring X-Forwarded-For only
// from trusted proxies (right-most untrusted hop).
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !s.isTrusted(ip) {
		return host
	}
	xff := r.Header.Values("X-Forwarded-For")
	var hops []string
	for _, v := range xff {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				hops = append(hops, p)
			}
		}
	}
	for i := len(hops) - 1; i >= 0; i-- {
		hip := net.ParseIP(hops[i])
		if hip == nil {
			return host
		}
		if !s.isTrusted(hip) {
			return hip.String()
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

// sameOrigin rejects cross-site state changing requests. Browsers always
// send Origin on POST/PUT/DELETE from scripts.
func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		// Non-browser clients (curl, tests) do not send Origin; they also
		// do not carry ambient cookies, so CSRF does not apply.
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	return s.publicURL != nil && strings.EqualFold(u.Scheme+"://"+u.Host, s.publicURL.Scheme+"://"+s.publicURL.Host)
}

func (s *Server) registerCollectors() {
	s.metrics.Collect(func(emit func(name, help, typ string, value float64, labels ...string)) {
		st := s.live.Stats()
		emit("plenum_live_sessions", "Loaded live sessions.", "gauge", float64(st.Sessions))
		emit("plenum_live_active_sessions", "Running presentations.", "gauge", float64(st.ActiveSessions))
		emit("plenum_live_participants", "Participants in loaded sessions.", "gauge", float64(st.Participants))
		emit("plenum_live_subscribers", "Open realtime streams.", "gauge", float64(st.Subscribers))
		emit("plenum_live_responses_total", "Accepted answers.", "counter", float64(st.Responses))
		emit("plenum_live_broadcasts_total", "Snapshot broadcasts.", "counter", float64(st.Broadcasts))
		emit("plenum_live_dropped_frames_total", "Frames skipped for slow clients.", "counter", float64(st.Dropped))
		emit("plenum_live_write_queue_depth", "Pending database writes.", "gauge", float64(st.QueueDepth))
		emit("plenum_live_writes_total", "Persisted writes.", "counter", float64(st.WritesOK))
		emit("plenum_live_writes_failed_total", "Failed writes.", "counter", float64(st.WritesFailed))
		db := s.store.Stats()
		emit("plenum_db_open_connections", "Open DB connections.", "gauge", float64(db.OpenConnections))
		emit("plenum_db_in_use_connections", "DB connections in use.", "gauge", float64(db.InUse))
		emit("plenum_db_wait_count_total", "Waits for a DB connection.", "counter", float64(db.WaitCount))
		emit("plenum_uptime_seconds", "Process uptime.", "gauge", time.Since(s.started).Seconds())
	})
}

// RunMaintenance runs retention purges until ctx ends.
func (s *Server) RunMaintenance(ctx context.Context) {
	t := time.NewTicker(s.cfg.Privacy.PurgeInterval)
	defer t.Stop()
	go s.runSAMLRefresh(ctx)
	s.purge(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.purge(ctx)
		}
	}
}

func (s *Server) purge(ctx context.Context) {
	if n, err := s.store.PurgeExpiredSessions(ctx); err != nil {
		s.log.Error("purging sessions failed", "err", err)
	} else if n > 0 {
		s.log.Info("purged expired sessions", "count", n)
	}
	day := int64(24 * time.Hour / time.Millisecond)
	now := s.now().UnixMilli()
	if d := s.cfg.Privacy.RetentionDays; d > 0 {
		if n, err := s.store.PurgeBefore(ctx, now-int64(d)*day); err != nil {
			s.log.Error("retention purge failed", "err", err)
		} else if n > 0 {
			s.log.Info("retention purge", "rows", n)
			s.audit(ctx, nil, "", "retention.purge", "system", "", "ok", map[string]any{"rows": n})
			// Drop cached sessions that are not running so purged answers
			// do not linger in memory; they reload from the database.
			for _, a := range s.live.Sessions() {
				if !a.Active {
					s.live.Unload(a.PresentationID)
				}
			}
		}
	}
	s.purgeTokens(ctx)
	s.purgeSSO(ctx)
	if d := s.cfg.Privacy.AuditRetentionDays; d > 0 {
		if _, err := s.store.PurgeAuditBefore(ctx, now-int64(d)*day); err != nil {
			s.log.Error("audit purge failed", "err", err)
		}
	}
}
