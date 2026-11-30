package domain_test

import (
	"errors"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func TestBasisPoints_Format(t *testing.T) {
	t.Parallel()

	tests := []struct {
		rate domain.BasisPoints
		want string
	}{
		{2714, "27.14"},
		{0, "0.00"},
		{5, "0.05"},
		{10000, "100.00"},
		{25050, "250.50"},
		{-150, "-1.50"},
	}
	for _, tt := range tests {
		if got := tt.rate.Format(); got != tt.want {
			t.Errorf("BasisPoints(%d).Format() = %q, want %q", tt.rate, got, tt.want)
		}
	}
}

func TestParseYear(t *testing.T) {
	t.Parallel()

	if got, err := domain.ParseYear("2026"); err != nil || got != 2026 {
		t.Errorf("ParseYear(2026) = %d, %v; want 2026", got, err)
	}
	for _, bad := range []string{"", "26", "20266", "abcd", "0000", "-202", "2026-01", " 202"} {
		if _, err := domain.ParseYear(bad); !errors.Is(err, domain.ErrInvalidYear) {
			t.Errorf("ParseYear(%q) error = %v, want year.invalid", bad, err)
		}
	}
}
