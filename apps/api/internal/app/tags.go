package app

import (
	"context"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Tags are the use cases of a user's tags (§4.4).
type Tags struct{ core }

// Create makes a tag. Its name is unique among the caller's tags, ignoring case.
func (s *Tags) Create(ctx context.Context, userID domain.ID, name, color string) (domain.Tag, error) {
	t, err := s.create(ctx, userID, name, domain.TagColor(color))
	return t, s.finish(ctx, "tags.create", err)
}

func (s *Tags) create(ctx context.Context, userID domain.ID, name string, color domain.TagColor) (domain.Tag, error) {
	if err := (domain.Tag{Name: name, Color: color}).Validate(); err != nil {
		return domain.Tag{}, err
	}
	t, err := s.repos().Tags.Create(ctx, userID, port.NewTag{Name: name, Color: color})
	if err != nil {
		return domain.Tag{}, err
	}
	s.log.InfoContext(ctx, "tags.create.created", "tag_id", t.ID.String())
	return t, nil
}

// List returns the caller's tags sorted by name, ignoring case.
func (s *Tags) List(ctx context.Context, userID domain.ID) ([]domain.Tag, error) {
	return s.repos().Tags.List(ctx, userID)
}
