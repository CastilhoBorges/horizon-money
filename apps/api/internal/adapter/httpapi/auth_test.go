package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
)

func TestCrossSiteWritesAreRefused(t *testing.T) {
	t.Parallel()
	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}})
	send := func(method, site string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/v1/tags", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	rec := send(http.MethodPost, "cross-site")
	var body problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusForbidden || body.Code != "request.cross_origin" {
		t.Errorf("cross-site POST: %d %s, want 403 request.cross_origin", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("cross-site POST: Content-Type = %q, want application/problem+json", got)
	}

	// Reads, same-origin writes and clients that send no browser headers all reach the authenticator.
	for _, tc := range []struct{ method, site string }{
		{http.MethodGet, "cross-site"},
		{http.MethodPost, "same-origin"},
		{http.MethodPost, ""},
	} {
		if rec := send(tc.method, tc.site); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with Sec-Fetch-Site %q: status = %d, want 401 from the authenticator", tc.method, tc.site, rec.Code)
		}
	}
}

func TestSessionCookie(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		cookie httpapi.SessionCookie
		want   string
		secure bool
	}{
		{name: "over https", cookie: httpapi.SessionCookie{Secure: true}, want: "__Host-hm_session", secure: true},
		{name: "plain HTTP", cookie: httpapi.SessionCookie{Secure: false}, want: "hm_session", secure: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			tt.cookie.Set(rec, "secret-token")
			c := onlyCookie(t, rec)
			if c.Name != tt.want || c.Value != "secret-token" || c.Secure != tt.secure {
				t.Errorf("Set() = %s=%q Secure=%v, want %s Secure=%v", c.Name, c.Value, c.Secure, tt.want, tt.secure)
			}
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" || c.MaxAge != 90*24*60*60 {
				t.Errorf("Set() = %+v, want HttpOnly, SameSite=Lax, Path=/, no Domain, Max-Age of 90 days", c)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.AddCookie(c)
			if token := tt.cookie.Read(req); token != "secret-token" {
				t.Errorf("Read() = %q, want the token Set wrote", token)
			}
		})
	}
}

func TestSessionCookie_Clear(t *testing.T) {
	t.Parallel()
	for _, cookie := range []httpapi.SessionCookie{{Secure: true}, {Secure: false}} {
		rec := httptest.NewRecorder()
		cookie.Clear(rec)
		if cleared := onlyCookie(t, rec); cleared.Name != cookie.Name() || cleared.Value != "" || cleared.MaxAge >= 0 {
			t.Errorf("Clear() = %+v, want %s expired", cleared, cookie.Name())
		}
	}
}

// onlyCookie is the one cookie a response sets.
func onlyCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("the response sets %d cookies, want 1", len(cookies))
	}
	return cookies[0]
}

// openAPIDocument is the parts of the OpenAPI document these tests read.
type openAPIDocument struct {
	Paths      map[string]map[string]openAPIOperation `json:"paths"`
	Components struct {
		Schemas map[string]openAPISchema `json:"schemas"`
	} `json:"components"`
}

type openAPIOperation struct {
	Security  []map[string][]string `json:"security"`
	Responses map[string]struct {
		Content map[string]struct {
			Schema openAPISchema `json:"schema"`
		} `json:"content"`
	} `json:"responses"`
}

type openAPISchema struct {
	Ref        string                   `json:"$ref"`
	Properties map[string]openAPISchema `json:"properties"`
	Items      *openAPISchema           `json:"items"`
}

func parsedOpenAPI(t *testing.T) openAPIDocument {
	t.Helper()
	raw, err := httpapi.OpenAPI()
	if err != nil {
		t.Fatalf("OpenAPI() error = %v", err)
	}
	var doc openAPIDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("OpenAPI() is not JSON: %v", err)
	}
	return doc
}

// The session-only operations manage credentials (accounts API design §8).
var sessionOnly = []string{
	"PUT /api/v1/me/password",
	"GET /api/v1/me/tokens",
	"POST /api/v1/me/tokens",
	"DELETE /api/v1/me/tokens/{id}",
}

func TestOperationsDeclareWhichCredentialsTheyTake(t *testing.T) {
	t.Parallel()
	doc := parsedOpenAPI(t)

	seen := 0
	for path, item := range doc.Paths {
		for method, op := range item {
			name := strings.ToUpper(method) + " " + path
			var schemes []string
			for _, requirement := range op.Security {
				for scheme := range requirement {
					schemes = append(schemes, scheme)
				}
			}
			slices.Sort(schemes)
			want := []string{"bearer", "session"}
			if slices.Contains(sessionOnly, name) {
				want = []string{"session"}
				seen++
			}
			if !slices.Equal(schemes, want) {
				t.Errorf("%s accepts %v, want %v", name, schemes, want)
			}
		}
	}
	if seen != len(sessionOnly) {
		t.Errorf("found %d of the %d session-only operations", seen, len(sessionOnly))
	}
}

// TestNoResponseSchemaNamesAHashOrPassword pins golden rule 13 at the contract: whatever a handler
// does, no documented response has a field for a password or a hash.
func TestNoResponseSchemaNamesAHashOrPassword(t *testing.T) {
	t.Parallel()
	doc := parsedOpenAPI(t)

	var walk func(where string, s openAPISchema, seen map[string]bool)
	walk = func(where string, s openAPISchema, seen map[string]bool) {
		if s.Ref != "" {
			name := strings.TrimPrefix(s.Ref, "#/components/schemas/")
			if seen[name] {
				return
			}
			seen[name] = true
			walk(where+" → "+name, doc.Components.Schemas[name], seen)
			return
		}
		for field, child := range s.Properties {
			lower := strings.ToLower(field)
			if strings.Contains(lower, "hash") || strings.Contains(lower, "password") {
				t.Errorf("%s has a field %q", where, field)
			}
			walk(where+"."+field, child, seen)
		}
		if s.Items != nil {
			walk(where+"[]", *s.Items, seen)
		}
	}
	responses := 0
	for path, item := range doc.Paths {
		for method, op := range item {
			for status, resp := range op.Responses {
				for _, content := range resp.Content {
					responses++
					walk(strings.ToUpper(method)+" "+path+" "+status, content.Schema, map[string]bool{})
				}
			}
		}
	}
	if responses == 0 {
		t.Fatal("the document has no response schema to check")
	}
}
