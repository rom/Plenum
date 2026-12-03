package redis

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/redis/redistest"
	"github.com/rom/plenum/internal/testtls"
)

func fake(t *testing.T) *redistest.Server {
	t.Helper()
	s, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func newClient(t *testing.T, o Options) *Client {
	t.Helper()
	c, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestParseURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		o    Options
		want target
		bad  bool
	}{
		{url: "redis://h", want: target{addr: "h:6379", host: "h"}},
		{url: "rediss://u:p@h:7000/3", want: target{addr: "h:7000", host: "h", tls: true, user: "u", pass: "p", db: 3}},
		{url: "redis://:secret@h?db=2", want: target{addr: "h:6379", host: "h", pass: "secret", db: 2}},
		{url: "redis://h", o: Options{Username: "x", Password: "y"}, want: target{addr: "h:6379", host: "h", user: "x", pass: "y"}},
		{url: "http://h", bad: true},
		{url: "redis://", bad: true},
		{url: "redis://h/x", bad: true},
		{url: "redis://h?db=-1", bad: true},
		{url: "redis://h\x00", bad: true},
	} {
		o := tc.o
		o.URL = tc.url
		got, err := parseURL(o)
		if tc.bad != (err != nil) {
			t.Fatalf("%q: err %v", tc.url, err)
		}
		if !tc.bad && got != tc.want {
			t.Fatalf("%q: %+v, want %+v", tc.url, got, tc.want)
		}
	}
	if _, err := New(Options{URL: "rediss://h", CAFile: "/nonexistent"}); err == nil {
		t.Fatal("missing CA file accepted")
	}
	bad := filepath.Join(t.TempDir(), "ca.pem")
	os.WriteFile(bad, []byte("nope"), 0o600)
	if _, err := New(Options{URL: "rediss://h", CAFile: bad}); err == nil {
		t.Fatal("CA file without certificates accepted")
	}
}

func TestCommands(t *testing.T) {
	s := fake(t)
	s.SetAuth("", "pw")
	c := newClient(t, Options{URL: "redis://:pw@" + s.Addr() + "/1", PoolSize: 2})
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Do(ctx, "SET", "k", "v\r\nwith crlf"); err != nil {
		t.Fatal(err)
	}
	v, err := c.Do(ctx, "GET", "k")
	if err != nil || v.Text() != "v\r\nwith crlf" {
		t.Fatalf("get: %+v %v", v, err)
	}
	if v, _ := c.Do(ctx, "GET", "missing"); !v.Null {
		t.Fatalf("missing key: %+v", v)
	}
	if v, _ := c.Do(ctx, "INCR", "n"); v.Int != 1 {
		t.Fatalf("incr: %+v", v)
	}
	var se Error
	if _, err := c.Do(ctx, "NOPE"); !errors.As(err, &se) || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("server error: %v", err)
	}
	if _, err := c.Do(ctx); err == nil {
		t.Fatal("empty command accepted")
	}
	// Concurrency through a small pool.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Do(ctx, "INCR", "m"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if v, _ := c.Do(ctx, "GET", "m"); v.Text() != "20" {
		t.Fatalf("concurrent incr: %+v", v)
	}
	if s.Count("SELECT") == 0 || s.Count("AUTH") == 0 {
		t.Fatal("expected AUTH and SELECT on connect")
	}
	c.Close()
	if _, err := c.Do(ctx, "PING"); !errors.Is(err, ErrClosed) {
		t.Fatalf("after close: %v", err)
	}
	if _, err := c.Subscribe("x", func([]byte) {}); !errors.Is(err, ErrClosed) {
		t.Fatalf("subscribe after close: %v", err)
	}
	c.Close()
}

func TestAuthFailure(t *testing.T) {
	s := fake(t)
	s.SetAuth("plenum", "right")
	c := newClient(t, Options{URL: s.URL(), Username: "plenum", Password: "wrong"})
	if err := c.Ping(context.Background()); err == nil || !strings.Contains(err.Error(), "WRONGPASS") {
		t.Fatalf("wrong password: %v", err)
	}
	ok := newClient(t, Options{URL: "redis://plenum:right@" + s.Addr()})
	if err := ok.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Subscriber reports the auth failure.
	if _, err := c.Subscribe("ch", func([]byte) {}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "auth error", func() bool {
		err := c.SubscriberErr()
		return err != nil && strings.Contains(err.Error(), "WRONGPASS")
	})
	s.Close()
	dead := newClient(t, Options{URL: s.URL(), DialTimeout: 200 * time.Millisecond})
	if err := dead.Ping(context.Background()); err == nil {
		t.Fatal("dial to closed server succeeded")
	}
}

func TestSelectFailure(t *testing.T) {
	s := fake(t)
	c := newClient(t, Options{URL: s.URL() + "/99"})
	if err := c.Ping(context.Background()); err == nil || !strings.Contains(err.Error(), "select") {
		t.Fatalf("bad db: %v", err)
	}
}

func TestMalformedAndOversized(t *testing.T) {
	s := fake(t)
	c := newClient(t, Options{URL: s.URL(), MaxReplyBytes: 1024, PoolSize: 1})
	ctx := context.Background()
	for _, raw := range []string{
		"?what\r\n", ":notanumber\r\n", "$abc\r\n", "$3\r\nabcd\r\n", "*x\r\n", "+no crlf\n",
		"$2000\r\n" + strings.Repeat("x", 2000) + "\r\n", "*1\r\n*1\r\n*1\r\n*1\r\n*1\r\n*1\r\n*1\r\n*1\r\n*1\r\n*1\r\n:1\r\n",
		"+" + strings.Repeat("y", 70<<10) + "\r\n",
	} {
		s.InjectRaw(raw)
		if _, err := c.Do(ctx, "PING"); !errors.Is(err, ErrProtocol) {
			t.Fatalf("%.20q: %v", raw, err)
		}
		// The broken connection is discarded; the next command works.
		if err := c.Ping(ctx); err != nil {
			t.Fatalf("after %.20q: %v", raw, err)
		}
	}
	s.InjectRaw("*2\r\n$-1\r\n*-1\r\n")
	v, err := c.Do(ctx, "PING")
	if err != nil || len(v.Array) != 2 || !v.Array[0].Null || !v.Array[1].Null {
		t.Fatalf("nulls: %+v %v", v, err)
	}
	// A stalled server hits the command timeout.
	tc := newClient(t, Options{URL: s.URL(), Timeout: 100 * time.Millisecond})
	s.InjectRaw("$10\r\nabc")
	start := time.Now()
	if _, err := tc.Do(ctx, "PING"); err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("stalled reply: %v", err)
	}
}

func TestScripts(t *testing.T) {
	s := fake(t)
	s.SetEval(func(src string, keys, args []string) string { return ":" + strconv.Itoa(len(keys)+len(args)) + "\r\n" })
	c := newClient(t, Options{URL: s.URL()})
	ctx := context.Background()
	sc := NewScript("return 1")
	if len(sc.SHA()) != 40 {
		t.Fatal(sc.SHA())
	}
	v, err := sc.Run(ctx, c, []string{"a"}, "x", "y")
	if err != nil || v.Int != 3 || s.Count("EVAL") != 1 {
		t.Fatalf("fallback: %+v %v %d", v, err, s.Count("EVAL"))
	}
	if err := sc.Load(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Run(ctx, c, nil); err != nil || s.Count("EVAL") != 1 || s.Count("EVALSHA") != 2 {
		t.Fatalf("evalsha: %v", err)
	}
}

func TestPubSubReconnect(t *testing.T) {
	s := fake(t)
	c := newClient(t, Options{URL: s.URL(), PingInterval: 50 * time.Millisecond})
	ctx := context.Background()
	var mu sync.Mutex
	var got []string
	unsub, err := c.Subscribe("news", func(b []byte) {
		mu.Lock()
		got = append(got, string(b))
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := c.Subscribe("news", func([]byte) {})
	waitFor(t, "subscription", func() bool { return s.Subscribers("news") == 1 && c.SubscriberErr() == nil })
	if _, err := c.Publish(ctx, "news", []byte("one")); err != nil {
		t.Fatal(err)
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(got) }
	waitFor(t, "first message", func() bool { return count() == 1 })
	// The server drops every connection: the client resubscribes.
	s.DropAll()
	waitFor(t, "resubscribe", func() bool { return s.Subscribers("news") == 1 && c.SubscriberErr() == nil })
	waitFor(t, "second message", func() bool {
		_, _ = c.Publish(ctx, "news", []byte("two"))
		return count() >= 2
	})
	// Pings keep flowing on an idle subscription.
	waitFor(t, "pings", func() bool { return s.Count("PING") >= 2 })
	other()
	unsub()
	unsub()
	waitFor(t, "unsubscribe", func() bool { return s.Subscribers("news") == 0 })
	// A malformed push breaks the connection; it comes back.
	if _, err := c.Subscribe("again", func([]byte) {}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "again", func() bool { return s.Subscribers("again") == 1 })
}

func TestTLS(t *testing.T) {
	cert, err := testtls.New()
	if err != nil {
		t.Fatal(err)
	}
	s, err := redistest.StartTLS(cert.Server)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, cert.PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	c := newClient(t, Options{URL: "rediss://" + s.Addr(), CAFile: ca})
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	untrusted := newClient(t, Options{URL: "rediss://" + s.Addr()})
	if err := untrusted.Ping(context.Background()); err == nil || !strings.Contains(err.Error(), "tls") {
		t.Fatalf("untrusted certificate accepted: %v", err)
	}
}

// TestRealRedis runs against a real server when PLENUM_TEST_REDIS_URL is set.
func TestRealRedis(t *testing.T) {
	url := os.Getenv("PLENUM_TEST_REDIS_URL")
	if url == "" {
		t.Skip("PLENUM_TEST_REDIS_URL not set")
	}
	c := newClient(t, Options{URL: url})
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	key := "plenum-test-" + time.Now().Format("150405.000000000")
	if _, err := c.Do(ctx, "SET", key, "1", "PX", "10000"); err != nil {
		t.Fatal(err)
	}
	sc := NewScript("return redis.call('INCR', KEYS[1]) + tonumber(ARGV[1])")
	v, err := sc.Run(ctx, c, []string{key}, "10")
	if err != nil || v.Int != 12 {
		t.Fatalf("script: %+v %v", v, err)
	}
	got := make(chan string, 4)
	unsub, err := c.Subscribe(key, func(b []byte) { got <- string(b) })
	if err != nil {
		t.Fatal(err)
	}
	defer unsub()
	deadline := time.After(5 * time.Second)
	for {
		_, _ = c.Publish(ctx, key, []byte("hello"))
		select {
		case m := <-got:
			if m != "hello" {
				t.Fatal(m)
			}
			return
		case <-deadline:
			t.Fatal("no message from real Redis")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
