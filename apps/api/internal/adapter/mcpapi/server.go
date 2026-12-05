// Package mcpapi is the MCP door (ADR-0023): one tool per use case, except authentication, three prompts
// and the server's instructions. A tool is as thin as an HTTP handler (golden rule 8): it reads its
// input, calls one use case with the caller's user id and returns the DTO HTTP would send, so both doors
// return the same numbers. Large results also carry a compact text, which is what an agent reads.
package mcpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

// Deps are what the server needs. App may be zero when only the definitions are read, as the unit tests
// do.
type Deps struct {
	App    app.Services
	Logger *slog.Logger
	// Version is the build version the server introduces itself with.
	Version string
	// Caller is the user id of a request, which the door's gate put in its context.
	Caller func(context.Context) domain.ID
}

// NewServer builds the MCP server: its tools, prompts and instructions.
func NewServer(d Deps) *mcp.Server {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	d.Logger = slog.New(logging.NewHandler(d.Logger.Handler())) // the request id and user id of each line
	if d.Caller == nil {
		d.Caller = func(context.Context) domain.ID { return domain.ID{} }
	}
	s := mcp.NewServer(
		&mcp.Implementation{Name: "horizon-money", Title: "Horizon Money", Version: d.Version},
		&mcp.ServerOptions{Instructions: instructions},
	)
	t := door{app: d.App, caller: d.Caller, log: d.Logger}
	addWorkspaceTools(s, t)
	addMovementTools(s, t)
	addViewTools(s, t)
	addPrompts(s, t)
	return s
}

// Handler serves the server over Streamable HTTP, stateless: every POST is independent and gets one JSON
// reply, with no session id and no event stream. The router puts it behind the gate at /mcp.
func Handler(s *mcp.Server) http.Handler {
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// The SDK refuses a loopback listener reached under another host name, against DNS rebinding. The door
		// takes only a bearer token, which a rebound page cannot hold, and a self-hosted install behind a reverse
		// proxy on 127.0.0.1 would be refused (ADR-0023).
		DisableLocalhostProtection: true,
	})
}

// door is what every tool shares: the use cases, the caller and the log.
type door struct {
	app    app.Services
	caller func(context.Context) domain.ID
	log    *slog.Logger
}

// tool is one MCP tool: a use case behind a name, with the hints of the MCP server design §6.
type tool[In, Out any] struct {
	name, title, description string
	// hints holds R for read-only, D for destructive and I for idempotent.
	hints string
	// enums are the values the input schema declares for the properties the domain checks.
	enums []enum
	run   func(ctx context.Context, user domain.ID, in In) (Out, error)
	// text is the compact rendering of a large result; without it the agent reads the result's JSON.
	text func(Out) string
}

// add registers a tool. Its input and output schemas come from the same tags as the OpenAPI document,
// and the SDK checks every call's arguments and every result against them.
func add[In, Out any](s *mcp.Server, d door, t tool[In, Out]) {
	mcp.AddTool(s, &mcp.Tool{
		Name:         t.name,
		Title:        t.title,
		Description:  t.description,
		Annotations:  annotations(t.hints),
		InputSchema:  schemaOf[In](t.enums...),
		OutputSchema: schemaOf[Out](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		start := time.Now()
		out, err := t.run(ctx, d.caller(ctx), in)
		d.served(ctx, t.name, start, err)
		if err != nil {
			var zero Out
			return nil, zero, refusal(ctx, err)
		}
		if t.text == nil {
			return nil, out, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: t.text(out)}}}, out, nil
	})
}

// served writes the tool call's one log line: the tool, the outcome (ok, the domain code, or error) and
// the duration. Arguments and results are never logged: they hold descriptions and amounts.
func (d door) served(ctx context.Context, name string, start time.Time, err error) {
	outcome := "ok"
	if err != nil {
		outcome = "error"
		if rule, ok := errors.AsType[*domain.Error](err); ok {
			outcome = rule.Code
		}
	}
	d.log.LogAttrs(ctx, slog.LevelInfo, "mcp.tool.served",
		slog.String("tool", name), slog.String("outcome", outcome),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()))
}

// annotations are the tool's hints. No tool reaches outside the user's own data, and a tool that is not
// read-only states whether it is destructive.
func annotations(hints string) *mcp.ToolAnnotations {
	closed := false
	a := &mcp.ToolAnnotations{
		ReadOnlyHint: strings.Contains(hints, "R"), IdempotentHint: strings.Contains(hints, "I"), OpenWorldHint: &closed,
	}
	if !a.ReadOnlyHint {
		destructive := strings.Contains(hints, "D")
		a.DestructiveHint = &destructive
	}
	return a
}

// changed is the result of a tool that changes something and has nothing else to return, as the HTTP
// route answers 204.
type changed struct {
	OK bool `json:"ok" doc:"True: the change was made."`
}

var done = changed{OK: true}
