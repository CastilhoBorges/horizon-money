package app

import (
	"context"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// Transfers are the use cases of transfers between two of a user's workspaces (§4.6).
type Transfers struct{ core }

// NewTransferInput creates a transfer. Amounts are decimal text, the sent one in the source workspace's
// currency and the received one in the destination's; a blank received amount means the sent one when
// both workspaces share a currency.
type NewTransferInput struct {
	FromWorkspaceID domain.ID
	ToWorkspaceID   domain.ID
	AmountSent      string
	AmountReceived  string
	Date            domain.Date
	Description     string
}

// TransferView is a transfer with the currencies of its two sides.
type TransferView struct {
	domain.Transfer
	CurrencySent     domain.Currency
	CurrencyReceived domain.Currency
}

// Create writes a transfer between two of the caller's workspaces, in one repository call.
func (s *Transfers) Create(ctx context.Context, userID domain.ID, in NewTransferInput) (TransferView, error) {
	v, err := s.create(ctx, userID, in)
	return v, s.finish(ctx, "transfers.create", err)
}

func (s *Transfers) create(ctx context.Context, userID domain.ID, in NewTransferInput) (TransferView, error) {
	r := s.repos()
	from, err := r.Workspaces.Get(ctx, userID, in.FromWorkspaceID)
	if err != nil {
		return TransferView{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	to, err := r.Workspaces.Get(ctx, userID, in.ToWorkspaceID)
	if err != nil {
		return TransferView{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	t, err := draftTransfer(in, from, to)
	if err != nil {
		return TransferView{}, err
	}
	if err := t.Validate(); err != nil {
		return TransferView{}, err
	}
	if t.Date.Before(from.Start) || t.Date.Before(to.Start) {
		return TransferView{}, domain.ErrTransferBeforeStart
	}
	stored, err := r.Transfers.Create(ctx, userID, t)
	if err != nil {
		return TransferView{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	s.log.InfoContext(ctx, "transfers.create.created", "transfer_id", stored.ID.String())
	return TransferView{Transfer: stored, CurrencySent: from.Currency, CurrencyReceived: to.Currency}, nil
}

// draftTransfer parses the amounts, each in its own workspace's currency.
func draftTransfer(in NewTransferInput, from, to domain.Workspace) (domain.Transfer, error) {
	sent, err := domain.ParseAmount(in.AmountSent, from.Currency)
	if err != nil {
		return domain.Transfer{}, err
	}
	received := sent
	switch {
	case in.AmountReceived != "":
		if received, err = domain.ParseAmount(in.AmountReceived, to.Currency); err != nil {
			return domain.Transfer{}, err
		}
	case from.Currency != to.Currency:
		return domain.Transfer{}, domain.ErrTransferReceivedRequired
	}
	return domain.Transfer{
		FromWorkspaceID: from.ID, ToWorkspaceID: to.ID, AmountSent: sent, AmountReceived: received,
		Date: in.Date, Description: in.Description,
	}, nil
}

// Get returns one of the caller's transfers.
func (s *Transfers) Get(ctx context.Context, userID, id domain.ID) (TransferView, error) {
	v, err := s.get(ctx, userID, id)
	return v, s.finish(ctx, "transfers.get", err)
}

func (s *Transfers) get(ctx context.Context, userID, id domain.ID) (TransferView, error) {
	r := s.repos()
	t, err := r.Transfers.Get(ctx, userID, id)
	if err != nil {
		return TransferView{}, notFound(err, domain.ErrTransferNotFound)
	}
	from, err := r.Workspaces.Get(ctx, userID, t.FromWorkspaceID)
	if err != nil {
		return TransferView{}, err
	}
	to, err := r.Workspaces.Get(ctx, userID, t.ToWorkspaceID)
	if err != nil {
		return TransferView{}, err
	}
	return TransferView{Transfer: t, CurrencySent: from.Currency, CurrencyReceived: to.Currency}, nil
}

// Delete removes one of the caller's transfers.
func (s *Transfers) Delete(ctx context.Context, userID, id domain.ID) error {
	err := notFound(s.repos().Transfers.Delete(ctx, userID, id), domain.ErrTransferNotFound)
	if err == nil {
		s.log.InfoContext(ctx, "transfers.delete.deleted", "transfer_id", id.String())
	}
	return s.finish(ctx, "transfers.delete", err)
}
