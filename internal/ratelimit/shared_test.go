package ratelimit

import (
	"bytes"
	"context"
	"crypto/rand"
	"log/slog"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/redis"
	"github.com/rom/plenum/internal/redis/redistest"
)

// fakeBuckets runs the bucket script's logic in Go for the fake Redis
// server (which cannot run Lua), with a controllable server clock. The Lua
// script itself is exercised against a real Redis in TestShared_RealRedis.
type fakeBuckets struct {
	mu   sync.Mutex
	now  float64 // seconds
	b    map[string][2]float64
	keys []string
}

func (f *fakeBuckets) eval(src string, keys, args []string) string {
	if !strings.Contains(src, "redis.call('TIME')") || len(keys) != 1 || len(args) != 4 {
		return "-ERR unexpected script call\r\n"
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rate, _ := strconv.ParseFloat(args[0], 64)
	burst, _ := strconv.ParseFloat(args[1], 64)
	n, _ := strconv.ParseFloat(args[2], 64)
	f.keys = append(f.keys, keys[0])
	st, ok := f.b[keys[0]]
	if args[3] == "peek" {
		if !ok {
			return ":0\r\n"
		}
		tokens := st[0]
		if f.now > st[1] {
			tokens += (f.now - st[1]) * rate
		}
		if tokens < 1 {
			return ":1\r\n"
		}
		return ":0\r\n"
	}
	if !ok {
		st = [2]float64{burst, f.now}
	}
	if f.now > st[1] {
		st = [2]float64{math.Min(burst, st[0]+(f.now-st[1])*rate), f.now}
	}
	res := ":0\r\n"
	if st[0] >= n {
		st[0] -= n
		res = ":1\r\n"
	}
	f.b[keys[0]] = st
	return res
}

func fakeRedis(t *testing.T) (*redistest.Server, *fakeBuckets, *redis.Client) {
	t.Helper()
	srv, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	fb := &fakeBuckets{now: 1000, b: map[string][2]float64{}}
	srv.SetEval(fb.eval)
	c, err := redis.New(redis.Options{URL: srv.URL(), DialTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return srv, fb, c
}

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func TestShared_NilFactoryIsLocal(t *testing.T) {
	var s *Shared
	l := s.New("login", 60, 1, 100)
	if l.shared != nil || !l.Allow("a") || l.Allow("a") {
		t.Fatal("nil Shared must make a local limiter")
	}
}

func TestShared_InvalidName(t *testing.T) {
	_, _, c := fakeRedis(t)
	s := NewShared(SharedOptions{Client: c, Secret: testSecret})
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	s.New("Bad Name", 1, 1, 1)
}

// Two nodes with their own clients and limiters share one budget.
func TestShared_TwoNodesShareBudget(t *testing.T) {
	srv, fb, c1 := fakeRedis(t)
	c2, err := redis.New(redis.Options{URL: srv.URL()})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	a := NewShared(SharedOptions{Client: c1, Secret: testSecret}).New("login", 60, 3, 100)
	b := NewShared(SharedOptions{Client: c2, Secret: testSecret}).New("login", 60, 3, 100)
	if !a.Allow("1.2.3.4") || !b.Allow("1.2.3.4") || !a.Allow("1.2.3.4") {
		t.Fatal("burst denied")
	}
	if b.Allow("1.2.3.4") || a.Allow("1.2.3.4") {
		t.Fatal("nodes do not share the budget")
	}
	if !b.Exhausted("1.2.3.4") || a.Exhausted("5.6.7.8") {
		t.Fatal("exhausted")
	}
	if !a.Allow("5.6.7.8") {
		t.Fatal("keys not independent")
	}
	fb.mu.Lock()
	fb.now += 1 // one token per second
	fb.mu.Unlock()
	if b.Exhausted("1.2.3.4") || !b.Allow("1.2.3.4") || a.Allow("1.2.3.4") {
		t.Fatal("refill")
	}
	// Different limiter names are different buckets.
	other := NewShared(SharedOptions{Client: c1, Secret: testSecret}).New("join", 60, 1, 100)
	if !other.Allow("1.2.3.4") {
		t.Fatal("names not independent")
	}
	if a.Len() != 0 {
		t.Fatalf("local buckets used while Redis is up: %d", a.Len())
	}
	// First call per connection pool falls back from EVALSHA to EVAL once;
	// EVAL caches the script.
	if n := srv.Count("EVAL"); n != 1 {
		t.Fatalf("EVAL calls: %d", n)
	}
	srv.FlushScripts()
	if !a.Allow("9.9.9.9") || srv.Count("EVAL") != 2 {
		t.Fatal("NOSCRIPT recovery")
	}
	st := a.shared.Stats()
	if st.Errors != 0 || st.Fallbacks != 0 || !st.Up || st.Requests == 0 || !st.LastErrorAt.IsZero() {
		t.Fatalf("%+v", st)
	}
}

func TestShared_KeysAreHashed(t *testing.T) {
	_, fb, c := fakeRedis(t)
	s := NewShared(SharedOptions{Client: c, Secret: testSecret})
	l := s.New("forgot_addr", 1, 1, 100)
	l.Allow("alice@example.org")
	fb.mu.Lock()
	keys := append([]string(nil), fb.keys...)
	fb.mu.Unlock()
	if len(keys) != 1 || !strings.HasPrefix(keys[0], "plenum:rl:forgot_addr:") || strings.Contains(keys[0], "alice") {
		t.Fatalf("key: %v", keys)
	}
	if got := len(strings.TrimPrefix(keys[0], "plenum:rl:forgot_addr:")); got != 22 {
		t.Fatalf("hash length %d", got)
	}
	if s.Key("a", "x") == s.Key("b", "x") || s.Key("a", "x") == s.Key("a", "y") {
		t.Fatal("collisions")
	}
	other := NewShared(SharedOptions{Client: c, Secret: []byte("another secret")})
	if other.Key("a", "x") == s.Key("a", "x") {
		t.Fatal("hash not keyed by the secret")
	}
}

func TestShared_FallbackAndRecovery(t *testing.T) {
	srv, _, c := fakeRedis(t)
	var logs bytes.Buffer
	var mu sync.Mutex
	s := NewShared(SharedOptions{Client: c, Secret: testSecret, RetryAfter: time.Minute, LogEvery: time.Hour,
		Log: slog.New(slog.NewTextHandler(lockedWriter{&mu, &logs}, nil))})
	now := time.Unix(5000, 0)
	s.now = func() time.Time { return now }
	l := s.New("login", 60, 2, 100)
	l.SetClock(func() time.Time { return now })
	srv.SetEval(func(string, []string, []string) string { return "-ERR boom\r\n" })
	// Local bucket: burst 2, then denied - neither open nor closed.
	if !l.Allow("ip") || !l.Allow("ip") || l.Allow("ip") || !l.Exhausted("ip") {
		t.Fatal("local fallback")
	}
	st := s.Stats()
	if st.Up || st.Errors != 1 || st.Fallbacks != 4 || !strings.Contains(st.LastError, "boom") || !st.LastErrorAt.Equal(now) {
		t.Fatalf("stats %+v", st)
	}
	if srv.Count("EVALSHA")+srv.Count("EVAL") != 2 {
		t.Fatalf("Redis asked during the retry window: %d %d", srv.Count("EVALSHA"), srv.Count("EVAL"))
	}
	// Recovery after RetryAfter.
	fb := &fakeBuckets{now: 1, b: map[string][2]float64{}}
	srv.SetEval(fb.eval)
	now = now.Add(time.Minute)
	if !l.Allow("ip") || !s.Stats().Up {
		t.Fatal("no recovery")
	}
	// A second failure within LogEvery is not logged again.
	srv.SetEval(func(string, []string, []string) string { return "+OK\r\n" }) // wrong reply type
	now = now.Add(time.Second)
	l.Allow("ip")
	mu.Lock()
	out := logs.String()
	mu.Unlock()
	if strings.Count(out, "Redis unavailable") != 1 || !strings.Contains(out, "reachable again") {
		t.Fatalf("logs: %s", out)
	}
	if !strings.Contains(s.Stats().LastError, "unexpected reply") {
		t.Fatal(s.Stats().LastError)
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// A Redis that accepts connections but never answers must cost at most
// the timeout, once per retry window.
func TestShared_SlowRedisFallsBack(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var conns []net.Conn
	var mu sync.Mutex
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	defer func() {
		mu.Lock()
		for _, c := range conns {
			c.Close()
		}
		mu.Unlock()
	}()
	c, err := redis.New(redis.Options{URL: "redis://" + ln.Addr().String()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := NewShared(SharedOptions{Client: c, Secret: testSecret, Timeout: 50 * time.Millisecond, RetryAfter: time.Hour})
	l := s.New("join", 60, 1, 100)
	start := time.Now()
	if !l.Allow("ip") || l.Allow("ip") {
		t.Fatal("local fallback")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
	if st := s.Stats(); st.Errors != 1 || st.Fallbacks != 2 || st.Up {
		t.Fatalf("%+v", st)
	}
}

func TestShared_RedisDown(t *testing.T) {
	srv, _, c := fakeRedis(t)
	srv.Close()
	s := NewShared(SharedOptions{Client: c, Secret: testSecret})
	l := s.New("qa", 60, 1, 100)
	if !l.Allow("x") || l.Allow("x") || s.Stats().Errors != 1 {
		t.Fatalf("%+v", s.Stats())
	}
	if err := s.Ping(context.Background()); err == nil {
		t.Fatal("ping")
	}
}

// TestShared_RealRedis runs the Lua script against a real server when
// PLENUM_TEST_REDIS_URL is set (CI's database job).
func TestShared_RealRedis(t *testing.T) {
	url := os.Getenv("PLENUM_TEST_REDIS_URL")
	if url == "" {
		t.Skip("PLENUM_TEST_REDIS_URL not set")
	}
	c1, err := redis.New(redis.Options{URL: url})
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := redis.New(redis.Options{URL: url})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	ctx := context.Background()
	// A random secret gives this run its own keys.
	secret := make([]byte, 32)
	rand.Read(secret)
	s1 := NewShared(SharedOptions{Client: c1, Secret: secret, Timeout: time.Second})
	s2 := NewShared(SharedOptions{Client: c2, Secret: secret, Timeout: time.Second})
	if err := s1.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	// Make the first call go through NOSCRIPT -> EVAL.
	if _, err := c1.Do(ctx, "SCRIPT", "FLUSH"); err != nil {
		t.Fatal(err)
	}
	key := "198.51.100.7"
	a := s1.New("login", 0.001, 3, 100) // practically no refill
	b := s2.New("login", 0.001, 3, 100)
	defer c1.Do(ctx, "DEL", s1.Key("login", key))
	if a.Exhausted(key) {
		t.Fatal("unknown key exhausted")
	}
	if v, _ := c1.Do(ctx, "EXISTS", s1.Key("login", key)); v.Int != 0 {
		t.Fatal("peek created the bucket")
	}
	if !a.Allow(key) || !b.Allow(key) || !b.Allow(key) {
		t.Fatal("burst denied")
	}
	if a.Allow(key) || b.Allow(key) || !a.Exhausted(key) || !b.Exhausted(key) {
		t.Fatal("budget not shared")
	}
	if s1.Stats().Errors != 0 || s2.Stats().Errors != 0 || a.Len() != 0 {
		t.Fatalf("%+v %+v", s1.Stats(), s2.Stats())
	}
	// The Redis key holds a hash, not the address, and expires.
	v, err := c1.Do(ctx, "HGETALL", s1.Key("login", key))
	if err != nil || len(v.Array) != 4 {
		t.Fatalf("%+v %v", v, err)
	}
	if ttl, _ := c1.Do(ctx, "PTTL", s1.Key("login", key)); ttl.Int <= 0 || ttl.Int > 7*24*3600*1000 {
		t.Fatalf("ttl %d", ttl.Int)
	}
	keys, _ := c1.Do(ctx, "KEYS", "plenum:rl:*198.51.100.7*")
	if len(keys.Array) != 0 {
		t.Fatal("clear-text key in Redis")
	}

	// Refill uses the server clock: 10 tokens per second, burst 1.
	r := s1.New("join", 600, 1, 100)
	rk := "refill-" + key
	defer c1.Do(ctx, "DEL", s1.Key("join", rk))
	if !r.Allow(rk) || r.Allow(rk) {
		t.Fatal("burst 1")
	}
	if ttl, _ := c1.Do(ctx, "PTTL", s1.Key("join", rk)); ttl.Int <= 0 || ttl.Int > 1100 {
		t.Fatalf("ttl %d, want <= time to refill + 1s", ttl.Int)
	}
	time.Sleep(150 * time.Millisecond)
	if r.Exhausted(rk) || !r.AllowN(rk, 1) {
		t.Fatal("no refill")
	}
	// Asking for more than the burst never succeeds and takes nothing.
	time.Sleep(150 * time.Millisecond)
	if r.AllowN(rk, 2) || !r.Allow(rk) {
		t.Fatal("AllowN above burst")
	}
}
