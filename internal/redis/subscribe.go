package redis

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"
)

// subscriber owns the dedicated pub/sub connection. It reconnects with
// backoff and re-subscribes every channel after a failure.
type subscriber struct {
	c *Client

	mu       sync.Mutex
	handlers map[string]map[int]func([]byte)
	nextID   int
	cn       *conn
	wmu      sync.Mutex // serialises writes on cn
	err      error      // last connection error (nil while connected)
	stop     chan struct{}
	done     chan struct{}
}

// Subscribe calls fn with the payload of every message on channel until the
// returned function is called. fn runs on the subscriber's reader goroutine
// and must not block. Messages published while the connection is down are
// lost (Redis pub/sub is at-most-once).
func (c *Client) Subscribe(channel string, fn func([]byte)) (func(), error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	if c.sub == nil {
		c.sub = &subscriber{c: c, handlers: map[string]map[int]func([]byte){}, stop: make(chan struct{}),
			done: make(chan struct{}), err: errors.New("redis: subscriber connecting")}
		go c.sub.run()
	}
	s := c.sub
	c.mu.Unlock()

	s.mu.Lock()
	s.nextID++
	id := s.nextID
	first := s.handlers[channel] == nil
	if first {
		s.handlers[channel] = map[int]func([]byte){}
	}
	s.handlers[channel][id] = fn
	s.mu.Unlock()
	if first {
		s.send("SUBSCRIBE", channel)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			hs := s.handlers[channel]
			delete(hs, id)
			last := len(hs) == 0
			if last {
				delete(s.handlers, channel)
			}
			s.mu.Unlock()
			if last {
				s.send("UNSUBSCRIBE", channel)
			}
		})
	}, nil
}

// SubscriberErr reports the state of the pub/sub connection: nil while it
// is connected, else the last error. It is nil when nothing was subscribed.
func (c *Client) SubscriberErr() error {
	c.mu.Lock()
	s := c.sub
	c.mu.Unlock()
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// send writes a command on the live connection, if any. When there is none
// the reconnect loop subscribes everything anyway.
func (s *subscriber) send(args ...string) {
	s.mu.Lock()
	cn := s.cn
	s.mu.Unlock()
	if cn == nil {
		return
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = cn.nc.SetWriteDeadline(time.Now().Add(s.c.o.Timeout))
	if err := writeCommand(cn.bw, args); err != nil {
		cn.nc.Close() // the reader notices and reconnects
	}
}

func (s *subscriber) close() {
	close(s.stop)
	s.mu.Lock()
	if s.cn != nil {
		s.cn.nc.Close()
	}
	s.mu.Unlock()
	<-s.done
}

func (s *subscriber) run() {
	defer close(s.done)
	backoff := 50 * time.Millisecond
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		start := time.Now()
		err := s.session()
		s.mu.Lock()
		s.cn = nil
		if err == nil {
			err = errors.New("redis: subscriber disconnected")
		}
		s.err = err
		s.mu.Unlock()
		if time.Since(start) > 5*time.Second {
			backoff = 50 * time.Millisecond
		}
		wait := backoff/2 + rand.N(backoff/2+1) // #nosec G404 -- jitter
		select {
		case <-s.stop:
			return
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

// session connects, subscribes every channel and reads until the
// connection fails.
func (s *subscriber) session() error {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-s.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	defer cancel()
	cn, err := s.c.dial(ctx)
	if err != nil {
		return err
	}
	defer cn.nc.Close()
	s.mu.Lock()
	channels := make([]string, 0, len(s.handlers))
	for ch := range s.handlers {
		channels = append(channels, ch)
	}
	s.cn = cn
	s.mu.Unlock()
	if len(channels) > 0 {
		s.send(append([]string{"SUBSCRIBE"}, channels...)...)
	}
	s.mu.Lock()
	s.err = nil
	s.mu.Unlock()
	ping := s.c.o.PingInterval
	pinger := time.NewTicker(ping)
	defer pinger.Stop()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-pinger.C:
				s.send("PING")
			}
		}
	}()
	for {
		// Anything (a message, a subscribe confirmation or a pong) must
		// arrive within two ping intervals.
		_ = cn.nc.SetReadDeadline(time.Now().Add(2*ping + s.c.o.Timeout))
		v, err := cn.rd.read(0)
		if err != nil {
			return err
		}
		if v.Kind == '-' {
			return Error(v.Str)
		}
		if v.Kind != '*' || len(v.Array) == 0 {
			continue
		}
		switch v.Array[0].Str {
		case "message":
			if len(v.Array) != 3 {
				return ErrProtocol
			}
			s.dispatch(v.Array[1].Str, []byte(v.Array[2].Str))
		}
	}
}

func (s *subscriber) dispatch(channel string, payload []byte) {
	s.mu.Lock()
	hs := s.handlers[channel]
	fns := make([]func([]byte), 0, len(hs))
	for _, fn := range hs {
		fns = append(fns, fn)
	}
	s.mu.Unlock()
	for _, fn := range fns {
		fn(payload)
	}
}
