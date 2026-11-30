package argon2id

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The bound is internal state, so this test lives inside the package: with every slot taken, a hash
// waits, and gives up when its context ends.
func TestHasher_WaitsForAFreeSlot(t *testing.T) {
	t.Parallel()
	h := New(Params{Memory: 64, Time: 1, Threads: 1}, 1)
	h.slots <- struct{}{} // another hash holds the only slot

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "correct horse battery staple"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Hash() with no free slot = %v, want context.DeadlineExceeded", err)
	}

	<-h.slots // the other hash ends
	if _, err := h.Hash(t.Context(), "correct horse battery staple"); err != nil {
		t.Fatalf("Hash() with a free slot = %v", err)
	}
}
