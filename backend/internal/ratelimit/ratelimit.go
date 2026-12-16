package ratelimit

import (
	"context"
	"sync"
	"time"
)

type bucket struct {
	tokens float64
	last   time.Time
}

type Limiter struct {
	mu      sync.Mutex
	limit   float64
	window  time.Duration
	now     func() time.Time
	buckets map[string]*bucket
}

func New(limit int, window time.Duration, now func() time.Time) *Limiter {
	if limit < 1 {
		panic("ratelimit: limit must be at least 1")
	}
	if window <= 0 {
		panic("ratelimit: window must be positive")
	}
	if now == nil {
		panic("ratelimit: clock must not be nil")
	}

	return &Limiter{
		limit:   float64(limit),
		window:  window,
		now:     now,
		buckets: make(map[string]*bucket),
	}
}

func (l *Limiter) refill(b *bucket, at time.Time) {
	elapsed := at.Sub(b.last)
	if elapsed > 0 {
		b.tokens = min(l.limit, b.tokens+float64(elapsed)*l.limit/float64(l.window))
		b.last = at
	}
}

func (l *Limiter) wait(b *bucket) time.Duration {
	return time.Duration((1 - b.tokens) * float64(l.window) / l.limit)
}

func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	at := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.limit, last: at}
		l.buckets[key] = b
	}

	l.refill(b, at)
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}

	return false, l.wait(b)
}

func (l *Limiter) Check(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		return true, 0
	}

	l.refill(b, l.now())
	if b.tokens >= 1 {
		return true, 0
	}

	return false, l.wait(b)
}

func (l *Limiter) Sweep() {
	l.mu.Lock()
	defer l.mu.Unlock()

	at := l.now()
	for key, b := range l.buckets {
		l.refill(b, at)
		if b.tokens >= l.limit {
			delete(l.buckets, key)
		}
	}
}

func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.buckets)
}

func (l *Limiter) RunSweeper(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.Sweep()
		}
	}
}
