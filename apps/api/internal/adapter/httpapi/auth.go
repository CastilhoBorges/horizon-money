package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

// Caller is who is calling and how they proved it.
type Caller struct {
	UserID domain.ID
	// Session is the browser session the caller signed in with; it is zero for a token caller.
	Session domain.ID
}

// Authenticator tells who is calling. It is the one slot the caller's identity enters through
// (ADR-0017). A request that proves no identity is refused with an error that is app.ErrUnauthenticated;
// any other error is a failure of the server.
type Authenticator interface {
	Authenticate(r *http.Request) (Caller, error)
}

// NoAccounts refuses every request. The OpenAPI document and the unit tests use it, so they need no
// database.
type NoAccounts struct{}

// Authenticate always refuses.
func (NoAccounts) Authenticate(*http.Request) (Caller, error) {
	return Caller{}, app.ErrUnauthenticated
}

// The security schemes the operations declare (accounts API design §8).
const (
	bearer  = "bearer"
	session = "session"
)

type callerKey struct{}

// caller is the authenticated user id of the request. Only operations behind authenticate reach it.
func caller(ctx context.Context) domain.ID { return callerOf(ctx).UserID }

func callerOf(ctx context.Context) Caller {
	c, _ := ctx.Value(callerKey{}).(Caller)
	return c
}

// authenticate runs the authenticator on every operation that declares a security requirement.
//   - A request that proves no identity is a 401 problem with a Bearer challenge.
//   - A token on an operation that takes only a session is a 403 auth.session_required: a token cannot
//     manage credentials.
//   - A caller is put in the context, and its responses are never cached.
func authenticate(api huma.API, auth Authenticator) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		info := requestInfoOf(ctx.Context())
		info.route = ctx.Operation().Path
		if len(ctx.Operation().Security) == 0 {
			next(ctx)
			return
		}
		r, _ := humago.Unwrap(ctx)
		c, err := auth.Authenticate(r)
		if errors.Is(err, app.ErrUnauthenticated) {
			ctx.SetHeader("WWW-Authenticate", `Bearer realm="horizon-money"`)
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "")
			return
		}
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "") // logged where it happened
			return
		}
		info.userID = c.UserID.String()
		ctx.SetHeader("Cache-Control", "no-store")
		if c.Session.IsZero() && !accepts(ctx.Operation(), bearer) {
			writeProblem(api, ctx, newProblem(http.StatusForbidden, "auth.session_required"))
			return
		}
		withCaller := context.WithValue(logging.WithUserID(ctx.Context(), c.UserID.String()), callerKey{}, c)
		next(huma.WithContext(ctx, withCaller))
	}
}

// accepts reports whether an operation takes the security scheme.
func accepts(op *huma.Operation, scheme string) bool {
	return slices.ContainsFunc(op.Security, func(req map[string][]string) bool {
		_, ok := req[scheme]
		return ok
	})
}

// writeProblem writes a problem from a middleware, where no handler can return it.
func writeProblem(api huma.API, ctx huma.Context, p *Problem) {
	ctx.SetHeader("Content-Type", "application/problem+json")
	ctx.SetStatus(p.Status)
	_ = api.Marshal(ctx.BodyWriter(), "application/json", p)
}
