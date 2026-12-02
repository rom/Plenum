// Command plenum-loadtest simulates many participants joining a running
// presentation, keeping a realtime stream open and voting on every new
// question, and reports latency percentiles. Optionally it also acts as the
// presenter and advances slides, measuring how fast a slide change reaches
// every phone.
//
//	plenum-loadtest -url http://localhost:8080 -code 123456 -participants 2000
//	plenum-loadtest -code 123456 -admin-email admin@localhost -presentation <id> -advance 8s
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
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type option struct {
	ID string `json:"id"`
}

type slide struct {
	ID         string   `json:"id"`
	Type       string   `json:"type"`
	Options    []option `json:"options"`
	MaxChoices int      `json:"max_choices"`
	ScaleMin   int      `json:"scale_min"`
	ScaleMax   int      `json:"scale_max"`
	MaxEntries int      `json:"max_entries"`
	Round      int      `json:"round"`
}

type frame struct {
	Type   string  `json:"type"`
	Active bool    `json:"active"`
	Locked bool    `json:"locked"`
	Slide  *slide  `json:"slide"`
	Slides []slide `json:"slides"`
}

type recorder struct {
	mu   sync.Mutex
	vals []time.Duration
}

func (r *recorder) add(d time.Duration) { r.mu.Lock(); r.vals = append(r.vals, d); r.mu.Unlock() }

func (r *recorder) summary() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.vals) == 0 {
		return "n=0"
	}
	v := append([]time.Duration(nil), r.vals...)
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	p := func(q float64) time.Duration {
		return v[min(len(v)-1, int(q*float64(len(v))))].Round(100 * time.Microsecond)
	}
	return fmt.Sprintf("n=%d p50=%v p95=%v p99=%v max=%v", len(v), p(0.50), p(0.95), p(0.99), v[len(v)-1].Round(100*time.Microsecond))
}

type stats struct {
	join, vote, propagate recorder
	frames, votesOK       atomic.Int64
	streams, joined       atomic.Int64
	mu                    sync.Mutex
	errs                  map[string]int
}

func (s *stats) err(kind string) {
	s.mu.Lock()
	s.errs[kind]++
	s.mu.Unlock()
}

type cfg struct {
	base         string
	code         string
	participants int
	ramp         time.Duration
	voteDelay    time.Duration
	duration     time.Duration
	adminEmail   string
	adminPass    string
	presID       string
	advance      time.Duration
}

var words = []string{"energy", "focus", "fun", "growth", "calm", "busy", "curious", "teamwork", "coffee", "sunny"}

// answer builds a random valid answer for a slide.
func answer(s *slide, r *rand.Rand) map[string]any {
	switch s.Type {
	case "multiple_choice", "quiz":
		if len(s.Options) == 0 {
			return nil
		}
		return map[string]any{"choices": []string{s.Options[r.IntN(len(s.Options))].ID}}
	case "ranking":
		ids := make([]string, len(s.Options))
		for i, o := range s.Options {
			ids[i] = o.ID
		}
		r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		return map[string]any{"order": ids}
	case "scale":
		sc := map[string]int{}
		for _, o := range s.Options {
			sc[o.ID] = s.ScaleMin + r.IntN(s.ScaleMax-s.ScaleMin+1)
		}
		return map[string]any{"scores": sc}
	case "word_cloud":
		return map[string]any{"words": []string{words[r.IntN(len(words))]}}
	case "open_text":
		return map[string]any{"text": "Load test answer " + strconv.Itoa(r.IntN(1000))}
	}
	return nil
}

func retryAfter(resp *http.Response) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return time.Second
}

type participant struct {
	c     *cfg
	st    *stats
	http  *http.Client
	sse   *http.Client
	token string
	rng   *rand.Rand
	seen  map[string]bool
	marks *marks
}

// marks records when the presenter advanced, keyed by the new slide id.
type marks struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (m *marks) get(id string) (time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.at[id]
	return t, ok
}

func (p *participant) join(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"code": p.c.code})
	for attempt := 0; attempt < 20; attempt++ {
		start := time.Now()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.c.base+"/api/v1/join", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := p.http.Do(req)
		if err != nil {
			p.st.err("join_net")
			if ctx.Err() != nil {
				return err
			}
			time.Sleep(time.Second)
			continue
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusOK:
			var j struct {
				Token string `json:"token"`
			}
			if err := json.Unmarshal(data, &j); err != nil || j.Token == "" {
				p.st.err("join_body")
				return errors.New("bad join response")
			}
			p.token = j.Token
			p.st.join.add(time.Since(start))
			p.st.joined.Add(1)
			return nil
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable:
			p.st.err("join_" + strconv.Itoa(resp.StatusCode))
			time.Sleep(retryAfter(resp))
		default:
			p.st.err("join_" + strconv.Itoa(resp.StatusCode))
			return fmt.Errorf("join: %d", resp.StatusCode)
		}
	}
	return errors.New("join: gave up")
}

func (p *participant) vote(ctx context.Context, s slide) {
	ans := answer(&s, p.rng)
	if ans == nil {
		return
	}
	if p.c.voteDelay > 0 {
		select {
		case <-time.After(time.Duration(p.rng.Int64N(int64(p.c.voteDelay)))):
		case <-ctx.Done():
			return
		}
	}
	body, _ := json.Marshal(map[string]any{"slide_id": s.ID, "answer": ans})
	for attempt := 0; attempt < 5; attempt++ {
		start := time.Now()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.c.base+"/api/v1/live/"+p.c.code+"/respond", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Participant", p.token)
		resp, err := p.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			p.st.err("vote_net")
			time.Sleep(500 * time.Millisecond)
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK:
			p.st.vote.add(time.Since(start))
			p.st.votesOK.Add(1)
			return
		case http.StatusTooManyRequests, http.StatusServiceUnavailable:
			p.st.err("vote_" + strconv.Itoa(resp.StatusCode))
			time.Sleep(retryAfter(resp))
		default:
			// 409 (closed/locked/not current) is expected when slides move fast.
			p.st.err("vote_" + strconv.Itoa(resp.StatusCode))
			return
		}
	}
}

func (p *participant) handle(ctx context.Context, f *frame) {
	if f.Type != "state" || !f.Active || f.Locked {
		return
	}
	var todo []slide
	if f.Slide != nil {
		todo = append(todo, *f.Slide)
		if t, ok := p.marks.get(f.Slide.ID); ok && !p.seen[f.Slide.ID+"#seen"] {
			p.seen[f.Slide.ID+"#seen"] = true
			p.st.propagate.add(time.Since(t))
		}
	}
	todo = append(todo, f.Slides...)
	for _, s := range todo {
		key := s.ID + "/" + strconv.Itoa(s.Round)
		if p.seen[key] {
			continue
		}
		p.seen[key] = true
		go p.vote(ctx, s)
	}
}

func (p *participant) stream(ctx context.Context) {
	backoff := 500 * time.Millisecond
	for ctx.Err() == nil {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, p.c.base+"/api/v1/live/"+p.c.code+"/stream?t="+p.token, nil)
		resp, err := p.sse.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			p.st.err("stream_net")
		} else if resp.StatusCode != http.StatusOK {
			p.st.err("stream_" + strconv.Itoa(resp.StatusCode))
			resp.Body.Close()
		} else {
			p.st.streams.Add(1)
			backoff = 500 * time.Millisecond
			sc := bufio.NewScanner(resp.Body)
			sc.Buffer(make([]byte, 64<<10), 4<<20)
			for sc.Scan() {
				line := sc.Bytes()
				if !bytes.HasPrefix(line, []byte("data: ")) {
					continue
				}
				p.st.frames.Add(1)
				var f frame
				if json.Unmarshal(line[6:], &f) == nil {
					p.handle(ctx, &f)
				}
			}
			resp.Body.Close()
			p.st.streams.Add(-1)
			if ctx.Err() == nil {
				p.st.err("stream_closed")
			}
		}
		// Jittered exponential backoff, like the real client.
		select {
		case <-time.After(backoff + time.Duration(p.rng.Int64N(int64(backoff)))):
		case <-ctx.Done():
			return
		}
		backoff = min(backoff*2, 10*time.Second)
	}
}

// presenter logs in and advances slides at a fixed interval.
type presenter struct {
	c      *cfg
	client *http.Client
	csrf   string
	marks  *marks
}

func (pr *presenter) do(ctx context.Context, method, path string, body any) (map[string]any, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, pr.c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if pr.csrf != "" {
		req.Header.Set("X-CSRF-Token", pr.csrf)
	}
	resp, err := pr.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode >= 300 {
		return out, fmt.Errorf("%s %s: %d %v", method, path, resp.StatusCode, out["error"])
	}
	return out, nil
}

func (pr *presenter) login(ctx context.Context) error {
	if _, err := pr.do(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": pr.c.adminEmail, "password": pr.c.adminPass}); err != nil {
		return err
	}
	me, err := pr.do(ctx, http.MethodGet, "/api/v1/auth/me", nil)
	if err != nil {
		return err
	}
	pr.csrf, _ = me["csrf"].(string)
	return nil
}

func slideIDOf(snap map[string]any) string {
	if s, ok := snap["slide"].(map[string]any); ok {
		id, _ := s["id"].(string)
		return id
	}
	return ""
}

func (pr *presenter) run(ctx context.Context) {
	path := "/api/v1/presentations/" + pr.c.presID + "/live"
	if _, err := pr.do(ctx, http.MethodPost, path, map[string]string{"action": "start"}); err != nil {
		fmt.Fprintln(os.Stderr, "presenter start:", err)
		return
	}
	t := time.NewTicker(pr.c.advance)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			sent := time.Now()
			snap, err := pr.do(ctx, http.MethodPost, path, map[string]string{"action": "next"})
			if err != nil {
				// Last slide: wrap around to keep the load going.
				sent = time.Now()
				snap, err = pr.do(ctx, http.MethodPost, path, map[string]any{"action": "goto", "index": 0})
				if err != nil {
					continue
				}
			}
			if id := slideIDOf(snap); id != "" {
				pr.marks.mu.Lock()
				pr.marks.at[id] = sent
				pr.marks.mu.Unlock()
			}
		}
	}
}

func main() {
	var c cfg
	flag.StringVar(&c.base, "url", "http://localhost:8080", "Plenum base URL")
	flag.StringVar(&c.code, "code", "", "join code of a running presentation (required)")
	flag.IntVar(&c.participants, "participants", 500, "number of simulated participants")
	flag.DurationVar(&c.ramp, "ramp", 10*time.Second, "spread joins over this duration")
	flag.DurationVar(&c.voteDelay, "vote-delay", 3*time.Second, "random delay (0..d) before voting on a new question")
	flag.DurationVar(&c.duration, "duration", time.Minute, "test duration after ramp-up")
	flag.StringVar(&c.adminEmail, "admin-email", "", "optional: presenter login to advance slides")
	flag.StringVar(&c.presID, "presentation", "", "presentation id to drive (with -admin-email)")
	flag.DurationVar(&c.advance, "advance", 8*time.Second, "advance to the next slide this often (with -admin-email)")
	flag.Parse()
	c.adminPass = os.Getenv("PLENUM_PASSWORD")
	c.base = strings.TrimRight(c.base, "/")
	if c.code == "" || c.participants < 1 {
		fmt.Fprintln(os.Stderr, "usage: plenum-loadtest -code 123456 [-participants N] (see -h)")
		os.Exit(2)
	}
	nofile := raiseFileLimit()
	if nofile > 0 && nofile < uint64(c.participants*2+100) {
		fmt.Fprintf(os.Stderr, "warning: open files limit %d may be too low for %d participants\n", nofile, c.participants)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, c.ramp+c.duration)
	defer cancel()

	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{DialContext: dialer.DialContext, MaxIdleConns: 4096, MaxIdleConnsPerHost: 4096, IdleConnTimeout: 90 * time.Second}
	api := &http.Client{Transport: tr, Timeout: 15 * time.Second}
	sseTr := &http.Transport{DialContext: dialer.DialContext, MaxIdleConnsPerHost: 1, DisableCompression: true}
	sse := &http.Client{Transport: sseTr}

	st := &stats{errs: map[string]int{}}
	mk := &marks{at: map[string]time.Time{}}
	if c.adminEmail != "" && c.presID != "" {
		jar, _ := cookiejar.New(nil)
		pr := &presenter{c: &c, client: &http.Client{Jar: jar, Timeout: 15 * time.Second}, marks: mk}
		if err := pr.login(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "presenter login failed:", err)
			os.Exit(1)
		}
		go func() {
			select {
			case <-time.After(c.ramp):
				pr.run(ctx)
			case <-ctx.Done():
			}
		}()
	}

	fmt.Printf("plenum-loadtest: %d participants against %s code %s (ramp %v, duration %v, CPUs %d)\n",
		c.participants, c.base, c.code, c.ramp, c.duration, runtime.NumCPU())
	start := time.Now()
	var wg sync.WaitGroup
	interval := c.ramp / time.Duration(c.participants)
	for i := 0; i < c.participants; i++ {
		p := &participant{c: &c, st: st, http: api, sse: sse, rng: rand.New(rand.NewPCG(uint64(i), uint64(time.Now().UnixNano()))), seen: map[string]bool{}, marks: mk}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.join(ctx); err != nil {
				return
			}
			p.stream(ctx)
		}()
		if interval > 0 {
			select {
			case <-time.After(interval):
			case <-ctx.Done():
			}
		}
	}
	progress := time.NewTicker(5 * time.Second)
	go func() {
		for {
			select {
			case <-progress.C:
				fmt.Printf("  t=%4.0fs joined=%d streams=%d frames=%d votes=%d\n", time.Since(start).Seconds(),
					st.joined.Load(), st.streams.Load(), st.frames.Load(), st.votesOK.Load())
			case <-ctx.Done():
				return
			}
		}
	}()
	<-ctx.Done()
	wg.Wait()
	progress.Stop()
	el := time.Since(start).Seconds()

	fmt.Println("\nResults")
	fmt.Printf("  joined            %d / %d\n", st.joined.Load(), c.participants)
	fmt.Printf("  join latency      %s\n", st.join.summary())
	fmt.Printf("  vote latency      %s\n", st.vote.summary())
	fmt.Printf("  slide propagation %s\n", st.propagate.summary())
	fmt.Printf("  votes accepted    %d\n", st.votesOK.Load())
	fmt.Printf("  frames received   %d (%.0f/s)\n", st.frames.Load(), float64(st.frames.Load())/el)
	st.mu.Lock()
	keys := make([]string, 0, len(st.errs))
	for k := range st.errs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Print("  errors           ")
	if len(keys) == 0 {
		fmt.Print(" none")
	}
	for _, k := range keys {
		fmt.Printf(" %s=%d", k, st.errs[k])
	}
	fmt.Println()
	st.mu.Unlock()
}
