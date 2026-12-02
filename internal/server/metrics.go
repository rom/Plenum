package server

import (
	"fmt"
	"io"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// httpMetrics collects request counters and latency histograms and renders
// them in the Prometheus text exposition format (no external dependency).
type httpMetrics struct {
	mu       sync.Mutex
	requests map[string]uint64   // method|route|code
	buckets  map[string][]uint64 // route -> cumulative counts per bound
	sums     map[string]float64
	counts   map[string]uint64
}

var latencyBounds = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

func newHTTPMetrics() *httpMetrics {
	return &httpMetrics{requests: map[string]uint64{}, buckets: map[string][]uint64{}, sums: map[string]float64{}, counts: map[string]uint64{}}
}

func (m *httpMetrics) observe(method, route string, status int, d time.Duration) {
	if m == nil {
		return
	}
	if status == 0 {
		status = 200
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[method+"|"+route+"|"+strconv.Itoa(status)]++
	b := m.buckets[route]
	if b == nil {
		b = make([]uint64, len(latencyBounds))
		m.buckets[route] = b
	}
	sec := d.Seconds()
	for i, ub := range latencyBounds {
		if sec <= ub {
			b[i]++
		}
	}
	m.sums[route] += sec
	m.counts[route]++
}

func promEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

func (m *httpMetrics) write(w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fmt.Fprintln(w, "# HELP plenum_http_requests_total HTTP requests by method, route and status.")
	fmt.Fprintln(w, "# TYPE plenum_http_requests_total counter")
	keys := make([]string, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p := strings.SplitN(k, "|", 3)
		fmt.Fprintf(w, "plenum_http_requests_total{method=%q,route=\"%s\",code=%q} %d\n", p[0], promEscape(p[1]), p[2], m.requests[k])
	}
	fmt.Fprintln(w, "# HELP plenum_http_request_duration_seconds HTTP latency by route.")
	fmt.Fprintln(w, "# TYPE plenum_http_request_duration_seconds histogram")
	routes := make([]string, 0, len(m.buckets))
	for r := range m.buckets {
		routes = append(routes, r)
	}
	sort.Strings(routes)
	for _, r := range routes {
		er := promEscape(r)
		for i, ub := range latencyBounds {
			fmt.Fprintf(w, "plenum_http_request_duration_seconds_bucket{route=\"%s\",le=\"%g\"} %d\n", er, ub, m.buckets[r][i])
		}
		fmt.Fprintf(w, "plenum_http_request_duration_seconds_bucket{route=\"%s\",le=\"+Inf\"} %d\n", er, m.counts[r])
		fmt.Fprintf(w, "plenum_http_request_duration_seconds_sum{route=\"%s\"} %g\n", er, m.sums[r])
		fmt.Fprintf(w, "plenum_http_request_duration_seconds_count{route=\"%s\"} %d\n", er, m.counts[r])
	}
}

func writeGauge(w io.Writer, name, help string, v any) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %v\n", name, help, name, name, v)
}

func writeCounter(w io.Writer, name, help string, v any) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n%s %v\n", name, help, name, name, v)
}

func runtimeStats() map[string]any {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return map[string]any{
		"goroutines": runtime.NumGoroutine(),
		"heap_alloc": ms.HeapAlloc,
		"heap_sys":   ms.HeapSys,
		"gc_cycles":  ms.NumGC,
		"go_version": runtime.Version(),
		"num_cpu":    runtime.NumCPU(),
	}
}
