// Package bus is the publish/subscribe transport between Plenum nodes in
// cluster mode: Redis or NATS in production, an in-memory hub in tests.
// Messages are fire-and-forget (at most once); the live engine tolerates
// loss because every frame is a complete snapshot and every interest
// message is repeated on each heartbeat.
//
// Bus access alone must not let anyone inject frames: every message is an
// envelope sealed with an HMAC key derived from the auth secret (see
// Codec), and receivers drop anything that does not verify.
package bus

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/nats"
	"github.com/rom/plenum/internal/redis"
)

// Bus is a subject-based publish/subscribe transport.
type Bus interface {
	// Publish sends data to every current subscriber of subject.
	Publish(ctx context.Context, subject string, data []byte) error
	// Subscribe calls fn for each message on subject until the returned
	// function is called. fn must not block for long.
	Subscribe(subject string, fn func([]byte)) (unsubscribe func(), err error)
	// Healthy is nil while the bus is connected.
	Healthy() error
	// Close releases the connection.
	Close() error
}

// Options select and configure a bus (config cluster.bus).
type Options struct {
	Kind     string // redis | nats
	URL      string
	Username string
	Password string
	CAFile   string
	// Name identifies the connection on the server (NATS).
	Name string
}

// Open connects a Redis or NATS bus. Connections are established in the
// background and re-established after failures.
func Open(o Options) (Bus, error) {
	switch o.Kind {
	case "redis":
		c, err := redis.New(redis.Options{URL: o.URL, Username: o.Username, Password: o.Password, CAFile: o.CAFile})
		if err != nil {
			return nil, err
		}
		return NewRedis(c), nil
	case "nats":
		c, err := nats.Connect(nats.Options{URL: o.URL, Username: o.Username, Password: o.Password, CAFile: o.CAFile, Name: o.Name})
		if err != nil {
			return nil, err
		}
		return NewNATS(c), nil
	}
	return nil, fmt.Errorf("bus: unknown kind %q", o.Kind)
}

// Redis adapts a Redis client.
type Redis struct {
	c *redis.Client
	// sub is a permanent subscription that keeps the pub/sub connection
	// (and its health) up even before the first real subscriber.
	keep func()
}

// NewRedis wraps c; Close closes it.
func NewRedis(c *redis.Client) *Redis {
	keep, _ := c.Subscribe("plenum.keepalive", func([]byte) {})
	return &Redis{c: c, keep: keep}
}

// Client returns the underlying client (shared rate limiting reuses it).
func (r *Redis) Client() *redis.Client { return r.c }

// Publish implements Bus.
func (r *Redis) Publish(ctx context.Context, subject string, data []byte) error {
	_, err := r.c.Publish(ctx, subject, data)
	return err
}

// Subscribe implements Bus.
func (r *Redis) Subscribe(subject string, fn func([]byte)) (func(), error) {
	return r.c.Subscribe(subject, fn)
}

// Healthy implements Bus.
func (r *Redis) Healthy() error { return r.c.SubscriberErr() }

// Close implements Bus.
func (r *Redis) Close() error {
	if r.keep != nil {
		r.keep()
	}
	return r.c.Close()
}

// NATS adapts a NATS connection.
type NATS struct{ c *nats.Conn }

// NewNATS wraps c; Close closes it.
func NewNATS(c *nats.Conn) *NATS { return &NATS{c: c} }

// Publish implements Bus.
func (n *NATS) Publish(_ context.Context, subject string, data []byte) error {
	return n.c.Publish(subject, data)
}

// Subscribe implements Bus.
func (n *NATS) Subscribe(subject string, fn func([]byte)) (func(), error) {
	return n.c.Subscribe(subject, fn)
}

// Healthy implements Bus.
func (n *NATS) Healthy() error { return n.c.Err() }

// Close implements Bus.
func (n *NATS) Close() error { return n.c.Close() }

// Hub is an in-memory broker shared by several in-process nodes (tests).
type Hub struct {
	mu      sync.Mutex
	subs    map[string]map[*memSub]struct{}
	down    error
	dropped atomic.Int64
}

type memSub struct {
	ch   chan []byte
	done chan struct{}
	once sync.Once
}

// NewHub creates an empty hub.
func NewHub() *Hub { return &Hub{subs: map[string]map[*memSub]struct{}{}} }

// SetDown makes every endpoint unhealthy and Publish fail with err (nil
// restores the hub).
func (h *Hub) SetDown(err error) {
	h.mu.Lock()
	h.down = err
	h.mu.Unlock()
}

// Dropped counts messages dropped because a subscriber's queue was full.
func (h *Hub) Dropped() int64 { return h.dropped.Load() }

// Bus returns a new endpoint of the hub.
func (h *Hub) Bus() Bus { return &memBus{h: h} }

type memBus struct {
	h      *Hub
	mu     sync.Mutex
	mine   map[*memSub]string
	closed bool
}

func (b *memBus) Publish(_ context.Context, subject string, data []byte) error {
	b.mu.Lock()
	closed := b.closed
	b.mu.Unlock()
	if closed {
		return errClosed
	}
	b.h.mu.Lock()
	defer b.h.mu.Unlock()
	if b.h.down != nil {
		return b.h.down
	}
	cp := append([]byte(nil), data...)
	for s := range b.h.subs[subject] {
		select {
		case s.ch <- cp:
		default:
			b.h.dropped.Add(1)
		}
	}
	return nil
}

var errClosed = errors.New("bus: closed")

func (b *memBus) Subscribe(subject string, fn func([]byte)) (func(), error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errClosed
	}
	s := &memSub{ch: make(chan []byte, 4096), done: make(chan struct{})}
	if b.mine == nil {
		b.mine = map[*memSub]string{}
	}
	b.mine[s] = subject
	b.mu.Unlock()
	b.h.mu.Lock()
	if b.h.subs[subject] == nil {
		b.h.subs[subject] = map[*memSub]struct{}{}
	}
	b.h.subs[subject][s] = struct{}{}
	b.h.mu.Unlock()
	go func() {
		for {
			select {
			case <-s.done:
				return
			case m := <-s.ch:
				fn(m)
			}
		}
	}()
	return func() { b.unsubscribe(s, subject) }, nil
}

func (b *memBus) unsubscribe(s *memSub, subject string) {
	s.once.Do(func() {
		b.h.mu.Lock()
		delete(b.h.subs[subject], s)
		if len(b.h.subs[subject]) == 0 {
			delete(b.h.subs, subject)
		}
		b.h.mu.Unlock()
		b.mu.Lock()
		delete(b.mine, s)
		b.mu.Unlock()
		close(s.done)
	})
}

func (b *memBus) Healthy() error {
	b.mu.Lock()
	closed := b.closed
	b.mu.Unlock()
	if closed {
		return errClosed
	}
	b.h.mu.Lock()
	defer b.h.mu.Unlock()
	return b.h.down
}

func (b *memBus) Close() error {
	b.mu.Lock()
	b.closed = true
	subs := make(map[*memSub]string, len(b.mine))
	for s, subj := range b.mine {
		subs[s] = subj
	}
	b.mu.Unlock()
	for s, subj := range subs {
		b.unsubscribe(s, subj)
	}
	return nil
}

// waitHealthy polls b until it is healthy or ctx ends (startup).
func waitHealthy(ctx context.Context, b Bus) error {
	for {
		err := b.Healthy()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// WaitHealthy waits up to d for b to connect and returns the last error.
func WaitHealthy(b Bus, d time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return waitHealthy(ctx, b)
}
