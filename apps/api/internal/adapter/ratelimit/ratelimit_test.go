package ratelimit_test

import (
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

var _ port.RateLimiter = (*ratelimit.Memory)(nil)

// clock is a hand-moved clock.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func newMemory(maxKeys int) (*ratelimit.Memory, *clock) {
	c := &clock{at: time.Date(2026, time.November, 15, 12, 0, 0, 0, time.UTC)}
	return ratelimit.New(c.now, maxKeys), c
}

// fivePerHour refills one event every 12 minutes.
var fivePerHour = domain.RateLimit{Events: 5, Per: time.Hour}

const keyA, keyB, keyC = "signup:203.0.113.7", "signup:198.51.100.2", "signup:192.0.2.9"

func TestMemory_AllowSpendsTheBudgetThenRefuses(t *testing.T) {
	t.Parallel()
	m, _ := newMemory(100)

	for i := range 5 {
		if ok, wait := m.Allow(keyA, fivePerHour); !ok || wait != 0 {
			t.Fatalf("event %d: Allow() = %v, %v; want true, 0", i+1, ok, wait)
		}
	}
	ok, wait := m.Allow(keyA, fivePerHour)
	if ok {
		t.Fatal("the sixth event in an hour was allowed")
	}
	if wait != 12*time.Minute {
		t.Errorf("wait = %v, want 12m (one event refills every 12 minutes)", wait)
	}
}

func TestMemory_RefillsOverTime(t *testing.T) {
	t.Parallel()
	m, c := newMemory(100)
	for range 5 {
		m.Allow(keyA, fivePerHour)
	}

	c.at = c.at.Add(11 * time.Minute)
	if ok, wait := m.Allow(keyA, fivePerHour); ok || wait != time.Minute {
		t.Errorf("after 11 minutes: Allow() = %v, %v; want false, 1m", ok, wait)
	}
	c.at = c.at.Add(time.Minute)
	if ok, _ := m.Allow(keyA, fivePerHour); !ok {
		t.Error("after 12 minutes one event fits again")
	}
}

func TestMemory_KeysHaveTheirOwnBudget(t *testing.T) {
	t.Parallel()
	m, _ := newMemory(100)
	for range 5 {
		m.Allow(keyA, fivePerHour)
	}
	if ok, _ := m.Allow(keyB, fivePerHour); !ok {
		t.Error("another key was refused because the first one spent its budget")
	}
}

func TestMemory_BoundsTheKeysItRemembers(t *testing.T) {
	t.Parallel()
	once := domain.RateLimit{Events: 1, Per: time.Hour}
	m, c := newMemory(2)

	m.Allow(keyA, once)
	c.at = c.at.Add(time.Second)
	m.Allow(keyB, once)
	c.at = c.at.Add(time.Second)
	m.Allow(keyC, once) // the third key pushes out the one used longest ago

	if ok, _ := m.Allow(keyA, once); !ok {
		t.Error("the key used longest ago is still remembered past the bound")
	}
	if ok, _ := m.Allow(keyC, once); ok {
		t.Error("the newest key was forgotten")
	}
}

func TestMemory_RefundGivesAnEventBack(t *testing.T) {
	t.Parallel()
	m, _ := newMemory(100)
	for range 5 {
		m.Allow(keyA, fivePerHour)
	}

	m.Refund(keyA, fivePerHour)
	if ok, _ := m.Allow(keyA, fivePerHour); !ok {
		t.Error("a refunded event cannot be spent again")
	}
	if ok, _ := m.Allow(keyA, fivePerHour); ok {
		t.Error("one refund gave back more than one event")
	}
	for range 10 {
		m.Refund(keyB, fivePerHour) // refunds never raise a budget above its size
	}
	for i := range 5 {
		if ok, _ := m.Allow(keyB, fivePerHour); !ok {
			t.Fatalf("event %d of a full budget was refused", i+1)
		}
	}
	if ok, _ := m.Allow(keyB, fivePerHour); ok {
		t.Error("refunds raised a budget above its size")
	}
}

func TestMemory_ForgetsAFullBudgetBeforeASpentOne(t *testing.T) {
	t.Parallel()
	perHour := domain.RateLimit{Events: 1, Per: time.Hour}
	perMinute := domain.RateLimit{Events: 1, Per: time.Minute}
	m, c := newMemory(2)

	m.Allow(keyB, perHour) // used first, still spent an hour later
	c.at = c.at.Add(time.Second)
	m.Allow(keyA, perMinute) // used last, but full again a minute later
	c.at = c.at.Add(2 * time.Minute)
	m.Allow(keyC, perHour) // the map is full: the full budget goes, not the oldest

	if ok, _ := m.Allow(keyB, perHour); ok {
		t.Error("a spent budget was forgotten while a full one could go")
	}
}
