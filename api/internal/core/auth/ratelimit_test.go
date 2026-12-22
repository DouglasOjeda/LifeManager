package auth

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func TestLimiter(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	l := newLimiter(3, 15*time.Minute, clock.now)

	for i := range 3 {
		if !l.reserve("ip:a", "email:x") {
			t.Fatalf("refused after %d attempts, limit is 3", i)
		}
	}
	if l.reserve("ip:a", "email:x") {
		t.Fatal("allowed a 4th attempt")
	}
	// Each key counts on its own, and a refused attempt counts nothing.
	if l.reserve("ip:other", "email:x") {
		t.Error("email limit does not apply from another IP")
	}
	if l.reserve("ip:a", "email:other") {
		t.Error("IP limit does not apply to another email")
	}
	if !l.reserve("ip:other", "email:other") {
		t.Error("unrelated keys are refused")
	}
	if b := l.buckets["email:other"]; b == nil || b.failures != 1 {
		t.Errorf("email:other bucket = %+v, want 1 attempt (refused attempts must not count)", b)
	}

	// The window closes 15 minutes after the first attempt.
	clock.advance(15*time.Minute - time.Second)
	if l.reserve("ip:a") {
		t.Error("allowed before the window ended")
	}
	clock.advance(time.Second)
	if !l.reserve("ip:a", "email:x") {
		t.Error("still refused after the window ended")
	}
}

func TestLimiterResetAndRefund(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Now()}
	l := newLimiter(2, time.Minute, clock.now)
	l.reserve("ip:a", "email:x")
	l.reserve("ip:a", "email:x")
	l.reset("email:x")
	l.refund("ip:a")
	if !l.reserve("email:x") {
		t.Error("email still refused after reset")
	}
	if !l.reserve("ip:a") {
		t.Error("IP still refused after a refund")
	}
	if l.reserve("ip:a") {
		t.Error("refund gave back more than one attempt")
	}
}

func TestLimiterParallelBurst(t *testing.T) {
	t.Parallel()
	l := newLimiter(10, time.Minute, time.Now)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if l.reserve("ip:a", "email:x") {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if n := allowed.Load(); n != 10 {
		t.Errorf("%d of 100 parallel attempts allowed, want 10", n)
	}
}

func TestLimiterSweep(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Now()}
	l := newLimiter(10, time.Minute, clock.now)
	for _, k := range []string{"a", "b", "c"} {
		l.reserve(k)
	}
	clock.advance(time.Minute)
	l.reserve("d")
	if n := len(l.buckets); n != 1 {
		t.Errorf("%d buckets left after the window, want 1 (only d)", n)
	}
}

// TestHashSlots checks argon2id waits for a free slot. Not parallel: it
// fills the package wide semaphore.
func TestHashSlots(t *testing.T) { //nolint:paralleltest // fills hashSlots
	held := 0
	t.Cleanup(func() {
		// Give back what this test holds even if it failed, or every
		// later test that hashes would hang.
		for range held {
			<-hashSlots
		}
	})
	for range cap(hashSlots) {
		hashSlots <- struct{}{}
		held++
	}

	done := make(chan struct{})
	go func() {
		_, _ = hashWithParams("x", argonParams{time: 1, memory: 1024, threads: 1, keyLen: 16})
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("hash ran while every slot was taken")
	case <-time.After(100 * time.Millisecond):
	}

	<-hashSlots
	held--
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("hash did not run after a slot freed up")
	}
}

func TestIPLimitKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		ip, want string
	}{
		{"203.0.113.7", "ip:203.0.113.7"},
		{"::ffff:203.0.113.7", "ip:203.0.113.7"},
		{"2001:db8:1:2:aaaa:bbbb:cccc:dddd", "ip:2001:db8:1:2::/64"},
		{"2001:db8:1:2::1", "ip:2001:db8:1:2::/64"},
		{"2001:db8:1:3::1", "ip:2001:db8:1:3::/64"},
		{"fe80::1%en0", "ip:fe80::/64"},
		{"", "ip:"},
		{"not an ip", "ip:not an ip"},
	}
	for _, tt := range tests {
		if got := ipLimitKey(tt.ip); got != tt.want {
			t.Errorf("ipLimitKey(%q) = %q, want %q", tt.ip, got, tt.want)
		}
	}

	// Two addresses in one /64 share a bucket; IPv4 addresses do not.
	clock := &fakeClock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	l := newLimiter(1, 15*time.Minute, clock.now)
	if !l.reserve(ipLimitKey("2001:db8:1:2::1"), "email:a") {
		t.Fatal("first attempt refused")
	}
	if l.reserve(ipLimitKey("2001:db8:1:2::2"), "email:b") {
		t.Error("another address in the same /64 got its own bucket")
	}
	if !l.reserve(ipLimitKey("203.0.113.1"), "email:c") {
		t.Fatal("first IPv4 attempt refused")
	}
	if !l.reserve(ipLimitKey("203.0.113.2"), "email:d") {
		t.Error("a neighboring IPv4 address shares a bucket")
	}
}
