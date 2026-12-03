// Package natstest is a tiny in-process NATS server for tests: INFO,
// CONNECT with user/password or token, PING/PONG, SUB/UNSUB, PUB and MSG
// on exact subjects, max_payload, optional TLS, and fault injection.
package natstest

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
)

// Options configure the fake server.
type Options struct {
	User, Pass string // require user/password
	Token      string // require a token
	MaxPayload int    // default 1 MiB
	// TLS, when set, makes the server require TLS (tls_required in INFO).
	TLS *tls.Config
}

// Server is a fake NATS server on 127.0.0.1.
type Server struct {
	o  Options
	ln net.Listener

	mu    sync.Mutex
	conns map[net.Conn]*client
	pubs  int
}

type client struct {
	nc   net.Conn
	w    *bufio.Writer
	wmu  sync.Mutex
	subs map[string]string // sid -> subject
}

// Start listens on a random port.
func Start(o Options) (*Server, error) {
	if o.MaxPayload == 0 {
		o.MaxPayload = 1 << 20
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{o: o, ln: ln, conns: map[net.Conn]*client{}}
	go s.accept()
	return s, nil
}

// URL returns nats://host:port.
func (s *Server) URL() string { return "nats://" + s.ln.Addr().String() }

// Addr returns host:port.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Close stops the server.
func (s *Server) Close() {
	s.ln.Close()
	s.DropAll()
}

// DropAll closes every client connection.
func (s *Server) DropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for nc := range s.conns {
		nc.Close()
	}
}

// InjectRaw sends raw bytes to every connected client.
func (s *Server) InjectRaw(raw string) {
	s.mu.Lock()
	cs := make([]*client, 0, len(s.conns))
	for _, c := range s.conns {
		cs = append(cs, c)
	}
	s.mu.Unlock()
	for _, c := range cs {
		c.write(raw)
	}
}

// Subscribers counts subscriptions to subject.
func (s *Server) Subscribers(subject string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.conns {
		for _, sub := range c.subs {
			if sub == subject {
				n++
			}
		}
	}
	return n
}

// Publishes counts received PUBs.
func (s *Server) Publishes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pubs
}

func (c *client) write(b string) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, _ = c.w.WriteString(b)
	_ = c.w.Flush()
}

func (s *Server) accept() {
	for {
		nc, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.serve(nc)
	}
}

func (s *Server) serve(nc net.Conn) {
	defer nc.Close()
	info, _ := json.Marshal(map[string]any{"server_id": "fake", "max_payload": s.o.MaxPayload,
		"auth_required": s.o.User != "" || s.o.Token != "", "tls_required": s.o.TLS != nil, "proto": 1})
	if _, err := nc.Write([]byte("INFO " + string(info) + "\r\n")); err != nil {
		return
	}
	if s.o.TLS != nil {
		tc := tls.Server(nc, s.o.TLS)
		if err := tc.Handshake(); err != nil {
			return
		}
		nc = tc
	}
	c := &client{nc: nc, w: bufio.NewWriter(nc), subs: map[string]string{}}
	s.mu.Lock()
	s.conns[nc] = c
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.conns, nc)
		s.mu.Unlock()
	}()
	r := bufio.NewReader(nc)
	connected := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		op, rest, _ := strings.Cut(line, " ")
		switch strings.ToUpper(op) {
		case "CONNECT":
			var in struct {
				User, Pass string
				Token      string `json:"auth_token"`
			}
			_ = json.Unmarshal([]byte(rest), &in)
			if (s.o.User != "" && (in.User != s.o.User || in.Pass != s.o.Pass)) || (s.o.Token != "" && in.Token != s.o.Token) {
				c.write("-ERR 'Authorization Violation'\r\n")
				return
			}
			connected = true
		case "PING":
			c.write("PONG\r\n")
		case "PONG":
		case "SUB":
			f := strings.Fields(rest)
			if !connected || len(f) < 2 {
				c.write("-ERR 'Unknown Protocol Operation'\r\n")
				return
			}
			s.mu.Lock()
			c.subs[f[len(f)-1]] = f[0]
			s.mu.Unlock()
		case "UNSUB":
			s.mu.Lock()
			delete(c.subs, strings.TrimSpace(rest))
			s.mu.Unlock()
		case "PUB":
			f := strings.Fields(rest)
			if len(f) < 2 {
				return
			}
			n, err := strconv.Atoi(f[len(f)-1])
			if err != nil || n < 0 {
				return
			}
			if n > s.o.MaxPayload {
				c.write("-ERR 'Maximum Payload Violation'\r\n")
				return
			}
			buf := make([]byte, n+2)
			if _, err := io.ReadFull(r, buf); err != nil {
				return
			}
			s.deliver(f[0], buf[:n])
		default:
			c.write("-ERR 'Unknown Protocol Operation'\r\n")
			return
		}
	}
}

func (s *Server) deliver(subject string, payload []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pubs++
	for _, c := range s.conns {
		for sid, sub := range c.subs {
			if sub == subject {
				c.write("MSG " + subject + " " + sid + " " + strconv.Itoa(len(payload)) + "\r\n" + string(payload) + "\r\n")
			}
		}
	}
}
