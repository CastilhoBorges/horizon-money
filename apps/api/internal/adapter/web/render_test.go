package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// sampleViews fills every page with data, so each template branch that shows something runs.
func sampleViews() map[string]view {
	used := time.Date(2026, time.November, 15, 16, 0, 0, 0, time.UTC)
	return map[string]view{
		pageSignUp:             {Form: map[string]string{"name": "Ana", "email": "ana@example.test"}, Errors: []message{{Key: "error.user.email_taken"}}, Fields: map[string]message{"email": {Key: "error.user.email_taken"}}},
		pageSignUp + "/closed": {SignUpClosed: true},
		pageLogIn:              {Next: "/connect", Errors: []message{{Key: "error.auth.rate_limited", Args: []string{"minutes", "3"}}}},
		pageOnboarding:         {Form: map[string]string{"currency": "BRL"}, Fields: map[string]message{"balance": {Key: "error.amount.invalid"}}, Errors: []message{{Key: "error.amount.invalid"}}},
		pageConnect: {
			MCPURL:       "https://money.example.test/mcp",
			TokensLoaded: true,
			NewToken:     &tokenView{ID: "01938f6e-0000-7000-8000-000000000001", Name: "cli", Secret: "hm_pat_SECRETSECRETSECRETSECRET"}, //nolint:gosec // a made-up token to render
			Tokens: []tokenView{
				{ID: "01938f6e-0000-7000-8000-000000000001", Name: "cli", Created: time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)},
				{ID: "01938f6e-0000-7000-8000-000000000002", Name: "old", Created: used, LastUsed: &used},
			},
		},
		pageConnect + "/empty": {MCPURL: "https://money.example.test/mcp", TokensLoaded: true},
		pageError:              {Errors: []message{{Key: "error.internal"}}},
	}
}

func TestEveryPageRendersInBothLanguages(t *testing.T) {
	t.Parallel()
	p, err := New(Deps{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	for name, v := range sampleViews() {
		page, _, _ := strings.Cut(name, "/")
		for _, l := range languages {
			t.Run(name+" "+string(l), func(t *testing.T) {
				t.Parallel()
				r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+page, nil)
				rec := httptest.NewRecorder()
				local := v // each language renders its own copy
				local.L = l
				p.render(rec, r, page, http.StatusOK, local)
				body := rec.Body.String()
				if rec.Code != http.StatusOK || !strings.HasPrefix(body, "<!doctype html>") {
					t.Fatalf("render(%s) = %d %.80q", name, rec.Code, body)
				}
				if strings.Contains(body, missingMark) {
					i := strings.Index(body, missingMark)
					t.Errorf("render(%s, %s) shows a key the catalogue lacks: %s", name, l, body[i:min(len(body), i+60)])
				}
				if !strings.Contains(body, `<html lang="`+string(l)+`">`) {
					t.Errorf("render(%s, %s) does not declare its language", name, l)
				}
			})
		}
	}
}

func renderConnect(t *testing.T, v view) string {
	t.Helper()
	p, err := New(Deps{})
	if err != nil {
		t.Fatal(err)
	}
	v.L = en
	rec := httptest.NewRecorder()
	p.render(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/connect/tokens", nil), pageConnect, http.StatusOK, v)
	return rec.Body.String()
}

// TestRenderShowsTheNewTokenOnce: the response that creates a token is the only place its secret shows,
// once, and without the list (the handler that creates it calls no other use case).
func TestRenderShowsTheNewTokenOnce(t *testing.T) {
	t.Parallel()
	v := sampleViews()[pageConnect]
	v.TokensLoaded = false // as createToken renders it: it never loads the list
	body := renderConnect(t, v)
	if n := strings.Count(body, v.NewToken.Secret); n != 1 {
		t.Errorf("the new token appears %d times, want once", n)
	}
	if strings.Contains(body, "/revoke") {
		t.Error("the page that shows a new token also lists tokens")
	}
}

func TestRenderListsTokensWithARevokeFormEach(t *testing.T) {
	t.Parallel()
	v := sampleViews()[pageConnect]
	v.NewToken = nil
	body := renderConnect(t, v)
	for _, tok := range v.Tokens {
		if !strings.Contains(body, `action="/connect/tokens/`+tok.ID+`/revoke"`) {
			t.Errorf("token %s has no revoke form", tok.ID)
		}
	}
	if strings.Contains(body, "hm_pat_") {
		t.Error("the token list shows a secret")
	}
}

// TestLanguageLinksPointAtThePagesOwnAddress: a page a POST rendered links its language switch to the
// page's GET address, never to the POST-only path (which would answer 405).
func TestLanguageLinksPointAtThePagesOwnAddress(t *testing.T) {
	t.Parallel()
	body := renderConnect(t, sampleViews()[pageConnect])
	if !strings.Contains(body, `href="/connect?lang=pt-BR"`) {
		t.Error("the language switch does not lead to /connect")
	}
	if strings.Contains(body, `href="/connect/tokens?`) {
		t.Error("the language switch leads to the POST-only /connect/tokens")
	}
}

// TestARefusedTokenNeverSaysThereAreNone: the page that refuses a token name has not loaded the list,
// so it links to it instead of claiming the person has no tokens.
func TestARefusedTokenNeverSaysThereAreNone(t *testing.T) {
	t.Parallel()
	v := view{MCPURL: "https://money.example.test/mcp", Errors: []message{{Key: "error.token.name_length"}}}
	body := renderConnect(t, v)
	if strings.Contains(body, "No tokens yet.") {
		t.Error("a page that never loaded the tokens says there are none")
	}
	if !strings.Contains(body, `href="/connect#tokens-title"`) {
		t.Error("the page does not link to the token list")
	}

	loaded := v
	loaded.Errors, loaded.TokensLoaded = nil, true
	if !strings.Contains(renderConnect(t, loaded), "No tokens yet.") {
		t.Error("a loaded, empty list does not say so")
	}
}
