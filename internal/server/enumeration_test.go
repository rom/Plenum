package server

import (
	"testing"

	"github.com/rom/plenum/internal/config"
)

// Security regression: join codes must not be enumerable. Unknown codes on
// any audience route spend a per-IP miss budget; once spent, hits and misses
// alike get 429 so the 404-vs-401 difference is no longer an oracle.
func TestSecurity_JoinCodeEnumerationThrottled(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.RateLimit.Enabled = true
		c.RateLimit.CodeMissesPerMinutePerIP = 3
	})
	p := e.admin.createPres(quizDeck())
	g := e.client()

	misses := []resp{
		g.do("POST", "/api/v1/join", map[string]string{"code": "000001"}),
		g.do("GET", "/api/v1/live/000002/state", nil),
		g.do("POST", "/api/v1/live/000003/respond", map[string]any{}),
	}
	for i, r := range misses {
		if r.code != 404 {
			t.Fatalf("miss %d: want 404, got %d %s", i, r.code, r.body)
		}
	}
	for name, r := range map[string]resp{
		"join valid code":  g.do("POST", "/api/v1/join", map[string]string{"code": p.Code}),
		"state valid code": g.do("GET", "/api/v1/live/"+p.Code+"/state", nil),
		"me unknown code":  g.do("GET", "/api/v1/live/000004/me", nil),
	} {
		if r.code != 429 {
			t.Fatalf("%s after budget spent: want 429, got %d", name, r.code)
		}
	}
}

// Valid codes never consume the miss budget.
func TestSecurity_JoinCodeHitsAreFree(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.RateLimit.Enabled = true
		c.RateLimit.CodeMissesPerMinutePerIP = 1
	})
	p := e.admin.createPres(quizDeck())
	c := e.client()
	for i := 0; i < 20; i++ {
		if r := c.do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code != 200 {
			t.Fatalf("join %d: want 200, got %d %s", i, r.code, r.body)
		}
	}
}

// Boundary: 0 disables the guard.
func TestBoundary_JoinCodeGuardDisabled(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.RateLimit.Enabled = true
		c.RateLimit.CodeMissesPerMinutePerIP = 0
	})
	c := e.client()
	for i := 0; i < 50; i++ {
		if r := c.do("GET", "/api/v1/live/000009/state", nil); r.code != 404 {
			t.Fatalf("guard disabled: want 404, got %d", r.code)
		}
	}
}
