package auth

import (
	"net/netip"
	"sync"
	"time"
)

// Login rate limit: per IP and per email, each on its own.
const (
	loginMaxFailures = 10
	loginWindow      = 15 * time.Minute
)

// ipLimitKey is the rate limit key for a client IP. An IPv4 address counts
// on its own. An IPv6 address counts as its /64: a home or mobile network
// gets a whole /64, and iOS and macOS rotate temporary addresses inside it,
// so one device (or one attacker) shows up as many addresses over time.
// Anything that does not parse (an empty IP when none was found) is used
// as it is.
func ipLimitKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "ip:" + ip
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return "ip:" + addr.String()
	}
	return "ip:" + netip.PrefixFrom(addr, 64).Masked().String()
}

// limiter counts login attempts per key in a fixed window that starts at
// the first attempt. It lives in memory, which is fine with one server.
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

// reserve counts one attempt against every key, in one locked step, and
// reports whether it was allowed. When any key has used up its attempts,
// nothing is counted and it returns false. Counting before the password
// check is what stops a burst of parallel requests from all getting past
// the limit.
func (l *limiter) reserve(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	for _, k := range keys {
		if b := l.live(k, now); b != nil && b.failures >= l.max {
			return false
		}
	}
	for _, k := range keys {
		b := l.live(k, now)
		if b == nil {
			b = &bucket{start: now}
			l.buckets[k] = b
		}
		b.failures++
	}
	return true
}

// refund gives back one attempt reserved for key, for an attempt that
// turned out not to be a failure.
func (l *limiter) refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.live(key, l.now()); b != nil && b.failures > 0 {
		b.failures--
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
