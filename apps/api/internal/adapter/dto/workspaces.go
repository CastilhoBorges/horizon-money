package dto

import (
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// WorkspaceBody is a workspace as clients see it.
type WorkspaceBody struct {
	ID                 string           `json:"id" format:"uuid"`
	Name               string           `json:"name"`
	Currency           string           `json:"currency" example:"BRL"`
	InitialBalance     string           `json:"initial_balance" example:"250.00" doc:"The balance at the start of the initial balance date."`
	InitialBalanceDate string           `json:"initial_balance_date" format:"date" doc:"D0, the first day the workspace tracks."`
	ForecastDivisor    int              `json:"forecast_divisor" doc:"Days (28–31) the monthly forecast is divided by."`
	BalanceScale       BalanceScaleBody `json:"balance_scale"`
	Archived           bool             `json:"archived"`
}

// BalanceScaleBody is a workspace's three lines that rate each day's end balance.
type BalanceScaleBody struct {
	Comfortable string `json:"comfortable" doc:"The lowest balance rated comfortable."`
	Low         string `json:"low" doc:"The lowest balance rated ok; from zero up to it a day is low."`
	Critical    string `json:"critical" doc:"The lowest balance rated negative; below it a day is critical."`
}

// Workspace maps a workspace.
func Workspace(w domain.Workspace) WorkspaceBody {
	c := w.Currency
	return WorkspaceBody{
		ID: w.ID.String(), Name: w.Name, Currency: c.Code(), InitialBalance: w.InitialBalance.Format(c),
		InitialBalanceDate: w.Start.String(), ForecastDivisor: w.ForecastDivisor, Archived: w.Archived,
		BalanceScale: BalanceScaleBody{
			Comfortable: w.Scale.Comfortable.Format(c), Low: w.Scale.Low.Format(c), Critical: w.Scale.Critical.Format(c),
		},
	}
}

// ListWorkspacesOutputBody is a list of workspaces.
type ListWorkspacesOutputBody struct {
	Workspaces []WorkspaceBody `json:"workspaces"`
}

// Workspaces maps a list of workspaces.
func Workspaces(list []domain.Workspace) ListWorkspacesOutputBody {
	out := ListWorkspacesOutputBody{Workspaces: make([]WorkspaceBody, 0, len(list))}
	for _, w := range list {
		out.Workspaces = append(out.Workspaces, Workspace(w))
	}
	return out
}

// CreateWorkspaceInputBody is a new workspace.
type CreateWorkspaceInputBody struct {
	Name               string `json:"name"`
	Currency           string `json:"currency" example:"BRL" doc:"ISO 4217 code."`
	InitialBalance     string `json:"initial_balance" example:"250.00" doc:"Today's balance, or the balance at the start of initial_balance_date."`
	InitialBalanceDate string `json:"initial_balance_date,omitempty" example:"2026-11-01" doc:"D0 (YYYY-MM-DD); today in the user's timezone when left out."`
}

// Input is the use case's input.
func (b CreateWorkspaceInputBody) Input() (app.NewWorkspaceInput, error) {
	start, err := OptionalDate(b.InitialBalanceDate)
	if err != nil {
		return app.NewWorkspaceInput{}, err
	}
	return app.NewWorkspaceInput{Name: b.Name, Currency: b.Currency, InitialBalance: b.InitialBalance, Start: start}, nil
}

// UpdateWorkspaceInputBody is a change to a workspace; a field left out keeps its value.
type UpdateWorkspaceInputBody struct {
	Name               *string             `json:"name,omitempty"`
	Currency           *string             `json:"currency,omitempty" doc:"Only while the workspace has no movements or transfers; stored amounts keep their written numbers."`
	InitialBalance     *string             `json:"initial_balance,omitempty"`
	InitialBalanceDate *string             `json:"initial_balance_date,omitempty" doc:"Moving it later is refused while a one-off movement or a transfer would fall before it."`
	ForecastDivisor    *int                `json:"forecast_divisor,omitempty"`
	BalanceScale       *BalanceScaleStruct `json:"balance_scale,omitempty"`
	Archived           *bool               `json:"archived,omitempty" doc:"Archived workspaces leave the lists by default."`
}

// BalanceScaleStruct is a change to a workspace's balance scale; a line left out keeps its value.
type BalanceScaleStruct struct {
	Comfortable *string `json:"comfortable,omitempty"`
	Low         *string `json:"low,omitempty"`
	Critical    *string `json:"critical,omitempty"`
}

// Change is the use case's input.
func (b UpdateWorkspaceInputBody) Change() (app.WorkspaceChange, error) {
	ch := app.WorkspaceChange{
		Name: b.Name, Currency: b.Currency, InitialBalance: b.InitialBalance,
		ForecastDivisor: b.ForecastDivisor, Archived: b.Archived,
	}
	if b.BalanceScale != nil {
		ch.Comfortable, ch.Low, ch.Critical = b.BalanceScale.Comfortable, b.BalanceScale.Low, b.BalanceScale.Critical
	}
	if b.InitialBalanceDate != nil {
		d, err := domain.ParseDate(*b.InitialBalanceDate)
		if err != nil {
			return app.WorkspaceChange{}, err
		}
		ch.Start = &d
	}
	return ch, nil
}

// ForecastBody is a workspace's daily forecast.
type ForecastBody struct {
	Currency        string         `json:"currency"`
	ForecastDivisor int            `json:"forecast_divisor"`
	DailyValue      string         `json:"daily_value" doc:"The sum of the monthly amounts divided by the divisor, applied to every day after today."`
	Categories      []CategoryBody `json:"categories"`
}

// CategoryBody is one forecast category.
type CategoryBody struct {
	Name          string `json:"name"`
	MonthlyAmount string `json:"monthly_amount" example:"1000.00"`
}

// Forecast maps a forecast.
func Forecast(f app.Forecast) ForecastBody {
	out := ForecastBody{
		Currency: f.Currency.Code(), ForecastDivisor: f.Divisor, DailyValue: f.DailyValue.Format(f.Currency),
		Categories: make([]CategoryBody, 0, len(f.Categories)),
	}
	for _, c := range f.Categories {
		out.Categories = append(out.Categories, CategoryBody{Name: c.Name, MonthlyAmount: c.MonthlyAmount.Format(f.Currency)})
	}
	return out
}

// ReplaceForecastInputBody is a workspace's new set of forecast categories.
type ReplaceForecastInputBody struct {
	Categories []CategoryBody `json:"categories" doc:"The whole new set; an empty list clears the forecast."`
}

// Input is the use case's input.
func (b ReplaceForecastInputBody) Input() []app.CategoryInput {
	out := make([]app.CategoryInput, 0, len(b.Categories))
	for _, c := range b.Categories {
		out = append(out, app.CategoryInput{Name: c.Name, MonthlyAmount: c.MonthlyAmount})
	}
	return out
}

// OptionalDate reads a YYYY-MM-DD date; empty text is the zero Date.
func OptionalDate(s string) (domain.Date, error) {
	if s == "" {
		return domain.Date{}, nil
	}
	return domain.ParseDate(s)
}
