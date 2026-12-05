//go:build integration

package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/mcpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/pgtest"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// shared is one migrated database for the package's integration tests.
var shared pgtest.Shared

func TestMain(m *testing.M) {
	code := m.Run()
	if err := shared.Close(context.Background()); err != nil {
		code = 1
	}
	os.Exit(code)
}

// now is the instant every integration test runs at: Sunday 2026-11-15, noon in São Paulo.
var now = time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

// tokenAuth is the test authenticator: the bearer token is the user id, and the caller counts as a token
// caller. Production never wires it.
type tokenAuth struct{}

func (tokenAuth) Authenticate(r *http.Request) (httpapi.Caller, error) {
	id, err := domain.ParseID(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err != nil {
		return httpapi.Caller{}, app.ErrUnauthenticated
	}
	return httpapi.Caller{UserID: id}, nil
}

// newServices builds the use cases over the store with the clock at the given instant. Passwords hash
// with cheap parameters to keep the tests fast; production uses argon2id.Default.
func newServices(store port.Store, at time.Time, logger *slog.Logger) app.Services {
	clock := fixedClock{at: at}
	return app.New(store, clock, logger, app.AccountsConfig{
		Passwords:     argon2id.New(argon2id.Params{Memory: 64, Time: 1, Threads: 1}, 4),
		Limiter:       ratelimit.New(clock.Now, ratelimit.DefaultMaxKeys),
		SignUpEnabled: true,
	})
}

// uniqueEmail is an address no other test uses.
func uniqueEmail() string {
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	return "person-" + hex.EncodeToString(suffix) + "@example.test"
}

// client calls the API as one freshly created user, over HTTP and over MCP.
type client struct {
	t      *testing.T
	router http.Handler
	repos  port.Repositories
	userID domain.ID
	agent  *agentConn
}

func newClient(t *testing.T) *client {
	t.Helper()
	return newClientAt(t, now)
}

// newClientAt is a client of an API whose clock stands at the given instant.
func newClientAt(t *testing.T, at time.Time) *client {
	t.Helper()
	return newClientLogging(t, at, slog.New(slog.DiscardHandler))
}

// newClientLogging is a client of an API that logs to the logger. Both doors are mounted: /api/v1 and
// /mcp, behind the test authenticator.
func newClientLogging(t *testing.T, at time.Time, logger *slog.Logger) *client {
	t.Helper()
	store := postgres.NewStore(shared.Pool(t), logger)
	u, err := store.Repositories().Users.Create(t.Context(), port.NewUser{Email: uniqueEmail(), DisplayName: "Test Person"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	services := newServices(store, at, logger)
	door := mcpapi.NewServer(mcpapi.Deps{App: services, Logger: logger, Version: "test", Caller: httpapi.CallerID})
	router := httpapi.NewRouter(httpapi.Deps{
		Logger: logger, Auth: tokenAuth{}, App: services, MCP: mcpapi.Handler(door), MCPAuth: tokenAuth{},
	})
	return &client{t: t, router: router, repos: store.Repositories(), userID: u.ID, agent: &agentConn{t: t}}
}

// with is the same client reporting to another test, such as a subtest.
func (c *client) with(t *testing.T) *client {
	t.Helper()
	cp := *c
	cp.t = t
	return &cp
}

// do sends a request with the client's token and a JSON body (nil for none).
func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequestWithContext(c.t.Context(), method, path, reader)
	req.Header.Set("Authorization", "Bearer "+c.userID.String())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	c.router.ServeHTTP(rec, req)
	return rec
}

// call sends a request, expects the status and decodes the JSON response into out (nil to skip).
func (c *client) call(method, path string, body any, status int, out any) {
	c.t.Helper()
	rec := c.do(method, path, body)
	if rec.Code != status {
		c.t.Fatalf("%s %s: status = %d, want %d; body %s", method, path, rec.Code, status, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: decode %s: %v", method, path, rec.Body.String(), err)
		}
	}
}

// refused sends a request and expects a problem with the status and code.
func (c *client) refused(method, path string, body any, status int, code string) problem {
	c.t.Helper()
	rec := c.do(method, path, body)
	var p problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		c.t.Fatalf("%s %s: decode problem %s: %v", method, path, rec.Body.String(), err)
	}
	if rec.Code != status || p.Code != code {
		c.t.Fatalf("%s %s: %d %s, want %d %s; body %s", method, path, rec.Code, p.Code, status, code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != problemJSON {
		c.t.Errorf("%s %s: Content-Type = %q, want application/problem+json", method, path, got)
	}
	return p
}

// object is a decoded JSON object, for asserting a response's exact fields.
type object = map[string]any

// equalJSON compares two decoded JSON values, so a test pins every field a response carries and no more.
func equalJSON(got, want any) bool { return reflect.DeepEqual(got, want) }

// workspace is the workspace DTO as the tests read it.
type workspace struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Currency           string `json:"currency"`
	InitialBalance     string `json:"initial_balance"`
	InitialBalanceDate string `json:"initial_balance_date"`
	ForecastDivisor    int    `json:"forecast_divisor"`
	BalanceScale       struct {
		Comfortable string `json:"comfortable"`
		Low         string `json:"low"`
		Critical    string `json:"critical"`
	} `json:"balance_scale"`
	Archived bool `json:"archived"`
}

// Values and JSON keys many tests share.
const (
	nov01       = "2026-11-01"
	brl         = "BRL"
	mainName    = "Main"
	keyName     = "name"
	keyCurrency = "currency"

	keyDate               = "date"
	keyDesc               = "description"
	keyInitialBalance     = "initial_balance"
	keyInitialBalanceDate = "initial_balance_date"
	keyCategories         = "categories"
	keyMonthlyAmount      = "monthly_amount"
	keyWorkspaceID        = "workspace_id"
	keyMovementID         = "movement_id"
	keyMonth              = "month"
	keyRepetition         = "repetition"
	keyRangeFrom          = "from" // the first day or month of a range
	keyRangeTo            = "to"

	monthly    = "monthly"
	homeName   = "Home"
	foodName   = "Food"
	marketName = "Market"
	oct31      = "2026-10-31" // the day before the test workspaces' start
	nov30      = "2026-11-30"
)

// newWorkspace creates a BRL workspace with D0 = 2026-11-01 and 250.00.
func (c *client) newWorkspace(name string) workspace {
	c.t.Helper()
	var w workspace
	c.call(http.MethodPost, "/api/v1/workspaces", object{
		keyName: name, keyCurrency: brl, keyInitialBalance: "250.00", keyInitialBalanceDate: nov01,
	}, http.StatusCreated, &w)
	return w
}

// str reads a decoded JSON string or fails the test.
func str(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("%v is not a JSON string", v)
	}
	return s
}

func mustID(t *testing.T, s string) domain.ID {
	t.Helper()
	id, err := domain.ParseID(s)
	if err != nil {
		t.Fatalf("ParseID(%q) error = %v", s, err)
	}
	return id
}

func mustDate(t *testing.T, s string) domain.Date {
	t.Helper()
	d, err := domain.ParseDate(s)
	if err != nil {
		t.Fatalf("ParseDate(%q) error = %v", s, err)
	}
	return d
}
