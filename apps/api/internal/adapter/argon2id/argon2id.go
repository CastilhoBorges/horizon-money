// Package argon2id hashes passwords with argon2id and stores them as PHC strings
// ($argon2id$v=19$m=…,t=…,p=…$salt$hash), so the parameters travel with each hash and can rise later.
package argon2id

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Params are argon2id's cost parameters. Memory is in KiB.
type Params struct {
	Memory  uint32
	Time    uint32
	Threads uint8
}

// Default is OWASP's minimum for argon2id: 19 MiB of memory, 2 passes, parallelism 1.
var Default = Params{Memory: 19 * 1024, Time: 2, Threads: 1}

// DefaultSlots is how many hashes run at once in production: each takes Default.Memory, so four
// bound the memory hashing can take to about 76 MiB.
const DefaultSlots = 4

const (
	saltLength = 16
	keyLength  = 32
)

var (
	errMalformed = errors.New("argon2id: malformed hash")
	b64          = base64.RawStdEncoding
)

// Hasher hashes and verifies passwords with fixed parameters, at most len(slots) at a time.
type Hasher struct {
	params Params
	slots  chan struct{}
}

var _ port.Passwords = (*Hasher)(nil)

// New returns a Hasher that hashes with params and runs at most slots hashes at once.
func New(params Params, slots int) *Hasher {
	return &Hasher{params: params, slots: make(chan struct{}, max(slots, 1))}
}

// Hash returns the PHC string of password under a fresh random salt.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt) // crypto/rand.Read never fails (Go 1.24+)
	key, err := h.key(ctx, password, salt, h.params, keyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.params.Memory, h.params.Time, h.params.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify reports whether password matches hash, comparing in constant time, and whether hash was made
// with other parameters than the Hasher's.
func (h *Hasher) Verify(ctx context.Context, hash, password string) (match, rehash bool, err error) {
	params, salt, want, err := decode(hash)
	if err != nil {
		return false, false, err
	}
	got, err := h.key(ctx, password, salt, params, uint32(len(want))) //nolint:gosec // decode bounds the key to a few dozen bytes
	if err != nil {
		return false, false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, params != h.params, nil
}

// key derives the argon2id key once a slot is free, or gives up when ctx ends.
func (h *Hasher) key(ctx context.Context, password string, salt []byte, p Params, length uint32) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-h.slots }()
	return argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, length), nil
}

// decode reads a PHC string of argon2id version 19.
func decode(hash string) (Params, []byte, []byte, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Params{}, nil, nil, errMalformed
	}
	p, err := decodeParams(parts[2], parts[3])
	if err != nil {
		return Params{}, nil, nil, err
	}
	salt, err := decodeBytes(parts[4])
	if err != nil {
		return Params{}, nil, nil, err
	}
	key, err := decodeBytes(parts[5])
	if err != nil {
		return Params{}, nil, nil, err
	}
	return p, salt, key, nil
}

// decodeParams reads the version and the cost parameters of a PHC string.
func decodeParams(version, costs string) (Params, error) {
	var v int
	if _, err := fmt.Sscanf(version, "v=%d", &v); err != nil || v != argon2.Version {
		return Params{}, errMalformed
	}
	var p Params
	if n, err := fmt.Sscanf(costs, "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil || n != 3 ||
		p.Memory == 0 || p.Time == 0 || p.Threads == 0 {
		return Params{}, errMalformed
	}
	return p, nil
}

// decodeBytes reads a salt or a key: unpadded base64 of 1–64 bytes.
func decodeBytes(s string) ([]byte, error) {
	b, err := b64.DecodeString(s)
	if err != nil || len(b) == 0 || len(b) > 64 {
		return nil, errMalformed
	}
	return b, nil
}
