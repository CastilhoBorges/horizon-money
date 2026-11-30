package app

import (
	"context"
	"slices"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Movements are the use cases of one-off movements and series (§4.5).
type Movements struct{ core }

// Repetition says how a new movement repeats. A zero Frequency is a one-off.
type Repetition struct {
	Frequency domain.Frequency
	// End is the optional last day of a daily, weekly or monthly series.
	End domain.Date
	// Installments is the part count N of an installments purchase.
	Installments int
}

// NewMovementInput creates a movement in a workspace. Amount is decimal text in the workspace's
// currency: the amount of every occurrence, or the total for installments. Date is the day of a one-off
// or the first occurrence of a series.
type NewMovementInput struct {
	WorkspaceID domain.ID
	Type        domain.MovementType
	Amount      string
	Date        domain.Date
	Description string
	TagIDs      []domain.ID
	Repetition  Repetition
}

// MovementChange edits a movement or an occurrence of a series. A nil field stays as it is; Amount is
// decimal text in the workspace's currency (per part for installments).
type MovementChange struct {
	Type        *domain.MovementType
	Date        *domain.Date
	Amount      *string
	Description *string
	TagIDs      *[]domain.ID
}

// Target addresses what an edit or delete reaches: a one-off by its id alone, or an occurrence of a series
// by the series' id, the date the series produced (Occurrence) and a scope.
type Target struct {
	MovementID domain.ID
	Occurrence domain.Date
	Scope      domain.Scope
}

// Movement is a stored movement with the currency its amounts are in.
type Movement struct {
	domain.Movement
	Currency domain.Currency
}

// Create stores a one-off movement or a series. A one-off before the workspace's D0 is refused; a series
// may start before it, and only its occurrences from D0 on count.
func (s *Movements) Create(ctx context.Context, userID domain.ID, in NewMovementInput) (Movement, error) {
	m, err := s.create(ctx, userID, in)
	if err == nil {
		s.log.InfoContext(ctx, "movements.create.created", "movement_id", m.ID.String(), "workspace_id", in.WorkspaceID.String())
	}
	return m, s.finish(ctx, "movements.create", err)
}

func (s *Movements) create(ctx context.Context, userID domain.ID, in NewMovementInput) (Movement, error) {
	r := s.repos()
	w, err := r.Workspaces.Get(ctx, userID, in.WorkspaceID)
	if err != nil {
		return Movement{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	amount, err := domain.ParseAmount(in.Amount, w.Currency)
	if err != nil {
		return Movement{}, err
	}
	m := domain.Movement{WorkspaceID: w.ID, Description: in.Description, TagIDs: in.TagIDs}
	if m.Series, err = newSeries(in, amount); err != nil {
		return Movement{}, err
	}
	if m.Series == nil {
		m.Entry = domain.Entry{Date: in.Date, Type: in.Type, Amount: amount}
	}
	if err := checkMovement(ctx, r, userID, w, m); err != nil {
		return Movement{}, err
	}
	created, err := r.Movements.Create(ctx, userID, m)
	if err != nil {
		return Movement{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	return Movement{Movement: created, Currency: w.Currency}, nil
}

// newSeries builds the series a repetition asks for, or nil for a one-off.
func newSeries(in NewMovementInput, amount domain.Amount) (*domain.Series, error) {
	rep := in.Repetition
	var (
		s   domain.Series
		err error
	)
	switch rep.Frequency {
	case "":
		return nil, nil
	case domain.FrequencyInstallments:
		s, err = domain.NewInstallments(in.Type, amount, rep.Installments, in.Date)
	case domain.FrequencyDaily, domain.FrequencyWeekly, domain.FrequencyMonthly:
		s, err = domain.NewRecurring(in.Type, rep.Frequency, amount, in.Date, rep.End)
	default:
		return nil, domain.ErrUnknownFrequency
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// checkMovement applies the rules a stored movement must meet: the domain's validation, a one-off on or
// after D0, and tags that are the caller's.
func checkMovement(ctx context.Context, r port.Repositories, userID domain.ID, w domain.Workspace, m domain.Movement) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if m.Series == nil && m.Entry.Date.Before(w.Start) {
		return domain.ErrMovementBeforeStart
	}
	return checkTags(ctx, r, userID, m.TagIDs)
}

// checkTags refuses a tag id that is not the caller's.
func checkTags(ctx context.Context, r port.Repositories, userID domain.ID, ids []domain.ID) error {
	if len(ids) == 0 {
		return nil
	}
	tags, err := r.Tags.List(ctx, userID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(tags, func(t domain.Tag) bool { return t.ID == id }) {
			return domain.ErrTagNotFound
		}
	}
	return nil
}

// Get returns one of the caller's movements as stored: a one-off or a series' template.
func (s *Movements) Get(ctx context.Context, userID, id domain.ID) (Movement, error) {
	r := s.repos()
	m, err := r.Movements.Get(ctx, userID, id)
	if err != nil {
		return Movement{}, s.finish(ctx, "movements.get", notFound(err, domain.ErrMovementNotFound))
	}
	w, err := r.Workspaces.Get(ctx, userID, m.WorkspaceID)
	if err != nil {
		return Movement{}, s.finish(ctx, "movements.get", notFound(err, domain.ErrWorkspaceNotFound))
	}
	return Movement{Movement: m, Currency: w.Currency}, nil
}

// Update changes a one-off, or an occurrence of a series with the scope given (this, following or all),
// in one transaction.
func (s *Movements) Update(ctx context.Context, userID domain.ID, target Target, ch MovementChange) error {
	err := s.store.InTx(ctx, func(r port.Repositories) error {
		m, w, err := loadTarget(ctx, r, userID, target.MovementID)
		if err != nil {
			return err
		}
		change, err := domainChange(ch, w.Currency)
		if err != nil {
			return err
		}
		if change.TagIDs != nil {
			if err := checkTags(ctx, r, userID, *change.TagIDs); err != nil {
				return err
			}
		}
		if m.Series == nil {
			return updateOneOff(ctx, r, userID, w, m, change)
		}
		group, err := loadGroup(ctx, r, userID, m)
		if err != nil {
			return err
		}
		plan, err := group.Edit(m.ID, target.Occurrence, target.Scope, change)
		if err != nil {
			return err
		}
		return applyPlan(ctx, r, userID, plan)
	})
	if err == nil {
		s.log.InfoContext(ctx, "movements.update.updated", "movement_id", target.MovementID.String(), "scope", string(target.Scope))
	}
	return s.finish(ctx, "movements.update", err)
}

// Delete removes a one-off, or an occurrence of a series with the scope given, in one transaction.
func (s *Movements) Delete(ctx context.Context, userID domain.ID, target Target) error {
	err := s.store.InTx(ctx, func(r port.Repositories) error {
		m, _, err := loadTarget(ctx, r, userID, target.MovementID)
		if err != nil {
			return err
		}
		if m.Series == nil {
			return notFound(r.Movements.Delete(ctx, userID, m.ID), domain.ErrMovementNotFound)
		}
		group, err := loadGroup(ctx, r, userID, m)
		if err != nil {
			return err
		}
		plan, err := group.Delete(m.ID, target.Occurrence, target.Scope)
		if err != nil {
			return err
		}
		return applyPlan(ctx, r, userID, plan)
	})
	if err == nil {
		s.log.InfoContext(ctx, "movements.delete.deleted", "movement_id", target.MovementID.String(), "scope", string(target.Scope))
	}
	return s.finish(ctx, "movements.delete", err)
}

// loadTarget loads a movement of the caller and its workspace.
func loadTarget(ctx context.Context, r port.Repositories, userID, id domain.ID) (domain.Movement, domain.Workspace, error) {
	m, err := r.Movements.Get(ctx, userID, id)
	if err != nil {
		return domain.Movement{}, domain.Workspace{}, notFound(err, domain.ErrMovementNotFound)
	}
	w, err := r.Workspaces.Get(ctx, userID, m.WorkspaceID)
	if err != nil {
		return domain.Movement{}, domain.Workspace{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	return m, w, nil
}

// domainChange reads the change's amount in the workspace's currency.
func domainChange(ch MovementChange, c domain.Currency) (domain.OccurrenceChange, error) {
	out := domain.OccurrenceChange{Type: ch.Type, Date: ch.Date, Description: ch.Description, TagIDs: ch.TagIDs}
	if ch.Amount != nil {
		a, err := domain.ParseAmount(*ch.Amount, c)
		if err != nil {
			return domain.OccurrenceChange{}, err
		}
		out.Amount = &a
	}
	return out, nil
}

// updateOneOff applies a change to a one-off movement, which has no scope.
func updateOneOff(ctx context.Context, r port.Repositories, userID domain.ID, w domain.Workspace, m domain.Movement, ch domain.OccurrenceChange) error {
	if ch.Type != nil {
		m.Entry.Type = *ch.Type
	}
	if ch.Date != nil {
		m.Entry.Date = *ch.Date
	}
	if ch.Amount != nil {
		m.Entry.Amount = *ch.Amount
	}
	if ch.Description != nil {
		m.Description = *ch.Description
	}
	if ch.TagIDs != nil {
		m.TagIDs = *ch.TagIDs
	}
	if err := checkMovement(ctx, r, userID, w, m); err != nil {
		return err
	}
	return notFound(r.Movements.Update(ctx, userID, m), domain.ErrMovementNotFound)
}

// loadGroup loads the series group of m with every half's occurrence edits.
func loadGroup(ctx context.Context, r port.Repositories, userID domain.ID, m domain.Movement) (domain.SeriesGroup, error) {
	halves, err := r.Movements.Group(ctx, userID, m.GroupID)
	if err != nil {
		return domain.SeriesGroup{}, err
	}
	g := domain.SeriesGroup{Halves: halves, Edits: make(map[domain.ID][]domain.OccurrenceEdit, len(halves))}
	for _, h := range halves {
		if g.Edits[h.ID], err = r.Movements.Edits(ctx, userID, h.ID); err != nil {
			return domain.SeriesGroup{}, err
		}
	}
	return g, nil
}

// applyPlan writes a scoped edit's plan: the halves to save with their whole edit sets, then the deletes.
func applyPlan(ctx context.Context, r port.Repositories, userID domain.ID, plan domain.SeriesPlan) error {
	for _, half := range plan.Save {
		m := half.Movement
		if m.ID.IsZero() {
			created, err := r.Movements.Create(ctx, userID, m)
			if err != nil {
				return err
			}
			m.ID = created.ID
		} else if err := r.Movements.Update(ctx, userID, m); err != nil {
			return err
		}
		if err := r.Movements.ReplaceEdits(ctx, userID, m.ID, half.Edits); err != nil {
			return err
		}
	}
	for _, id := range plan.Delete {
		if err := r.Movements.Delete(ctx, userID, id); err != nil {
			return err
		}
	}
	return nil
}
