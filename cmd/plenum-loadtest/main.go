// Command plenum-loadtest simulates many participants joining a running
// presentation, keeping a realtime stream open (Server-Sent Events or
// WebSocket) and voting on every new question, and reports latency
// percentiles. Optionally it also acts as the presenter and advances
// slides, measuring how fast a slide change reaches every phone, and
// checks afterwards that every accepted vote is counted.
//
// For a cluster it spreads participants over several nodes, and several
// generator processes (or Kubernetes Job pods) can each run a shard; their
// JSON summaries are combined with the merge subcommand:
//
//	plenum-loadtest -url http://localhost:8080 -code 123456 -participants 2000
//	plenum-loadtest -code 123456 -admin-email admin@localhost -presentation <id> -advance 8s
//	plenum-loadtest -urls http://a:8080,http://b:8080 -transport mixed -vote-node next -shard 0/4 -json s0.json ...
//	plenum-loadtest merge s0.json s1.json s2.json s3.json
//
// See docs/LOADTEST.md.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/coder/websocket"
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
	Type    string  `json:"type"`
	Version uint64  `json:"version"`
	Active  bool    `json:"active"`
	Locked  bool    `json:"locked"`
	Slide   *slide  `json:"slide"`
	Slides  []slide `json:"slides"`
}

var words = []string{"energy", "focus", "fun", "growth", "calm", "busy", "curious", "teamwork", "coffee", "sunny"}

// answer builds a random valid answer for a slide.
func answer(s *slide, r *mrand.Rand) map[string]any {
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

func newKey() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "lt-" + hex.EncodeToString(b[:])
}

// sleepCtx waits d or until ctx ends; it reports whether d elapsed.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// marks records when the presenter's slide changes completed, keyed by the
// new slide id (generator clock), and when the control request in flight
// started.
type marks struct {
	mu       sync.Mutex
	at       map[string]time.Time
	inflight time.Time // start of the control request in flight, or zero
}

// begin is called before a control request.
func (m *marks) begin(t time.Time) {
	m.mu.Lock()
	m.inflight = t
	m.mu.Unlock()
}

// set records a completed slide change (and ends the request in flight).
func (m *marks) set(id string, t time.Time) {
	m.mu.Lock()
	if id != "" {
		m.at[id] = t
	}
	m.inflight = time.Time{}
	m.mu.Unlock()
}

func (m *marks) get(id string) (time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.at[id]
	return t, ok
}

// propagation returns the delay of a frame that shows slide id at now, and
// whether it can be attributed to a slide change. A frame can beat the
// control response; it then belongs to the request in flight, not to the
// previous visit of the same slide (slides wrap around), and counts as 0.
func (m *marks) propagation(id string, now time.Time) (time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.at[id]
	if !m.inflight.IsZero() && now.After(m.inflight) && (!ok || t.Before(m.inflight)) {
		return 0, true
	}
	if !ok || now.Before(t) {
		return 0, false
	}
	return now.Sub(t), true
}

// runner holds what all participants of this process share.
type runner struct {
	c        *cfg
	nodes    []*liveNode
	api      *http.Client
	sse      *http.Client
	ws       *http.Client
	marks    *marks
	errs     errCounter // errors not tied to a node (presenter)
	accepted errCounter // accepted answers per "slide/round"
	// voteCtx ends shortly before the run so the last answers can still
	// reach the streams.
	voteCtx context.Context
}

// waiter is an accepted answer waiting for its frame.
type waiter struct {
	version uint64
	start   time.Time
	at      time.Time // when the POST completed
}

type participant struct {
	r                 *runner
	g                 int
	node, join, vote  *liveNode
	nodeIdx           int
	transport         string
	token             string
	rng               *mrand.Rand
	seen              map[string]bool // stream goroutine only
	lastSlide         string          // stream goroutine only
	firstAfterConnect bool            // stream goroutine only
	mu                sync.Mutex
	maxVersion        uint64
	waiters           []waiter
}

func (p *participant) join_(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"code": p.r.c.code})
	n := p.join
	for attempt := 0; attempt < 20; attempt++ {
		start := time.Now()
		n.requests.Add(1)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, n.url+"/api/v1/join", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := p.r.api.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			n.errs.add("join_net")
			sleepCtx(ctx, time.Second)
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
				n.errs.add("join_body")
				return errors.New("bad join response")
			}
			p.token = j.Token
			n.lat.Join.add(time.Since(start))
			n.joined.Add(1)
			return nil
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable:
			n.errs.add("join_" + strconv.Itoa(resp.StatusCode))
			sleepCtx(ctx, retryAfter(resp))
		default:
			n.errs.add("join_" + strconv.Itoa(resp.StatusCode))
			return fmt.Errorf("join: %d", resp.StatusCode)
		}
	}
	return errors.New("join: gave up")
}

func (p *participant) castVote(s slide) {
	ctx := p.r.voteCtx
	ans := answer(&s, p.rng)
	if ans == nil {
		return
	}
	if d := p.r.c.voteDelay; d > 0 && !sleepCtx(ctx, time.Duration(p.rng.Int64N(int64(d)))) {
		return
	}
	if ctx.Err() != nil {
		return
	}
	n := p.vote
	body, _ := json.Marshal(map[string]any{"slide_id": s.ID, "answer": ans})
	key := newKey()
	n.votesSent.Add(1)
	start := time.Now()
	for attempt := 0; attempt < 5; attempt++ {
		postStart := time.Now()
		n.requests.Add(1)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, n.url+"/api/v1/live/"+p.r.c.code+"/respond", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Participant", p.token)
		// The same key on every retry: a retry after a lost response never
		// counts twice, so the tally check is exact.
		req.Header.Set("Idempotency-Key", key)
		resp, err := p.r.api.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			n.errs.add("vote_net")
			sleepCtx(ctx, 500*time.Millisecond)
			continue
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK:
			var rc struct {
				SlideID string `json:"slide_id"`
				Round   int    `json:"round"`
				Version uint64 `json:"version"`
			}
			if json.Unmarshal(data, &rc) != nil {
				n.errs.add("vote_body")
				return
			}
			done := time.Now()
			n.lat.VotePost.add(done.Sub(postStart))
			n.votesAccepted.Add(1)
			p.r.accepted.add(rc.SlideID + "/" + strconv.Itoa(rc.Round))
			p.mu.Lock()
			if rc.Version == 0 || p.maxVersion >= rc.Version {
				// Old server without receipt versions, or the frame was
				// faster than the response.
				p.node.lat.VoteRTT.add(done.Sub(start))
			} else {
				p.waiters = append(p.waiters, waiter{version: rc.Version, start: start, at: done})
			}
			p.mu.Unlock()
			return
		case http.StatusTooManyRequests, http.StatusServiceUnavailable:
			n.errs.add("vote_" + strconv.Itoa(resp.StatusCode))
			sleepCtx(ctx, retryAfter(resp))
		default:
			// 409 (closed/locked/not current) is expected when slides move fast.
			n.errs.add("vote_" + strconv.Itoa(resp.StatusCode))
			return
		}
	}
}

// onVersion resolves the answers a frame of version v includes.
func (p *participant) onVersion(v uint64, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if v < p.maxVersion {
		p.node.stale.Add(1)
		return
	}
	p.maxVersion = v
	kept := p.waiters[:0]
	for _, w := range p.waiters {
		if w.version <= v {
			p.node.lat.VoteRTT.add(now.Sub(w.start))
		} else {
			kept = append(kept, w)
		}
	}
	p.waiters = kept
}

// finish counts answers whose frame never arrived. Answers accepted in
// the last 5 s may legitimately still be in flight and are not counted.
func (p *participant) finish(end time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, w := range p.waiters {
		if end.Sub(w.at) > 5*time.Second {
			p.node.voteRTTMissing.Add(1)
		}
	}
	p.waiters = nil
}

func (p *participant) handle(data []byte) {
	now := time.Now()
	p.node.frames.Add(1)
	var f frame
	if json.Unmarshal(data, &f) != nil {
		return
	}
	if f.Type != "state" {
		return
	}
	p.onVersion(f.Version, now)
	first := p.firstAfterConnect
	p.firstAfterConnect = false
	if f.Slide != nil {
		if f.Slide.ID != p.lastSlide {
			// A live slide change (not the first frame of a connection).
			if !first && p.lastSlide != "" {
				if d, ok := p.r.marks.propagation(f.Slide.ID, now); ok {
					if d == 0 {
						p.node.early.Add(1)
					}
					p.node.lat.Propagation.add(d)
				}
			}
			p.lastSlide = f.Slide.ID
		}
	}
	if !f.Active || f.Locked {
		return
	}
	var todo []slide
	if f.Slide != nil {
		todo = append(todo, *f.Slide)
	}
	todo = append(todo, f.Slides...)
	for _, s := range todo {
		key := s.ID + "/" + strconv.Itoa(s.Round)
		if p.seen[key] {
			continue
		}
		p.seen[key] = true
		go p.castVote(s)
	}
}

// streamSSE reads one SSE connection until it ends.
func (p *participant) streamSSE(ctx context.Context) (connected bool, err error) {
	n := p.node
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, n.url+"/api/v1/live/"+p.r.c.code+"/stream?t="+p.token, nil)
	resp, err := p.r.sse.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("status %d", resp.StatusCode)
	}
	n.streamUp()
	defer n.streams.Add(-1)
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 4<<10), 4<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.HasPrefix(line, []byte("data: ")) {
			continue
		}
		p.handle(line[6:])
	}
	return true, nil
}

// streamWS reads one WebSocket connection until it ends.
func (p *participant) streamWS(ctx context.Context) (connected bool, err error) {
	n := p.node
	u := "ws" + strings.TrimPrefix(n.url, "http") + "/api/v1/live/" + p.r.c.code + "/ws?t=" + p.token
	c, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPClient: p.r.ws, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			return false, fmt.Errorf("status %d", resp.StatusCode)
		}
		return false, err
	}
	defer c.CloseNow()
	c.SetReadLimit(4 << 20)
	n.streamUp()
	defer n.streams.Add(-1)
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return true, nil
		}
		p.handle(data)
	}
}

func (p *participant) stream(ctx context.Context) {
	backoff := 500 * time.Millisecond
	n := p.node
	for ctx.Err() == nil {
		n.requests.Add(1)
		p.firstAfterConnect = true
		var connected bool
		var err error
		if p.transport == "ws" {
			connected, err = p.streamWS(ctx)
		} else {
			connected, err = p.streamSSE(ctx)
		}
		if ctx.Err() != nil {
			return
		}
		prefix := "stream_"
		if p.transport == "ws" {
			prefix = "ws_"
		}
		switch {
		case err != nil && strings.HasPrefix(err.Error(), "status "):
			n.errs.add(prefix + strings.TrimPrefix(err.Error(), "status "))
		case err != nil:
			n.errs.add(prefix + "net")
		case connected:
			n.errs.add(prefix + "closed")
		}
		if connected {
			n.reconnects.Add(1)
			backoff = 500 * time.Millisecond
		}
		// Jittered exponential backoff, like the real client.
		if !sleepCtx(ctx, backoff+time.Duration(p.rng.Int64N(int64(backoff)))) {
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
	errs   *errCounter
}

func (pr *presenter) do(ctx context.Context, method, path string, body any, out any) error {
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
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, e.Error)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (pr *presenter) login(ctx context.Context) error {
	if err := pr.do(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": pr.c.adminEmail, "password": pr.c.adminPass}, nil); err != nil {
		return err
	}
	var me struct {
		CSRF string `json:"csrf"`
	}
	if err := pr.do(ctx, http.MethodGet, "/api/v1/auth/me", nil, &me); err != nil {
		return err
	}
	pr.csrf = me.CSRF
	return nil
}

type controlSnap struct {
	Slide *struct {
		ID string `json:"id"`
	} `json:"slide"`
}

func (pr *presenter) control(ctx context.Context, body any) (string, error) {
	var snap controlSnap
	if err := pr.do(ctx, http.MethodPost, "/api/v1/presentations/"+pr.c.presID+"/live", body, &snap); err != nil {
		return "", err
	}
	if snap.Slide == nil {
		return "", nil
	}
	return snap.Slide.ID, nil
}

func (pr *presenter) run(ctx context.Context) {
	if _, err := pr.control(ctx, map[string]string{"action": "start"}); err != nil {
		pr.errs.add("presenter_start")
		fmt.Fprintln(os.Stderr, "presenter start:", err)
	}
	rng := mrand.New(mrand.NewPCG(uint64(time.Now().UnixNano()), 7))
	for {
		// A fixed period would keep the same phase against the server's
		// broadcast ticker and bias the propagation figures (always early
		// or always late in the tick); real presenters are not periodic.
		if !sleepCtx(ctx, advanceJitter(pr.c.advance, rng)) {
			return
		}
		pr.marks.begin(time.Now())
		id, err := pr.control(ctx, map[string]string{"action": "next"})
		if err != nil && ctx.Err() == nil {
			// Last slide: wrap around to keep the load going.
			id, err = pr.control(ctx, map[string]any{"action": "goto", "index": 0})
		}
		if err != nil {
			pr.marks.set("", time.Time{})
			if ctx.Err() == nil {
				pr.errs.add("presenter_control")
			}
			continue
		}
		// Measured from the completed control request: the change is
		// applied then, and only the generator's clock is used.
		pr.marks.set(id, time.Now())
	}
}

// advanceJitter is d ± 10 %, uniformly distributed.
func advanceJitter(d time.Duration, r *mrand.Rand) time.Duration {
	span := int64(d) / 5
	if span <= 0 {
		return d
	}
	return d - time.Duration(span/2) + time.Duration(r.Int64N(span+1))
}

// tally reads respondents per slide and round from the results API.
func (pr *presenter) tally(ctx context.Context) (map[string]int64, error) {
	var res struct {
		Slides []struct {
			Results *struct {
				SlideID     string `json:"slide_id"`
				Round       int    `json:"round"`
				Respondents int64  `json:"respondents"`
			} `json:"results"`
		} `json:"slides"`
	}
	if err := pr.do(ctx, http.MethodGet, "/api/v1/presentations/"+pr.c.presID+"/results", nil, &res); err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, s := range res.Slides {
		if s.Results != nil && s.Results.Respondents > 0 {
			out[s.Results.SlideID+"/"+strconv.Itoa(s.Results.Round)] = s.Results.Respondents
		}
	}
	return out, nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "merge" {
		os.Exit(mergeMain(os.Args[2:], os.Stdout, os.Stderr))
	}
	c, err := parseFlags(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(run(c))
}

// mergeMain implements "plenum-loadtest merge [flags] files...".
func mergeMain(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plenum-loadtest merge", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("json", "", "write the merged summary to this file")
	var cr criteria
	cr.register(fs)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: plenum-loadtest merge [-json merged.json] shard-0.json shard-1.json ... (JSON files or logs with "+strings.TrimSpace(jsonLinePrefix)+" lines)")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	in, err := readSummaries(fs.Args())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	m, err := mergeSummaries(in)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	pass := true
	if cr.enabled {
		pass = cr.evaluate(m)
	}
	printReport(stdout, m)
	if *out != "" {
		if err := writeJSON(*out, m); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if !pass {
		return 3
	}
	return 0
}

func writeJSON(path string, s *summary) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func run(c *cfg) int {
	nofile := raiseFileLimit()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	if c.urls, err = expandURLs(ctx, net.DefaultResolver, c.urls); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if c.metricsURLs == nil {
		c.metricsURLs = c.urls
	} else if c.metricsURLs, err = expandURLs(ctx, net.DefaultResolver, c.metricsURLs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if c.base == "" {
		c.base = c.urls[0]
	}
	lo, hi := c.shard.span(c.participants)
	mine := hi - lo
	if nofile > 0 && nofile < uint64(mine+200) {
		fmt.Fprintf(os.Stderr, "warning: open files limit %d may be too low for %d participants\n", nofile, mine)
	}

	if !c.startAt.IsZero() {
		if d := time.Until(c.startAt); d > 0 {
			fmt.Printf("waiting %v for -start-at %s\n", d.Round(time.Second), c.startAt.Format(time.RFC3339))
			if !sleepCtx(ctx, d) {
				return 1
			}
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, c.ramp+c.duration)
	defer cancel()
	// Answers stop 2 s before the end, so their frames can still arrive.
	voteCtx, cancelVotes := context.WithTimeout(ctx, max(c.ramp+c.duration-2*time.Second, c.ramp))
	defer cancelVotes()

	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{DialContext: dialer.DialContext, MaxIdleConns: 4096, MaxIdleConnsPerHost: 1024, IdleConnTimeout: 90 * time.Second}
	r := &runner{
		c:       c,
		api:     &http.Client{Transport: tr, Timeout: 15 * time.Second},
		sse:     &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext, MaxIdleConnsPerHost: 1, DisableCompression: true}},
		ws:      &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext, MaxIdleConnsPerHost: 1, DisableCompression: true}},
		marks:   &marks{at: map[string]time.Time{}},
		voteCtx: voteCtx,
	}
	for _, u := range c.urls {
		r.nodes = append(r.nodes, &liveNode{url: u})
	}

	var sc *scraper
	if c.scrape {
		sc = newScraper(c.metricsURLs, c.metricsToken)
		sc.scrape(ctx, "before")
		go sc.run(runCtx, c.scrapeEvery)
	}
	var pr *presenter
	if c.adminEmail != "" && c.presID != "" && (c.drive || c.shard.Count == 1) {
		jar, _ := cookiejar.New(nil)
		pr = &presenter{c: c, client: &http.Client{Jar: jar, Timeout: 30 * time.Second}, marks: r.marks, errs: &r.errs}
		if err := pr.login(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "presenter login failed:", err)
			return 1
		}
	}
	if pr != nil && c.drive {
		go func() {
			if sleepCtx(runCtx, c.ramp) {
				pr.run(runCtx)
			}
		}()
	}

	var peakFDs atomic.Int64
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			if n := openFDs(); n > peakFDs.Load() {
				peakFDs.Store(n)
			}
			select {
			case <-t.C:
			case <-runCtx.Done():
				return
			}
		}
	}()

	fmt.Printf("plenum-loadtest: shard %s: participants %d..%d of %d against %d node(s) code %s (%s, join %s, vote %s, ramp %v, duration %v, CPUs %d)\n",
		c.shard, lo, hi-1, c.participants, len(c.urls), c.code, c.transport, c.joinNode, c.voteNode, c.ramp, c.duration, runtime.NumCPU())
	start := time.Now()
	var wg sync.WaitGroup
	var parts []*participant
	var partsMu sync.Mutex
	interval := time.Duration(0)
	if mine > 0 {
		interval = c.ramp / time.Duration(mine)
	}
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				var joined, streams, frames, votes int64
				for _, n := range r.nodes {
					joined += n.joined.Load()
					streams += n.streams.Load()
					frames += n.frames.Load()
					votes += n.votesAccepted.Load()
				}
				fmt.Printf("  t=%4.0fs joined=%d streams=%d frames=%d votes=%d\n", time.Since(start).Seconds(), joined, streams, frames, votes)
			case <-runCtx.Done():
				return
			}
		}
	}()
	for g := lo; g < hi && runCtx.Err() == nil; g++ {
		rng := mrand.New(mrand.NewPCG(uint64(g), uint64(time.Now().UnixNano())))
		si := streamNode(g, len(r.nodes))
		p := &participant{r: r, g: g, nodeIdx: si, node: r.nodes[si], transport: transportFor(c.transport, g), rng: rng, seen: map[string]bool{}}
		p.join = r.nodes[pickNode(c.joinNode, si, len(r.nodes), rng)]
		p.vote = r.nodes[pickNode(c.voteNode, si, len(r.nodes), rng)]
		p.node.participants.Add(1)
		partsMu.Lock()
		parts = append(parts, p)
		partsMu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.join_(runCtx); err != nil {
				return
			}
			p.stream(runCtx)
		}()
		if interval > 0 {
			sleepCtx(runCtx, interval)
		}
	}
	<-runCtx.Done()
	wg.Wait()
	end := time.Now()
	for _, p := range parts {
		p.finish(end)
	}
	elapsed := end.Sub(start).Seconds()

	s := &summary{Version: 1, Label: c.label, Shards: []string{c.shard.String()}, Code: c.code, Presentation: c.presID,
		Transport: c.transport, JoinNode: c.joinNode, VoteNode: c.voteNode, Total: c.participants, Started: start.UTC(),
		Seconds: elapsed, Errors: r.errs.snapshot(), Accepted: r.accepted.snapshot(),
		Settings: map[string]string{"ramp": c.ramp.String(), "duration": c.duration.String(), "advance": c.advance.String(),
			"vote_delay": c.voteDelay.String(), "nodes": strconv.Itoa(len(c.urls))}}
	for _, n := range r.nodes {
		ns := &nodeSummary{URL: n.url, Counters: n.counters(), Errors: n.errs.snapshot()}
		ns.Latency.merge(&n.lat)
		s.Counters.merge(&ns.Counters)
		s.Latency.merge(&n.lat)
		addMap(s.Errors, ns.Errors)
		s.Nodes = append(s.Nodes, ns)
	}
	// Settle: let the write queues flush and the last frames go out.
	if c.settle > 0 && (sc != nil || pr != nil) {
		sleepCtx(ctx, c.settle)
	}
	if sc != nil {
		sc.scrape(ctx, "after")
		for _, u := range c.metricsURLs {
			var ns *nodeSummary
			for _, n := range s.Nodes {
				if n.URL == u {
					ns = n
				}
			}
			if ns == nil {
				ns = &nodeSummary{URL: u}
				s.Nodes = append(s.Nodes, ns)
			}
			ns.Server = sc.result(u)
		}
	}
	if pr != nil {
		srv, err := pr.tally(ctx)
		if err != nil {
			s.Tally.Error = err.Error()
		} else {
			s.Tally.Checked, s.Tally.Server = true, srv
			s.Tally.Lost, s.Tally.Extra = compareTally(s.Accepted, srv)
		}
	}
	cpu, rss := processUsage()
	host, _ := os.Hostname()
	s.Generators = []generatorStats{{Host: host, CPUs: runtime.NumCPU(), CPUSeconds: round3(cpu), MaxRSS: rss, PeakFDs: peakFDs.Load(), FDLimit: nofile}}
	pass := true
	if c.criteria.enabled && c.shard.Count == 1 {
		pass = c.criteria.evaluate(s)
	}
	if c.shard.Count > 1 && s.Tally.Checked {
		// One shard's accepted answers are only part of the tally; the
		// merge recomputes lost votes.
		s.Tally.Lost, s.Tally.Extra = 0, 0
	}
	printReport(os.Stdout, s)
	if c.jsonOut != "" {
		if err := writeJSON(c.jsonOut, s); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if c.jsonStdout {
		b, _ := json.Marshal(s)
		fmt.Printf("%s%s\n", jsonLinePrefix, b)
	}
	if !pass {
		return 3
	}
	return 0
}
