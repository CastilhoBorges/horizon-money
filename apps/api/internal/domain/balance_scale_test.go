package domain_test

import (
	"errors"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func TestDefaultBalanceScale(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		code     string
		expected domain.BalanceScale
	}{
		{name: "two decimals", code: codeBRL, expected: domain.BalanceScale{Comfortable: 200000, Low: 100000, Critical: -100000}},
		{name: "no minor unit", code: codeJPY, expected: domain.BalanceScale{Comfortable: 2000, Low: 1000, Critical: -1000}},
		{name: "three decimals", code: codeKWD, expected: domain.BalanceScale{Comfortable: 2000000, Low: 1000000, Critical: -1000000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := domain.DefaultBalanceScale(currency(t, tt.code)); got != tt.expected {
				t.Errorf("DefaultBalanceScale(%s) = %+v, want %+v", tt.code, got, tt.expected)
			}
		})
	}
}

func TestBalanceScale_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		scale    domain.BalanceScale
		expected error
	}{
		{name: "the defaults", scale: domain.BalanceScale{Comfortable: 200000, Low: 100000, Critical: -100000}},
		{name: "every line at zero", scale: domain.BalanceScale{}},
		{name: "equal low and comfortable lines", scale: domain.BalanceScale{Comfortable: 100000, Low: 100000, Critical: -100000}},
		{
			name: "a critical line above zero", scale: domain.BalanceScale{Comfortable: 200000, Low: 100000, Critical: 1},
			expected: domain.ErrBalanceScaleOutOfOrder,
		},
		{
			name: "a low line below zero", scale: domain.BalanceScale{Comfortable: 200000, Low: -1, Critical: -100000},
			expected: domain.ErrBalanceScaleOutOfOrder,
		},
		{
			name: "a comfortable line below the low line", scale: domain.BalanceScale{Comfortable: 99999, Low: 100000, Critical: -100000},
			expected: domain.ErrBalanceScaleOutOfOrder,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.scale.Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("Validate(%+v) = %v, want %v", tt.scale, err, tt.expected)
			}
		})
	}
}

func TestDefaultBalanceScale_RatesEveryLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		balance  domain.Amount
		expected domain.Status
	}{
		{name: "well above 2,000", balance: 1250000, expected: domain.StatusComfortable},
		{name: "just above 2,000", balance: 200001, expected: domain.StatusComfortable},
		{name: "just below 2,000", balance: 199950, expected: domain.StatusOK},
		{name: "a few hundred", balance: 35000, expected: domain.StatusLow},
		{name: "a small overdraft", balance: -25000, expected: domain.StatusNegative},
		{name: "a deep overdraft", balance: -480000, expected: domain.StatusCritical},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			today := date(t, nov27)
			ledger := domain.Ledger{Start: today, InitialBalance: tt.balance, Scale: domain.DefaultBalanceScale(currency(t, codeBRL))}
			days := ledger.Days(today, today, today)
			if len(days) != 1 || days[0].Status != tt.expected {
				t.Errorf("Days = %+v, want one day with status %s", days, tt.expected)
			}
		})
	}
}
