//go:build integration

package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

const (
	keyAmount    = "amount"
	keyFrequency = "frequency"
	expense      = "expense"
	keyType      = "type"
	installments = "installments"
	nov03        = "2026-11-03"
)

// newTag stores a tag for the client's user and returns its id.
func (c *client) newTag(name string) string {
	c.t.Helper()
	tag, err := c.repos.Tags.Create(c.t.Context(), c.userID, port.NewTag{Name: name, Color: domain.TagBlue})
	if err != nil {
		c.t.Fatalf("create tag: %v", err)
	}
	return tag.ID.String()
}

// lines lists the workspace's movements from..to as one text line each: date, occurrence, type, amount,
// part and description.
func (c *client) lines(workspaceID, from, to string) string {
	c.t.Helper()
	var page struct {
		Movements []struct {
			Occurrence  string   `json:"occurrence"`
			Date        string   `json:"date"`
			Type        string   `json:"type"`
			Amount      string   `json:"amount"`
			Description string   `json:"description"`
			TagIDs      []string `json:"tag_ids"`
			Part        int      `json:"part"`
			Parts       int      `json:"parts"`
		} `json:"movements"`
	}
	c.call(http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/movements?from="+from+"&to="+to, nil, http.StatusOK, &page)
	out := make([]string, 0, len(page.Movements))
	for _, m := range page.Movements {
		line := fmt.Sprintf("%s %s %s %q", m.Date, m.Type, m.Amount, m.Description)
		if m.Occurrence != "" && m.Occurrence != m.Date {
			line += " (from " + m.Occurrence + ")"
		}
		if m.Parts != 0 {
			line += fmt.Sprintf(" %d/%d", m.Part, m.Parts)
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// lineOn returns the movement id and occurrence of the workspace's one movement line on a date, as a
// client addresses it for an edit or a delete.
func (c *client) lineOn(workspaceID, day string) (movementID, occurrence string) {
	c.t.Helper()
	var page struct {
		Movements []struct {
			MovementID string `json:"movement_id"`
			Occurrence string `json:"occurrence"`
		} `json:"movements"`
	}
	c.call(http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/movements?from="+day+"&to="+day, nil, http.StatusOK, &page)
	if len(page.Movements) != 1 {
		c.t.Fatalf("%d movement lines on %s, want 1", len(page.Movements), day)
	}
	return page.Movements[0].MovementID, page.Movements[0].Occurrence
}

func (c *client) expectLines(workspaceID, from, to, want string) {
	c.t.Helper()
	if got := c.lines(workspaceID, from, to); got != want {
		c.t.Errorf("movements %s..%s =\n%s\nwant\n%s", from, to, got, want)
	}
}

func TestMovements_CreateAndGet(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	tag := c.newTag("Health")

	var created object
	c.call(http.MethodPost, "/api/v1/workspaces/"+w.ID+"/movements", object{
		keyType: expense, keyAmount: "45.9", keyDate: nov03, keyDesc: "Pharmacy", "tag_ids": []string{tag},
	}, http.StatusCreated, &created)
	want := object{
		"id": created["id"], "workspace_id": w.ID, keyType: expense, keyAmount: "45.90", keyCurrency: brl,
		keyDate: nov03, keyDesc: "Pharmacy", "tag_ids": []any{tag},
	}
	if !equalJSON(created, want) {
		t.Errorf("created = %v, want exactly %v", created, want)
	}
	var got object
	c.call(http.MethodGet, "/api/v1/movements/"+str(t, created["id"]), nil, http.StatusOK, &got)
	if !equalJSON(got, want) {
		t.Errorf("get = %v, want %v", got, want)
	}

	var phone object
	c.call(http.MethodPost, "/api/v1/workspaces/"+w.ID+"/movements", object{
		keyType: "card", keyAmount: "1000.00", keyDate: "2026-10-10", keyDesc: "Phone",
		"repetition": object{keyFrequency: installments, installments: 3},
	}, http.StatusCreated, &phone)
	wantRepetition := object{keyFrequency: installments, installments: float64(3), "first_part": float64(1), "last_amount": "333.34"}
	if phone[keyAmount] != "333.33" || !equalJSON(phone["repetition"], wantRepetition) {
		t.Errorf("installments = %v, want parts of 333.33 and a last of 333.34", phone)
	}

	c.call(http.MethodPost, "/api/v1/workspaces/"+w.ID+"/movements", object{
		keyType: expense, keyAmount: "1500", keyDate: "2026-09-05", keyDesc: "Rent",
		"repetition": object{keyFrequency: "monthly", "end_date": "2027-01-31"},
	}, http.StatusCreated, nil)

	// The series that began before D0 count from D0 on; the phone's first part (Oct 10) does not.
	c.expectLines(w.ID, "2026-01-01", "2027-02-28", `2026-11-03 expense 45.90 "Pharmacy"
2026-11-05 expense 1500.00 "Rent"
2026-11-10 card 333.33 "Phone" 2/3
2026-12-05 expense 1500.00 "Rent"
2026-12-10 card 333.34 "Phone" 3/3
2027-01-05 expense 1500.00 "Rent"`)
}

func TestMovements_RefuseBadInput(t *testing.T) {
	t.Parallel()

	c, stranger := newClient(t), newClient(t)
	w := c.newWorkspace(mainName)
	foreignTag := stranger.newTag("Theirs")
	path := "/api/v1/workspaces/" + w.ID + "/movements"
	valid := func(change func(object)) object {
		body := object{keyType: expense, keyAmount: "10.00", keyDate: nov03}
		change(body)
		return body
	}

	tests := []struct {
		name   string
		body   object
		status int
		code   string
	}{
		{name: "one-off before D0", body: valid(func(b object) { b[keyDate] = "2026-10-31" }), status: 422, code: "movement.before_start_date"},
		{name: "zero amount", body: valid(func(b object) { b[keyAmount] = "0" }), status: 422, code: "movement.amount_not_positive"},
		{name: "unknown type", body: valid(func(b object) { b[keyType] = "gift" }), status: 422, code: "movement.type_unknown"},
		{name: "long description", body: valid(func(b object) { b[keyDesc] = strings.Repeat("a", 101) }), status: 422, code: "description.too_long"},
		{name: "unknown frequency", body: valid(func(b object) { b["repetition"] = object{keyFrequency: "yearly"} }), status: 422, code: "series.frequency_unknown"},
		{name: "one installment", body: valid(func(b object) { b["repetition"] = object{keyFrequency: installments, installments: 1} }), status: 422, code: "series.installments_out_of_range"},
		{name: "end before start", body: valid(func(b object) { b["repetition"] = object{keyFrequency: "weekly", "end_date": "2026-11-01"} }), status: 422, code: "series.end_before_start"},
		{name: "another user's tag", body: valid(func(b object) { b["tag_ids"] = []string{foreignTag} }), status: 404, code: "tag.not_found"},
		{name: "malformed tag id", body: valid(func(b object) { b["tag_ids"] = []string{"x"} }), status: 400, code: "id.invalid"},
		{name: "bad date", body: valid(func(b object) { b[keyDate] = "3/11/2026" }), status: 400, code: codeDateInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c.with(t).refused(http.MethodPost, path, tt.body, tt.status, tt.code)
		})
	}

	stranger.refused(http.MethodPost, path, valid(func(object) {}), 404, "workspace.not_found")
}

func TestMovements_ListFiltersAndPages(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	home := c.newTag("Home")
	base := "/api/v1/workspaces/" + w.ID + "/movements"
	for i, typ := range []string{expense, "daily", "daily", "income"} {
		body := object{keyType: typ, keyAmount: "1", keyDate: fmt.Sprintf("2026-11-0%d", i+2)}
		if i == 2 {
			body["tag_ids"] = []string{home}
		}
		c.call(http.MethodPost, base, body, http.StatusCreated, nil)
	}

	type listPage struct {
		Movements []struct {
			Date string `json:"date"`
		} `json:"movements"`
		NextOffset *int `json:"next_offset"`
	}
	var page listPage
	c.call(http.MethodGet, base+"?from=2026-11-01&to=2026-11-30&type=daily", nil, http.StatusOK, &page)
	if len(page.Movements) != 2 || page.NextOffset != nil {
		t.Errorf("daily = %+v, want two and no next page", page)
	}
	page = listPage{} // a fresh page: decoding keeps the fields a response leaves out
	c.call(http.MethodGet, base+"?from=2026-11-01&to=2026-11-30&tag_id="+home, nil, http.StatusOK, &page)
	if len(page.Movements) != 1 || page.Movements[0].Date != "2026-11-04" {
		t.Errorf("tagged = %+v, want the Nov 4 daily", page)
	}
	page = listPage{} // a fresh page: decoding keeps the fields a response leaves out
	c.call(http.MethodGet, base+"?from=2026-11-01&to=2026-11-30&limit=3", nil, http.StatusOK, &page)
	if len(page.Movements) != 3 || page.NextOffset == nil || *page.NextOffset != 3 {
		t.Errorf("first page = %+v, want three and next_offset 3", page)
	}
	page = listPage{} // a fresh page: decoding keeps the fields a response leaves out
	c.call(http.MethodGet, base+"?from=2026-11-01&to=2026-11-30&limit=3&offset=3", nil, http.StatusOK, &page)
	if len(page.Movements) != 1 || page.Movements[0].Date != "2026-11-05" || page.NextOffset != nil {
		t.Errorf("last page = %+v, want the Nov 5 income alone", page)
	}

	c.refused(http.MethodGet, base+"?from=2026-11-30&to=2026-11-01", nil, 422, "range.end_before_start")
	c.refused(http.MethodGet, base+"?from=2026-11-01&to=2026-11-30&type=gift", nil, 422, "movement.type_unknown")
	c.refused(http.MethodGet, base+"?from=2026-11-01&to=2026-11-30&limit=201", nil, 422, "page.limit_out_of_range")
	c.refused(http.MethodGet, base+"?from=2026-11-01", nil, 400, "request.invalid")
}

func TestMovements_ScopedEditsAndDeletes(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	var rent struct {
		ID string `json:"id"`
	}
	c.call(http.MethodPost, "/api/v1/workspaces/"+w.ID+"/movements", object{
		keyType: expense, keyAmount: "1500", keyDate: "2026-09-05", keyDesc: "Rent",
		"repetition": object{keyFrequency: "monthly"},
	}, http.StatusCreated, &rent)
	at := func(occurrence, scope string) string {
		return "/api/v1/movements/" + rent.ID + "?occurrence=" + occurrence + "&scope=" + scope
	}

	c.call(http.MethodPatch, at("2026-11-05", "this"), object{keyAmount: "1300", keyDate: "2026-11-07"}, http.StatusNoContent, nil)
	c.expectLines(w.ID, nov01, "2027-01-31", `2026-11-07 expense 1300.00 "Rent" (from 2026-11-05)
2026-12-05 expense 1500.00 "Rent"
2027-01-05 expense 1500.00 "Rent"`)

	c.call(http.MethodPatch, at("2026-12-05", "following"), object{keyAmount: "1700"}, http.StatusNoContent, nil)
	c.expectLines(w.ID, nov01, "2027-01-31", `2026-11-07 expense 1300.00 "Rent" (from 2026-11-05)
2026-12-05 expense 1700.00 "Rent"
2027-01-05 expense 1700.00 "Rent"`)

	// From the first half's id, all reaches the new half too; the November edit keeps its own text.
	c.call(http.MethodPatch, at("2026-10-05", "all"), object{keyDesc: "Rent and fees", keyDate: "2026-10-10"}, http.StatusNoContent, nil)
	c.expectLines(w.ID, nov01, "2027-01-31", `2026-11-07 expense 1300.00 "Rent" (from 2026-11-10)
2026-12-10 expense 1700.00 "Rent and fees"
2027-01-10 expense 1700.00 "Rent and fees"`)

	c.refused(http.MethodPatch, "/api/v1/movements/"+rent.ID, object{keyAmount: "1"}, 422, "series.scope_unknown")
	c.refused(http.MethodPatch, at("2026-11-11", "this"), object{keyAmount: "1"}, 422, "series.not_an_occurrence")
	c.refused(http.MethodPatch, at("2026-11-10", "this"), object{keyType: "card"}, 422, "series.type_change_needs_scope")

	// December belongs to the half the following edit created: the list gives its id.
	december, occurrence := c.lineOn(w.ID, "2026-12-10")
	if december == rent.ID || occurrence != "2026-12-10" {
		t.Fatalf("December line = %s %s, want the new half's occurrence on 2026-12-10", december, occurrence)
	}
	c.call(http.MethodDelete, "/api/v1/movements/"+december+"?occurrence=2026-12-10&scope=this", nil, http.StatusNoContent, nil)
	c.call(http.MethodDelete, at("2026-11-10", "following"), nil, http.StatusNoContent, nil)
	c.expectLines(w.ID, nov01, "2027-01-31", "")
	c.expectLines(w.ID, "2026-01-01", "2027-01-31", "")

	c.call(http.MethodDelete, at("2026-09-10", "all"), nil, http.StatusNoContent, nil)
	c.refused(http.MethodGet, "/api/v1/movements/"+rent.ID, nil, 404, "movement.not_found")
}

func TestMovements_OneOffEditsAndDeletes(t *testing.T) {
	t.Parallel()

	c, stranger := newClient(t), newClient(t)
	w := c.newWorkspace(mainName)
	var m struct {
		ID string `json:"id"`
	}
	c.call(http.MethodPost, "/api/v1/workspaces/"+w.ID+"/movements", object{keyType: expense, keyAmount: "10", keyDate: nov03}, http.StatusCreated, &m)
	path := "/api/v1/movements/" + m.ID

	stranger.refused(http.MethodGet, path, nil, 404, "movement.not_found")
	stranger.refused(http.MethodPatch, path, object{keyAmount: "1"}, 404, "movement.not_found")
	stranger.refused(http.MethodDelete, path, nil, 404, "movement.not_found")
	stranger.refused(http.MethodGet, "/api/v1/workspaces/"+w.ID+"/movements?from=2026-11-01&to=2026-11-30", nil, 404, "workspace.not_found")

	c.call(http.MethodPatch, path, object{keyType: "daily", keyAmount: "12.50", keyDate: "2026-11-04", keyDesc: "Lunch"}, http.StatusNoContent, nil)
	c.expectLines(w.ID, nov01, "2026-11-30", `2026-11-04 daily 12.50 "Lunch"`)
	c.refused(http.MethodPatch, path, object{keyDate: "2026-10-31"}, 422, "movement.before_start_date")

	c.call(http.MethodDelete, path, nil, http.StatusNoContent, nil)
	c.refused(http.MethodGet, path, nil, 404, "movement.not_found")
}
