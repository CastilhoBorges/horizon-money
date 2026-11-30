package app

import (
	"context"
	"slices"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Views are the read views of a workspace: the balance table, day detail, summaries and lists
// (§4.9–§4.12).
type Views struct{ core }

// LinesQuery asks for a workspace's movements dated from..to, inclusive, optionally of one type and one
// tag, a page at a time. A zero Limit takes the default page size.
type LinesQuery struct {
	WorkspaceID   domain.ID
	From, To      domain.Date
	Type          domain.MovementType
	TagID         domain.ID
	Limit, Offset int
}

// LinesPage is one page of movement lines. NextOffset is nil on the last page.
type LinesPage struct {
	Currency   domain.Currency
	Lines      []domain.MovementLine
	NextOffset *int
}

// Movements lists what the workspace's movements put on each day of the range (§4.12): one-offs and the
// occurrences of series with their edits. Days before D0 never count, so the range starts at D0 at the
// earliest.
func (s *Views) Movements(ctx context.Context, userID domain.ID, q LinesQuery) (LinesPage, error) {
	page, err := s.movements(ctx, s.repos(), userID, q)
	return page, s.finish(ctx, "views.movements", err)
}

func (s *Views) movements(ctx context.Context, r port.Repositories, userID domain.ID, q LinesQuery) (LinesPage, error) {
	limit, err := domain.PageLimit(q.Limit, q.Offset)
	if err != nil {
		return LinesPage{}, err
	}
	if err := q.Type.ValidateFilter(); err != nil {
		return LinesPage{}, err
	}
	if q.To.Before(q.From) {
		return LinesPage{}, domain.ErrRangeEndBeforeStart
	}
	w, err := r.Workspaces.Get(ctx, userID, q.WorkspaceID)
	if err != nil {
		return LinesPage{}, notFound(err, domain.ErrWorkspaceNotFound)
	}
	lines, err := s.lines(ctx, r, userID, w, q.From, q.To)
	if err != nil {
		return LinesPage{}, err
	}
	matching := lines[:0]
	for _, l := range lines {
		if (q.Type == "" || l.Type == q.Type) && (q.TagID.IsZero() || slices.Contains(l.TagIDs, q.TagID)) {
			matching = append(matching, l)
		}
	}
	page := LinesPage{Currency: w.Currency}
	if q.Offset < len(matching) {
		end := min(q.Offset+limit, len(matching))
		page.Lines = matching[q.Offset:end]
		if end < len(matching) {
			page.NextOffset = &end
		}
	}
	return page, nil
}

// lines are the workspace's movement lines from..to, clamped to D0.
func (s *Views) lines(ctx context.Context, r port.Repositories, userID domain.ID, w domain.Workspace, from, to domain.Date) ([]domain.MovementLine, error) {
	if from.Before(w.Start) {
		from = w.Start
	}
	if to.Before(from) {
		return nil, nil
	}
	movements, edits, err := r.Movements.ForLedger(ctx, userID, w.ID, to)
	if err != nil {
		return nil, notFound(err, domain.ErrWorkspaceNotFound)
	}
	return domain.MovementLines(movements, edits, from, to)
}
