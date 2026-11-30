package app

import (
	"context"
	"slices"
	"strings"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// ledgerData is everything one request needs to read a workspace: its records as loaded, the ledger built
// from them and today in the caller's timezone.
type ledgerData struct {
	workspace domain.Workspace
	user      domain.User
	today     domain.Date
	movements []domain.Movement
	edits     map[domain.ID][]domain.OccurrenceEdit
	transfers []domain.Transfer
	ledger    domain.Ledger
}

// loadLedger builds the workspace's ledger up to the date to, once per request (§4.9).
func (s *Views) loadLedger(ctx context.Context, userID, workspaceID domain.ID, to domain.Date) (ledgerData, error) {
	r := s.repos()
	w, err := r.Workspaces.Get(ctx, userID, workspaceID)
	if err != nil {
		return ledgerData{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	today, user, err := s.today(ctx, userID)
	if err != nil {
		return ledgerData{}, err
	}
	categories, err := r.Workspaces.ForecastCategories(ctx, userID, workspaceID)
	if err != nil {
		return ledgerData{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	movements, edits, err := r.Movements.ForLedger(ctx, userID, workspaceID, to)
	if err != nil {
		return ledgerData{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	transfers, err := r.Transfers.ListForWorkspace(ctx, userID, workspaceID, domain.Date{}, to)
	if err != nil {
		return ledgerData{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	ledger, err := domain.NewLedger(w, categories, movements, edits, transfers, to)
	if err != nil {
		return ledgerData{}, err
	}
	return ledgerData{
		workspace: w, user: user, today: today, movements: movements, edits: edits, transfers: transfers, ledger: ledger,
	}, nil
}

// DayRow is one row of the balance table with its checked mark.
type DayRow struct {
	domain.Day
	Checked bool
}

// DaysView is a balance table with the currency of its amounts.
type DaysView struct {
	Currency domain.Currency
	Days     []DayRow
}

// Month is the balance table of one month, from D0 on (§4.9). A type keeps only that type's total in each
// row, while the end balances stay the full balance; an empty type keeps every total.
func (s *Views) Month(ctx context.Context, userID, workspaceID domain.ID, month domain.Month, kind domain.MovementType) (DaysView, error) {
	v, err := s.days(ctx, userID, workspaceID, month, 1, kind)
	return v, s.finish(ctx, "views.month", err)
}

// Horizon is the balance table over a number of months starting with from (§4.9). A nil from is the
// current month in the caller's timezone. The months are 1 to domain.MaxHorizonMonths.
func (s *Views) Horizon(ctx context.Context, userID, workspaceID domain.ID, from *domain.Month, months int) (DaysView, error) {
	v, err := s.horizon(ctx, userID, workspaceID, from, months)
	return v, s.finish(ctx, "views.horizon", err)
}

func (s *Views) horizon(ctx context.Context, userID, workspaceID domain.ID, from *domain.Month, count int) (DaysView, error) {
	if count < 1 || count > domain.MaxHorizonMonths {
		return DaysView{}, domain.ErrHorizonOutOfRange
	}
	if from != nil {
		return s.days(ctx, userID, workspaceID, *from, count, "")
	}
	// The current month needs today, which only the loaded caller can tell.
	today, _, err := s.today(ctx, userID)
	if err != nil {
		return DaysView{}, err
	}
	return s.days(ctx, userID, workspaceID, domain.MonthOf(today), count, "")
}

// days is the balance table of count months from first.
func (s *Views) days(ctx context.Context, userID, workspaceID domain.ID, first domain.Month, count int, kind domain.MovementType) (DaysView, error) {
	if err := kind.ValidateFilter(); err != nil {
		return DaysView{}, err
	}
	data, err := s.loadLedger(ctx, userID, workspaceID, first.Add(count-1).Last())
	if err != nil {
		return DaysView{}, err
	}
	days, err := data.ledger.Horizon(first, count, data.today)
	if err != nil {
		return DaysView{}, err
	}
	return s.view(ctx, userID, data, days, kind)
}

// view marks the checked days and applies the type filter to the rows' totals.
func (s *Views) view(ctx context.Context, userID domain.ID, data ledgerData, days []domain.Day, kind domain.MovementType) (DaysView, error) {
	out := DaysView{Currency: data.workspace.Currency, Days: make([]DayRow, 0, len(days))}
	if len(days) == 0 {
		return out, nil
	}
	checked, err := s.repos().CheckedDays.List(ctx, userID, data.workspace.ID, days[0].Date, days[len(days)-1].Date)
	if err != nil {
		return DaysView{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	marked := make(map[domain.Date]bool, len(checked))
	for _, d := range checked {
		marked[d] = true
	}
	for _, d := range days {
		d.Totals = d.Totals.Only(kind)
		out.Days = append(out.Days, DayRow{Day: d, Checked: marked[d.Date]})
	}
	return out, nil
}

// DayTransfer is a transfer on a day, seen from one workspace and in its currency.
type DayTransfer struct {
	ID               domain.ID
	Incoming         bool
	Amount           domain.Amount
	OtherWorkspaceID domain.ID
	Description      string
}

// DayDetail is one day of a workspace: its balance row, its movement lines and its transfers.
type DayDetail struct {
	Currency  domain.Currency
	Day       DayRow
	Movements []domain.MovementLine
	Transfers []DayTransfer
}

// Day is the detail of one day (§4.12). The forecast shows in the row on days after today only. The type
// filter narrows the row's totals and the movement lines; transfers always show. A day before D0 is refused.
func (s *Views) Day(ctx context.Context, userID, workspaceID domain.ID, day domain.Date, kind domain.MovementType) (DayDetail, error) {
	d, err := s.day(ctx, userID, workspaceID, day, kind)
	return d, s.finish(ctx, "views.day", err)
}

func (s *Views) day(ctx context.Context, userID, workspaceID domain.ID, day domain.Date, kind domain.MovementType) (DayDetail, error) {
	if err := kind.ValidateFilter(); err != nil {
		return DayDetail{}, err
	}
	data, err := s.loadLedger(ctx, userID, workspaceID, day)
	if err != nil {
		return DayDetail{}, err
	}
	if day.Before(data.workspace.Start) {
		return DayDetail{}, domain.ErrDayBeforeStart
	}
	view, err := s.view(ctx, userID, data, data.ledger.Days(day, day, data.today), kind)
	if err != nil {
		return DayDetail{}, err
	}
	lines, err := domain.MovementLines(data.movements, data.edits, day, day)
	if err != nil {
		return DayDetail{}, err
	}
	out := DayDetail{Currency: view.Currency, Day: view.Days[0], Movements: []domain.MovementLine{}, Transfers: []DayTransfer{}}
	for _, l := range lines {
		if kind == "" || l.Type == kind {
			out.Movements = append(out.Movements, l)
		}
	}
	for _, t := range data.transfers {
		if leg, other, ok := t.Leg(data.workspace.ID); ok && t.Date == day {
			out.Transfers = append(out.Transfers, DayTransfer{
				ID: t.ID, Incoming: leg.Incoming, Amount: leg.Amount, OtherWorkspaceID: other, Description: t.Description,
			})
		}
	}
	return out, nil
}

// MonthSummaryView is a monthly summary with the currency of its amounts.
type MonthSummaryView struct {
	Currency domain.Currency
	domain.MonthSummary
}

// MonthSummary is the monthly view of a workspace (§4.10), rated on the caller's savings target.
func (s *Views) MonthSummary(ctx context.Context, userID, workspaceID domain.ID, month domain.Month) (MonthSummaryView, error) {
	v, err := s.monthSummary(ctx, userID, workspaceID, month)
	return v, s.finish(ctx, "views.month_summary", err)
}

func (s *Views) monthSummary(ctx context.Context, userID, workspaceID domain.ID, month domain.Month) (MonthSummaryView, error) {
	data, err := s.loadLedger(ctx, userID, workspaceID, month.Last())
	if err != nil {
		return MonthSummaryView{}, err
	}
	summary := data.ledger.MonthSummary(month, data.today, data.user.SavingsTarget)
	return MonthSummaryView{Currency: data.workspace.Currency, MonthSummary: summary}, nil
}

// YearSummaryView is a yearly summary with the currency of its amounts.
type YearSummaryView struct {
	Currency domain.Currency
	domain.YearSummary
}

// YearSummary is the yearly view of a workspace (§4.11): the 12 months and the year's totals.
func (s *Views) YearSummary(ctx context.Context, userID, workspaceID domain.ID, year int) (YearSummaryView, error) {
	v, err := s.yearSummary(ctx, userID, workspaceID, year)
	return v, s.finish(ctx, "views.year_summary", err)
}

func (s *Views) yearSummary(ctx context.Context, userID, workspaceID domain.ID, year int) (YearSummaryView, error) {
	december, err := domain.NewMonth(year, 12)
	if err != nil {
		return YearSummaryView{}, domain.ErrInvalidYear
	}
	data, err := s.loadLedger(ctx, userID, workspaceID, december.Last())
	if err != nil {
		return YearSummaryView{}, err
	}
	summary, err := data.ledger.YearSummary(year, data.today, data.user.SavingsTarget)
	if err != nil {
		return YearSummaryView{}, err
	}
	return YearSummaryView{Currency: data.workspace.Currency, YearSummary: summary}, nil
}

// TagTotal is what one tag adds up to in a month.
type TagTotal struct {
	Tag    domain.Tag
	Totals domain.Totals
}

// TagTotals are a month's totals per tag.
type TagTotals struct {
	Currency domain.Currency
	Month    domain.Month
	Tags     []TagTotal
	Untagged domain.Totals
}

// TagTotals sums a month's movement lines per tag (§4.12), from D0 on. A line with several tags counts under
// each; tags with no line in the month are left out, and the rest come sorted by name.
func (s *Views) TagTotals(ctx context.Context, userID, workspaceID domain.ID, month domain.Month) (TagTotals, error) {
	t, err := s.tagTotals(ctx, userID, workspaceID, month)
	return t, s.finish(ctx, "views.tag_totals", err)
}

func (s *Views) tagTotals(ctx context.Context, userID, workspaceID domain.ID, month domain.Month) (TagTotals, error) {
	data, err := s.loadLedger(ctx, userID, workspaceID, month.Last())
	if err != nil {
		return TagTotals{}, err
	}
	out := TagTotals{Currency: data.workspace.Currency, Month: month, Tags: []TagTotal{}}
	from := month.First()
	if from.Before(data.workspace.Start) {
		from = data.workspace.Start
	}
	lines, err := domain.MovementLines(data.movements, data.edits, from, month.Last())
	if err != nil {
		return TagTotals{}, err
	}
	byTag, untagged := domain.TotalsByTag(lines)
	out.Untagged = untagged
	if len(byTag) == 0 {
		return out, nil
	}
	tags, err := s.repos().Tags.List(ctx, userID)
	if err != nil {
		return TagTotals{}, err
	}
	for _, t := range tags {
		if totals, ok := byTag[t.ID]; ok {
			out.Tags = append(out.Tags, TagTotal{Tag: t, Totals: totals})
		}
	}
	slices.SortStableFunc(out.Tags, func(a, b TagTotal) int {
		return strings.Compare(strings.ToLower(a.Tag.Name), strings.ToLower(b.Tag.Name))
	})
	return out, nil
}
