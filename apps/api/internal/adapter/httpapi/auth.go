package httpapi

import (
	"context"
	"encoding/json"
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

// challenge is the WWW-Authenticate header of a refusal: the caller should send a bearer token.
const challenge = `Bearer realm="horizon-money"`

// caller is the authenticated user id of the request. Only operations behind authenticate reach it.
func caller(ctx context.Context) domain.ID { return callerOf(ctx).UserID }

// CallerID is the user id of a request a door let through; it is zero on a request no gate identified.
// The MCP door reads it to pass the caller to its use cases.
func CallerID(ctx context.Context) domain.ID { return caller(ctx) }

func callerOf(ctx context.Context) Caller {
	c, _ := ctx.Value(callerKey{}).(Caller)
	return c
}

// admit runs the authenticator on a request: the part both doors share. It returns the caller, or the
// status of the refusal: 401 for a request that proves no identity, 500 for a failure of the server,
// which was logged where it happened.
func admit(auth Authenticator, r *http.Request) (Caller, int) {
	c, err := auth.Authenticate(r)
	switch {
	case errors.Is(err, app.ErrUnauthenticated):
		return Caller{}, http.StatusUnauthorized
	case err != nil:
		return Caller{}, http.StatusInternalServerError
	}
	return c, http.StatusOK
}

// withCaller puts the caller in the request's context, for the handlers, the log lines and the access
// line.
func withCaller(ctx context.Context, c Caller) context.Context {
	requestInfoOf(ctx).userID = c.UserID.String()
	return context.WithValue(logging.WithUserID(ctx, c.UserID.String()), callerKey{}, c)
}

// authenticate runs the authenticator on every operation that declares a security requirement.
//   - A request that proves no identity is a 401 problem with a Bearer challenge.
//   - A token on an operation that takes only a session is a 403 auth.session_required: a token cannot
//     manage credentials.
//   - A caller is put in the context, and its responses are never cached.
func authenticate(api huma.API, auth Authenticator) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		requestInfoOf(ctx.Context()).route = ctx.Operation().Path
		if len(ctx.Operation().Security) == 0 {
			next(ctx)
			return
		}
		r, _ := humago.Unwrap(ctx)
		c, status := admit(auth, r)
		if status != http.StatusOK {
			if status == http.StatusUnauthorized {
				ctx.SetHeader("WWW-Authenticate", challenge)
			}
			_ = huma.WriteErr(api, ctx, status, "")
			return
		}
		identified := withCaller(ctx.Context(), c)
		ctx.SetHeader("Cache-Control", "no-store")
		if c.Session.IsZero() && !accepts(ctx.Operation(), bearer) {
			writeProblem(api, ctx, newProblem(http.StatusForbidden, "auth.session_required"))
			return
		}
		next(huma.WithContext(ctx, identified))
	}
}

// requireCaller is the gate of a door outside Huma, such as /mcp: it lets through only the requests the
// authenticator identifies, with the caller in their context, and refuses the others the way
// authenticate does.
func requireCaller(auth Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, status := admit(auth, r)
		if status != http.StatusOK {
			if status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", challenge)
			}
			writeRawProblem(w, newProblem(status, humaCodes[status]))
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r.WithContext(withCaller(r.Context(), c)))
	})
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

// writeRawProblem writes a problem from a net/http handler, outside Huma.
func writeRawProblem(w http.ResponseWriter, p *Problem) {
	body, _ := json.Marshal(p)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_, _ = w.Write(body)
}
