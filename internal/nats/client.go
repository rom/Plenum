// Package nats is a minimal NATS core protocol client written against the
// standard library: INFO/CONNECT, user/password or token auth, TLS, PUB,
// SUB/UNSUB, MSG, PING/PONG and -ERR, with automatic reconnect and
// re-subscription. It has no JetStream, request/reply or header support.
package nats

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Options configure a connection.
type Options struct {
	// URL is nats://[user:password@]host[:port] or tls://... for TLS.
	URL string
	// Username and Password override the URL credentials. A password
	// without a username is sent as a token.
	Username, Password string
	// CAFile is a PEM bundle for TLS (default: system roots).
	CAFile string
	// RootCAs overrides CAFile (tests).
	RootCAs *x509.CertPool
	// Name is sent in CONNECT (default "plenum").
	Name string
	// DialTimeout bounds connect, TLS and the CONNECT handshake (5s).
	DialTimeout time.Duration
	// WriteTimeout bounds one write (5s).
	WriteTimeout time.Duration
	// PingInterval is the keepalive period (10s); a connection silent for
	// two periods is replaced.
	PingInterval time.Duration
	// MaxControlLine bounds protocol lines (default 4 KiB).
	MaxControlLine int
}

// Errors.
var (
	ErrClosed       = errors.New("nats: connection closed")
	ErrNotConnected = errors.New("nats: not connected")
	ErrMaxPayload   = errors.New("nats: message exceeds the server's max_payload")
	ErrProtocol     = errors.New("nats: protocol error")
	ErrBadSubject   = errors.New("nats: invalid subject")
)

type serverInfo struct {
	ServerID     string `json:"server_id"`
	MaxPayload   int64  `json:"max_payload"`
	TLSRequired  bool   `json:"tls_required"`
	AuthRequired bool   `json:"auth_required"`
}

// Conn is a NATS connection that heals itself. It is safe for concurrent
// use.
type Conn struct {
	o          Options
	addr, host string
	useTLS     bool
	user, pass string
	tlsc       *tls.Config

	mu         sync.Mutex
	nc         net.Conn
	bw         *bufio.Writer
	maxPayload int64
	err        error
	subs       map[int64]*sub
	nextSID    int64
	closed     bool
	stop       chan struct{}
	done       chan struct{}
	connected  chan struct{} // closed on the first successful connect
	sessions   int
}

// Connects returns how many times a connection was established.
func (c *Conn) Connects() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions
}

type sub struct {
	subject string
	fn      func([]byte)
}

// Connect validates the options and starts connecting in the background;
// it does not wait for the server. Use Err to see the connection state.
func Connect(o Options) (*Conn, error) {
	if o.DialTimeout <= 0 {
		o.DialTimeout = 5 * time.Second
	}
	if o.WriteTimeout <= 0 {
		o.WriteTimeout = 5 * time.Second
	}
	if o.PingInterval <= 0 {
		o.PingInterval = 10 * time.Second
	}
	if o.MaxControlLine <= 0 {
		o.MaxControlLine = 4096
	}
	if o.Name == "" {
		o.Name = "plenum"
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, fmt.Errorf("nats: bad url: %w", err)
	}
	c := &Conn{o: o, subs: map[int64]*sub{}, stop: make(chan struct{}), done: make(chan struct{}),
		connected: make(chan struct{}), err: errors.New("nats: connecting")}
	switch u.Scheme {
	case "nats":
	case "tls":
		c.useTLS = true
	default:
		return nil, errors.New("nats: url scheme must be nats:// or tls://")
	}
	if u.Hostname() == "" {
		return nil, errors.New("nats: url has no host")
	}
	c.host = u.Hostname()
	port := u.Port()
	if port == "" {
		port = "4222"
	}
	c.addr = net.JoinHostPort(c.host, port)
	if u.User != nil {
		c.user = u.User.Username()
		c.pass, _ = u.User.Password()
	}
	if o.Username != "" {
		c.user = o.Username
	}
	if o.Password != "" {
		c.pass = o.Password
	}
	roots := o.RootCAs
	if roots == nil && o.CAFile != "" {
		pem, err := os.ReadFile(o.CAFile) // #nosec G304 -- operator supplied path
		if err != nil {
			return nil, fmt.Errorf("nats: ca_file: %w", err)
		}
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("nats: ca_file: no certificates found")
		}
	}
	c.tlsc = &tls.Config{ServerName: c.host, RootCAs: roots, MinVersion: tls.VersionTLS12}
	go c.run()
	return c, nil
}

// Err is nil while connected, else the last connection error.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	return c.err
}

// WaitConnected blocks until the first connection succeeds or ctx ends.
func (c *Conn) WaitConnected(ctx context.Context) error {
	select {
	case <-c.connected:
		return nil
	case <-ctx.Done():
		if err := c.Err(); err != nil {
			return err
		}
		return ctx.Err()
	}
}

// MaxPayload is the server's limit (0 before the first connection).
func (c *Conn) MaxPayload() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.maxPayload
}

func validSubject(s string) bool {
	return s != "" && len(s) <= 512 && !strings.ContainsAny(s, " \t\r\n")
}

// Publish sends data to subject. It fails while disconnected (NATS core is
// at-most-once) and when data exceeds max_payload.
func (c *Conn) Publish(subject string, data []byte) error {
	if !validSubject(subject) {
		return ErrBadSubject
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	if c.nc == nil {
		return ErrNotConnected
	}
	if int64(len(data)) > c.maxPayload {
		return ErrMaxPayload
	}
	_ = c.nc.SetWriteDeadline(time.Now().Add(c.o.WriteTimeout))
	c.bw.WriteString("PUB " + subject + " " + strconv.Itoa(len(data)) + "\r\n")
	c.bw.Write(data)
	c.bw.WriteString("\r\n")
	if err := c.bw.Flush(); err != nil {
		c.nc.Close() // the reader reconnects
		return err
	}
	return nil
}

// Subscribe calls fn for every message on subject until the returned
// function is called. fn runs on the reader goroutine and must not block.
func (c *Conn) Subscribe(subject string, fn func([]byte)) (func(), error) {
	if !validSubject(subject) {
		return nil, ErrBadSubject
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.nextSID++
	sid := c.nextSID
	c.subs[sid] = &sub{subject: subject, fn: fn}
	c.writeLocked("SUB " + subject + " " + strconv.FormatInt(sid, 10) + "\r\n")
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			delete(c.subs, sid)
			c.writeLocked("UNSUB " + strconv.FormatInt(sid, 10) + "\r\n")
			c.mu.Unlock()
		})
	}, nil
}

// writeLocked writes a control line if connected. Caller holds c.mu.
func (c *Conn) writeLocked(line string) {
	if c.nc == nil || c.closed {
		return
	}
	_ = c.nc.SetWriteDeadline(time.Now().Add(c.o.WriteTimeout))
	c.bw.WriteString(line)
	if err := c.bw.Flush(); err != nil {
		c.nc.Close()
	}
}

// Close ends the connection and stops reconnecting.
func (c *Conn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	close(c.stop)
	if c.nc != nil {
		c.nc.Close()
	}
	c.mu.Unlock()
	<-c.done
	return nil
}

func (c *Conn) run() {
	defer close(c.done)
	backoff := 50 * time.Millisecond
	first := true
	for {
		start := time.Now()
		err := c.session(&first)
		c.mu.Lock()
		c.nc = nil
		if err == nil {
			err = errors.New("nats: disconnected")
		}
		c.err = err
		c.mu.Unlock()
		if time.Since(start) > 5*time.Second {
			backoff = 50 * time.Millisecond
		}
		wait := backoff/2 + rand.N(backoff/2+1) // #nosec G404 -- jitter
		select {
		case <-c.stop:
			return
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

// lineReader reads CRLF terminated control lines with a length bound.
type lineReader struct {
	r   *bufio.Reader
	max int
}

func (lr *lineReader) line() (string, error) {
	var out []byte
	for {
		chunk, err := lr.r.ReadSlice('\n')
		out = append(out, chunk...)
		if len(out) > lr.max+2 {
			return "", fmt.Errorf("%w: control line too long", ErrProtocol)
		}
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func (c *Conn) handshake(nc net.Conn) (net.Conn, *lineReader, serverInfo, error) {
	var info serverInfo
	lr := &lineReader{r: bufio.NewReaderSize(nc, 32<<10), max: max(c.o.MaxControlLine, 64<<10)}
	ln, err := lr.line()
	if err != nil {
		return nil, nil, info, err
	}
	js, ok := strings.CutPrefix(ln, "INFO ")
	if !ok || json.Unmarshal([]byte(js), &info) != nil {
		return nil, nil, info, fmt.Errorf("%w: expected INFO", ErrProtocol)
	}
	lr.max = c.o.MaxControlLine
	if info.MaxPayload <= 0 {
		info.MaxPayload = 1 << 20
	}
	if c.useTLS || info.TLSRequired {
		tc := tls.Client(nc, c.tlsc)
		if err := tc.Handshake(); err != nil {
			return nil, nil, info, fmt.Errorf("nats: tls: %w", err)
		}
		nc = tc
		lr.r = bufio.NewReaderSize(nc, 32<<10)
	}
	connect := map[string]any{"verbose": false, "pedantic": false, "tls_required": c.useTLS || info.TLSRequired,
		"name": c.o.Name, "lang": "go", "version": "plenum", "protocol": 1, "echo": true}
	switch {
	case c.user != "":
		connect["user"], connect["pass"] = c.user, c.pass
	case c.pass != "":
		connect["auth_token"] = c.pass
	}
	b, _ := json.Marshal(connect)
	if _, err := nc.Write([]byte("CONNECT " + string(b) + "\r\nPING\r\n")); err != nil {
		return nil, nil, info, err
	}
	for {
		ln, err := lr.line()
		if err != nil {
			return nil, nil, info, err
		}
		switch {
		case ln == "PONG":
			return nc, lr, info, nil
		case ln == "+OK", ln == "PING":
		case strings.HasPrefix(ln, "-ERR"):
			return nil, nil, info, fmt.Errorf("nats: %s", strings.TrimSpace(strings.TrimPrefix(ln, "-ERR")))
		case strings.HasPrefix(ln, "INFO "):
		default:
			return nil, nil, info, fmt.Errorf("%w: unexpected %q during connect", ErrProtocol, truncate(ln))
		}
	}
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

func (c *Conn) session(first *bool) error {
	d := net.Dialer{Timeout: c.o.DialTimeout}
	raw, err := d.Dial("tcp", c.addr)
	if err != nil {
		return fmt.Errorf("nats: dial: %w", err)
	}
	_ = raw.SetDeadline(time.Now().Add(c.o.DialTimeout))
	nc, lr, info, err := c.handshake(raw)
	if err != nil {
		raw.Close()
		return err
	}
	defer nc.Close()
	_ = nc.SetDeadline(time.Time{})

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	c.nc, c.bw, c.maxPayload, c.err = nc, bufio.NewWriter(nc), info.MaxPayload, nil
	c.sessions++
	for sid, s := range c.subs {
		c.bw.WriteString("SUB " + s.subject + " " + strconv.FormatInt(sid, 10) + "\r\n")
	}
	_ = nc.SetWriteDeadline(time.Now().Add(c.o.WriteTimeout))
	ferr := c.bw.Flush()
	c.mu.Unlock()
	if ferr != nil {
		return ferr
	}
	if *first {
		*first = false
		close(c.connected)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		t := time.NewTicker(c.o.PingInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.mu.Lock()
				if c.nc == nc {
					c.writeLocked("PING\r\n")
				}
				c.mu.Unlock()
			}
		}
	}()
	for {
		_ = nc.SetReadDeadline(time.Now().Add(2*c.o.PingInterval + c.o.WriteTimeout))
		ln, err := lr.line()
		if err != nil {
			return err
		}
		switch {
		case strings.HasPrefix(ln, "MSG "):
			if err := c.readMsg(lr, ln, info.MaxPayload); err != nil {
				return err
			}
		case ln == "PING":
			c.mu.Lock()
			c.writeLocked("PONG\r\n")
			c.mu.Unlock()
		case ln == "PONG", ln == "+OK", strings.HasPrefix(ln, "INFO "):
		case strings.HasPrefix(ln, "-ERR"):
			msg := strings.Trim(strings.TrimSpace(strings.TrimPrefix(ln, "-ERR")), "'")
			if strings.Contains(strings.ToLower(msg), "permissions violation") {
				continue // the server keeps the connection open
			}
			return fmt.Errorf("nats: server error: %s", msg)
		default:
			return fmt.Errorf("%w: unexpected %q", ErrProtocol, truncate(ln))
		}
	}
}

// readMsg parses "MSG <subject> <sid> [reply] <#bytes>" and its payload.
func (c *Conn) readMsg(lr *lineReader, ln string, maxPayload int64) error {
	f := strings.Fields(ln)
	if len(f) != 4 && len(f) != 5 {
		return fmt.Errorf("%w: bad MSG line", ErrProtocol)
	}
	sid, err1 := strconv.ParseInt(f[2], 10, 64)
	n, err2 := strconv.ParseInt(f[len(f)-1], 10, 64)
	if err1 != nil || err2 != nil || n < 0 || n > maxPayload {
		return fmt.Errorf("%w: bad MSG size", ErrProtocol)
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(lr.r, buf); err != nil {
		return err
	}
	if buf[n] != '\r' || buf[n+1] != '\n' {
		return fmt.Errorf("%w: bad MSG terminator", ErrProtocol)
	}
	c.mu.Lock()
	s := c.subs[sid]
	c.mu.Unlock()
	if s != nil {
		s.fn(buf[:n])
	}
	return nil
}
