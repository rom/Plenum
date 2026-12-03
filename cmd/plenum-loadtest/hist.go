package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"
)

// histGrowth is the ratio between consecutive bucket bounds: percentiles
// are exact to within 2 %, and histograms of any number of samples stay a
// few kilobytes and merge exactly (shards, nodes).
const histGrowth = 1.02

var logGrowth = math.Log(histGrowth)

// bucketOf maps a duration in microseconds to its bucket. Bucket 0 holds
// values below 1 µs; bucket i ≥ 1 holds (growth^(i-1), growth^i].
func bucketOf(us float64) int {
	if us < 1 {
		return 0
	}
	return int(math.Ceil(math.Log(us)/logGrowth-1e-9)) + 1
}

// bucketUpper is the upper bound of bucket i in microseconds.
func bucketUpper(i int) float64 {
	if i <= 0 {
		return 1
	}
	return math.Pow(histGrowth, float64(i-1))
}

// hist is a mergeable latency histogram.
type hist struct {
	mu      sync.Mutex
	count   uint64
	sumUS   float64
	minUS   float64
	maxUS   float64
	buckets map[int]uint64
}

func (h *hist) add(d time.Duration) { h.addUS(float64(d) / float64(time.Microsecond)) }

func (h *hist) addUS(us float64) {
	if us < 0 {
		us = 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.buckets == nil {
		h.buckets = map[int]uint64{}
	}
	if h.count == 0 || us < h.minUS {
		h.minUS = us
	}
	if us > h.maxUS {
		h.maxUS = us
	}
	h.count++
	h.sumUS += us
	h.buckets[bucketOf(us)]++
}

// merge adds o's samples to h.
func (h *hist) merge(o *hist) {
	if o == nil || h == o {
		return
	}
	o.mu.Lock()
	cnt, sum, mn, mx := o.count, o.sumUS, o.minUS, o.maxUS
	b := make(map[int]uint64, len(o.buckets))
	for k, v := range o.buckets {
		b[k] = v
	}
	o.mu.Unlock()
	if cnt == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.buckets == nil {
		h.buckets = map[int]uint64{}
	}
	if h.count == 0 || mn < h.minUS {
		h.minUS = mn
	}
	if mx > h.maxUS {
		h.maxUS = mx
	}
	h.count += cnt
	h.sumUS += sum
	for k, v := range b {
		h.buckets[k] += v
	}
}

// quantile returns the q-quantile (0 < q ≤ 1) in microseconds: the upper
// bound of the bucket holding the sample of rank ceil(q·n), clamped to the
// exact minimum and maximum.
func (h *hist) quantile(q float64) float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.count == 0 {
		return 0
	}
	if q >= 1 {
		return h.maxUS
	}
	rank := uint64(math.Ceil(q * float64(h.count)))
	if rank < 1 {
		rank = 1
	}
	keys := make([]int, 0, len(h.buckets))
	for k := range h.buckets {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	var seen uint64
	for _, k := range keys {
		seen += h.buckets[k]
		if seen >= rank {
			return math.Max(h.minUS, math.Min(bucketUpper(k), h.maxUS))
		}
	}
	return h.maxUS
}

func (h *hist) n() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.count
}

// histJSON is the wire form of a histogram.
type histJSON struct {
	Count   uint64            `json:"count"`
	SumUS   float64           `json:"sum_us"`
	MinUS   float64           `json:"min_us"`
	MaxUS   float64           `json:"max_us"`
	P50MS   float64           `json:"p50_ms"`
	P95MS   float64           `json:"p95_ms"`
	P99MS   float64           `json:"p99_ms"`
	MaxMS   float64           `json:"max_ms"`
	Buckets map[string]uint64 `json:"buckets,omitempty"`
}

func (h *hist) MarshalJSON() ([]byte, error) {
	p50, p95, p99 := h.quantile(0.50), h.quantile(0.95), h.quantile(0.99)
	h.mu.Lock()
	defer h.mu.Unlock()
	out := histJSON{Count: h.count, SumUS: round3(h.sumUS), MinUS: round3(h.minUS), MaxUS: round3(h.maxUS),
		P50MS: round3(p50 / 1000), P95MS: round3(p95 / 1000), P99MS: round3(p99 / 1000), MaxMS: round3(h.maxUS / 1000),
		Buckets: map[string]uint64{}}
	for k, v := range h.buckets {
		out.Buckets[strconv.Itoa(k)] = v
	}
	return json.Marshal(out)
}

func (h *hist) UnmarshalJSON(b []byte) error {
	var in histJSON
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.count, h.sumUS, h.minUS, h.maxUS = in.Count, in.SumUS, in.MinUS, in.MaxUS
	h.buckets = map[int]uint64{}
	for k, v := range in.Buckets {
		i, err := strconv.Atoi(k)
		if err != nil {
			return fmt.Errorf("histogram bucket %q: %w", k, err)
		}
		h.buckets[i] = v
	}
	return nil
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// fmtUS formats microseconds for the text report.
func fmtUS(us float64) string {
	return time.Duration(us * float64(time.Microsecond)).Round(100 * time.Microsecond).String()
}

// String is the one-line text summary.
func (h *hist) String() string {
	if h.n() == 0 {
		return "n=0"
	}
	h.mu.Lock()
	n, mx := h.count, h.maxUS
	h.mu.Unlock()
	return fmt.Sprintf("n=%d p50=%s p95=%s p99=%s max=%s", n, fmtUS(h.quantile(0.5)), fmtUS(h.quantile(0.95)),
		fmtUS(h.quantile(0.99)), fmtUS(mx))
}
