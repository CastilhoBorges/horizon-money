package dto

import (
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// DayBody is one row of the balance table. Every amount is in the workspace's currency.
type DayBody struct {
	Date         string `json:"date" format:"date"`
	Income       string `json:"income"`
	Expense      string `json:"expense"`
	Daily        string `json:"daily"`
	Saving       string `json:"saving"`
	Card         string `json:"card"`
	TransfersIn  string `json:"transfers_in"`
	TransfersOut string `json:"transfers_out"`
	Forecast     string `json:"forecast" doc:"The daily forecast, which counts on days after today only."`
	EndBalance   string `json:"end_balance"`
	IsWeekend    bool   `json:"is_weekend"`
	Status       string `json:"status" doc:"comfortable, ok, low, negative or critical, on the workspace's balance scale."`
	Checked      bool   `json:"checked" doc:"Whether the day was marked as reviewed."`
}

// Day maps a row of the balance table.
func Day(r app.DayRow, c domain.Currency) DayBody {
	d, t := r.Day, r.Totals
	return DayBody{
		Date: d.Date.String(), Income: t.Income.Format(c), Expense: t.Expense.Format(c), Daily: t.Daily.Format(c),
		Saving: t.Saving.Format(c), Card: t.Card.Format(c), TransfersIn: d.TransfersIn.Format(c),
		TransfersOut: d.TransfersOut.Format(c), Forecast: d.Forecast.Format(c), EndBalance: d.End.Format(c),
		IsWeekend: d.IsWeekend, Status: string(d.Status), Checked: r.Checked,
	}
}

// DaysOutputBody is a balance table: a month or the horizon.
type DaysOutputBody struct {
	Currency string    `json:"currency"`
	Days     []DayBody `json:"days"`
}

// Days maps a balance table.
func Days(v app.DaysView) DaysOutputBody {
	out := DaysOutputBody{Currency: v.Currency.Code(), Days: make([]DayBody, 0, len(v.Days))}
	for _, r := range v.Days {
		out.Days = append(out.Days, Day(r, v.Currency))
	}
	return out
}

// DayTransferBody is a transfer as a day of one of its workspaces shows it.
type DayTransferBody struct {
	TransferID       string `json:"transfer_id" format:"uuid"`
	Direction        string `json:"direction" doc:"in when the money arrives in this workspace, out when it leaves."`
	Amount           string `json:"amount" doc:"In this workspace's currency."`
	OtherWorkspaceID string `json:"other_workspace_id" format:"uuid"`
	Description      string `json:"description"`
}

// DayDetailOutputBody is a day's row with its movements and transfers.
type DayDetailOutputBody struct {
	Currency  string            `json:"currency"`
	Day       DayBody           `json:"day"`
	Movements []LineBody        `json:"movements"`
	Transfers []DayTransferBody `json:"transfers"`
}

// DayDetail maps a day's detail.
func DayDetail(d app.DayDetail) DayDetailOutputBody {
	out := DayDetailOutputBody{
		Currency: d.Currency.Code(), Day: Day(d.Day, d.Currency),
		Movements: make([]LineBody, 0, len(d.Movements)), Transfers: make([]DayTransferBody, 0, len(d.Transfers)),
	}
	for _, l := range d.Movements {
		out.Movements = append(out.Movements, Line(l, d.Currency))
	}
	for _, t := range d.Transfers {
		direction := "out"
		if t.Incoming {
			direction = "in"
		}
		out.Transfers = append(out.Transfers, DayTransferBody{
			TransferID: t.ID.String(), Direction: direction, Amount: t.Amount.Format(d.Currency),
			OtherWorkspaceID: t.OtherWorkspaceID.String(), Description: t.Description,
		})
	}
	return out
}

// CalculationsBody is the calculations of a month or a year (§4.10, §4.11).
type CalculationsBody struct {
	Income            string  `json:"income"`
	Expense           string  `json:"expense"`
	Daily             string  `json:"daily"`
	Saving            string  `json:"saving"`
	Card              string  `json:"card"`
	TransfersIn       string  `json:"transfers_in"`
	TransfersOut      string  `json:"transfers_out"`
	ForecastDays      int     `json:"forecast_days" doc:"The days after today that carry the forecast."`
	ForecastRemaining string  `json:"forecast_remaining"`
	ElapsedDays       int     `json:"elapsed_days" doc:"The days average_daily divides by."`
	Performance       string  `json:"performance" doc:"Income minus every cost and the remaining forecast."`
	PerformanceLabel  string  `json:"performance_label" doc:"money_left or short."`
	SavingsRate       *string `json:"savings_rate" doc:"Savings as a percent of income, such as 27.14; null when there is no income."`
	SavingsBand       *string `json:"savings_band" doc:"below, within or above the caller's target band; null when there is no rate."`
	CostOfLiving      string  `json:"cost_of_living"`
	CostLabel         string  `json:"cost_label" doc:"within_income or above_income."`
	AverageDaily      *string `json:"average_daily" doc:"Daily spending per elapsed day; null when no day has elapsed."`
}

// Calculations maps the calculations of a month or a year.
func Calculations(c domain.Calculations, cur domain.Currency) CalculationsBody {
	t := c.Totals
	out := CalculationsBody{
		Income: t.Income.Format(cur), Expense: t.Expense.Format(cur), Daily: t.Daily.Format(cur),
		Saving: t.Saving.Format(cur), Card: t.Card.Format(cur),
		TransfersIn: c.TransfersIn.Format(cur), TransfersOut: c.TransfersOut.Format(cur),
		ForecastDays: c.ForecastDays, ForecastRemaining: c.ForecastRemaining.Format(cur), ElapsedDays: c.ElapsedDays,
		Performance: c.Performance.Format(cur), PerformanceLabel: string(c.PerformanceLabel),
		CostOfLiving: c.CostOfLiving.Format(cur), CostLabel: string(c.CostLabel),
	}
	if c.SavingsRate != nil {
		rate, band := c.SavingsRate.Format(), string(c.SavingsBand)
		out.SavingsRate, out.SavingsBand = &rate, &band
	}
	if c.AverageDaily != nil {
		average := c.AverageDaily.Format(cur)
		out.AverageDaily = &average
	}
	return out
}

// MonthSummaryBody is one month's summary.
type MonthSummaryBody struct {
	Month         string `json:"month" example:"2026-11"`
	DailyForecast string `json:"daily_forecast" doc:"The daily value of the forecast, to compare with average_daily."`
	CalculationsBody
}

// MonthSummary maps one month's summary.
func MonthSummary(m domain.MonthSummary, c domain.Currency) MonthSummaryBody {
	return MonthSummaryBody{
		Month: m.Month.String(), DailyForecast: m.DailyForecast.Format(c), CalculationsBody: Calculations(m.Calculations, c),
	}
}

// MonthSummaryOutputBody is a month's summary with its currency.
type MonthSummaryOutputBody struct {
	Currency string `json:"currency"`
	MonthSummaryBody
}

// MonthSummaryView maps a month's summary with its currency.
func MonthSummaryView(v app.MonthSummaryView) MonthSummaryOutputBody {
	return MonthSummaryOutputBody{Currency: v.Currency.Code(), MonthSummaryBody: MonthSummary(v.MonthSummary, v.Currency)}
}

// YearSummaryOutputBody is a year's summary, month by month.
type YearSummaryOutputBody struct {
	Currency string             `json:"currency"`
	Year     int                `json:"year"`
	Months   []MonthSummaryBody `json:"months" doc:"The 12 months; future months are projections that include the forecast."`
	Totals   CalculationsBody   `json:"totals" doc:"The year's calculations, computed from the sums of its months."`
}

// YearSummary maps a year's summary.
func YearSummary(v app.YearSummaryView) YearSummaryOutputBody {
	out := YearSummaryOutputBody{
		Currency: v.Currency.Code(), Year: v.Year, Months: make([]MonthSummaryBody, 0, len(v.Months)),
		Totals: Calculations(v.Calculations, v.Currency),
	}
	for _, m := range v.Months {
		out.Months = append(out.Months, MonthSummary(m, v.Currency))
	}
	return out
}

// TagTotalsBody is a month's totals per movement type for one tag, or for the untagged movements.
type TagTotalsBody struct {
	Income  string `json:"income"`
	Expense string `json:"expense"`
	Daily   string `json:"daily"`
	Saving  string `json:"saving"`
	Card    string `json:"card"`
}

func tagTotals(t domain.Totals, c domain.Currency) TagTotalsBody {
	return TagTotalsBody{
		Income: t.Income.Format(c), Expense: t.Expense.Format(c), Daily: t.Daily.Format(c),
		Saving: t.Saving.Format(c), Card: t.Card.Format(c),
	}
}

// TagSummaryRow is one tag's totals in a month.
type TagSummaryRow struct {
	TagID string `json:"tag_id" format:"uuid"`
	Name  string `json:"name"`
	Color string `json:"color"`
	TagTotalsBody
}

// TagsSummaryOutputBody is a month's totals per tag.
type TagsSummaryOutputBody struct {
	Currency string          `json:"currency"`
	Month    string          `json:"month"`
	Tags     []TagSummaryRow `json:"tags" doc:"The tags with a movement in the month, by name. A movement with several tags counts under each."`
	Untagged TagTotalsBody   `json:"untagged"`
}

// TagTotals maps a month's totals per tag.
func TagTotals(v app.TagTotals) TagsSummaryOutputBody {
	out := TagsSummaryOutputBody{
		Currency: v.Currency.Code(), Month: v.Month.String(), Tags: make([]TagSummaryRow, 0, len(v.Tags)),
		Untagged: tagTotals(v.Untagged, v.Currency),
	}
	for _, t := range v.Tags {
		out.Tags = append(out.Tags, TagSummaryRow{
			TagID: t.Tag.ID.String(), Name: t.Tag.Name, Color: string(t.Tag.Color), TagTotalsBody: tagTotals(t.Totals, v.Currency),
		})
	}
	return out
}

// OptionalMonth reads a YYYY-MM month; empty text is no month.
func OptionalMonth(s string) (*domain.Month, error) {
	if s == "" {
		return nil, nil
	}
	m, err := domain.ParseMonth(s)
	if err != nil {
		return nil, err
	}
	return &m, nil
}
