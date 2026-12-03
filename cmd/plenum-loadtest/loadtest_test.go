package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestHist_QuantilesWithinBucketError(t *testing.T) {
	var h hist
	r := rand.New(rand.NewPCG(1, 2))
	var exact []float64
	for i := 0; i < 20000; i++ {
		// Log-normal-ish latencies between ~100 µs and ~10 s.
		us := math.Exp(4.6 + r.Float64()*11.5)
		exact = append(exact, us)
		h.addUS(us)
	}
	sort.Float64s(exact)
	for _, q := range []float64{0.5, 0.9, 0.95, 0.99, 0.999} {
		want := exact[int(math.Ceil(q*float64(len(exact))))-1]
		got := h.quantile(q)
		if got < want || got > want*histGrowth*1.0001 {
			t.Fatalf("q%.3f: got %.1f want %.1f (+2%%)", q, got, want)
		}
	}
	if h.quantile(1) != exact[len(exact)-1] || h.n() != 20000 {
		t.Fatal("max or count")
	}
}

func TestHist_EdgeCases(t *testing.T) {
	var h hist
	if h.quantile(0.5) != 0 || h.String() != "n=0" {
		t.Fatal("empty")
	}
	h.addUS(-5) // clamped to 0
	h.add(0)
	h.add(1500 * time.Microsecond)
	if h.quantile(0.01) > 1 || h.quantile(0.5) > 1 {
		t.Fatal(h.quantile(0.01), h.quantile(0.5))
	}
	if got := h.quantile(0.99); got != 1500 {
		t.Fatalf("clamped to max: %v", got)
	}
	if bucketOf(0.5) != 0 || bucketOf(1) != 1 || bucketUpper(0) != 1 || bucketUpper(1) != 1 {
		t.Fatal("bucket edges")
	}
	for _, us := range []float64{1.5, 10, 999.9, 1e6, 3.7e8} {
		b := bucketOf(us)
		if us > bucketUpper(b)*1.000001 || us <= bucketUpper(b-1)*0.999999 {
			t.Fatalf("%v not in bucket %d (%v, %v]", us, b, bucketUpper(b-1), bucketUpper(b))
		}
	}
	if !strings.Contains(h.String(), "n=3") {
		t.Fatal(h.String())
	}
}

func TestHist_MergeAndJSONRoundTrip(t *testing.T) {
	var a, b, all hist
	for i := 1; i <= 1000; i++ {
		v := float64(i * 37 % 5000)
		if i%3 == 0 {
			a.addUS(v)
		} else {
			b.addUS(v)
		}
		all.addUS(v)
	}
	var m hist
	m.merge(&a)
	m.merge(&b)
	m.merge(nil)
	m.merge(&m)
	m.merge(&hist{})
	for _, q := range []float64{0.5, 0.95, 0.99, 1} {
		if m.quantile(q) != all.quantile(q) {
			t.Fatalf("q%v: %v != %v", q, m.quantile(q), all.quantile(q))
		}
	}
	data, err := json.Marshal(&m)
	if err != nil {
		t.Fatal(err)
	}
	var back hist
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.n() != m.n() || back.quantile(0.95) != m.quantile(0.95) {
		t.Fatal("round trip")
	}
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	if out["p95_ms"] == nil || out["count"].(float64) != 1000 {
		t.Fatal(string(data))
	}
	if err := json.Unmarshal([]byte(`{"buckets":{"x":1}}`), &back); err == nil {
		t.Fatal("bad bucket key accepted")
	}
	if err := json.Unmarshal([]byte(`[]`), &back); err == nil {
		t.Fatal("bad document accepted")
	}
}

func TestShard_ParseAndSpan(t *testing.T) {
	env := func(k string) string {
		if k == "JOB_COMPLETION_INDEX" {
			return "3"
		}
		return ""
	}
	none := func(string) string { return "" }
	cases := []struct {
		in   string
		want shard
		bad  bool
	}{
		{"", shard{0, 1}, false},
		{"2/5", shard{2, 5}, false},
		{"env/10", shard{3, 10}, false},
		{"/10", shard{3, 10}, false},
		{"5/5", shard{}, true},
		{"-1/5", shard{}, true},
		{"1/0", shard{}, true},
		{"x/2", shard{}, true},
		{"3", shard{}, true},
	}
	for _, c := range cases {
		got, err := parseShard(c.in, env)
		if (err != nil) != c.bad || (!c.bad && got != c.want) {
			t.Fatalf("%q: %v %v", c.in, got, err)
		}
	}
	if _, err := parseShard("env/4", none); err == nil {
		t.Fatal("missing JOB_COMPLETION_INDEX accepted")
	}
	if (shard{2, 5}).String() != "2/5" {
		t.Fatal("String")
	}
	// Spans cover every participant exactly once, sizes differ by <= 1,
	// and every shard reaches every node.
	for _, total := range []int{1, 7, 1000, 50000} {
		for _, n := range []int{1, 3, 10} {
			next, minSize, maxSize := 0, total, 0
			for i := 0; i < n; i++ {
				lo, hi := shard{i, n}.span(total)
				if lo != next {
					t.Fatalf("total %d n %d: gap at shard %d", total, n, i)
				}
				next = hi
				minSize, maxSize = min(minSize, hi-lo), max(maxSize, hi-lo)
				if hi-lo >= 5 {
					seen := map[int]bool{}
					for g := lo; g < hi; g++ {
						seen[streamNode(g, 5)] = true
					}
					if len(seen) != 5 {
						t.Fatalf("shard %d/%d misses nodes", i, n)
					}
				}
			}
			if next != total || maxSize-minSize > 1 {
				t.Fatalf("total %d n %d: end %d sizes %d..%d", total, n, next, minSize, maxSize)
			}
		}
	}
}

type fakeResolver map[string][]string

func (f fakeResolver) LookupHost(_ context.Context, host string) ([]string, error) {
	if a, ok := f[host]; ok {
		return a, nil
	}
	return nil, errors.New("no such host")
}

func TestURLs_SplitExpandAndPick(t *testing.T) {
	if got := splitList(" http://a:1/ , ,http://b:2"); len(got) != 2 || got[0] != "http://a:1" || got[1] != "http://b:2" {
		t.Fatal(got)
	}
	r := fakeResolver{"plenum-headless": {"10.0.0.9", "10.0.0.2"}, "v6": {"fd00::1"}, "empty": {}}
	got, err := expandURLs(context.Background(), r, []string{"dns+http://plenum-headless:8080", "http://lb", "http://lb", "dns+http://v6"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"http://10.0.0.2:8080", "http://10.0.0.9:8080", "http://lb", "http://[fd00::1]"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatal(got)
	}
	for _, bad := range [][]string{{"dns+http://missing:1"}, {"dns+http://empty:1"}, {"dns+::"}, {}, {"http://a b\x7f"}} {
		if _, err := expandURLs(context.Background(), r, bad); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	rng := rand.New(rand.NewPCG(1, 1))
	for stream := 0; stream < 5; stream++ {
		if pickNode("same", stream, 5, rng) != stream || pickNode("next", stream, 5, rng) != (stream+1)%5 {
			t.Fatal("same/next")
		}
		if v := pickNode("random", stream, 5, rng); v < 0 || v >= 5 {
			t.Fatal(v)
		}
	}
	if pickNode("next", 0, 1, rng) != 0 {
		t.Fatal("single node")
	}
	if streamNode(7, 3) != 1 {
		t.Fatal("round robin")
	}
	if transportFor("sse", 1) != "sse" || transportFor("ws", 0) != "ws" || transportFor("mixed", 0) != "sse" || transportFor("mixed", 1) != "ws" {
		t.Fatal("transport")
	}
}

func TestParseFlags(t *testing.T) {
	env := map[string]string{"PLENUM_PASSWORD": "pw", "PLENUM_METRICS_TOKEN": "tok", "JOB_COMPLETION_INDEX": "1"}
	getenv := func(k string) string { return env[k] }
	var stderr bytes.Buffer
	c, err := parseFlags([]string{"-code", "123456", "-urls", "http://a,http://b/", "-shard", "env/4", "-transport", "mixed",
		"-vote-node", "next", "-admin-email", "x@y", "-presentation", "p1", "-start-at", "1700000000", "-max-p95-propagation", "500ms"}, getenv, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.urls) != 2 || c.urls[1] != "http://b" || c.shard != (shard{1, 4}) || c.adminPass != "pw" || c.metricsToken != "tok" ||
		c.drive || c.scrape || c.startAt.Unix() != 1700000000 || c.criteria.p95Propagation != 500*time.Millisecond || !c.criteria.enabled {
		t.Fatalf("%+v", c)
	}
	// Shard 0 drives and scrapes by default; -url is the single-node default.
	c, err = parseFlags([]string{"-code", "1", "-admin-email", "x@y", "-presentation", "p", "-metrics-urls", "http://m"}, getenv, &stderr)
	if err != nil || !c.drive || !c.scrape || c.urls[0] != "http://localhost:8080" || c.metricsURLs[0] != "http://m" {
		t.Fatalf("%+v %v", c, err)
	}
	// Without a presenter login there is nothing to drive.
	c, err = parseFlags([]string{"-code", "1", "-drive", "true", "-scrape", "false"}, getenv, &stderr)
	if err != nil || c.drive || c.scrape {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range [][]string{
		{},
		{"-code", "1", "-participants", "0"},
		{"-code", "1", "-transport", "carrier-pigeon"},
		{"-code", "1", "-vote-node", "far"},
		{"-code", "1", "-join-node", "far"},
		{"-code", "1", "-drive", "maybe"},
		{"-code", "1", "-scrape", "maybe"},
		{"-code", "1", "-shard", "9/2"},
		{"-code", "1", "-start-at", "tomorrow"},
		{"-code", "1", "-urls", " , "},
		{"-nope"},
	} {
		if _, err := parseFlags(bad, getenv, &stderr); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	if ts, err := parseStartAt("2026-12-03T10:00:00Z"); err != nil || ts.Year() != 2026 {
		t.Fatal(ts, err)
	}
	if ts, err := parseStartAt(""); err != nil || !ts.IsZero() {
		t.Fatal(ts, err)
	}
}

const sampleMetrics = `# HELP plenum_live_subscribers Open realtime streams.
# TYPE plenum_live_subscribers gauge
plenum_live_subscribers 120
plenum_streams_open 125
plenum_cluster_proxied_requests_total{outcome="ok"} 40
plenum_cluster_proxied_requests_total{outcome="error"} 2
plenum_http_request_duration_seconds_bucket{route="x",le="0.1"} 5
plenum_http_requests_total{route="a",code="200"} 10
plenum_http_requests_total{route="b",code="{weird}"} 5
plenum_unrelated 7
plenum_live_dropped_frames_total notanumber
plenum_live_broadcasts_total
plenum_cluster_leases{broken 1
`

func TestParseMetrics(t *testing.T) {
	m, err := parseMetrics(strings.NewReader(sampleMetrics))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"plenum_live_subscribers": 120, "plenum_streams_open": 125,
		"plenum_cluster_proxied_requests_total": 42, "plenum_http_requests_total": 15}
	if len(m) != len(want) {
		t.Fatal(m)
	}
	for k, v := range want {
		if m[k] != v {
			t.Fatal(k, m[k])
		}
	}
	if !gaugeMetric("plenum_streams_open") || gaugeMetric("plenum_live_responses_total") {
		t.Fatal("gauge naming")
	}
}

func TestScraper_PeaksAndDeltas(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		calls++
		streams := []int{10, 500, 20}[min(calls-1, 2)]
		w.Write([]byte("plenum_streams_open " + itoa(streams) + "\nplenum_live_responses_total " + itoa(calls*100) + "\n"))
	}))
	defer srv.Close()
	s := newScraper([]string{srv.URL}, "tok")
	ctx := context.Background()
	s.scrape(ctx, "before")
	s.scrape(ctx, "during")
	s.scrape(ctx, "after")
	n := s.result(srv.URL)
	if n.Peak["plenum_streams_open"] != 500 || n.Delta["plenum_live_responses_total"] != 200 || n.Errors != 0 {
		t.Fatalf("%+v", n)
	}
	bad := newScraper([]string{srv.URL, "http://127.0.0.1:1"}, "wrong")
	bad.scrape(ctx, "before")
	if bad.result(srv.URL).Errors != 1 || bad.result("http://127.0.0.1:1").Errors != 1 {
		t.Fatal("errors not counted")
	}
	short, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	s.run(short, 10*time.Millisecond) // returns when the context ends
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func shardSummary(t *testing.T, sh string, node string, votes int64, propUS ...float64) *summary {
	t.Helper()
	s := &summary{Version: 1, Shards: []string{sh}, Code: "123456", Transport: "sse", Total: 100,
		Started: time.Unix(1000, 0), Seconds: 60, Errors: map[string]int64{"vote_409": 1, "stream_net": 0},
		Accepted: map[string]int64{"a/0": votes, "b/0": votes}}
	n := &nodeSummary{URL: node, Errors: map[string]int64{"stream_net": 1}}
	n.Counters = counters{Participants: 50, Joined: 50, Requests: 1000, VotesSent: 2 * votes, VotesAccepted: 2 * votes, StreamsPeak: 50}
	for _, us := range propUS {
		n.Latency.Propagation.addUS(us)
		n.Latency.VoteRTT.addUS(us)
	}
	s.Counters.merge(&n.Counters)
	s.Latency.merge(&n.Latency)
	s.Nodes = []*nodeSummary{n}
	s.Generators = []generatorStats{{Host: sh, CPUs: 4}}
	return s
}

func TestMergeSummaries(t *testing.T) {
	a := shardSummary(t, "0/2", "http://n1", 50, 100e3, 200e3)
	a.Tally = tally{Checked: true, Server: map[string]int64{"a/0": 100, "b/0": 99}}
	a.Nodes[0].Server = &nodeServer{Peak: map[string]float64{"plenum_streams_open": 50}}
	a.Label, a.Presentation = "lab", "pres"
	b := shardSummary(t, "1/2", "http://n1", 50, 300e3)
	b.Nodes = append(b.Nodes, &nodeSummary{URL: "http://n2", Errors: map[string]int64{}})
	b.Started = time.Unix(900, 0)
	b.Tally.Error = "ignored once checked"
	m, err := mergeSummaries([]*summary{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if m.Counters.Joined != 100 || m.Latency.Propagation.n() != 3 || len(m.Nodes) != 2 || m.Nodes[0].Counters.Joined != 100 ||
		m.Nodes[0].Server == nil || m.Errors["vote_409"] != 2 || m.Accepted["a/0"] != 100 || len(m.Generators) != 2 ||
		!m.Started.Equal(time.Unix(900, 0)) || m.Label != "lab" || m.Presentation != "pres" || strings.Join(m.Shards, ",") != "0/2,1/2" {
		t.Fatalf("%+v", m)
	}
	if !m.Tally.Checked || m.Tally.Lost != 1 || m.Tally.Extra != 0 || m.Tally.Error != "" {
		t.Fatalf("tally %+v", m.Tally)
	}
	if _, err := mergeSummaries(nil); err == nil {
		t.Fatal("empty merge")
	}
	if _, err := mergeSummaries([]*summary{a, a}); err == nil {
		t.Fatal("duplicate shard accepted")
	}
	c := shardSummary(t, "1/2", "http://n1", 1)
	c.Code = "999999"
	if _, err := mergeSummaries([]*summary{a, c}); err == nil {
		t.Fatal("different codes merged")
	}
	if lost, extra := compareTally(map[string]int64{"x": 5, "y": 1}, map[string]int64{"x": 4, "z": 2}); lost != 2 || extra != 2 {
		t.Fatal(lost, extra)
	}
	if errorTotal(map[string]int64{"vote_409": 10, "join_503": 2, "ws_net": 1}) != 3 {
		t.Fatal("expected errors are excluded")
	}
}

func TestCriteria(t *testing.T) {
	cr := criteria{enabled: true, p95Propagation: time.Second, p99VoteRTT: 2 * time.Second, maxErrorRate: 0.001, minJoined: 1}
	s := shardSummary(t, "0/1", "http://n1", 50, 100e3, 200e3)
	s.Total = 50
	s.Errors = map[string]int64{"vote_409": 7}
	if !cr.evaluate(s) || !*s.Pass {
		t.Fatalf("%+v", s.Criteria)
	}
	// The unchecked tally is reported as skipped, not failed.
	skipped := 0
	for _, c := range s.Criteria {
		if c.Skip {
			skipped++
		}
	}
	if skipped != 1 {
		t.Fatal(s.Criteria)
	}
	s.Tally = tally{Checked: true, Lost: 1}
	if cr.evaluate(s) {
		t.Fatal("lost vote passed")
	}
	s.Tally = tally{}
	s.Latency.Propagation.addUS(5e6)
	s.Latency.Propagation.addUS(5e6)
	if cr.evaluate(s) {
		t.Fatal("slow propagation passed")
	}
	s = shardSummary(t, "0/1", "http://n1", 50, 1e3)
	s.Total = 50
	s.Errors = map[string]int64{"stream_net": 2}
	if cr.evaluate(s) {
		t.Fatal("error rate 0.2% passed")
	}
	s = shardSummary(t, "0/1", "http://n1", 50)
	s.Counters.Joined = 99
	s.Counters.VoteRTTMissing = 1
	if cr.evaluate(s) {
		t.Fatal("missing joins passed")
	}
	var out bytes.Buffer
	printReport(&out, s)
	for _, want := range []string{"FAIL", "verdict: FAIL", "node http://n1", "generator 0/1"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("report lacks %q:\n%s", want, out.String())
		}
	}
}

func TestReport_TallyAndServerLines(t *testing.T) {
	s := shardSummary(t, "1/3", "http://n1", 5, 1e3)
	s.Tally = tally{Checked: true}
	s.Nodes[0].Server = &nodeServer{Peak: map[string]float64{"plenum_streams_open": 5, "plenum_zero": 0}, Delta: map[string]float64{}}
	var out bytes.Buffer
	printReport(&out, s)
	if !strings.Contains(out.String(), "merge all shards") || !strings.Contains(out.String(), "streams_open=5") || !strings.Contains(out.String(), "server delta  -") {
		t.Fatal(out.String())
	}
	s.Shards = []string{"0/1"}
	s.Tally = tally{Error: "403"}
	s.Errors = nil
	s.Seconds = 0
	out.Reset()
	printReport(&out, s)
	if !strings.Contains(out.String(), "not checked: 403") || !strings.Contains(out.String(), "errors            none") {
		t.Fatal(out.String())
	}
}

func TestMergeMain_FilesAndLogs(t *testing.T) {
	dir := t.TempDir()
	a := shardSummary(t, "0/2", "http://n1", 10, 1e3)
	b := shardSummary(t, "1/2", "http://n2", 10, 2e3)
	if err := writeJSON(filepath.Join(dir, "a.json"), a); err != nil {
		t.Fatal(err)
	}
	line, _ := json.Marshal(b)
	logText := "starting\n2026-12-03T10:00:00Z " + jsonLinePrefix + string(line) + "\ndone\n"
	if err := os.WriteFile(filepath.Join(dir, "b.log"), []byte(logText), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	out := filepath.Join(dir, "merged.json")
	if code := mergeMain([]string{"-json", out, filepath.Join(dir, "a.json"), filepath.Join(dir, "b.log")}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, stdout.String(), stderr.String())
	}
	got, err := readSummaries([]string{out})
	if err != nil || len(got) != 1 || got[0].Counters.Joined != 100 || len(got[0].Nodes) != 2 || got[0].Pass == nil || !*got[0].Pass {
		t.Fatalf("%v %+v", err, got)
	}
	// Failing criteria exit with 3; -criteria=false only merges.
	if code := mergeMain([]string{"-max-p99-vote-rtt", "1us", filepath.Join(dir, "a.json"), filepath.Join(dir, "b.log")}, &stdout, &stderr); code != 3 {
		t.Fatal(code)
	}
	if code := mergeMain([]string{"-criteria=false", "-max-p99-vote-rtt", "1us", filepath.Join(dir, "a.json"), filepath.Join(dir, "b.log")}, &stdout, &stderr); code != 0 {
		t.Fatal(code)
	}
	for _, args := range [][]string{{}, {"-bogus"}, {filepath.Join(dir, "missing.json")}, {filepath.Join(dir, "a.json"), filepath.Join(dir, "a.json")}} {
		if code := mergeMain(args, &stdout, &stderr); code == 0 {
			t.Fatalf("%v: exit 0", args)
		}
	}
	if code := mergeMain([]string{"-h"}, &stdout, &stderr); code != 0 {
		t.Fatal("help")
	}
	if code := mergeMain([]string{"-json", filepath.Join(dir, "no", "such", "dir.json"), filepath.Join(dir, "a.json")}, &stdout, &stderr); code != 1 {
		t.Fatal("unwritable output")
	}
	for _, bad := range []string{"no summary here\n", "{broken", jsonLinePrefix + "{broken\n"} {
		if _, err := parseSummaries([]byte(bad)); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestParticipant_VoteRoundTripBookkeeping(t *testing.T) {
	n := &liveNode{url: "http://n"}
	r := &runner{c: &cfg{advance: 8 * time.Second, duration: time.Minute}, marks: &marks{at: map[string]time.Time{}}}
	p := &participant{r: r, node: n, seen: map[string]bool{}}
	t0 := time.Now()
	p.waiters = []waiter{{version: 5, start: t0, at: t0}, {version: 9, start: t0, at: t0}, {version: 12, start: t0, at: t0.Add(time.Hour)}}
	p.onVersion(6, t0.Add(100*time.Millisecond))
	if n.lat.VoteRTT.n() != 1 || len(p.waiters) != 2 {
		t.Fatal(n.lat.VoteRTT.n(), p.waiters)
	}
	p.onVersion(4, t0) // out of order
	if n.stale.Load() != 1 || p.maxVersion != 6 {
		t.Fatal("stale frame")
	}
	// At the end: the old waiter is missing, the fresh one is not counted.
	p.finish(t0.Add(10 * time.Second))
	if n.voteRTTMissing.Load() != 1 || p.waiters != nil {
		t.Fatal(n.voteRTTMissing.Load())
	}

	// Slide propagation: only live changes after the first frame count.
	r.marks.set("s2", time.Now().Add(-50*time.Millisecond))
	p.firstAfterConnect = true
	p.handle([]byte(`{"type":"state","version":20,"active":true,"slide":{"id":"s1","type":"content"}}`))
	p.handle([]byte(`{"type":"state","version":21,"active":true,"locked":true,"slide":{"id":"s2","type":"content"}}`))
	p.handle([]byte(`{"type":"ping"}`))
	p.handle([]byte(`not json`))
	if n.lat.Propagation.n() != 1 || n.frames.Load() != 4 || p.lastSlide != "s2" {
		t.Fatal(n.lat.Propagation.n(), n.frames.Load(), p.lastSlide)
	}
	if q := n.lat.Propagation.quantile(1); q < 50e3 || q > 5e6 {
		t.Fatal(q)
	}
	n.streamUp()
	n.streamUp()
	n.streams.Add(-1)
	n.streamUp()
	if c := n.counters(); c.StreamsPeak != 2 || c.Frames != 4 {
		t.Fatalf("%+v", c)
	}
}

// Regression: slides wrap around, so a frame that beat the presenter's
// control response used to be measured against the previous visit of the
// same slide (one full cycle, ~41 s in a 15 000-participant run).
func TestMarks_FrameBeforeControlResponse(t *testing.T) {
	m := &marks{at: map[string]time.Time{}}
	t0 := time.Now()
	m.set("s1", t0)
	if d, ok := m.propagation("s1", t0.Add(80*time.Millisecond)); !ok || d != 80*time.Millisecond {
		t.Fatal(d, ok)
	}
	if _, ok := m.propagation("s9", t0); ok {
		t.Fatal("unknown slide measured")
	}
	if _, ok := m.propagation("s1", t0.Add(-time.Second)); ok {
		t.Fatal("frame before the mark measured")
	}
	// Next cycle: the control for s1 is in flight when its frame arrives.
	t1 := t0.Add(40 * time.Second)
	m.begin(t1)
	if d, ok := m.propagation("s1", t1.Add(5*time.Millisecond)); !ok || d != 0 {
		t.Fatalf("early frame: %v %v", d, ok)
	}
	if d, ok := m.propagation("s2", t1.Add(5*time.Millisecond)); !ok || d != 0 {
		t.Fatalf("early frame of a new slide: %v %v", d, ok)
	}
	m.set("s1", t1.Add(10*time.Millisecond))
	if d, ok := m.propagation("s1", t1.Add(30*time.Millisecond)); !ok || d != 20*time.Millisecond {
		t.Fatal(d, ok)
	}
	m.begin(t1.Add(time.Second))
	m.set("", time.Time{}) // failed control: nothing in flight any more
	if _, ok := m.propagation("s3", t1.Add(2*time.Second)); ok {
		t.Fatal("failed control left a request in flight")
	}
}

func TestAnswer_AllTypes(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	opts := []option{{ID: "a"}, {ID: "b"}}
	for _, s := range []slide{
		{Type: "multiple_choice", Options: opts}, {Type: "quiz", Options: opts}, {Type: "ranking", Options: opts},
		{Type: "scale", Options: opts, ScaleMin: 1, ScaleMax: 5}, {Type: "word_cloud"}, {Type: "open_text"},
	} {
		if answer(&s, r) == nil {
			t.Fatal(s.Type)
		}
	}
	for _, s := range []slide{{Type: "multiple_choice"}, {Type: "content"}} {
		if answer(&s, r) != nil {
			t.Fatal(s.Type)
		}
	}
	resp := &http.Response{Header: http.Header{"Retry-After": {"3"}}}
	if retryAfter(resp) != 3*time.Second || retryAfter(&http.Response{Header: http.Header{}}) != time.Second {
		t.Fatal("Retry-After")
	}
	for i := 0; i < 100; i++ {
		if d := advanceJitter(time.Second, r); d < 900*time.Millisecond || d > 1100*time.Millisecond {
			t.Fatal(d)
		}
	}
	if advanceJitter(2, r) != 2 {
		t.Fatal("tiny durations are kept")
	}
	if k := newKey(); len(k) < 16 || len(k) > 64 || k == newKey() {
		t.Fatal(k)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if sleepCtx(ctx, time.Hour) || !sleepCtx(context.Background(), time.Millisecond) {
		t.Fatal("sleepCtx")
	}
}
