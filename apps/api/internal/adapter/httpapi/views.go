package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const viewsTag = "Views"

type daysOutput struct{ Body dto.DaysOutputBody }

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

type dayDetailOutput struct{ Body dto.DayDetailOutputBody }

type monthSummaryOutput struct{ Body dto.MonthSummaryOutputBody }

type yearSummaryOutput struct{ Body dto.YearSummaryOutputBody }

type monthPathInput struct {
	ID    string `path:"id" doc:"The workspace id."`
	Month string `path:"month" doc:"The month, YYYY-MM."`
}

type yearPathInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Year string `path:"year" doc:"The year, YYYY."`
}

type tagsSummaryInput struct {
	ID    string `path:"id" doc:"The workspace id."`
	Month string `query:"month" required:"true" example:"2026-11" doc:"The month, YYYY-MM."`
}

type tagsSummaryOutput struct{ Body dto.TagsSummaryOutputBody }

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
			return &daysOutput{Body: dto.Days(v)}, nil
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
			return &daysOutput{Body: dto.Days(v)}, nil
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
			return &dayDetailOutput{Body: dto.DayDetail(d)}, nil
		})
	}
}

func monthSummary(views *app.Views) func(context.Context, *monthPathInput) (*monthSummaryOutput, error) {
	return func(ctx context.Context, in *monthPathInput) (*monthSummaryOutput, error) {
		return monthView(ctx, in.ID, in.Month, views.MonthSummary, func(v app.MonthSummaryView) *monthSummaryOutput {
			return &monthSummaryOutput{Body: dto.MonthSummaryView(v)}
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
			return &yearSummaryOutput{Body: dto.YearSummary(v)}, nil
		})
	}
}

func tagsSummary(views *app.Views) func(context.Context, *tagsSummaryInput) (*tagsSummaryOutput, error) {
	return func(ctx context.Context, in *tagsSummaryInput) (*tagsSummaryOutput, error) {
		return monthView(ctx, in.ID, in.Month, views.TagTotals, func(v app.TagTotals) *tagsSummaryOutput {
			return &tagsSummaryOutput{Body: dto.TagTotals(v)}
		})
	}
}

// monthView runs a view of one month of a workspace for the caller and maps its result.
func monthView[V, O any](
	ctx context.Context, rawID, rawMonth string,
	view func(context.Context, domain.ID, domain.ID, domain.Month) (V, error), out func(V) *O,
) (*O, error) {
	return withMonth(rawID, rawMonth, func(id domain.ID, month domain.Month) (*O, error) {
		v, err := view(ctx, caller(ctx), id, month)
		if err != nil {
			return nil, err
		}
		return out(v), nil
	})
}
