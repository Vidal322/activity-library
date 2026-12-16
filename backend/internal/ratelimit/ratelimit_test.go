package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func exhaust(t *testing.T, l *Limiter, key string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if ok, _ := l.Allow(key); !ok {
			t.Fatalf("Allow(%q) #%d = false, want true", key, i+1)
		}
	}
}

func TestAllowGrantsUpToTheLimitThenRefuses(t *testing.T) {
	l := New(3, time.Minute, newFakeClock().Now)
	exhaust(t, l, "a", 3)

	ok, wait := l.Allow("a")
	if ok {
		t.Fatal("4th Allow = true, want false")
	}
	if wait != 20*time.Second {
		t.Errorf("wait = %v, want 20s", wait)
	}
}

func TestAllowKeysAreIndependent(t *testing.T) {
	l := New(3, time.Minute, newFakeClock().Now)
	exhaust(t, l, "a", 3)

	if ok, _ := l.Allow("b"); !ok {
		t.Error("Allow(b) = false, want true")
	}
}

func TestAllowRefillsOneTokenPerInterval(t *testing.T) {
	c := newFakeClock()
	l := New(3, time.Minute, c.Now)
	exhaust(t, l, "a", 3)

	c.Advance(20 * time.Second)

	if ok, _ := l.Allow("a"); !ok {
		t.Error("Allow after one interval = false, want true")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Error("second Allow after one interval = true, want false")
	}
}

func TestAllowRefillsFullyAfterTheWindow(t *testing.T) {
	c := newFakeClock()
	l := New(3, time.Minute, c.Now)
	exhaust(t, l, "a", 3)

	c.Advance(time.Minute)

	exhaust(t, l, "a", 3)
	if ok, _ := l.Allow("a"); ok {
		t.Error("Allow past the refilled limit = true, want false")
	}
}

func TestAllowNeverExceedsTheLimitAfterLongIdle(t *testing.T) {
	c := newFakeClock()
	l := New(3, time.Minute, c.Now)
	exhaust(t, l, "a", 1)

	c.Advance(10 * time.Minute)

	granted := 0
	for i := 0; i < 10; i++ {
		if ok, _ := l.Allow("a"); ok {
			granted++
		}
	}
	if granted != 3 {
		t.Errorf("granted = %d, want 3", granted)
	}
}

func TestAllowReportsTheRemainingWait(t *testing.T) {
	c := newFakeClock()
	l := New(2, time.Minute, c.Now)
	exhaust(t, l, "a", 2)

	c.Advance(10 * time.Second)

	ok, wait := l.Allow("a")
	if ok {
		t.Fatal("Allow = true, want false")
	}
	if wait != 20*time.Second {
		t.Errorf("wait = %v, want 20s", wait)
	}
}

func TestCheckDoesNotConsume(t *testing.T) {
	l := New(3, time.Minute, newFakeClock().Now)

	for i := 0; i < 10; i++ {
		if ok, _ := l.Check("a"); !ok {
			t.Fatal("Check = false, want true")
		}
	}
	if l.Len() != 0 {
		t.Errorf("Len = %d, want 0", l.Len())
	}

	exhaust(t, l, "a", 3)
}

func TestCheckRefusesAnExhaustedKey(t *testing.T) {
	l := New(3, time.Minute, newFakeClock().Now)
	exhaust(t, l, "a", 3)

	ok, wait := l.Check("a")
	if ok {
		t.Fatal("Check = true, want false")
	}
	if wait != 20*time.Second {
		t.Errorf("wait = %v, want 20s", wait)
	}
}

func TestSweepDropsOnlyFullBuckets(t *testing.T) {
	c := newFakeClock()
	l := New(3, time.Minute, c.Now)
	exhaust(t, l, "old", 1)
	exhaust(t, l, "new", 1)

	c.Advance(time.Minute)
	exhaust(t, l, "new", 1)

	l.Sweep()

	if l.Len() != 1 {
		t.Fatalf("Len = %d, want 1", l.Len())
	}
	exhaust(t, l, "old", 3)
}

func TestRunSweeperStopsWhenTheContextIsCancelled(t *testing.T) {
	l := New(3, time.Minute, newFakeClock().Now)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		l.RunSweeper(ctx, time.Hour)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunSweeper did not stop after the context was cancelled")
	}
}

func TestAllowIsSafeForConcurrentUse(t *testing.T) {
	l := New(10, time.Hour, newFakeClock().Now)

	var wg sync.WaitGroup
	var granted atomic.Int32
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("k"); ok {
				granted.Add(1)
			}
		}()
	}
	wg.Wait()

	if granted.Load() != 10 {
		t.Errorf("granted = %d, want 10", granted.Load())
	}
}

func TestNewRejectsInvalidArguments(t *testing.T) {
	cases := map[string]func(){
		"zero limit":  func() { New(0, time.Minute, time.Now) },
		"zero window": func() { New(1, 0, time.Now) },
		"nil clock":   func() { New(1, time.Minute, nil) },
	}

	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("New did not panic")
				}
			}()
			build()
		})
	}
}
