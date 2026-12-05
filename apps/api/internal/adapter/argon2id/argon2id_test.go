package argon2id_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

var _ port.Passwords = (*argon2id.Hasher)(nil)

// cheap keeps the unit tests fast; production uses argon2id.Default.
var cheap = argon2id.Params{Memory: 64, Time: 1, Threads: 1}

const password = "correct horse battery staple"

func TestHasher_HashThenVerify(t *testing.T) {
	t.Parallel()
	h := argon2id.New(cheap, 2)

	hash, err := h.Hash(t.Context(), password)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Errorf("Hash() = %q, want a PHC string with its parameters", hash)
	}
	if strings.Contains(hash, password) {
		t.Error("the hash carries the password")
	}

	match, rehash, err := h.Verify(t.Context(), hash, password)
	if err != nil || !match || rehash {
		t.Errorf("Verify(right password) = %v, %v, %v; want true, false, nil", match, rehash, err)
	}
	match, _, err = h.Verify(t.Context(), hash, password+"!")
	if err != nil || match {
		t.Errorf("Verify(wrong password) = %v, %v; want false, nil", match, err)
	}
}

func TestHasher_SaltsEveryHash(t *testing.T) {
	t.Parallel()
	h := argon2id.New(cheap, 2)

	first, err := h.Hash(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.Hash(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Error("two hashes of one password are equal; the salt is not random")
	}
}

func TestHasher_AsksForARehashWhenTheParametersRose(t *testing.T) {
	t.Parallel()
	old := argon2id.New(cheap, 1)
	hash, err := old.Hash(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}

	current := argon2id.New(argon2id.Params{Memory: 128, Time: 2, Threads: 1}, 1)
	match, rehash, err := current.Verify(t.Context(), hash, password)
	if err != nil || !match || !rehash {
		t.Errorf("Verify(old hash) = match %v, rehash %v, error %v; want a match that asks for a rehash", match, rehash, err)
	}
}

func TestHasher_RefusesAHashItCannotRead(t *testing.T) {
	t.Parallel()
	h := argon2id.New(cheap, 1)

	for _, hash := range []string{
		"",
		"plain text",
		"$argon2i$v=19$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=18$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=x,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=64,t=1,p=1$not base64!$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA",
	} {
		if _, _, err := h.Verify(t.Context(), hash, password); err == nil {
			t.Errorf("Verify(%q) error = nil, want an error", hash)
		}
	}
}

func TestHasher_StopsWaitingWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	h := argon2id.New(cheap, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := h.Hash(ctx, password); !errors.Is(err, context.Canceled) {
		t.Errorf("Hash(cancelled) error = %v, want context.Canceled", err)
	}
	if _, _, err := h.Verify(ctx, "$argon2id$v=19$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g", password); !errors.Is(err, context.Canceled) {
		t.Errorf("Verify(cancelled) error = %v, want context.Canceled", err)
	}
}

func TestDefault_FollowsOWASP(t *testing.T) {
	t.Parallel()
	// OWASP's minimum for argon2id: 19 MiB of memory, 2 passes, parallelism 1.
	want := argon2id.Params{Memory: 19 * 1024, Time: 2, Threads: 1}
	if argon2id.Default != want {
		t.Errorf("Default = %+v, want %+v", argon2id.Default, want)
	}
}
