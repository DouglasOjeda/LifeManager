package auth

import (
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
		if l.blocked("ip:a", "email:x") {
			t.Fatalf("blocked after %d failures, limit is 3", i)
		}
		l.fail("ip:a", "email:x")
	}
	if !l.blocked("ip:a", "email:x") {
		t.Fatal("not blocked after 3 failures")
	}
	// Each key counts on its own.
	if !l.blocked("ip:other", "email:x") {
		t.Error("email limit does not apply from another IP")
	}
	if !l.blocked("ip:a", "email:other") {
		t.Error("IP limit does not apply to another email")
	}
	if l.blocked("ip:other", "email:other") {
		t.Error("unrelated keys are blocked")
	}

	// The window closes 15 minutes after the first failure.
	clock.advance(15*time.Minute - time.Second)
	if !l.blocked("ip:a") {
		t.Error("unblocked before the window ended")
	}
	clock.advance(time.Second)
	if l.blocked("ip:a", "email:x") {
		t.Error("still blocked after the window ended")
	}
}

func TestLimiterReset(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Now()}
	l := newLimiter(2, time.Minute, clock.now)
	l.fail("ip:a", "email:x")
	l.fail("ip:a", "email:x")
	l.reset("email:x")
	if l.blocked("email:x") {
		t.Error("email still blocked after reset")
	}
	if !l.blocked("ip:a") {
		t.Error("reset of the email also cleared the IP")
	}
}

func TestLimiterSweep(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Now()}
	l := newLimiter(10, time.Minute, clock.now)
	for _, k := range []string{"a", "b", "c"} {
		l.fail(k)
	}
	clock.advance(time.Minute)
	l.blocked("d")
	if n := len(l.buckets); n != 0 {
		t.Errorf("%d buckets left after the window, want 0", n)
	}
}
