// Package server exposes Plenum over HTTP: the participant API (no login,
// join by code), the operator API (RBAC, MFA, OIDC), realtime streams
// (Server-Sent Events), health/metrics endpoints and the embedded web app.
package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/buildinfo"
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
	// AuditKey signs audit exports (nil: exports are unsigned).
	AuditKey ed25519.PrivateKey
	// RateLimits keeps rate-limit buckets in Redis, shared by all nodes
	// (rate_limit.shared); nil keeps them in memory.
	RateLimits *ratelimit.Shared
}

type limiters struct {
	join, respond, qa, upvote, login, api, react *ratelimit.Limiter
	codeMiss                                     *ratelimit.Limiter // nil when disabled
	forgot, search                               *ratelimit.Limiter // nil when disabled
	forgotAddr                                   *ratelimit.Limiter // always on
	// shareView limits views of result sharing links per address.
	shareView  *ratelimit.Limiter // nil when disabled
	codeChange *ratelimit.Limiter // join code changes per user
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
	// rl makes the limiters: shared through Redis, or local when nil.
	rl     *ratelimit.Shared
	videos *videoCache
	embed  *auth.Signer
	integ  integState
	google *googleImport // signed-in Google Slides import (nil: off)
	// checkClient makes the optional outbound set-up tests (nil: default).
	checkClient *http.Client
	collab      *collab.Hub  // editors' presence and soft locks
	rbac        *auth.Policy // role permissions plus configured grants
	saml        *auth.SAML
	samlSigner  *auth.Signer
	scim        *scimState
	ssoErr      error
	// groups is the group directory (see store.GroupDirectory).
	groups store.GroupDirectory
	// partSSO signs participant sign-in state and cookies; partPseudo
	// derives participant pseudonyms (exam mode, participant_sso.go).
	partSSO, partPseudo *auth.Signer
	// joinQR derives QR join tokens; joinPass signs the pass cookie of
	// QR-only presentations (joincode.go).
	joinQR, joinPass *auth.Signer
	comp             *complianceState
	// cl routes requests between nodes (nil on a single node).
	cl         *clusterState
	clusterErr error
	mux        *http.ServeMux
	// lti is the LMS integration (nil when lti.enabled is false);
	// ltiPart signs the participant tokens of LTI learners.
	lti     *ltiState
	ltiPart *auth.Signer
	// reh is the node-local rehearsal sandbox (rehearsal.go); rehLim
	// limits how often a user starts runs.
	reh    rehearsalState
	rehLim *ratelimit.Limiter
	// shares caches the documents of live result links for a few seconds.
	shares shareCache
	// sched is the state of scheduled sessions (schedule.go); schedKick
	// wakes the scheduler after an edit and schedMu serialises its ticks.
	sched     scheduleState
	schedKick chan struct{}
	schedMu   sync.Mutex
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
		joinQR:     auth.NewSigner(d.Secret, "join-qr"),
		joinPass:   auth.NewSigner(d.Secret, "join-pass"),
		groups:     d.Store,
		metrics:    metrics.New(), web: d.Web, templates: d.Templates, version: d.Version,
		started: time.Now(), now: time.Now, videos: newVideoCache(cfg.Media.Video.CacheBytes),
		rl: d.RateLimits,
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
			join:    s.rl.New("join", rl.JoinPerMinutePerIP, int(rl.JoinPerMinutePerIP/4)+10, keys),
			respond: s.rl.New("respond", rl.RespondPerMinute, int(rl.RespondPerMinute/3)+5, keys),
			qa:      s.rl.New("qa", rl.QAPerMinute, int(rl.QAPerMinute/2)+2, keys),
			upvote:  s.rl.New("upvote", rl.UpvotePerMinute, int(rl.UpvotePerMinute/3)+5, keys),
			react:   s.rl.New("react", 120, 20, keys),
			login:   s.rl.New("login", rl.LoginPerMinutePerIP, int(rl.LoginPerMinutePerIP/2)+2, keys),
			api:     s.rl.New("api", rl.APIPerMinutePerIP, int(rl.APIPerMinutePerIP/4)+20, keys),
		}
		if rl.CodeMissesPerMinutePerIP > 0 {
			s.lim.codeMiss = s.rl.New("code_miss", rl.CodeMissesPerMinutePerIP, int(rl.CodeMissesPerMinutePerIP), keys)
		}
		s.lim.forgot = s.rl.New("forgot", rl.LoginPerMinutePerIP, int(rl.LoginPerMinutePerIP/2)+2, keys)
		s.lim.search = s.rl.New("search", 60, 30, keys)
		s.lim.shareView = s.rl.New("share_view", 60, 20, keys)
		s.lim.codeChange = s.rl.New("code_change", 10, 5, keys)
	}
	if n := cfg.Rehearsal.StartsPerHour; n > 0 {
		s.rehLim = s.rl.New("rehearsal", float64(n)/60, max(1, n/4), 10000)
	}
	s.initMail(d)
	s.initAI()
	s.initSSO(d)
	s.initCompliance(d)
	s.csp = buildCSP(cfg)
	s.initIntegrations(d.Integrations)
	s.initGoogleImport(d.Secret)
	s.initLTI(d.Secret)
	s.schedKick = make(chan struct{}, 1)
	s.initSchedule(d.Secret)
	if cfg.Cluster.Enabled {
		s.cl, s.clusterErr = newClusterState(cfg.Cluster, d.Secret)
	}
	if s.live != nil {
		s.live.SetJoinLinker(s.joinLinkFor)
	}
	s.registerCollectors()
	s.handler = s.routes()
	return s
}

// ClusterError reports a cluster configuration problem found at startup.
func (s *Server) ClusterError() error { return s.clusterErr }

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
// participant tokens; result link tokens are redacted from paths) and
// metrics.
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if s.cl != nil {
			r = s.inbound(r)
		}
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
				s.log.Error("panic", "path", redactPath(r.URL.Path), "panic", rec, "stack", string(debug.Stack()), "request_id", rid)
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
			s.log.Log(r.Context(), lvl, "http", "method", r.Method, "path", redactPath(r.URL.Path), "status", sw.status,
				"bytes", sw.bytes, "duration_ms", d.Milliseconds(), "request_id", rid)
		}()
		// A request forwarded by another node was limited there already.
		if s.lim.api != nil && strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/v1/live/") &&
			(s.cl == nil || forwarded(r) == nil) {
			if !s.lim.api.Allow(s.clientIP(r)) {
				sw.Header().Set("Retry-After", "5")
				writeErr(sw, http.StatusTooManyRequests, "rate_limited", "too many requests")
				return
			}
		}
		if s.cl != nil && s.route(sw, r) {
			return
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
	if s.cl != nil {
		if f := forwarded(r); f != nil {
			return f.ip // verified forwarding header from another node
		}
	}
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
		emit("plenum_live_write_transactions_total", "Write batches (transactions) attempted.", "counter", float64(st.Commits))
		for _, m := range []live.Durability{live.DurabilityDurable, live.DurabilityFast} {
			v := 0.0
			if st.Durability == m {
				v = 1
			}
			emit("plenum_answer_durability_mode", "Server-wide answer receipt mode (1 for the active one; see live.durability).", "gauge", v, "mode", string(m))
		}
		emit("plenum_live_durable_sessions", "Loaded sessions whose answer receipts wait for the database commit.", "gauge", float64(st.DurableSessions))
		db := s.store.Stats()
		emit("plenum_db_open_connections", "Open DB connections.", "gauge", float64(db.OpenConnections))
		emit("plenum_db_in_use_connections", "DB connections in use.", "gauge", float64(db.InUse))
		emit("plenum_db_wait_count_total", "Waits for a DB connection.", "counter", float64(db.WaitCount))
		emit("plenum_uptime_seconds", "Process uptime.", "gauge", time.Since(s.started).Seconds())
		emit("plenum_streams_open", "Open SSE and WebSocket connections on this node (all kinds, relayed ones included).", "gauge", float64(s.streams.Load()))
		emit("plenum_goroutines", "Goroutines.", "gauge", float64(runtime.NumGoroutine()))
		// One series per node: during a rolling upgrade
		// count by (version) (plenum_build_info) shows the mix of versions.
		bi := buildinfo.Get(s.version)
		emit("plenum_build_info", "Version, source commit and Go toolchain of the running binary.", "gauge", 1,
			"version", bi.Version, "commit", bi.Commit, "goversion", bi.GoVersion)
		if s.live.Clustered() {
			cs := s.live.ClusterStats()
			emit("plenum_cluster_leases", "Session leases held by this node.", "gauge", float64(cs.Leases))
			emit("plenum_cluster_relays", "Sessions relayed from other nodes.", "gauge", float64(cs.Relays))
			emit("plenum_cluster_relayed_subscribers", "Streams served from relays.", "gauge", float64(cs.RelayedSubscribers))
			emit("plenum_cluster_frames_published_total", "Frames published on the bus.", "counter", float64(cs.FramesPublished))
			emit("plenum_cluster_frames_relayed_total", "Frames received from owners.", "counter", float64(cs.FramesRelayed))
			emit("plenum_cluster_bus_publish_errors_total", "Failed or dropped bus publishes.", "counter", float64(cs.BusPublishErrors))
			emit("plenum_cluster_bus_receive_errors_total", "Stale or malformed bus messages.", "counter", float64(cs.BusReceiveErrors))
			emit("plenum_cluster_bus_bad_mac_total", "Bus messages dropped for a bad signature.", "counter", float64(cs.BadMessages))
			emit("plenum_cluster_lease_renew_errors_total", "Failed lease renewals.", "counter", float64(cs.RenewErrors))
			emit("plenum_cluster_leases_lost_total", "Sessions dropped after losing their lease.", "counter", float64(cs.LeasesLost))
			up := 1.0
			if s.live.BusErr() != nil {
				up = 0
			}
			emit("plenum_cluster_bus_up", "1 while the bus is connected.", "gauge", up)
		}
		if s.rl != nil {
			rs := s.rl.Stats()
			emit("plenum_ratelimit_shared_requests_total", "Rate-limit decisions by the shared (Redis) limiters.", "counter", float64(rs.Requests))
			emit("plenum_ratelimit_shared_errors_total", "Failed Redis calls of the shared rate limiters.", "counter", float64(rs.Errors))
			emit("plenum_ratelimit_shared_fallbacks_total", "Rate-limit decisions made with node-local buckets because Redis was unavailable.", "counter", float64(rs.Fallbacks))
			up := 0.0
			if rs.Up {
				up = 1
			}
			emit("plenum_ratelimit_shared_up", "1 while the shared rate-limit Redis answers (0 after an error until the next success).", "gauge", up)
		}
	})
}

// RunMaintenance runs retention purges until ctx ends.
func (s *Server) RunMaintenance(ctx context.Context) {
	t := time.NewTicker(s.cfg.Privacy.PurgeInterval)
	defer t.Stop()
	go s.runSAMLRefresh(ctx)
	go s.runLTIGrades(ctx)
	go s.runScheduler(ctx)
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
	// Global and per-presentation retention; legal holds are honoured.
	s.purgeRetention(ctx, now)
	s.complianceMaintenance(ctx, s.now())
	s.purgeTokens(ctx)
	s.purgeSSO(ctx)
	s.purgeLTI(ctx)
	if _, err := s.store.PurgeOAuthStates(ctx, now); err != nil {
		s.log.Error("purging OAuth states failed", "err", err)
	}
	if n, err := s.store.PurgeResultShares(ctx, now); err != nil {
		s.log.Error("purging result links failed", "err", err)
	} else if n > 0 {
		s.log.Info("purged result links", "rows", n)
	}
	if d := s.cfg.Privacy.AuditRetentionDays; d > 0 {
		if _, err := s.store.PurgeAuditBefore(ctx, now-int64(d)*day); err != nil {
			s.log.Error("audit purge failed", "err", err)
		}
	}
}
