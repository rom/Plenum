package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPct_Boundaries(t *testing.T) {
	if pct(nil, .5) != 0 {
		t.Fatal("empty")
	}
	d := []time.Duration{5, 1, 3, 2, 4}
	if pct(d, 0) != 1 || pct(d, 1) != 5 || pct(d, .5) != 3 {
		t.Fatalf("got %v %v %v", pct(d, 0), pct(d, 1), pct(d, .5))
	}
	if d[0] != 5 {
		t.Fatal("pct must not reorder its input")
	}
}

func snap(typ string) *snapshot {
	s := &snapshot{}
	s.Slide = &struct {
		ID     string `json:"id"`
		Type   string `json:"type"`
		Config struct {
			Options    []struct{ ID string } `json:"options"`
			Statements []struct{ ID string } `json:"statements"`
			Items      []struct{ ID string } `json:"items"`
			Min        int                   `json:"min"`
			Max        int                   `json:"max"`
		} `json:"config"`
	}{ID: "s", Type: typ}
	return s
}

func TestPayloadFor_AllTypes(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	s := snap("multiple_choice")
	if _, ok := payloadFor(s, r); ok {
		t.Fatal("no options must not produce a payload")
	}
	s.Slide.Config.Options = []struct{ ID string }{{"a"}, {"b"}}
	s.Slide.Config.Statements = []struct{ ID string }{{"s1"}}
	s.Slide.Config.Items = []struct{ ID string }{{"i1"}, {"i2"}}
	s.Slide.Config.Min, s.Slide.Config.Max = 1, 5
	for _, typ := range []string{"multiple_choice", "quiz", "word_cloud", "open_ended", "scales", "ranking"} {
		s.Slide.Type = typ
		if p, ok := payloadFor(s, r); !ok || p == nil {
			t.Fatalf("%s: no payload", typ)
		}
	}
	s.Slide.Type = "content"
	if _, ok := payloadFor(s, r); ok {
		t.Fatal("content is not interactive")
	}
}

func TestErrKind(t *testing.T) {
	cases := map[error]string{
		context.DeadlineExceeded:               "timeout",
		errors.New("dial: connection refused"): "refused",
		errors.New("too many open files"):      "emfile",
		errors.New("boom"):                     "net",
	}
	for e, want := range cases {
		if got := errKind(e); got != want {
			t.Errorf("%v: got %s want %s", e, got, want)
		}
	}
}

// TestClient_FakeServer drives one simulated phone against a fake Plenum.
func TestClient_FakeServer(t *testing.T) {
	var votes atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/answer"):
			votes.Add(1)
			fmt.Fprint(w, `{"ok":true}`)
		case r.Method == "POST":
			fmt.Fprint(w, `{"token":"tok"}`)
		case strings.HasSuffix(r.URL.Path, "/stream"):
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: snapshot\ndata: {\"status\":\"active\",\"slide\":{\"id\":\"s1\",\"type\":\"multiple_choice\",\"config\":{\"options\":[{\"ID\":\"a\"}]}}}\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	st := &stats{errs: map[string]int{}}
	client(ctx, srv.Client(), srv.URL, "123456", 1, st)
	if st.joined.Load() != 1 || st.snapshots.Load() < 1 {
		t.Fatalf("joined=%d snapshots=%d errs=%v", st.joined.Load(), st.snapshots.Load(), st.errs)
	}
	if votes.Load() != 1 {
		t.Fatalf("expected exactly one vote, got %d", votes.Load())
	}
}

func TestClient_JoinRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	st := &stats{errs: map[string]int{}}
	client(context.Background(), srv.Client(), srv.URL, "1", 1, st)
	if st.errs["join:http404"] != 1 {
		t.Fatalf("errs=%v", st.errs)
	}
}
