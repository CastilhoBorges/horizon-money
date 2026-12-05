package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const movementsTag = "Movements"

type movementOutput struct{ Body dto.MovementBody }

type createMovementInput struct {
	WorkspaceID string `path:"id" doc:"The workspace id."`
	Body        dto.CreateMovementInputBody
}

// targetInput addresses a one-off by its id, or an occurrence of a series by its id, occurrence and scope.
type targetInput struct {
	ID         string `path:"id" doc:"The movement id."`
	Occurrence string `query:"occurrence" doc:"For a series: the date the series produced for the occurrence (its original date, as the lists return it)."`
	Scope      string `query:"scope" doc:"For a series: this, following or all."`
}

type updateMovementInput struct {
	ID         string `path:"id" doc:"The movement id."`
	Occurrence string `query:"occurrence" doc:"For a series: the date the series produced for the occurrence (its original date, as the lists return it)."`
	Scope      string `query:"scope" doc:"For a series: this, following or all."`
	Body       dto.UpdateMovementInputBody
}

type listMovementsInput struct {
	WorkspaceID string `path:"id" doc:"The workspace id."`
	From        string `query:"from" required:"true" example:"2026-11-01" doc:"First day, inclusive. Days before the initial balance date never count."`
	To          string `query:"to" required:"true" example:"2026-11-30" doc:"Last day, inclusive."`
	Type        string `query:"type" doc:"Only this movement type."`
	TagID       string `query:"tag_id" doc:"Only movements with this tag."`
	Limit       int    `query:"limit" doc:"Page size, 1–200; 50 when left out."`
	Offset      int    `query:"offset" doc:"Lines to skip; the previous page's next_offset."`
}

type listMovementsOutput struct{ Body dto.ListMovementsOutputBody }

func registerMovements(api huma.API, uc *app.Movements, views *app.Views) {
	create := operation(http.MethodPost, "/workspaces/{id}/movements", "create-movement", "Log a movement or a series", movementsTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *createMovementInput) (*movementOutput, error) {
		return withID(in.WorkspaceID, func(workspaceID domain.ID) (*movementOutput, error) {
			input, err := in.Body.Input(workspaceID)
			if err != nil {
				return nil, err
			}
			m, err := uc.Create(ctx, caller(ctx), input)
			return &movementOutput{Body: dto.Movement(m)}, err
		})
	})

	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/movements", "list-movements",
		"List the movements of a date range", movementsTag), listMovements(views))

	huma.Register(api, operation(http.MethodGet, "/movements/{id}", "get-movement", "Get a movement or a series", movementsTag),
		func(ctx context.Context, in *struct {
			ID string `path:"id" doc:"The movement id."`
		},
		) (*movementOutput, error) {
			return withID(in.ID, func(id domain.ID) (*movementOutput, error) {
				m, err := uc.Get(ctx, caller(ctx), id)
				return &movementOutput{Body: dto.Movement(m)}, err
			})
		})

	update := operation(http.MethodPatch, "/movements/{id}", "update-movement", "Change a movement, or occurrences of a series", movementsTag)
	update.DefaultStatus = http.StatusNoContent
	huma.Register(api, update, func(ctx context.Context, in *updateMovementInput) (*struct{}, error) {
		target, err := dto.Target(in.ID, in.Occurrence, in.Scope)
		if err != nil {
			return nil, problemFrom(err)
		}
		ch, err := in.Body.Change()
		if err != nil {
			return nil, problemFrom(err)
		}
		if err := uc.Update(ctx, caller(ctx), target, ch); err != nil {
			return nil, problemFrom(err)
		}
		return nil, nil
	})

	remove := operation(http.MethodDelete, "/movements/{id}", "delete-movement", "Delete a movement, or occurrences of a series", movementsTag)
	remove.DefaultStatus = http.StatusNoContent
	huma.Register(api, remove, func(ctx context.Context, in *targetInput) (*struct{}, error) {
		target, err := dto.Target(in.ID, in.Occurrence, in.Scope)
		if err != nil {
			return nil, problemFrom(err)
		}
		if err := uc.Delete(ctx, caller(ctx), target); err != nil {
			return nil, problemFrom(err)
		}
		return nil, nil
	})
}

func listMovements(views *app.Views) func(context.Context, *listMovementsInput) (*listMovementsOutput, error) {
	return func(ctx context.Context, in *listMovementsInput) (*listMovementsOutput, error) {
		return withID(in.WorkspaceID, func(workspaceID domain.ID) (*listMovementsOutput, error) {
			q := app.LinesQuery{WorkspaceID: workspaceID, Type: domain.MovementType(in.Type), Limit: in.Limit, Offset: in.Offset}
			var err error
			if q.From, err = domain.ParseDate(in.From); err != nil {
				return nil, err
			}
			if q.To, err = domain.ParseDate(in.To); err != nil {
				return nil, err
			}
			if in.TagID != "" {
				if q.TagID, err = domain.ParseID(in.TagID); err != nil {
					return nil, err
				}
			}
			page, err := views.Movements(ctx, caller(ctx), q)
			if err != nil {
				return nil, err
			}
			return &listMovementsOutput{Body: dto.Lines(page)}, nil
		})
	}
}
