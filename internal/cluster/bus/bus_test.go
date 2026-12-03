package bus

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/nats"
	"github.com/rom/plenum/internal/nats/natstest"
	"github.com/rom/plenum/internal/redis"
	"github.com/rom/plenum/internal/redis/redistest"
)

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

type recorder struct {
	mu  sync.Mutex
	got [][]byte
}

func (r *recorder) add(b []byte) {
	r.mu.Lock()
	r.got = append(r.got, append([]byte(nil), b...))
	r.mu.Unlock()
}

func (r *recorder) n() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.got) }

// contract runs the same checks against any pair of endpoints of one bus.
func contract(t *testing.T, a, b Bus) {
	t.Helper()
	ctx := context.Background()
	if err := WaitHealthy(a, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := WaitHealthy(b, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	subj := "plenum.test." + strconv.FormatInt(time.Now().UnixNano(), 36)
	var ra, rb recorder
	ua, err := a.Subscribe(subj, ra.add)
	if err != nil {
		t.Fatal(err)
	}
	ub, err := b.Subscribe(subj, rb.add)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte{0, 1, 2, '\r', '\n', 255}
	waitFor(t, "both subscribers", func() bool {
		_ = a.Publish(ctx, subj, payload)
		return ra.n() > 0 && rb.n() > 0
	})
	rb.mu.Lock()
	first := rb.got[0]
	rb.mu.Unlock()
	if !bytes.Equal(first, payload) {
		t.Fatalf("payload mangled: %v", first)
	}
	ua()
	ua()
	time.Sleep(50 * time.Millisecond) // let in-flight messages land
	before := ra.n()
	n := rb.n()
	waitFor(t, "b after a unsubscribed", func() bool {
		_ = b.Publish(ctx, subj, []byte("x"))
		return rb.n() > n
	})
	time.Sleep(20 * time.Millisecond)
	if ra.n() != before {
		t.Fatalf("unsubscribed endpoint still receives: %d > %d", ra.n(), before)
	}
	ub()
}

func TestMemoryHub(t *testing.T) {
	h := NewHub()
	a, b := h.Bus(), h.Bus()
	contract(t, a, b)
	h.SetDown(errors.New("partition"))
	if a.Healthy() == nil || a.Publish(context.Background(), "s", nil) == nil {
		t.Fatal("down hub reported healthy")
	}
	h.SetDown(nil)
	// A full queue drops instead of blocking the publisher.
	block := make(chan struct{})
	unsub, _ := b.Subscribe("slow", func([]byte) { <-block })
	for i := 0; i < 5000; i++ {
		_ = a.Publish(context.Background(), "slow", []byte("m"))
	}
	if h.Dropped() == 0 {
		t.Fatal("expected drops")
	}
	close(block)
	unsub()
	a.Close()
	if a.Publish(context.Background(), "s", nil) == nil || a.Healthy() == nil {
		t.Fatal("closed endpoint usable")
	}
	if _, err := a.Subscribe("s", func([]byte) {}); err == nil {
		t.Fatal("subscribe on closed endpoint")
	}
	b.Close()
}

func TestRedisBus(t *testing.T) {
	s, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	open := func() Bus {
		b, err := Open(Options{Kind: "redis", URL: s.URL()})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	a, b := open(), open()
	contract(t, a, b)
	if a.(*Redis).Client() == nil {
		t.Fatal("no client")
	}
	// Reconnect after the server drops everyone.
	var r recorder
	b.Subscribe("after", r.add)
	s.DropAll()
	waitFor(t, "message after reconnect", func() bool {
		_ = a.Publish(context.Background(), "after", []byte("x"))
		return r.n() > 0
	})
	if _, err := Open(Options{Kind: "redis", URL: "nope://"}); err == nil {
		t.Fatal("bad url accepted")
	}
}

func TestNATSBus(t *testing.T) {
	s, err := natstest.Start(natstest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	open := func() Bus {
		b, err := Open(Options{Kind: "nats", URL: s.URL(), Name: "t"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
	contract(t, open(), open())
	if _, err := Open(Options{Kind: "nats", URL: "nope://"}); err == nil {
		t.Fatal("bad url accepted")
	}
	if _, err := Open(Options{Kind: "kafka"}); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestRealServers(t *testing.T) {
	if u := os.Getenv("PLENUM_TEST_REDIS_URL"); u != "" {
		t.Run("redis", func(t *testing.T) {
			ca, _ := redis.New(redis.Options{URL: u})
			cb, _ := redis.New(redis.Options{URL: u})
			a, b := NewRedis(ca), NewRedis(cb)
			defer a.Close()
			defer b.Close()
			contract(t, a, b)
		})
	}
	if u := os.Getenv("PLENUM_TEST_NATS_URL"); u != "" {
		t.Run("nats", func(t *testing.T) {
			ca, _ := nats.Connect(nats.Options{URL: u})
			cb, _ := nats.Connect(nats.Options{URL: u})
			a, b := NewNATS(ca), NewNATS(cb)
			defer a.Close()
			defer b.Close()
			contract(t, a, b)
		})
	}
}

func TestCodec(t *testing.T) {
	key := DeriveKey([]byte("0123456789abcdef0123456789abcdef"))
	a, b := NewCodec(key, "node-a"), NewCodec(key, "node-b")
	msg := a.Seal("plenum.f.p1", KindFrame, []byte("frame"))
	e, err := b.Open("plenum.f.p1", msg)
	if err != nil || e.Kind != KindFrame || e.Node != "node-a" || string(e.Payload) != "frame" {
		t.Fatalf("open: %+v %v", e, err)
	}
	if _, err := a.Open("plenum.f.p1", msg); !errors.Is(err, ErrSelf) {
		t.Fatalf("own message: %v", err)
	}
	// Another subject, a flipped bit, another key: all rejected.
	if _, err := b.Open("plenum.f.p2", msg); !errors.Is(err, ErrBadMAC) {
		t.Fatalf("other subject: %v", err)
	}
	bad := append([]byte(nil), msg...)
	bad[len(bad)-40] ^= 1
	if _, err := b.Open("plenum.f.p1", bad); !errors.Is(err, ErrBadMAC) {
		t.Fatalf("tampered: %v", err)
	}
	evil := NewCodec(DeriveKey([]byte("another secret, 32 bytes long!!!")), "node-a")
	if _, err := b.Open("plenum.f.p1", evil.Seal("plenum.f.p1", KindFrame, []byte("x"))); !errors.Is(err, ErrBadMAC) {
		t.Fatalf("foreign key: %v", err)
	}
	for _, m := range [][]byte{nil, []byte("PB1"), []byte("XXX" + string(make([]byte, 60))), append([]byte("PB1\x01"), make([]byte, 8+1+0)...)} {
		if _, err := b.Open("s", m); !errors.Is(err, ErrMalformed) {
			t.Fatalf("malformed %q: %v", m, err)
		}
	}
	long := append([]byte("PB1\x01"), make([]byte, 8)...)
	long = append(long, 200)
	long = append(long, make([]byte, 40)...)
	if _, err := b.Open("s", long); !errors.Is(err, ErrMalformed) {
		t.Fatalf("node length overflow: %v", err)
	}
	// Stale and future messages.
	a.SetClock(func() time.Time { return time.Now().Add(-2 * time.Minute) })
	if _, err := b.Open("s", a.Seal("s", KindAlive, nil)); !errors.Is(err, ErrStale) {
		t.Fatalf("stale: %v", err)
	}
	a.SetClock(func() time.Time { return time.Now().Add(2 * time.Minute) })
	if _, err := b.Open("s", a.Seal("s", KindAlive, nil)); !errors.Is(err, ErrStale) {
		t.Fatalf("future: %v", err)
	}
}
