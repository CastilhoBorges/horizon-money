package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const workspacesTag = "Workspaces"

type workspaceOutput struct{ Body dto.WorkspaceBody }

type workspaceIDInput struct {
	ID string `path:"id" doc:"The workspace id."`
}

type listWorkspacesInput struct {
	IncludeArchived bool `query:"include_archived" doc:"Also list archived workspaces."`
}

type listWorkspacesOutput struct{ Body dto.ListWorkspacesOutputBody }

type createWorkspaceInput struct{ Body dto.CreateWorkspaceInputBody }

type updateWorkspaceInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Body dto.UpdateWorkspaceInputBody
}

type forecastOutput struct{ Body dto.ForecastBody }

type replaceForecastInput struct {
	ID   string `path:"id" doc:"The workspace id."`
	Body dto.ReplaceForecastInputBody
}

func registerWorkspaces(api huma.API, uc *app.Workspaces) {
	huma.Register(api, operation(http.MethodGet, "/workspaces", "list-workspaces", "List workspaces", workspacesTag),
		func(ctx context.Context, in *listWorkspacesInput) (*listWorkspacesOutput, error) {
			list, err := uc.List(ctx, caller(ctx), in.IncludeArchived)
			if err != nil {
				return nil, problemFrom(err)
			}
			return &listWorkspacesOutput{Body: dto.Workspaces(list)}, nil
		})

	create := operation(http.MethodPost, "/workspaces", "create-workspace", "Create a workspace", workspacesTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *createWorkspaceInput) (*workspaceOutput, error) {
		input, err := in.Body.Input()
		if err != nil {
			return nil, problemFrom(err)
		}
		w, err := uc.Create(ctx, caller(ctx), input)
		if err != nil {
			return nil, problemFrom(err)
		}
		return &workspaceOutput{Body: dto.Workspace(w)}, nil
	})

	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}", "get-workspace", "Get a workspace", workspacesTag),
		func(ctx context.Context, in *workspaceIDInput) (*workspaceOutput, error) {
			return withID(in.ID, func(id domain.ID) (*workspaceOutput, error) {
				w, err := uc.Get(ctx, caller(ctx), id)
				return &workspaceOutput{Body: dto.Workspace(w)}, err
			})
		})

	huma.Register(api, operation(http.MethodPatch, "/workspaces/{id}", "update-workspace", "Change a workspace", workspacesTag),
		func(ctx context.Context, in *updateWorkspaceInput) (*workspaceOutput, error) {
			return withID(in.ID, func(id domain.ID) (*workspaceOutput, error) {
				ch, err := in.Body.Change()
				if err != nil {
					return nil, err
				}
				w, err := uc.Update(ctx, caller(ctx), id, ch)
				return &workspaceOutput{Body: dto.Workspace(w)}, err
			})
		})

	remove := operation(http.MethodDelete, "/workspaces/{id}", "delete-workspace", "Delete a workspace with its movements", workspacesTag)
	remove.DefaultStatus = http.StatusNoContent
	huma.Register(api, remove, func(ctx context.Context, in *workspaceIDInput) (*struct{}, error) {
		return withID(in.ID, func(id domain.ID) (*struct{}, error) { return nil, uc.Delete(ctx, caller(ctx), id) })
	})

	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/forecast", "get-forecast", "Get the daily forecast", workspacesTag),
		func(ctx context.Context, in *workspaceIDInput) (*forecastOutput, error) {
			return withID(in.ID, func(id domain.ID) (*forecastOutput, error) {
				f, err := uc.Forecast(ctx, caller(ctx), id)
				return &forecastOutput{Body: dto.Forecast(f)}, err
			})
		})

	huma.Register(api, operation(http.MethodPut, "/workspaces/{id}/forecast", "set-forecast", "Replace the forecast categories", workspacesTag),
		func(ctx context.Context, in *replaceForecastInput) (*forecastOutput, error) {
			return withID(in.ID, func(id domain.ID) (*forecastOutput, error) {
				f, err := uc.ReplaceForecast(ctx, caller(ctx), id, in.Body.Input())
				return &forecastOutput{Body: dto.Forecast(f)}, err
			})
		})
}
