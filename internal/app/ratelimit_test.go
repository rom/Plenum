package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/redis/redistest"
)

func serve(rt *Runtime, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.0.2.10:1234"
	w := httptest.NewRecorder()
	rt.Server.ServeHTTP(w, req)
	return w
}

// In cluster mode with a Redis bus, the shared rate limits reuse the bus's
// connection pool.
func TestBuild_SharedRateLimitsOnBus(t *testing.T) {
	rs, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	cfg := clusterConfig(t, rs.URL())
	cfg.RateLimit.Shared = true
	rt, err := Build(context.Background(), cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if rt.RateLimits == nil || rt.rlRedis != nil {
		t.Fatalf("shared rate limits not wired to the bus client: %v %v", rt.RateLimits, rt.rlRedis)
	}
	serve(rt, "POST", "/api/v1/auth/login", `{"email":"a@example.org","password":"x"}`)
	if st := rt.RateLimits.Stats(); st.Requests == 0 || st.Errors != 0 {
		t.Fatalf("limiter not used through Redis: %+v", st)
	}
	if rs.Count("EVALSHA") == 0 {
		t.Fatal("no script calls")
	}
	m := serve(rt, "GET", "/metrics", "").Body.String()
	for _, want := range []string{"plenum_ratelimit_shared_requests_total", "plenum_ratelimit_shared_errors_total 0", "plenum_ratelimit_shared_fallbacks_total 0", "plenum_ratelimit_shared_up 1"} {
		if !strings.Contains(m, want) {
			t.Fatalf("metrics lack %q", want)
		}
	}
}

// Without cluster mode, a separate Redis; when it is down the node still
// starts and stays ready, limiting locally.
func TestBuild_SharedRateLimitsOwnRedis(t *testing.T) {
	path, _ := writeConfig(t, "")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	url := rs.URL()
	rs.Close() // down
	cfg.Auth.SecretKey = "0123456789abcdef0123456789abcdef"
	cfg.RateLimit.Shared = true
	cfg.RateLimit.Redis.URL = url
	rt, err := Build(context.Background(), cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if rt.RateLimits == nil || rt.rlRedis == nil {
		t.Fatal("own client not opened")
	}
	if w := serve(rt, "GET", "/readyz", ""); w.Code != http.StatusOK {
		t.Fatalf("readyz with rate-limit Redis down: %d %s", w.Code, w.Body)
	}
	serve(rt, "POST", "/api/v1/auth/login", `{"email":"a@example.org","password":"x"}`)
	if st := rt.RateLimits.Stats(); st.Errors == 0 || st.Fallbacks == 0 || st.Up {
		t.Fatalf("no fallback: %+v", st)
	}
	if m := serve(rt, "GET", "/metrics", "").Body.String(); !strings.Contains(m, "plenum_ratelimit_shared_up 0") {
		t.Fatal("up gauge")
	}
	rt.Close()

	// Rate limiting off: no shared limits at all.
	cfg.RateLimit.Enabled = false
	rt, err = Build(context.Background(), cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if rt.RateLimits != nil {
		t.Fatal("shared limits without rate limiting")
	}
	rt.Close()

	// A bad CA file stops startup.
	cfg.RateLimit.Enabled = true
	cfg.RateLimit.Redis.URL = "rediss://127.0.0.1:1"
	cfg.RateLimit.Redis.CAFile = filepath.Join(t.TempDir(), "missing.pem")
	if _, err := Build(context.Background(), cfg, "test", io.Discard); err == nil || !strings.Contains(err.Error(), "rate_limit.redis") {
		t.Fatalf("missing CA: %v", err)
	}
}
