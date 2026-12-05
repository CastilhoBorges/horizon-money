package domain

// Error is a broken business rule. Its Code is stable and is what HTTP and MCP return; clients
// translate it into the user's language.
type Error struct {
	Code string
}

func (e *Error) Error() string { return e.Code }

// registry holds every error code, in declaration order, so the doors can check they handle them all.
var registry []*Error

// newError declares an error code.
func newError(code string) *Error {
	e := &Error{Code: code}
	registry = append(registry, e)
	return e
}

// Errors lists every error code the domain declares.
func Errors() []*Error { return append([]*Error(nil), registry...) }

// Currencies and amounts.
var (
	ErrUnknownCurrency = newError("currency.unknown")
	ErrInvalidAmount   = newError("amount.invalid")
	ErrTooManyDecimals = newError("amount.too_many_decimals")
	ErrAmountTooLarge  = newError("amount.too_large")
)

// Ids and text.
var (
	ErrInvalidID = newError("id.invalid")
	// ErrInvalidText is text Postgres cannot store: invalid UTF-8 or a NUL character.
	ErrInvalidText        = newError("text.invalid")
	ErrDescriptionTooLong = newError("description.too_long")
)

// Dates and months.
var (
	ErrInvalidDate  = newError("date.invalid")
	ErrInvalidMonth = newError("month.invalid")
	ErrInvalidYear  = newError("year.invalid")
)

// Movements and series.
var (
	ErrAmountNotPositive       = newError("movement.amount_not_positive")
	ErrUnknownMovementType     = newError("movement.type_unknown")
	ErrUnknownFrequency        = newError("series.frequency_unknown")
	ErrEndBeforeStart          = newError("series.end_before_start")
	ErrInstallmentsOutOfRange  = newError("series.installments_out_of_range")
	ErrInstallmentPartTooSmall = newError("series.installment_part_too_small")
	ErrNotAnOccurrence         = newError("series.not_an_occurrence")
	ErrSplitAtFirstOccurrence  = newError("series.split_at_first_occurrence")
	ErrInvalidSeries           = newError("series.invalid")
	ErrUnknownScope            = newError("series.scope_unknown")
	ErrTypeChangeNeedsScope    = newError("series.type_change_needs_scope")
)

// Workspaces, tags and transfers.
var (
	ErrWorkspaceNameEmpty        = newError("workspace.name_empty")
	ErrTagNameLength             = newError("tag.name_length")
	ErrTagColorUnknown           = newError("tag.color_unknown")
	ErrTransferSameWorkspace     = newError("transfer.same_workspace")
	ErrTransferAmountNotPositive = newError("transfer.amount_not_positive")
	ErrTransferReceivedRequired  = newError("transfer.amount_received_required")
)

// Forecast and views.
var (
	ErrForecastDivisorOutOfRange = newError("workspace.forecast_divisor_out_of_range")
	ErrBalanceScaleOutOfOrder    = newError("workspace.balance_thresholds_out_of_order")
	ErrForecastAmountNotPositive = newError("forecast.amount_not_positive")
	ErrForecastNameEmpty         = newError("forecast.name_empty")
	ErrHorizonOutOfRange         = newError("horizon.months_out_of_range")
)

// Records that are missing or belong to another user; the two are never told apart.
var (
	ErrWorkspaceNotFound = newError("workspace.not_found")
	ErrMovementNotFound  = newError("movement.not_found")
	ErrTransferNotFound  = newError("transfer.not_found")
	ErrTagNotFound       = newError("tag.not_found")
)

// Rules about a workspace's start date (D0) and its stored data.
var (
	ErrMovementBeforeStart = newError("movement.before_start_date")
	ErrTransferBeforeStart = newError("transfer.before_start_date")
	ErrDayBeforeStart      = newError("day.before_start_date")
	ErrDataBeforeStart     = newError("workspace.data_before_start_date")
	ErrCurrencyFrozen      = newError("workspace.currency_frozen")
)

// Lists.
var (
	ErrPageLimitOutOfRange = newError("page.limit_out_of_range")
	ErrPageOffsetNegative  = newError("page.offset_negative")
	ErrRangeEndBeforeStart = newError("range.end_before_start")
)

// Uniqueness and ownership rules the database enforces as a second lock.
var (
	ErrEmailTaken            = newError("user.email_taken")
	ErrWorkspaceHasTransfers = newError("workspace.has_transfers")
	ErrTagNameTaken          = newError("tag.name_taken")
)

// Accounts: sign-up, log-in, settings and personal access tokens.
var (
	ErrEmailInvalid            = newError("user.email_invalid")
	ErrDisplayNameLength       = newError("user.display_name_length")
	ErrPasswordLength          = newError("user.password_length")
	ErrPasswordIncorrect       = newError("user.password_incorrect")
	ErrTimezoneUnknown         = newError("user.timezone_unknown")
	ErrSavingsTargetOutOfOrder = newError("user.savings_target_out_of_order")
	ErrInvalidPercent          = newError("percent.invalid")
	ErrUserNotFound            = newError("user.not_found")
	ErrTokenNameLength         = newError("token.name_length")
	ErrTokenNotFound           = newError("token.not_found")
	// ErrInvalidCredentials answers an unknown email and a wrong password alike, so log-in never tells
	// whether an account exists.
	ErrInvalidCredentials = newError("auth.invalid_credentials")
	ErrSignUpDisabled     = newError("auth.signup_disabled")
	ErrRateLimited        = newError("auth.rate_limited")
)
