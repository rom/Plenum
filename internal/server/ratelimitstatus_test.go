package server

import (
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/redis"
	"github.com/rom/plenum/internal/redis/redistest"
)

// sharedLimiterEnv returns an env with rate limiting on and a shared
// limiter backed by a fake Redis.
func sharedLimiterEnv(t *testing.T) (*env, *redistest.Server) {
	t.Helper()
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true })
	srv, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	srv.SetEval(func(string, []string, []string) string { return ":1\r\n" })
	c, err := redis.New(redis.Options{URL: srv.URL(), DialTimeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	e.srv.rl = ratelimit.NewShared(ratelimit.SharedOptions{Client: c, Secret: []byte("0123456789abcdef0123456789abcdef"), RetryAfter: time.Hour})
	return e, srv
}

func rateLimitsOf(t *testing.T, e *env) (map[string]any, string) {
	t.Helper()
	var o map[string]any
	r := e.admin.do("GET", "/api/v1/admin/overview", nil)
	r.json(t, &o)
	if r.code != 200 {
		t.Fatalf("overview: %d %s", r.code, r.body)
	}
	rl, ok := o["rate_limits"].(map[string]any)
	if !ok {
		t.Fatalf("no rate_limits: %v", o)
	}
	return rl, string(r.body)
}

func TestOverview_RateLimitsNotShared(t *testing.T) {
	// Rate limiting off (the test default).
	e := newEnv(t)
	if rl, _ := rateLimitsOf(t, e); rl["mode"] != "off" || len(rl) != 1 {
		t.Fatalf("off: %v", rl)
	}
	// On, but every node keeps its own buckets.
	e = newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true })
	if rl, _ := rateLimitsOf(t, e); rl["mode"] != "per_node" || len(rl) != 1 {
		t.Fatalf("per node: %v", rl)
	}
}

func TestOverview_RateLimitsSharedHealthy(t *testing.T) {
	e, _ := sharedLimiterEnv(t)
	l := e.srv.rl.New("overview_test", 60, 5, 10)
	if !l.Allow("ip") || !l.Allow("ip") {
		t.Fatal("allow")
	}
	rl, _ := rateLimitsOf(t, e)
	if rl["mode"] != "shared" || rl["reachable"] != true || rl["fallback"] != false || rl["requests"] != 2.0 {
		t.Fatalf("healthy: %v", rl)
	}
	for _, k := range []string{"errors", "fallbacks", "last_error", "last_error_at"} {
		if _, ok := rl[k]; ok {
			t.Fatalf("%s set while healthy: %v", k, rl)
		}
	}
}

func TestOverview_RateLimitsSharedFallback(t *testing.T) {
	e, srv := sharedLimiterEnv(t)
	l := e.srv.rl.New("overview_test", 60, 5, 10)
	srv.SetEval(func(string, []string, []string) string { return "-ERR boom\r\n" })
	before := time.Now().Add(-time.Second)
	l.Allow("ip") // error: decided locally
	l.Allow("ip") // within RetryAfter: local without asking Redis
	srv.Close()
	rl, _ := rateLimitsOf(t, e)
	if rl["mode"] != "shared" || rl["reachable"] != false || rl["fallback"] != true ||
		rl["requests"] != 2.0 || rl["errors"] != 1.0 || rl["fallbacks"] != 2.0 {
		t.Fatalf("fallback: %v", rl)
	}
	if !strings.Contains(rl["last_error"].(string), "boom") {
		t.Fatalf("last error: %v", rl["last_error"])
	}
	at, err := time.Parse(time.RFC3339Nano, rl["last_error_at"].(string))
	if err != nil || at.Before(before) || at.After(time.Now().Add(time.Second)) {
		t.Fatalf("last error at: %v %v", rl["last_error_at"], err)
	}
}

func TestOverview_RateLimitsRedactsCredentials(t *testing.T) {
	e, srv := sharedLimiterEnv(t)
	l := e.srv.rl.New("overview_test", 60, 5, 10)
	srv.SetEval(func(string, []string, []string) string {
		return "-ERR cannot reach rediss://plenum:hunter2secret@redis.internal:6380/0\r\n"
	})
	l.Allow("ip")
	rl, body := rateLimitsOf(t, e)
	if strings.Contains(body, "hunter2secret") || strings.Contains(body, "plenum:hunter2") {
		t.Fatalf("credential leaked: %s", body)
	}
	if got := rl["last_error"].(string); !strings.Contains(got, "rediss://[redacted]@redis.internal:6380/0") {
		t.Fatalf("redacted: %q", got)
	}
}

func TestRedactURLUserinfo(t *testing.T) {
	for in, want := range map[string]string{
		"": "",
		"redis: dial: dial tcp 10.0.0.1:6379: connection refused": "redis: dial: dial tcp 10.0.0.1:6379: connection refused",
		"bad url redis://u:p@h:1 and rediss://:pw@x/2":            "bad url redis://[redacted]@h:1 and rediss://[redacted]@x/2",
		`parse "redis://user@host"`:                               `parse "redis://[redacted]@host"`,
		"redis://host/0 has no credentials":                       "redis://host/0 has no credentials",
	} {
		if got := redactURLUserinfo(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
