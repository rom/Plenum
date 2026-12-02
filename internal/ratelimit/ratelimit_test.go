package ratelimit

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

func TestLimiter_Burst(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	l := New(60, 3, 1000) // 1/s, burst 3
	l.SetClock(c.now)
	for i := 0; i < 3; i++ {
		if !l.Allow("ip") {
			t.Fatalf("burst %d denied", i)
		}
	}
	if l.Allow("ip") {
		t.Fatal("over burst allowed")
	}
	if !l.Allow("other") {
		t.Fatal("keys not independent")
	}
	c.add(time.Second)
	if !l.Allow("ip") || l.Allow("ip") {
		t.Fatal("refill one token per second")
	}
	c.add(time.Hour)
	for i := 0; i < 3; i++ {
		if !l.Allow("ip") {
			t.Fatal("refill capped at burst")
		}
	}
	if l.Allow("ip") {
		t.Fatal("burst exceeded after long idle")
	}
}

func TestLimiter_BoundaryValue(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := New(60, 0, 0) // burst clamps to 1, keys to shard count
	l.SetClock(c.now)
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("burst 1")
	}
	if l.AllowN("b", 2) {
		t.Fatal("n > burst allowed")
	}
	c.add(-time.Second) // clock going backwards must not add tokens
	if l.Allow("a") {
		t.Fatal("backwards clock refilled")
	}
	var nilL *Limiter
	if !nilL.Allow("x") {
		t.Fatal("nil limiter must allow")
	}
}

func TestLimiter_SizeResource(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := New(60, 2, 640) // 10 keys per shard
	l.SetClock(c.now)
	for i := 0; i < 100000; i++ {
		l.Allow(fmt.Sprint("k", i))
	}
	if n := l.Len(); n > 640 {
		t.Fatalf("memory not bounded: %d keys", n)
	}
	// Full (idle) buckets are evicted first.
	c.add(time.Minute)
	for i := 0; i < 1000; i++ {
		l.Allow(fmt.Sprint("z", i))
	}
	if l.Len() > 640 {
		t.Fatal("not bounded after refill")
	}
}

func TestLimiter_Concurrency(t *testing.T) {
	l := New(0.0001, 100, 10000)
	var ok atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if l.Allow("shared") {
					ok.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 100 {
		t.Fatalf("allowed %d, want exactly burst 100", ok.Load())
	}
}

func TestLimiter_Determinism(t *testing.T) {
	run := func() string {
		c := &clock{t: time.Unix(0, 0)}
		l := New(120, 5, 1000)
		l.SetClock(c.now)
		s := ""
		for i := 0; i < 40; i++ {
			if l.Allow("k") {
				s += "1"
			} else {
				s += "0"
			}
			c.add(200 * time.Millisecond)
		}
		return s
	}
	if run() != run() {
		t.Fatal("non-deterministic")
	}
}

func TestExhausted_PeekDoesNotConsume(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(60, 2, 1000)
	l.SetClock(func() time.Time { return now })
	if l.Exhausted("k") {
		t.Fatal("unknown key is not exhausted")
	}
	l.Allow("k")
	if l.Exhausted("k") || l.Exhausted("k") {
		t.Fatal("one token left; peeking must not consume it")
	}
	l.Allow("k")
	if !l.Exhausted("k") {
		t.Fatal("bucket empty")
	}
	now = now.Add(time.Second) // 60/min refills one token per second
	if l.Exhausted("k") {
		t.Fatal("refilled")
	}
	var nl *Limiter
	if nl.Exhausted("k") {
		t.Fatal("nil limiter is never exhausted")
	}
}
