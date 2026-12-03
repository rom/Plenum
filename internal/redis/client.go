// Package redis is a small Redis client (RESP2 over TCP or TLS) written
// against the standard library only. It covers what Plenum needs: generic
// commands (Do), scripts (EVALSHA with EVAL fallback), PUBLISH and a
// self-healing SUBSCRIBE connection. Replies are size-bounded and every
// network operation has a deadline.
package redis

import (
	"bufio"
	"context"
	"crypto/sha1" // #nosec G505 -- Redis script ids are SHA-1 by protocol
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Options configure a client.
type Options struct {
	// URL is redis://[user:password@]host[:port][/db] or rediss:// for TLS.
	URL string
	// Username and Password override the URL credentials when set.
	Username string
	Password string
	// CAFile is a PEM bundle for rediss:// (default: system roots).
	CAFile string
	// RootCAs overrides CAFile (tests).
	RootCAs *x509.CertPool
	// DialTimeout bounds connecting, TLS and AUTH (default 5s).
	DialTimeout time.Duration
	// Timeout bounds one command round trip (default 5s).
	Timeout time.Duration
	// PoolSize is the number of command connections (default 8).
	PoolSize int
	// MaxReplyBytes bounds a single bulk reply (default 32 MiB).
	MaxReplyBytes int
	// PingInterval is how often the subscriber connection is checked
	// (default 10s).
	PingInterval time.Duration
}

type target struct {
	addr, host string
	tls        bool
	user, pass string
	db         int
}

func parseURL(o Options) (target, error) {
	u, err := url.Parse(o.URL)
	if err != nil {
		return target{}, fmt.Errorf("redis: bad url: %w", err)
	}
	var t target
	switch u.Scheme {
	case "redis":
	case "rediss":
		t.tls = true
	default:
		return target{}, errors.New("redis: url scheme must be redis:// or rediss://")
	}
	if u.Hostname() == "" {
		return target{}, errors.New("redis: url has no host")
	}
	t.host = u.Hostname()
	port := u.Port()
	if port == "" {
		port = "6379"
	}
	t.addr = net.JoinHostPort(t.host, port)
	if u.User != nil {
		t.user = u.User.Username()
		t.pass, _ = u.User.Password()
	}
	if o.Username != "" {
		t.user = o.Username
	}
	if o.Password != "" {
		t.pass = o.Password
	}
	if p := strings.Trim(u.Path, "/"); p != "" {
		if t.db, err = strconv.Atoi(p); err != nil || t.db < 0 {
			return target{}, errors.New("redis: url path must be a database number")
		}
	}
	if db := u.Query().Get("db"); db != "" {
		if t.db, err = strconv.Atoi(db); err != nil || t.db < 0 {
			return target{}, errors.New("redis: db must be a number")
		}
	}
	return t, nil
}

// Client is safe for concurrent use.
type Client struct {
	o    Options
	t    target
	tlsc *tls.Config

	idle  chan *conn
	slots chan struct{}

	mu     sync.Mutex
	closed bool
	sub    *subscriber
}

type conn struct {
	nc net.Conn
	bw *bufio.Writer
	rd *reader
}

// New validates the options. It does not connect: connections are opened
// on first use and re-opened after failures.
func New(o Options) (*Client, error) {
	if o.DialTimeout <= 0 {
		o.DialTimeout = 5 * time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 5 * time.Second
	}
	if o.PoolSize <= 0 {
		o.PoolSize = 8
	}
	if o.MaxReplyBytes <= 0 {
		o.MaxReplyBytes = 32 << 20
	}
	if o.PingInterval <= 0 {
		o.PingInterval = 10 * time.Second
	}
	t, err := parseURL(o)
	if err != nil {
		return nil, err
	}
	c := &Client{o: o, t: t, idle: make(chan *conn, o.PoolSize), slots: make(chan struct{}, o.PoolSize)}
	if t.tls {
		roots := o.RootCAs
		if roots == nil && o.CAFile != "" {
			pem, err := os.ReadFile(o.CAFile) // #nosec G304 -- operator supplied path
			if err != nil {
				return nil, fmt.Errorf("redis: ca_file: %w", err)
			}
			roots = x509.NewCertPool()
			if !roots.AppendCertsFromPEM(pem) {
				return nil, errors.New("redis: ca_file: no certificates found")
			}
		}
		c.tlsc = &tls.Config{ServerName: t.host, RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	return c, nil
}

// ErrClosed is returned after Close.
var ErrClosed = errors.New("redis: client closed")

// dial opens and authenticates a connection.
func (c *Client) dial(ctx context.Context) (*conn, error) {
	ctx, cancel := context.WithTimeout(ctx, c.o.DialTimeout)
	defer cancel()
	d := net.Dialer{}
	nc, err := d.DialContext(ctx, "tcp", c.t.addr)
	if err != nil {
		return nil, fmt.Errorf("redis: dial: %w", err)
	}
	if c.tlsc != nil {
		tc := tls.Client(nc, c.tlsc)
		if err := tc.HandshakeContext(ctx); err != nil {
			nc.Close()
			return nil, fmt.Errorf("redis: tls: %w", err)
		}
		nc = tc
	}
	cn := &conn{nc: nc, bw: bufio.NewWriter(nc), rd: &reader{r: bufio.NewReaderSize(nc, 16<<10), maxBulk: c.o.MaxReplyBytes}}
	dl, _ := ctx.Deadline()
	if c.t.pass != "" {
		args := []string{"AUTH", c.t.pass}
		if c.t.user != "" {
			args = []string{"AUTH", c.t.user, c.t.pass}
		}
		if _, err := cn.roundTrip(dl, args); err != nil {
			nc.Close()
			return nil, fmt.Errorf("redis: auth: %w", err)
		}
	}
	if c.t.db != 0 {
		if _, err := cn.roundTrip(dl, []string{"SELECT", strconv.Itoa(c.t.db)}); err != nil {
			nc.Close()
			return nil, fmt.Errorf("redis: select: %w", err)
		}
	}
	return cn, nil
}

// roundTrip sends one command and reads one reply. A server error reply is
// returned as Error with the connection still usable.
func (cn *conn) roundTrip(deadline time.Time, args []string) (Value, error) {
	_ = cn.nc.SetDeadline(deadline)
	if err := writeCommand(cn.bw, args); err != nil {
		return Value{}, err
	}
	v, err := cn.rd.read(0)
	if err != nil {
		return Value{}, err
	}
	if v.Kind == '-' {
		return v, Error(v.Str)
	}
	return v, nil
}

func (c *Client) get(ctx context.Context) (*conn, error) {
	select {
	case cn := <-c.idle:
		return cn, nil
	default:
	}
	select {
	case cn := <-c.idle:
		return cn, nil
	case c.slots <- struct{}{}:
		cn, err := c.dial(ctx)
		if err != nil {
			<-c.slots
			return nil, err
		}
		return cn, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Client) put(cn *conn, broken bool) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if broken || closed {
		cn.nc.Close()
		<-c.slots
		return
	}
	select {
	case c.idle <- cn:
	default:
		cn.nc.Close()
		<-c.slots
	}
}

// Do runs one command and returns its reply. Server errors are returned as
// Error.
func (c *Client) Do(ctx context.Context, args ...string) (Value, error) {
	if len(args) == 0 {
		return Value{}, errors.New("redis: empty command")
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return Value{}, ErrClosed
	}
	cn, err := c.get(ctx)
	if err != nil {
		return Value{}, err
	}
	deadline := time.Now().Add(c.o.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	v, err := cn.roundTrip(deadline, args)
	var se Error
	c.put(cn, err != nil && !errors.As(err, &se))
	return v, err
}

// Ping checks connectivity.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Do(ctx, "PING")
	return err
}

// Publish sends msg to a channel and returns the number of receivers.
func (c *Client) Publish(ctx context.Context, channel string, msg []byte) (int64, error) {
	v, err := c.Do(ctx, "PUBLISH", channel, string(msg))
	return v.Int, err
}

// Script is a Lua script run with EVALSHA, falling back to EVAL when the
// server does not have it cached (NOSCRIPT).
type Script struct {
	src, sha string
}

// NewScript prepares a script.
func NewScript(src string) *Script {
	h := sha1.Sum([]byte(src)) // #nosec G401 -- protocol requirement
	return &Script{src: src, sha: hex.EncodeToString(h[:])}
}

// SHA returns the script id.
func (s *Script) SHA() string { return s.sha }

// Load caches the script on the server (SCRIPT LOAD).
func (s *Script) Load(ctx context.Context, c *Client) error {
	_, err := c.Do(ctx, "SCRIPT", "LOAD", s.src)
	return err
}

// Run executes the script with keys and args.
func (s *Script) Run(ctx context.Context, c *Client, keys []string, args ...string) (Value, error) {
	cmd := func(name, body string) []string {
		out := append([]string{name, body, strconv.Itoa(len(keys))}, keys...)
		return append(out, args...)
	}
	v, err := c.Do(ctx, cmd("EVALSHA", s.sha)...)
	var se Error
	if errors.As(err, &se) && strings.HasPrefix(string(se), "NOSCRIPT") {
		return c.Do(ctx, cmd("EVAL", s.src)...)
	}
	return v, err
}

// Close closes all connections, including the subscriber.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	sub := c.sub
	c.mu.Unlock()
	if sub != nil {
		sub.close()
	}
	for {
		select {
		case cn := <-c.idle:
			cn.nc.Close()
			<-c.slots
		default:
			return nil
		}
	}
}
