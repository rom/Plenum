// Command plenum-loadtest simulates thousands of phones joining a live
// session, holding an SSE stream open and voting the moment the presenter
// changes question — the load peak described in docs/REQUIREMENTS.md (TE-7).
//
//	plenum-loadtest -url http://127.0.0.1:8080 -code 123456 -clients 2000 -ramp 10s
//
// The presenter (a human, or -presenter-* flags) moves to an interactive
// slide; each client votes as soon as its stream shows a new question.
// Reports join latency, time-to-first-snapshot, vote latency percentiles and
// error counts.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type stats struct {
	mu        sync.Mutex
	join      []time.Duration
	firstSnap []time.Duration
	vote      []time.Duration
	reaction  []time.Duration // slide change seen → vote accepted
	errs      map[string]int
	joined    atomic.Int64
	streaming atomic.Int64
	votes     atomic.Int64
	snapshots atomic.Int64
}

func (s *stats) add(dst *[]time.Duration, d time.Duration) {
	s.mu.Lock()
	*dst = append(*dst, d)
	s.mu.Unlock()
}

func (s *stats) fail(kind string) {
	s.mu.Lock()
	s.errs[kind]++
	s.mu.Unlock()
}

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	c := append([]time.Duration(nil), d...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[min(len(c)-1, int(float64(len(c))*p))]
}

type snapshot struct {
	Status string `json:"status"`
	Slide  *struct {
		ID     string `json:"id"`
		Type   string `json:"type"`
		Config struct {
			Options    []struct{ ID string } `json:"options"`
			Statements []struct{ ID string } `json:"statements"`
			Items      []struct{ ID string } `json:"items"`
			Min        int                   `json:"min"`
			Max        int                   `json:"max"`
		} `json:"config"`
	} `json:"slide"`
	Locked bool `json:"locked"`
}

func payloadFor(s *snapshot, r *rand.Rand) (any, bool) {
	c := s.Slide.Config
	switch s.Slide.Type {
	case "multiple_choice", "quiz":
		if len(c.Options) == 0 {
			return nil, false
		}
		return map[string]any{"choices": []string{c.Options[r.IntN(len(c.Options))].ID}}, true
	case "word_cloud":
		words := []string{"energy", "focus", "fika", "growth", "teamwork", "clarity", "fun", "lagom"}
		return map[string]any{"words": []string{words[r.IntN(len(words))]}}, true
	case "open_ended":
		return map[string]any{"text": fmt.Sprintf("load test answer %d", r.IntN(1000))}, true
	case "scales":
		rt := map[string]int{}
		for _, st := range c.Statements {
			rt[st.ID] = c.Min + r.IntN(c.Max-c.Min+1)
		}
		return map[string]any{"ratings": rt}, len(rt) > 0
	case "ranking":
		ids := make([]string, len(c.Items))
		for i, it := range c.Items {
			ids[i] = it.ID
		}
		r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		return map[string]any{"order": ids}, len(ids) > 0
	}
	return nil, false
}

func client(ctx context.Context, hc *http.Client, base, code string, id int, st *stats) {
	r := rand.New(rand.NewPCG(uint64(id), 42))
	t0 := time.Now()
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/api/v1/join/"+code, strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", fmt.Sprintf("10.%d.%d.%d", id>>16&255, id>>8&255, id&255))
	res, err := hc.Do(req)
	if err != nil {
		st.fail("join:" + errKind(err))
		return
	}
	var j struct{ Token string }
	_ = json.NewDecoder(res.Body).Decode(&j)
	res.Body.Close()
	if res.StatusCode != 200 || j.Token == "" {
		st.fail(fmt.Sprintf("join:http%d", res.StatusCode))
		return
	}
	st.add(&st.join, time.Since(t0))
	st.joined.Add(1)

	voted := map[string]bool{}
	for ctx.Err() == nil {
		t1 := time.Now()
		sreq, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/v1/join/"+code+"/stream", nil)
		sres, err := hc.Do(sreq)
		if err != nil {
			if ctx.Err() == nil {
				st.fail("stream:" + errKind(err))
				time.Sleep(time.Second)
			}
			continue
		}
		if sres.StatusCode != 200 {
			st.fail(fmt.Sprintf("stream:http%d", sres.StatusCode))
			sres.Body.Close()
			time.Sleep(time.Second)
			continue
		}
		st.streaming.Add(1)
		first := true
		sc := bufio.NewScanner(sres.Body)
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			st.snapshots.Add(1)
			if first {
				st.add(&st.firstSnap, time.Since(t1))
				first = false
			}
			var s snapshot
			if json.Unmarshal([]byte(line[6:]), &s) != nil || s.Status == "ended" {
				continue
			}
			if s.Slide == nil || s.Locked || voted[s.Slide.ID] {
				continue
			}
			p, ok := payloadFor(&s, r)
			if !ok {
				continue
			}
			voted[s.Slide.ID] = true
			seen := time.Now()
			// Humans need a moment; spread votes over ~2 s like a real room.
			go func(slideID string, p any) {
				time.Sleep(time.Duration(r.IntN(2000)) * time.Millisecond)
				body, _ := json.Marshal(map[string]any{"slide_id": slideID, "payload": p})
				vreq, _ := http.NewRequestWithContext(ctx, "POST", base+"/api/v1/join/"+code+"/answer", bytes.NewReader(body))
				vreq.Header.Set("Content-Type", "application/json")
				vreq.Header.Set("Authorization", "Bearer "+j.Token)
				vreq.Header.Set("X-Forwarded-For", fmt.Sprintf("10.%d.%d.%d", id>>16&255, id>>8&255, id&255))
				tv := time.Now()
				vres, err := hc.Do(vreq)
				if err != nil {
					st.fail("vote:" + errKind(err))
					return
				}
				_, _ = io.Copy(io.Discard, vres.Body)
				vres.Body.Close()
				if vres.StatusCode != 200 {
					st.fail(fmt.Sprintf("vote:http%d", vres.StatusCode))
					return
				}
				st.add(&st.vote, time.Since(tv))
				st.add(&st.reaction, time.Since(seen))
				st.votes.Add(1)
			}(s.Slide.ID, p)
		}
		sres.Body.Close()
		st.streaming.Add(-1)
	}
}

func errKind(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case strings.Contains(err.Error(), "connection refused"):
		return "refused"
	case strings.Contains(err.Error(), "too many open files"):
		return "emfile"
	}
	return "net"
}

func main() {
	base := flag.String("url", "http://127.0.0.1:8080", "server base URL")
	code := flag.String("code", "", "join code of an active session (required)")
	clients := flag.Int("clients", 1000, "number of simulated participants")
	ramp := flag.Duration("ramp", 10*time.Second, "time over which clients join")
	dur := flag.Duration("duration", 60*time.Second, "total test duration")
	flag.Parse()
	if *code == "" {
		fmt.Fprintln(os.Stderr, "-code is required (start a session in the presenter view first)")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *dur)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	tr := &http.Transport{MaxIdleConns: *clients * 2, MaxIdleConnsPerHost: *clients * 2, MaxConnsPerHost: 0, IdleConnTimeout: 90 * time.Second}
	hc := &http.Client{Transport: tr, Timeout: 0}
	st := &stats{errs: map[string]int{}}
	var wg sync.WaitGroup
	start := time.Now()
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				fmt.Printf("[%5.1fs] joined=%d streaming=%d votes=%d snapshots=%d\n", time.Since(start).Seconds(),
					st.joined.Load(), st.streaming.Load(), st.votes.Load(), st.snapshots.Load())
			}
		}
	}()
	for i := 0; i < *clients; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			client(ctx, hc, strings.TrimRight(*base, "/"), *code, i, st)
		}(i)
		time.Sleep(*ramp / time.Duration(max(1, *clients)))
	}
	<-ctx.Done()
	wg.Wait()
	fmt.Printf("\n=== plenum-loadtest: %d clients, %s ===\n", *clients, time.Since(start).Round(time.Second))
	fmt.Printf("joined %d, votes accepted %d, snapshots received %d\n", st.joined.Load(), st.votes.Load(), st.snapshots.Load())
	for _, row := range []struct {
		name string
		d    []time.Duration
	}{{"join", st.join}, {"first snapshot", st.firstSnap}, {"vote request", st.vote}, {"question→vote ok", st.reaction}} {
		fmt.Printf("%-18s n=%-6d p50=%-8v p95=%-8v p99=%-8v max=%v\n", row.name, len(row.d),
			pct(row.d, .5).Round(time.Millisecond), pct(row.d, .95).Round(time.Millisecond), pct(row.d, .99).Round(time.Millisecond), pct(row.d, 1).Round(time.Millisecond))
	}
	if len(st.errs) > 0 {
		fmt.Println("errors:", st.errs)
	}
}
