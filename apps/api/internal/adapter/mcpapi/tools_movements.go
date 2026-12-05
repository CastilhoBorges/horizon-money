package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// addMovementTools adds the tools of movements, transfers and checked days.
func addMovementTools(s *mcp.Server, d door) {
	movements := d.app.Movements
	add(s, d, tool[createMovementIn, dto.MovementBody]{
		name: "horizon_create_movement", title: "Log a movement",
		description: "Log a movement: a one-off, a series that repeats daily, weekly or monthly, or a purchase in installments (parcelas). " +
			"Types: income (entrada), expense (saída), daily (diário), saving (economia), card (cartão). " +
			"When nothing in the request points to a type, suggest one and confirm it with the user; when the date could fall in this month or the next, ask.",
		enums: []enum{typeEnum, {def: "RepetitionStruct", property: "frequency", values: frequencies}},
		run: func(ctx context.Context, user domain.ID, in createMovementIn) (dto.MovementBody, error) {
			return withID(in.WorkspaceID, func(workspaceID domain.ID) (dto.MovementBody, error) {
				input, err := in.Input(workspaceID)
				if err != nil {
					return dto.MovementBody{}, err
				}
				m, err := movements.Create(ctx, user, input)
				return dto.Movement(m), err
			})
		},
	})
	add(s, d, tool[MovementParam, dto.MovementBody]{
		name: "horizon_get_movement", title: "Get a movement", hints: "R",
		description: "Get a stored movement: a one-off, or a series with its repetition.",
		run: func(ctx context.Context, user domain.ID, in MovementParam) (dto.MovementBody, error) {
			return withID(in.MovementID, func(id domain.ID) (dto.MovementBody, error) {
				m, err := movements.Get(ctx, user, id)
				return dto.Movement(m), err
			})
		},
	})
	add(s, d, tool[updateMovementIn, changed]{
		name: "horizon_update_movement", title: "Change a movement", hints: "I",
		description: "Change a one-off, or occurrences of a series. For a series, ask the user whether the change is for this occurrence, the following ones or all of them, and send scope with the occurrence's date. A field left out keeps its value.",
		enums:       []enum{typeEnum, scopeEnum},
		run: func(ctx context.Context, user domain.ID, in updateMovementIn) (changed, error) {
			target, err := dto.Target(in.MovementID, in.Occurrence, in.Scope)
			if err != nil {
				return changed{}, err
			}
			ch, err := in.Change()
			if err != nil {
				return changed{}, err
			}
			return done, movements.Update(ctx, user, target, ch)
		},
	})
	add(s, d, tool[deleteMovementIn, changed]{
		name: "horizon_delete_movement", title: "Delete a movement", hints: "DI",
		description: "Delete a one-off, or occurrences of a series. Ask the user to confirm first; for a series, ask whether it is this occurrence, the following ones or all of them.",
		enums:       []enum{scopeEnum},
		run: func(ctx context.Context, user domain.ID, in deleteMovementIn) (changed, error) {
			target, err := dto.Target(in.MovementID, in.Occurrence, in.Scope)
			if err != nil {
				return changed{}, err
			}
			return done, movements.Delete(ctx, user, target)
		},
	})

	transfers := d.app.Transfers
	add(s, d, tool[dto.CreateTransferInputBody, dto.TransferBody]{
		name: "horizon_create_transfer", title: "Transfer between workspaces",
		description: "Move money from one of the user's workspaces to another. Between currencies, ask the user how much arrived: the server never converts.",
		run: func(ctx context.Context, user domain.ID, in dto.CreateTransferInputBody) (dto.TransferBody, error) {
			input, err := in.Input()
			if err != nil {
				return dto.TransferBody{}, err
			}
			v, err := transfers.Create(ctx, user, input)
			return dto.Transfer(v), err
		},
	})
	add(s, d, tool[transferIn, dto.TransferBody]{
		name: "horizon_get_transfer", title: "Get a transfer", hints: "R",
		description: "Get a transfer: both workspaces, both amounts and the date.",
		run: func(ctx context.Context, user domain.ID, in transferIn) (dto.TransferBody, error) {
			return withID(in.TransferID, func(id domain.ID) (dto.TransferBody, error) {
				v, err := transfers.Get(ctx, user, id)
				return dto.Transfer(v), err
			})
		},
	})
	add(s, d, tool[transferIn, changed]{
		name: "horizon_delete_transfer", title: "Delete a transfer", hints: "DI",
		description: "Delete a transfer from both workspaces. Ask the user to confirm first.",
		run: func(ctx context.Context, user domain.ID, in transferIn) (changed, error) {
			return withID(in.TransferID, func(id domain.ID) (changed, error) { return done, transfers.Delete(ctx, user, id) })
		},
	})

	checked := d.app.CheckedDays
	for _, t := range []struct {
		name, title, description string
		run                      func(context.Context, domain.ID, domain.ID, domain.Date) error
	}{
		{"horizon_check_day", "Mark a day as checked", "Mark a day as checked (dia conferido): the user reviewed its movements.", checked.Set},
		{"horizon_uncheck_day", "Clear a checked day", "Clear a day's checked mark (dia conferido).", checked.Unset},
	} {
		add(s, d, tool[dayIn, changed]{
			name: t.name, title: t.title, description: t.description, hints: "I",
			run: func(ctx context.Context, user domain.ID, in dayIn) (changed, error) {
				day, err := domain.ParseDate(in.Date)
				if err != nil {
					return changed{}, err
				}
				return withID(in.WorkspaceID, func(id domain.ID) (changed, error) { return done, t.run(ctx, user, id, day) })
			},
		})
	}
}
