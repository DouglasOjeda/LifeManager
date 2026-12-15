package auth

import (
	"sync"
	"time"
)

// Login rate limit: per IP and per email, each on its own.
const (
	loginMaxFailures = 10
	loginWindow      = 15 * time.Minute
)

// limiter counts failed attempts per key in a fixed window that starts at
// the first failure. It lives in memory, which is fine with one server.
type limiter struct {
	mu        sync.Mutex
	max       int
	window    time.Duration
	now       func() time.Time
	buckets   map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	failures int
	start    time.Time
}

func newLimiter(maxFailures int, window time.Duration, now func() time.Time) *limiter {
	return &limiter{
		max:       maxFailures,
		window:    window,
		now:       now,
		buckets:   make(map[string]*bucket),
		lastSweep: now(),
	}
}

// blocked reports whether any key has used up its failures in the current
// window.
func (l *limiter) blocked(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	for _, k := range keys {
		if b := l.live(k, now); b != nil && b.failures >= l.max {
			return true
		}
	}
	return false
}

// fail records one failed attempt for every key.
func (l *limiter) fail(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, k := range keys {
		b := l.live(k, now)
		if b == nil {
			b = &bucket{start: now}
			l.buckets[k] = b
		}
		b.failures++
	}
}

// reset forgets the failures for key.
func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, key)
}

// live returns key's bucket if its window is still open. Caller holds mu.
func (l *limiter) live(key string, now time.Time) *bucket {
	b, ok := l.buckets[key]
	if !ok || now.Sub(b.start) >= l.window {
		return nil
	}
	return b
}

// sweep drops expired buckets at most once per window, so the map cannot
// grow without bound. Caller holds mu.
func (l *limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	for k, b := range l.buckets {
		if now.Sub(b.start) >= l.window {
			delete(l.buckets, k)
		}
	}
	l.lastSweep = now
}
