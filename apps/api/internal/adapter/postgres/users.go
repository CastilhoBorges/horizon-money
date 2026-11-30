package postgres

import (
	"context"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/sqlcgen"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

type users struct{ repo }

func (r users) Create(ctx context.Context, u port.NewUser) (domain.User, error) {
	var row sqlcgen.User
	// A savepoint, so the refusal below leaves an outer transaction usable.
	err := r.inTx(ctx, func(q *sqlcgen.Queries) (err error) {
		row, err = q.CreateUser(ctx, sqlcgen.CreateUserParams{Email: u.Email, DisplayName: u.DisplayName, PasswordHash: toText(u.PasswordHash)})
		return err
	})
	if violates(err, uniqueViolation, "users_email_key") {
		return domain.User{}, domain.ErrEmailTaken
	}
	if err != nil {
		return domain.User{}, r.fail(ctx, "create", err)
	}
	return r.toUser(ctx, row)
}

func (r users) Get(ctx context.Context, userID domain.ID) (domain.User, error) {
	row, err := r.q.GetUser(ctx, toUUID(userID))
	if isNoRows(err) {
		return domain.User{}, port.ErrNotFound
	}
	if err != nil {
		return domain.User{}, r.fail(ctx, "get", err, "user_id", userID.String())
	}
	return r.toUser(ctx, row)
}

func (r users) ByEmail(ctx context.Context, email string) (domain.User, string, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if isNoRows(err) {
		return domain.User{}, "", port.ErrNotFound
	}
	if err != nil {
		return domain.User{}, "", r.fail(ctx, "by_email", err)
	}
	u, err := r.toUser(ctx, row)
	return u, fromText(row.PasswordHash), err
}

func (r users) PasswordHash(ctx context.Context, userID domain.ID) (string, error) {
	row, err := r.q.GetUser(ctx, toUUID(userID))
	if isNoRows(err) {
		return "", port.ErrNotFound
	}
	if err != nil {
		return "", r.fail(ctx, "password_hash", err, "user_id", userID.String())
	}
	return fromText(row.PasswordHash), nil
}

func (r users) SetPasswordHash(ctx context.Context, userID domain.ID, hash string) error {
	n, err := r.q.SetUserPasswordHash(ctx, sqlcgen.SetUserPasswordHashParams{ID: toUUID(userID), PasswordHash: toText(hash)})
	if err != nil {
		return r.fail(ctx, "set_password_hash", err, "user_id", userID.String())
	}
	if n == 0 {
		return port.ErrNotFound
	}
	return nil
}

func (r users) UpdateSettings(ctx context.Context, u domain.User) error {
	n, err := r.q.UpdateUserSettings(ctx, sqlcgen.UpdateUserSettingsParams{
		ID:                   toUUID(u.ID),
		DisplayName:          u.DisplayName,
		Timezone:             u.Timezone,
		MainCurrency:         u.MainCurrency.Code(),
		SavingsRateTargetMin: int32(u.SavingsTarget.Min), //nolint:gosec // the domain bounds the band to 0–10000
		SavingsRateTargetMax: int32(u.SavingsTarget.Max), //nolint:gosec // the domain bounds the band to 0–10000
	})
	if err != nil {
		return r.fail(ctx, "update_settings", err, "user_id", u.ID.String())
	}
	if n == 0 {
		return port.ErrNotFound
	}
	return nil
}

func (r users) toUser(ctx context.Context, row sqlcgen.User) (domain.User, error) {
	currency, err := domain.ParseCurrency(row.MainCurrency)
	if err != nil {
		return domain.User{}, r.fail(ctx, "read", corrupt("main_currency", err), "user_id", fromUUID(row.ID).String())
	}
	return domain.User{
		ID:            fromUUID(row.ID),
		Email:         row.Email,
		DisplayName:   row.DisplayName,
		MainCurrency:  currency,
		Timezone:      row.Timezone,
		SavingsTarget: domain.SavingsTarget{Min: domain.BasisPoints(row.SavingsRateTargetMin), Max: domain.BasisPoints(row.SavingsRateTargetMax)},
	}, nil
}
