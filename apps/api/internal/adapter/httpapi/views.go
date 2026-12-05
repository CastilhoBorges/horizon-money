package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const viewsTag = "Views"

// dayBody is one row of the balance table. Every amount is in the workspace's currency.
type dayBody struct {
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

func dayDTO(r app.DayRow, c domain.Currency) dayBody {
	d, t := r.Day, r.Totals
	return dayBody{
		Date: d.Date.String(), Income: t.Income.Format(c), Expense: t.Expense.Format(c), Daily: t.Daily.Format(c),
		Saving: t.Saving.Format(c), Card: t.Card.Format(c), TransfersIn: d.TransfersIn.Format(c),
		TransfersOut: d.TransfersOut.Format(c), Forecast: d.Forecast.Format(c), EndBalance: d.End.Format(c),
		IsWeekend: d.IsWeekend, Status: string(d.Status), Checked: r.Checked,
	}
}

type daysOutput struct {
	Body struct {
		Currency string    `json:"currency"`
		Days     []dayBody `json:"days"`
	}
}

func daysDTO(v app.DaysView) *daysOutput {
	out := &daysOutput{}
	out.Body.Currency = v.Currency.Code()
	out.Body.Days = make([]dayBody, 0, len(v.Days))
	for _, r := range v.Days {
		out.Body.Days = append(out.Body.Days, dayDTO(r, v.Currency))
	}
	return out
}

type monthTableInput struct {
	ID    string `path:"id" doc:"The workspace id."`
	Month string `query:"month" required:"true" example:"2026-11" doc:"The month, YYYY-MM."`
	Type  string `query:"type" doc:"Keep only this movement type's total in each row; the end balances stay the full balance."`
}

type horizonInput struct {
	ID     string `path:"id" doc:"The workspace id."`
	From   string `query:"from" example:"2026-11" doc:"The first month, YYYY-MM; the current month when left out."`
	Months int    `query:"months" default:"3" doc:"How many months, 1–12; 3 when left out (domain.DefaultHorizonMonths, pinned by a test)."`
}

type dayInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Date string `path:"date" doc:"The day, YYYY-MM-DD."`
	Type string `query:"type" doc:"Only this movement type, in the row's totals and the movement lines."`
}

type dayTransferBody struct {
	TransferID       string `json:"transfer_id" format:"uuid"`
	Direction        string `json:"direction" doc:"in when the money arrives in this workspace, out when it leaves."`
	Amount           string `json:"amount" doc:"In this workspace's currency."`
	OtherWorkspaceID string `json:"other_workspace_id" format:"uuid"`
	Description      string `json:"description"`
}

type dayDetailOutput struct {
	Body struct {
		Currency  string            `json:"currency"`
		Day       dayBody           `json:"day"`
		Movements []lineBody        `json:"movements"`
		Transfers []dayTransferBody `json:"transfers"`
	}
}

func dayDetailDTO(d app.DayDetail) *dayDetailOutput {
	out := &dayDetailOutput{}
	out.Body.Currency, out.Body.Day = d.Currency.Code(), dayDTO(d.Day, d.Currency)
	out.Body.Movements = make([]lineBody, 0, len(d.Movements))
	for _, l := range d.Movements {
		out.Body.Movements = append(out.Body.Movements, lineDTO(l, d.Currency))
	}
	out.Body.Transfers = make([]dayTransferBody, 0, len(d.Transfers))
	for _, t := range d.Transfers {
		direction := "out"
		if t.Incoming {
			direction = "in"
		}
		out.Body.Transfers = append(out.Body.Transfers, dayTransferBody{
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

func calculationsDTO(c domain.Calculations, cur domain.Currency) CalculationsBody {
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

func monthSummaryDTO(m domain.MonthSummary, c domain.Currency) MonthSummaryBody {
	return MonthSummaryBody{
		Month: m.Month.String(), DailyForecast: m.DailyForecast.Format(c), CalculationsBody: calculationsDTO(m.Calculations, c),
	}
}

type monthSummaryOutput struct {
	Body struct {
		Currency string `json:"currency"`
		MonthSummaryBody
	}
}

type yearSummaryOutput struct {
	Body struct {
		Currency string             `json:"currency"`
		Year     int                `json:"year"`
		Months   []MonthSummaryBody `json:"months" doc:"The 12 months; future months are projections that include the forecast."`
		Totals   CalculationsBody   `json:"totals" doc:"The year's calculations, computed from the sums of its months."`
	}
}

type monthPathInput struct {
	ID    string `path:"id" doc:"The workspace id."`
	Month string `path:"month" doc:"The month, YYYY-MM."`
}

type yearPathInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Year string `path:"year" doc:"The year, YYYY."`
}

// TagTotalsBody is a month's totals per movement type for one tag, or for the untagged movements.
type TagTotalsBody struct {
	Income  string `json:"income"`
	Expense string `json:"expense"`
	Daily   string `json:"daily"`
	Saving  string `json:"saving"`
	Card    string `json:"card"`
}

func tagTotalsDTO(t domain.Totals, c domain.Currency) TagTotalsBody {
	return TagTotalsBody{
		Income: t.Income.Format(c), Expense: t.Expense.Format(c), Daily: t.Daily.Format(c),
		Saving: t.Saving.Format(c), Card: t.Card.Format(c),
	}
}

type tagSummaryRow struct {
	TagID string `json:"tag_id" format:"uuid"`
	Name  string `json:"name"`
	Color string `json:"color"`
	TagTotalsBody
}

type tagsSummaryInput struct {
	ID    string `path:"id" doc:"The workspace id."`
	Month string `query:"month" required:"true" example:"2026-11" doc:"The month, YYYY-MM."`
}

type tagsSummaryOutput struct {
	Body struct {
		Currency string          `json:"currency"`
		Month    string          `json:"month"`
		Tags     []tagSummaryRow `json:"tags" doc:"The tags with a movement in the month, by name. A movement with several tags counts under each."`
		Untagged TagTotalsBody   `json:"untagged"`
	}
}

func registerViews(api huma.API, views *app.Views) {
	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/days", "get-month-table",
		"The balance table of a month", viewsTag), monthTable(views))
	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/days/{date}", "get-day",
		"The detail of a day", viewsTag), dayDetail(views))
	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/horizon", "get-horizon",
		"The balance table over the coming months", viewsTag), horizon(views))
	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/months/{month}", "get-month-summary",
		"The summary of a month", viewsTag), monthSummary(views))
	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/years/{year}", "get-year-summary",
		"The summary of a year", viewsTag), yearSummary(views))
	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/tags-summary", "get-tags-summary",
		"The totals of a month per tag", viewsTag), tagsSummary(views))
}

// withMonth parses the workspace id and the month of a request and runs the handler's use case with them.
func withMonth[O any](rawID, rawMonth string, fn func(domain.ID, domain.Month) (*O, error)) (*O, error) {
	return withID(rawID, func(id domain.ID) (*O, error) {
		month, err := domain.ParseMonth(rawMonth)
		if err != nil {
			return nil, err
		}
		return fn(id, month)
	})
}

func monthTable(views *app.Views) func(context.Context, *monthTableInput) (*daysOutput, error) {
	return func(ctx context.Context, in *monthTableInput) (*daysOutput, error) {
		return withMonth(in.ID, in.Month, func(id domain.ID, month domain.Month) (*daysOutput, error) {
			v, err := views.Month(ctx, caller(ctx), id, month, domain.MovementType(in.Type))
			if err != nil {
				return nil, err
			}
			return daysDTO(v), nil
		})
	}
}

func horizon(views *app.Views) func(context.Context, *horizonInput) (*daysOutput, error) {
	return func(ctx context.Context, in *horizonInput) (*daysOutput, error) {
		return withID(in.ID, func(id domain.ID) (*daysOutput, error) {
			var from *domain.Month
			if in.From != "" {
				m, err := domain.ParseMonth(in.From)
				if err != nil {
					return nil, err
				}
				from = &m
			}
			v, err := views.Horizon(ctx, caller(ctx), id, from, in.Months)
			if err != nil {
				return nil, err
			}
			return daysDTO(v), nil
		})
	}
}

func dayDetail(views *app.Views) func(context.Context, *dayInput) (*dayDetailOutput, error) {
	return func(ctx context.Context, in *dayInput) (*dayDetailOutput, error) {
		return withID(in.ID, func(id domain.ID) (*dayDetailOutput, error) {
			day, err := domain.ParseDate(in.Date)
			if err != nil {
				return nil, err
			}
			d, err := views.Day(ctx, caller(ctx), id, day, domain.MovementType(in.Type))
			if err != nil {
				return nil, err
			}
			return dayDetailDTO(d), nil
		})
	}
}

func monthSummary(views *app.Views) func(context.Context, *monthPathInput) (*monthSummaryOutput, error) {
	return func(ctx context.Context, in *monthPathInput) (*monthSummaryOutput, error) {
		return withMonth(in.ID, in.Month, func(id domain.ID, month domain.Month) (*monthSummaryOutput, error) {
			v, err := views.MonthSummary(ctx, caller(ctx), id, month)
			if err != nil {
				return nil, err
			}
			out := &monthSummaryOutput{}
			out.Body.Currency, out.Body.MonthSummaryBody = v.Currency.Code(), monthSummaryDTO(v.MonthSummary, v.Currency)
			return out, nil
		})
	}
}

func yearSummary(views *app.Views) func(context.Context, *yearPathInput) (*yearSummaryOutput, error) {
	return func(ctx context.Context, in *yearPathInput) (*yearSummaryOutput, error) {
		return withID(in.ID, func(id domain.ID) (*yearSummaryOutput, error) {
			year, err := domain.ParseYear(in.Year)
			if err != nil {
				return nil, err
			}
			v, err := views.YearSummary(ctx, caller(ctx), id, year)
			if err != nil {
				return nil, err
			}
			out := &yearSummaryOutput{}
			out.Body.Currency, out.Body.Year = v.Currency.Code(), v.Year
			out.Body.Months = make([]MonthSummaryBody, 0, len(v.Months))
			for _, m := range v.Months {
				out.Body.Months = append(out.Body.Months, monthSummaryDTO(m, v.Currency))
			}
			out.Body.Totals = calculationsDTO(v.Calculations, v.Currency)
			return out, nil
		})
	}
}

func tagsSummary(views *app.Views) func(context.Context, *tagsSummaryInput) (*tagsSummaryOutput, error) {
	return func(ctx context.Context, in *tagsSummaryInput) (*tagsSummaryOutput, error) {
		return withMonth(in.ID, in.Month, func(id domain.ID, month domain.Month) (*tagsSummaryOutput, error) {
			v, err := views.TagTotals(ctx, caller(ctx), id, month)
			if err != nil {
				return nil, err
			}
			out := &tagsSummaryOutput{}
			out.Body.Currency, out.Body.Month = v.Currency.Code(), v.Month.String()
			out.Body.Tags = make([]tagSummaryRow, 0, len(v.Tags))
			for _, t := range v.Tags {
				out.Body.Tags = append(out.Body.Tags, tagSummaryRow{
					TagID: t.Tag.ID.String(), Name: t.Tag.Name, Color: string(t.Tag.Color), TagTotalsBody: tagTotalsDTO(t.Totals, v.Currency),
				})
			}
			out.Body.Untagged = tagTotalsDTO(v.Untagged, v.Currency)
			return out, nil
		})
	}
}
