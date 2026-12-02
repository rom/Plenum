package metrics

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestRegistry_Exposition(t *testing.T) {
	r := New()
	r.Add("req_total", "Requests.", 1, "route", "/a", "code", "200")
	r.Add("req_total", "Requests.", 2, "route", "/a", "code", "200")
	r.Add("req_total", "Requests.", 1, "route", "/b\"\n\\", "code", "500")
	r.Set("temp", "Temperature.", 21.5)
	r.Set("temp", "Temperature.", 22)
	r.Observe("lat_seconds", "Latency.", 0.003, "route", "/a")
	r.Observe("lat_seconds", "Latency.", 0.2, "route", "/a")
	r.Observe("lat_seconds", "Latency.", 100, "route", "/a")
	calls := 0
	r.Collect(func(emit func(string, string, string, float64, ...string)) {
		calls++
		emit("collected", "Collected.", "gauge", 7)
	})
	var buf bytes.Buffer
	if err := r.Write(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"# HELP req_total Requests.\n# TYPE req_total counter\n",
		`req_total{route="/a",code="200"} 3`,
		`req_total{route="/b\"\n\\",code="500"} 1`,
		"temp 22\n",
		`lat_seconds_bucket{route="/a",le="0.005"} 1`,
		`lat_seconds_bucket{route="/a",le="0.25"} 2`,
		`lat_seconds_bucket{route="/a",le="+Inf"} 3`,
		`lat_seconds_count{route="/a"} 3`,
		"lat_seconds_sum{route=\"/a\"} 100.203",
		"# TYPE collected gauge\ncollected 7\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	// Families are sorted; collected values do not accumulate.
	if strings.Index(out, "collected") > strings.Index(out, "lat_seconds") {
		t.Error("not sorted")
	}
	buf.Reset()
	r.Write(&buf)
	if strings.Count(buf.String(), "collected 7") != 1 || calls != 2 {
		t.Fatal("collector accumulated")
	}
}

func TestNum(t *testing.T) {
	if num(1.5) != "1.5" || num(3) != "3" {
		t.Fatal(num(1.5))
	}
}

type failW struct{ n int }

func (f *failW) Write(p []byte) (int, error) {
	if f.n <= 0 {
		return 0, errors.New("broken pipe")
	}
	f.n--
	return len(p), nil
}

func TestWrite_Resilience(t *testing.T) {
	r := New()
	r.Add("a", "A.", 1)
	r.Observe("h", "H.", 1)
	for i := 0; i < 20; i++ {
		_ = r.Write(&failW{n: i}) // must not panic
	}
	if err := r.Write(&failW{}); err == nil {
		t.Fatal("error not propagated")
	}
	r2 := New()
	r2.Observe("h", "H.", 1)
	if err := r2.Write(&failW{n: 1}); err == nil {
		t.Fatal("histogram header error")
	}
	r3 := New()
	r3.Add("a", "A.", 1)
	if err := r3.Write(&failW{n: 1}); err == nil {
		t.Fatal("series error")
	}
	r4 := New()
	r4.Observe("h", "H.", 1)
	if err := r4.Write(&failW{n: 1 + len(DefaultBuckets) + 2}); err == nil {
		t.Fatal("count error")
	}
}

func TestRegistry_Concurrency(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				r.Add("c", "C.", 1, "k", "v")
				r.Observe("h", "H.", 0.01)
				r.Set("g", "G.", float64(j))
			}
		}()
	}
	for i := 0; i < 10; i++ {
		var buf bytes.Buffer
		r.Write(&buf)
	}
	wg.Wait()
	var buf bytes.Buffer
	r.Write(&buf)
	if !strings.Contains(buf.String(), `c{k="v"} 8000`) {
		t.Fatal("lost increments")
	}
}
