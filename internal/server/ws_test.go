package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
)

type configT = config.Config

func (e *env) wsURL(path string) string { return "ws" + strings.TrimPrefix(e.ts.URL, "http") + path }

// dialWS opens a socket; code is the HTTP status of a refused handshake.
func (e *env) dialWS(path string, hdr http.Header, hc *http.Client) (*websocket.Conn, int) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, res, err := websocket.Dial(ctx, e.wsURL(path), &websocket.DialOptions{HTTPHeader: hdr, HTTPClient: hc})
	if err != nil {
		if res == nil {
			e.t.Fatalf("dial %s: %v", path, err)
		}
		return nil, res.StatusCode
	}
	e.t.Cleanup(func() { _ = c.CloseNow() })
	return c, res.StatusCode
}

func readFrame(t *testing.T, c *websocket.Conn, want string) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		typ, b, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if typ != websocket.MessageText {
			t.Fatalf("binary frame")
		}
		var f map[string]any
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatalf("frame %q: %v", b, err)
		}
		if f["type"] == want {
			return f
		}
	}
}

func TestWS_ParticipantFrames(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	pt := e.join(p.Code)
	c, code := e.dialWS("/api/v1/live/"+p.Code+"/ws?t="+pt.token, nil, nil)
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("handshake: %d", code)
	}
	f := readFrame(t, c, "state")
	if f["code"] != p.Code || f["slide_index"].(float64) != 0 {
		t.Fatalf("first frame: %v", f)
	}
	if _, ok := f["settings"].(map[string]any)["projector_mode"]; ok {
		t.Fatal("presenter settings in participant frame")
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	for i := 0; ; i++ {
		f = readFrame(t, c, "state")
		if f["slide_index"].(float64) == 1 {
			break
		}
		if i > 20 {
			t.Fatal("no update frame")
		}
	}
	if e.lm.Stats().Subscribers != 1 {
		t.Fatalf("subscribers: %d", e.lm.Stats().Subscribers)
	}
	_ = c.Close(websocket.StatusNormalClosure, "")
	waitFor(t, func() bool { return e.lm.Stats().Subscribers == 0 && e.srv.streams.Load() == 0 })
}

func TestWS_PresenterAndAuth(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	path := "/api/v1/presentations/" + p.ID + "/live/ws"
	c, _ := e.dialWS(path, nil, e.admin.hc)
	if f := readFrame(t, c, "presenter"); f["id"] != p.ID {
		t.Fatalf("presenter frame: %v", f)
	}
	if _, code := e.dialWS(path, nil, nil); code != 401 {
		t.Fatalf("no cookie: %d", code)
	}
	other := e.user("other@example.com", "presenter")
	if _, code := e.dialWS(path, nil, other.hc); code != 404 {
		t.Fatalf("other presenter: %d", code)
	}
	// Participants: missing, forged and foreign tokens.
	pt := e.join(p.Code)
	for _, q := range []string{"", "?t=", "?t=forged.token", "?t=" + pt.token + "x"} {
		if _, code := e.dialWS("/api/v1/live/"+p.Code+"/ws"+q, nil, nil); code != 401 {
			t.Errorf("%q: %d", q, code)
		}
	}
	if _, code := e.dialWS("/api/v1/live/000000/ws?t="+pt.token, nil, nil); code != 404 {
		t.Fatalf("unknown code: %d", code)
	}
	// A plain GET without upgrade headers is refused by the library.
	if r := pt.do("GET", "/api/v1/live/"+p.Code+"/ws", nil); r.code != 426 && r.code != 400 {
		t.Fatalf("plain GET: %d", r.code)
	}
}

func TestWS_OriginCheck(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.PublicURL = "https://plenum.example.org" })
	p := e.admin.createPres(quizDeck())
	path := "/api/v1/presentations/" + p.ID + "/live/ws"
	for _, o := range []string{"https://evil.example", "null", "https://plenum.example.org.evil.example", "http://[::1"} {
		if _, code := e.dialWS(path, http.Header{"Origin": {o}}, e.admin.hc); code != 403 {
			t.Errorf("origin %q: %d", o, code)
		}
	}
	var mb strings.Builder
	_ = e.srv.metrics.Write(&mb)
	if !strings.Contains(mb.String(), `plenum_ws_rejected_total{reason="origin"}`) {
		t.Error("rejection not counted")
	}
	pt := e.join(p.Code)
	if _, code := e.dialWS("/api/v1/live/"+p.Code+"/ws?t="+pt.token, http.Header{"Origin": {"https://evil.example"}}, nil); code != 403 {
		t.Fatalf("participant cross-origin: %d", code)
	}
	// Same host and the configured public URL are allowed.
	if _, code := e.dialWS(path, http.Header{"Origin": {e.ts.URL}}, e.admin.hc); code != 101 {
		t.Fatalf("same origin: %d", code)
	}
	if _, code := e.dialWS(path, http.Header{"Origin": {"https://plenum.example.org"}}, e.admin.hc); code != 101 {
		t.Fatalf("public url: %d", code)
	}
}

func TestWS_Disabled(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.WebSocket.Enabled = false })
	p := e.admin.createPres(quizDeck())
	pt := e.join(p.Code)
	if _, code := e.dialWS("/api/v1/live/"+p.Code+"/ws?t="+pt.token, nil, nil); code != 404 {
		t.Fatalf("disabled: %d", code)
	}
	// SSE keeps working.
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil); r.code != 200 {
		t.Fatal(r.code)
	}
}

func TestWS_PerIPAndStreamLimits(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.WebSocket.MaxPerIP = 2 })
	p := e.admin.createPres(quizDeck())
	pt := e.join(p.Code)
	path := "/api/v1/live/" + p.Code + "/ws?t=" + pt.token
	c1, _ := e.dialWS(path, nil, nil)
	_, _ = e.dialWS(path, nil, nil)
	if _, code := e.dialWS(path, nil, nil); code != 429 {
		t.Fatalf("third socket: %d", code)
	}
	_ = c1.Close(websocket.StatusNormalClosure, "")
	waitFor(t, func() bool { return e.srv.wsConns.count("127.0.0.1") == 1 })
	if _, code := e.dialWS(path, nil, nil); code != 101 {
		t.Fatalf("after release: %d", code)
	}

	e2 := newEnv(t, func(c *configT) { c.Server.MaxStreams = 1 })
	p2 := e2.admin.createPres(quizDeck())
	pt2 := e2.join(p2.Code)
	_, _ = e2.dialWS("/api/v1/live/"+p2.Code+"/ws?t="+pt2.token, nil, nil)
	if _, code := e2.dialWS("/api/v1/live/"+p2.Code+"/ws?t="+pt2.token, nil, nil); code != 503 {
		t.Fatalf("stream cap: %d", code)
	}
	if e2.srv.wsConns.count("127.0.0.1") != 1 {
		t.Fatal("refused socket kept its per-IP slot")
	}
}

func TestWS_ReadOnlyAndSizeLimit(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	pt := e.join(p.Code)
	path := "/api/v1/live/" + p.Code + "/ws?t=" + pt.token
	for _, msg := range [][]byte{[]byte(`{"slide_id":"mc"}`), make([]byte, 4096)} {
		c, _ := e.dialWS(path, nil, nil)
		readFrame(t, c, "state")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = c.Write(ctx, websocket.MessageText, msg)
		var err error
		for err == nil {
			_, _, err = c.Read(ctx)
		}
		cancel()
		if s := websocket.CloseStatus(err); s != websocket.StatusPolicyViolation && s != websocket.StatusMessageTooBig {
			t.Errorf("%d-byte message: close %v (%v)", len(msg), s, err)
		}
	}
	waitFor(t, func() bool { return e.lm.Stats().Subscribers == 0 })
}

func TestWS_KeepaliveDropsDeadPeers(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Server.WebSocket.PingInterval = 50 * time.Millisecond })
	p := e.admin.createPres(quizDeck())
	pt := e.join(p.Code)
	path := "/api/v1/live/" + p.Code + "/ws?t=" + pt.token
	// A reading client answers pings and stays connected.
	alive, _ := e.dialWS(path, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			if _, _, err := alive.Read(ctx); err != nil {
				return
			}
		}
	}()
	// A client that never reads never answers pings and is dropped.
	_, _ = e.dialWS(path, nil, nil)
	waitFor(t, func() bool { return e.lm.Stats().Subscribers == 1 })
	time.Sleep(300 * time.Millisecond)
	if e.lm.Stats().Subscribers != 1 {
		t.Fatal("live client dropped")
	}
	cancel()
	wg.Wait()
}

func TestWS_ByeWhenSessionEnds(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	pt := e.join(p.Code)
	c, _ := e.dialWS("/api/v1/live/"+p.Code+"/ws?t="+pt.token, nil, nil)
	readFrame(t, c, "state")
	if r := e.admin.do("DELETE", "/api/v1/presentations/"+p.ID, nil); r.code != 204 {
		t.Fatal(r.code)
	}
	readFrame(t, c, "bye")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err := c.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Fatalf("close: %v", err)
	}
}

func TestConnCounter(t *testing.T) {
	var c connCounter
	if !c.acquire("a", 2) || !c.acquire("a", 2) || c.acquire("a", 2) {
		t.Fatal("limit")
	}
	if !c.acquire("b", 2) {
		t.Fatal("keys are independent")
	}
	c.release("a")
	c.release("a")
	c.release("a") // extra release is harmless
	if c.count("a") != 0 || len(c.n) != 1 {
		t.Fatalf("release: %v", c.n)
	}
	var wg sync.WaitGroup
	ok := make(chan bool, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); ok <- c.acquire("x", 10) }()
	}
	wg.Wait()
	close(ok)
	n := 0
	for v := range ok {
		if v {
			n++
		}
	}
	if n != 10 {
		t.Fatalf("concurrent acquire granted %d", n)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(errors.New("condition not met in time"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}
