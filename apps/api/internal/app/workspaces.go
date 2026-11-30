package app

import (
	"context"
	"slices"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Workspaces are the use cases of a user's workspaces and their daily forecast (§4.3, §4.7).
type Workspaces struct{ core }

// NewWorkspaceInput creates a workspace. Amounts are decimal text in the workspace's currency, and a zero
// Start means today in the caller's timezone.
type NewWorkspaceInput struct {
	Name           string
	Currency       string
	InitialBalance string
	Start          domain.Date
}

// WorkspaceChange edits a workspace. A nil field stays as it is. Amounts are decimal text in the
// workspace's currency, the new one when Currency changes too.
type WorkspaceChange struct {
	Name            *string
	Currency        *string
	InitialBalance  *string
	Start           *domain.Date
	ForecastDivisor *int
	Comfortable     *string
	Low             *string
	Critical        *string
	Archived        *bool
}

// Forecast is a workspace's daily forecast: its categories and the daily value they give (§4.7).
type Forecast struct {
	Currency   domain.Currency
	Divisor    int
	DailyValue domain.Amount
	Categories []domain.ForecastCategory
}

// CategoryInput is one forecast category, its amount as decimal text in the workspace's currency.
type CategoryInput struct {
	Name          string
	MonthlyAmount string
}

// DatedItem names a stored record by kind ("movement" or "transfer"), id and date.
type DatedItem struct {
	Kind string
	ID   domain.ID
	Date domain.Date
}

// DataBeforeStartError refuses moving D0 later while records would fall before it, and lists them. It
// carries the workspace.data_before_start_date code.
type DataBeforeStartError struct{ Items []DatedItem }

func (e *DataBeforeStartError) Error() string { return domain.ErrDataBeforeStart.Code }

// Unwrap gives the domain code, so the doors map it like any other rule.
func (e *DataBeforeStartError) Unwrap() error { return domain.ErrDataBeforeStart }

// Create makes a workspace. Its balance scale and divisor start at their defaults.
func (s *Workspaces) Create(ctx context.Context, userID domain.ID, in NewWorkspaceInput) (domain.Workspace, error) {
	w, err := s.create(ctx, userID, in)
	return w, s.finish(ctx, "workspaces.create", err)
}

func (s *Workspaces) create(ctx context.Context, userID domain.ID, in NewWorkspaceInput) (domain.Workspace, error) {
	c, err := domain.ParseCurrency(in.Currency)
	if err != nil {
		return domain.Workspace{}, err
	}
	balance, err := domain.ParseAmount(in.InitialBalance, c)
	if err != nil {
		return domain.Workspace{}, err
	}
	start := in.Start
	if start.IsZero() {
		if start, _, err = s.today(ctx, userID); err != nil {
			return domain.Workspace{}, err
		}
	}
	// The store applies the seeded divisor; any divisor in range lets the check cover the rest.
	draft := domain.Workspace{
		Name: in.Name, Currency: c, InitialBalance: balance, Start: start,
		Scale: domain.DefaultBalanceScale(c), ForecastDivisor: domain.MaxForecastDivisor,
	}
	if err := draft.Validate(); err != nil {
		return domain.Workspace{}, err
	}
	w, err := s.repos().Workspaces.Create(ctx, userID, port.NewWorkspace{Name: in.Name, Currency: c, InitialBalance: balance, Start: start})
	if err != nil {
		return domain.Workspace{}, err
	}
	s.log.InfoContext(ctx, "workspaces.create.created", "workspace_id", w.ID.String())
	return w, nil
}

// Get returns one of the caller's workspaces.
func (s *Workspaces) Get(ctx context.Context, userID, id domain.ID) (domain.Workspace, error) {
	w, err := s.repos().Workspaces.Get(ctx, userID, id)
	return w, s.finish(ctx, "workspaces.get", notFound(err, domain.ErrWorkspaceNotFound))
}

// List returns the caller's workspaces in creation order, the archived ones only when asked.
func (s *Workspaces) List(ctx context.Context, userID domain.ID, includeArchived bool) ([]domain.Workspace, error) {
	return s.repos().Workspaces.List(ctx, userID, includeArchived)
}

// Update applies a change to a workspace in one transaction (§4.3):
//   - moving D0 later is refused while a one-off movement or a transfer would fall before it;
//   - the currency changes only while the workspace has no movements or transfers, and then every stored
//     amount keeps its written number (spec decision 5).
func (s *Workspaces) Update(ctx context.Context, userID, id domain.ID, ch WorkspaceChange) (domain.Workspace, error) {
	var out domain.Workspace
	err := s.store.InTx(ctx, func(r port.Repositories) error {
		w, err := r.Workspaces.Get(ctx, userID, id)
		if err != nil {
			return notFound(err, domain.ErrWorkspaceNotFound)
		}
		previousStart := w.Start
		categories, err := s.changeCurrency(ctx, r, userID, &w, ch.Currency)
		if err != nil {
			return err
		}
		if err := applyWorkspaceChange(&w, ch); err != nil {
			return err
		}
		if err := w.Validate(); err != nil {
			return err
		}
		if w.Start.After(previousStart) {
			if err := dataBeforeStart(ctx, r, userID, w); err != nil {
				return err
			}
		}
		if err := r.Workspaces.Update(ctx, userID, w); err != nil {
			return err
		}
		if categories != nil {
			if err := r.Workspaces.ReplaceForecastCategories(ctx, userID, id, categories); err != nil {
				return err
			}
		}
		if ch.Archived != nil {
			if err := r.Workspaces.SetArchived(ctx, userID, id, *ch.Archived); err != nil {
				return err
			}
			w.Archived = *ch.Archived
		}
		out = w
		return nil
	})
	if err == nil {
		s.log.InfoContext(ctx, "workspaces.update.updated", "workspace_id", id.String())
	}
	return out, s.finish(ctx, "workspaces.update", err)
}

// changeCurrency switches w to a new currency when asked, keeping the written number of every stored
// amount, and returns the rescaled forecast categories to store (nil when the currency stays).
func (s *Workspaces) changeCurrency(ctx context.Context, r port.Repositories, userID domain.ID, w *domain.Workspace, code *string) ([]domain.ForecastCategory, error) {
	if code == nil {
		return nil, nil
	}
	to, err := domain.ParseCurrency(*code)
	if err != nil || to == w.Currency {
		return nil, err
	}
	hasData, err := r.Workspaces.HasData(ctx, userID, w.ID)
	if err != nil {
		return nil, err
	}
	if hasData {
		return nil, domain.ErrCurrencyFrozen
	}
	categories, err := r.Workspaces.ForecastCategories(ctx, userID, w.ID)
	if err != nil {
		return nil, err
	}
	from := w.Currency
	amounts := []*domain.Amount{&w.InitialBalance, &w.Scale.Comfortable, &w.Scale.Low, &w.Scale.Critical}
	for i := range categories {
		amounts = append(amounts, &categories[i].MonthlyAmount)
	}
	for _, a := range amounts {
		if *a, err = a.Rescale(from, to); err != nil {
			return nil, err
		}
	}
	w.Currency = to
	return categories, nil
}

// applyWorkspaceChange sets the plain fields of a change on w, amounts read in w's (new) currency.
func applyWorkspaceChange(w *domain.Workspace, ch WorkspaceChange) error {
	if ch.Name != nil {
		w.Name = *ch.Name
	}
	if ch.Start != nil {
		w.Start = *ch.Start
	}
	if ch.ForecastDivisor != nil {
		w.ForecastDivisor = *ch.ForecastDivisor
	}
	for _, field := range []struct {
		text   *string
		amount *domain.Amount
	}{
		{ch.InitialBalance, &w.InitialBalance},
		{ch.Comfortable, &w.Scale.Comfortable},
		{ch.Low, &w.Scale.Low},
		{ch.Critical, &w.Scale.Critical},
	} {
		if field.text == nil {
			continue
		}
		a, err := domain.ParseAmount(*field.text, w.Currency)
		if err != nil {
			return err
		}
		*field.amount = a
	}
	return nil
}

// dataBeforeStart refuses a D0 with one-off movements or transfers dated before it.
func dataBeforeStart(ctx context.Context, r port.Repositories, userID domain.ID, w domain.Workspace) error {
	before := w.Start.AddDays(-1)
	movements, _, err := r.Movements.ForLedger(ctx, userID, w.ID, before)
	if err != nil {
		return err
	}
	transfers, err := r.Transfers.ListForWorkspace(ctx, userID, w.ID, domain.Date{}, before)
	if err != nil {
		return err
	}
	var items []DatedItem
	for _, m := range movements {
		if m.Series == nil && m.Entry.Date.Before(w.Start) {
			items = append(items, DatedItem{Kind: "movement", ID: m.ID, Date: m.Entry.Date})
		}
	}
	for _, t := range transfers {
		items = append(items, DatedItem{Kind: "transfer", ID: t.ID, Date: t.Date})
	}
	if len(items) == 0 {
		return nil
	}
	slices.SortFunc(items, func(a, b DatedItem) int { return a.Date.Compare(b.Date) })
	return &DataBeforeStartError{Items: items}
}

// Delete removes a workspace with its movements, categories and checked days. A workspace with transfers
// is refused (workspace.has_transfers).
func (s *Workspaces) Delete(ctx context.Context, userID, id domain.ID) error {
	err := notFound(s.repos().Workspaces.Delete(ctx, userID, id), domain.ErrWorkspaceNotFound)
	if err == nil {
		s.log.InfoContext(ctx, "workspaces.delete.deleted", "workspace_id", id.String())
	}
	return s.finish(ctx, "workspaces.delete", err)
}

// Forecast returns the workspace's forecast categories and the daily value they give.
func (s *Workspaces) Forecast(ctx context.Context, userID, id domain.ID) (Forecast, error) {
	f, err := s.forecast(ctx, s.repos(), userID, id)
	return f, s.finish(ctx, "workspaces.forecast", err)
}

func (s *Workspaces) forecast(ctx context.Context, r port.Repositories, userID, id domain.ID) (Forecast, error) {
	w, err := r.Workspaces.Get(ctx, userID, id)
	if err != nil {
		return Forecast{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	categories, err := r.Workspaces.ForecastCategories(ctx, userID, id)
	if err != nil {
		return Forecast{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	monthly := make([]domain.Amount, 0, len(categories))
	for _, c := range categories {
		monthly = append(monthly, c.MonthlyAmount)
	}
	daily, err := domain.DailyValue(monthly, w.ForecastDivisor)
	if err != nil {
		return Forecast{}, err
	}
	return Forecast{Currency: w.Currency, Divisor: w.ForecastDivisor, DailyValue: daily, Categories: categories}, nil
}

// ReplaceForecast swaps the workspace's forecast categories for a new set, whole.
func (s *Workspaces) ReplaceForecast(ctx context.Context, userID, id domain.ID, in []CategoryInput) (Forecast, error) {
	var out Forecast
	err := s.store.InTx(ctx, func(r port.Repositories) error {
		w, err := r.Workspaces.Get(ctx, userID, id)
		if err != nil {
			return notFound(err, domain.ErrWorkspaceNotFound)
		}
		categories := make([]domain.ForecastCategory, 0, len(in))
		for _, c := range in {
			amount, err := domain.ParseAmount(c.MonthlyAmount, w.Currency)
			if err != nil {
				return err
			}
			category := domain.ForecastCategory{Name: c.Name, MonthlyAmount: amount}
			if err := category.Validate(); err != nil {
				return err
			}
			categories = append(categories, category)
		}
		if err := r.Workspaces.ReplaceForecastCategories(ctx, userID, id, categories); err != nil {
			return err
		}
		out, err = s.forecast(ctx, r, userID, id)
		return err
	})
	if err == nil {
		s.log.InfoContext(ctx, "workspaces.forecast.replaced", "workspace_id", id.String())
	}
	return out, s.finish(ctx, "workspaces.forecast", err)
}
