package httpapi

import (
	"net/http"
	"strings"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// Credentials is the production Authenticator (accounts API design §8). A request with an
// Authorization header must carry a personal access token there, and never falls back to the cookie; a
// request without one is identified by its session cookie.
type Credentials struct {
	Accounts *app.Accounts
	Cookie   SessionCookie
}

var (
	_ Authenticator = Credentials{}
	_ Authenticator = Bearer{}
)

// Authenticate identifies the caller by token or by session.
func (c Credentials) Authenticate(r *http.Request) (Caller, error) {
	if r.Header.Get("Authorization") != "" {
		return Bearer{Accounts: c.Accounts}.Authenticate(r)
	}
	s, err := c.Accounts.SessionCaller(r.Context(), c.Cookie.Read(r))
	if err != nil {
		return Caller{}, err
	}
	return Caller{UserID: s.UserID, Session: s.ID}, nil
}

// Bearer is the Authenticator of the MCP door (MCP server design §5): only a personal access token in the
// Authorization header proves an identity. A session cookie does not, so a page open in a browser can
// never drive an agent's door.
type Bearer struct{ Accounts *app.Accounts }

// Authenticate identifies the caller by the bearer token.
func (b Bearer) Authenticate(r *http.Request) (Caller, error) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return Caller{}, app.ErrUnauthenticated
	}
	userID, err := b.Accounts.TokenCaller(r.Context(), token)
	if err != nil {
		return Caller{}, err
	}
	return Caller{UserID: userID}, nil
}

// SessionCookie owns the session cookie's name and attributes: the authenticator reads it, and the
// account pages write and clear it. Over https it is __Host-hm_session, which browsers accept only with
// Secure, Path=/ and no Domain; a plain-HTTP install (COOKIE_SECURE=false) uses hm_session.
type SessionCookie struct{ Secure bool }

// Name is the cookie's name.
func (c SessionCookie) Name() string {
	if c.Secure {
		return "__Host-hm_session"
	}
	return "hm_session"
}

// Set writes the cookie for a new session. Its Max-Age is the session's whole lifetime, so the server
// never rewrites it; the idle limit is enforced on the server only.
func (c SessionCookie) Set(w http.ResponseWriter, token string) {
	http.SetCookie(w, c.cookie(token, int(domain.SessionLifetime.Seconds())))
}

// Clear tells the browser to drop the cookie.
func (c SessionCookie) Clear(w http.ResponseWriter) { http.SetCookie(w, c.cookie("", -1)) }

// Read is the session token the request carries, or "" when it has none.
func (c SessionCookie) Read(r *http.Request) string {
	cookie, err := r.Cookie(c.Name())
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (c SessionCookie) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure follows COOKIE_SECURE, which config refuses to turn off on an https install
		Name:     c.Name(),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   c.Secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}
