// Package ratelimit provides keyed token-bucket rate limiting with bounded
// memory, used to protect anonymous endpoints from scripted abuse.
//
// A Limiter keeps its buckets in memory by default. Limiters made by a
// Shared keep them in Redis instead, so several nodes behind one load
// balancer share one budget per key; they fall back to their in-memory
// buckets while Redis is unreachable (see Shared).
package ratelimit

import (
	"hash/fnv"
	"sync"
	"time"
)

const shards = 64

// Limiter limits events per key. Each key gets a bucket of Burst tokens
// refilled at Rate tokens per second. It is safe for concurrent use.
type Limiter struct {
	rate    float64
	burst   float64
	maxKeys int
	now     func() time.Time
	shards  [shards]shard
	// shared and name are set for limiters made by Shared.New.
	shared *Shared
	name   string
}

type shard struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

// New creates a limiter allowing perMinute events per key on average with a
// burst of burst events. maxKeys bounds memory; when a shard is full the
// least useful (full) buckets are evicted.
func New(perMinute float64, burst int, maxKeys int) *Limiter {
	if burst < 1 {
		burst = 1
	}
	if maxKeys < shards {
		maxKeys = shards
	}
	l := &Limiter{rate: perMinute / 60, burst: float64(burst), maxKeys: maxKeys, now: time.Now}
	for i := range l.shards {
		l.shards[i].buckets = map[string]*bucket{}
	}
	return l
}

// SetClock replaces the time source (tests). Shared limiters use it only
// for their local fallback buckets; Redis uses its own clock.
func (l *Limiter) SetClock(now func() time.Time) { l.now = now }

func (l *Limiter) shard(key string) *shard {
	h := fnv.New32a()
	h.Write([]byte(key))
	return &l.shards[h.Sum32()%shards]
}

// Allow consumes one token for key and reports whether the event is allowed.
func (l *Limiter) Allow(key string) bool { return l.AllowN(key, 1) }

// AllowN consumes n tokens.
func (l *Limiter) AllowN(key string, n float64) bool {
	if l == nil {
		return true
	}
	if l.shared != nil {
		if ok, err := l.shared.take(l.name, key, l.rate, l.burst, n); err == nil {
			return ok
		}
	}
	now := l.now()
	sh := l.shard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	b, ok := sh.buckets[key]
	if !ok {
		if len(sh.buckets) >= l.maxKeys/shards {
			l.evict(sh, now)
		}
		b = &bucket{tokens: l.burst, last: now}
		sh.buckets[key] = b
	}
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.rate
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}
	if b.tokens < n {
		return false
	}
	b.tokens -= n
	return true
}

// Exhausted reports whether key has less than one token left, without
// consuming anything. Unknown keys are never exhausted.
func (l *Limiter) Exhausted(key string) bool {
	if l == nil {
		return false
	}
	if l.shared != nil {
		if ex, err := l.shared.exhausted(l.name, key, l.rate); err == nil {
			return ex
		}
	}
	now := l.now()
	sh := l.shard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	b, ok := sh.buckets[key]
	if !ok {
		return false
	}
	tokens := b.tokens
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		tokens += elapsed * l.rate
	}
	return tokens < 1
}

// evict removes buckets that have refilled completely (they carry no state)
// and, if that is not enough, an arbitrary half of the shard. Caller holds
// sh.mu.
func (l *Limiter) evict(sh *shard, now time.Time) {
	for k, b := range sh.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(sh.buckets, k)
		}
	}
	if len(sh.buckets) < l.maxKeys/shards {
		return
	}
	i := 0
	for k := range sh.buckets {
		if i%2 == 0 {
			delete(sh.buckets, k)
		}
		i++
	}
}

// Len returns the number of keys tracked in memory (for a shared limiter:
// the keys that were limited locally while Redis was unreachable).
func (l *Limiter) Len() int {
	n := 0
	for i := range l.shards {
		l.shards[i].mu.Lock()
		n += len(l.shards[i].buckets)
		l.shards[i].mu.Unlock()
	}
	return n
}
