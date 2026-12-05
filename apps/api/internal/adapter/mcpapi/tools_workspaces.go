package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// addWorkspaceTools adds the tools of workspaces, their forecast, tags and the user's settings.
func addWorkspaceTools(s *mcp.Server, d door) {
	ws := d.app.Workspaces
	add(s, d, tool[listWorkspacesIn, dto.ListWorkspacesOutputBody]{
		name: "horizon_list_workspaces", title: "List workspaces", hints: "R",
		description: "List the user's workspaces, each with its id, currency, start date and balance scale. Archived ones only with include_archived.",
		run: func(ctx context.Context, user domain.ID, in listWorkspacesIn) (dto.ListWorkspacesOutputBody, error) {
			list, err := ws.List(ctx, user, in.IncludeArchived)
			return dto.Workspaces(list), err
		},
	})
	add(s, d, tool[WorkspaceParam, dto.WorkspaceBody]{
		name: "horizon_get_workspace", title: "Get a workspace", hints: "R",
		description: "Get one workspace: its currency, start date (initial balance date), initial balance, forecast divisor and balance scale.",
		run: func(ctx context.Context, user domain.ID, in WorkspaceParam) (dto.WorkspaceBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.WorkspaceBody, error) {
				w, err := ws.Get(ctx, user, id)
				return dto.Workspace(w), err
			})
		},
	})
	add(s, d, tool[dto.CreateWorkspaceInputBody, dto.WorkspaceBody]{
		name: "horizon_create_workspace", title: "Create a workspace",
		description: "Create a workspace with its own balance and currency. Ask the user for the name, the currency and today's balance.",
		run: func(ctx context.Context, user domain.ID, in dto.CreateWorkspaceInputBody) (dto.WorkspaceBody, error) {
			input, err := in.Input()
			if err != nil {
				return dto.WorkspaceBody{}, err
			}
			w, err := ws.Create(ctx, user, input)
			return dto.Workspace(w), err
		},
	})
	add(s, d, tool[updateWorkspaceIn, dto.WorkspaceBody]{
		name: "horizon_update_workspace", title: "Change a workspace", hints: "I",
		description: "Change a workspace's name, currency, initial balance, start date, forecast divisor or balance scale, or archive it. A field left out keeps its value.",
		run: func(ctx context.Context, user domain.ID, in updateWorkspaceIn) (dto.WorkspaceBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.WorkspaceBody, error) {
				ch, err := in.Change()
				if err != nil {
					return dto.WorkspaceBody{}, err
				}
				w, err := ws.Update(ctx, user, id, ch)
				return dto.Workspace(w), err
			})
		},
	})
	add(s, d, tool[WorkspaceParam, changed]{
		name: "horizon_delete_workspace", title: "Delete a workspace", hints: "DI",
		description: "Delete a workspace with all its movements. Ask the user to confirm first; to keep its history, archive it with horizon_update_workspace instead.",
		run: func(ctx context.Context, user domain.ID, in WorkspaceParam) (changed, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (changed, error) { return done, ws.Delete(ctx, user, id) })
		},
	})
	add(s, d, tool[WorkspaceParam, dto.ForecastBody]{
		name: "horizon_get_forecast", title: "Get the forecast", hints: "R",
		description: "Get a workspace's forecast (previsão): its monthly categories and the daily value applied to every day after today.",
		run: func(ctx context.Context, user domain.ID, in WorkspaceParam) (dto.ForecastBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.ForecastBody, error) {
				f, err := ws.Forecast(ctx, user, id)
				return dto.Forecast(f), err
			})
		},
	})
	add(s, d, tool[setForecastIn, dto.ForecastBody]{
		name: "horizon_set_forecast", title: "Replace the forecast", hints: "DI",
		description: "Replace a workspace's forecast (previsão) categories with the whole new set; an empty list clears it. Read the current set first and keep what the user did not ask to change.",
		run: func(ctx context.Context, user domain.ID, in setForecastIn) (dto.ForecastBody, error) {
			return withID(in.WorkspaceID, func(id domain.ID) (dto.ForecastBody, error) {
				f, err := ws.ReplaceForecast(ctx, user, id, in.Input())
				return dto.Forecast(f), err
			})
		},
	})

	tags := d.app.Tags
	add(s, d, tool[noInput, dto.ListTagsOutputBody]{
		name: "horizon_list_tags", title: "List tags", hints: "R",
		description: "List the user's tags, shared by every workspace, with their ids.",
		run: func(ctx context.Context, user domain.ID, _ noInput) (dto.ListTagsOutputBody, error) {
			list, err := tags.List(ctx, user)
			return dto.Tags(list), err
		},
	})
	add(s, d, tool[dto.CreateTagInputBody, dto.TagBody]{
		name: "horizon_create_tag", title: "Create a tag",
		description: "Create a tag to group movements. List the tags first: an existing one with the same name is reused, not duplicated.",
		enums:       []enum{{property: "color", values: tagColors}},
		run: func(ctx context.Context, user domain.ID, in dto.CreateTagInputBody) (dto.TagBody, error) {
			t, err := tags.Create(ctx, user, in.Name, in.Color)
			return dto.Tag(t), err
		},
	})

	accounts := d.app.Accounts
	add(s, d, tool[noInput, dto.MeBody]{
		name: "horizon_get_settings", title: "Get the settings", hints: "R",
		description: "Get the user's settings and today's date in their timezone, which decides where the forecast starts.",
		run: func(ctx context.Context, user domain.ID, _ noInput) (dto.MeBody, error) {
			p, err := accounts.Me(ctx, user)
			return dto.Me(p), err
		},
	})
	add(s, d, tool[dto.UpdateMeInputBody, dto.MeBody]{
		name: "horizon_update_settings", title: "Change the settings", hints: "I",
		description: "Change the user's display name, timezone, main currency or savings rate target band. A field left out keeps its value.",
		run: func(ctx context.Context, user domain.ID, in dto.UpdateMeInputBody) (dto.MeBody, error) {
			p, err := accounts.UpdateSettings(ctx, user, in.Change())
			return dto.Me(p), err
		},
	})
}
