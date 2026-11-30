package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const workspacesTag = "Workspaces"

// workspaceBody is a workspace as clients see it.
type workspaceBody struct {
	ID                 string           `json:"id" format:"uuid"`
	Name               string           `json:"name"`
	Currency           string           `json:"currency" example:"BRL"`
	InitialBalance     string           `json:"initial_balance" example:"250.00" doc:"The balance at the start of the initial balance date."`
	InitialBalanceDate string           `json:"initial_balance_date" format:"date" doc:"D0, the first day the workspace tracks."`
	ForecastDivisor    int              `json:"forecast_divisor" doc:"Days (28–31) the monthly forecast is divided by."`
	BalanceScale       balanceScaleBody `json:"balance_scale"`
	Archived           bool             `json:"archived"`
}

type balanceScaleBody struct {
	Comfortable string `json:"comfortable" doc:"The lowest balance rated comfortable."`
	Low         string `json:"low" doc:"The lowest balance rated ok; from zero up to it a day is low."`
	Critical    string `json:"critical" doc:"The lowest balance rated negative; below it a day is critical."`
}

func workspaceDTO(w domain.Workspace) workspaceBody {
	c := w.Currency
	return workspaceBody{
		ID: w.ID.String(), Name: w.Name, Currency: c.Code(), InitialBalance: w.InitialBalance.Format(c),
		InitialBalanceDate: w.Start.String(), ForecastDivisor: w.ForecastDivisor, Archived: w.Archived,
		BalanceScale: balanceScaleBody{
			Comfortable: w.Scale.Comfortable.Format(c), Low: w.Scale.Low.Format(c), Critical: w.Scale.Critical.Format(c),
		},
	}
}

type workspaceOutput struct{ Body workspaceBody }

type workspaceIDInput struct {
	ID string `path:"id" doc:"The workspace id."`
}

type listWorkspacesInput struct {
	IncludeArchived bool `query:"include_archived" doc:"Also list archived workspaces."`
}

type listWorkspacesOutput struct {
	Body struct {
		Workspaces []workspaceBody `json:"workspaces"`
	}
}

type createWorkspaceInput struct {
	Body struct {
		Name               string `json:"name"`
		Currency           string `json:"currency" example:"BRL" doc:"ISO 4217 code."`
		InitialBalance     string `json:"initial_balance" example:"250.00" doc:"Today's balance, or the balance at the start of initial_balance_date."`
		InitialBalanceDate string `json:"initial_balance_date,omitempty" example:"2026-11-01" doc:"D0 (YYYY-MM-DD); today in the user's timezone when left out."`
	}
}

type updateWorkspaceInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Body struct {
		Name               *string `json:"name,omitempty"`
		Currency           *string `json:"currency,omitempty" doc:"Only while the workspace has no movements or transfers; stored amounts keep their written numbers."`
		InitialBalance     *string `json:"initial_balance,omitempty"`
		InitialBalanceDate *string `json:"initial_balance_date,omitempty" doc:"Moving it later is refused while a one-off movement or a transfer would fall before it."`
		ForecastDivisor    *int    `json:"forecast_divisor,omitempty"`
		BalanceScale       *struct {
			Comfortable *string `json:"comfortable,omitempty"`
			Low         *string `json:"low,omitempty"`
			Critical    *string `json:"critical,omitempty"`
		} `json:"balance_scale,omitempty"`
		Archived *bool `json:"archived,omitempty" doc:"Archived workspaces leave the lists by default."`
	}
}

type forecastBody struct {
	Currency        string         `json:"currency"`
	ForecastDivisor int            `json:"forecast_divisor"`
	DailyValue      string         `json:"daily_value" doc:"The sum of the monthly amounts divided by the divisor, applied to every day after today."`
	Categories      []categoryBody `json:"categories"`
}

type categoryBody struct {
	Name          string `json:"name"`
	MonthlyAmount string `json:"monthly_amount" example:"1000.00"`
}

type forecastOutput struct{ Body forecastBody }

type replaceForecastInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Body struct {
		Categories []categoryBody `json:"categories" doc:"The whole new set; an empty list clears the forecast."`
	}
}

func forecastDTO(f app.Forecast) forecastBody {
	out := forecastBody{
		Currency: f.Currency.Code(), ForecastDivisor: f.Divisor, DailyValue: f.DailyValue.Format(f.Currency),
		Categories: make([]categoryBody, 0, len(f.Categories)),
	}
	for _, c := range f.Categories {
		out.Categories = append(out.Categories, categoryBody{Name: c.Name, MonthlyAmount: c.MonthlyAmount.Format(f.Currency)})
	}
	return out
}

func registerWorkspaces(api huma.API, uc *app.Workspaces) {
	huma.Register(api, operation(http.MethodGet, "/workspaces", "list-workspaces", "List workspaces", workspacesTag), listWorkspaces(uc))

	create := operation(http.MethodPost, "/workspaces", "create-workspace", "Create a workspace", workspacesTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, createWorkspace(uc))

	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}", "get-workspace", "Get a workspace", workspacesTag),
		func(ctx context.Context, in *workspaceIDInput) (*workspaceOutput, error) {
			return withID(in.ID, func(id domain.ID) (*workspaceOutput, error) {
				w, err := uc.Get(ctx, caller(ctx), id)
				return &workspaceOutput{Body: workspaceDTO(w)}, err
			})
		})

	huma.Register(api, operation(http.MethodPatch, "/workspaces/{id}", "update-workspace", "Change a workspace", workspacesTag), updateWorkspace(uc))

	remove := operation(http.MethodDelete, "/workspaces/{id}", "delete-workspace", "Delete a workspace with its movements", workspacesTag)
	remove.DefaultStatus = http.StatusNoContent
	huma.Register(api, remove, func(ctx context.Context, in *workspaceIDInput) (*struct{}, error) {
		return withID(in.ID, func(id domain.ID) (*struct{}, error) { return nil, uc.Delete(ctx, caller(ctx), id) })
	})

	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/forecast", "get-forecast", "Get the daily forecast", workspacesTag),
		func(ctx context.Context, in *workspaceIDInput) (*forecastOutput, error) {
			return withID(in.ID, func(id domain.ID) (*forecastOutput, error) {
				f, err := uc.Forecast(ctx, caller(ctx), id)
				return &forecastOutput{Body: forecastDTO(f)}, err
			})
		})

	huma.Register(api, operation(http.MethodPut, "/workspaces/{id}/forecast", "set-forecast", "Replace the forecast categories", workspacesTag),
		func(ctx context.Context, in *replaceForecastInput) (*forecastOutput, error) {
			return withID(in.ID, func(id domain.ID) (*forecastOutput, error) {
				categories := make([]app.CategoryInput, 0, len(in.Body.Categories))
				for _, c := range in.Body.Categories {
					categories = append(categories, app.CategoryInput{Name: c.Name, MonthlyAmount: c.MonthlyAmount})
				}
				f, err := uc.ReplaceForecast(ctx, caller(ctx), id, categories)
				return &forecastOutput{Body: forecastDTO(f)}, err
			})
		})
}

func listWorkspaces(uc *app.Workspaces) func(context.Context, *listWorkspacesInput) (*listWorkspacesOutput, error) {
	return func(ctx context.Context, in *listWorkspacesInput) (*listWorkspacesOutput, error) {
		list, err := uc.List(ctx, caller(ctx), in.IncludeArchived)
		if err != nil {
			return nil, problemFrom(err)
		}
		out := &listWorkspacesOutput{}
		out.Body.Workspaces = make([]workspaceBody, 0, len(list))
		for _, w := range list {
			out.Body.Workspaces = append(out.Body.Workspaces, workspaceDTO(w))
		}
		return out, nil
	}
}

func createWorkspace(uc *app.Workspaces) func(context.Context, *createWorkspaceInput) (*workspaceOutput, error) {
	return func(ctx context.Context, in *createWorkspaceInput) (*workspaceOutput, error) {
		start, err := optionalDate(in.Body.InitialBalanceDate)
		if err != nil {
			return nil, problemFrom(err)
		}
		w, err := uc.Create(ctx, caller(ctx), app.NewWorkspaceInput{
			Name: in.Body.Name, Currency: in.Body.Currency, InitialBalance: in.Body.InitialBalance, Start: start,
		})
		if err != nil {
			return nil, problemFrom(err)
		}
		return &workspaceOutput{Body: workspaceDTO(w)}, nil
	}
}

func updateWorkspace(uc *app.Workspaces) func(context.Context, *updateWorkspaceInput) (*workspaceOutput, error) {
	return func(ctx context.Context, in *updateWorkspaceInput) (*workspaceOutput, error) {
		return withID(in.ID, func(id domain.ID) (*workspaceOutput, error) {
			ch, err := workspaceChange(in)
			if err != nil {
				return nil, err
			}
			w, err := uc.Update(ctx, caller(ctx), id, ch)
			return &workspaceOutput{Body: workspaceDTO(w)}, err
		})
	}
}

func workspaceChange(in *updateWorkspaceInput) (app.WorkspaceChange, error) {
	b := in.Body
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

// optionalDate reads a YYYY-MM-DD date; empty text is the zero Date.
func optionalDate(s string) (domain.Date, error) {
	if s == "" {
		return domain.Date{}, nil
	}
	return domain.ParseDate(s)
}
