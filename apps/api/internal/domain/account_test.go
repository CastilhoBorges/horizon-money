package domain_test

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		want     string
		expected error
	}{
		{name: "a plain address", input: "ana@example.test", want: "ana@example.test"},
		{name: "surrounding spaces are trimmed", input: "  ana@example.test\n", want: "ana@example.test"},
		{name: "letter case is kept as typed", input: "Ana@Example.test", want: "Ana@Example.test"},
		{name: "the shortest address", input: "a@b", want: "a@b"},
		{name: "254 characters", input: strings.Repeat("a", 250) + "@b.c", want: strings.Repeat("a", 250) + "@b.c"},
		{name: "255 characters", input: strings.Repeat("a", 251) + "@b.c", expected: domain.ErrEmailInvalid},
		{name: "no address", input: "", expected: domain.ErrEmailInvalid},
		{name: "only spaces", input: "   ", expected: domain.ErrEmailInvalid},
		{name: "no at sign", input: "ana.example.test", expected: domain.ErrEmailInvalid},
		{name: "two at signs", input: "ana@x@example.test", expected: domain.ErrEmailInvalid},
		{name: "nothing before the at sign", input: "@example.test", expected: domain.ErrEmailInvalid},
		{name: "nothing after the at sign", input: "ana@", expected: domain.ErrEmailInvalid},
		{name: "a space inside", input: "ana maria@example.test", expected: domain.ErrEmailInvalid},
		{name: "a control character inside", input: "ana\t@example.test", expected: domain.ErrEmailInvalid},
		{name: "invalid UTF-8", input: "ana\xff@example.test", expected: domain.ErrEmailInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.NormalizeEmail(tt.input)
			if !errors.Is(err, tt.expected) {
				t.Fatalf("NormalizeEmail(%q) error = %v, want %v", tt.input, err, tt.expected)
			}
			if got != tt.want {
				t.Errorf("NormalizeEmail(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidateDisplayName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected error
	}{
		{name: "a name", input: "Ana Souza", expected: nil},
		{name: "100 accented characters", input: strings.Repeat("ã", 100), expected: nil},
		{name: "no name", input: "", expected: domain.ErrDisplayNameLength},
		{name: "101 characters", input: strings.Repeat("a", 101), expected: domain.ErrDisplayNameLength},
		{name: "a NUL byte", input: "Ana\x00", expected: domain.ErrInvalidText},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := domain.ValidateDisplayName(tt.input); !errors.Is(err, tt.expected) {
				t.Errorf("ValidateDisplayName(%q) = %v, want %v", tt.input, err, tt.expected)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected error
	}{
		{name: "15 characters", input: strings.Repeat("a", 15), expected: nil},
		{name: "15 accented characters count as characters, not bytes", input: strings.Repeat("é", 15), expected: nil},
		{name: "spaces and symbols are allowed", input: "correct horse battery staple!", expected: nil},
		{name: "128 characters", input: strings.Repeat("a", 128), expected: nil},
		{name: "14 characters", input: strings.Repeat("a", 14), expected: domain.ErrPasswordLength},
		{name: "7 two-byte characters are 14 bytes but 7 characters", input: strings.Repeat("é", 7), expected: domain.ErrPasswordLength},
		{name: "129 characters", input: strings.Repeat("a", 129), expected: domain.ErrPasswordLength},
		{name: "no password", input: "", expected: domain.ErrPasswordLength},
		{name: "invalid UTF-8", input: strings.Repeat("a", 15) + "\xff", expected: domain.ErrInvalidText},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := domain.ValidatePassword(tt.input); !errors.Is(err, tt.expected) {
				t.Errorf("ValidatePassword(%q) = %v, want %v", tt.input, err, tt.expected)
			}
		})
	}
}

func TestValidateTokenName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected error
	}{
		{name: "a name", input: "Claude Code on my laptop", expected: nil},
		{name: "one character", input: "x", expected: nil},
		{name: "50 characters", input: strings.Repeat("a", 50), expected: nil},
		{name: "no token name", input: "", expected: domain.ErrTokenNameLength},
		{name: "51 characters", input: strings.Repeat("a", 51), expected: domain.ErrTokenNameLength},
		{name: "a NUL byte", input: "cli\x00", expected: domain.ErrInvalidText},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := domain.ValidateTokenName(tt.input); !errors.Is(err, tt.expected) {
				t.Errorf("ValidateTokenName(%q) = %v, want %v", tt.input, err, tt.expected)
			}
		})
	}
}

func TestParsePercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		want     domain.BasisPoints
		expected error
	}{
		{input: "20", want: 2000},
		{input: "0", want: 0},
		{input: "100", want: 10_000},
		{input: "27.5", want: 2750},
		{input: "27.50", want: 2750},
		{input: "0.01", want: 1},
		{input: "150", want: 15_000}, // parses; the band's own check refuses it
		{input: "", expected: domain.ErrInvalidPercent},
		{input: "-5", expected: domain.ErrInvalidPercent},
		{input: "+5", expected: domain.ErrInvalidPercent},
		{input: "27.", expected: domain.ErrInvalidPercent},
		{input: ".5", expected: domain.ErrInvalidPercent},
		{input: "27.123", expected: domain.ErrInvalidPercent},
		{input: "27,5", expected: domain.ErrInvalidPercent},
		{input: "1000", expected: domain.ErrInvalidPercent},
		{input: "20%", expected: domain.ErrInvalidPercent},
		{input: " 20", expected: domain.ErrInvalidPercent},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParsePercent(tt.input)
			if !errors.Is(err, tt.expected) {
				t.Fatalf("ParsePercent(%q) error = %v, want %v", tt.input, err, tt.expected)
			}
			if got != tt.want {
				t.Errorf("ParsePercent(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestSavingsTarget_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		target   domain.SavingsTarget
		expected error
	}{
		{name: "the default band", target: domain.SavingsTarget{Min: 2000, Max: 3000}, expected: nil},
		{name: "a single point", target: domain.SavingsTarget{Min: 2500, Max: 2500}, expected: nil},
		{name: "the whole range", target: domain.SavingsTarget{Min: 0, Max: 10_000}, expected: nil},
		{name: "min above max", target: domain.SavingsTarget{Min: 3000, Max: 2000}, expected: domain.ErrSavingsTargetOutOfOrder},
		{name: "max above 100%", target: domain.SavingsTarget{Min: 2000, Max: 10_001}, expected: domain.ErrSavingsTargetOutOfOrder},
		{name: "min below 0%", target: domain.SavingsTarget{Min: -1, Max: 2000}, expected: domain.ErrSavingsTargetOutOfOrder},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.target.Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("%+v.Validate() = %v, want %v", tt.target, err, tt.expected)
			}
		})
	}
}

func TestTokenHash(t *testing.T) {
	t.Parallel()

	// The SHA-256 of the token's text, checked against the standard library as an independent source.
	token := "hm_pat_ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	want := sha256.Sum256([]byte(token))
	got := domain.TokenHash(token)
	if string(got) != string(want[:]) {
		t.Errorf("TokenHash(%q) = %x, want %x", token, got, want)
	}
	if other := domain.TokenHash(token + "x"); string(other) == string(got) {
		t.Error("two different tokens share a hash")
	}
}

func TestSession_ActiveAt(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour

	tests := []struct {
		name     string
		lastSeen time.Time
		at       time.Time
		want     bool
	}{
		{name: "just created", lastSeen: created, at: created, want: true},
		{name: "29 days without use", lastSeen: created, at: created.Add(29 * day), want: true},
		{name: "30 days without use", lastSeen: created, at: created.Add(30 * day), want: false},
		{name: "used every few weeks, 89 days after creation", lastSeen: created.Add(80 * day), at: created.Add(89 * day), want: true},
		{name: "used yesterday, but 90 days after creation", lastSeen: created.Add(89 * day), at: created.Add(90 * day), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := domain.Session{CreatedAt: created, LastSeenAt: tt.lastSeen}
			if got := s.ActiveAt(tt.at); got != tt.want {
				t.Errorf("ActiveAt(%s) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestSession_StaleAt(t *testing.T) {
	t.Parallel()

	seen := time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC)
	s := domain.Session{CreatedAt: seen, LastSeenAt: seen}
	if s.StaleAt(seen.Add(59 * time.Minute)) {
		t.Error("a session seen 59 minutes ago needs no refresh")
	}
	if !s.StaleAt(seen.Add(time.Hour)) {
		t.Error("a session seen an hour ago needs a refresh")
	}
}

func TestAccessToken_StaleAt(t *testing.T) {
	t.Parallel()

	used := time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC)
	if !(domain.AccessToken{}).StaleAt(used) {
		t.Error("a token never used needs its first use recorded")
	}
	tok := domain.AccessToken{LastUsedAt: &used}
	if tok.StaleAt(used.Add(59 * time.Second)) {
		t.Error("a token used 59 seconds ago needs no refresh")
	}
	if !tok.StaleAt(used.Add(time.Minute)) {
		t.Error("a token used a minute ago needs a refresh")
	}
}

func TestIsAccessToken(t *testing.T) {
	t.Parallel()

	if !domain.IsAccessToken("hm_pat_ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		t.Error("a token with the hm_pat_ prefix is a personal access token")
	}
	for _, s := range []string{"", "hm_pat_", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "hm_at_ABCDEFGHIJKLMNOPQRSTUVWXYZ"} {
		if domain.IsAccessToken(s) {
			t.Errorf("IsAccessToken(%q) = true, want false", s)
		}
	}
}
