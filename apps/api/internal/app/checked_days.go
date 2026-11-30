package app

import (
	"context"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// CheckedDays are the use cases of the display-only checked marks (§4.8).
type CheckedDays struct{ core }

// Set marks a day of the caller's workspace as reviewed; marking it again changes nothing.
func (s *CheckedDays) Set(ctx context.Context, userID, workspaceID domain.ID, day domain.Date) error {
	err := s.change(ctx, userID, workspaceID, day, func(r checkedDayRepo) error { return r.Set(ctx, userID, workspaceID, day) })
	if err == nil {
		s.log.InfoContext(ctx, "checked_days.set.done", "workspace_id", workspaceID.String())
	}
	return s.finish(ctx, "checked_days.set", err)
}

// Unset clears the mark of a day; clearing a day never marked changes nothing.
func (s *CheckedDays) Unset(ctx context.Context, userID, workspaceID domain.ID, day domain.Date) error {
	err := s.change(ctx, userID, workspaceID, day, func(r checkedDayRepo) error { return r.Unset(ctx, userID, workspaceID, day) })
	if err == nil {
		s.log.InfoContext(ctx, "checked_days.unset.done", "workspace_id", workspaceID.String())
	}
	return s.finish(ctx, "checked_days.unset", err)
}

// checkedDayRepo is the part of the repository a change needs.
type checkedDayRepo interface {
	Set(ctx context.Context, userID, workspaceID domain.ID, day domain.Date) error
	Unset(ctx context.Context, userID, workspaceID domain.ID, day domain.Date) error
}

// change refuses a day before the workspace's D0, then runs the write.
func (s *CheckedDays) change(ctx context.Context, userID, workspaceID domain.ID, day domain.Date, write func(checkedDayRepo) error) error {
	w, err := s.repos().Workspaces.Get(ctx, userID, workspaceID)
	if err != nil {
		return notFound(err, domain.ErrWorkspaceNotFound)
	}
	if day.Before(w.Start) {
		return domain.ErrDayBeforeStart
	}
	return notFound(write(s.repos().CheckedDays), domain.ErrWorkspaceNotFound)
}
