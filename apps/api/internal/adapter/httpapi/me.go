package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const meTag = "Me"

// meBody is the caller's profile and settings. It never carries a credential (golden rule 13).
type meBody struct {
	ID                   string `json:"id" format:"uuid"`
	Email                string `json:"email"`
	DisplayName          string `json:"display_name"`
	Timezone             string `json:"timezone" example:"America/Sao_Paulo" doc:"IANA name; defines today."`
	MainCurrency         string `json:"main_currency" example:"BRL" doc:"Currency of the consolidated view."`
	SavingsRateTargetMin string `json:"savings_rate_target_min" example:"20.00" doc:"Lower bound of the ideal savings rate, in percent."`
	SavingsRateTargetMax string `json:"savings_rate_target_max" example:"30.00" doc:"Upper bound of the ideal savings rate, in percent."`
}

func meDTO(u domain.User) meBody {
	return meBody{
		ID:                   u.ID.String(),
		Email:                u.Email,
		DisplayName:          u.DisplayName,
		Timezone:             u.Timezone,
		MainCurrency:         u.MainCurrency.Code(),
		SavingsRateTargetMin: u.SavingsTarget.Min.Format(),
		SavingsRateTargetMax: u.SavingsTarget.Max.Format(),
	}
}

type meOutput struct{ Body meBody }

type updateMeInput struct {
	Body struct {
		DisplayName          *string `json:"display_name,omitempty"`
		Timezone             *string `json:"timezone,omitempty" example:"America/Sao_Paulo"`
		MainCurrency         *string `json:"main_currency,omitempty" example:"BRL"`
		SavingsRateTargetMin *string `json:"savings_rate_target_min,omitempty" example:"20" doc:"Percent, up to two decimals."`
		SavingsRateTargetMax *string `json:"savings_rate_target_max,omitempty" example:"30" doc:"Percent, up to two decimals."`
	}
}

type changePasswordInput struct {
	Body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password" doc:"15 to 128 characters."`
	}
}

// tokenBody is a personal access token as lists show it: never its value.
type tokenBody struct {
	ID         string  `json:"id" format:"uuid"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at" format:"date-time"`
	LastUsedAt *string `json:"last_used_at" format:"date-time" doc:"Null until the token is first used."`
}

func tokenDTO(t domain.AccessToken) tokenBody {
	out := tokenBody{ID: t.ID.String(), Name: t.Name, CreatedAt: instant(t.CreatedAt)}
	if t.LastUsedAt != nil {
		used := instant(*t.LastUsedAt)
		out.LastUsedAt = &used
	}
	return out
}

// instant writes a moment as RFC 3339 in UTC, to the second.
func instant(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// createdTokenBody is a new token with its value, which this response carries once.
type createdTokenBody struct {
	tokenBody
	Token string `json:"token" doc:"The token itself. It is shown only here; store it now."`
}

type createTokenInput struct {
	Body struct {
		Name string `json:"name" doc:"1 to 50 characters, to tell tokens apart."`
	}
}

type createdTokenOutput struct{ Body createdTokenBody }

type listTokensOutput struct {
	Body struct {
		Tokens []tokenBody `json:"tokens" doc:"Oldest first."`
	}
}

type tokenIDInput struct {
	ID string `path:"id"`
}

func registerMe(api huma.API, uc *app.Accounts) {
	huma.Register(api, operation(http.MethodGet, "/me", "get-me", "Get the caller's profile and settings", meTag),
		func(ctx context.Context, _ *struct{}) (*meOutput, error) {
			u, err := uc.Me(ctx, caller(ctx))
			if err != nil {
				return nil, problemFrom(err)
			}
			return &meOutput{Body: meDTO(u)}, nil
		})

	huma.Register(api, operation(http.MethodPatch, "/me", "update-me", "Edit the caller's settings", meTag),
		func(ctx context.Context, in *updateMeInput) (*meOutput, error) {
			u, err := uc.UpdateSettings(ctx, caller(ctx), app.SettingsChange{
				DisplayName:      in.Body.DisplayName,
				Timezone:         in.Body.Timezone,
				MainCurrency:     in.Body.MainCurrency,
				SavingsTargetMin: in.Body.SavingsRateTargetMin,
				SavingsTargetMax: in.Body.SavingsRateTargetMax,
			})
			if err != nil {
				return nil, problemFrom(err)
			}
			return &meOutput{Body: meDTO(u)}, nil
		})

	password := sessionOperation(http.MethodPut, "/me/password", "change-password",
		"Change the caller's password; every other session ends", meTag)
	password.DefaultStatus = http.StatusNoContent
	huma.Register(api, password, func(ctx context.Context, in *changePasswordInput) (*struct{}, error) {
		c := callerOf(ctx)
		err := uc.ChangePassword(ctx, c.UserID, app.PasswordChange{
			SessionID: c.Session, Current: in.Body.CurrentPassword, New: in.Body.NewPassword,
		})
		if err != nil {
			return nil, problemFrom(err)
		}
		return nil, nil
	})

	registerTokens(api, uc)
}

func registerTokens(api huma.API, uc *app.Accounts) {
	huma.Register(api, sessionOperation(http.MethodGet, "/me/tokens", "list-tokens", "List the caller's personal access tokens", meTag),
		func(ctx context.Context, _ *struct{}) (*listTokensOutput, error) {
			tokens, err := uc.ListTokens(ctx, caller(ctx))
			if err != nil {
				return nil, problemFrom(err)
			}
			out := &listTokensOutput{}
			out.Body.Tokens = make([]tokenBody, 0, len(tokens))
			for _, t := range tokens {
				out.Body.Tokens = append(out.Body.Tokens, tokenDTO(t))
			}
			return out, nil
		})

	create := sessionOperation(http.MethodPost, "/me/tokens", "create-token", "Create a personal access token", meTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *createTokenInput) (*createdTokenOutput, error) {
		created, err := uc.CreateToken(ctx, caller(ctx), in.Body.Name)
		if err != nil {
			return nil, problemFrom(err)
		}
		return &createdTokenOutput{Body: createdTokenBody{tokenBody: tokenDTO(created.Token), Token: created.Secret}}, nil
	})

	revoke := sessionOperation(http.MethodDelete, "/me/tokens/{id}", "revoke-token", "Revoke a personal access token", meTag)
	revoke.DefaultStatus = http.StatusNoContent
	huma.Register(api, revoke, func(ctx context.Context, in *tokenIDInput) (*struct{}, error) {
		return withID(in.ID, func(id domain.ID) (*struct{}, error) {
			return nil, uc.RevokeToken(ctx, caller(ctx), id)
		})
	})
}
