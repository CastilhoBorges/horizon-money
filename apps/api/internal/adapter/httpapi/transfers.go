package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const transfersTag = "Transfers"

// transferBody is a transfer as clients see it.
type transferBody struct {
	ID               string `json:"id" format:"uuid"`
	FromWorkspaceID  string `json:"from_workspace_id" format:"uuid"`
	ToWorkspaceID    string `json:"to_workspace_id" format:"uuid"`
	AmountSent       string `json:"amount_sent" example:"500.00" doc:"In the source workspace's currency."`
	CurrencySent     string `json:"currency_sent" example:"BRL"`
	AmountReceived   string `json:"amount_received" example:"90.00" doc:"In the destination workspace's currency."`
	CurrencyReceived string `json:"currency_received" example:"USD"`
	Date             string `json:"date" format:"date"`
	Description      string `json:"description"`
}

func transferDTO(v app.TransferView) transferBody {
	return transferBody{
		ID: v.ID.String(), FromWorkspaceID: v.FromWorkspaceID.String(), ToWorkspaceID: v.ToWorkspaceID.String(),
		AmountSent: v.AmountSent.Format(v.CurrencySent), CurrencySent: v.CurrencySent.Code(),
		AmountReceived: v.AmountReceived.Format(v.CurrencyReceived), CurrencyReceived: v.CurrencyReceived.Code(),
		Date: v.Date.String(), Description: v.Description,
	}
}

type transferOutput struct{ Body transferBody }

type transferIDInput struct {
	ID string `path:"id" doc:"The transfer id."`
}

type createTransferInput struct {
	Body struct {
		FromWorkspaceID string `json:"from_workspace_id" doc:"A workspace of the caller."`
		ToWorkspaceID   string `json:"to_workspace_id" doc:"Another workspace of the caller."`
		AmountSent      string `json:"amount_sent" example:"500.00" doc:"In the source workspace's currency."`
		AmountReceived  string `json:"amount_received,omitempty" example:"90.00" doc:"In the destination workspace's currency; optional when both share a currency, then it equals amount_sent."`
		Date            string `json:"date" example:"2026-11-20" doc:"YYYY-MM-DD; not before either workspace's start date."`
		Description     string `json:"description,omitempty"`
	}
}

func registerTransfers(api huma.API, uc *app.Transfers) {
	create := operation(http.MethodPost, "/transfers", "create-transfer", "Create a transfer between two workspaces", transfersTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, createTransfer(uc))

	huma.Register(api, operation(http.MethodGet, "/transfers/{id}", "get-transfer", "Get a transfer", transfersTag),
		func(ctx context.Context, in *transferIDInput) (*transferOutput, error) {
			return withID(in.ID, func(id domain.ID) (*transferOutput, error) {
				v, err := uc.Get(ctx, caller(ctx), id)
				return &transferOutput{Body: transferDTO(v)}, err
			})
		})

	remove := operation(http.MethodDelete, "/transfers/{id}", "delete-transfer", "Delete a transfer", transfersTag)
	remove.DefaultStatus = http.StatusNoContent
	huma.Register(api, remove, func(ctx context.Context, in *transferIDInput) (*struct{}, error) {
		return withID(in.ID, func(id domain.ID) (*struct{}, error) { return nil, uc.Delete(ctx, caller(ctx), id) })
	})
}

func createTransfer(uc *app.Transfers) func(context.Context, *createTransferInput) (*transferOutput, error) {
	return func(ctx context.Context, in *createTransferInput) (*transferOutput, error) {
		b := in.Body
		from, err := domain.ParseID(b.FromWorkspaceID)
		if err != nil {
			return nil, problemFrom(err)
		}
		to, err := domain.ParseID(b.ToWorkspaceID)
		if err != nil {
			return nil, problemFrom(err)
		}
		date, err := domain.ParseDate(b.Date)
		if err != nil {
			return nil, problemFrom(err)
		}
		v, err := uc.Create(ctx, caller(ctx), app.NewTransferInput{
			FromWorkspaceID: from, ToWorkspaceID: to, AmountSent: b.AmountSent, AmountReceived: b.AmountReceived,
			Date: date, Description: b.Description,
		})
		if err != nil {
			return nil, problemFrom(err)
		}
		return &transferOutput{Body: transferDTO(v)}, nil
	}
}
