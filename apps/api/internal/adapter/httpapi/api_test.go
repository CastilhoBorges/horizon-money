package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// problemJSON is the media type of every refusal.
const problemJSON = "application/problem+json"

// problem is the RFC 9457 body every error carries.
type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Code   string `json:"code"`
	Errors []struct {
		Location string `json:"location"`
		Message  string `json:"message"`
	} `json:"errors"`
}

// openAPIOperations lists every operation the API documents, as method and path.
func openAPIOperations(t *testing.T) [][2]string {
	t.Helper()
	doc, err := httpapi.OpenAPI()
	if err != nil {
		t.Fatalf("OpenAPI() error = %v", err)
	}
	var parsed struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(doc, &parsed); err != nil {
		t.Fatalf("OpenAPI() is not JSON: %v", err)
	}
	var out [][2]string
	for path, item := range parsed.Paths {
		for method := range item {
			out = append(out, [2]string{strings.ToUpper(method), path})
		}
	}
	return out
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// concrete fills a documented path's parameters with well-formed values.
func concrete(path string) string {
	return pathParam.ReplaceAllStringFunc(path, func(p string) string {
		switch {
		case strings.Contains(p, "date"):
			return "2026-11-01"
		case strings.Contains(p, "month"):
			return "2026-11"
		case strings.Contains(p, "year"):
			return "2026"
		default:
			return "01938f6e-0000-7000-8000-000000000001"
		}
	})
}

func TestEveryAPIOperationNeedsACaller(t *testing.T) {
	t.Parallel()

	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}})
	operations := openAPIOperations(t)
	if len(operations) == 0 {
		t.Fatal("the API documents no operation")
	}

	for _, op := range operations {
		method, path := op[0], op[1]
		if !strings.HasPrefix(path, "/api/v1/") {
			t.Errorf("%s %s is outside /api/v1", method, path)
			continue
		}
		req := httptest.NewRequestWithContext(t.Context(), method, concrete(path), strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want %d", method, path, rec.Code, http.StatusUnauthorized)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != problemJSON {
			t.Errorf("%s %s: Content-Type = %q, want application/problem+json", method, path, got)
		}
		if got := rec.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, "Bearer") {
			t.Errorf("%s %s: WWW-Authenticate = %q, want a Bearer challenge", method, path, got)
		}
		var body problem
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != "auth.unauthenticated" || body.Status != http.StatusUnauthorized {
			t.Errorf("%s %s: body = %s, want the auth.unauthenticated problem", method, path, rec.Body.String())
		}
	}
}

func TestOpenAPIDocumentIsStable(t *testing.T) {
	t.Parallel()

	first, err := httpapi.OpenAPI()
	if err != nil {
		t.Fatalf("OpenAPI() error = %v", err)
	}
	second, err := httpapi.OpenAPI()
	if err != nil {
		t.Fatalf("OpenAPI() error = %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Error("two OpenAPI() calls returned different documents")
	}
	var head struct {
		OpenAPI string `json:"openapi"`
	}
	if err := json.Unmarshal(first, &head); err != nil || head.OpenAPI != "3.1.0" {
		t.Errorf("openapi = %q (error %v), want 3.1.0", head.OpenAPI, err)
	}
}

func TestOpenAPIIsServedWithoutACaller(t *testing.T) {
	t.Parallel()

	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/openapi.json", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

// codeDateInvalid is the code of a date that does not parse, which many tests expect.
const codeDateInvalid = "date.invalid"

// statuses pins the HTTP status of every domain error code (spec §6). A new code fails this test until
// it is classified here.
var statuses = map[string]int{
	"amount.invalid":                            400,
	codeDateInvalid:                             400,
	"id.invalid":                                400,
	"month.invalid":                             400,
	"percent.invalid":                           400,
	"year.invalid":                              400,
	"auth.invalid_credentials":                  401,
	"auth.signup_disabled":                      403,
	"movement.not_found":                        404,
	"tag.not_found":                             404,
	"token.not_found":                           404,
	"transfer.not_found":                        404,
	"user.not_found":                            404,
	"workspace.not_found":                       404,
	"tag.name_taken":                            409,
	"user.email_taken":                          409,
	"workspace.currency_frozen":                 409,
	"workspace.data_before_start_date":          409,
	"workspace.has_transfers":                   409,
	"auth.rate_limited":                         429,
	"amount.too_large":                          422,
	"amount.too_many_decimals":                  422,
	"currency.unknown":                          422,
	"day.before_start_date":                     422,
	"description.too_long":                      422,
	"forecast.amount_not_positive":              422,
	"forecast.name_empty":                       422,
	"horizon.months_out_of_range":               422,
	"movement.amount_not_positive":              422,
	"movement.before_start_date":                422,
	"movement.type_unknown":                     422,
	"page.limit_out_of_range":                   422,
	"page.offset_negative":                      422,
	"range.end_before_start":                    422,
	"series.end_before_start":                   422,
	"series.frequency_unknown":                  422,
	"series.installment_part_too_small":         422,
	"series.installments_out_of_range":          422,
	"series.invalid":                            422,
	"series.not_an_occurrence":                  422,
	"series.scope_unknown":                      422,
	"series.split_at_first_occurrence":          422,
	"series.type_change_needs_scope":            422,
	"tag.color_unknown":                         422,
	"tag.name_length":                           422,
	"text.invalid":                              422,
	"token.name_length":                         422,
	"transfer.amount_not_positive":              422,
	"transfer.amount_received_required":         422,
	"transfer.before_start_date":                422,
	"transfer.same_workspace":                   422,
	"user.display_name_length":                  422,
	"user.email_invalid":                        422,
	"user.password_incorrect":                   422,
	"user.password_length":                      422,
	"user.savings_target_out_of_order":          422,
	"user.timezone_unknown":                     422,
	"workspace.balance_thresholds_out_of_order": 422,
	"workspace.forecast_divisor_out_of_range":   422,
	"workspace.name_empty":                      422,
}

func TestEveryDomainErrorHasAStatus(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for _, e := range domain.Errors() {
		seen[e.Code] = true
		want, ok := statuses[e.Code]
		if !ok {
			t.Errorf("domain error %q has no expected status; classify it in this test", e.Code)
			continue
		}
		if got := httpapi.StatusOf(e); got != want {
			t.Errorf("StatusOf(%q) = %d, want %d", e.Code, got, want)
		}
	}
	for code := range statuses {
		if !seen[code] {
			t.Errorf("%q is not a domain error", code)
		}
	}
}

func TestRequestIDs(t *testing.T) {
	t.Parallel()

	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}})
	generated := regexp.MustCompile(`^[0-9a-f]{32}$`)

	tests := []struct {
		name     string
		incoming string
		keep     bool
	}{
		{name: "a well-formed incoming id is kept", incoming: "req-2026.11_30", keep: true},
		{name: "a missing id is generated"},
		{name: "an id with spaces is replaced", incoming: "not ok"},
		{name: "a long id is replaced", incoming: strings.Repeat("a", 65)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
			if tt.incoming != "" {
				req.Header.Set("X-Request-Id", tt.incoming)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			got := rec.Header().Get("X-Request-Id")
			if tt.keep && got != tt.incoming {
				t.Errorf("X-Request-Id = %q, want %q", got, tt.incoming)
			}
			if !tt.keep && !generated.MatchString(got) {
				t.Errorf("X-Request-Id = %q, want a generated id", got)
			}
		})
	}
}

// recorder keeps every log record so a test can inspect what was logged.
type recorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (r *recorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorder) Handle(_ context.Context, rec slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, rec)
	return nil
}
func (r *recorder) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *recorder) WithGroup(string) slog.Handler      { return r }

func (r *recorder) attrs(message string) []map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []map[string]string
	for _, rec := range r.records {
		if rec.Message != message {
			continue
		}
		attrs := map[string]string{"level": rec.Level.String()}
		rec.Attrs(func(a slog.Attr) bool {
			attrs[a.Key] = a.Value.String()
			return true
		})
		out = append(out, attrs)
	}
	return out
}

func TestEveryRequestIsLoggedOnce(t *testing.T) {
	t.Parallel()

	logs := &recorder{}
	router := httpapi.NewRouter(httpapi.Deps{Auth: httpapi.NoAccounts{}, Logger: slog.New(logs)})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/workspaces?include_archived=true", nil)
	req.Header.Set("X-Request-Id", "req-1")
	router.ServeHTTP(httptest.NewRecorder(), req)

	lines := logs.attrs("http.request.served")
	if len(lines) != 1 {
		t.Fatalf("logged %d http.request.served lines, want 1", len(lines))
	}
	want := map[string]string{"method": "GET", "route": "/api/v1/workspaces", "status": "401", "request_id": "req-1"}
	for key, value := range want {
		if lines[0][key] != value {
			t.Errorf("%s = %q, want %q (line %v)", key, lines[0][key], value, lines[0])
		}
	}
	if _, ok := lines[0]["duration_ms"]; !ok {
		t.Errorf("no duration_ms in %v", lines[0])
	}
}
