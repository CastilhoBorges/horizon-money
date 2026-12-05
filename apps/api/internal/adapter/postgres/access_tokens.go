package postgres

import (
	"context"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/sqlcgen"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

type accessTokens struct{ repo }

func (r accessTokens) Create(ctx context.Context, userID domain.ID, name string, tokenHash []byte, at time.Time) (domain.AccessToken, error) {
	row, err := r.q.CreatePersonalAccessToken(ctx, sqlcgen.CreatePersonalAccessTokenParams{
		UserID: toUUID(userID), Name: name, TokenHash: tokenHash, CreatedAt: toTime(at),
	})
	if err != nil {
		return domain.AccessToken{}, r.done(ctx, "create", err, "user_id", userID.String())
	}
	return toAccessToken(row), nil
}

func (r accessTokens) ByTokenHash(ctx context.Context, tokenHash []byte) (domain.AccessToken, error) {
	row, err := r.q.GetPersonalAccessTokenByHash(ctx, tokenHash)
	if isNoRows(err) {
		return domain.AccessToken{}, port.ErrNotFound
	}
	if err != nil {
		return domain.AccessToken{}, r.fail(ctx, "by_token_hash", err)
	}
	return toAccessToken(row), nil
}

func (r accessTokens) Touch(ctx context.Context, tokenID domain.ID, at time.Time) error {
	err := r.q.TouchPersonalAccessToken(ctx, sqlcgen.TouchPersonalAccessTokenParams{ID: toUUID(tokenID), LastUsedAt: toTime(at)})
	return r.done(ctx, "touch", err, "token_id", tokenID.String())
}

func (r accessTokens) List(ctx context.Context, userID domain.ID) ([]domain.AccessToken, error) {
	rows, err := r.q.ListPersonalAccessTokens(ctx, toUUID(userID))
	if err != nil {
		return nil, r.fail(ctx, "list", err, "user_id", userID.String())
	}
	out := make([]domain.AccessToken, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAccessToken(row))
	}
	return out, nil
}

func (r accessTokens) Delete(ctx context.Context, userID, tokenID domain.ID) error {
	n, err := r.q.DeletePersonalAccessToken(ctx, sqlcgen.DeletePersonalAccessTokenParams{UserID: toUUID(userID), ID: toUUID(tokenID)})
	if err != nil {
		return r.fail(ctx, "delete", err, "token_id", tokenID.String())
	}
	if n == 0 {
		return port.ErrNotFound
	}
	return nil
}

func toAccessToken(row sqlcgen.PersonalAccessToken) domain.AccessToken {
	return domain.AccessToken{
		ID:         fromUUID(row.ID),
		UserID:     fromUUID(row.UserID),
		Name:       row.Name,
		CreatedAt:  row.CreatedAt.Time,
		LastUsedAt: fromTime(row.LastUsedAt),
	}
}
