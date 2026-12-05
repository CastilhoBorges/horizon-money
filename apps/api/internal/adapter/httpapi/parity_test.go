//go:build integration

package httpapi_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
)

// readView is one read view of the parity test: the route pattern the OpenAPI document names it by, the
// path the test calls on the §4.14 fixture, and the MCP tool with the arguments that ask the same.
type readView struct {
	name    string
	pattern string
	path    string
	tool    string
	args    object
}

func readViews(w workspace) []readView {
	ws := wsPath(w)
	in := func(extra object) object {
		args := object{keyWorkspaceID: w.ID}
		maps.Copy(args, extra)
		return args
	}
	return []readView{
		{
			"month table", "/api/v1/workspaces/{id}/days", ws + "/days?month=" + novMonth,
			"horizon_get_month_table", in(object{keyMonth: novMonth}),
		},
		{
			"horizon", "/api/v1/workspaces/{id}/horizon", ws + "/horizon?from=" + novMonth + "&months=2",
			"horizon_get_horizon", in(object{keyRangeFrom: novMonth, "months": 2}),
		},
		{
			"day detail", "/api/v1/workspaces/{id}/days/{date}", ws + "/days/" + nov10,
			"horizon_get_day", in(object{keyDate: nov10}),
		},
		{
			"month summary", "/api/v1/workspaces/{id}/months/{month}", ws + "/months/" + novMonth,
			"horizon_get_month_summary", in(object{keyMonth: novMonth}),
		},
		{
			"year summary", "/api/v1/workspaces/{id}/years/{year}", ws + "/years/2026",
			"horizon_get_year_summary", in(object{"year": "2026"}),
		},
		{
			"tag totals", "/api/v1/workspaces/{id}/tags-summary", ws + "/tags-summary?month=" + novMonth,
			"horizon_get_tag_totals", in(object{keyMonth: novMonth}),
		},
		{
			"movement list", "/api/v1/workspaces/{id}/movements", ws + "/movements?from=2026-11-01&to=2026-11-30",
			"horizon_list_movements", in(object{keyRangeFrom: nov01, keyRangeTo: nov30}),
		},
	}
}

// TestParity_ReadViews checks every read view on the §4.14 fixture, plus a tagged movement and a
// transfer: its HTTP body validates against the schema the OpenAPI document gives it, and the MCP tool
// that asks the same returns that very body as its structured content (golden rule 8).
func TestParity_ReadViews(t *testing.T) {
	t.Parallel()

	c := newClientAt(t, time.Date(2026, time.November, 27, 15, 0, 0, 0, time.UTC))
	w := acceptanceFixture(c)
	c.add(w, expense, ten, nov10, "Groceries", c.newTag(homeName))
	other := c.newWorkspace("Savings")
	c.call(http.MethodPost, "/api/v1/transfers", object{
		"from_workspace_id": other.ID, "to_workspace_id": w.ID, "amount_sent": ten, "date": nov10,
	}, http.StatusCreated, nil)

	for _, v := range readViews(w) {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			var body, structured any
			c.with(t).call(http.MethodGet, v.path, nil, http.StatusOK, &body)
			if err := responseSchema(t, v.pattern).Validate(body); err != nil {
				t.Errorf("GET %s does not match its OpenAPI schema: %v", v.pattern, err)
			}
			c.with(t).toolOK(v.tool, v.args, &structured)
			if !equalJSON(structured, body) {
				t.Errorf("%s returns\n%v\nwhile GET %s returns\n%v", v.tool, structured, v.pattern, body)
			}
		})
	}
}

// responseSchema is the schema the OpenAPI document gives a GET operation's 200 response, resolved with
// every component it refers to.
func responseSchema(t *testing.T, pattern string) *jsonschema.Resolved {
	t.Helper()
	raw, err := httpapi.OpenAPI()
	if err != nil {
		t.Fatalf("OpenAPI: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref string `json:"$ref"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
		Components struct {
			Schemas json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode the OpenAPI document: %v", err)
	}
	ref := doc.Paths[pattern]["get"].Responses["200"].Content["application/json"].Schema.Ref
	if ref == "" {
		t.Fatalf("the OpenAPI document has no 200 schema for GET %s", pattern)
	}
	const components, defs = "#/components/schemas/", "#/$defs/"
	root, err := json.Marshal(map[string]any{
		"$ref":  strings.Replace(ref, components, defs, 1),
		"$defs": json.RawMessage(strings.ReplaceAll(string(doc.Components.Schemas), components, defs)),
	})
	if err != nil {
		t.Fatalf("encode the schema: %v", err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(root, &schema); err != nil {
		t.Fatalf("decode the schema of GET %s: %v", pattern, err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatalf("resolve the schema of GET %s: %v", pattern, err)
	}
	return resolved
}
