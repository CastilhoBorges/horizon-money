//go:build integration

package httpapi_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

const (
	testPassword = "correct horse battery staple"
	newPassword  = "a different long passphrase"
	pathMe       = "/api/v1/me"
	pathTokens   = "/api/v1/me/tokens"   //nolint:gosec // a URL path, not a credential
	pathPassword = "/api/v1/me/password" //nolint:gosec // a URL path, not a credential
	codeUnauth   = "auth.unauthenticated"

	keyDisplayName     = "display_name"
	keyTimezone        = "timezone"
	keySavingsMin      = "savings_rate_target_min"
	keySavingsMax      = "savings_rate_target_max"
	keyCurrentPassword = "current_password"
	keyNewPassword     = "new_password"
)

// movingClock is a clock a test moves by hand.
type movingClock struct{ at time.Time }

func (c *movingClock) Now() time.Time { return c.at }

// realAPI is the API behind the production authenticators: sessions and personal access tokens on
// /api/v1, personal access tokens alone on /mcp.
type realAPI struct {
	t        *testing.T
	router   http.Handler
	accounts *app.Accounts
	repos    port.Repositories
	clock    *movingClock
	cookie   httpapi.SessionCookie
}

func newRealAPI(t *testing.T) *realAPI {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	store := postgres.NewStore(shared.Pool(t), logger)
	clock := &movingClock{at: now}
	services := app.New(store, clock, logger, app.AccountsConfig{
		Passwords:     argon2id.New(argon2id.Params{Memory: 64, Time: 1, Threads: 1}, 4),
		Limiter:       ratelimit.New(clock.Now, ratelimit.DefaultMaxKeys),
		SignUpEnabled: true,
	})
	cookie := httpapi.SessionCookie{Secure: true}
	router := httpapi.NewRouter(httpapi.Deps{
		Logger: logger, Auth: httpapi.Credentials{Accounts: services.Accounts, Cookie: cookie}, App: services,
		MCP: mcpDoor(services, logger), MCPAuth: httpapi.Bearer{Accounts: services.Accounts},
	})
	return &realAPI{t: t, router: router, accounts: services.Accounts, repos: store.Repositories(), clock: clock, cookie: cookie}
}

// person is someone signed up through the use case (the API has no sign-up route).
type person struct {
	id      domain.ID
	email   string
	session string
}

func (a *realAPI) person() person {
	a.t.Helper()
	address := uniqueEmail()
	in, err := a.accounts.SignUp(a.t.Context(), app.SignUpInput{
		Email: address, DisplayName: "Test Person", Password: testPassword, ClientIP: netip.MustParseAddr("192.0.2.1"),
	})
	if err != nil {
		a.t.Fatalf("SignUp() error = %v", err)
	}
	return person{id: in.User.ID, email: address, session: in.SessionToken}
}

// credential puts a credential on a request.
type credential func(*http.Request)

func (a *realAPI) withSession(token string) credential {
	return func(r *http.Request) {
		rec := httptest.NewRecorder()
		a.cookie.Set(rec, token)
		for _, c := range rec.Result().Cookies() {
			r.AddCookie(c)
		}
	}
}

func withBearer(token string) credential {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func noCredential(*http.Request) {}

func (a *realAPI) send(method, path string, body any, creds ...credential) *httptest.ResponseRecorder {
	a.t.Helper()
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			a.t.Fatalf("marshal body: %v", err)
		}
	}
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, cred := range creds {
		cred(req)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

// expect sends a request, checks the status and decodes the body into out (nil to skip).
func (a *realAPI) expect(method, path string, body any, cred credential, status int, out any) *httptest.ResponseRecorder {
	a.t.Helper()
	rec := a.send(method, path, body, cred)
	if rec.Code != status {
		a.t.Fatalf("%s %s: status = %d, want %d; body %s", method, path, rec.Code, status, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			a.t.Fatalf("%s %s: decode %s: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec
}

// refused sends a request and checks the problem's status and code.
func (a *realAPI) refused(method, path string, body any, cred credential, status int, code string) *httptest.ResponseRecorder {
	a.t.Helper()
	rec := a.send(method, path, body, cred)
	var p problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != status || p.Code != code {
		a.t.Fatalf("%s %s: %d %s, want %d %s", method, path, rec.Code, rec.Body.String(), status, code)
	}
	return rec
}

// newToken creates a personal access token with the session and returns its secret and id.
func (a *realAPI) newToken(session, name string) (secret, id string) {
	a.t.Helper()
	var created object
	a.expect(http.MethodPost, pathTokens, object{keyName: name}, a.withSession(session), http.StatusCreated, &created)
	return str(a.t, created["token"]), str(a.t, created["id"])
}

func TestAuth_SessionCookieIdentifiesTheCaller(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()

	var me object
	rec := a.expect(http.MethodGet, pathMe, nil, a.withSession(p.session), http.StatusOK, &me)
	want := object{
		"id": p.id.String(), "email": p.email, keyDisplayName: "Test Person", keyTimezone: "America/Sao_Paulo",
		"main_currency": brl, keySavingsMin: "20.00", keySavingsMax: "30.00", "today": "2026-11-15",
	}
	if !equalJSON(me, want) {
		t.Errorf("GET /me = %v, want %v", me, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestAuth_BearerTokenIdentifiesTheCaller(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	secret, _ := a.newToken(p.session, "cli")

	var me object
	a.expect(http.MethodGet, pathMe, nil, withBearer(secret), http.StatusOK, &me)
	if me["id"] != p.id.String() {
		t.Errorf("GET /me with the token = %v, want the person", me["id"])
	}
	a.expect(http.MethodGet, "/api/v1/workspaces", nil, withBearer(secret), http.StatusOK, nil)
}

func TestAuth_RefusesWhatProvesNoIdentity(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	secret, _ := a.newToken(p.session, "cli")
	revoked, revokedID := a.newToken(p.session, "old")
	a.expect(http.MethodDelete, pathTokens+"/"+revokedID, nil, a.withSession(p.session), http.StatusNoContent, nil)

	cases := map[string]credential{
		"no credential":                 noCredential,
		"an unknown session":            a.withSession("unknown"),
		"a token in the session cookie": a.withSession(secret),
		"an unknown token":              withBearer("hm_pat_UNKNOWNUNKNOWNUNKNOWNUNKN"),
		"a session as a bearer token":   withBearer(p.session),
		"another scheme": func(r *http.Request) {
			r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("a:b")))
		},
		"a revoked token": withBearer(revoked),
		"a valid cookie behind a bad bearer": func(r *http.Request) {
			a.withSession(p.session)(r)
			withBearer("hm_pat_UNKNOWNUNKNOWNUNKNOWNUNKN")(r)
		},
	}
	for name, cred := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := a.with(t).refused(http.MethodGet, pathMe, nil, cred, http.StatusUnauthorized, codeUnauth)
			if got := rec.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, "Bearer") {
				t.Errorf("WWW-Authenticate = %q, want a Bearer challenge", got)
			}
		})
	}
}

func (a *realAPI) with(t *testing.T) *realAPI {
	t.Helper()
	cp := *a
	cp.t = t
	return &cp
}

func TestAuth_SessionsExpire(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()

	a.clock.at = now.Add(30 * 24 * time.Hour)
	a.refused(http.MethodGet, pathMe, nil, a.withSession(p.session), http.StatusUnauthorized, codeUnauth)
}

func TestAuth_CredentialsAreManagedOnlyFromASession(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	secret, id := a.newToken(p.session, "cli")
	token := withBearer(secret)

	a.refused(http.MethodGet, pathTokens, nil, token, http.StatusForbidden, "auth.session_required")
	a.refused(http.MethodPost, pathTokens, object{keyName: "more"}, token, http.StatusForbidden, "auth.session_required")
	a.refused(http.MethodDelete, pathTokens+"/"+id, nil, token, http.StatusForbidden, "auth.session_required")
	a.refused(http.MethodPut, pathPassword, object{keyCurrentPassword: testPassword, keyNewPassword: newPassword},
		token, http.StatusForbidden, "auth.session_required")

	var list object
	a.expect(http.MethodGet, pathTokens, nil, a.withSession(p.session), http.StatusOK, &list)
	if tokens, _ := list["tokens"].([]any); len(tokens) != 1 {
		t.Errorf("tokens = %v, want the one token, untouched by the refused calls", list["tokens"])
	}
}

func TestMe_EditsTheSettings(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	session := a.withSession(p.session)
	a.clock.at = time.Date(2026, time.November, 16, 1, 30, 0, 0, time.UTC) // still the 15th in São Paulo

	var me object
	a.expect(http.MethodPatch, pathMe, object{
		keyDisplayName: "Ana S.", keyTimezone: "Europe/Lisbon", "main_currency": "usd",
		keySavingsMin: "15", keySavingsMax: "27.5",
	}, session, http.StatusOK, &me)
	want := object{
		"id": p.id.String(), "email": p.email, keyDisplayName: "Ana S.", keyTimezone: "Europe/Lisbon",
		"main_currency": "USD", keySavingsMin: "15.00", keySavingsMax: "27.50", "today": "2026-11-16",
	}
	if !equalJSON(me, want) {
		t.Errorf("PATCH /me = %v, want %v", me, want)
	}

	a.refused(http.MethodPatch, pathMe, object{keySavingsMin: "20%"}, session, http.StatusBadRequest, "percent.invalid")
	a.refused(http.MethodPatch, pathMe, object{keySavingsMin: "40"}, session, http.StatusUnprocessableEntity,
		"user.savings_target_out_of_order")
	a.refused(http.MethodPatch, pathMe, object{keyTimezone: "Atlantis/Capital"}, session, http.StatusUnprocessableEntity,
		"user.timezone_unknown")
}

func TestMe_ChangesThePassword(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	elsewhere, err := a.accounts.LogIn(t.Context(), app.LogInInput{Email: p.email, Password: testPassword, ClientIP: netip.MustParseAddr("192.0.2.2")})
	if err != nil {
		t.Fatal(err)
	}
	session := a.withSession(p.session)

	a.refused(http.MethodPut, pathPassword, object{keyCurrentPassword: newPassword, keyNewPassword: newPassword},
		session, http.StatusUnprocessableEntity, "user.password_incorrect")
	a.refused(http.MethodPut, pathPassword, object{keyCurrentPassword: testPassword, keyNewPassword: "short"},
		session, http.StatusUnprocessableEntity, "user.password_length")
	a.expect(http.MethodPut, pathPassword, object{keyCurrentPassword: testPassword, keyNewPassword: newPassword},
		session, http.StatusNoContent, nil)

	a.expect(http.MethodGet, pathMe, nil, session, http.StatusOK, nil)
	a.refused(http.MethodGet, pathMe, nil, a.withSession(elsewhere.SessionToken), http.StatusUnauthorized, codeUnauth)
}

func TestTokens_CreateListRevoke(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	session := a.withSession(p.session)

	var created object
	a.expect(http.MethodPost, pathTokens, object{keyName: "Claude Code"}, session, http.StatusCreated, &created)
	secret := str(t, created["token"])
	if !strings.HasPrefix(secret, "hm_pat_") {
		t.Errorf("token = %q, want the hm_pat_ prefix", secret)
	}
	id := str(t, created["id"])
	want := object{"id": id, keyName: "Claude Code", "created_at": "2026-11-15T15:00:00Z", "last_used_at": nil, "token": secret}
	if !equalJSON(created, want) {
		t.Errorf("POST /me/tokens = %v, want %v", created, want)
	}

	a.clock.at = now.Add(time.Hour)
	a.expect(http.MethodGet, pathMe, nil, withBearer(secret), http.StatusOK, nil)
	var list object
	a.expect(http.MethodGet, pathTokens, nil, session, http.StatusOK, &list)
	wantList := object{"tokens": []any{
		object{"id": id, keyName: "Claude Code", "created_at": "2026-11-15T15:00:00Z", "last_used_at": "2026-11-15T16:00:00Z"},
	}}
	if !equalJSON(list, wantList) {
		t.Errorf("GET /me/tokens = %v, want %v (the secret is never listed)", list, wantList)
	}

	stranger := a.person()
	a.refused(http.MethodDelete, pathTokens+"/"+id, nil, a.withSession(stranger.session), http.StatusNotFound, "token.not_found")
	a.refused(http.MethodDelete, pathTokens+"/not-an-id", nil, session, http.StatusBadRequest, "id.invalid")
	a.refused(http.MethodPost, pathTokens, object{keyName: ""}, session, http.StatusUnprocessableEntity, "token.name_length")
	a.expect(http.MethodDelete, pathTokens+"/"+id, nil, session, http.StatusNoContent, nil)
	a.refused(http.MethodGet, pathMe, nil, withBearer(secret), http.StatusUnauthorized, codeUnauth)
	a.refused(http.MethodDelete, pathTokens+"/"+id, nil, session, http.StatusNotFound, "token.not_found")
}

func TestTokens_CreationIsRateLimited(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	session := a.withSession(p.session)

	for range 10 {
		a.expect(http.MethodPost, pathTokens, object{keyName: "cli"}, session, http.StatusCreated, nil)
	}
	rec := a.refused(http.MethodPost, pathTokens, object{keyName: "cli"}, session, http.StatusTooManyRequests, "auth.rate_limited")
	if got := rec.Header().Get("Retry-After"); got != "360" {
		t.Errorf("Retry-After = %q, want 360 (seconds)", got)
	}
}

// TestNoResponseCarriesAStoredHash pins golden rule 13 at run time: the hashes Postgres holds for the
// password and the token never appear in any account response, in any encoding.
func TestNoResponseCarriesAStoredHash(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	session := a.withSession(p.session)

	var bodies []string
	keep := func(rec *httptest.ResponseRecorder) { bodies = append(bodies, rec.Body.String()) }
	created := a.expect(http.MethodPost, pathTokens, object{keyName: "cli"}, session, http.StatusCreated, nil)
	keep(created)
	var token object
	_ = json.Unmarshal(created.Body.Bytes(), &token)
	secret := str(t, token["token"])
	keep(a.expect(http.MethodGet, pathTokens, nil, session, http.StatusOK, nil))
	keep(a.expect(http.MethodGet, pathMe, nil, session, http.StatusOK, nil))
	keep(a.expect(http.MethodGet, pathMe, nil, withBearer(secret), http.StatusOK, nil))
	keep(a.expect(http.MethodPatch, pathMe, object{keyDisplayName: "Renamed"}, session, http.StatusOK, nil))

	_, passwordHash, err := a.repos.Users.ByEmail(t.Context(), p.email)
	if err != nil || passwordHash == "" {
		t.Fatalf("stored password hash = %q, %v", passwordHash, err)
	}
	salt, key := phcParts(t, passwordHash)
	forbidden := map[string]string{"password hash": passwordHash, "its salt": salt, "its key": key}
	for what, raw := range map[string][]byte{"token hash": domain.TokenHash(secret), "session hash": domain.TokenHash(p.session)} {
		forbidden[what+" (hex)"] = hex.EncodeToString(raw)
		forbidden[what+" (base64)"] = base64.StdEncoding.EncodeToString(raw)
		forbidden[what+" (base64url)"] = base64.RawURLEncoding.EncodeToString(raw)
	}
	for _, body := range bodies {
		for what, value := range forbidden {
			if strings.Contains(body, value) {
				t.Errorf("a response carries the %s: %s", what, body)
			}
		}
	}
}

// phcParts splits a PHC string's salt and key.
func phcParts(t *testing.T, hash string) (salt, key string) {
	t.Helper()
	parts := strings.Split(hash, "$")
	if len(parts) != 6 {
		t.Fatalf("hash %q is not a PHC string", hash)
	}
	return parts[4], parts[5]
}
