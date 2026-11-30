package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func id(t *testing.T, s string) domain.ID {
	t.Helper()
	parsed, err := domain.ParseID(s)
	if err != nil {
		t.Fatalf("ParseID(%q) error = %v", s, err)
	}
	return parsed
}

const (
	idA = "01938f6e-0000-7000-8000-00000000000a"
	idB = "01938f6e-0000-7000-8000-00000000000b"

	market = "Market"
)

func TestValidateDescription(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected error
	}{
		{name: "empty", input: "", expected: nil},
		{name: "100 characters", input: strings.Repeat("a", 100), expected: nil},
		{name: "100 accented characters count as characters, not bytes", input: strings.Repeat("ç", 100), expected: nil},
		{name: "101 characters", input: strings.Repeat("a", 101), expected: domain.ErrDescriptionTooLong},
		{name: "a NUL byte Postgres cannot store", input: "rent\x00", expected: domain.ErrInvalidText},
		{name: "invalid UTF-8", input: "rent\xff", expected: domain.ErrInvalidText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := domain.ValidateDescription(tt.input); !errors.Is(err, tt.expected) {
				t.Errorf("ValidateDescription() = %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestTagValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		tag      domain.Tag
		expected error
	}{
		{name: "a named, coloured tag", tag: domain.Tag{Name: market, Color: domain.TagGreen}, expected: nil},
		{name: "30 characters", tag: domain.Tag{Name: strings.Repeat("ã", 30), Color: domain.TagGray}, expected: nil},
		{name: "empty name", tag: domain.Tag{Name: "", Color: domain.TagGray}, expected: domain.ErrTagNameLength},
		{name: "31 characters", tag: domain.Tag{Name: strings.Repeat("a", 31), Color: domain.TagGray}, expected: domain.ErrTagNameLength},
		{name: "NUL in the name", tag: domain.Tag{Name: "a\x00", Color: domain.TagGray}, expected: domain.ErrInvalidText},
		{name: "unknown color", tag: domain.Tag{Name: market, Color: "orange"}, expected: domain.ErrTagColorUnknown},
		{name: "no color", tag: domain.Tag{Name: market}, expected: domain.ErrTagColorUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.tag.Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("Validate() = %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestWorkspaceValidate(t *testing.T) {
	t.Parallel()

	brl := currency(t, codeBRL)
	valid := func() domain.Workspace {
		return domain.Workspace{
			Name: "Main", Currency: brl, InitialBalance: 100, Start: date(t, nov01),
			Scale: domain.DefaultBalanceScale(brl), ForecastDivisor: 30,
		}
	}

	tests := []struct {
		name     string
		change   func(*domain.Workspace)
		expected error
	}{
		{name: "the defaults", change: func(*domain.Workspace) {}, expected: nil},
		{name: "negative initial balance is allowed", change: func(w *domain.Workspace) { w.InitialBalance = -500 }, expected: nil},
		{name: "empty name", change: func(w *domain.Workspace) { w.Name = "" }, expected: domain.ErrWorkspaceNameEmpty},
		{name: "NUL in the name", change: func(w *domain.Workspace) { w.Name = "\x00" }, expected: domain.ErrInvalidText},
		{name: "no currency", change: func(w *domain.Workspace) { w.Currency = domain.Currency{} }, expected: domain.ErrUnknownCurrency},
		{name: "no start date", change: func(w *domain.Workspace) { w.Start = domain.Date{} }, expected: domain.ErrInvalidDate},
		{name: "divisor 27", change: func(w *domain.Workspace) { w.ForecastDivisor = 27 }, expected: domain.ErrForecastDivisorOutOfRange},
		{name: "divisor 32", change: func(w *domain.Workspace) { w.ForecastDivisor = 32 }, expected: domain.ErrForecastDivisorOutOfRange},
		{name: "scale out of order", change: func(w *domain.Workspace) { w.Scale.Low = w.Scale.Comfortable + 1 }, expected: domain.ErrBalanceScaleOutOfOrder},
		{name: "initial balance too large", change: func(w *domain.Workspace) { w.InitialBalance = domain.MaxAmount + 1 }, expected: domain.ErrAmountTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := valid()
			tt.change(&w)
			if err := w.Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("Validate() = %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestForecastCategoryValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		category domain.ForecastCategory
		expected error
	}{
		{name: "a named monthly amount", category: domain.ForecastCategory{Name: market, MonthlyAmount: 100000}, expected: nil},
		{name: "empty name", category: domain.ForecastCategory{Name: "", MonthlyAmount: 100000}, expected: domain.ErrForecastNameEmpty},
		{name: "no monthly amount", category: domain.ForecastCategory{Name: market}, expected: domain.ErrForecastAmountNotPositive},
		{name: "negative amount", category: domain.ForecastCategory{Name: market, MonthlyAmount: -1}, expected: domain.ErrForecastAmountNotPositive},
		{name: "amount too large", category: domain.ForecastCategory{Name: market, MonthlyAmount: domain.MaxAmount + 1}, expected: domain.ErrAmountTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.category.Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("Validate() = %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestTransferValidate(t *testing.T) {
	t.Parallel()

	valid := func() domain.Transfer {
		return domain.Transfer{
			FromWorkspaceID: id(t, idA), ToWorkspaceID: id(t, idB),
			AmountSent: 10000, AmountReceived: 1800, Date: date(t, nov02), Description: "To travel",
		}
	}

	tests := []struct {
		name     string
		change   func(*domain.Transfer)
		expected error
	}{
		{name: "between two workspaces", change: func(*domain.Transfer) {}, expected: nil},
		{name: "same workspace", change: func(tr *domain.Transfer) { tr.ToWorkspaceID = tr.FromWorkspaceID }, expected: domain.ErrTransferSameWorkspace},
		{name: "nothing sent", change: func(tr *domain.Transfer) { tr.AmountSent = 0 }, expected: domain.ErrTransferAmountNotPositive},
		{name: "negative received", change: func(tr *domain.Transfer) { tr.AmountReceived = -1 }, expected: domain.ErrTransferAmountNotPositive},
		{name: "sent too large", change: func(tr *domain.Transfer) { tr.AmountSent = domain.MaxAmount + 1 }, expected: domain.ErrAmountTooLarge},
		{name: "no date", change: func(tr *domain.Transfer) { tr.Date = domain.Date{} }, expected: domain.ErrInvalidDate},
		{name: "long description", change: func(tr *domain.Transfer) { tr.Description = strings.Repeat("a", 101) }, expected: domain.ErrDescriptionTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tr := valid()
			tt.change(&tr)
			if err := tr.Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("Validate() = %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestMovementValidate(t *testing.T) {
	t.Parallel()

	oneOff := func() domain.Movement {
		return domain.Movement{
			Description: "Pharmacy",
			Entry:       domain.Entry{Date: date(t, nov02), Type: domain.TypeExpense, Amount: 4500},
		}
	}
	series, err := domain.NewRecurring(domain.TypeExpense, domain.FrequencyMonthly, 150000, date(t, nov01), domain.Date{})
	if err != nil {
		t.Fatalf("NewRecurring() error = %v", err)
	}

	tests := []struct {
		name     string
		movement func() domain.Movement
		expected error
	}{
		{name: "valid one-off", movement: oneOff, expected: nil},
		{name: "valid series", movement: func() domain.Movement { return domain.Movement{Series: &series} }, expected: nil},
		{name: "unknown type", movement: func() domain.Movement { m := oneOff(); m.Entry.Type = "gift"; return m }, expected: domain.ErrUnknownMovementType},
		{name: "one-off without an amount", movement: func() domain.Movement { m := oneOff(); m.Entry.Amount = 0; return m }, expected: domain.ErrAmountNotPositive},
		{name: "amount too large", movement: func() domain.Movement { m := oneOff(); m.Entry.Amount = domain.MaxAmount + 1; return m }, expected: domain.ErrAmountTooLarge},
		{name: "no date", movement: func() domain.Movement { m := oneOff(); m.Entry.Date = domain.Date{}; return m }, expected: domain.ErrInvalidDate},
		{name: "long description", movement: func() domain.Movement { m := oneOff(); m.Description = strings.Repeat("a", 101); return m }, expected: domain.ErrDescriptionTooLong},
		{name: "invalid series", movement: func() domain.Movement {
			broken := series
			broken.AnchorDay = 0
			return domain.Movement{Series: &broken}
		}, expected: domain.ErrInvalidSeries},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.movement().Validate(); !errors.Is(err, tt.expected) {
				t.Errorf("Validate() = %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestPage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		limit, offset int
		wantLimit     int
		expected      error
	}{
		{name: "no limit takes the default", limit: 0, wantLimit: domain.DefaultPageLimit},
		{name: "the largest page", limit: 200, offset: 400, wantLimit: 200},
		{name: "one more than the largest", limit: 201, expected: domain.ErrPageLimitOutOfRange},
		{name: "a negative limit", limit: -1, expected: domain.ErrPageLimitOutOfRange},
		{name: "a negative offset", limit: 10, offset: -1, expected: domain.ErrPageOffsetNegative},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := domain.PageLimit(tt.limit, tt.offset)
			if !errors.Is(err, tt.expected) || (err == nil && got != tt.wantLimit) {
				t.Errorf("PageLimit(%d, %d) = %d, %v; want %d, %v", tt.limit, tt.offset, got, err, tt.wantLimit, tt.expected)
			}
		})
	}
}
