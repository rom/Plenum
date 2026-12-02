// Package metrics is a tiny, dependency-free Prometheus text exposition
// implementation covering counters, gauges and histograms with labels.
package metrics

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Registry holds metric families.
type Registry struct {
	mu       sync.Mutex
	families map[string]*family
	collects []func(emit func(name, help, typ string, value float64, labels ...string))
}

type family struct {
	name, help, typ string
	buckets         []float64
	series          map[string]*series
}

type series struct {
	labels  []string
	value   float64
	counts  []uint64
	sum     float64
	samples uint64
}

// New creates an empty registry.
func New() *Registry { return &Registry{families: map[string]*family{}} }

func (r *Registry) fam(name, help, typ string, buckets []float64) *family {
	f, ok := r.families[name]
	if !ok {
		f = &family{name: name, help: help, typ: typ, buckets: buckets, series: map[string]*series{}}
		r.families[name] = f
	}
	return f
}

func key(labels []string) string { return strings.Join(labels, "\xff") }

func (f *family) get(labels []string) *series {
	k := key(labels)
	s, ok := f.series[k]
	if !ok {
		s = &series{labels: append([]string(nil), labels...)}
		if f.typ == "histogram" {
			s.counts = make([]uint64, len(f.buckets))
		}
		f.series[k] = s
	}
	return s
}

// Add increments a counter. labels are alternating name, value pairs.
func (r *Registry) Add(name, help string, v float64, labels ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fam(name, help, "counter", nil).get(labels).value += v
}

// Set sets a gauge.
func (r *Registry) Set(name, help string, v float64, labels ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fam(name, help, "gauge", nil).get(labels).value = v
}

// DefaultBuckets are latency buckets in seconds.
var DefaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

// Observe records a histogram sample.
func (r *Registry) Observe(name, help string, v float64, labels ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.fam(name, help, "histogram", DefaultBuckets).get(labels)
	for i, b := range DefaultBuckets {
		if v <= b {
			s.counts[i]++
		}
	}
	s.sum += v
	s.samples++
}

// Collect registers a callback that emits gauge/counter values at scrape
// time (for values owned by other components).
func (r *Registry) Collect(fn func(emit func(name, help, typ string, value float64, labels ...string))) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.collects = append(r.collects, fn)
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)

func fmtLabels(labels []string, extra ...string) string {
	all := append(append([]string(nil), labels...), extra...)
	if len(all) == 0 {
		return ""
	}
	var parts []string
	for i := 0; i+1 < len(all); i += 2 {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, all[i], labelEscaper.Replace(all[i+1])))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func num(v float64) string {
	if math.IsInf(v, 1) {
		return "+Inf"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// Write renders the registry in Prometheus text format 0.0.4.
func (r *Registry) Write(w io.Writer) error {
	r.mu.Lock()
	collects := append([]func(func(string, string, string, float64, ...string)){}, r.collects...)
	r.mu.Unlock()
	// Collected values go into a scratch registry so they never accumulate.
	scratch := New()
	for _, fn := range collects {
		fn(func(name, help, typ string, value float64, labels ...string) {
			scratch.mu.Lock()
			scratch.fam(name, help, typ, nil).get(labels).value = value
			scratch.mu.Unlock()
		})
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	all := map[string]*family{}
	for k, v := range r.families {
		all[k] = v
	}
	for k, v := range scratch.families {
		all[k] = v
	}
	names := make([]string, 0, len(all))
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := all[n]
		if _, err := fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", f.name, f.help, f.name, f.typ); err != nil {
			return err
		}
		keys := make([]string, 0, len(f.series))
		for k := range f.series {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			s := f.series[k]
			if f.typ != "histogram" {
				if _, err := fmt.Fprintf(w, "%s%s %s\n", f.name, fmtLabels(s.labels), num(s.value)); err != nil {
					return err
				}
				continue
			}
			for i, b := range f.buckets {
				fmt.Fprintf(w, "%s_bucket%s %d\n", f.name, fmtLabels(s.labels, "le", num(b)), s.counts[i])
			}
			fmt.Fprintf(w, "%s_bucket%s %d\n", f.name, fmtLabels(s.labels, "le", "+Inf"), s.samples)
			fmt.Fprintf(w, "%s_sum%s %s\n", f.name, fmtLabels(s.labels), num(s.sum))
			if _, err := fmt.Fprintf(w, "%s_count%s %d\n", f.name, fmtLabels(s.labels), s.samples); err != nil {
				return err
			}
		}
	}
	return nil
}
