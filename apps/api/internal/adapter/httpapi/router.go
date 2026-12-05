// Package httpapi is the HTTP adapter: it routes requests to use cases and maps results to DTOs. Handlers
// stay thin (golden rule 8): parse, call one use case, map the result.
package httpapi

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

// apiVersion is the version of the /api/v1 contract the OpenAPI document states.
const apiVersion = "1"

// Deps are what the router needs. App may be zero when only the OpenAPI document is wanted. Pages, when
// set, mounts the account pages on the same server, behind the same request id, access line and
// cross-origin protection. MCP, when set, is the MCP door, served at /mcp behind the same middleware to
// the callers MCPAuth identifies (ADR-0023).
type Deps struct {
	Logger  *slog.Logger
	Auth    Authenticator
	App     app.Services
	Pages   func(mux *http.ServeMux)
	MCP     http.Handler
	MCPAuth Authenticator
}

// NewRouter returns the HTTP handler for the whole API: /healthz, the OpenAPI document and docs under
// /api, and the authenticated operations under /api/v1.
func NewRouter(d Deps) http.Handler {
	logger := slog.New(slog.DiscardHandler)
	if d.Logger != nil {
		logger = d.Logger
	}
	logger = slog.New(logging.NewHandler(logger.Handler()))
	if d.Auth == nil {
		d.Auth = NoAccounts{}
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", Route("/healthz", http.HandlerFunc(healthz)))
	newAPI(mux, d)
	if d.Pages != nil {
		d.Pages(mux)
	}
	if d.MCP != nil {
		if d.MCPAuth == nil {
			d.MCPAuth = NoAccounts{}
		}
		mux.Handle("/mcp", Route("/mcp", requireCaller(d.MCPAuth, d.MCP)))
	}
	return observe(logger, crossOriginProtection().Handler(mux))
}

// crossOriginProtection refuses cross-origin browser writes (CSRF): the session cookie authenticates
// the API, and the account pages' forms post to the same server. Clients that send neither
// Sec-Fetch-Site nor Origin, such as agents and scripts, pass, and so do safe methods.
func crossOriginProtection() *http.CrossOriginProtection {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeRawProblem(w, newProblem(http.StatusForbidden, "request.cross_origin"))
	}))
	return cop
}

// OpenAPI is the API's OpenAPI 3.1 document, the same bytes every time.
func OpenAPI() ([]byte, error) {
	api := newAPI(http.NewServeMux(), Deps{Auth: NoAccounts{}})
	doc, err := json.MarshalIndent(api.OpenAPI(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal the OpenAPI document: %w", err)
	}
	return append(doc, '\n'), nil
}

func newAPI(mux *http.ServeMux, d Deps) huma.API {
	useProblems()
	config := huma.DefaultConfig("Horizon Money API", apiVersion)
	config.Info.Description = "Personal-finance forecasting: workspaces, movements, transfers and the day-by-day balance. " +
		"Amounts are decimal strings in the workspace's currency; dates are YYYY-MM-DD."
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = "/api/docs"
	config.SchemasPath = "/api/schemas"
	config.CreateHooks = nil // no $schema field in the bodies: payloads carry only what clients use
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		bearer: {Type: "http", Scheme: "bearer", Description: "A personal access token (hm_pat_…)."},
		session: {
			Type: "apiKey", In: "cookie", Name: SessionCookie{Secure: true}.Name(),
			Description: "The session cookie the account pages set; hm_session on a plain-HTTP install.",
		},
	}

	api := humago.New(mux, config)
	api.UseMiddleware(authenticate(api, d.Auth))
	registerMe(api, d.App.Accounts)
	registerWorkspaces(api, d.App.Workspaces)
	registerMovements(api, d.App.Movements, d.App.Views)
	registerTags(api, d.App.Tags)
	registerCheckedDays(api, d.App.CheckedDays)
	registerTransfers(api, d.App.Transfers)
	registerViews(api, d.App.Views)
	return api
}

// operation describes an authenticated /api/v1 operation, which takes a token or a session.
func operation(method, path, id, summary, tag string) huma.Operation {
	return huma.Operation{
		OperationID: id,
		Method:      method,
		Path:        "/api/v1" + path,
		Summary:     summary,
		Tags:        []string{tag},
		Security:    []map[string][]string{{bearer: {}}, {session: {}}},
	}
}

// sessionOperation describes an operation that manages credentials, which only a session may call.
func sessionOperation(method, path, id, summary, tag string) huma.Operation {
	op := operation(method, path, id, summary, tag)
	op.Security = []map[string][]string{{session: {}}}
	return op
}

// withID parses a path id and runs the handler's use case with it. A malformed id and any error the use
// case returns become the problem the handler answers, so a handler holds no error mapping of its own.
func withID[O any](raw string, fn func(domain.ID) (*O, error)) (*O, error) {
	id, err := domain.ParseID(raw)
	if err != nil {
		return nil, problemFrom(err)
	}
	out, err := fn(id)
	if err != nil {
		return nil, problemFrom(err)
	}
	return out, nil
}

// healthz reports that the process is up. It never touches dependencies, so orchestrators can use it as
// a liveness probe.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
}
