//go:build integration

package httpapi_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpScenario calls tools as one user and records which tools it called.
type mcpScenario struct {
	*client
	called map[string]bool
}

func (s mcpScenario) ok(name string, args, out any) {
	s.t.Helper()
	s.called[name] = true
	s.toolOK(name, args, out)
}

func TestMCP_EveryToolRunsItsUseCase(t *testing.T) {
	t.Parallel()
	s := mcpScenario{client: newClient(t), called: map[string]bool{}}

	s.settings()
	w, other := s.workspaces()
	tagID := s.forecastAndTags(w)
	s.movements(w, tagID)
	s.transfers(w, other)
	s.checkedDays(w)
	s.views(w)
	s.deleteWorkspace(other)

	if called := slices.Sorted(maps.Keys(s.called)); len(called) != 27 {
		t.Errorf("the scenario called %d tools, want all 27: %v", len(called), called)
	}
}

// settings reads and changes the user's settings.
func (s mcpScenario) settings() {
	s.t.Helper()
	var me object
	s.ok("horizon_get_settings", object{}, &me)
	if me["id"] != s.userID.String() || me["today"] != "2026-11-15" {
		s.t.Errorf("horizon_get_settings = %v, want the caller and today in São Paulo", me)
	}
	s.ok("horizon_update_settings", object{keyDisplayName: "Ana"}, &me)
	if me[keyDisplayName] != "Ana" {
		s.t.Errorf("horizon_update_settings = %v, want the new name", me)
	}
}

// workspaces creates two workspaces, changes the first and reads them back.
func (s mcpScenario) workspaces() (w, other workspace) {
	s.t.Helper()
	s.ok("horizon_create_workspace", object{
		keyName: mainName, keyCurrency: brl, keyInitialBalance: "250.00", keyInitialBalanceDate: nov01,
	}, &w)
	s.ok("horizon_update_workspace", object{keyWorkspaceID: w.ID, keyName: homeName, keyForecastDivisor: 30}, &w)
	var got workspace
	s.ok("horizon_get_workspace", object{keyWorkspaceID: w.ID}, &got)
	if got != w || got.Name != homeName || got.ForecastDivisor != 30 {
		s.t.Errorf("horizon_get_workspace = %+v, want the changed workspace %+v", got, w)
	}
	s.ok("horizon_create_workspace", object{
		keyName: "Savings", keyCurrency: brl, keyInitialBalance: "0", keyInitialBalanceDate: nov01,
	}, &other)
	var list struct{ Workspaces []workspace }
	s.ok("horizon_list_workspaces", object{}, &list)
	if len(list.Workspaces) != 2 {
		s.t.Errorf("horizon_list_workspaces = %+v, want both workspaces", list)
	}
	return w, other
}

// forecastAndTags sets and reads the forecast, and creates a tag; it returns the tag's id.
func (s mcpScenario) forecastAndTags(w workspace) any {
	s.t.Helper()
	var forecast object
	s.ok("horizon_set_forecast", object{
		keyWorkspaceID: w.ID, keyCategories: []object{{keyName: foodName, keyMonthlyAmount: "300.00"}},
	}, &forecast)
	if forecast["daily_value"] != ten {
		s.t.Errorf("horizon_set_forecast = %v, want a daily value of 10.00", forecast)
	}
	var readForecast object
	s.ok("horizon_get_forecast", object{keyWorkspaceID: w.ID}, &readForecast)
	if !equalJSON(readForecast, forecast) {
		s.t.Errorf("horizon_get_forecast = %v, want %v", readForecast, forecast)
	}

	var tag object
	s.ok("horizon_create_tag", object{keyName: "Groceries", keyColor: blue}, &tag)
	var tags struct{ Tags []object }
	s.ok("horizon_list_tags", object{}, &tags)
	if len(tags.Tags) != 1 || !equalJSON(tags.Tags[0], tag) {
		s.t.Errorf("horizon_list_tags = %v, want the tag %v", tags, tag)
	}
	return tag["id"]
}

// movements logs a one-off and a series, edits an occurrence and deletes the one-off.
func (s mcpScenario) movements(w workspace, tagID any) {
	s.t.Helper()
	var oneOff, rent object
	s.ok("horizon_create_movement", object{
		keyWorkspaceID: w.ID, keyType: expense, keyAmount: "45.90", keyDate: nov03, keyDesc: marketName, keyTags: []any{tagID},
	}, &oneOff)
	var readMovement object
	s.ok("horizon_get_movement", object{keyMovementID: oneOff["id"]}, &readMovement)
	if !equalJSON(readMovement, oneOff) {
		s.t.Errorf("horizon_get_movement = %v, want %v", readMovement, oneOff)
	}
	s.ok("horizon_create_movement", object{
		keyWorkspaceID: w.ID, keyType: expense, keyAmount: "100.00", keyDate: nov10, keyDesc: rentName,
		keyRepetition: object{keyFrequency: monthly},
	}, &rent)
	s.ok("horizon_update_movement", object{
		keyMovementID: rent["id"], "occurrence": nov10, "scope": "this", keyAmount: "120.00",
	}, nil)
	s.ok("horizon_delete_movement", object{keyMovementID: oneOff["id"]}, nil)
	var lines struct{ Movements []object }
	s.ok("horizon_list_movements", object{keyWorkspaceID: w.ID, keyRangeFrom: nov01, keyRangeTo: nov30}, &lines)
	if len(lines.Movements) != 1 || lines.Movements[0][keyAmount] != "120.00" || lines.Movements[0]["occurrence"] != nov10 {
		s.t.Errorf("horizon_list_movements = %v, want only the rent's edited occurrence", lines.Movements)
	}
}

// transfers creates, reads and deletes a transfer.
func (s mcpScenario) transfers(w, other workspace) {
	s.t.Helper()
	var transfer object
	s.ok("horizon_create_transfer", object{keyFrom: w.ID, keyTo: other.ID, keyAmountSent: "50.00", keyDate: nov10}, &transfer)
	var readTransfer object
	s.ok("horizon_get_transfer", object{"transfer_id": transfer["id"]}, &readTransfer)
	if !equalJSON(readTransfer, transfer) {
		s.t.Errorf("horizon_get_transfer = %v, want %v", readTransfer, transfer)
	}
	s.ok("horizon_delete_transfer", object{"transfer_id": transfer["id"]}, nil)
}

// checkedDays marks a day as checked, reads it and clears the mark.
func (s mcpScenario) checkedDays(w workspace) {
	s.t.Helper()
	s.ok("horizon_check_day", object{keyWorkspaceID: w.ID, keyDate: nov03}, nil)
	var day struct{ Day struct{ Checked bool } }
	s.ok("horizon_get_day", object{keyWorkspaceID: w.ID, keyDate: nov03}, &day)
	if !day.Day.Checked {
		s.t.Errorf("horizon_get_day after horizon_check_day: checked = false")
	}
	s.ok("horizon_uncheck_day", object{keyWorkspaceID: w.ID, keyDate: nov03}, nil)
}

// views reads every view of the balance.
func (s mcpScenario) views(w workspace) {
	s.t.Helper()
	var month, ahead struct{ Days []object }
	s.ok("horizon_get_month_table", object{keyWorkspaceID: w.ID, keyMonth: novMonth}, &month)
	s.ok("horizon_get_horizon", object{keyWorkspaceID: w.ID}, &ahead)
	if len(month.Days) != 30 || len(ahead.Days) != 30+31+31 || ahead.Days[0][keyDate] != nov01 {
		s.t.Errorf("tables: %d days in the month, %d ahead from %v; want 30, and 92 from 2026-11-01",
			len(month.Days), len(ahead.Days), ahead.Days[0][keyDate])
	}
	var summary, tagTotals object
	var year struct{ Months []object }
	s.ok("horizon_get_month_summary", object{keyWorkspaceID: w.ID, keyMonth: novMonth}, &summary)
	s.ok("horizon_get_year_summary", object{keyWorkspaceID: w.ID, "year": "2026"}, &year)
	s.ok("horizon_get_tag_totals", object{keyWorkspaceID: w.ID, keyMonth: novMonth}, &tagTotals)
	if summary[keyMonth] != novMonth || len(year.Months) != 12 || tagTotals[keyMonth] != novMonth {
		s.t.Errorf("summaries: month %v, %d months in the year, tag totals of %v", summary[keyMonth], len(year.Months), tagTotals[keyMonth])
	}
}

// deleteWorkspace deletes a workspace.
func (s mcpScenario) deleteWorkspace(other workspace) {
	s.t.Helper()
	s.ok("horizon_delete_workspace", object{keyWorkspaceID: other.ID}, nil)
	var list struct{ Workspaces []workspace }
	s.ok("horizon_list_workspaces", object{}, &list)
	if len(list.Workspaces) != 1 {
		s.t.Errorf("after horizon_delete_workspace: %d workspaces, want 1", len(list.Workspaces))
	}
}

func TestMCP_RefusesWithTheCodeAndWhatToDo(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	w := c.newWorkspace(mainName)
	stranger := newClient(t)

	stranger.toolRefused("horizon_get_workspace", object{keyWorkspaceID: w.ID}, "workspace.not_found")
	c.toolRefused("horizon_get_workspace", object{keyWorkspaceID: "not-an-id"}, "id.invalid")
	c.toolRefused("horizon_get_month_table", object{keyWorkspaceID: w.ID, keyMonth: "November"}, codeMonthBad)
	c.toolRefused("horizon_create_movement", object{
		keyWorkspaceID: w.ID, keyType: expense, keyAmount: ten, keyDate: oct31,
	}, "movement.before_start_date")

	var rent object
	c.toolOK("horizon_create_movement", object{
		keyWorkspaceID: w.ID, keyType: expense, keyAmount: thousand, keyDate: nov10, keyRepetition: object{keyFrequency: monthly},
	}, &rent)
	text := c.toolRefused("horizon_update_movement", object{keyMovementID: rent["id"], keyAmount: ten}, "series.scope_unknown")
	if !strings.Contains(text, "ask the user") {
		t.Errorf("a series edit without a scope: %q, want a hint to ask the user", text)
	}

	// Arguments that break the input schema are the SDK's own refusal, before any use case.
	if res := c.tool("horizon_create_movement", object{keyWorkspaceID: w.ID, keyType: "rent", keyAmount: ten, keyDate: nov10}); !res.IsError {
		t.Errorf("a type outside the enum: %s, want a refusal", resultText(res))
	}
}

func TestMCP_LogsEachCallWithoutItsData(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	c := newClientLogging(t, now, slog.New(slog.NewJSONHandler(&logs, nil)))
	w := c.newWorkspace(mainName)

	c.toolOK("horizon_create_movement", object{
		keyWorkspaceID: w.ID, keyType: expense, keyAmount: "987.65", keyDate: nov03, keyDesc: "Secret dinner",
	}, nil)
	c.toolRefused("horizon_get_workspace", object{keyWorkspaceID: "not-an-id"}, "id.invalid")

	out := logs.String()
	for _, want := range []string{
		`"msg":"mcp.tool.served","tool":"horizon_create_movement","outcome":"ok"`,
		`"msg":"mcp.tool.served","tool":"horizon_get_workspace","outcome":"id.invalid"`,
		`"user_id":"` + c.userID.String() + `"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the log has no %s:\n%s", want, out)
		}
	}
	for _, secret := range []string{"987.65", "Secret dinner"} {
		if strings.Contains(out, secret) {
			t.Errorf("the log carries %q", secret)
		}
	}
}

func TestMCP_LargeResultsReadAsCompactText(t *testing.T) {
	t.Parallel()
	c := newClient(t)
	w := c.newWorkspace(mainName)
	c.add(w, expense, ten, nov03, marketName)
	ws := object{keyWorkspaceID: w.ID}
	with := func(extra object) object {
		args := maps.Clone(ws)
		maps.Copy(args, extra)
		return args
	}

	for name, tc := range map[string]struct {
		args object
		text string
	}{
		"horizon_get_month_table":  {with(object{keyMonth: novMonth}), "Balance table in BRL, 2026-11-01 to 2026-11-30."},
		"horizon_get_horizon":      {ws, "Balance table in BRL, 2026-11-01 to 2027-01-31."},
		"horizon_list_movements":   {with(object{keyRangeFrom: nov01, keyRangeTo: nov30}), "Movement lines in BRL."},
		"horizon_get_year_summary": {with(object{"year": "2026"}), "Year 2026 in BRL."},
		"horizon_get_tag_totals":   {with(object{keyMonth: novMonth}), "Totals per tag in BRL, 2026-11."},
	} {
		res := c.tool(name, tc.args)
		if text := resultText(res); res.IsError || !strings.HasPrefix(text, tc.text) || res.StructuredContent == nil {
			t.Errorf("%s: text %q, structured %v; want the compact text %q and the DTO", name, text, res.StructuredContent != nil, tc.text)
		}
	}

	// A small result reads as its JSON, which the SDK writes.
	res := c.tool("horizon_get_workspace", ws)
	var fromText workspace
	if err := json.Unmarshal([]byte(resultText(res)), &fromText); err != nil || fromText != w {
		t.Errorf("horizon_get_workspace text = %q, want the workspace's JSON", resultText(res))
	}
}

func TestMCP_TakesOnlyAPersonalAccessToken(t *testing.T) {
	t.Parallel()
	a := newRealAPI(t)
	p := a.person()
	secret, _ := a.newToken(p.session, "agent")
	revoked, revokedID := a.newToken(p.session, "old")
	a.expect(http.MethodDelete, pathTokens+"/"+revokedID, nil, a.withSession(p.session), http.StatusNoContent, nil)

	srv := httptest.NewServer(a.router)
	t.Cleanup(srv.Close)
	cs, err := connectMCP(t, srv.URL+"/mcp", secret)
	if err != nil {
		t.Fatalf("connect with the token: %v", err)
	}
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "horizon_get_settings", Arguments: object{}})
	if err != nil || res.IsError {
		t.Fatalf("horizon_get_settings with the token: %v %s", err, resultText(res))
	}
	if me, _ := res.StructuredContent.(map[string]any); me["id"] != p.id.String() {
		t.Errorf("horizon_get_settings = %v, want the token's owner", res.StructuredContent)
	}

	initialize := object{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": object{
		"protocolVersion": "2025-06-18", "capabilities": object{}, "clientInfo": object{"name": "test-agent", "version": "0"},
	}}
	for name, cred := range map[string]credential{
		"no credential":               noCredential,
		"a session cookie":            a.withSession(p.session),
		"an unknown token":            withBearer("hm_pat_UNKNOWNUNKNOWNUNKNOWNUNKN"),
		"a revoked token":             withBearer(revoked),
		"a session as a bearer token": withBearer(p.session),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := a.with(t).send(http.MethodPost, "/mcp", initialize, cred, func(r *http.Request) {
				r.Header.Set("Accept", "application/json, text/event-stream")
			})
			if rec.Code != http.StatusUnauthorized || !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
				t.Errorf("POST /mcp: %d, WWW-Authenticate %q; want 401 with a Bearer challenge", rec.Code, rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
}
