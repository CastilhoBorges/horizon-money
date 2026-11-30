//go:build integration

package web_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/pgtest"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/web"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
)

var shared pgtest.Shared

func TestMain(m *testing.M) {
	code := m.Run()
	if err := shared.Close(context.Background()); err != nil {
		code = 1
	}
	os.Exit(code)
}

// now is Sunday 2026-11-15 at 15:00 UTC: 10:00 in Toronto, noon in São Paulo.
var now = time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)

const (
	baseURL  = "https://money.example.test"
	password = "correct horse battery staple"
	name     = "Ana"

	// Form fields, as the pages name them.
	fieldName, fieldEmail, fieldPassword = "name", "email", "password"
	fieldCurrency, fieldBalance          = "currency", "balance"
	brl                                  = "BRL"
)

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

// site is the whole server, API and pages, over TLS so the __Host- cookie travels.
type site struct {
	t      *testing.T
	server *httptest.Server
}

func newSite(t *testing.T, signUp bool) *site {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	store := postgres.NewStore(shared.Pool(t), logger)
	clock := fixedClock{at: now}
	services := app.New(store, clock, logger, app.AccountsConfig{
		Passwords:     argon2id.New(argon2id.Params{Memory: 64, Time: 1, Threads: 1}, 4),
		Limiter:       ratelimit.New(clock.Now, ratelimit.DefaultMaxKeys),
		SignUpEnabled: signUp,
	})
	cookie := httpapi.SessionCookie{Secure: true}
	pages, err := web.New(web.Deps{
		Logger: logger, Accounts: services.Accounts, Workspaces: services.Workspaces,
		Cookie: cookie, BaseURL: baseURL, SignUpEnabled: signUp,
	})
	if err != nil {
		t.Fatalf("web.New() error = %v", err)
	}
	router := httpapi.NewRouter(httpapi.Deps{
		Logger: logger,
		Auth:   httpapi.Credentials{Accounts: services.Accounts, Cookie: cookie},
		App:    services,
		Pages:  pages.Register,
	})
	server := httptest.NewTLSServer(router)
	t.Cleanup(server.Close)
	return &site{t: t, server: server}
}

// browser is one visitor with a cookie jar, who reads English and sees every redirect.
type browser struct {
	t      *testing.T
	site   *site
	client *http.Client
}

func (s *site) browser() *browser {
	s.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		s.t.Fatal(err)
	}
	client := s.server.Client()
	client.Jar = jar
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &browser{t: s.t, site: s, client: client}
}

// page is a response with its body read.
type page struct {
	*http.Response
	body string
}

func (b *browser) do(req *http.Request) page {
	b.t.Helper()
	req.Header.Set("Accept-Language", "en")
	resp, err := b.client.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return page{Response: resp, body: string(raw)}
}

func (b *browser) get(path string) page {
	b.t.Helper()
	req, err := http.NewRequestWithContext(b.t.Context(), http.MethodGet, b.site.server.URL+path, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	return b.do(req)
}

func (b *browser) post(path string, form url.Values, headers ...string) page {
	b.t.Helper()
	req, err := http.NewRequestWithContext(b.t.Context(), http.MethodPost, b.site.server.URL+path, strings.NewReader(form.Encode()))
	if err != nil {
		b.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return b.do(req)
}

func (b *browser) expect(p page, status int, location string) {
	b.t.Helper()
	if p.StatusCode != status {
		b.t.Fatalf("%s %s: status = %d, want %d; body %.300s", p.Request.Method, p.Request.URL.Path, p.StatusCode, status, p.body)
	}
	if location != "" && p.Header.Get("Location") != location {
		b.t.Fatalf("%s %s: Location = %q, want %q", p.Request.Method, p.Request.URL.Path, p.Header.Get("Location"), location)
	}
}

func uniqueEmail() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "person-" + hex.EncodeToString(b) + "@example.test"
}

// signUp creates an account through the page and returns its email.
func (b *browser) signUp() string {
	b.t.Helper()
	email := uniqueEmail()
	b.expect(b.post("/signup", url.Values{fieldName: {name}, fieldEmail: {email}, fieldPassword: {password}}), http.StatusSeeOther, "/onboarding")
	return email
}

// api calls the JSON API with a bearer token, without the browser's cookies, and returns the status.
func (s *site) api(path, token string) int {
	s.t.Helper()
	req, err := http.NewRequestWithContext(s.t.Context(), http.MethodGet, s.server.URL+path, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := s.server.Client().Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestSignUpThenOnboardingThenConnect(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()

	form := b.get("/signup")
	b.expect(form, http.StatusOK, "")
	if !strings.Contains(form.body, `action="/signup"`) {
		t.Fatal("the sign-up page has no form")
	}
	created := b.post("/signup", url.Values{
		fieldName: {name}, fieldEmail: {uniqueEmail()}, fieldPassword: {password}, "timezone": {"America/Toronto"},
	})
	b.expect(created, http.StatusSeeOther, "/onboarding")
	wantSessionCookie(t, created)

	b.expect(b.get("/onboarding"), http.StatusOK, "")
	b.expect(b.post("/onboarding", url.Values{fieldName: {"Main"}, "currency": {"brl"}, "balance": {"1,234.56"}}), http.StatusSeeOther, "/connect")
	b.expect(b.get("/onboarding"), http.StatusSeeOther, "/connect")
	b.expect(b.get("/"), http.StatusSeeOther, "/connect")

	// The workspace exists for the API, with today in Toronto as D0.
	resp := b.get("/api/v1/workspaces")
	b.expect(resp, http.StatusOK, "")
	var list struct {
		Workspaces []map[string]any `json:"workspaces"`
	}
	if err := json.Unmarshal([]byte(resp.body), &list); err != nil || len(list.Workspaces) != 1 {
		t.Fatalf("workspaces = %s, %v", resp.body, err)
	}
	w := list.Workspaces[0]
	if w["name"] != "Main" || w["currency"] != brl || w["initial_balance"] != "1234.56" || w["initial_balance_date"] != "2026-11-15" {
		t.Errorf("workspace = %v, want Main, BRL, 1234.56 from 2026-11-15", w)
	}

	connect := b.get("/connect")
	b.expect(connect, http.StatusOK, "")
	if !strings.Contains(connect.body, baseURL+"/mcp") {
		t.Error("the connect page does not show the MCP URL")
	}
}

// wantSessionCookie checks the session cookie a response sets: __Host-, HttpOnly, Secure, Lax, Path=/.
func wantSessionCookie(t *testing.T, p page) {
	t.Helper()
	for _, c := range p.Cookies() {
		if c.Name == "__Host-hm_session" {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
				t.Errorf("session cookie = %+v, want HttpOnly, Secure, SameSite=Lax, Path=/", c)
			}
			return
		}
	}
	t.Error("the response sets no __Host-hm_session cookie")
}

var (
	secretPattern = regexp.MustCompile(`hm_pat_[A-Z2-7]{26}`)
	revokePattern = regexp.MustCompile(`/connect/tokens/([0-9a-f-]{36})/revoke`)
)

func TestATokenIsShownOnceAndWorksOnTheAPI(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()
	b.signUp()

	created := b.post("/connect/tokens", url.Values{fieldName: {"Claude Code"}})
	b.expect(created, http.StatusOK, "")
	secret := secretPattern.FindString(created.body)
	if secret == "" {
		t.Fatalf("the response that creates a token does not show it: %.300s", created.body)
	}
	if got := created.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	list := b.get("/connect")
	if strings.Contains(list.body, secret) {
		t.Error("the token shows again after its creation")
	}
	if status := s.api("/api/v1/me", secret); status != http.StatusOK {
		t.Errorf("the token on the API: %d, want 200", status)
	}

	m := revokePattern.FindStringSubmatch(list.body)
	if m == nil {
		t.Fatal("the list has no revoke form")
	}
	b.expect(b.post("/connect/tokens/"+m[1]+"/revoke", nil), http.StatusSeeOther, "/connect")
	if status := s.api("/api/v1/me", secret); status != http.StatusUnauthorized {
		t.Errorf("a revoked token on the API: %d, want 401", status)
	}
	b.expect(b.post("/connect/tokens/not-an-id/revoke", nil), http.StatusSeeOther, "/connect")
}

func TestLogInSaysTheSameForAnyWrongPart(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	email := s.browser().signUp()
	b := s.browser()

	wrongPassword := b.post("/login", url.Values{fieldEmail: {email}, fieldPassword: {"wrong password, long enough"}})
	unknownEmail := b.post("/login", url.Values{fieldEmail: {uniqueEmail()}, fieldPassword: {password}})
	b.expect(wrongPassword, http.StatusUnauthorized, "")
	b.expect(unknownEmail, http.StatusUnauthorized, "")
	const said = "The email or the password is wrong."
	if !strings.Contains(wrongPassword.body, said) || !strings.Contains(unknownEmail.body, said) {
		t.Error("the two refusals do not say the same thing")
	}
	if strings.Contains(wrongPassword.body, "wrong password, long enough") {
		t.Error("the page echoes the password")
	}
	if !strings.Contains(wrongPassword.body, `value="`+email+`"`) {
		t.Error("the page drops the email the person typed")
	}
}

func TestLogInLeadsBackToWhereThePersonWas(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	email := s.browser().signUp()
	b := s.browser()

	b.expect(b.get("/connect"), http.StatusSeeOther, "/login?next=%2Fconnect")
	b.expect(b.post("/login", url.Values{fieldEmail: {email}, fieldPassword: {password}, "next": {"/connect"}}), http.StatusSeeOther, "/connect")
	b.expect(b.get("/login"), http.StatusSeeOther, "/")

	other := s.browser()
	other.expect(other.post("/login", url.Values{fieldEmail: {email}, fieldPassword: {password}, "next": {"//evil.example/"}}), http.StatusSeeOther, "/")
}

func TestLogOutEndsTheSession(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()
	b.signUp()

	out := b.post("/logout", nil)
	b.expect(out, http.StatusSeeOther, "/login")
	cleared := false
	for _, c := range out.Cookies() {
		cleared = cleared || (c.Name == "__Host-hm_session" && c.MaxAge < 0)
	}
	if !cleared {
		t.Error("log-out does not clear the cookie")
	}
	b.expect(b.get("/connect"), http.StatusSeeOther, "/login?next=%2Fconnect")
}

func TestSignUpClosedByTheInstall(t *testing.T) {
	t.Parallel()
	s := newSite(t, false)
	b := s.browser()

	closed := b.get("/signup")
	b.expect(closed, http.StatusForbidden, "")
	if strings.Contains(closed.body, `action="/signup"`) {
		t.Error("a closed sign-up page still has its form")
	}
	b.expect(b.post("/signup", url.Values{fieldName: {name}, fieldEmail: {uniqueEmail()}, fieldPassword: {password}}), http.StatusForbidden, "")
	if strings.Contains(b.get("/login").body, `href="/signup"`) {
		t.Error("the log-in page links to a closed sign-up")
	}
}

func TestTooManyLogInsAnswer429(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	email := s.browser().signUp()
	b := s.browser()

	for range 5 {
		b.expect(b.post("/login", url.Values{fieldEmail: {email}, fieldPassword: {"wrong password, long enough"}}), http.StatusUnauthorized, "")
	}
	limited := b.post("/login", url.Values{fieldEmail: {email}, fieldPassword: {password}})
	b.expect(limited, http.StatusTooManyRequests, "")
	if limited.Header.Get("Retry-After") != "180" || !strings.Contains(limited.body, "Try again in 3 min.") {
		t.Errorf("Retry-After = %q; body %.300s", limited.Header.Get("Retry-After"), limited.body)
	}
}

func TestACrossOriginFormIsRefused(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()

	refused := b.post("/signup", url.Values{fieldName: {name}, fieldEmail: {uniqueEmail()}, fieldPassword: {password}}, "Sec-Fetch-Site", "cross-site")
	b.expect(refused, http.StatusForbidden, "")
}

func TestOnboardingRefusesAnAmbiguousBalance(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()
	b.signUp()

	refused := b.post("/onboarding?lang=pt-BR", url.Values{fieldName: {"Conta"}, "currency": {brl}, "balance": {"12.5"}})
	b.expect(refused, http.StatusBadRequest, "")
	if !strings.Contains(refused.body, `id="balance-error"`) || !strings.Contains(refused.body, `aria-invalid="true"`) {
		t.Errorf("the balance field is not marked: %.400s", refused.body)
	}
	b.expect(b.post("/onboarding", url.Values{fieldName: {"Conta"}, "currency": {brl}, "balance": {"1.234,56"}}), http.StatusSeeOther, "/connect")
}

func TestPagesSendTheirSecurityHeaders(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()

	login := b.get("/login?lang=pt-BR")
	b.expect(login, http.StatusOK, "")
	want := map[string]string{
		"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
		"Referrer-Policy":         "same-origin",
		"Cache-Control":           "no-store",
		"Content-Type":            "text/html; charset=utf-8",
	}
	for header, value := range want {
		if got := login.Header.Get(header); got != value {
			t.Errorf("%s = %q, want %q", header, got, value)
		}
	}
	if !strings.Contains(login.body, `<html lang="pt-BR">`) {
		t.Error("?lang=pt-BR did not pick Portuguese")
	}
	if !strings.Contains(b.get("/login").body, `<html lang="pt-BR">`) { // the browser still asks for en
		t.Error("the language picked from the switch is not remembered")
	}

	css := b.get("/static/app.css")
	b.expect(css, http.StatusOK, "")
	if css.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("app.css: Cache-Control = %q, want no-cache, so an upgrade never leaves stale styles", css.Header.Get("Cache-Control"))
	}
	if !strings.HasPrefix(css.Header.Get("Content-Type"), "text/css") || css.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("app.css: Content-Type %q, nosniff %q", css.Header.Get("Content-Type"), css.Header.Get("X-Content-Type-Options"))
	}
}

func TestASignedOutFormPostLogsInWithoutAPostOnlyNext(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	email := s.browser().signUp()
	b := s.browser()

	// A session that expired while the page was open: the form posts, and log-in must not lead back to
	// a POST-only path, which a GET would answer with 405.
	b.expect(b.post("/connect/tokens", url.Values{fieldName: {"cli"}}), http.StatusSeeOther, "/login")
	b.expect(b.post("/login", url.Values{fieldEmail: {email}, fieldPassword: {password}}), http.StatusSeeOther, "/")
}

func TestOnboardingTakesANegativeBalance(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()
	b.signUp()

	created := b.post("/onboarding?lang=pt-BR", url.Values{
		fieldName: {"Conta"}, fieldCurrency: {brl}, fieldBalance: {"250,00"}, "negative": {"1"},
	})
	b.expect(created, http.StatusSeeOther, "/connect")
	resp := b.get("/api/v1/workspaces")
	if !strings.Contains(resp.body, `"initial_balance":"-250.00"`) {
		t.Errorf("workspaces = %s, want a balance of -250.00", resp.body)
	}
}

func TestOnboardingTakesAZeroBalance(t *testing.T) {
	t.Parallel()
	s := newSite(t, true)
	b := s.browser()
	b.signUp()

	b.expect(b.post("/onboarding", url.Values{fieldName: {"Empty"}, fieldCurrency: {brl}, fieldBalance: {"0.00"}}), http.StatusSeeOther, "/connect")
}
