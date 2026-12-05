package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func TestHealthzReportsOK(t *testing.T) {
	t.Parallel()

	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Errorf("body = %s, want {\"status\":\"ok\"}", got)
	}
}

func TestHealthzRejectsOtherMethods(t *testing.T) {
	t.Parallel()

	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/healthz", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

// oneCaller identifies every request as the same user.
type oneCaller struct{ id domain.ID }

func (a oneCaller) Authenticate(*http.Request) (httpapi.Caller, error) {
	return httpapi.Caller{UserID: a.id}, nil
}

func TestMCPTakesOnlyIdentifiedCallers(t *testing.T) {
	t.Parallel()
	var reached domain.ID
	door := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = httpapi.CallerID(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	post := func(auth httpapi.Authenticator) *httptest.ResponseRecorder {
		router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}, MCP: door, MCPAuth: auth})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	rec := post(httpapi.NoAccounts{})
	var body problem
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusUnauthorized || body.Code != "auth.unauthenticated" {
		t.Errorf("POST /mcp without a credential: %d %s, want 401 auth.unauthenticated", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer realm="horizon-money"` {
		t.Errorf("WWW-Authenticate = %q, want the Bearer challenge", got)
	}
	if got := rec.Header().Get("Content-Type"); got != problemJSON {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	if !reached.IsZero() {
		t.Errorf("the MCP door was reached without a caller")
	}

	someone, err := domain.ParseID("01a24774-c2de-7b26-8cfd-238e8e8f110b")
	if err != nil {
		t.Fatal(err)
	}
	rec = post(oneCaller{id: someone})
	if rec.Code != http.StatusOK || reached != someone {
		t.Errorf("POST /mcp with a caller: %d, door saw %v; want 200 and the caller %v", rec.Code, reached, someone)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store on a caller's response", got)
	}
}
