// Package redistest is a tiny in-process Redis server for tests. It speaks
// enough RESP2 for Plenum's client: AUTH, SELECT, PING, ECHO, GET, SET,
// INCR, DEL, PUBLISH, SUBSCRIBE, UNSUBSCRIBE, SCRIPT LOAD, EVALSHA and EVAL
// (scripts are not executed: a hook answers them; EVAL caches the script
// like Redis does), plus fault injection (drop connections, raw replies).
package redistest

import (
	"bufio"
	"crypto/sha1" // #nosec G505 -- script ids
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
)

// Server is a fake Redis server listening on 127.0.0.1.
type Server struct {
	ln net.Listener

	mu      sync.Mutex
	conns   map[net.Conn]*client
	data    map[string]string
	scripts map[string]string
	// Raw, when set, is written instead of the reply to the next command
	// (fault injection), then cleared.
	raw        string
	user, pass string
	eval       func(script string, keys, args []string) string
	// Commands counts commands by name.
	Commands map[string]int
}

type client struct {
	nc     net.Conn
	w      *bufio.Writer
	wmu    sync.Mutex
	authed bool
	subs   map[string]bool
}

// Start listens on a random local port.
func Start() (*Server, error) { return StartTLS(nil) }

// StartTLS listens with TLS when cfg is not nil (for rediss:// tests).
func StartTLS(cfg *tls.Config) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	if cfg != nil {
		ln = tls.NewListener(ln, cfg)
	}
	s := &Server{ln: ln, conns: map[net.Conn]*client{}, data: map[string]string{}, scripts: map[string]string{}, Commands: map[string]int{}}
	go s.accept()
	return s, nil
}

// SetAuth requires AUTH with these credentials for new connections
// (user "" means "default").
func (s *Server) SetAuth(user, pass string) {
	s.mu.Lock()
	s.user, s.pass = user, pass
	s.mu.Unlock()
}

// SetEval sets the answer to EVAL/EVALSHA (default: integer 1).
func (s *Server) SetEval(fn func(script string, keys, args []string) string) {
	s.mu.Lock()
	s.eval = fn
	s.mu.Unlock()
}

// FlushScripts forgets cached scripts (SCRIPT FLUSH, or a restart).
func (s *Server) FlushScripts() {
	s.mu.Lock()
	s.scripts = map[string]string{}
	s.mu.Unlock()
}

// Addr is host:port.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// URL is redis://host:port.
func (s *Server) URL() string { return "redis://" + s.Addr() }

// Close stops the server and drops every connection.
func (s *Server) Close() {
	s.ln.Close()
	s.DropAll()
}

// DropAll closes every client connection (simulates a restart).
func (s *Server) DropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for nc := range s.conns {
		nc.Close()
	}
}

// Subscribers returns the number of connections subscribed to channel.
func (s *Server) Subscribers(channel string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.conns {
		if c.subs[channel] {
			n++
		}
	}
	return n
}

// Count returns how often a command was received.
func (s *Server) Count(cmd string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Commands[cmd]
}

// InjectRaw makes the server answer the next command with raw bytes.
func (s *Server) InjectRaw(raw string) {
	s.mu.Lock()
	s.raw = raw
	s.mu.Unlock()
}

func (s *Server) accept() {
	for {
		nc, err := s.ln.Accept()
		if err != nil {
			return
		}
		c := &client{nc: nc, w: bufio.NewWriter(nc), subs: map[string]bool{}}
		s.mu.Lock()
		c.authed = s.pass == ""
		s.conns[nc] = c
		s.mu.Unlock()
		go s.serve(c)
	}
}

func (c *client) write(b string) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, _ = c.w.WriteString(b)
	_ = c.w.Flush()
}

func bulk(s string) string { return "$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n" }

func array(items ...string) string {
	return "*" + strconv.Itoa(len(items)) + "\r\n" + strings.Join(items, "")
}

func readCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return strings.Fields(line), nil // inline command
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil || n < 0 || n > 1<<20 {
		return nil, fmt.Errorf("bad array")
	}
	args := make([]string, n)
	for i := range args {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		l, err := strconv.Atoi(strings.TrimRight(hdr, "\r\n")[1:])
		if err != nil || l < 0 || l > 64<<20 {
			return nil, fmt.Errorf("bad bulk")
		}
		buf := make([]byte, l+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args[i] = string(buf[:l])
	}
	return args, nil
}

func (s *Server) serve(c *client) {
	defer func() {
		c.nc.Close()
		s.mu.Lock()
		delete(s.conns, c.nc)
		s.mu.Unlock()
	}()
	r := bufio.NewReader(c.nc)
	for {
		args, err := readCommand(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}
		cmd := strings.ToUpper(args[0])
		s.mu.Lock()
		s.Commands[cmd]++
		raw := s.raw
		s.raw = ""
		s.mu.Unlock()
		if raw != "" {
			c.write(raw)
			continue
		}
		c.write(s.exec(c, cmd, args[1:]))
	}
}

func (s *Server) exec(c *client, cmd string, args []string) string {
	if cmd == "AUTH" {
		s.mu.Lock()
		wantUser, wantPass := s.user, s.pass
		s.mu.Unlock()
		user, pass := "default", ""
		switch len(args) {
		case 1:
			pass = args[0]
		case 2:
			user, pass = args[0], args[1]
		default:
			return "-ERR wrong number of arguments for 'auth' command\r\n"
		}
		if wantUser == "" {
			wantUser = "default"
		}
		if pass != wantPass || user != wantUser {
			return "-WRONGPASS invalid username-password pair or user is disabled.\r\n"
		}
		c.authed = true
		return "+OK\r\n"
	}
	if !c.authed {
		return "-NOAUTH Authentication required.\r\n"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch cmd {
	case "PING":
		if len(c.subs) > 0 {
			return array(bulk("pong"), bulk(""))
		}
		return "+PONG\r\n"
	case "ECHO":
		return bulk(args[0])
	case "SELECT":
		if n, err := strconv.Atoi(args[0]); err != nil || n < 0 || n > 15 {
			return "-ERR DB index is out of range\r\n"
		}
		return "+OK\r\n"
	case "SET":
		s.data[args[0]] = args[1]
		return "+OK\r\n"
	case "GET":
		v, ok := s.data[args[0]]
		if !ok {
			return "$-1\r\n"
		}
		return bulk(v)
	case "DEL":
		n := 0
		for _, k := range args {
			if _, ok := s.data[k]; ok {
				delete(s.data, k)
				n++
			}
		}
		return ":" + strconv.Itoa(n) + "\r\n"
	case "INCR":
		n, _ := strconv.Atoi(s.data[args[0]])
		n++
		s.data[args[0]] = strconv.Itoa(n)
		return ":" + strconv.Itoa(n) + "\r\n"
	case "PUBLISH":
		n := 0
		msg := array(bulk("message"), bulk(args[0]), bulk(args[1]))
		for _, o := range s.conns {
			if o.subs[args[0]] {
				n++
				o.write(msg)
			}
		}
		return ":" + strconv.Itoa(n) + "\r\n"
	case "SUBSCRIBE":
		var out strings.Builder
		for _, ch := range args {
			c.subs[ch] = true
			out.WriteString(array(bulk("subscribe"), bulk(ch), ":"+strconv.Itoa(len(c.subs))+"\r\n"))
		}
		return out.String()
	case "UNSUBSCRIBE":
		var out strings.Builder
		for _, ch := range args {
			delete(c.subs, ch)
			out.WriteString(array(bulk("unsubscribe"), bulk(ch), ":"+strconv.Itoa(len(c.subs))+"\r\n"))
		}
		return out.String()
	case "SCRIPT":
		if len(args) == 2 && strings.EqualFold(args[0], "LOAD") {
			h := sha1.Sum([]byte(args[1])) // #nosec G401
			id := hex.EncodeToString(h[:])
			s.scripts[id] = args[1]
			return bulk(id)
		}
		return "-ERR unknown subcommand\r\n"
	case "EVALSHA", "EVAL":
		src := args[0]
		if cmd == "EVALSHA" {
			var ok bool
			if src, ok = s.scripts[args[0]]; !ok {
				return "-NOSCRIPT No matching script. Please use EVAL.\r\n"
			}
		} else {
			// Like Redis, EVAL caches the script for later EVALSHA calls.
			h := sha1.Sum([]byte(src)) // #nosec G401
			s.scripts[hex.EncodeToString(h[:])] = src
		}
		n, _ := strconv.Atoi(args[1])
		if n < 0 || n > len(args)-2 {
			return "-ERR bad number of keys\r\n"
		}
		if s.eval != nil {
			return s.eval(src, args[2:2+n], args[2+n:])
		}
		return ":1\r\n"
	}
	return "-ERR unknown command '" + cmd + "'\r\n"
}
