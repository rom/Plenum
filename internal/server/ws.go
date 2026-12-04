package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
)

// WebSocket transport: the same snapshot frames as the SSE streams, for
// networks whose proxies buffer or cut Server-Sent Events. The socket is
// read-only: clients never send data messages (answers still go through the
// POST endpoints), so any data message closes the connection.
const (
	// wsReadLimit bounds a client message; only control frames are expected.
	wsReadLimit = 512
	// wsWriteTimeout bounds a single frame write to a slow client.
	wsWriteTimeout = 30 * time.Second
)

var wsBye = []byte(`{"type":"bye"}`)

// connCounter limits concurrent connections per client address. It counts
// per node on purpose, also with rate_limit.shared: it bounds the sockets
// (memory, file descriptors) one client holds on this node, and a shared
// counter could leak slots when a node dies with connections open.
type connCounter struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *connCounter) acquire(key string, max int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	if c.n[key] >= max {
		return false
	}
	c.n[key]++
	return true
}

func (c *connCounter) release(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n[key] <= 1 {
		delete(c.n, key)
		return
	}
	c.n[key]--
}

func (c *connCounter) count(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n[key]
}

// realtimeInfo tells clients which transports exist and which to try first.
func (s *Server) realtimeInfo() map[string]any {
	ws := s.cfg().Server.WebSocket
	prefer := "sse"
	if ws.Enabled && ws.Prefer {
		prefer = "websocket"
	}
	return map[string]any{"websocket": ws.Enabled, "prefer": prefer}
}

func (s *Server) handleParticipantWS(w http.ResponseWriter, r *http.Request, src live.FrameSource) {
	s.wsStream(w, r, src, live.AudienceParticipant)
}

func (s *Server) handlePresenterWS(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	src, err := s.live.Source(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.wsStream(w, r, src, live.AudiencePresenter)
}

// wsStream upgrades the request and sends frames from a subscriber until
// either side goes away. The checks mirror stream(): global stream cap,
// plus an origin check (cookies make cross-site sockets dangerous) and a
// per-address connection limit.
func (s *Server) wsStream(w http.ResponseWriter, r *http.Request, sess live.FrameSource, a live.Audience) {
	cfg := s.cfg().Server.WebSocket
	if !cfg.Enabled {
		writeErr(w, http.StatusNotFound, "not_found", "the WebSocket transport is disabled")
		return
	}
	if !s.sameOrigin(r) {
		s.metrics.Add("plenum_ws_rejected_total", "Refused WebSocket upgrades by reason.", 1, "reason", "origin")
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	ip := s.clientIP(r)
	if !s.wsConns.acquire(ip, cfg.MaxPerIP) {
		s.metrics.Add("plenum_ws_rejected_total", "Refused WebSocket upgrades by reason.", 1, "reason", "per_ip")
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many connections from your network")
		return
	}
	defer s.wsConns.release(ip)
	if s.streams.Add(1) > int64(s.cfg().Server.MaxStreams) {
		s.streams.Add(-1)
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "busy", "server busy, retrying")
		return
	}
	defer s.streams.Add(-1)
	// The server's read/write timeouts would otherwise cut the socket.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
	var patterns []string
	if s.publicURL != nil && s.publicURL.Host != "" {
		patterns = []string{s.publicURL.Host}
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: patterns})
	if err != nil {
		return // Accept has written the error response
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(wsReadLimit)
	// CloseRead reads (and answers) control frames; a data message from the
	// client is a protocol violation that closes the socket.
	ctx := c.CloseRead(r.Context())
	sub := sess.Subscribe(a)
	defer sess.Unsubscribe(sub)
	ping := time.NewTicker(cfg.PingInterval)
	defer ping.Stop()
	write := func(b []byte) error {
		wctx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, b)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, cfg.PingInterval)
			err := c.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		case frame, ok := <-sub.C:
			if !ok {
				if sub.Reason() != live.CloseEnded {
					// The session moves to another node: reconnect.
					_ = c.Close(websocket.StatusServiceRestart, "reconnect")
					return
				}
				_ = write(wsBye)
				_ = c.Close(websocket.StatusGoingAway, "session ended")
				return
			}
			if write(frame) != nil {
				return
			}
		}
	}
}
