//go:build integration

package httpapi_test

import (
	"net/http"
	"testing"
)

func checkPath(workspaceID, day string) string {
	return "/api/v1/workspaces/" + workspaceID + "/days/" + day + "/check"
}

func TestCheckedDays_SetAndUnsetAreIdempotent(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	path := checkPath(w.ID, "2026-11-20")

	for range 2 {
		c.call(http.MethodPut, path, nil, http.StatusNoContent, nil)
	}
	days, err := c.repos.CheckedDays.List(t.Context(), c.userID, mustID(t, w.ID), mustDate(t, nov01), mustDate(t, "2026-12-31"))
	if err != nil || len(days) != 1 || days[0].String() != "2026-11-20" {
		t.Fatalf("checked days = %v, %v; want exactly 2026-11-20", days, err)
	}

	for range 2 {
		c.call(http.MethodDelete, path, nil, http.StatusNoContent, nil)
	}
	days, err = c.repos.CheckedDays.List(t.Context(), c.userID, mustID(t, w.ID), mustDate(t, nov01), mustDate(t, "2026-12-31"))
	if err != nil || len(days) != 0 {
		t.Errorf("checked days = %v, %v; want none", days, err)
	}
	c.call(http.MethodPut, checkPath(w.ID, nov01), nil, http.StatusNoContent, nil)
}

func TestCheckedDays_Refusals(t *testing.T) {
	t.Parallel()

	owner, stranger := newClient(t), newClient(t)
	w := owner.newWorkspace(mainName)

	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		owner.refused(method, checkPath(w.ID, "2026-10-31"), nil, 422, "day.before_start_date")
		owner.refused(method, checkPath(w.ID, "31-10-2026"), nil, 400, codeDateInvalid)
		owner.refused(method, checkPath(w.ID, "2026-02-30"), nil, 400, codeDateInvalid)
		owner.refused(method, checkPath("not-a-uuid", nov01), nil, 400, "id.invalid")
		stranger.refused(method, checkPath(w.ID, nov01), nil, 404, "workspace.not_found")
	}
}
