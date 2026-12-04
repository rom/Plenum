package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/cluster/bus"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

// Multi-node tests: several in-process servers share one database and an
// in-memory bus. They run on SQLite (a test-only setup: configuration
// rejects SQLite in cluster mode) and, when PLENUM_TEST_POSTGRES_DSN /
// PLENUM_TEST_MYSQL_DSN are set, on those databases too.

const clusterTTL = 600 * time.Millisecond

var clusterSecret = []byte("0123456789abcdef0123456789abcdef")

type node struct {
	*env
	name   string
	halted atomic.Bool
}

type cluster struct {
	t       *testing.T
	driver  string
	dsn     string
	hub     *bus.Hub
	nodes   []*node
	jar     http.CookieJar
	csrf    string
	presID  string
	code    string
	setupDB sync.Once
}

// clusterBackends lists the databases to run multi-node tests on.
func clusterBackends(t *testing.T) map[string]string {
	out := map[string]string{"sqlite": "file:" + filepath.Join(t.TempDir(), "cluster.db")}
	if dsn := os.Getenv("PLENUM_TEST_POSTGRES_DSN"); dsn != "" {
		out["postgres"] = dsn
	}
	if dsn := os.Getenv("PLENUM_TEST_MYSQL_DSN"); dsn != "" {
		out["mysql"] = dsn
	}
	return out
}

func eachCluster(t *testing.T, fn func(t *testing.T, driver, dsn string)) {
	for driver, dsn := range clusterBackends(t) {
		t.Run(driver, func(t *testing.T) { fn(t, driver, dsn) })
	}
}

// dropAll empties an external test database.
func dropAll(t *testing.T, driver, dsn string) {
	t.Helper()
	name := map[string]string{"postgres": "pgx", "mysql": "mysql"}[driver]
	db, err := sql.Open(name, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema()`
	if driver == "mysql" {
		q = `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE()`
	}
	rows, err := db.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	for _, tb := range tables {
		if _, err := db.Exec("DROP TABLE IF EXISTS " + tb); err != nil {
			t.Fatalf("drop %s: %v", tb, err)
		}
	}
}

func newCluster(t *testing.T, driver, dsn string, n int) *cluster {
	t.Helper()
	if driver != "sqlite" {
		dropAll(t, driver, dsn)
	}
	jar, _ := cookiejar.New(nil)
	c := &cluster{t: t, driver: driver, dsn: dsn, hub: bus.NewHub(), jar: jar}
	for i := 0; i < n; i++ {
		c.add(string(rune('a' + i)))
	}
	// One operator, logged in once: sessions live in the shared database.
	a := c.nodes[0]
	if _, err := CreateUser(context.Background(), a.st, 12, NewUserInput("admin@example.com", "Admin", auth.RoleAdmin, testPassword)); err != nil {
		t.Fatal(err)
	}
	cl := c.client(a)
	if r := cl.do("POST", "/api/v1/auth/login", map[string]string{"email": "admin@example.com", "password": testPassword}); r.code != 200 {
		t.Fatalf("login: %d %s", r.code, r.body)
	}
	cl.refreshCSRF()
	c.csrf = cl.csrf
	return c
}

func (c *cluster) add(name string) *node {
	t := c.t
	cfg := config.Default()
	cfg.Live.BroadcastInterval = 20 * time.Millisecond
	cfg.Live.PersistInterval = 50 * time.Millisecond
	cfg.RateLimit.Enabled = false
	cfg.Cluster = config.Cluster{Enabled: true, NodeID: name, LeaseTTL: clusterTTL}
	var handler atomic.Pointer[http.Handler]
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*handler.Load()).ServeHTTP(w, r) }))
	cfg.Cluster.AdvertiseURL = ts.URL
	// Keep idle connections as a real node does (database.max_idle_conns):
	// without them every statement opens a new connection, which for SQLite
	// under -race takes long enough that most 200 ms lease renewals time
	// out, and the owner answers "busy" for seconds at a time.
	st, err := store.Open(context.Background(), c.driver, c.dsn, store.Options{MaxOpenConns: 8, MaxIdleConns: cfg.Database.MaxIdleConns})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	sw := &syncWriter{w: logs}
	log := slog.New(slog.NewTextHandler(sw, &slog.HandlerOptions{Level: slog.LevelDebug}))
	b := c.hub.Bus()
	lm := live.NewManager(live.Config{BroadcastInterval: cfg.Live.BroadcastInterval, HeartbeatInterval: 200 * time.Millisecond,
		PersistInterval: cfg.Live.PersistInterval, IdleUnloadAfter: time.Hour, MaxParticipants: 1000,
		MaxOpenTextPerSlide: 100, MaxQuestionsPerSession: 100,
		Cluster: &live.ClusterConfig{NodeID: name, Addr: ts.URL, LeaseTTL: clusterTTL, Leases: st, Bus: b, Key: bus.DeriveKey(clusterSecret)},
	}, st, moderation.New(nil, nil), log)
	srv := New(Deps{Config: cfg, Source: testSource(cfg), Store: st, Live: lm, Log: log, Secret: clusterSecret, Version: "test"})
	if err := srv.ClusterError(); err != nil {
		t.Fatal(err)
	}
	var h http.Handler = srv
	handler.Store(&h)
	n := &node{env: &env{t: t, cfg: cfg, st: st, lm: lm, srv: srv, ts: ts, logs: logs, logMu: &sw.mu}, name: name}
	t.Cleanup(func() {
		ts.CloseClientConnections()
		ts.Close()
		srv.CloseRehearsals()
		if n.halted.Load() {
			lm.Halt()
		} else {
			lm.Close()
		}
		b.Close()
		st.Close()
		if t.Failed() {
			// The nodes' logs say why (a late renewal, a lost lease...).
			t.Logf("node %s log:\n%s", name, n.logText())
		}
	})
	c.nodes = append(c.nodes, n)
	return n
}

// client returns a client of the shared operator session aimed at n.
func (c *cluster) client(n *node) *client {
	return &client{e: n.env, hc: &http.Client{Jar: c.jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		headers: map[string]string{}, csrf: c.csrf, retryBusy: true}
}

// participant joins through n.
func (c *cluster) join(n *node, code string) *participant {
	c.t.Helper()
	// retryBusy: a 503 "busy" is the documented answer while the owner's
	// lease renewal is late (the 600 ms test lease lapses on an overloaded
	// CI runner); clients retry it, and so does this one, for a bounded time.
	cl := &client{e: n.env, hc: &http.Client{}, headers: map[string]string{}, retryBusy: true}
	r := cl.do("POST", "/api/v1/join", map[string]string{"code": code})
	if r.code != 200 {
		c.t.Fatalf("join via %s: %d %s", n.name, r.code, r.body)
	}
	var j joinResponse
	r.json(c.t, &j)
	cl.headers[participantHeader] = j.Token
	return &participant{client: cl, code: code, token: j.Token, id: j.Participant}
}

// on aims a participant at another node.
func (p *participant) on(n *node) *participant {
	cl := &client{e: n.env, hc: p.hc, headers: p.headers, retryBusy: true}
	return &participant{client: cl, code: p.code, token: p.token, id: p.id}
}

func (c *cluster) start(owner *node) *model.Presentation {
	c.t.Helper()
	p := c.client(owner).createPres(quizDeck())
	if r := c.client(owner).control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		c.t.Fatalf("start: %d %s", r.code, r.body)
	}
	c.presID, c.code = p.ID, p.Code
	return p
}

func (c *cluster) lease() store.Lease {
	l, _ := c.nodes[0].st.GetLease(context.Background(), c.presID)
	return l
}

func eventuallyT(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitEnd drains an SSE stream until it ends and reports whether it said
// bye.
func (s *sse) waitEnd(t *testing.T) (bye bool) {
	t.Helper()
	deadline := time.After(8 * time.Second)
	for {
		select {
		case f, open := <-s.frames:
			if !open {
				return bye
			}
			if f == "BYE" {
				bye = true
			}
		case <-deadline:
			t.Fatal("stream did not end")
		}
	}
}

func frameField(t *testing.T, f string, key string) any {
	var v map[string]any
	if err := json.Unmarshal([]byte(f), &v); err != nil {
		t.Fatalf("frame %q: %v", f, err)
	}
	return v[key]
}

func metric(t *testing.T, n *node, name string) string {
	t.Helper()
	r := (&client{e: n.env, hc: &http.Client{}, headers: map[string]string{}}).do("GET", "/metrics", nil)
	var out []string
	for _, l := range strings.Split(string(r.body), "\n") {
		if strings.HasPrefix(l, name) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestCluster_ThreeNodes(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 3)
		a, b, cn := c.nodes[0], c.nodes[1], c.nodes[2]
		p := c.start(a)
		if l := c.lease(); l.NodeID != "a" || l.Addr != a.ts.URL {
			t.Fatalf("lease: %+v", l)
		}
		// Presenter on a, participants join via b and c and stream there.
		pres := openSSE(t, a.env, c.client(a), "/api/v1/presentations/"+p.ID+"/live/stream")
		p1 := c.join(b, p.Code)
		p2 := c.join(cn, p.Code)
		s1 := openSSE(t, b.env, p1.client, "/api/v1/live/"+p.Code+"/stream")
		s2 := openSSE(t, cn.env, p2.client, "/api/v1/live/"+p.Code+"/stream?t="+p2.token)
		for _, s := range []*sse{s1, s2} {
			s.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
		}
		pres.waitFor(t, func(f string) bool { return frameField(t, f, "online") == float64(2) })
		// Vote via the other nodes (proxied to a), reveal via b.
		if r := p1.on(cn).respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
			t.Fatalf("respond via c: %d %s", r.code, r.body)
		}
		if r := p2.on(b).respond("mc", model.Answer{Choices: []string{"b"}}); r.code != 200 {
			t.Fatalf("respond via b: %d %s", r.code, r.body)
		}
		if r := c.client(b).control(p.ID, live.Control{Action: "show_results"}); r.code != 200 {
			t.Fatalf("control via b: %d %s", r.code, r.body)
		}
		pres.waitFor(t, func(f string) bool { return strings.Contains(f, `"respondents":{"mc":2}`) })
		for _, s := range []*sse{s1, s2} {
			s.waitFor(t, func(f string) bool { return frameField(t, f, "results_visible") == true })
		}
		// Snapshot via c is proxied; WebSocket participant on c is relayed.
		if r := c.client(cn).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil); r.code != 200 || !strings.Contains(string(r.body), `"online":2`) {
			t.Fatalf("snapshot via c: %d %s", r.code, r.body)
		}
		ws, code := cn.dialWS("/api/v1/live/"+p.Code+"/ws?t="+p1.token, nil, nil)
		if code != 101 {
			t.Fatalf("ws via c: %d", code)
		}
		readFrame(t, ws, "state")
		pres.waitFor(t, func(f string) bool { return frameField(t, f, "online") == float64(3) })
		// Remote and embed streams are relayed too.
		var rl remoteLink
		c.client(a).do("POST", "/api/v1/presentations/"+p.ID+"/remote", map[string]any{}).json(t, &rl)
		rs := openSSE(t, b.env, &client{e: b.env, hc: &http.Client{}, headers: map[string]string{}}, "/api/v1/remote/stream?t="+rl.Token)
		rs.waitFor(t, func(f string) bool { return frameField(t, f, "type") == "presenter" })
		if r := (&client{e: cn.env, hc: &http.Client{}, headers: map[string]string{remoteHeader: rl.Token}}).do("POST", "/api/v1/remote/control", live.Control{Action: "next"}); r.code != 200 {
			t.Fatalf("remote control via c: %d %s", r.code, r.body)
		}
		bad := (&client{e: b.env, hc: &http.Client{}, headers: map[string]string{}}).do("GET", "/api/v1/remote/stream?t="+rl.Token+"x", nil)
		if bad.code != 401 {
			t.Fatalf("bad remote token on an edge: %d", bad.code)
		}
		var el embedLink
		c.client(b).do("POST", "/api/v1/presentations/"+p.ID+"/embed", map[string]any{}).json(t, &el)
		es := openSSE(t, cn.env, &client{e: cn.env, hc: &http.Client{}, headers: map[string]string{embedHeader: el.Token}}, "/api/v1/embed/stream")
		es.waitFor(t, func(f string) bool { return frameField(t, f, "type") == "presenter" })
		if r := c.client(cn).do("DELETE", "/api/v1/presentations/"+p.ID+"/embed", nil); r.code != 204 {
			t.Fatalf("revoke embed via c: %d", r.code)
		}
		if r := (&client{e: b.env, hc: &http.Client{}, headers: map[string]string{embedHeader: el.Token}}).do("GET", "/api/v1/embed/stream", nil); r.code != 401 {
			t.Fatalf("revoked embed link still streams on an edge: %d", r.code)
		}
		// Presence (collab) is routed to the owner, streams included.
		ps := openSSE(t, cn.env, c.client(cn), "/api/v1/presentations/"+p.ID+"/presence/stream")
		ps.waitFor(t, func(f string) bool { return frameField(t, f, "type") == "hello" })
		pws, code := b.dialWS("/api/v1/presentations/"+p.ID+"/presence/ws", nil, c.client(b).hc)
		if code != 101 {
			t.Fatalf("presence ws via b: %d", code)
		}
		readFrame(t, pws, "hello")
		// Metrics, readiness and the admin overview.
		if m := metric(t, b, "plenum_cluster_relays"); !strings.Contains(m, " 1") {
			t.Fatalf("relays metric on b: %q", m)
		}
		if m := metric(t, cn, `plenum_cluster_proxied_requests_total{outcome="ok"}`); m == "" {
			t.Fatal("no proxied requests counted on c")
		}
		if m := metric(t, a, "plenum_cluster_leases"); !strings.Contains(m, " 1") {
			t.Fatalf("leases metric on a: %q", m)
		}
		var ov map[string]any
		c.client(b).do("GET", "/api/v1/admin/overview", nil).json(t, &ov)
		if cl, _ := ov["cluster"].(map[string]any); cl == nil || !strings.Contains(mustJSON(cl["leases"]), `"node":"a"`) {
			t.Fatalf("overview cluster: %v", ov["cluster"])
		}
		for _, n := range c.nodes {
			r := (&client{e: n.env, hc: &http.Client{}, headers: map[string]string{}}).do("GET", "/readyz", nil)
			if r.code != 200 || !strings.Contains(string(r.body), `"bus":"up"`) {
				t.Fatalf("readyz %s: %d %s", n.name, r.code, r.body)
			}
		}
		c.hub.SetDown(errSim)
		if r := (&client{e: b.env, hc: &http.Client{}, headers: map[string]string{}}).do("GET", "/readyz", nil); r.code != 503 || !strings.Contains(string(r.body), `"bus":"down"`) {
			t.Fatalf("readyz with the bus down: %d %s", r.code, r.body)
		}
		if m := metric(t, b, "plenum_cluster_bus_up"); !strings.Contains(m, " 0") {
			t.Fatalf("bus_up metric: %q", m)
		}
		c.hub.SetDown(nil)
	})
}

var errSim = io.ErrUnexpectedEOF

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestCluster_GracefulHandover(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 2)
		a, b := c.nodes[0], c.nodes[1]
		p := c.start(a)
		part := c.join(b, p.Code)
		if r := part.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
			t.Fatalf("respond: %d %s", r.code, r.body)
		}
		rel := openSSE(t, b.env, part.client, "/api/v1/live/"+p.Code+"/stream")
		rel.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
		local := openSSE(t, a.env, part.on(a).client, "/api/v1/live/"+p.Code+"/stream")
		local.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
		var before live.MyAnswers
		part.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &before)
		if len(before.Answers) != 1 {
			t.Fatalf("answer missing before the handover: %+v", before)
		}
		ws, code := b.dialWS("/api/v1/live/"+p.Code+"/ws?t="+part.token, nil, nil)
		if code != 101 {
			t.Fatalf("ws via b: %d", code)
		}
		readFrame(t, ws, "state")
		// Node a shuts down the way Serve does: drain, then stop.
		a.lm.Drain()
		if r := (&client{e: a.env, hc: &http.Client{}, headers: map[string]string{}}).do("GET", "/readyz", nil); r.code != 503 || !strings.Contains(string(r.body), "draining") {
			t.Fatalf("readyz while draining: %d %s", r.code, r.body)
		}
		if bye := rel.waitEnd(t); bye {
			t.Fatal("relayed stream said bye on a handover")
		}
		if bye := local.waitEnd(t); bye {
			t.Fatal("owner stream said bye on a handover")
		}
		if st := wsCloseStatus(t, ws); st != websocket.StatusServiceRestart {
			t.Fatalf("relayed websocket closed with %v, want 1012", st)
		}
		// The next stream request on b takes the session over at once.
		again := openSSE(t, b.env, part.client, "/api/v1/live/"+p.Code+"/stream")
		again.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
		if l := c.lease(); l.NodeID != "b" {
			t.Fatalf("lease after handover: %+v", l)
		}
		var mine live.MyAnswers
		part.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
		if len(mine.Answers) != 1 {
			t.Fatalf("answer lost in the handover: %+v", mine)
		}
		// Requests that still reach the draining node go to the new owner.
		if r := c.client(a).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil); r.code != 200 {
			t.Fatalf("draining node proxies to the new owner: %d %s", r.code, r.body)
		}
	})
}

func TestCluster_CrashTakeover(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 2)
		a, b := c.nodes[0], c.nodes[1]
		p := c.start(a)
		part := c.join(b, p.Code)
		rel := openSSE(t, b.env, part.client, "/api/v1/live/"+p.Code+"/stream")
		rel.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
		// A crash loses what was not saved yet (up to one persist interval).
		eventuallyT(t, "state saved", func() bool {
			st, _ := b.lm.StoredState(context.Background(), p.ID)
			return st.Active
		})
		// a crashes: no drain, no lease release, connections refused.
		a.halted.Store(true)
		a.lm.Halt()
		a.ts.CloseClientConnections()
		a.ts.Close()
		// Before the lease expires, proxied requests fail fast with a retry.
		r := c.client(b).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil)
		if r.code != 503 || r.header.Get("Retry-After") != "1" {
			t.Fatalf("request to a dead owner: %d %s", r.code, r.body)
		}
		if m := metric(t, b, `plenum_cluster_proxied_requests_total{outcome="error"}`); m == "" {
			t.Fatal("proxy error not counted")
		}
		// The relay's watchdog ends the stream without bye.
		if bye := rel.waitEnd(t); bye {
			t.Fatal("stream said bye after an owner crash")
		}
		eventuallyT(t, "takeover after the TTL", func() bool {
			r := c.client(b).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil)
			return r.code == 200
		})
		if l := c.lease(); l.NodeID != "b" || l.Epoch < 2 {
			t.Fatalf("lease after takeover: %+v", l)
		}
		again := openSSE(t, b.env, part.client, "/api/v1/live/"+p.Code+"/stream")
		again.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
	})
}

func TestCluster_ConcurrentFirstRequests(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 2)
		a, b := c.nodes[0], c.nodes[1]
		p := c.client(a).createPres(quizDeck())
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, n := range []*node{a, b} {
			wg.Add(1)
			go func(i int, n *node) {
				defer wg.Done()
				codes[i] = c.client(n).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).code
			}(i, n)
		}
		wg.Wait()
		for _, code := range codes {
			if code != 200 && code != 503 {
				t.Fatalf("codes %v", codes)
			}
		}
		owners := 0
		for _, n := range c.nodes {
			if n.lm.Loaded(p.ID) != nil {
				owners++
			}
		}
		if owners != 1 {
			t.Fatalf("%d nodes run the session", owners)
		}
		// After the race every node serves the session: the owner itself,
		// the other through the owner. A 503 with Retry-After is the
		// documented "retry" answer and may still come once: the test
		// lease is short (600 ms), and under the race detector two nodes
		// acquiring at once on SQLite can use up the owner's local lease
		// deadline before its first renewal, so it answers "busy" until
		// the renewal. Any other status fails at once.
		for _, n := range c.nodes {
			eventuallyT(t, "node "+n.name+" serving the session", func() bool {
				r := c.client(n).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil)
				if r.code != 200 && r.code != 503 {
					t.Fatalf("after the race, %s: %d %s", n.name, r.code, r.body)
				}
				return r.code == 200
			})
		}
		owners = 0
		for _, n := range c.nodes {
			if n.lm.Loaded(p.ID) != nil {
				owners++
			}
		}
		if owners != 1 {
			t.Fatalf("%d nodes run the session after the retries", owners)
		}
	})
}

func TestCluster_ForwardingHeaders(t *testing.T) {
	c := newCluster(t, "sqlite", "file:"+filepath.Join(t.TempDir(), "fw.db"), 3)
	a, b, cn := c.nodes[0], c.nodes[1], c.nodes[2]
	p := c.start(a)
	path := "/api/v1/presentations/" + p.ID + "/live"
	// A valid header from b reaches c: c does not forward it again.
	signed := b.srv.cl.sign("GET", path, "203.0.113.9")
	r := c.client(cn).raw("GET", path, nil, map[string]string{forwardHeader: signed, forwardIPHeader: "203.0.113.9"})
	if r.code != 503 || r.errCode() != "moved" || r.header.Get("Retry-After") != "1" {
		t.Fatalf("forwarded request to a non-owner: %d %s", r.code, r.body)
	}
	// Forged or replayed headers are ignored: c proxies as usual.
	for name, hdr := range map[string]map[string]string{
		"garbage":    {forwardHeader: "v1:b:1:xyz", forwardIPHeader: "203.0.113.9"},
		"other path": {forwardHeader: b.srv.cl.sign("GET", "/api/v1/info", "203.0.113.9"), forwardIPHeader: "203.0.113.9"},
		"other ip":   {forwardHeader: signed, forwardIPHeader: "198.51.100.1"},
		"ip only":    {forwardIPHeader: "203.0.113.9"},
	} {
		if r := c.client(cn).raw("GET", path, nil, hdr); r.code != 200 {
			t.Fatalf("%s: forged header changed routing: %d %s", name, r.code, r.body)
		}
	}
	if m := metric(t, cn, "plenum_cluster_forward_rejected_total"); !strings.Contains(m, " 4") {
		t.Fatalf("rejected headers: %q", m)
	}
	// The client address is trusted only with a valid signature.
	req := httptest.NewRequest("GET", path, nil)
	req.RemoteAddr = "192.0.2.7:1234"
	req.Header.Set(forwardHeader, signed)
	req.Header.Set(forwardIPHeader, "203.0.113.9")
	if ip := cn.srv.clientIP(cn.srv.inbound(req)); ip != "203.0.113.9" {
		t.Fatalf("valid forward: %s", ip)
	}
	for _, mut := range []func(*http.Request){
		func(r *http.Request) { r.Header.Set(forwardHeader, strings.Replace(signed, "v1:b:", "v1:c:", 1)) }, // own node id
		func(r *http.Request) { r.Header.Set(forwardIPHeader, "not-an-ip") },
		func(r *http.Request) { r.Method = "POST" },
		func(r *http.Request) { r.Header.Set(forwardHeader, "v1:b:notatime:x") },
		func(r *http.Request) {
			cl := &clusterState{node: "b", key: b.srv.cl.key, now: func() time.Time { return time.Now().Add(-time.Minute) }}
			r.Header.Set(forwardHeader, cl.sign("GET", path, "203.0.113.9"))
		},
	} {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "192.0.2.7:1234"
		req.Header.Set(forwardHeader, signed)
		req.Header.Set(forwardIPHeader, "203.0.113.9")
		mut(req)
		out := cn.srv.inbound(req)
		if ip := cn.srv.clientIP(out); ip != "192.0.2.7" {
			t.Fatalf("forged forward trusted: %s", ip)
		}
		if out.Header.Get(forwardHeader) != "" || out.Header.Get(forwardIPHeader) != "" {
			t.Fatal("forwarding headers not stripped")
		}
	}
	// Proxying needs a valid advertise URL in the lease.
	rec := httptest.NewRecorder()
	cn.srv.proxy(rec, httptest.NewRequest("GET", path, nil), p.ID, store.Lease{NodeID: "a", Addr: "ftp://x"})
	if rec.Code != 503 {
		t.Fatalf("bad advertise url: %d", rec.Code)
	}
}

func TestCluster_BadBusMessagesDropped(t *testing.T) {
	c := newCluster(t, "sqlite", "file:"+filepath.Join(t.TempDir(), "bm.db"), 2)
	a, b := c.nodes[0], c.nodes[1]
	p := c.start(a)
	part := c.join(b, p.Code)
	rel := openSSE(t, b.env, part.client, "/api/v1/live/"+p.Code+"/stream")
	rel.waitFor(t, func(f string) bool { return frameField(t, f, "active") == true })
	evil := c.hub.Bus()
	defer evil.Close()
	forged := bus.NewCodec(bus.DeriveKey([]byte("attacker with bus access only!!!")), "a")
	subj := live.SubjectFrames(p.ID)
	_ = evil.Publish(context.Background(), subj, forged.Seal(subj, bus.KindFrame, append([]byte{0}, `{"type":"state","title":"INJECTED"}`...)))
	_ = evil.Publish(context.Background(), subj, forged.Seal(subj, bus.KindGone, []byte{2}))
	eventuallyT(t, "bad MAC metric", func() bool { return strings.Contains(metric(t, b, "plenum_cluster_bus_bad_mac_total"), " 2") })
	// The stream is still up and never saw the injected frame.
	if r := c.client(a).control(p.ID, live.Control{Action: "lock"}); r.code != 200 {
		t.Fatal(r.code)
	}
	f := rel.waitFor(t, func(f string) bool { return frameField(t, f, "locked") == true })
	if strings.Contains(f, "INJECTED") {
		t.Fatal("forged frame delivered")
	}
}

// TestCluster_SingleNodeUnaffected checks that forwarding headers mean
// nothing without cluster mode.
func TestCluster_SingleNodeUnaffected(t *testing.T) {
	e := newEnv(t)
	req := httptest.NewRequest("GET", "/api/v1/info", nil)
	req.RemoteAddr = "192.0.2.7:1234"
	req.Header.Set(forwardHeader, "v1:b:1:x")
	req.Header.Set(forwardIPHeader, "203.0.113.9")
	if ip := e.srv.clientIP(req); ip != "192.0.2.7" {
		t.Fatal(ip)
	}
	r := e.client().do("GET", "/readyz", nil)
	if r.code != 200 || strings.Contains(string(r.body), "bus") {
		t.Fatalf("single node readyz: %s", r.body)
	}
	if _, err := e.lm.Source(context.Background(), "missing"); err == nil {
		t.Fatal("source of a missing presentation")
	}
}

// wsCloseStatus reads until the socket closes and returns the status.
func wsCloseStatus(t *testing.T, c *websocket.Conn) websocket.StatusCode {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for {
		typ, b, err := c.Read(ctx)
		if err != nil {
			return websocket.CloseStatus(err)
		}
		if typ == websocket.MessageText && strings.Contains(string(b), `"bye"`) {
			t.Fatalf("bye on a handover: %s", b)
		}
	}
}
