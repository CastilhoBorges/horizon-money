// Package ratelimit keeps rate-limit budgets in memory, as token buckets per key. One install runs one
// process, so the budgets need no database; a restart refills them (ADR-0021).
package ratelimit

import (
	"sync"
	"time"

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

// bucket holds a key's budget: tokens left as of at, refilling at the limit's rate up to its size. A
// missing bucket is a full one.
type bucket struct {
	limit  domain.RateLimit
	tokens float64
	at     time.Time
	used   time.Time
}

var _ port.RateLimiter = (*Memory)(nil)

// New returns a Memory that reads the time from now and remembers at most maxKeys keys. When it is full,
// a new key first pushes out the budgets that have refilled, which loses nothing, and otherwise the one
// used longest ago.
func New(now func() time.Time, maxKeys int) *Memory {
	return &Memory{now: now, maxKeys: max(maxKeys, 1), buckets: map[string]*bucket{}}
}

// Allow spends one event of key's budget when there is one; otherwise it reports the wait, rounded up to
// the second.
func (m *Memory) Allow(key string, limit domain.RateLimit) (ok bool, wait time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	b, found := m.buckets[key]
	if !found {
		b = m.remember(key, limit, now)
	}
	b.refill(now)
	b.used = now
	if b.tokens < 1 {
		return false, b.wait()
	}
	b.tokens--
	return true, 0
}

// Refund gives back one event spent on something that turned out not to count, such as a log-in whose
// password was right. A budget never rises above its size.
func (m *Memory) Refund(key string, _ domain.RateLimit) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, found := m.buckets[key]
	if !found {
		return // a forgotten budget is already full
	}
	b.refill(m.now())
	b.tokens = min(b.tokens+1, float64(b.limit.Events))
}

// remember makes a full bucket for key, making room first. The caller holds m.mu.
func (m *Memory) remember(key string, limit domain.RateLimit, now time.Time) *bucket {
	if len(m.buckets) >= m.maxKeys {
		m.makeRoom(now)
	}
	b := &bucket{limit: limit, tokens: float64(limit.Events), at: now}
	m.buckets[key] = b
	return b
}

// makeRoom forgets every budget that has refilled; when none has, it forgets the one used longest ago.
// The caller holds m.mu.
func (m *Memory) makeRoom(now time.Time) {
	var oldest string
	var at time.Time
	for key, b := range m.buckets {
		if b.refill(now); b.tokens >= float64(b.limit.Events) {
			delete(m.buckets, key)
			continue
		}
		if oldest == "" || b.used.Before(at) {
			oldest, at = key, b.used
		}
	}
	if len(m.buckets) >= m.maxKeys {
		delete(m.buckets, oldest)
	}
}

// refill adds the tokens earned since the last refill, up to the budget's size.
func (b *bucket) refill(now time.Time) {
	if elapsed := now.Sub(b.at); elapsed > 0 {
		b.tokens = min(b.tokens+elapsed.Seconds()*b.rate(), float64(b.limit.Events))
	}
	b.at = now
}

// rate is the tokens earned per second.
func (b *bucket) rate() float64 { return float64(b.limit.Events) / b.limit.Per.Seconds() }

// wait is how long until one token is there.
func (b *bucket) wait() time.Duration {
	return seconds(time.Duration((1 - b.tokens) / b.rate() * float64(time.Second)))
}

// seconds rounds a wait up to the whole second a Retry-After header can carry, after dropping the float
// noise of the bucket's arithmetic.
func seconds(d time.Duration) time.Duration {
	d = d.Round(time.Millisecond)
	return (d + time.Second - 1).Truncate(time.Second)
}
