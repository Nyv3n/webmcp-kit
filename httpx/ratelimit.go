package httpx

import (
	"sync"
	"time"
)

func withRateDefaults(r RateOptions) RateOptions {
	if r.PerSecond <= 0 {
		r.PerSecond = 20
	}
	if r.Burst < r.PerSecond {
		r.Burst = max(40, r.PerSecond)
	}
	if r.StrictPerMinute <= 0 {
		r.StrictPerMinute = 10
	}
	if r.MaxKeys <= 0 {
		r.MaxKeys = 50_000
	}
	if r.StrictPrefixes == nil {
		r.StrictPrefixes = []string{"/auth/", "/oauth/", "/device", "/api/v1/device/"}
	}
	return r
}

// limiter is a token bucket per key with a bounded key table: when the table is full, buckets that have
// refilled completely (indistinguishable from new ones) are dropped first, then the oldest.
type limiter struct {
	rate, burst float64
	max         int
	mu          sync.Mutex
	buckets     map[string]*bucket
}

type bucket struct {
	tokens   float64
	last     time.Time
	reported time.Time
}

func newLimiter(rate, burst float64, maxKeys int) *limiter {
	if maxKeys <= 0 {
		maxKeys = 50_000
	}
	return &limiter{rate: rate, burst: burst, max: maxKeys, buckets: make(map[string]*bucket, min(maxKeys, 1024))}
}

func nowFunc() time.Time { return time.Now() }

func (l *limiter) allow(key string, now time.Time) (bool, time.Duration) {
	ok, wait, _ := l.allowReport(key, now)
	return ok, wait
}

// allowReport also says whether a refusal should be audited (once per key per minute).
func (l *limiter) allowReport(key string, now time.Time) (ok bool, wait time.Duration, report bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, found := l.buckets[key]
	if !found {
		if len(l.buckets) >= l.max {
			l.evict(now)
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	if el := now.Sub(b.last).Seconds(); el > 0 {
		b.tokens = min(l.burst, b.tokens+el*l.rate)
	}
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0, false
	}
	wait = time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	if now.Sub(b.reported) >= time.Minute {
		b.reported, report = now, true
	}
	return false, wait, report
}

// evict frees at least a tenth of the table; l.mu is held.
func (l *limiter) evict(now time.Time) {
	full := time.Duration(l.burst / l.rate * float64(time.Second))
	for k, b := range l.buckets {
		if now.Sub(b.last) >= full {
			delete(l.buckets, k)
		}
	}
	target := l.max - l.max/10
	for k := range l.buckets {
		if len(l.buckets) <= target {
			break
		}
		delete(l.buckets, k)
	}
}

func (l *limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
