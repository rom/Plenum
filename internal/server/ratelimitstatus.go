package server

import (
	"context"
	"regexp"
	"time"
)

// rateLimitStatus is the rate-limit part of the admin overview.
type rateLimitStatus struct {
	// Mode is "off" (rate limiting disabled), "per_node" (each node keeps
	// its own buckets) or "shared" (buckets in Redis, shared by all nodes).
	Mode string `json:"mode"`
	// The rest is only set in shared mode.
	Reachable   *bool      `json:"reachable,omitempty"`
	Fallback    *bool      `json:"fallback,omitempty"`
	Requests    uint64     `json:"requests,omitempty"`
	Errors      uint64     `json:"errors,omitempty"`
	Fallbacks   uint64     `json:"fallbacks,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	LastErrorAt *time.Time `json:"last_error_at,omitempty"`
}

// rateLimitPingTimeout bounds the Redis check made for the overview.
const rateLimitPingTimeout = time.Second

func (s *Server) rateLimitOverview(ctx context.Context) rateLimitStatus {
	switch {
	case !s.cfg().RateLimit.Enabled:
		return rateLimitStatus{Mode: "off"}
	case s.rl == nil:
		return rateLimitStatus{Mode: "per_node"}
	}
	pctx, cancel := context.WithTimeout(ctx, rateLimitPingTimeout)
	defer cancel()
	reachable := s.rl.Ping(pctx) == nil
	st := s.rl.Stats()
	fallback := !st.Up
	out := rateLimitStatus{Mode: "shared", Reachable: &reachable, Fallback: &fallback,
		Requests: st.Requests, Errors: st.Errors, Fallbacks: st.Fallbacks, LastError: redactURLUserinfo(st.LastError)}
	if !st.LastErrorAt.IsZero() {
		at := st.LastErrorAt.UTC()
		out.LastErrorAt = &at
	}
	return out
}

// urlUserinfo matches the user[:password]@ part of a URL.
var urlUserinfo = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@\s"']*@`)

// redactURLUserinfo removes credentials from URLs in an error message, so
// that a Redis URL with a password never reaches the admin interface.
func redactURLUserinfo(s string) string {
	return urlUserinfo.ReplaceAllString(s, "${1}[redacted]@")
}
