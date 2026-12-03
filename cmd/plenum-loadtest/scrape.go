package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// wantedMetric selects the server metrics a cluster load test reports.
// Series with labels are summed per metric name.
func wantedMetric(name string) bool {
	for _, p := range []string{"plenum_live_", "plenum_cluster_", "plenum_ratelimit_shared_", "plenum_streams_open",
		"plenum_goroutines", "plenum_ws_rejected_total", "plenum_db_wait_count_total", "plenum_http_requests_total"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// gaugeMetric reports whether a metric is a gauge (peaks matter) rather
// than a counter (deltas matter), by Plenum's naming.
func gaugeMetric(name string) bool { return !strings.HasSuffix(name, "_total") }

// parseMetrics reads the Prometheus text format and sums the wanted series
// by metric name.
func parseMetrics(r io.Reader) (map[string]float64, error) {
	out := map[string]float64{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		name := line
		if i := strings.IndexAny(line, "{ "); i >= 0 {
			name = line[:i]
		}
		if !wantedMetric(name) || strings.HasSuffix(name, "_bucket") {
			continue
		}
		rest := line[len(name):]
		if strings.HasPrefix(rest, "{") {
			j := strings.LastIndex(rest, "}")
			if j < 0 {
				continue
			}
			rest = rest[j+1:]
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			continue
		}
		out[name] += v
	}
	return out, sc.Err()
}

// scraper reads every node's /metrics: before the run, periodically
// (gauge peaks) and after it (counter deltas).
type scraper struct {
	client *http.Client
	token  string
	mu     sync.Mutex
	nodes  map[string]*nodeServer
	urls   []string
}

func newScraper(urls []string, token string) *scraper {
	s := &scraper{client: &http.Client{Timeout: 10 * time.Second}, token: token, nodes: map[string]*nodeServer{}, urls: urls}
	for _, u := range urls {
		s.nodes[u] = &nodeServer{Peak: map[string]float64{}}
	}
	return s
}

func (s *scraper) fetch(ctx context.Context, base string) (map[string]float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/metrics", nil)
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("%s/metrics: %d", base, resp.StatusCode)
	}
	return parseMetrics(resp.Body)
}

// phase is "before", "during" or "after".
func (s *scraper) scrape(ctx context.Context, phase string) {
	var wg sync.WaitGroup
	for _, u := range s.urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m, err := s.fetch(ctx, u)
			s.mu.Lock()
			defer s.mu.Unlock()
			n := s.nodes[u]
			if err != nil {
				n.Errors++
				return
			}
			s.record(n, phase, m)
		}()
	}
	wg.Wait()
}

// record updates one node's view. Caller holds s.mu.
func (s *scraper) record(n *nodeServer, phase string, m map[string]float64) {
	for k, v := range m {
		if gaugeMetric(k) && v > n.Peak[k] {
			n.Peak[k] = v
		}
	}
	switch phase {
	case "before":
		n.Before = m
	case "after":
		n.After = m
		n.Delta = map[string]float64{}
		for k, v := range m {
			if !gaugeMetric(k) {
				n.Delta[k] = v - n.Before[k]
			}
		}
	}
}

func (s *scraper) result(u string) *nodeServer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nodes[u]
}

// run scrapes every interval until ctx ends.
func (s *scraper) run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.scrape(ctx, "during")
		}
	}
}
