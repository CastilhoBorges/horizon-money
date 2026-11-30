package postgres

import (
	"context"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/sqlcgen"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

type sessions struct{ repo }

func (r sessions) Create(ctx context.Context, userID domain.ID, tokenHash []byte, at time.Time) (domain.Session, error) {
	row, err := r.q.CreateSession(ctx, sqlcgen.CreateSessionParams{UserID: toUUID(userID), TokenHash: tokenHash, CreatedAt: toTime(at)})
	if err != nil {
		return domain.Session{}, r.done(ctx, "create", err, "user_id", userID.String())
	}
	return toSession(row), nil
}

func (r sessions) ByTokenHash(ctx context.Context, tokenHash []byte) (domain.Session, error) {
	row, err := r.q.GetSessionByTokenHash(ctx, tokenHash)
	if isNoRows(err) {
		return domain.Session{}, port.ErrNotFound
	}
	if err != nil {
		return domain.Session{}, r.fail(ctx, "by_token_hash", err)
	}
	return toSession(row), nil
}

func (r sessions) Touch(ctx context.Context, sessionID domain.ID, at time.Time) error {
	err := r.q.TouchSession(ctx, sqlcgen.TouchSessionParams{ID: toUUID(sessionID), LastSeenAt: toTime(at)})
	return r.done(ctx, "touch", err, "session_id", sessionID.String())
}

func (r sessions) Delete(ctx context.Context, tokenHash []byte) error {
	return r.done(ctx, "delete", r.q.DeleteSessionByTokenHash(ctx, tokenHash))
}

func (r sessions) DeleteForUser(ctx context.Context, userID, keep domain.ID) error {
	err := r.q.DeleteUserSessions(ctx, sqlcgen.DeleteUserSessionsParams{UserID: toUUID(userID), Keep: toUUID(keep)})
	return r.done(ctx, "delete_for_user", err, "user_id", userID.String())
}

func (r sessions) DeleteExpired(ctx context.Context, userID domain.ID, seenBefore, createdBefore time.Time) error {
	err := r.q.DeleteExpiredUserSessions(ctx, sqlcgen.DeleteExpiredUserSessionsParams{
		UserID: toUUID(userID), SeenBefore: toTime(seenBefore), CreatedBefore: toTime(createdBefore),
	})
	return r.done(ctx, "delete_expired", err, "user_id", userID.String())
}

func toSession(row sqlcgen.Session) domain.Session {
	return domain.Session{
		ID:         fromUUID(row.ID),
		UserID:     fromUUID(row.UserID),
		CreatedAt:  row.CreatedAt.Time,
		LastSeenAt: row.LastSeenAt.Time,
	}
}
