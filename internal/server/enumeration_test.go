package server

import (
	"testing"

	"github.com/rom/plenum/internal/config"
)

// Regression/security: join codes must not be enumerable without throttling.
func TestSecurity_JoinCodeEnumerationThrottled(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Limits.CodeMissesPerMinute = 3 })
	p := e.presenter()
	pres := p.importDeck(t, map[string]any{"title": "Enum", "slides": []any{map[string]any{"type": "word_cloud", "title": "Hi"}}})
	s := p.startSession(t, pres.ID)
	guesser := e.client()

	misses := 0
	for _, code := range []string{"100000", "100001", "100002", "abc"} {
		r := guesser.get("/api/v1/join/" + code)
		if r.code == 404 {
			misses++
		}
	}
	if misses != 3 {
		t.Fatalf("expected the first 3 misses to be 404, got %d", misses)
	}
	// Budget spent: even a valid code is now refused for this IP, on every audience route.
	for _, path := range []string{"/api/v1/join/" + s.Code, "/api/v1/join/" + s.Code + "/state", "/api/v1/join/100003/me"} {
		if r := guesser.get(path); r.code != 429 {
			t.Fatalf("%s: expected 429 after miss budget is spent, got %d", path, r.code)
		}
	}
	if r := guesser.post("/api/v1/join/"+s.Code, map[string]any{}); r.code != 429 {
		t.Fatalf("join: expected 429, got %d", r.code)
	}
}

func TestBoundary_JoinCodeGuardDisabledAtZero(t *testing.T) {
	e := newEnv(t) // test config leaves the guard at 0 (disabled)
	c := e.client()
	for i := 0; i < 50; i++ {
		if r := c.get("/api/v1/join/123456"); r.code != 404 {
			t.Fatalf("guard disabled: expected 404, got %d", r.code)
		}
	}
}

func TestLimiter_ExhaustedDoesNotConsume(t *testing.T) {
	l := newLimiter(60, 2)
	if l.exhausted("k") {
		t.Fatal("unknown key is not exhausted")
	}
	l.allow("k")
	if l.exhausted("k") {
		t.Fatal("one token left")
	}
	l.allow("k")
	if !l.exhausted("k") {
		t.Fatal("bucket should be empty")
	}
	var nl *limiter
	if nl.exhausted("k") {
		t.Fatal("nil limiter never exhausted")
	}
}
