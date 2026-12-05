//go:build integration

package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const (
	keyForecastDivisor = "forecast_divisor"
	jpy                = "JPY"
)

func TestWorkspaces_CreateGetAndList(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	var created object
	c.call(http.MethodPost, "/api/v1/workspaces", object{
		keyName: mainName, keyCurrency: brl, keyInitialBalance: "250.5", keyInitialBalanceDate: nov01,
	}, http.StatusCreated, &created)

	want := object{
		"id": created["id"], keyName: mainName, keyCurrency: brl, keyInitialBalance: "250.50",
		keyInitialBalanceDate: nov01, keyForecastDivisor: float64(30), "archived": false,
		"balance_scale": object{"comfortable": "2000.00", "low": "1000.00", "critical": "-1000.00"},
	}
	if !equalJSON(created, want) {
		t.Errorf("created = %v, want exactly %v", created, want)
	}

	var got object
	c.call(http.MethodGet, "/api/v1/workspaces/"+str(t, created["id"]), nil, http.StatusOK, &got)
	if !equalJSON(got, want) {
		t.Errorf("get = %v, want %v", got, want)
	}

	var list struct{ Workspaces []workspace }
	c.call(http.MethodGet, "/api/v1/workspaces", nil, http.StatusOK, &list)
	if len(list.Workspaces) != 1 || list.Workspaces[0].ID != created["id"] {
		t.Errorf("list = %+v, want the one workspace", list.Workspaces)
	}
}

func TestWorkspaces_StartDefaultsToTodayInTheUsersTimezone(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	var w workspace
	c.call(http.MethodPost, "/api/v1/workspaces", object{keyName: mainName, keyCurrency: "jpy", keyInitialBalance: "1500"}, http.StatusCreated, &w)
	if w.InitialBalanceDate != "2026-11-15" || w.Currency != jpy || w.BalanceScale.Comfortable != "2000" {
		t.Errorf("workspace = %+v, want D0 2026-11-15 in JPY with a 2000 comfortable line", w)
	}
}

func TestWorkspaces_RefuseBadInput(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	valid := func(change func(object)) object {
		body := object{keyName: mainName, keyCurrency: brl, keyInitialBalance: "250.00", keyInitialBalanceDate: nov01}
		change(body)
		return body
	}
	tests := []struct {
		name   string
		body   object
		status int
		code   string
	}{
		{name: "empty name", body: valid(func(b object) { b["name"] = "" }), status: 422, code: "workspace.name_empty"},
		{name: "unknown currency", body: valid(func(b object) { b["currency"] = "XYZ" }), status: 422, code: "currency.unknown"},
		{name: "amount with a comma", body: valid(func(b object) { b[keyInitialBalance] = "250,00" }), status: 400, code: "amount.invalid"},
		{name: "too many decimals", body: valid(func(b object) { b[keyInitialBalance] = "250.001" }), status: 422, code: "amount.too_many_decimals"},
		{name: "bad date", body: valid(func(b object) { b[keyInitialBalanceDate] = "01/11/2026" }), status: 400, code: codeDateInvalid},
		{name: "missing name", body: valid(func(b object) { delete(b, "name") }), status: 400, code: "request.invalid"},
		{name: "NUL in the name", body: valid(func(b object) { b["name"] = "a\u0000b" }), status: 422, code: "text.invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c.with(t).refused(http.MethodPost, "/api/v1/workspaces", tt.body, tt.status, tt.code)
		})
	}
}

func TestWorkspaces_AnotherUsersWorkspaceIsNotFound(t *testing.T) {
	t.Parallel()

	owner, stranger := newClient(t), newClient(t)
	w := owner.newWorkspace(mainName)
	path := "/api/v1/workspaces/" + w.ID

	stranger.refused(http.MethodGet, path, nil, 404, "workspace.not_found")
	stranger.refused(http.MethodPatch, path, object{keyName: "Mine"}, 404, "workspace.not_found")
	stranger.refused(http.MethodDelete, path, nil, 404, "workspace.not_found")
	stranger.refused(http.MethodGet, path+"/forecast", nil, 404, "workspace.not_found")
	stranger.refused(http.MethodPut, path+"/forecast", object{keyCategories: []object{}}, 404, "workspace.not_found")
	stranger.refused(http.MethodGet, "/api/v1/workspaces/not-a-uuid", nil, 400, "id.invalid")

	var still workspace
	owner.call(http.MethodGet, path, nil, http.StatusOK, &still)
	if still.Name != "Main" {
		t.Errorf("name = %q after the stranger's attempts, want Main", still.Name)
	}
}

func TestWorkspaces_UpdateAndArchive(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	path := "/api/v1/workspaces/" + w.ID

	var updated workspace
	c.call(http.MethodPatch, path, object{
		keyName: homeName, keyForecastDivisor: 31, keyInitialBalanceDate: "2026-10-01",
		"balance_scale": object{"comfortable": "5000", "low": "500.50"},
	}, http.StatusOK, &updated)
	if updated.Name != homeName || updated.ForecastDivisor != 31 || updated.InitialBalanceDate != "2026-10-01" ||
		updated.BalanceScale.Comfortable != "5000.00" || updated.BalanceScale.Low != "500.50" || updated.BalanceScale.Critical != "-1000.00" {
		t.Errorf("updated = %+v", updated)
	}

	c.refused(http.MethodPatch, path, object{keyForecastDivisor: 27}, 422, "workspace.forecast_divisor_out_of_range")
	c.refused(http.MethodPatch, path, object{"balance_scale": object{"low": "9000"}}, 422, "workspace.balance_thresholds_out_of_order")

	c.call(http.MethodPatch, path, object{"archived": true}, http.StatusOK, &updated)
	var list struct{ Workspaces []workspace }
	c.call(http.MethodGet, "/api/v1/workspaces", nil, http.StatusOK, &list)
	if len(list.Workspaces) != 0 {
		t.Errorf("list = %+v, want the archived workspace left out", list.Workspaces)
	}
	c.call(http.MethodGet, "/api/v1/workspaces?include_archived=true", nil, http.StatusOK, &list)
	if len(list.Workspaces) != 1 || !list.Workspaces[0].Archived {
		t.Errorf("list with archived = %+v, want the archived workspace", list.Workspaces)
	}
}

func TestWorkspaces_CurrencyChangeKeepsTheWrittenNumbers(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	path := "/api/v1/workspaces/" + w.ID
	c.call(http.MethodPut, path+"/forecast", object{keyCategories: []object{{keyName: marketName, keyMonthlyAmount: "1200.00"}}}, http.StatusOK, nil)

	var yen workspace
	c.call(http.MethodPatch, path, object{keyCurrency: jpy}, http.StatusOK, &yen)
	if yen.Currency != jpy || yen.InitialBalance != "250" || yen.BalanceScale.Comfortable != "2000" || yen.BalanceScale.Critical != "-1000" {
		t.Errorf("after the change = %+v, want the same numbers in JPY", yen)
	}
	var forecast struct {
		Currency   string `json:"currency"`
		DailyValue string `json:"daily_value"`
		Categories []struct {
			MonthlyAmount string `json:"monthly_amount"`
		} `json:"categories"`
	}
	c.call(http.MethodGet, path+"/forecast", nil, http.StatusOK, &forecast)
	if forecast.Currency != jpy || forecast.DailyValue != "40" || len(forecast.Categories) != 1 || forecast.Categories[0].MonthlyAmount != "1200" {
		t.Errorf("forecast = %+v, want 1200 JPY a month, 40 a day", forecast)
	}

	// Cents that yen cannot hold refuse the whole change.
	c.call(http.MethodPatch, path, object{keyCurrency: brl, keyInitialBalance: "250.55"}, http.StatusOK, nil)
	c.refused(http.MethodPatch, path, object{keyCurrency: jpy}, 422, "amount.too_many_decimals")
	var still workspace
	c.call(http.MethodGet, path, nil, http.StatusOK, &still)
	if still.Currency != brl || still.InitialBalance != "250.55" {
		t.Errorf("after the refused change = %+v, want BRL 250.55 untouched", still)
	}
}

func TestWorkspaces_CurrencyIsFrozenOnceThereIsData(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	_, err := c.repos.Movements.Create(t.Context(), c.userID, domain.Movement{
		WorkspaceID: mustID(t, w.ID),
		Entry:       domain.Entry{Date: mustDate(t, "2026-11-03"), Type: domain.TypeExpense, Amount: 1000},
	})
	if err != nil {
		t.Fatalf("create movement: %v", err)
	}
	c.refused(http.MethodPatch, "/api/v1/workspaces/"+w.ID, object{keyCurrency: "USD"}, 409, "workspace.currency_frozen")
}

func TestWorkspaces_StartMovesLaterOnlyPastNoData(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w, other := c.newWorkspace(mainName), c.newWorkspace("Other")
	path := "/api/v1/workspaces/" + w.ID
	movement, err := c.repos.Movements.Create(t.Context(), c.userID, domain.Movement{
		WorkspaceID: mustID(t, w.ID),
		Entry:       domain.Entry{Date: mustDate(t, "2026-11-03"), Type: domain.TypeExpense, Amount: 1000},
	})
	if err != nil {
		t.Fatalf("create movement: %v", err)
	}
	transfer, err := c.repos.Transfers.Create(t.Context(), c.userID, domain.Transfer{
		FromWorkspaceID: mustID(t, other.ID), ToWorkspaceID: mustID(t, w.ID), AmountSent: 100, AmountReceived: 100,
		Date: mustDate(t, "2026-11-02"),
	})
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}

	p := c.refused(http.MethodPatch, path, object{keyInitialBalanceDate: "2026-11-04"}, 409, "workspace.data_before_start_date")
	var items []string
	for _, e := range p.Errors {
		items = append(items, e.Location+" "+e.Message)
	}
	want := []string{"transfers/" + transfer.ID.String() + " 2026-11-02", "movements/" + movement.ID.String() + " 2026-11-03"}
	if !slices.Equal(items, want) {
		t.Errorf("offending items = %v, want %v", items, want)
	}

	c.call(http.MethodPatch, path, object{keyInitialBalanceDate: "2026-11-02"}, http.StatusOK, nil)
	c.call(http.MethodPatch, path, object{keyInitialBalanceDate: "2026-09-01"}, http.StatusOK, nil)
}

func TestWorkspaces_Delete(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w, from, to := c.newWorkspace(mainName), c.newWorkspace("From"), c.newWorkspace("To")
	if _, err := c.repos.Transfers.Create(t.Context(), c.userID, domain.Transfer{
		FromWorkspaceID: mustID(t, from.ID), ToWorkspaceID: mustID(t, to.ID), AmountSent: 100, AmountReceived: 100,
		Date: mustDate(t, "2026-11-02"),
	}); err != nil {
		t.Fatalf("create transfer: %v", err)
	}

	c.call(http.MethodDelete, "/api/v1/workspaces/"+w.ID, nil, http.StatusNoContent, nil)
	c.refused(http.MethodGet, "/api/v1/workspaces/"+w.ID, nil, 404, "workspace.not_found")
	c.refused(http.MethodDelete, "/api/v1/workspaces/"+from.ID, nil, 409, "workspace.has_transfers")
}

func TestWorkspaces_Forecast(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	path := "/api/v1/workspaces/" + w.ID + "/forecast"

	var forecast object
	c.call(http.MethodPut, path, object{keyCategories: []object{
		{keyName: marketName, keyMonthlyAmount: "600.00"}, {keyName: "Transport", keyMonthlyAmount: "400"},
	}}, http.StatusOK, &forecast)
	want := object{
		keyCurrency: brl, keyForecastDivisor: float64(30), "daily_value": "33.33",
		keyCategories: []any{object{keyName: marketName, keyMonthlyAmount: "600.00"}, object{keyName: "Transport", keyMonthlyAmount: "400.00"}},
	}
	if !equalJSON(forecast, want) {
		t.Errorf("forecast = %v, want %v", forecast, want)
	}

	c.refused(http.MethodPut, path, object{keyCategories: []object{{keyName: "", keyMonthlyAmount: "1"}}}, 422, "forecast.name_empty")
	c.refused(http.MethodPut, path, object{keyCategories: []object{{keyName: "Gift", keyMonthlyAmount: "0"}}}, 422, "forecast.amount_not_positive")

	c.call(http.MethodPut, path, object{keyCategories: []object{}}, http.StatusOK, &forecast)
	if forecast["daily_value"] != "0.00" {
		t.Errorf("daily value after clearing = %v, want 0.00", forecast["daily_value"])
	}
}
