package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// jsonLinePrefix marks the summary line printed with -json-stdout, so it
// can be cut out of container logs.
const jsonLinePrefix = "PLENUM-LOADTEST-JSON "

// latencies groups the measured distributions.
type latencies struct {
	// Join is POST /join until the token arrives.
	Join hist `json:"join"`
	// VotePost is POST /respond until 200.
	VotePost hist `json:"vote_post"`
	// VoteRTT is POST /respond sent until this participant's own stream
	// shows a frame whose version includes the answer.
	VoteRTT hist `json:"vote_rtt"`
	// Propagation is the presenter's slide change (control request
	// completed, on the generator's clock) until the frame with the new
	// slide arrives.
	Propagation hist `json:"propagation"`
}

func (l *latencies) merge(o *latencies) {
	l.Join.merge(&o.Join)
	l.VotePost.merge(&o.VotePost)
	l.VoteRTT.merge(&o.VoteRTT)
	l.Propagation.merge(&o.Propagation)
}

// counters are per node and per run.
type counters struct {
	Participants  int64 `json:"participants"`
	Joined        int64 `json:"joined"`
	Requests      int64 `json:"requests"`
	Frames        int64 `json:"frames"`
	FramesStale   int64 `json:"frames_stale"`
	Reconnects    int64 `json:"reconnects"`
	StreamsPeak   int64 `json:"streams_peak"`
	VotesSent     int64 `json:"votes_sent"`
	VotesAccepted int64 `json:"votes_accepted"`
	// VoteRTTMissing counts accepted votes whose frame never reached the
	// voter's stream (older than 5 s when the run ended).
	VoteRTTMissing int64 `json:"vote_rtt_missing"`
	// PropagationEarly counts slide changes that reached the stream before
	// the presenter's control request returned (recorded as 0).
	PropagationEarly int64 `json:"propagation_early"`
}

func (c *counters) merge(o *counters) {
	c.Participants += o.Participants
	c.Joined += o.Joined
	c.Requests += o.Requests
	c.Frames += o.Frames
	c.FramesStale += o.FramesStale
	c.Reconnects += o.Reconnects
	c.StreamsPeak += o.StreamsPeak // peaks of different processes add up
	c.VotesSent += o.VotesSent
	c.VotesAccepted += o.VotesAccepted
	c.VoteRTTMissing += o.VoteRTTMissing
	c.PropagationEarly += o.PropagationEarly
}

// nodeServer is what a node's /metrics said.
type nodeServer struct {
	Before map[string]float64 `json:"before,omitempty"`
	After  map[string]float64 `json:"after,omitempty"`
	Peak   map[string]float64 `json:"peak,omitempty"`
	Delta  map[string]float64 `json:"delta,omitempty"`
	Errors int                `json:"scrape_errors,omitempty"`
}

// nodeSummary is the per-node view (client side and server side).
type nodeSummary struct {
	URL      string           `json:"url"`
	Counters counters         `json:"counters"`
	Latency  latencies        `json:"latency"`
	Errors   map[string]int64 `json:"errors,omitempty"`
	Server   *nodeServer      `json:"server,omitempty"`
}

// tally compares the server's result counts with the answers accepted.
type tally struct {
	Checked bool `json:"checked"`
	// Server is respondents per "slide_id/round" from the results API.
	Server map[string]int64 `json:"server,omitempty"`
	// Lost: accepted (200) but not counted. Extra: counted but not seen
	// accepted (e.g. a response lost on the way back).
	Lost  int64  `json:"lost"`
	Extra int64  `json:"extra"`
	Error string `json:"error,omitempty"`
}

// generatorStats describes the load generator process itself.
type generatorStats struct {
	Host       string  `json:"host,omitempty"`
	CPUs       int     `json:"cpus"`
	CPUSeconds float64 `json:"cpu_seconds"`
	MaxRSS     int64   `json:"max_rss_bytes"`
	PeakFDs    int64   `json:"peak_fds"`
	FDLimit    uint64  `json:"fd_limit"`
}

// summary is the machine-readable result of one process, or of merged
// shards.
type summary struct {
	Version      int               `json:"version"`
	Label        string            `json:"label,omitempty"`
	Shards       []string          `json:"shards"`
	Code         string            `json:"code"`
	Presentation string            `json:"presentation,omitempty"`
	Transport    string            `json:"transport"`
	JoinNode     string            `json:"join_node"`
	VoteNode     string            `json:"vote_node"`
	Total        int               `json:"participants_total"`
	Started      time.Time         `json:"started"`
	Seconds      float64           `json:"seconds"`
	Settings     map[string]string `json:"settings,omitempty"`
	Counters     counters          `json:"counters"`
	Latency      latencies         `json:"latency"`
	Errors       map[string]int64  `json:"errors"`
	Accepted     map[string]int64  `json:"accepted_by_slide"`
	Nodes        []*nodeSummary    `json:"nodes"`
	Tally        tally             `json:"tally"`
	Generators   []generatorStats  `json:"generators"`
	Criteria     []criterionResult `json:"criteria,omitempty"`
	Pass         *bool             `json:"pass,omitempty"`
}

// expectedErrors are answers the server refuses by design while slides
// move (409: not the current slide, locked, entry limit). They are
// reported but do not count as failures.
func expectedError(kind string) bool { return kind == "vote_409" }

// errorTotal sums unexpected errors.
func errorTotal(m map[string]int64) int64 {
	var n int64
	for k, v := range m {
		if !expectedError(k) {
			n += v
		}
	}
	return n
}

// mergeSummaries combines shard summaries: histograms and counters add up,
// nodes are matched by URL, server-side metrics and the tally come from the
// shard that read them (the first one that has them), and lost votes are
// recomputed from the combined accepted counts.
func mergeSummaries(in []*summary) (*summary, error) {
	if len(in) == 0 {
		return nil, errors.New("nothing to merge")
	}
	out := &summary{Version: 1, Errors: map[string]int64{}, Accepted: map[string]int64{}}
	byURL := map[string]*nodeSummary{}
	seenShard := map[string]bool{}
	for i, s := range in {
		if s.Code != in[0].Code {
			return nil, fmt.Errorf("summary %d is for code %s, not %s", i, s.Code, in[0].Code)
		}
		for _, sh := range s.Shards {
			if seenShard[sh] {
				return nil, fmt.Errorf("shard %s appears twice", sh)
			}
			seenShard[sh] = true
			out.Shards = append(out.Shards, sh)
		}
		if out.Label == "" {
			out.Label = s.Label
		}
		if out.Presentation == "" {
			out.Presentation = s.Presentation
		}
		out.Code, out.Transport, out.JoinNode, out.VoteNode = s.Code, s.Transport, s.JoinNode, s.VoteNode
		if s.Total > out.Total {
			out.Total = s.Total
		}
		if out.Started.IsZero() || (!s.Started.IsZero() && s.Started.Before(out.Started)) {
			out.Started = s.Started
		}
		if s.Seconds > out.Seconds {
			out.Seconds = s.Seconds
		}
		if out.Settings == nil && s.Settings != nil {
			out.Settings = s.Settings
		}
		out.Counters.merge(&s.Counters)
		out.Latency.merge(&s.Latency)
		addMap(out.Errors, s.Errors)
		addMap(out.Accepted, s.Accepted)
		out.Generators = append(out.Generators, s.Generators...)
		for _, n := range s.Nodes {
			m := byURL[n.URL]
			if m == nil {
				m = &nodeSummary{URL: n.URL, Errors: map[string]int64{}}
				byURL[n.URL] = m
				out.Nodes = append(out.Nodes, m)
			}
			m.Counters.merge(&n.Counters)
			m.Latency.merge(&n.Latency)
			addMap(m.Errors, n.Errors)
			if m.Server == nil && n.Server != nil {
				m.Server = n.Server
			}
		}
		if !out.Tally.Checked && s.Tally.Checked {
			out.Tally.Checked, out.Tally.Server = true, s.Tally.Server
		}
		if out.Tally.Error == "" {
			out.Tally.Error = s.Tally.Error
		}
	}
	sort.Strings(out.Shards)
	if out.Tally.Checked {
		out.Tally.Error = ""
		out.Tally.Lost, out.Tally.Extra = compareTally(out.Accepted, out.Tally.Server)
	}
	return out, nil
}

func addMap(dst, src map[string]int64) {
	for k, v := range src {
		dst[k] += v
	}
}

// compareTally returns accepted answers missing from the server's counts
// and counts without an accepted answer, per slide and round.
func compareTally(accepted, server map[string]int64) (lost, extra int64) {
	keys := map[string]bool{}
	for k := range accepted {
		keys[k] = true
	}
	for k := range server {
		keys[k] = true
	}
	for k := range keys {
		d := accepted[k] - server[k]
		if d > 0 {
			lost += d
		} else {
			extra -= d
		}
	}
	return lost, extra
}

// readSummaries loads summaries from files that hold either the JSON
// document or log output with a jsonLinePrefix line (several lines: one
// summary each).
func readSummaries(paths []string) ([]*summary, error) {
	var out []*summary
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		got, err := parseSummaries(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		out = append(out, got...)
	}
	return out, nil
}

func parseSummaries(b []byte) ([]*summary, error) {
	if t := bytes.TrimSpace(b); len(t) > 0 && t[0] == '{' {
		var s summary
		if err := json.Unmarshal(t, &s); err != nil {
			return nil, err
		}
		return []*summary{&s}, nil
	}
	var out []*summary
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		line := sc.Text()
		i := strings.Index(line, jsonLinePrefix)
		if i < 0 {
			continue
		}
		var s summary
		if err := json.Unmarshal([]byte(line[i+len(jsonLinePrefix):]), &s); err != nil {
			return nil, err
		}
		out = append(out, &s)
	}
	if len(out) == 0 {
		return nil, errors.New("no summary found")
	}
	return out, sc.Err()
}

// ---- pass/fail criteria ----

// criteria are the published pass/fail thresholds.
type criteria struct {
	enabled        bool
	p95Propagation time.Duration
	p99VoteRTT     time.Duration
	maxErrorRate   float64
	minJoined      float64
}

func (c *criteria) register(fs *flag.FlagSet) {
	fs.BoolVar(&c.enabled, "criteria", true, "evaluate the pass/fail criteria (exit status 3 on failure)")
	fs.DurationVar(&c.p95Propagation, "max-p95-propagation", time.Second, "criterion: p95 slide propagation below this")
	fs.DurationVar(&c.p99VoteRTT, "max-p99-vote-rtt", 2*time.Second, "criterion: p99 vote round trip below this")
	fs.Float64Var(&c.maxErrorRate, "max-error-rate", 0.001, "criterion: unexpected errors / requests below this")
	fs.Float64Var(&c.minJoined, "min-joined", 1.0, "criterion: joined / participants at least this")
}

type criterionResult struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Limit string `json:"limit"`
	Pass  bool   `json:"pass"`
	Skip  bool   `json:"skipped,omitempty"`
}

// evaluate applies the criteria to a complete (single-shard or merged)
// summary and records the verdict in it.
func (c *criteria) evaluate(s *summary) bool {
	var res []criterionResult
	add := func(name, value, limit string, pass, skip bool) {
		res = append(res, criterionResult{Name: name, Value: value, Limit: limit, Pass: pass || skip, Skip: skip})
	}
	joined := 0.0
	if s.Total > 0 {
		joined = float64(s.Counters.Joined) / float64(s.Total)
	}
	add("joined", fmt.Sprintf("%d/%d", s.Counters.Joined, s.Total), fmt.Sprintf(">= %.1f%%", c.minJoined*100), joined >= c.minJoined, false)
	p := s.Latency.Propagation.quantile(0.95)
	add("p95 slide propagation", fmtUS(p), "< "+c.p95Propagation.String(), p < float64(c.p95Propagation.Microseconds()),
		s.Latency.Propagation.n() == 0)
	v := s.Latency.VoteRTT.quantile(0.99)
	add("p99 vote round trip", fmtUS(v), "< "+c.p99VoteRTT.String(), v < float64(c.p99VoteRTT.Microseconds()), s.Latency.VoteRTT.n() == 0)
	errs := errorTotal(s.Errors)
	rate := 0.0
	if s.Counters.Requests > 0 {
		rate = float64(errs) / float64(s.Counters.Requests)
	}
	add("error rate", fmt.Sprintf("%.4f%% (%d/%d)", rate*100, errs, s.Counters.Requests), fmt.Sprintf("< %.3f%%", c.maxErrorRate*100),
		rate < c.maxErrorRate, false)
	add("answers missing from the stream", fmt.Sprint(s.Counters.VoteRTTMissing), "0", s.Counters.VoteRTTMissing == 0, false)
	if s.Tally.Checked {
		add("lost votes (results API vs accepted)", fmt.Sprintf("%d lost, %d extra", s.Tally.Lost, s.Tally.Extra), "0 lost",
			s.Tally.Lost == 0, false)
	} else {
		add("lost votes (results API vs accepted)", "not checked", "0 lost", false, true)
	}
	pass := true
	for _, r := range res {
		pass = pass && r.Pass
	}
	s.Criteria, s.Pass = res, &pass
	return pass
}

// ---- text report ----

func printReport(w io.Writer, s *summary) {
	fmt.Fprintf(w, "\nResults (%s, shards %s, %s, join %s, vote %s)\n", s.Code, strings.Join(s.Shards, " "), s.Transport, s.JoinNode, s.VoteNode)
	fmt.Fprintf(w, "  joined            %d / %d\n", s.Counters.Joined, s.Total)
	fmt.Fprintf(w, "  join latency      %s\n", &s.Latency.Join)
	fmt.Fprintf(w, "  vote POST         %s\n", &s.Latency.VotePost)
	fmt.Fprintf(w, "  vote round trip   %s\n", &s.Latency.VoteRTT)
	fmt.Fprintf(w, "  slide propagation %s (%d before the control response)\n", &s.Latency.Propagation, s.Counters.PropagationEarly)
	fmt.Fprintf(w, "  votes             %d sent, %d accepted, %d never seen in the stream\n", s.Counters.VotesSent, s.Counters.VotesAccepted, s.Counters.VoteRTTMissing)
	el := s.Seconds
	if el <= 0 {
		el = 1
	}
	fmt.Fprintf(w, "  frames received   %d (%.0f/s), %d stale, %d reconnects\n", s.Counters.Frames, float64(s.Counters.Frames)/el, s.Counters.FramesStale, s.Counters.Reconnects)
	fmt.Fprintf(w, "  errors           %s\n", fmtErrors(s.Errors))
	partial := len(s.Shards) == 1 && !strings.HasSuffix(s.Shards[0], "/1")
	switch {
	case s.Tally.Checked && partial:
		fmt.Fprintln(w, "  tally             server counts recorded; merge all shards to compare")
	case s.Tally.Checked:
		fmt.Fprintf(w, "  tally             %d lost, %d extra (results API vs accepted answers)\n", s.Tally.Lost, s.Tally.Extra)
	case s.Tally.Error != "":
		fmt.Fprintf(w, "  tally             not checked: %s\n", s.Tally.Error)
	}
	for _, n := range s.Nodes {
		fmt.Fprintf(w, "  node %s\n", n.URL)
		fmt.Fprintf(w, "    participants %d, streams peak %d, frames %d, reconnects %d, errors%s\n", n.Counters.Participants,
			n.Counters.StreamsPeak, n.Counters.Frames, n.Counters.Reconnects, fmtErrors(n.Errors))
		fmt.Fprintf(w, "    propagation %s\n", &n.Latency.Propagation)
		fmt.Fprintf(w, "    vote rtt    %s\n", &n.Latency.VoteRTT)
		if n.Server != nil {
			fmt.Fprintf(w, "    server peak %s\n", fmtMetrics(n.Server.Peak))
			fmt.Fprintf(w, "    server delta %s\n", fmtMetrics(n.Server.Delta))
		}
	}
	for _, g := range s.Generators {
		fmt.Fprintf(w, "  generator %s: %d CPUs, %.1f CPU s, max RSS %d MiB, peak fds %d (limit %d)\n", g.Host, g.CPUs, g.CPUSeconds,
			g.MaxRSS>>20, g.PeakFDs, g.FDLimit)
	}
	if s.Pass != nil {
		fmt.Fprintln(w, "  criteria")
		for _, c := range s.Criteria {
			verdict := "PASS"
			switch {
			case c.Skip:
				verdict = "SKIP"
			case !c.Pass:
				verdict = "FAIL"
			}
			fmt.Fprintf(w, "    %-4s %-38s %s (limit %s)\n", verdict, c.Name, c.Value, c.Limit)
		}
		if *s.Pass {
			fmt.Fprintln(w, "  verdict: PASS")
		} else {
			fmt.Fprintln(w, "  verdict: FAIL")
		}
	}
}

func fmtErrors(m map[string]int64) string {
	if len(m) == 0 {
		return " none"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%d", k, m[k])
	}
	return b.String()
}

func fmtMetrics(m map[string]float64) string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v != 0 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%g", strings.TrimPrefix(k, "plenum_"), m[k])
	}
	if b.Len() == 0 {
		return " -"
	}
	return b.String()
}

// ---- live counters ----

// errCounter is a concurrent map of error kinds.
type errCounter struct {
	mu sync.Mutex
	m  map[string]int64
}

func (e *errCounter) add(kind string) {
	e.mu.Lock()
	if e.m == nil {
		e.m = map[string]int64{}
	}
	e.m[kind]++
	e.mu.Unlock()
}

func (e *errCounter) snapshot() map[string]int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]int64, len(e.m))
	for k, v := range e.m {
		out[k] = v
	}
	return out
}

// liveNode collects one node's client-side numbers during a run.
type liveNode struct {
	url                                      string
	lat                                      latencies
	errs                                     errCounter
	participants, joined, requests           atomic.Int64
	frames, stale, reconnects, early         atomic.Int64
	streams, streamsPeak                     atomic.Int64
	votesSent, votesAccepted, voteRTTMissing atomic.Int64
}

func (n *liveNode) streamUp() {
	v := n.streams.Add(1)
	for {
		p := n.streamsPeak.Load()
		if v <= p || n.streamsPeak.CompareAndSwap(p, v) {
			return
		}
	}
}

func (n *liveNode) counters() counters {
	return counters{Participants: n.participants.Load(), Joined: n.joined.Load(), Requests: n.requests.Load(),
		Frames: n.frames.Load(), FramesStale: n.stale.Load(), Reconnects: n.reconnects.Load(),
		StreamsPeak: n.streamsPeak.Load(), VotesSent: n.votesSent.Load(), VotesAccepted: n.votesAccepted.Load(),
		VoteRTTMissing: n.voteRTTMissing.Load(), PropagationEarly: n.early.Load()}
}
