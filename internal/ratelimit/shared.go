package ratelimit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/redis"
)

// bucketScript is an atomic token bucket. It has the same semantics as the
// in-memory Limiter: a new bucket starts full (burst tokens), refills at
// rate tokens per second up to burst, and a request for n tokens either
// takes all of them or none. Time comes from the Redis server (TIME), so
// the nodes' clocks do not matter. The hash expires once it would have
// refilled completely: a missing bucket and a full one are the same thing.
//
//	KEYS[1] bucket key
//	ARGV[1] rate (tokens per second), ARGV[2] burst, ARGV[3] n,
//	ARGV[4] "take" or "peek"
//
// take returns 1 when the tokens were taken, else 0. peek changes nothing
// and returns 1 when the bucket holds less than one token, else 0.
const bucketScript = `
if redis.replicate_commands then pcall(redis.replicate_commands) end
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local n = tonumber(ARGV[3])
local t = redis.call('TIME')
local now = tonumber(t[1]) + tonumber(t[2]) / 1000000
local v = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local tokens = tonumber(v[1])
local ts = tonumber(v[2])
if ARGV[4] == 'peek' then
  if tokens == nil or ts == nil then return 0 end
  if now > ts then tokens = tokens + (now - ts) * rate end
  if tokens < 1 then return 1 end
  return 0
end
if tokens == nil or ts == nil then
  tokens = burst
  ts = now
end
if now > ts then
  tokens = math.min(burst, tokens + (now - ts) * rate)
  ts = now
end
local ok = 0
if tokens >= n then
  tokens = tokens - n
  ok = 1
end
local ttl = 604800000
if rate > 0 then ttl = math.min(ttl, math.ceil((burst - tokens) / rate * 1000) + 1000) end
redis.call('HSET', KEYS[1], 'tokens', string.format('%.6f', tokens), 'ts', string.format('%.6f', ts))
redis.call('PEXPIRE', KEYS[1], ttl)
return ok
`

// KeyPrefix starts every Redis key written by Shared:
// plenum:rl:<limiter name>:<keyed hash of the limited key>.
const KeyPrefix = "plenum:rl:"

// SharedOptions configure a Shared.
type SharedOptions struct {
	// Client is the Redis connection pool (may be shared with the cluster
	// bus).
	Client *redis.Client
	// Secret keys the hash of limited keys (the auth secret; every node
	// must use the same one or the nodes would not share buckets).
	Secret []byte
	// Timeout bounds one Redis round trip (default 100ms).
	Timeout time.Duration
	// RetryAfter is how long limiters stay on their local buckets after a
	// Redis error before trying Redis again (default 1s).
	RetryAfter time.Duration
	// LogEvery is the minimum interval between two "Redis unreachable"
	// log lines (default 1m).
	LogEvery time.Duration
	// Log receives failure and recovery messages (default: discarded).
	Log *slog.Logger
}

// Shared makes limiters whose buckets live in Redis, shared by all nodes.
//
// Failure policy: when Redis is unreachable, slow (Timeout) or answers
// with an error, the limiter decides with its node-local in-memory bucket
// instead - it neither lets everything through (fail open) nor blocks
// everything (fail closed). For RetryAfter it then stays local without
// asking Redis, so an outage does not add Timeout to every request, and
// it returns to Redis automatically afterwards. Errors and local
// decisions are counted (Stats) and logged at most once per LogEvery.
//
// Keys are never stored in clear text: an IP address, e-mail address or
// user id becomes HMAC-SHA256(key derived from Secret, name, key),
// truncated to 128 bits.
type Shared struct {
	c       *redis.Client
	hkey    []byte
	timeout time.Duration
	retry   time.Duration
	every   time.Duration
	log     *slog.Logger
	script  *redis.Script
	now     func() time.Time

	downUntil atomic.Int64 // unix nanoseconds; local only until then
	lastLog   atomic.Int64 // unix nanoseconds of the last failure log
	down      atomic.Bool
	lastErr   atomic.Value // string
	lastErrAt atomic.Int64 // unix nanoseconds of the last error

	requests, errs, fallbacks atomic.Uint64
}

// NewShared creates a shared limiter factory.
func NewShared(o SharedOptions) *Shared {
	if o.Timeout <= 0 {
		o.Timeout = 100 * time.Millisecond
	}
	if o.RetryAfter <= 0 {
		o.RetryAfter = time.Second
	}
	if o.LogEvery <= 0 {
		o.LogEvery = time.Minute
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Shared{c: o.Client, hkey: DeriveKey(o.Secret), timeout: o.Timeout, retry: o.RetryAfter, every: o.LogEvery,
		log: o.Log, script: redis.NewScript(bucketScript), now: time.Now}
}

// DeriveKey derives the key hashing key from the auth secret.
func DeriveKey(secret []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("plenum rate limit keys v1"))
	return m.Sum(nil)
}

var nameRe = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// New returns a limiter named name (a-z, 0-9, _; unique per limiter) with
// the same parameters as the package-level New. On a nil Shared it returns
// a purely local limiter, so callers need no special case.
func (s *Shared) New(name string, perMinute float64, burst int, maxKeys int) *Limiter {
	l := New(perMinute, burst, maxKeys)
	if s == nil {
		return l
	}
	if !nameRe.MatchString(name) {
		panic(fmt.Sprintf("ratelimit: invalid limiter name %q", name))
	}
	l.shared, l.name = s, name
	return l
}

// Key returns the Redis key of a limiter's bucket for key.
func (s *Shared) Key(name, key string) string {
	m := hmac.New(sha256.New, s.hkey)
	m.Write([]byte(name))
	m.Write([]byte{0})
	m.Write([]byte(key))
	return KeyPrefix + name + ":" + base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

// errLocal means Redis was skipped because it failed recently.
var errLocal = errors.New("ratelimit: shared backend recently failed")

func ftoa(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func (s *Shared) run(name, key string, args ...string) (int64, error) {
	s.requests.Add(1)
	if s.now().UnixNano() < s.downUntil.Load() {
		s.fallbacks.Add(1)
		return 0, errLocal
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	v, err := s.script.Run(ctx, s.c, []string{s.Key(name, key)}, args...)
	if err == nil && v.Kind != ':' {
		err = fmt.Errorf("ratelimit: unexpected reply %q", v.Kind)
	}
	if err != nil {
		s.fail(err)
		return 0, err
	}
	if s.down.Swap(false) {
		s.log.Info("shared rate limits: Redis reachable again")
	}
	return v.Int, nil
}

func (s *Shared) fail(err error) {
	now := s.now()
	s.errs.Add(1)
	s.fallbacks.Add(1)
	s.lastErr.Store(err.Error())
	s.lastErrAt.Store(now.UnixNano())
	s.down.Store(true)
	s.downUntil.Store(now.Add(s.retry).UnixNano())
	last := s.lastLog.Load()
	if now.UnixNano()-last >= int64(s.every) && s.lastLog.CompareAndSwap(last, now.UnixNano()) {
		s.log.Warn("shared rate limits: Redis unavailable, using node-local limits", "err", err, "retry_after", s.retry.String())
	}
}

func (s *Shared) take(name, key string, rate, burst, n float64) (bool, error) {
	v, err := s.run(name, key, ftoa(rate), ftoa(burst), ftoa(n), "take")
	return v == 1, err
}

func (s *Shared) exhausted(name, key string, rate float64) (bool, error) {
	v, err := s.run(name, key, ftoa(rate), "0", "0", "peek")
	return v == 1, err
}

// SharedStats are counters for metrics and the admin overview.
type SharedStats struct {
	// Requests counts limiter decisions (Allow, AllowN, Exhausted).
	Requests uint64
	// Errors counts failed Redis calls.
	Errors uint64
	// Fallbacks counts decisions made with the node-local bucket.
	Fallbacks uint64
	// Up is false after a failed Redis call until the next success.
	Up bool
	// LastError is the most recent Redis error ("" if none).
	LastError string
	// LastErrorAt is when LastError happened (zero if none).
	LastErrorAt time.Time
}

// Stats returns the counters.
func (s *Shared) Stats() SharedStats {
	e, _ := s.lastErr.Load().(string)
	st := SharedStats{Requests: s.requests.Load(), Errors: s.errs.Load(), Fallbacks: s.fallbacks.Load(), Up: !s.down.Load(), LastError: e}
	if at := s.lastErrAt.Load(); at != 0 {
		st.LastErrorAt = time.Unix(0, at)
	}
	return st
}

// Ping checks that Redis answers (used at startup for a log line).
func (s *Shared) Ping(ctx context.Context) error { return s.c.Ping(ctx) }
