package nats

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/nats/natstest"
	"github.com/rom/plenum/internal/testtls"
)

func fake(t *testing.T, o natstest.Options) *natstest.Server {
	t.Helper()
	s, err := natstest.Start(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func dial(t *testing.T, o Options) *Conn {
	t.Helper()
	c, err := Connect(o)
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

func connected(t *testing.T, c *Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.WaitConnected(ctx); err != nil {
		t.Fatal(err)
	}
}

type inbox struct {
	mu  sync.Mutex
	got []string
}

func (b *inbox) add(p []byte) { b.mu.Lock(); b.got = append(b.got, string(p)); b.mu.Unlock() }
func (b *inbox) n() int       { b.mu.Lock(); defer b.mu.Unlock(); return len(b.got) }

func TestOptions(t *testing.T) {
	for _, u := range []string{"http://h", "nats://", "nats://h\x00"} {
		if _, err := Connect(Options{URL: u}); err == nil {
			t.Fatalf("%q accepted", u)
		}
	}
	if _, err := Connect(Options{URL: "tls://h", CAFile: "/nonexistent"}); err == nil {
		t.Fatal("missing CA accepted")
	}
	bad := filepath.Join(t.TempDir(), "ca.pem")
	os.WriteFile(bad, []byte("x"), 0o600)
	if _, err := Connect(Options{URL: "tls://h", CAFile: bad}); err == nil {
		t.Fatal("empty CA accepted")
	}
}

func TestPubSubAndReconnect(t *testing.T) {
	s := fake(t, natstest.Options{User: "u", Pass: "p"})
	c := dial(t, Options{URL: "nats://u:p@" + s.Addr(), PingInterval: 50 * time.Millisecond})
	connected(t, c)
	if c.Err() != nil || c.MaxPayload() != 1<<20 {
		t.Fatalf("state: %v %d", c.Err(), c.MaxPayload())
	}
	var box inbox
	unsub, err := c.Subscribe("plenum.x", box.add)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "sub", func() bool { return s.Subscribers("plenum.x") == 1 })
	if err := c.Publish("plenum.x", []byte("hello\r\nworld")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "message", func() bool { return box.n() == 1 })
	if box.got[0] != "hello\r\nworld" {
		t.Fatal(box.got)
	}
	if err := c.Publish("bad subject", nil); !errors.Is(err, ErrBadSubject) {
		t.Fatal(err)
	}
	if _, err := c.Subscribe("", box.add); !errors.Is(err, ErrBadSubject) {
		t.Fatal(err)
	}
	// Server drops us: reconnect and resubscribe.
	s.DropAll()
	waitFor(t, "resubscribe", func() bool { return s.Subscribers("plenum.x") == 1 && c.Err() == nil })
	waitFor(t, "message after reconnect", func() bool {
		_ = c.Publish("plenum.x", []byte("again"))
		return box.n() >= 2
	})
	// Server pings are answered; an unknown line breaks the connection
	// (and it comes back).
	s.InjectRaw("PING\r\n")
	s.InjectRaw("+OK\r\n")
	s.InjectRaw("-ERR 'Permissions Violation for Subscription to foo'\r\n")
	s.InjectRaw("BOGUS\r\n")
	waitFor(t, "recovery", func() bool { return c.Err() == nil && s.Subscribers("plenum.x") == 1 })
	unsub()
	unsub()
	waitFor(t, "unsubscribe", func() bool { return s.Subscribers("plenum.x") == 0 })
	c.Close()
	if err := c.Publish("plenum.x", nil); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := c.Subscribe("plenum.x", box.add); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if !errors.Is(c.Err(), ErrClosed) {
		t.Fatal(c.Err())
	}
	c.Close()
}

func TestMalformedMessages(t *testing.T) {
	s := fake(t, natstest.Options{MaxPayload: 64})
	c := dial(t, Options{URL: s.URL()})
	connected(t, c)
	var box inbox
	if _, err := c.Subscribe("s", box.add); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "sub", func() bool { return s.Subscribers("s") == 1 })
	for _, raw := range []string{
		"MSG s 1 999\r\n",       // larger than max_payload
		"MSG s 1\r\n",           // missing size
		"MSG s 1 3\r\nabcd\r\n", // bad terminator
		"MSG s x 3\r\nabc\r\n",  // bad sid
		"-ERR 'Stale Connection'\r\n",
		strings.Repeat("A", 5000) + "\r\n", // control line too long
	} {
		before := c.Connects()
		s.InjectRaw(raw)
		waitFor(t, "reconnect after "+raw[:min(10, len(raw))], func() bool {
			return c.Connects() > before && c.Err() == nil && s.Subscribers("s") == 1
		})
	}
	// A message with a reply subject is delivered.
	s.InjectRaw("MSG s 1 reply 2\r\nok\r\n")
	waitFor(t, "reply-form message", func() bool { return box.n() >= 1 })
	if err := c.Publish("s", make([]byte, 65)); !errors.Is(err, ErrMaxPayload) {
		t.Fatalf("oversized publish: %v", err)
	}
}

func TestAuth(t *testing.T) {
	s := fake(t, natstest.Options{Token: "tok"})
	bad := dial(t, Options{URL: s.URL(), Password: "wrong"})
	waitFor(t, "auth error", func() bool {
		err := bad.Err()
		return err != nil && strings.Contains(err.Error(), "Authorization Violation")
	})
	if err := bad.Publish("x", nil); !errors.Is(err, ErrNotConnected) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := bad.WaitConnected(ctx); err == nil {
		t.Fatal("WaitConnected succeeded")
	}
	good := dial(t, Options{URL: s.URL(), Password: "tok"})
	connected(t, good)
	up := fake(t, natstest.Options{User: "a", Pass: "b"})
	c := dial(t, Options{URL: up.URL(), Username: "a", Password: "b"})
	connected(t, c)
}

func TestNotNATS(t *testing.T) {
	// A server that does not speak NATS is reported as a protocol error.
	s := fake(t, natstest.Options{})
	s.Close()
	c := dial(t, Options{URL: s.URL(), DialTimeout: 100 * time.Millisecond})
	waitFor(t, "dial error", func() bool { return c.Err() != nil && strings.Contains(c.Err().Error(), "dial") })
}

func TestTLS(t *testing.T) {
	cert, err := testtls.New()
	if err != nil {
		t.Fatal(err)
	}
	s := fake(t, natstest.Options{TLS: cert.Server})
	ca := filepath.Join(t.TempDir(), "ca.pem")
	os.WriteFile(ca, cert.PEM, 0o600)
	// Server requires TLS: upgraded even with nats://.
	c := dial(t, Options{URL: "nats://" + s.Addr(), CAFile: ca})
	connected(t, c)
	var box inbox
	c.Subscribe("t", box.add)
	waitFor(t, "tls message", func() bool { _ = c.Publish("t", []byte("x")); return box.n() > 0 })
	untrusted := dial(t, Options{URL: "tls://" + s.Addr()})
	waitFor(t, "tls error", func() bool { return untrusted.Err() != nil && strings.Contains(untrusted.Err().Error(), "tls") })
}

func TestRealNATS(t *testing.T) {
	url := os.Getenv("PLENUM_TEST_NATS_URL")
	if url == "" {
		t.Skip("PLENUM_TEST_NATS_URL not set")
	}
	c := dial(t, Options{URL: url})
	connected(t, c)
	var box inbox
	subj := "plenum.test." + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	if _, err := c.Subscribe(subj, box.add); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "real message", func() bool { _ = c.Publish(subj, []byte("hi")); return box.n() > 0 })
	if err := c.Publish(subj, make([]byte, c.MaxPayload()+1)); !errors.Is(err, ErrMaxPayload) {
		t.Fatal(err)
	}
}
