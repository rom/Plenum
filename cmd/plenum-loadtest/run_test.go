package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakePlenum is a tiny in-memory stand-in for the participant, presenter
// and metrics API, with paced snapshot broadcasts like the real server.
type fakePlenum struct {
	mu        sync.Mutex
	version   uint64
	sent      uint64
	slide     int
	slides    []string
	votes     map[string]map[string]bool // slide -> participant keys
	keys      map[string]bool            // idempotency keys seen
	subs      map[chan []byte]bool
	nextToken int
	dropVote  bool // answer one vote with 503 first (retry path)
}

func newFake() *fakePlenum {
	return &fakePlenum{version: 1, slides: []string{"s1", "s2", "s3"}, votes: map[string]map[string]bool{},
		keys: map[string]bool{}, subs: map[chan []byte]bool{}, dropVote: true}
}

func (f *fakePlenum) frame() []byte {
	b, _ := json.Marshal(map[string]any{"type": "state", "version": f.version, "active": true,
		"slide": map[string]any{"id": f.slides[f.slide], "type": "multiple_choice", "options": []map[string]string{{"id": "a"}, {"id": "b"}}}})
	return b
}

func (f *fakePlenum) tick(stop <-chan struct{}) {
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		f.mu.Lock()
		if f.version != f.sent {
			f.sent = f.version
			fr := f.frame()
			for c := range f.subs {
				select {
				case c <- fr:
				default:
				}
			}
		}
		f.mu.Unlock()
	}
}

func (f *fakePlenum) subscribe() (chan []byte, func()) {
	c := make(chan []byte, 4)
	f.mu.Lock()
	f.subs[c] = true
	c <- f.frame()
	f.mu.Unlock()
	return c, func() { f.mu.Lock(); delete(f.subs, c); f.mu.Unlock() }
}

func (f *fakePlenum) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/join", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.nextToken++
		tok := fmt.Sprintf("tok%d", f.nextToken)
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]string{"token": tok})
	})
	mux.HandleFunc("GET /api/v1/live/{code}/stream", func(w http.ResponseWriter, r *http.Request) {
		c, done := f.subscribe()
		defer done()
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for {
			select {
			case <-r.Context().Done():
				return
			case b := <-c:
				fmt.Fprintf(w, "event: state\ndata: %s\n\n", b)
				fl.Flush()
			}
		}
	})
	mux.HandleFunc("GET /api/v1/live/{code}/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ctx := ws.CloseRead(r.Context())
		c, done := f.subscribe()
		defer done()
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-c:
				if ws.Write(ctx, websocket.MessageText, b) != nil {
					return
				}
			}
		}
	})
	mux.HandleFunc("POST /api/v1/live/{code}/respond", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			SlideID string `json:"slide_id"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.dropVote {
			f.dropVote = false
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if in.SlideID != f.slides[f.slide] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if !f.keys[key] {
			f.keys[key] = true
			if f.votes[in.SlideID] == nil {
				f.votes[in.SlideID] = map[string]bool{}
			}
			f.votes[in.SlideID][r.Header.Get("X-Participant")] = true
			f.version++
		}
		json.NewEncoder(w).Encode(map[string]any{"slide_id": in.SlideID, "round": 0, "version": f.version})
	})
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) })
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"csrf":"c"}`)) })
	mux.HandleFunc("POST /api/v1/presentations/{id}/live", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Action string `json:"action"`
			Index  int    `json:"index"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		defer f.mu.Unlock()
		switch in.Action {
		case "next":
			if f.slide == len(f.slides)-1 {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"error":"last slide"}`))
				return
			}
			f.slide++
		case "goto":
			f.slide = in.Index
		}
		f.version++
		json.NewEncoder(w).Encode(map[string]any{"slide": map[string]string{"id": f.slides[f.slide]}})
	})
	mux.HandleFunc("GET /api/v1/presentations/{id}/results", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var list []map[string]any
		for _, id := range f.slides {
			list = append(list, map[string]any{"results": map[string]any{"slide_id": id, "round": 0, "respondents": len(f.votes[id])}})
		}
		json.NewEncoder(w).Encode(map[string]any{"slides": list})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		fmt.Fprintf(w, "plenum_streams_open %d\nplenum_live_responses_total %d\n", len(f.subs), len(f.keys))
	})
	return mux
}

func TestRun_EndToEndAgainstFakeNodes(t *testing.T) {
	f := newFake()
	stop := make(chan struct{})
	defer close(stop)
	go f.tick(stop)
	a := httptest.NewServer(f.handler())
	defer a.Close()
	b := httptest.NewServer(f.handler())
	defer b.Close()
	dir := t.TempDir()
	out := filepath.Join(dir, "s.json")
	getenv := func(k string) string { return map[string]string{"PLENUM_PASSWORD": "pw"}[k] }
	c, err := parseFlags([]string{"-urls", a.URL + "," + b.URL, "-code", "123456", "-participants", "12", "-transport", "mixed",
		"-vote-node", "next", "-join-node", "random", "-ramp", "100ms", "-duration", "2900ms", "-advance", "400ms", "-vote-delay", "50ms",
		"-admin-email", "a@b", "-presentation", "p", "-settle", "100ms", "-max-error-rate", "0.5", "-scrape-every", "200ms", "-json", out, "-json-stdout",
		"-start-at", fmt.Sprint(time.Now().Unix() - 1)}, getenv, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	if code := run(c); code != 0 {
		t.Fatalf("exit %d", code)
	}
	got, err := readSummaries([]string{out})
	if err != nil {
		t.Fatal(err)
	}
	s := got[0]
	if s.Counters.Joined != 12 || s.Counters.VotesAccepted == 0 || s.Latency.VoteRTT.n() == 0 || s.Latency.Propagation.n() == 0 {
		t.Fatalf("%+v", s.Counters)
	}
	if !s.Tally.Checked || s.Tally.Lost != 0 || s.Tally.Extra != 0 {
		t.Fatalf("tally %+v accepted %v", s.Tally, s.Accepted)
	}
	if s.Errors["vote_503"] != 1 || len(s.Nodes) != 2 || s.Nodes[0].Server == nil || s.Nodes[0].Server.Peak["plenum_streams_open"] < 1 {
		t.Fatalf("%+v %+v", s.Errors, s.Nodes[0].Server)
	}
	if s.Pass == nil || !*s.Pass {
		t.Fatalf("%+v", s.Criteria)
	}
}

func TestRun_ShardWithoutPresenterAndBadNodes(t *testing.T) {
	// A non-driving shard against a node that refuses joins: no tally,
	// errors recorded, criteria left to the merge.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	dir := t.TempDir()
	c, err := parseFlags([]string{"-urls", srv.URL, "-code", "1", "-participants", "4", "-shard", "1/2", "-ramp", "10ms",
		"-duration", "200ms", "-json", filepath.Join(dir, "s.json")}, func(string) string { return "" }, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	if code := run(c); code != 0 {
		t.Fatalf("exit %d", code)
	}
	got, _ := readSummaries([]string{filepath.Join(dir, "s.json")})
	if got[0].Errors["join_404"] != 2 || got[0].Tally.Checked || got[0].Pass != nil {
		t.Fatalf("%+v", got[0])
	}
	// Presenter login failures stop the run early.
	c, _ = parseFlags([]string{"-urls", srv.URL, "-code", "1", "-admin-email", "a@b", "-presentation", "p", "-duration", "1s"},
		func(string) string { return "" }, os.Stderr)
	if code := run(c); code != 1 {
		t.Fatalf("exit %d", code)
	}
	c, _ = parseFlags([]string{"-urls", "dns+http://does-not-resolve.invalid:1", "-code", "1"}, func(string) string { return "" }, os.Stderr)
	if code := run(c); code != 2 {
		t.Fatalf("exit %d", code)
	}
	var buf bytes.Buffer
	if _, err := parseFlags([]string{"-h"}, func(string) string { return "" }, &buf); err == nil || !strings.Contains(buf.String(), "-vote-node") {
		t.Fatal(err, buf.String())
	}
}
