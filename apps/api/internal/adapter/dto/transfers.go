package dto

import (
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// TransferBody is a transfer as clients see it.
type TransferBody struct {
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

// Transfer maps a transfer.
func Transfer(v app.TransferView) TransferBody {
	return TransferBody{
		ID: v.ID.String(), FromWorkspaceID: v.FromWorkspaceID.String(), ToWorkspaceID: v.ToWorkspaceID.String(),
		AmountSent: v.AmountSent.Format(v.CurrencySent), CurrencySent: v.CurrencySent.Code(),
		AmountReceived: v.AmountReceived.Format(v.CurrencyReceived), CurrencyReceived: v.CurrencyReceived.Code(),
		Date: v.Date.String(), Description: v.Description,
	}
}

// CreateTransferInputBody is a new transfer between two of the caller's workspaces.
type CreateTransferInputBody struct {
	FromWorkspaceID string `json:"from_workspace_id" doc:"A workspace of the caller."`
	ToWorkspaceID   string `json:"to_workspace_id" doc:"Another workspace of the caller."`
	AmountSent      string `json:"amount_sent" example:"500.00" doc:"In the source workspace's currency."`
	AmountReceived  string `json:"amount_received,omitempty" example:"90.00" doc:"In the destination workspace's currency; optional when both share a currency, then it equals amount_sent."`
	Date            string `json:"date" example:"2026-11-20" doc:"YYYY-MM-DD; not before either workspace's start date."`
	Description     string `json:"description,omitempty"`
}

// Input is the use case's input.
func (b CreateTransferInputBody) Input() (app.NewTransferInput, error) {
	from, err := domain.ParseID(b.FromWorkspaceID)
	if err != nil {
		return app.NewTransferInput{}, err
	}
	to, err := domain.ParseID(b.ToWorkspaceID)
	if err != nil {
		return app.NewTransferInput{}, err
	}
	date, err := domain.ParseDate(b.Date)
	if err != nil {
		return app.NewTransferInput{}, err
	}
	return app.NewTransferInput{
		FromWorkspaceID: from, ToWorkspaceID: to, AmountSent: b.AmountSent, AmountReceived: b.AmountReceived,
		Date: date, Description: b.Description,
	}, nil
}
