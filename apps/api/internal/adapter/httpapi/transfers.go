package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const transfersTag = "Transfers"

type transferOutput struct{ Body dto.TransferBody }

type transferIDInput struct {
	ID string `path:"id" doc:"The transfer id."`
}

type createTransferInput struct{ Body dto.CreateTransferInputBody }

func registerTransfers(api huma.API, uc *app.Transfers) {
	create := operation(http.MethodPost, "/transfers", "create-transfer", "Create a transfer between two workspaces", transfersTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *createTransferInput) (*transferOutput, error) {
		input, err := in.Body.Input()
		if err != nil {
			return nil, problemFrom(err)
		}
		v, err := uc.Create(ctx, caller(ctx), input)
		if err != nil {
			return nil, problemFrom(err)
		}
		return &transferOutput{Body: dto.Transfer(v)}, nil
	})

	huma.Register(api, operation(http.MethodGet, "/transfers/{id}", "get-transfer", "Get a transfer", transfersTag),
		func(ctx context.Context, in *transferIDInput) (*transferOutput, error) {
			return withID(in.ID, func(id domain.ID) (*transferOutput, error) {
				v, err := uc.Get(ctx, caller(ctx), id)
				return &transferOutput{Body: dto.Transfer(v)}, err
			})
		})

	remove := operation(http.MethodDelete, "/transfers/{id}", "delete-transfer", "Delete a transfer", transfersTag)
	remove.DefaultStatus = http.StatusNoContent
	huma.Register(api, remove, func(ctx context.Context, in *transferIDInput) (*struct{}, error) {
		return withID(in.ID, func(id domain.ID) (*struct{}, error) { return nil, uc.Delete(ctx, caller(ctx), id) })
	})
}
