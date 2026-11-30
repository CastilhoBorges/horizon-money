package port

import (
	"context"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// Passwords hashes and verifies passwords. Hashing is slow and memory-bound on purpose, so an adapter
// bounds how many run at once; a call waits for its turn until its context ends.
type Passwords interface {
	// Hash returns the encoded hash of password, salt and parameters included.
	Hash(ctx context.Context, password string) (string, error)
	// Verify reports whether password matches hash, and whether the hash should be redone because it was
	// made with other parameters than the current ones. A hash it cannot read is an error.
	Verify(ctx context.Context, hash, password string) (match, rehash bool, err error)
}

// RateLimiter spends events from a budget per key that refills over the limit's window. Keys name what is
// counted, such as an IP or an account; they never reach a log.
type RateLimiter interface {
	// Allow spends one event of key's budget under limit when there is one, and otherwise reports how
	// long to wait before the next event fits.
	Allow(key string, limit domain.RateLimit) (ok bool, wait time.Duration)
	// Refund gives back one event spent on something that turned out not to count. A use case spends
	// before a slow check (a password hash) and refunds when it passes, so concurrent attempts cannot all
	// slip past an empty budget.
	Refund(key string, limit domain.RateLimit)
}
