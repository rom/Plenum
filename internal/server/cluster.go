package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Cluster routing (scale-out, see docs/ARCHITECTURE.md). Every running
// presentation has one owner node (the lease holder). A request for a
// presentation owned by another live node is reverse-proxied to that
// node, except the live streams, which are served here from a relay of the
// owner's frames (authentication still runs here). A proxied request
// carries a signed header naming the sending node and the original client
// address; it is never forwarded again.
const (
	forwardHeader   = "X-Plenum-Forwarded"
	forwardIPHeader = "X-Plenum-Client-Ip"
	forwardSkew     = 30 * time.Second
	leaseCacheTTL   = time.Second
	codeCacheTTL    = 10 * time.Second
	clusterCacheMax = 50000
)

type clusterState struct {
	node      string
	addr      string
	key       []byte
	transport *http.Transport
	now       func() time.Time

	mu     sync.Mutex
	leases map[string]leaseEntry
	codes  map[string]codeEntry
}

type leaseEntry struct {
	l     store.Lease
	found bool
	exp   time.Time
}

type codeEntry struct {
	id  string
	exp time.Time
	run bool // a rehearsal code of the presentation (served by its owner)
}

type forwardInfo struct{ node, ip string }

type forwardKey struct{}

func newClusterState(cfg config.Cluster, secret []byte) (*clusterState, error) {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("plenum-cluster-forward-v1"))
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile) // #nosec G304 -- operator supplied path
		if err != nil {
			return nil, fmt.Errorf("cluster.ca_file: %w", err)
		}
		tc.RootCAs = x509.NewCertPool()
		if !tc.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("cluster.ca_file: no certificates found")
		}
	}
	return &clusterState{
		node: cfg.NodeID, addr: cfg.AdvertiseURL, key: m.Sum(nil), now: time.Now,
		leases: map[string]leaseEntry{}, codes: map[string]codeEntry{},
		transport: &http.Transport{
			Proxy:                 nil, // node-to-node traffic never goes through an outbound proxy
			DialContext:           (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSClientConfig:       tc,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 2 * time.Minute, // AI summaries and exports can take a while
			ExpectContinueTimeout: time.Second,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConnsPerHost:   64,
		},
	}, nil
}

func (c *clusterState) mac(node, ts, method, path, ip string) string {
	m := hmac.New(sha256.New, c.key)
	for _, p := range []string{"v1", node, ts, method, path, ip} {
		m.Write([]byte(p))
		m.Write([]byte{0})
	}
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// sign returns the forwarding header value for a request.
func (c *clusterState) sign(method, path, ip string) string {
	ts := strconv.FormatInt(c.now().UnixMilli(), 10)
	return "v1:" + c.node + ":" + ts + ":" + c.mac(c.node, ts, method, path, ip)
}

// verify checks a forwarding header.
func (c *clusterState) verify(v, method, path, ip string) (string, bool) {
	parts := strings.Split(v, ":")
	if len(parts) != 4 || parts[0] != "v1" || !config.ValidNodeID(parts[1]) || parts[1] == c.node || net.ParseIP(ip) == nil {
		return "", false
	}
	ms, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", false
	}
	if d := c.now().Sub(time.UnixMilli(ms)); d > forwardSkew || d < -forwardSkew {
		return "", false
	}
	want := c.mac(parts[1], parts[2], method, path, ip)
	if !hmac.Equal([]byte(want), []byte(parts[3])) {
		return "", false
	}
	return parts[1], true
}

// inbound strips the forwarding headers from every request and trusts
// them (as context) only when the signature is valid.
func (s *Server) inbound(r *http.Request) *http.Request {
	v, ip := r.Header.Get(forwardHeader), r.Header.Get(forwardIPHeader)
	if v == "" && ip == "" {
		return r
	}
	r.Header.Del(forwardHeader)
	r.Header.Del(forwardIPHeader)
	node, ok := s.cl.verify(v, r.Method, r.URL.Path, ip)
	if !ok {
		s.metrics.Add("plenum_cluster_forward_rejected_total", "Requests with an invalid node-to-node forwarding header (ignored).", 1)
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), forwardKey{}, &forwardInfo{node: node, ip: ip}))
}

func forwarded(r *http.Request) *forwardInfo {
	f, _ := r.Context().Value(forwardKey{}).(*forwardInfo)
	return f
}

// streamPatterns are the live streams edges serve from relays.
var streamPatterns = map[string]bool{
	"GET /api/v1/live/{code}/stream":               true,
	"GET /api/v1/live/{code}/ws":                   true,
	"GET /api/v1/presentations/{id}/live/stream":   true,
	"GET /api/v1/presentations/{id}/live/ws":       true,
	"GET /api/v1/presentations/{id}/qa/stream":     true,
	"GET /api/v1/presentations/{id}/qa/ws":         true,
	"GET /api/v1/presentations/{id}/cohost/stream": true,
	"GET /api/v1/presentations/{id}/cohost/ws":     true,
	"GET /api/v1/remote/stream":                    true,
	"GET /api/v1/remote/ws":                        true,
	"GET /api/v1/embed/stream":                     true,
	"GET /api/v1/embed/ws":                         true,
}

// target resolves the presentation a request is about. ok is false for
// requests that are not presentation scoped or cannot be resolved (they
// are handled locally and the handler answers).
func (s *Server) target(r *http.Request, pattern string) (id string, stream, ok bool) {
	_, path, _ := strings.Cut(pattern, " ")
	seg := strings.Split(r.URL.Path, "/")
	ctx := r.Context()
	switch {
	case strings.HasPrefix(path, "/api/v1/presentations/{id}"):
		if len(seg) > 4 && model.ValidID(seg[4]) {
			id = seg[4]
		}
	case strings.HasPrefix(path, "/api/v1/rehearsals/{rid}"):
		// A run lives on the node that owns its presentation, whose id
		// starts the run id.
		if len(seg) > 4 {
			if pid, _, ok := strings.Cut(seg[4], "-"); ok && model.ValidID(pid) {
				id = pid
			}
		}
	case strings.HasPrefix(path, "/api/v1/live/{code}/"):
		if len(seg) > 4 {
			var run bool
			id, run = s.cl.presForCode(ctx, s, seg[4])
			if run {
				// Rehearsal runs have no relays: their phone streams
				// are proxied to the node that holds the run.
				return id, false, id != ""
			}
		}
	case pattern == "POST /api/v1/join":
		id, _ = s.cl.presForCode(ctx, s, peekJoinCode(r))
	case strings.HasPrefix(path, "/api/v1/remote"):
		if c, ok := s.parseRemote(tokenOf(r, remoteHeader)); ok {
			id = c.presID
		}
	case strings.HasPrefix(path, "/api/v1/embed"):
		if c, ok := s.parseEmbed(tokenOf(r, embedHeader)); ok {
			id = c.presID
		}
	case strings.HasPrefix(path, "/api/v1/shared/results"):
		// Live result links read the running session's results.
		if tok := r.Header.Get(shareHeader); shareTokenRE.MatchString(tok) {
			if x, err := s.store.ResultShareByToken(ctx, auth.HashToken(tok)); err == nil && x.Mode == store.ShareModeLive {
				id = x.PresentationID
			}
		}
	}
	return id, streamPatterns[pattern], id != ""
}

func tokenOf(r *http.Request, header string) string {
	if t := r.Header.Get(header); t != "" {
		return t
	}
	return r.URL.Query().Get("t")
}

// peekJoinCode reads the join code from a POST /api/v1/join body and puts
// the bytes back for the handler.
func peekJoinCode(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	buf, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(buf), r.Body), r.Body}
	if err != nil || len(buf) > 4096 {
		return ""
	}
	var in struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(buf, &in) != nil {
		return ""
	}
	return in.Code
}

// presForCode resolves a join code (short cache; unknown codes are not
// cached and fall through to the handler). run reports a rehearsal code,
// which is resolved to the presentation it was started from.
func (c *clusterState) presForCode(ctx context.Context, s *Server, code string) (id string, run bool) {
	code = normalizeCode(code)
	if code == "" {
		return "", false
	}
	now := c.now()
	c.mu.Lock()
	e, ok := c.codes[code]
	c.mu.Unlock()
	if ok && now.Before(e.exp) {
		return e.id, e.run
	}
	if s.rehearsalByCode(code) != nil {
		return "", false // a run on this node: handled here
	}
	p, err := s.presByCode(ctx, code)
	if err != nil {
		// A code the presentation gave up (quarantine): route its
		// participants to the owner, which checks their tokens. Not
		// cached.
		if id, herr := s.store.HeldCodeOwner(ctx, code, s.cfg().Live.CodeQuarantine); herr == nil {
			return id, false
		}
	}
	if err != nil && len(code) == 12 {
		// A rehearsal code starts with the real presentation's code: route
		// it to that presentation's owner, which runs the rehearsal. Codes
		// chosen by presenters have 4-12 characters, so try each prefix
		// that leaves room for random digits, longest first.
		for n := 10; n >= 4 && err != nil; n-- {
			p, err = s.presByCode(ctx, code[:n])
		}
		run = err == nil
	}
	if err != nil {
		return "", false
	}
	c.mu.Lock()
	if len(c.codes) >= clusterCacheMax {
		c.codes = map[string]codeEntry{}
	}
	c.codes[code] = codeEntry{id: p.ID, exp: now.Add(codeCacheTTL), run: run}
	c.mu.Unlock()
	return p.ID, run
}

// lease returns the (briefly cached) lease of a presentation.
func (c *clusterState) lease(ctx context.Context, s *Server, id string) (store.Lease, bool) {
	now := c.now()
	c.mu.Lock()
	e, ok := c.leases[id]
	c.mu.Unlock()
	if ok && now.Before(e.exp) && e.l.Live(now) {
		return e.l, e.found
	}
	l, err := s.store.GetLease(ctx, id)
	found := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.Lease{}, false // database trouble: handle locally
	}
	if !found || !l.Live(now) {
		// Nobody owns it: this node will try to take it. Not cached, so
		// a lost race is seen at once on the retry.
		return l, found
	}
	c.mu.Lock()
	if len(c.leases) >= clusterCacheMax {
		c.leases = map[string]leaseEntry{}
	}
	// The cached copy is used until the next lookup or until its expiry
	// time as read, whichever is first; the owner keeps renewing it.
	c.leases[id] = leaseEntry{l: l, found: found, exp: now.Add(leaseCacheTTL)}
	c.mu.Unlock()
	return l, found
}

func (c *clusterState) forget(id string) {
	c.mu.Lock()
	delete(c.leases, id)
	c.mu.Unlock()
}

// route decides where a request is handled in cluster mode. It returns
// true when the request was proxied to the owner node.
func (s *Server) route(w http.ResponseWriter, r *http.Request) bool {
	if forwarded(r) != nil {
		return false // never forward twice
	}
	_, pattern := s.mux.Handler(r)
	id, stream, ok := s.target(r, pattern)
	if !ok {
		return false
	}
	if s.live.Loaded(id) != nil {
		return false // running here (Get re-checks the lease)
	}
	if s.live.Draining() {
		s.cl.forget(id) // our cached view may be our own released lease
	}
	l, found := s.cl.lease(r.Context(), s, id)
	if !found || l.NodeID == s.cl.node || !l.Live(s.cl.now()) || stream {
		return false
	}
	r.Pattern = pattern // metrics label
	s.proxy(w, r, id, l)
	return true
}

// clusterOverview lists the nodes' leases for the admin overview (the
// "sessions" list there is this node's own).
func (s *Server) clusterOverview(ctx context.Context) any {
	if !s.live.Clustered() {
		return nil
	}
	type lease struct {
		PresentationID string `json:"presentation_id"`
		Node           string `json:"node"`
	}
	out := map[string]any{"node": s.cfg().Cluster.NodeID, "stats": s.live.ClusterStats(), "bus": "up"}
	if err := s.live.BusErr(); err != nil {
		out["bus"] = "down"
	}
	if ls, err := s.store.LiveLeases(ctx); err == nil {
		list := make([]lease, 0, len(ls))
		for _, l := range ls {
			list = append(list, lease{PresentationID: l.PresentationID, Node: l.NodeID})
		}
		out["leases"] = list
	}
	return out
}

// proxy forwards a request to the lease holder's advertise URL.
func (s *Server) proxy(w http.ResponseWriter, r *http.Request, id string, l store.Lease) {
	fail := func(err error) {
		s.cl.forget(id)
		s.metrics.Add("plenum_cluster_proxied_requests_total", "Requests proxied to the owner node, by outcome.", 1, "outcome", "error")
		s.log.Warn("cluster: proxy to owner failed", "node", l.NodeID, "path", r.URL.Path, "err", err)
		w.Header().Set("Retry-After", "1")
		writeErr(w, http.StatusServiceUnavailable, "moved", "the session is moving, please retry")
	}
	target, err := url.Parse(l.Addr)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		fail(fmt.Errorf("invalid advertise URL %q", l.Addr))
		return
	}
	// The owner sets its own response headers.
	for k := range w.Header() {
		delete(w.Header(), k)
	}
	if r.Method == http.MethodGet && (strings.HasSuffix(r.URL.Path, "/stream") || strings.HasSuffix(r.URL.Path, "/ws")) {
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Time{})
		_ = rc.SetWriteDeadline(time.Time{})
	}
	ip := s.clientIP(r)
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host // keep the public host (origin checks, links)
			pr.Out.Header.Set(forwardHeader, s.cl.sign(pr.Out.Method, pr.Out.URL.Path, ip))
			pr.Out.Header.Set(forwardIPHeader, ip)
		},
		Transport:     s.cl.transport,
		FlushInterval: -1,
		ErrorLog:      slog.NewLogLogger(s.log.Handler(), slog.LevelDebug),
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode == http.StatusServiceUnavailable {
				s.cl.forget(id) // the owner is draining or moving: look again next time
			}
			s.metrics.Add("plenum_cluster_proxied_requests_total", "Requests proxied to the owner node, by outcome.", 1, "outcome", "ok")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) { fail(err) },
	}
	rp.ServeHTTP(w, r)
}
