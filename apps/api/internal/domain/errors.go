package domain

// Error is a broken business rule. Its Code is stable and is what HTTP and MCP return; clients
// translate it into the user's language.
type Error struct {
	Code string
}

func (e *Error) Error() string { return e.Code }

// Currencies and amounts.
var (
	ErrUnknownCurrency = &Error{Code: "currency.unknown"}
	ErrInvalidAmount   = &Error{Code: "amount.invalid"}
	ErrTooManyDecimals = &Error{Code: "amount.too_many_decimals"}
	ErrAmountTooLarge  = &Error{Code: "amount.too_large"}
)

// Ids and text.
var (
	ErrInvalidID = &Error{Code: "id.invalid"}
	// ErrInvalidText is text Postgres cannot store: invalid UTF-8 or a NUL character.
	ErrInvalidText        = &Error{Code: "text.invalid"}
	ErrDescriptionTooLong = &Error{Code: "description.too_long"}
)

// Dates and months.
var (
	ErrInvalidDate  = &Error{Code: "date.invalid"}
	ErrInvalidMonth = &Error{Code: "month.invalid"}
)

// Movements and series.
var (
	ErrAmountNotPositive       = &Error{Code: "movement.amount_not_positive"}
	ErrUnknownMovementType     = &Error{Code: "movement.type_unknown"}
	ErrUnknownFrequency        = &Error{Code: "series.frequency_unknown"}
	ErrEndBeforeStart          = &Error{Code: "series.end_before_start"}
	ErrInstallmentsOutOfRange  = &Error{Code: "series.installments_out_of_range"}
	ErrInstallmentPartTooSmall = &Error{Code: "series.installment_part_too_small"}
	ErrNotAnOccurrence         = &Error{Code: "series.not_an_occurrence"}
	ErrSplitAtFirstOccurrence  = &Error{Code: "series.split_at_first_occurrence"}
	ErrInvalidSeries           = &Error{Code: "series.invalid"}
	ErrUnknownScope            = &Error{Code: "series.scope_unknown"}
	ErrTypeChangeNeedsScope    = &Error{Code: "series.type_change_needs_scope"}
)

// Workspaces, tags and transfers.
var (
	ErrWorkspaceNameEmpty        = &Error{Code: "workspace.name_empty"}
	ErrTagNameLength             = &Error{Code: "tag.name_length"}
	ErrTagColorUnknown           = &Error{Code: "tag.color_unknown"}
	ErrTransferSameWorkspace     = &Error{Code: "transfer.same_workspace"}
	ErrTransferAmountNotPositive = &Error{Code: "transfer.amount_not_positive"}
)

// Forecast and views.
var (
	ErrForecastDivisorOutOfRange = &Error{Code: "workspace.forecast_divisor_out_of_range"}
	ErrBalanceScaleOutOfOrder    = &Error{Code: "workspace.balance_thresholds_out_of_order"}
	ErrForecastAmountNotPositive = &Error{Code: "forecast.amount_not_positive"}
	ErrForecastNameEmpty         = &Error{Code: "forecast.name_empty"}
	ErrHorizonOutOfRange         = &Error{Code: "horizon.months_out_of_range"}
)

// Uniqueness and ownership rules the database enforces as a second lock.
var (
	ErrEmailTaken            = &Error{Code: "user.email_taken"}
	ErrWorkspaceHasTransfers = &Error{Code: "workspace.has_transfers"}
	ErrTagNameTaken          = &Error{Code: "tag.name_taken"}
)
