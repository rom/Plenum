package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type cfg struct {
	base         string   // presenter node (first of urls unless -presenter-url)
	urls         []string // participant nodes
	metricsURLs  []string
	metricsToken string
	code         string
	participants int // total over all shards
	shard        shard
	ramp         time.Duration
	voteDelay    time.Duration
	duration     time.Duration
	adminEmail   string
	adminPass    string
	presID       string
	advance      time.Duration
	transport    string // sse, ws, mixed
	joinNode     string // same, next, random
	voteNode     string // same, next, random
	drive        bool   // this process advances slides
	scrape       bool   // this process reads /metrics of every node
	scrapeEvery  time.Duration
	settle       time.Duration
	startAt      time.Time
	jsonOut      string
	jsonStdout   bool
	label        string
	criteria     criteria
}

// shard is "this process runs slice Index of Count".
type shard struct{ Index, Count int }

func (s shard) String() string { return fmt.Sprintf("%d/%d", s.Index, s.Count) }

// parseShard reads "i/n". An index of "env" (or empty) is taken from
// JOB_COMPLETION_INDEX, which Kubernetes sets in Indexed Jobs.
func parseShard(v string, getenv func(string) string) (shard, error) {
	if v == "" {
		return shard{0, 1}, nil
	}
	is, ns, ok := strings.Cut(v, "/")
	if !ok {
		return shard{}, fmt.Errorf("-shard %q: want i/n", v)
	}
	if is == "" || is == "env" {
		is = getenv("JOB_COMPLETION_INDEX")
		if is == "" {
			return shard{}, errors.New("-shard env/n: JOB_COMPLETION_INDEX is not set")
		}
	}
	i, err1 := strconv.Atoi(strings.TrimSpace(is))
	n, err2 := strconv.Atoi(strings.TrimSpace(ns))
	if err1 != nil || err2 != nil || n < 1 || i < 0 || i >= n {
		return shard{}, fmt.Errorf("-shard %q: want 0 <= i < n", v)
	}
	return shard{i, n}, nil
}

// span returns the half-open range [lo, hi) of global participant indexes
// this shard runs. Shards get contiguous blocks whose sizes differ by at
// most one, so with node = index mod nodes every shard covers every node.
func (s shard) span(total int) (lo, hi int) {
	lo = total * s.Index / s.Count
	hi = total * (s.Index + 1) / s.Count
	return lo, hi
}

// splitList splits a comma-separated list, trimming blanks and trailing
// slashes.
func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimRight(strings.TrimSpace(p), "/")
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// resolver looks up host addresses (net.DefaultResolver in production).
type resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// expandURLs replaces each "dns+http://name:port" entry by one URL per
// address the name resolves to (a Kubernetes headless Service lists every
// ready pod), sorted so all shards see the same order. Other entries are
// kept; duplicates are dropped.
func expandURLs(ctx context.Context, r resolver, in []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, raw := range in {
		rest, ok := strings.CutPrefix(raw, "dns+")
		if !ok {
			if _, err := url.Parse(raw); err != nil {
				return nil, err
			}
			add(raw)
			continue
		}
		u, err := url.Parse(rest)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("bad URL %q", raw)
		}
		addrs, err := r.LookupHost(ctx, u.Hostname())
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", u.Hostname(), err)
		}
		if len(addrs) == 0 {
			return nil, fmt.Errorf("resolve %s: no addresses", u.Hostname())
		}
		sort.Strings(addrs)
		for _, a := range addrs {
			v := *u
			if p := u.Port(); p != "" {
				v.Host = net.JoinHostPort(a, p)
			} else {
				v.Host = a
				if strings.Contains(a, ":") {
					v.Host = "[" + a + "]"
				}
			}
			add(strings.TrimRight(v.String(), "/"))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no URLs")
	}
	return out, nil
}

// streamNode is the node participant g streams from: round robin.
func streamNode(g, nodes int) int { return g % nodes }

// pickNode chooses the node for a join or a vote relative to the stream
// node: "same", "next" (always another node when there are several) or
// "random".
func pickNode(policy string, stream, nodes int, r *rand.Rand) int {
	switch policy {
	case "next":
		return (stream + 1) % nodes
	case "random":
		return r.IntN(nodes)
	}
	return stream
}

// transportFor picks SSE or WebSocket for participant g.
func transportFor(mode string, g int) string {
	switch mode {
	case "ws":
		return "ws"
	case "mixed":
		if g%2 == 1 {
			return "ws"
		}
	}
	return "sse"
}

func oneOf(name, v string, allowed ...string) error {
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return fmt.Errorf("-%s %q: want one of %s", name, v, strings.Join(allowed, ", "))
}

// parseStartAt accepts RFC 3339 or Unix seconds; empty means now.
func parseStartAt(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.Unix(n, 0), nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("-start-at %q: want RFC 3339 or Unix seconds", v)
	}
	return t, nil
}

// parseFlags parses the run flags (everything except the merge
// subcommand).
func parseFlags(args []string, getenv func(string) string, stderr io.Writer) (*cfg, error) {
	var c cfg
	fs := flag.NewFlagSet("plenum-loadtest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	base := fs.String("url", "http://localhost:8080", "Plenum base URL (single node)")
	urls := fs.String("urls", "", "comma-separated node base URLs; participants are spread round robin. dns+http://name:port expands to every address of name (headless Service)")
	presURL := fs.String("presenter-url", "", "node the presenter drives (default: first of -urls)")
	metricsURLs := fs.String("metrics-urls", "", "nodes whose /metrics are read (default: -urls; dns+ works too)")
	fs.StringVar(&c.code, "code", "", "join code of a running presentation (required)")
	fs.IntVar(&c.participants, "participants", 500, "number of simulated participants (in total, over all shards)")
	shardFlag := fs.String("shard", "", "run slice i of n of the participants: i/n (i = env: JOB_COMPLETION_INDEX)")
	fs.DurationVar(&c.ramp, "ramp", 10*time.Second, "spread joins over this duration")
	fs.DurationVar(&c.voteDelay, "vote-delay", 3*time.Second, "random delay (0..d) before voting on a new question")
	fs.DurationVar(&c.duration, "duration", time.Minute, "test duration after ramp-up")
	fs.StringVar(&c.adminEmail, "admin-email", "", "optional: presenter login to advance slides and verify the tally (password in PLENUM_PASSWORD)")
	fs.StringVar(&c.presID, "presentation", "", "presentation id to drive (with -admin-email)")
	fs.DurationVar(&c.advance, "advance", 8*time.Second, "advance to the next slide this often (with -admin-email)")
	fs.StringVar(&c.transport, "transport", "sse", "participant stream transport: sse, ws or mixed (alternating)")
	fs.StringVar(&c.joinNode, "join-node", "same", "where participants join, relative to their stream node: same, next or random")
	fs.StringVar(&c.voteNode, "vote-node", "same", "where participants vote, relative to their stream node: same, next or random")
	drive := fs.String("drive", "auto", "advance slides from this process: auto (shard 0 with -admin-email), true or false")
	scrape := fs.String("scrape", "auto", "read every node's /metrics before, during and after: auto (shard 0), true or false")
	fs.DurationVar(&c.scrapeEvery, "scrape-every", 5*time.Second, "how often to read /metrics during the run (peaks)")
	fs.DurationVar(&c.settle, "settle", 3*time.Second, "wait this long after the run before reading the final tally and metrics")
	startAt := fs.String("start-at", "", "start at this time (RFC 3339 or Unix seconds), so shards begin together")
	fs.StringVar(&c.jsonOut, "json", "", "write the machine-readable summary to this file")
	fs.BoolVar(&c.jsonStdout, "json-stdout", false, "also print the summary as one line \""+jsonLinePrefix+"{...}\" (for kubectl logs)")
	fs.StringVar(&c.label, "label", "", "free-form label stored in the summary (setup description)")
	c.criteria.register(fs)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	c.adminPass = getenv("PLENUM_PASSWORD")
	c.metricsToken = getenv("PLENUM_METRICS_TOKEN")
	list := *urls
	if list == "" {
		list = *base
	}
	c.urls = splitList(list)
	if *metricsURLs != "" {
		c.metricsURLs = splitList(*metricsURLs)
	}
	c.base = strings.TrimRight(*presURL, "/")
	var err error
	if c.shard, err = parseShard(*shardFlag, getenv); err != nil {
		return nil, err
	}
	if c.startAt, err = parseStartAt(*startAt); err != nil {
		return nil, err
	}
	if c.code == "" || c.participants < 1 {
		return nil, errors.New("usage: plenum-loadtest -code 123456 [-participants N] [-urls a,b,c] (see -h)")
	}
	if len(c.urls) == 0 {
		return nil, errors.New("-urls: no URLs")
	}
	for _, e := range []error{
		oneOf("transport", c.transport, "sse", "ws", "mixed"),
		oneOf("join-node", c.joinNode, "same", "next", "random"),
		oneOf("vote-node", c.voteNode, "same", "next", "random"),
		oneOf("drive", *drive, "auto", "true", "false"),
		oneOf("scrape", *scrape, "auto", "true", "false"),
	} {
		if e != nil {
			return nil, e
		}
	}
	c.drive = *drive == "true" || (*drive == "auto" && c.shard.Index == 0)
	c.drive = c.drive && c.adminEmail != "" && c.presID != ""
	c.scrape = *scrape == "true" || (*scrape == "auto" && c.shard.Index == 0)
	return &c, nil
}
