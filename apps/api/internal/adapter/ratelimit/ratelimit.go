// Package ratelimit keeps rate-limit budgets in memory, as token buckets per key. One install runs one
// process, so the budgets need no database; a restart refills them (ADR-0021).
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// DefaultMaxKeys bounds the keys a Memory remembers, so a flood of addresses cannot exhaust memory.
const DefaultMaxKeys = 10_000

// Memory is a port.RateLimiter over token buckets in memory. A key always names one limit: the use
// cases prefix each key with what it counts.
type Memory struct {
	now     func() time.Time
	maxKeys int

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	limiter *rate.Limiter
	used    time.Time
}

var _ port.RateLimiter = (*Memory)(nil)

// New returns a Memory that reads the time from now and remembers at most maxKeys keys. When it is full,
// a new key pushes out the one used longest ago.
func New(now func() time.Time, maxKeys int) *Memory {
	return &Memory{now: now, maxKeys: max(maxKeys, 1), buckets: map[string]*bucket{}}
}

// Allow spends one event of key's budget when there is one; otherwise it reports the wait, rounded up to
// the second.
func (m *Memory) Allow(key string, limit domain.RateLimit) (ok bool, wait time.Duration) {
	now := m.now()
	b := m.bucket(key, limit, now)
	r := b.limiter.ReserveN(now, 1)
	if !r.OK() {
		return false, limit.Per
	}
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now)
		return false, seconds(delay)
	}
	return true, 0
}

// Check reports the wait before key's budget has an event, spending nothing.
func (m *Memory) Check(key string, limit domain.RateLimit) time.Duration {
	now := m.now()
	b := m.bucket(key, limit, now)
	missing := 1 - b.limiter.TokensAt(now)
	if missing <= 0 {
		return 0
	}
	return seconds(time.Duration(missing / float64(b.limiter.Limit()) * float64(time.Second)))
}

// bucket finds or makes key's bucket and marks it used at now.
func (m *Memory) bucket(key string, limit domain.RateLimit, now time.Time) *bucket {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.buckets[key]
	if !ok {
		if len(m.buckets) >= m.maxKeys {
			m.evictOldest()
		}
		every := limit.Per / time.Duration(max(limit.Events, 1))
		b = &bucket{limiter: rate.NewLimiter(rate.Every(every), limit.Events)}
		m.buckets[key] = b
	}
	b.used = now
	return b
}

// evictOldest forgets the key used longest ago. The caller holds m.mu.
func (m *Memory) evictOldest() {
	var oldest string
	var at time.Time
	for key, b := range m.buckets {
		if oldest == "" || b.used.Before(at) {
			oldest, at = key, b.used
		}
	}
	delete(m.buckets, oldest)
}

// seconds rounds a wait up to the whole second a Retry-After header can carry, after dropping the float
// noise of the bucket's arithmetic.
func seconds(d time.Duration) time.Duration {
	d = d.Round(time.Millisecond)
	return (d + time.Second - 1).Truncate(time.Second)
}
