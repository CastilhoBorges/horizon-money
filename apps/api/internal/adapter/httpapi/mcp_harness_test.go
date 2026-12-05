//go:build integration

package httpapi_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/mcpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
)

// mcpDoor is the MCP door over the services, as main mounts it.
func mcpDoor(services app.Services, logger *slog.Logger) http.Handler {
	return mcpapi.Handler(mcpapi.NewServer(mcpapi.Deps{App: services, Logger: logger, Version: "test", Caller: httpapi.CallerID}))
}

// agentConn is a client's MCP session, opened on first use and shared by the client's copies, such as
// its subtests.
type agentConn struct {
	t       *testing.T // the test that owns the server
	once    sync.Once
	session *mcp.ClientSession
	err     error
}

// session is the client's MCP session: the SDK's client over HTTP, calling /mcp as the client's user.
func (c *client) session() *mcp.ClientSession {
	c.t.Helper()
	a := c.agent
	a.once.Do(func() {
		srv := httptest.NewServer(c.router)
		a.t.Cleanup(srv.Close)
		a.session, a.err = connectMCP(a.t, srv.URL+"/mcp", c.userID.String())
	})
	if a.err != nil {
		c.t.Fatalf("connect to /mcp: %v", a.err)
	}
	return a.session
}

// connectMCP opens an MCP session at the endpoint, sending the token as a bearer token ("" for none).
func connectMCP(t *testing.T, endpoint, token string) (*mcp.ClientSession, error) {
	t.Helper()
	httpClient := &http.Client{Transport: bearerTransport{token: token, next: http.DefaultTransport}}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "0"}, nil)
	cs, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: httpClient}, nil)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs, nil
}

// bearerTransport sends every request with the token, as an agent configured with it does.
type bearerTransport struct {
	token string
	next  http.RoundTripper
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if b.token != "" {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	return b.next.RoundTrip(r)
}

// tool calls an MCP tool as the client's user. A protocol failure fails the test; a refusal comes back as
// a result with isError.
func (c *client) tool(name string, args any) *mcp.CallToolResult {
	c.t.Helper()
	res, err := c.session().CallTool(c.t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		c.t.Fatalf("%s: %v", name, err)
	}
	return res
}

// toolOK calls a tool, expects it to succeed and decodes its structured content into out (nil to skip).
func (c *client) toolOK(name string, args, out any) {
	c.t.Helper()
	res := c.tool(name, args)
	if res.IsError {
		c.t.Fatalf("%s refused: %s", name, resultText(res))
	}
	if out == nil {
		return
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		c.t.Fatalf("%s: marshal the structured content: %v", name, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		c.t.Fatalf("%s: decode the structured content %s: %v", name, raw, err)
	}
}

// toolRefused calls a tool and expects a refusal with the code; it returns the refusal's text.
func (c *client) toolRefused(name string, args any, code string) string {
	c.t.Helper()
	res := c.tool(name, args)
	text := resultText(res)
	if !res.IsError || !strings.HasPrefix(text, code+": ") {
		c.t.Fatalf("%s: isError %v, %q; want a refusal %s: <hint>", name, res.IsError, text, code)
	}
	return text
}

// resultText is a result's text content.
func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, content := range res.Content {
		if t, ok := content.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}
