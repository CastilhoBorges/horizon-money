package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// addViewTools adds the read tools of the balance: tables, days, summaries and lists.
func addViewTools(s *mcp.Server, d door) {
	views := d.app.Views
	add(s, d, tool[listMovementsIn, dto.ListMovementsOutputBody]{
		name: "horizon_list_movements", title: "List movements", hints: "R",
		description: "List a workspace's movement lines in a date range, by date, one page at a time; filter by type or tag. A series shows one line per occurrence, with the occurrence's date to edit or delete it.",
		enums:       []enum{typeEnum},
		text:        linesText,
		run: func(ctx context.Context, user domain.ID, in listMovementsIn) (dto.ListMovementsOutputBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.ListMovementsOutputBody, error) {
				q, err := dto.MovementsQuery{
					From: in.From, To: in.To, Type: in.Type, TagID: in.TagID, Limit: in.Limit, Offset: in.Offset,
				}.Query(id)
				if err != nil {
					return dto.ListMovementsOutputBody{}, err
				}
				page, err := views.Movements(ctx, user, q)
				return dto.Lines(page), err
			})
		},
	})
	add(s, d, tool[monthTableIn, dto.DaysOutputBody]{
		name: "horizon_get_month_table", title: "The balance table of a month", hints: "R",
		description: "The day-by-day balance table of a month: each day's totals per type, transfers, forecast, end balance and status on the balance scale.",
		enums:       []enum{typeEnum},
		text:        daysText,
		run: func(ctx context.Context, user domain.ID, in monthTableIn) (dto.DaysOutputBody, error) {
			return withMonth(in.WorkspaceID, in.Month, func(id domain.ID, month domain.Month) (dto.DaysOutputBody, error) {
				v, err := views.Month(ctx, user, id, month, domain.MovementType(in.Type))
				return dto.Days(v), err
			})
		},
	})
	add(s, d, tool[horizonIn, dto.DaysOutputBody]{
		name: "horizon_get_horizon", title: "The balance over the coming months", hints: "R",
		description: "The day-by-day balance table over the coming months, from the current month unless from is given: where the balance is heading.",
		text:        daysText,
		run: func(ctx context.Context, user domain.ID, in horizonIn) (dto.DaysOutputBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.DaysOutputBody, error) {
				from, err := dto.OptionalMonth(in.From)
				if err != nil {
					return dto.DaysOutputBody{}, err
				}
				v, err := views.Horizon(ctx, user, id, from, in.Months)
				return dto.Days(v), err
			})
		},
	})
	add(s, d, tool[dayDetailIn, dto.DayDetailOutputBody]{
		name: "horizon_get_day", title: "The detail of a day", hints: "R",
		description: "A day's row of the balance table with its movement lines and transfers, and their ids.",
		enums:       []enum{typeEnum},
		run: func(ctx context.Context, user domain.ID, in dayDetailIn) (dto.DayDetailOutputBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.DayDetailOutputBody, error) {
				day, err := domain.ParseDate(in.Date)
				if err != nil {
					return dto.DayDetailOutputBody{}, err
				}
				v, err := views.Day(ctx, user, id, day, domain.MovementType(in.Type))
				return dto.DayDetail(v), err
			})
		},
	})
	add(s, d, tool[monthIn, dto.MonthSummaryOutputBody]{
		name: "horizon_get_month_summary", title: "The summary of a month", hints: "R",
		description: "A month's totals and calculations: performance, savings rate against the target band, cost of living, and average daily spending against the daily forecast.",
		run: func(ctx context.Context, user domain.ID, in monthIn) (dto.MonthSummaryOutputBody, error) {
			return withMonth(in.WorkspaceID, in.Month, func(id domain.ID, month domain.Month) (dto.MonthSummaryOutputBody, error) {
				v, err := views.MonthSummary(ctx, user, id, month)
				return dto.MonthSummaryView(v), err
			})
		},
	})
	add(s, d, tool[yearIn, dto.YearSummaryOutputBody]{
		name: "horizon_get_year_summary", title: "The summary of a year", hints: "R",
		description: "A year's summary month by month, with the year's totals. Future months are projections that include the forecast.",
		text:        yearText,
		run: func(ctx context.Context, user domain.ID, in yearIn) (dto.YearSummaryOutputBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.YearSummaryOutputBody, error) {
				year, err := domain.ParseYear(in.Year)
				if err != nil {
					return dto.YearSummaryOutputBody{}, err
				}
				v, err := views.YearSummary(ctx, user, id, year)
				return dto.YearSummary(v), err
			})
		},
	})
	add(s, d, tool[monthIn, dto.TagsSummaryOutputBody]{
		name: "horizon_get_tag_totals", title: "The totals of a month per tag", hints: "R",
		description: "A month's totals per type for each tag, and for the untagged movements. A movement with several tags counts under each.",
		text:        tagTotalsText,
		run: func(ctx context.Context, user domain.ID, in monthIn) (dto.TagsSummaryOutputBody, error) {
			return withMonth(in.WorkspaceID, in.Month, func(id domain.ID, month domain.Month) (dto.TagsSummaryOutputBody, error) {
				v, err := views.TagTotals(ctx, user, id, month)
				return dto.TagTotals(v), err
			})
		},
	})
}

// withMonth parses a workspace id and a month and runs the tool's use case with them.
func withMonth[O any](rawID, rawMonth string, fn func(domain.ID, domain.Month) (O, error)) (O, error) {
	return withID(rawID, func(id domain.ID) (O, error) {
		month, err := domain.ParseMonth(rawMonth)
		if err != nil {
			var zero O
			return zero, err
		}
		return fn(id, month)
	})
}
