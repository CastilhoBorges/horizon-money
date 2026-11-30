package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

// Authenticator tells who is calling: it returns the caller's user id, or an error when the request
// proves no identity. It is the one slot the caller's identity enters through (ADR-0017).
type Authenticator interface {
	Authenticate(r *http.Request) (domain.ID, error)
}

// NoAccounts refuses every request. It is the production authenticator until accounts exist (#10), so
// the API answers nobody rather than anybody.
type NoAccounts struct{}

var errNoAccounts = errors.New("httpapi: accounts are not available yet")

// Authenticate always refuses.
func (NoAccounts) Authenticate(*http.Request) (domain.ID, error) { return domain.ID{}, errNoAccounts }

// bearer is the security scheme every /api/v1 operation declares.
const bearer = "bearer"

type callerKey struct{}

// caller is the authenticated user id of the request. Only operations behind authenticate reach it.
func caller(ctx context.Context) domain.ID {
	id, _ := ctx.Value(callerKey{}).(domain.ID)
	return id
}

// authenticate runs the authenticator on every operation that declares a security requirement. A
// refusal is a 401 problem with a Bearer challenge; a caller is put in the context, and its responses are
// never cached.
func authenticate(api huma.API, auth Authenticator) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		info := requestInfoOf(ctx.Context())
		info.route = ctx.Operation().Path
		if len(ctx.Operation().Security) == 0 {
			next(ctx)
			return
		}
		r, _ := humago.Unwrap(ctx)
		userID, err := auth.Authenticate(r)
		if err != nil {
			ctx.SetHeader("WWW-Authenticate", `Bearer realm="horizon-money"`)
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "")
			return
		}
		info.userID = userID.String()
		ctx.SetHeader("Cache-Control", "no-store")
		withCaller := context.WithValue(logging.WithUserID(ctx.Context(), userID.String()), callerKey{}, userID)
		next(huma.WithContext(ctx, withCaller))
	}
}
