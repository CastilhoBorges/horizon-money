//go:build integration

package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

const (
	transfersPath         = "/api/v1/transfers"
	keyFrom               = "from_workspace_id"
	keyTo                 = "to_workspace_id"
	keyAmountSent         = "amount_sent"
	keyAmountRecv         = "amount_received"
	usd                   = "USD"
	nov20                 = "2026-11-20"
	codeAmountNotPositive = "transfer.amount_not_positive"
)

// newUSDWorkspace creates a USD workspace with D0 = 2026-11-10.
func (c *client) newUSDWorkspace(name string) workspace {
	c.t.Helper()
	var w workspace
	c.call(http.MethodPost, "/api/v1/workspaces", object{
		keyName: name, keyCurrency: usd, keyInitialBalance: "10.00", keyInitialBalanceDate: "2026-11-10",
	}, http.StatusCreated, &w)
	return w
}

func TestTransfers_CrossCurrencyRoundTrip(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	from, to := c.newWorkspace("Reais"), c.newUSDWorkspace("Dollars")

	var created object
	c.call(http.MethodPost, transfersPath, object{
		keyFrom: from.ID, keyTo: to.ID, keyAmountSent: "500.5", keyAmountRecv: "90", keyDate: nov20, keyDesc: "Savings",
	}, http.StatusCreated, &created)
	want := object{
		"id": created["id"], keyFrom: from.ID, keyTo: to.ID,
		keyAmountSent: "500.50", "currency_sent": brl, keyAmountRecv: "90.00", "currency_received": usd,
		keyDate: nov20, keyDesc: "Savings",
	}
	if !equalJSON(created, want) {
		t.Errorf("created = %v, want exactly %v", created, want)
	}

	path := transfersPath + "/" + str(t, created["id"])
	var got object
	c.call(http.MethodGet, path, nil, http.StatusOK, &got)
	if !equalJSON(got, want) {
		t.Errorf("get = %v, want %v", got, want)
	}
	c.call(http.MethodDelete, path, nil, http.StatusNoContent, nil)
	c.refused(http.MethodGet, path, nil, 404, "transfer.not_found")
	c.refused(http.MethodDelete, path, nil, 404, "transfer.not_found")
}

func TestTransfers_SameCurrencyDefaultsTheReceivedAmount(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	from, to := c.newWorkspace("One"), c.newWorkspace("Two")

	var created object
	c.call(http.MethodPost, transfersPath, object{keyFrom: from.ID, keyTo: to.ID, keyAmountSent: "40", keyDate: nov20}, http.StatusCreated, &created)
	if created[keyAmountRecv] != "40.00" || created["currency_received"] != brl || created[keyDesc] != "" {
		t.Errorf("created = %v, want amount_received 40.00 BRL and an empty description", created)
	}
	c.call(http.MethodPost, transfersPath, object{keyFrom: from.ID, keyTo: to.ID, keyAmountSent: "40", keyAmountRecv: "39", keyDate: nov20}, http.StatusCreated, &created)
	if created[keyAmountRecv] != "39.00" {
		t.Errorf("amount_received = %v, want the one given, 39.00", created[keyAmountRecv])
	}
}

func TestTransfers_RefuseBadInput(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	from, to, dollars := c.newWorkspace("One"), c.newWorkspace("Two"), c.newUSDWorkspace("Dollars")
	valid := func(change func(object)) object {
		body := object{keyFrom: from.ID, keyTo: to.ID, keyAmountSent: "10.00", keyDate: nov20}
		change(body)
		return body
	}
	tests := []struct {
		name   string
		body   object
		status int
		code   string
	}{
		{name: "same workspace", body: valid(func(b object) { b[keyTo] = from.ID }), status: 422, code: "transfer.same_workspace"},
		{name: "zero sent", body: valid(func(b object) { b[keyAmountSent] = "0" }), status: 422, code: codeAmountNotPositive},
		{name: "negative sent", body: valid(func(b object) { b[keyAmountSent] = "-5" }), status: 422, code: codeAmountNotPositive},
		{name: "zero received", body: valid(func(b object) { b[keyAmountRecv] = "0" }), status: 422, code: codeAmountNotPositive},
		{name: "malformed sent", body: valid(func(b object) { b[keyAmountSent] = "10,00" }), status: 400, code: "amount.invalid"},
		{name: "too many decimals in the destination currency", body: valid(func(b object) { b[keyTo] = dollars.ID; b[keyAmountRecv] = "1.001" }), status: 422, code: "amount.too_many_decimals"},
		{name: "received required across currencies", body: valid(func(b object) { b[keyTo] = dollars.ID }), status: 422, code: "transfer.amount_received_required"},
		{name: "long description", body: valid(func(b object) { b[keyDesc] = strings.Repeat("a", 101) }), status: 422, code: "description.too_long"},
		{name: "NUL in the description", body: valid(func(b object) { b[keyDesc] = "a\u0000b" }), status: 422, code: "text.invalid"},
		{name: "before the source start", body: valid(func(b object) { b[keyDate] = "2026-10-31" }), status: 422, code: "transfer.before_start_date"},
		{name: "before the destination start", body: valid(func(b object) { b[keyTo] = dollars.ID; b[keyAmountRecv] = "2"; b[keyDate] = "2026-11-05" }), status: 422, code: "transfer.before_start_date"},
		{name: "bad date", body: valid(func(b object) { b[keyDate] = "20/11/2026" }), status: 400, code: codeDateInvalid},
		{name: "bad from id", body: valid(func(b object) { b[keyFrom] = "nope" }), status: 400, code: "id.invalid"},
		{name: "unknown destination", body: valid(func(b object) { b[keyTo] = "11111111-1111-4111-8111-111111111111" }), status: 404, code: "workspace.not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c.with(t).refused(http.MethodPost, transfersPath, tt.body, tt.status, tt.code)
		})
	}
}

func TestTransfers_AnotherUsersIdsAreNotFound(t *testing.T) {
	t.Parallel()

	owner, stranger := newClient(t), newClient(t)
	from, to := owner.newWorkspace("One"), owner.newWorkspace("Two")
	mine := stranger.newWorkspace("Mine")

	var created object
	owner.call(http.MethodPost, transfersPath, object{keyFrom: from.ID, keyTo: to.ID, keyAmountSent: "10", keyDate: nov20}, http.StatusCreated, &created)
	path := transfersPath + "/" + str(t, created["id"])

	stranger.refused(http.MethodGet, path, nil, 404, "transfer.not_found")
	stranger.refused(http.MethodDelete, path, nil, 404, "transfer.not_found")
	stranger.refused(http.MethodGet, transfersPath+"/not-a-uuid", nil, 400, "id.invalid")
	stranger.refused(http.MethodPost, transfersPath, object{keyFrom: mine.ID, keyTo: to.ID, keyAmountSent: "10", keyDate: nov20}, 404, "workspace.not_found")
	stranger.refused(http.MethodPost, transfersPath, object{keyFrom: from.ID, keyTo: mine.ID, keyAmountSent: "10", keyDate: nov20}, 404, "workspace.not_found")

	owner.call(http.MethodGet, path, nil, http.StatusOK, nil)
}
