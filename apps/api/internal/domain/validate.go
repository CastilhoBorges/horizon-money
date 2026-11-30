package domain

import (
	"strings"
	"unicode/utf8"
)

// Validation limits (golden rule 12). The schema keeps the same limits as a second lock; lengths count
// characters the way Postgres char_length does, never bytes.
const (
	MaxDescriptionLength = 100
	MinTagNameLength     = 1
	MaxTagNameLength     = 30

	// DefaultPageLimit and MaxPageLimit bound a list's page, so a response never floods an agent.
	DefaultPageLimit = 50
	MaxPageLimit     = 200
)

// validText refuses text Postgres cannot store, so it never reaches the database as an unexpected
// failure: invalid UTF-8 and the NUL character.
func validText(s string) error {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return ErrInvalidText
	}
	return nil
}

// ValidateDescription checks the optional description of a movement or a transfer.
func ValidateDescription(s string) error {
	if err := validText(s); err != nil {
		return err
	}
	if utf8.RuneCountInString(s) > MaxDescriptionLength {
		return ErrDescriptionTooLong
	}
	return nil
}

// validName checks a required name: storable text, not empty.
func validName(s string, empty error) error {
	if err := validText(s); err != nil {
		return err
	}
	if s == "" {
		return empty
	}
	return nil
}

// withinRange refuses an amount whose size the edge would never accept.
func withinRange(a Amount) error {
	if a > MaxAmount || a < -MaxAmount {
		return ErrAmountTooLarge
	}
	return nil
}

// IsValid reports whether c is one of the eight tag colours.
func (c TagColor) IsValid() bool {
	switch c {
	case TagGray, TagBlue, TagYellow, TagGreen, TagRed, TagPurple, TagPink, TagBrown:
		return true
	}
	return false
}

// Validate checks a tag's name (1–30 characters) and colour.
func (t Tag) Validate() error {
	if err := validText(t.Name); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(t.Name); n < MinTagNameLength || n > MaxTagNameLength {
		return ErrTagNameLength
	}
	if !t.Color.IsValid() {
		return ErrTagColorUnknown
	}
	return nil
}

// Validate checks a workspace's settings: a name, a currency, a start date, a divisor within 28–31, a
// balance scale in order and an initial balance the edge would accept. Its id and archived flag are not
// checked.
func (w Workspace) Validate() error {
	if err := validName(w.Name, ErrWorkspaceNameEmpty); err != nil {
		return err
	}
	switch {
	case w.Currency.Code() == "":
		return ErrUnknownCurrency
	case w.Start.IsZero():
		return ErrInvalidDate
	case w.ForecastDivisor < MinForecastDivisor || w.ForecastDivisor > MaxForecastDivisor:
		return ErrForecastDivisorOutOfRange
	}
	if err := w.Scale.Validate(); err != nil {
		return err
	}
	return withinRange(w.InitialBalance)
}

// Validate checks a forecast category: a name and a monthly amount above zero.
func (c ForecastCategory) Validate() error {
	if err := validName(c.Name, ErrForecastNameEmpty); err != nil {
		return err
	}
	if c.MonthlyAmount <= 0 {
		return ErrForecastAmountNotPositive
	}
	return withinRange(c.MonthlyAmount)
}

// Validate checks a transfer: two different workspaces, both amounts above zero, a date and a
// description within the limit.
func (t Transfer) Validate() error {
	if t.FromWorkspaceID == t.ToWorkspaceID {
		return ErrTransferSameWorkspace
	}
	for _, a := range []Amount{t.AmountSent, t.AmountReceived} {
		if a <= 0 {
			return ErrTransferAmountNotPositive
		}
		if err := withinRange(a); err != nil {
			return err
		}
	}
	if t.Date.IsZero() {
		return ErrInvalidDate
	}
	return ValidateDescription(t.Description)
}

// Validate checks a movement: its description and either its one-off entry (a known type, an amount above
// zero and a date) or its series.
func (m Movement) Validate() error {
	if err := ValidateDescription(m.Description); err != nil {
		return err
	}
	if m.Series != nil {
		if err := m.Series.Validate(); err != nil {
			return err
		}
		return withinRange(m.Series.Amount)
	}
	switch {
	case !m.Entry.Type.isValid():
		return ErrUnknownMovementType
	case m.Entry.Amount <= 0:
		return ErrAmountNotPositive
	case m.Entry.Date.IsZero():
		return ErrInvalidDate
	}
	return withinRange(m.Entry.Amount)
}

// PageLimit checks a list's page: a limit of 0 takes the default, any other must be 1–200, and the offset
// must not be negative. It returns the limit to use.
func PageLimit(limit, offset int) (int, error) {
	switch {
	case limit == 0:
		limit = DefaultPageLimit
	case limit < 0 || limit > MaxPageLimit:
		return 0, ErrPageLimitOutOfRange
	}
	if offset < 0 {
		return 0, ErrPageOffsetNegative
	}
	return limit, nil
}
