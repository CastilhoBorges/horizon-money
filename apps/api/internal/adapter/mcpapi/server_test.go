package mcpapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/mcpapi"
)

// session connects a client to the server definition in memory. No use case runs: the tests here read
// what the server declares.
func session(t *testing.T) *mcp.ClientSession {
	t.Helper()
	server := mcpapi.NewServer(mcpapi.Deps{Version: "1.2.3"})
	serverEnd, clientEnd := mcp.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), serverEnd, nil)
	if err != nil {
		t.Fatalf("server.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil)
	cs, err := client.Connect(t.Context(), clientEnd, nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// The tools of the MCP server design §6, with their hints: R read-only, D destructive, I idempotent.
var wantTools = map[string]string{
	"horizon_list_workspaces":   "R",
	"horizon_get_workspace":     "R",
	"horizon_create_workspace":  "",
	"horizon_update_workspace":  "I",
	"horizon_delete_workspace":  "DI",
	"horizon_get_forecast":      "R",
	"horizon_set_forecast":      "DI",
	"horizon_list_tags":         "R",
	"horizon_create_tag":        "",
	"horizon_create_movement":   "",
	"horizon_list_movements":    "R",
	"horizon_get_movement":      "R",
	"horizon_update_movement":   "I",
	"horizon_delete_movement":   "DI",
	"horizon_create_transfer":   "",
	"horizon_get_transfer":      "R",
	"horizon_delete_transfer":   "DI",
	"horizon_check_day":         "I",
	"horizon_uncheck_day":       "I",
	"horizon_get_month_table":   "R",
	"horizon_get_horizon":       "R",
	"horizon_get_day":           "R",
	"horizon_get_month_summary": "R",
	"horizon_get_year_summary":  "R",
	"horizon_get_tag_totals":    "R",
	"horizon_get_settings":      "R",
	"horizon_update_settings":   "I",
}

func TestServerDeclaresTheTools(t *testing.T) {
	t.Parallel()
	cs := session(t)

	got := map[string]*mcp.Tool{}
	for tool, err := range cs.Tools(t.Context(), nil) {
		if err != nil {
			t.Fatalf("tools/list error = %v", err)
		}
		got[tool.Name] = tool
	}
	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, slices.Sorted(maps.Keys(wantTools))) {
		t.Fatalf("tools = %v, want the %d tools of the design", names, len(wantTools))
	}

	for name, hints := range wantTools {
		checkTool(t, got[name], hints)
	}
}

// checkTool checks what the design asks of every tool: a title, a description, object schemas for its
// input and output, and its hints.
func checkTool(t *testing.T, tool *mcp.Tool, hints string) {
	t.Helper()
	name := tool.Name
	if tool.Title == "" || tool.Description == "" {
		t.Errorf("%s: title %q, description %q; want both", name, tool.Title, tool.Description)
	}
	for which, schema := range map[string]any{"input": tool.InputSchema, "output": tool.OutputSchema} {
		if s, _ := schema.(map[string]any); s["type"] != "object" {
			t.Errorf("%s: %s schema = %v, want an object schema", name, which, schema)
		}
	}
	a := tool.Annotations
	if a == nil {
		t.Errorf("%s: no annotations", name)
		return
	}
	readOnly, destructive := strings.Contains(hints, "R"), strings.Contains(hints, "D")
	if a.ReadOnlyHint != readOnly || a.IdempotentHint != strings.Contains(hints, "I") {
		t.Errorf("%s: readOnly %v, idempotent %v; want the hints %q", name, a.ReadOnlyHint, a.IdempotentHint, hints)
	}
	if a.OpenWorldHint == nil || *a.OpenWorldHint {
		t.Errorf("%s: openWorldHint = %v, want false", name, a.OpenWorldHint)
	}
	if !readOnly && (a.DestructiveHint == nil || *a.DestructiveHint != destructive) {
		t.Errorf("%s: destructiveHint = %v, want it declared as %v", name, a.DestructiveHint, destructive)
	}
}

func TestServerDeclaresThePrompts(t *testing.T) {
	t.Parallel()
	cs := session(t)

	// Each prompt's arguments, and whether the argument is required.
	want := map[string]map[string]bool{
		"close_month":  {"month": false, "workspace": false},
		"can_i_afford": {"amount": true, "date": false, "workspace": false},
		"log_spending": {"workspace": false},
	}
	got := map[string]*mcp.Prompt{}
	for prompt, err := range cs.Prompts(t.Context(), nil) {
		if err != nil {
			t.Fatalf("prompts/list error = %v", err)
		}
		got[prompt.Name] = prompt
	}
	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, slices.Sorted(maps.Keys(want))) {
		t.Fatalf("prompts = %v, want %v", names, slices.Sorted(maps.Keys(want)))
	}

	for name, args := range want {
		checkPrompt(t, cs, got[name], args)
	}
}

// checkPrompt checks a prompt's title, description and arguments, and that its text carries the values
// it was given and asks to answer in the user's language.
func checkPrompt(t *testing.T, cs *mcp.ClientSession, prompt *mcp.Prompt, args map[string]bool) {
	t.Helper()
	name := prompt.Name
	if prompt.Title == "" || prompt.Description == "" {
		t.Errorf("%s: title %q, description %q; want both", name, prompt.Title, prompt.Description)
	}
	declared := map[string]bool{}
	for _, a := range prompt.Arguments {
		if a.Description == "" {
			t.Errorf("%s: argument %s has no description", name, a.Name)
		}
		declared[a.Name] = a.Required
	}
	if !maps.Equal(declared, args) {
		t.Errorf("%s: arguments = %v, want %v", name, declared, args)
	}

	values := map[string]string{}
	for arg := range args {
		values[arg] = "value-of-" + arg
	}
	res, err := cs.GetPrompt(t.Context(), &mcp.GetPromptParams{Name: name, Arguments: values})
	if err != nil || len(res.Messages) == 0 {
		t.Fatalf("%s: prompts/get = %v, %v; want a message", name, res, err)
	}
	text := promptText(res)
	for _, value := range values {
		if !strings.Contains(text, value) {
			t.Errorf("%s: the prompt leaves out the argument value %q:\n%s", name, value, text)
		}
	}
	if !strings.Contains(text, "the user's language") {
		t.Errorf("%s: the prompt does not ask to answer in the user's language:\n%s", name, text)
	}
}

func TestServerIntroducesItself(t *testing.T) {
	t.Parallel()
	init := session(t).InitializeResult()

	if info := init.ServerInfo; info.Name != "horizon-money" || info.Title != "Horizon Money" || info.Version != "1.2.3" {
		t.Errorf("serverInfo = %+v, want horizon-money, Horizon Money, the build version", info)
	}
	// The rules of the MCP server design §9.1, each by a phrase that only it would use.
	for _, rule := range []string{
		"YYYY-MM-DD",           // formats
		"horizon_get_settings", // where today comes from
		"entrada = income",     // the pt-BR terms
		"this, following or all",
		"which workspace",
		"never invent",
		"the user's language",
	} {
		if !strings.Contains(init.Instructions, rule) {
			t.Errorf("instructions leave out %q:\n%s", rule, init.Instructions)
		}
	}
}

func promptText(res *mcp.GetPromptResult) string {
	var b strings.Builder
	for _, m := range res.Messages {
		if c, ok := m.Content.(*mcp.TextContent); ok {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}
