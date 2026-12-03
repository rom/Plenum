package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRateLimitShared_FromBus(t *testing.T) {
	c, err := parse(t, clusterBase+"rate_limit: {shared: true}\n")
	if err != nil {
		t.Fatal(err)
	}
	r, fromBus := c.SharedRateLimitRedis()
	if !c.RateLimit.Shared || !fromBus || r.URL != "redis://:pw@redis:6379/0" {
		t.Fatalf("%+v %v", r, fromBus)
	}
}

func TestRateLimitShared_OwnRedisWithoutCluster(t *testing.T) {
	pw := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(pw, []byte("rl-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := parse(t, `
auth: {secret_key: "0123456789abcdef0123456789abcdef"}
rate_limit:
  shared: true
  redis: {url: "rediss://rl:6380/2", username: plenum, password_file: `+pw+`, ca_file: /etc/ca.pem}
`)
	if err != nil {
		t.Fatal(err)
	}
	r, fromBus := c.SharedRateLimitRedis()
	if fromBus || r.URL != "rediss://rl:6380/2" || r.Password != "rl-secret" || r.Username != "plenum" || r.CAFile != "/etc/ca.pem" {
		t.Fatalf("%+v", r)
	}
	red := c.Redacted()
	if red.RateLimit.Redis.Password != "REDACTED" {
		t.Fatal("password not redacted")
	}
	c.RateLimit.Redis.URL = "redis://u:inline@rl:6379"
	if red := c.Redacted(); strings.Contains(red.RateLimit.Redis.URL, "inline") {
		t.Fatal(red.RateLimit.Redis.URL)
	}
	// Not shared: no Redis needed.
	if _, err := parse(t, "rate_limit: {shared: false}\n"); err != nil {
		t.Fatal(err)
	}
	if r, _ := Default().SharedRateLimitRedis(); r.URL != "" {
		t.Fatal(r)
	}
}

func TestRateLimitShared_Invalid(t *testing.T) {
	const key = `auth: {secret_key: "0123456789abcdef0123456789abcdef"}` + "\n"
	for name, tc := range map[string]struct{ yaml, want string }{
		"noredis":  {key + "rate_limit: {shared: true}\n", "rate_limit.shared: needs Redis"},
		"natsbus":  {strings.Replace(strings.Replace(clusterBase, "kind: redis", "kind: nats", 1), `"redis://:pw@redis:6379/0"`, `"nats://n:4222"`, 1) + "rate_limit: {shared: true}\n", "needs Redis"},
		"busurl":   {key + "cluster: {bus: {kind: redis, url: 'http://x'}}\nrate_limit: {shared: true}\n", "cluster.bus.url must be redis://"},
		"url":      {key + "rate_limit: {shared: true, redis: {url: 'http://r'}}\n", "rate_limit.redis.url"},
		"nourl":    {key + "rate_limit: {redis: {password: x}}\n", "need rate_limit.redis.url"},
		"pwfile":   {key + "rate_limit: {redis: {url: 'redis://r', password_file: /nonexistent}}\n", "rate_limit.redis.password_file"},
		"secret":   {"rate_limit: {shared: true, redis: {url: 'redis://r'}}\n", "auth.secret_key or auth.secret_key_file must be set"},
		"badparse": {key + "rate_limit: {shared: true, redis: {url: '::'}}\n", "rate_limit.redis.url"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parse(t, tc.yaml)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
