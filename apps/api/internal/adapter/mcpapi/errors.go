package mcpapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

// refusal is what a tool answers for an error: a result with isError whose text is "<code>: <hint>". The
// hint tells the agent what to do next. An error that is not a rule of the domain is a failure of the
// server, already logged where it happened: only the request id leaves.
func refusal(ctx context.Context, err error) error {
	if rule, ok := errors.AsType[*domain.Error](err); ok {
		if hint := hints[rule.Code]; hint != "" {
			return errors.New(rule.Code + ": " + hint)
		}
		return errors.New(rule.Code)
	}
	return errors.New("internal: the server failed; try again later (request " + logging.RequestID(ctx) + ")")
}

// hints says, for every code of domain.Errors(), what an agent should do next. A test fails on a code
// without one, as the HTTP status table's test does.
var hints = map[string]string{
	// Currencies and amounts.
	"currency.unknown":                  "use an ISO 4217 code such as BRL, USD or EUR",
	"amount.invalid":                    "write the amount as decimal text, such as 45.90, with a dot and no currency symbol",
	"amount.too_many_decimals":          "the currency has fewer decimal places; round the amount the way the user would",
	"amount.too_large":                  "the amount is beyond what the server stores; check it with the user",
	"id.invalid":                        "an id is a UUID; never make one up: list the records and use one of their ids",
	"text.invalid":                      "the text must be valid UTF-8 without control characters",
	"description.too_long":              fmt.Sprintf("a description holds up to %d characters; shorten it", domain.MaxDescriptionLength),
	"date.invalid":                      "write the date as YYYY-MM-DD",
	"month.invalid":                     "write the month as YYYY-MM",
	"year.invalid":                      "write the year as YYYY",
	"movement.amount_not_positive":      "send the amount above zero; the type gives the sign (income adds, every other type subtracts)",
	"movement.type_unknown":             "use income, expense, daily, saving or card; when nothing points to one, ask the user",
	"series.frequency_unknown":          "use daily, weekly, monthly or installments",
	"series.end_before_start":           "the end date must be on or after the first occurrence",
	"series.installments_out_of_range":  fmt.Sprintf("installments take %d to %d parts", domain.MinInstallments, domain.MaxInstallments),
	"series.installment_part_too_small": "the total is too small for that many parts; check the total and the part count with the user",
	"series.not_an_occurrence":          "occurrence must be a date this series produced; read the dates with horizon_list_movements",
	"series.split_at_first_occurrence":  "from the first occurrence on is the whole series: send scope all",
	"series.invalid":                    "the series cannot be stored as asked; read it with horizon_get_movement and check the change with the user",
	"series.scope_unknown":              "the movement is a series: ask the user whether the change is for this occurrence, the following ones or all of them, then send scope (this, following or all) and occurrence",
	"series.type_change_needs_scope":    "one occurrence keeps the series' type: to change the type, ask the user whether it is for the following occurrences or all of them",
	// Workspaces, tags and transfers.
	"workspace.name_empty":                      "give the workspace a name",
	"tag.name_length":                           fmt.Sprintf("a tag name holds %d to %d characters", domain.MinTagNameLength, domain.MaxTagNameLength),
	"tag.color_unknown":                         "use gray, blue, yellow, green, red, purple, pink or brown",
	"transfer.same_workspace":                   "a transfer goes between two different workspaces; ask the user for the other one",
	"transfer.amount_not_positive":              "send the amounts above zero",
	"transfer.amount_received_required":         "the workspaces have different currencies: ask the user how much arrived, in the destination's currency; never convert it yourself",
	"workspace.forecast_divisor_out_of_range":   fmt.Sprintf("the forecast divisor is a day count from %d to %d", domain.MinForecastDivisor, domain.MaxForecastDivisor),
	"workspace.balance_thresholds_out_of_order": "the balance scale needs critical ≤ 0 ≤ low ≤ comfortable; check the three lines with the user",
	"forecast.amount_not_positive":              "every forecast category needs a monthly amount above zero",
	"forecast.name_empty":                       "give every forecast category a name",
	"horizon.months_out_of_range":               fmt.Sprintf("ask for 1 to %d months", domain.MaxHorizonMonths),
	// Not found: another user's record is not found either.
	"workspace.not_found": "no workspace of the user has this id; list them with horizon_list_workspaces and use one of their ids",
	"movement.not_found":  "no movement of the user has this id; find it with horizon_list_movements and use its movement_id",
	"transfer.not_found":  "no transfer of the user has this id; find it with horizon_get_day on its date",
	"tag.not_found":       "no tag of the user has this id; list them with horizon_list_tags and use one of their ids",
	// Dates before a workspace's start.
	"movement.before_start_date":       "the date is before the workspace's start date; read it with horizon_get_workspace and ask the user for a date on or after it, or to move the start date",
	"transfer.before_start_date":       "the date is before the start date of one of the workspaces; read them with horizon_get_workspace and use a date on or after both",
	"day.before_start_date":            "the day is before the workspace's start date; read it with horizon_get_workspace and use a day on or after it",
	"workspace.data_before_start_date": "one-off movements or transfers fall before the new start date; move or delete them first, with the user's consent, or keep the start date",
	"workspace.currency_frozen":        "the currency changes only while the workspace has no movements or transfers",
	// Lists.
	"page.limit_out_of_range": fmt.Sprintf("ask for 1 to %d lines per page", domain.MaxPageLimit),
	"page.offset_negative":    "the offset starts at 0; use the previous page's next_offset",
	"range.end_before_start":  "the last day must be on or after the first",
	// Conflicts.
	"user.email_taken":        "the email address is taken",
	"workspace.has_transfers": "the workspace takes part in transfers; delete them first, with the user's consent",
	"tag.name_taken":          "a tag with this name exists; list them with horizon_list_tags and use its id",
	// Accounts. The MCP door changes no credential, so most of these reach it only through the settings.
	"user.email_invalid":               "the email address is not valid",
	"user.display_name_length":         fmt.Sprintf("a display name holds 1 to %d characters", domain.MaxDisplayNameLength),
	"user.password_length":             "passwords are changed on the account pages, not here",
	"user.password_incorrect":          "passwords are changed on the account pages, not here",
	"user.timezone_unknown":            "use an IANA timezone name, such as America/Sao_Paulo or Europe/Lisbon",
	"user.savings_target_out_of_order": "the savings band needs its minimum at or below its maximum, both from 0 to 100",
	"percent.invalid":                  "write the percent as decimal text with up to two decimals, such as 20 or 27.5, without the % sign",
	"user.not_found":                   "the account is gone; the user must sign in again",
	"token.name_length":                "tokens are managed on the account pages, not here",
	"token.not_found":                  "tokens are managed on the account pages, not here",
	"auth.invalid_credentials":         "sign-in happens on the account pages, not here",
	"auth.signup_disabled":             "sign-up is closed on this server",
	"auth.rate_limited":                "too many attempts; wait and try again later",
}
