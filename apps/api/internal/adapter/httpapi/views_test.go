//go:build integration

package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

const (
	novMonth          = "2026-11"
	keyTags           = "tag_ids"
	income            = "income"
	daily             = "daily"
	saving            = "saving"
	card              = "card"
	zero              = "0.00"
	statusComfortable = "comfortable"
	statusOK          = "ok"
	statusLow         = "low"
	codeMonthBad      = "month.invalid"
	nov04             = "2026-11-04"
	nov05             = "2026-11-05"
	nov10             = "2026-11-10"
	ten               = "10.00"
	fiveHundred       = "500.50"
	thousand          = "1000.00"
)

// dayRow is a row of the balance table as the tests read it.
type dayRow struct {
	Date         string `json:"date"`
	Income       string `json:"income"`
	Expense      string `json:"expense"`
	Daily        string `json:"daily"`
	Saving       string `json:"saving"`
	Card         string `json:"card"`
	TransfersIn  string `json:"transfers_in"`
	TransfersOut string `json:"transfers_out"`
	Forecast     string `json:"forecast"`
	EndBalance   string `json:"end_balance"`
	IsWeekend    bool   `json:"is_weekend"`
	Status       string `json:"status"`
	Checked      bool   `json:"checked"`
}

type daysView struct {
	Currency string   `json:"currency"`
	Days     []dayRow `json:"days"`
}

func wsPath(w workspace) string { return "/api/v1/workspaces/" + w.ID }

// add logs a one-off movement through the API and returns its id.
func (c *client) add(w workspace, kind, amount, day, desc string, tags ...string) string {
	c.t.Helper()
	body := object{keyType: kind, keyAmount: amount, keyDate: day, keyDesc: desc}
	if len(tags) > 0 {
		body[keyTags] = tags
	}
	var created struct {
		ID string `json:"id"`
	}
	c.call(http.MethodPost, wsPath(w)+"/movements", body, http.StatusCreated, &created)
	return created.ID
}

func (c *client) setForecast(w workspace, monthly ...string) {
	c.t.Helper()
	categories := make([]object, 0, len(monthly))
	for i, m := range monthly {
		categories = append(categories, object{keyName: "Category " + string(rune('A'+i)), keyMonthlyAmount: m})
	}
	c.call(http.MethodPut, wsPath(w)+"/forecast", object{keyCategories: categories}, http.StatusOK, nil)
}

func (c *client) table(w workspace, query string) daysView {
	c.t.Helper()
	var v daysView
	c.call(http.MethodGet, wsPath(w)+"/days?"+query, nil, http.StatusOK, &v)
	return v
}

func rowOn(t *testing.T, v daysView, day string) dayRow {
	t.Helper()
	for _, r := range v.Days {
		if r.Date == day {
			return r
		}
	}
	t.Fatalf("no row on %s among %d days", day, len(v.Days))
	return dayRow{}
}

// acceptanceFixture builds the workspace of the product spec's §4.14 on a client whose today is
// 2026-11-27: a forecast of 1,250.00 a month and the movements of November 1 to 7.
func acceptanceFixture(c *client) workspace {
	c.t.Helper()
	w := c.newWorkspace(mainName)
	c.setForecast(w, "350.00", "300.00", "600.00")
	c.add(w, daily, "23.40", "2026-11-01", "")
	c.add(w, daily, "8.90", "2026-11-02", "")
	c.add(w, income, "600.00", nov03, "")
	for _, a := range []string{"18.50", "42.75", "96.30"} {
		c.add(w, expense, a, nov03, "")
	}
	c.add(w, daily, "35.20", nov04, "")
	c.add(w, daily, "52.10", nov05, "")
	c.add(w, income, "6400.00", "2026-11-06", "")
	c.add(w, saving, "1900.00", "2026-11-06", "")
	c.add(w, card, "2135.80", "2026-11-06", "")
	c.add(w, expense, "1450.00", "2026-11-06", "")
	c.add(w, daily, "64.60", "2026-11-07", "")
	return w
}

func TestViews_AcceptanceFixture(t *testing.T) {
	t.Parallel()

	// Today is 2026-11-27 in São Paulo (§4.14).
	c := newClientAt(t, time.Date(2026, time.November, 27, 15, 0, 0, 0, time.UTC))
	w := acceptanceFixture(c)

	want := map[string]string{
		"2026-11-01": "226.60", "2026-11-02": "217.70", nov03: "660.15", nov04: "624.95",
		nov05: "572.85", "2026-11-06": "1487.05", "2026-11-28": "1380.78", "2026-11-29": "1339.11",
		"2026-11-30": "1297.44",
	}
	for d := 7; d <= 27; d++ {
		want["2026-11-"+fmt.Sprintf("%02d", d)] = "1422.45"
	}
	november := c.table(w, "month="+novMonth)
	if november.Currency != brl || len(november.Days) != 30 {
		t.Fatalf("november = %s with %d days, want BRL and 30", november.Currency, len(november.Days))
	}
	for day, end := range want {
		if got := rowOn(t, november, day).EndBalance; got != end {
			t.Errorf("end balance on %s = %s, want %s", day, got, end)
		}
	}
	december := c.table(w, "month=2026-12")
	for day, end := range map[string]string{"2026-12-01": "1255.77", "2026-12-02": "1214.10"} {
		if got := rowOn(t, december, day).EndBalance; got != end {
			t.Errorf("end balance on %s = %s, want %s", day, got, end)
		}
	}

	var summary object
	c.call(http.MethodGet, wsPath(w)+"/months/"+novMonth, nil, http.StatusOK, &summary)
	wantSummary := object{
		keyCurrency: brl, keyMonth: novMonth, "daily_forecast": "41.67",
		income: "7000.00", expense: "1607.55", daily: "184.20", saving: "1900.00", card: "2135.80",
		"transfers_in": zero, "transfers_out": zero,
		"forecast_days": float64(3), "forecast_remaining": "125.01", "elapsed_days": float64(27),
		"performance": "1047.44", "performance_label": "money_left",
		"savings_rate": "27.14", "savings_band": "within",
		"cost_of_living": "4052.56", "cost_label": "within_income", "average_daily": "6.82",
	}
	if !equalJSON(summary, wantSummary) {
		t.Errorf("november summary = %v\nwant %v", summary, wantSummary)
	}
}

func TestViews_MonthTable(t *testing.T) {
	t.Parallel()

	c := newClient(t) // today is 2026-11-15
	w := c.newWorkspace(mainName)
	c.add(w, income, "2000.00", nov03, "Pay")
	c.add(w, expense, "2500.00", nov05, "Rent")
	c.add(w, expense, thousand, "2026-11-08", "Repair")
	c.add(w, income, "2500.00", nov10, "Bonus")
	c.add(w, daily, ten, nov10, "Lunch")
	c.call(http.MethodPut, wsPath(w)+"/days/"+nov03+"/check", nil, http.StatusNoContent, nil)

	v := c.table(w, "month="+novMonth)
	wantStatus := map[string]string{
		nov01: statusLow, nov03: statusComfortable, nov05: "negative", "2026-11-08": "critical", nov10: statusOK,
	}
	for day, status := range wantStatus {
		if got := rowOn(t, v, day).Status; got != status {
			t.Errorf("status on %s = %q, want %q", day, got, status)
		}
	}
	third := rowOn(t, v, nov03)
	wantThird := dayRow{
		Date: nov03, Income: "2000.00", Expense: zero, Daily: zero, Saving: zero, Card: zero,
		TransfersIn: zero, TransfersOut: zero, Forecast: zero, EndBalance: "2250.00", IsWeekend: false,
		Status: statusComfortable, Checked: true,
	}
	if third != wantThird {
		t.Errorf("row of %s = %+v, want %+v", nov03, third, wantThird)
	}
	if !rowOn(t, v, "2026-11-07").IsWeekend || rowOn(t, v, nov04).Checked {
		t.Error("2026-11-07 (Saturday) must be a weekend and 2026-11-04 must not be checked")
	}

	// The type filter keeps one type's total in each row; the balance stays whole.
	filtered := c.table(w, "month="+novMonth+"&type=expense")
	tenth := rowOn(t, filtered, nov10)
	if tenth.Expense != zero || tenth.Income != zero || tenth.Daily != zero || tenth.EndBalance != "1240.00" {
		t.Errorf("filtered row of 2026-11-10 = %+v, want zero totals and the full balance 1240.00", tenth)
	}
	if got := rowOn(t, filtered, nov05); got.Expense != "2500.00" || got.EndBalance != "-250.00" {
		t.Errorf("filtered row of 2026-11-05 = %+v, want expense 2500.00 and balance -250.00", got)
	}

	// A month before D0 has no rows.
	if before := c.table(w, "month=2026-10"); len(before.Days) != 0 {
		t.Errorf("october has %d rows, want none before D0", len(before.Days))
	}
}

func TestViews_MonthTableStartsAtD0(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newUSDWorkspace("Dollars") // D0 2026-11-10
	v := c.table(w, "month="+novMonth)
	if len(v.Days) != 21 || v.Days[0].Date != nov10 || v.Days[0].EndBalance != ten {
		t.Errorf("table = %d rows from %s ending %s, want 21 rows from 2026-11-10 ending 10.00",
			len(v.Days), v.Days[0].Date, v.Days[0].EndBalance)
	}
	if v.Currency != "USD" {
		t.Errorf("currency = %s, want USD", v.Currency)
	}
}

type dayTransfer struct {
	TransferID       string `json:"transfer_id"`
	Direction        string `json:"direction"`
	Amount           string `json:"amount"`
	OtherWorkspaceID string `json:"other_workspace_id"`
	Description      string `json:"description"`
}

type dayDetail struct {
	Currency  string        `json:"currency"`
	Day       dayRow        `json:"day"`
	Movements []object      `json:"movements"`
	Transfers []dayTransfer `json:"transfers"`
}

func (c *client) detail(w workspace, day string) dayDetail {
	c.t.Helper()
	var d dayDetail
	c.call(http.MethodGet, wsPath(w)+"/days/"+day, nil, http.StatusOK, &d)
	return d
}

// transferOf finds the transfer going the given way, failing the test when there is none.
func transferOf(t *testing.T, d dayDetail, direction string) dayTransfer {
	t.Helper()
	for _, tr := range d.Transfers {
		if tr.Direction == direction {
			return tr
		}
	}
	t.Fatalf("no %s transfer among %+v", direction, d.Transfers)
	return dayTransfer{}
}

func TestViews_DayDetail(t *testing.T) {
	t.Parallel()

	c := newClient(t) // today is 2026-11-15
	w := c.newWorkspace("Reais")
	usd := c.newUSDWorkspace("Dollars")
	c.setForecast(w, "300.00") // 10.00 a day
	c.add(w, expense, "45.90", nov20, "Pharmacy")
	c.add(w, daily, "12.00", nov20, "Lunch")
	c.call(http.MethodPost, transfersPath, object{
		keyFrom: w.ID, keyTo: usd.ID, keyAmountSent: fiveHundred, keyAmountRecv: "90", keyDate: nov20, keyDesc: "Move",
	}, http.StatusCreated, nil)
	c.call(http.MethodPost, transfersPath, object{
		keyFrom: usd.ID, keyTo: w.ID, keyAmountSent: "10", keyAmountRecv: "52.30", keyDate: nov20, keyDesc: "Back",
	}, http.StatusCreated, nil)

	got := c.detail(w, nov20)
	wantRow := dayRow{
		Date: nov20, Income: zero, Expense: "45.90", Daily: "12.00", Saving: zero, Card: zero,
		TransfersIn: "52.30", TransfersOut: fiveHundred, Forecast: ten, EndBalance: got.Day.EndBalance,
		IsWeekend: got.Day.IsWeekend, Status: got.Day.Status,
	}
	if got.Currency != brl || got.Day != wantRow || len(got.Movements) != 2 {
		t.Errorf("detail = %+v, want BRL, the row %+v and the 2 movement lines", got, wantRow)
	}
	out, in := transferOf(t, got, "out"), transferOf(t, got, "in")
	if out.Amount != fiveHundred || out.OtherWorkspaceID != usd.ID || out.Description != "Move" || out.TransferID == "" {
		t.Errorf("out transfer = %+v, want 500.50 BRL to the dollars workspace", out)
	}
	if in.Amount != "52.30" || in.OtherWorkspaceID != usd.ID || in.Description != "Back" {
		t.Errorf("in transfer = %+v, want 52.30 BRL from the dollars workspace", in)
	}

	// The dollars workspace sees the same transfers in its own currency.
	other := c.detail(usd, nov20)
	if got := transferOf(t, other, "in").Amount; got != "90.00" {
		t.Errorf("dollar workspace received %s, want 90.00", got)
	}
	if got := transferOf(t, other, "out").Amount; got != ten {
		t.Errorf("dollar workspace sent %s, want 10.00", got)
	}
}

func TestViews_DayDetailFilterAndForecast(t *testing.T) {
	t.Parallel()

	c := newClient(t) // today is 2026-11-15
	w := c.newWorkspace(mainName)
	c.setForecast(w, "300.00")
	c.add(w, expense, "45.90", nov20, "Pharmacy")
	c.add(w, daily, "12.00", nov20, "Lunch")

	// The type filter narrows the movements and the row's totals.
	var filtered dayDetail
	c.call(http.MethodGet, wsPath(w)+"/days/"+nov20+"?type=daily", nil, http.StatusOK, &filtered)
	if len(filtered.Movements) != 1 || filtered.Day.Expense != zero || filtered.Day.Daily != "12.00" {
		t.Errorf("filtered detail = %+v, want only the daily line", filtered)
	}

	// The forecast belongs to future days only: today and the past carry none.
	past, today := c.detail(w, "2026-11-14"), c.detail(w, "2026-11-15")
	if past.Day.Forecast != zero || today.Day.Forecast != zero || len(past.Movements) != 0 || len(past.Transfers) != 0 {
		t.Errorf("past %+v and today %+v, want no forecast, movements or transfers", past.Day, today.Day)
	}
	if future := c.detail(w, "2026-11-16"); future.Day.Forecast != ten {
		t.Errorf("forecast on 2026-11-16 = %s, want 10.00", future.Day.Forecast)
	}
}

func TestViews_Horizon(t *testing.T) {
	t.Parallel()

	c := newClient(t) // today is 2026-11-15
	w := c.newWorkspace(mainName)
	path := wsPath(w) + "/horizon"

	var def daysView
	c.call(http.MethodGet, path, nil, http.StatusOK, &def)
	if len(def.Days) != 92 || def.Days[0].Date != nov01 || def.Days[91].Date != "2027-01-31" || def.Currency != brl {
		t.Errorf("default horizon = %d days %s..%s, want 92 days 2026-11-01..2027-01-31",
			len(def.Days), def.Days[0].Date, def.Days[len(def.Days)-1].Date)
	}
	var one daysView
	c.call(http.MethodGet, path+"?months=1", nil, http.StatusOK, &one)
	if len(one.Days) != 30 {
		t.Errorf("one month = %d days, want 30", len(one.Days))
	}
	var from daysView
	c.call(http.MethodGet, path+"?from=2026-12&months=2", nil, http.StatusOK, &from)
	if len(from.Days) != 62 || from.Days[0].Date != "2026-12-01" {
		t.Errorf("from December for 2 months = %d days from %s, want 62 from 2026-12-01", len(from.Days), from.Days[0].Date)
	}
	for _, months := range []string{"0", "13", "-1"} {
		c.refused(http.MethodGet, path+"?months="+months, nil, http.StatusUnprocessableEntity, "horizon.months_out_of_range")
	}
	c.refused(http.MethodGet, path+"?from=2026-13", nil, http.StatusBadRequest, codeMonthBad)

	// Days before D0 never appear.
	usd := c.newUSDWorkspace("Dollars")
	var late daysView
	c.call(http.MethodGet, wsPath(usd)+"/horizon?months=1", nil, http.StatusOK, &late)
	if len(late.Days) != 21 || late.Days[0].Date != nov10 {
		t.Errorf("horizon of a D0 2026-11-10 workspace = %d days from %s, want 21 from 2026-11-10", len(late.Days), late.Days[0].Date)
	}
}

func TestViews_YearlySummary(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	c.add(w, income, thousand, nov03, "Pay")
	c.add(w, saving, "250.00", nov03, "Fund")

	var year struct {
		Currency string   `json:"currency"`
		Year     int      `json:"year"`
		Months   []object `json:"months"`
		Totals   object   `json:"totals"`
	}
	c.call(http.MethodGet, wsPath(w)+"/years/2026", nil, http.StatusOK, &year)
	if year.Currency != brl || year.Year != 2026 || len(year.Months) != 12 {
		t.Fatalf("year = %s %d with %d months, want BRL 2026 with 12", year.Currency, year.Year, len(year.Months))
	}
	if year.Months[0][keyMonth] != "2026-01" || year.Months[10][keyMonth] != novMonth || year.Months[10][income] != thousand {
		t.Errorf("months = %v ... %v, want 2026-01 first and November's income 1000.00", year.Months[0], year.Months[10])
	}
	if year.Totals[income] != thousand || year.Totals["savings_rate"] != "25.00" || year.Totals["savings_band"] != "within" {
		t.Errorf("totals = %v, want income 1000.00 and a savings rate of 25.00 within the band", year.Totals)
	}
	if _, ok := year.Totals[keyMonth]; ok {
		t.Errorf("totals = %v, want the calculations only, with no month", year.Totals)
	}
}

func TestViews_SummaryBeforeD0HasNulls(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	var october object
	c.call(http.MethodGet, wsPath(w)+"/months/2026-10", nil, http.StatusOK, &october)
	if october["savings_rate"] != nil || october["savings_band"] != nil || october["average_daily"] != nil {
		t.Errorf("october = %v, want a null rate, band and average before D0", october)
	}
	if v, ok := october["savings_rate"]; !ok || v != nil {
		t.Errorf("savings_rate must be present as null, got %v (present %v)", v, ok)
	}
}

func TestViews_TagTotals(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	home, health := c.newTag(homeName), c.newTag("Health")
	c.newTag("Unused")
	c.add(w, expense, "100.00", nov03, "Shared", home, health)
	c.add(w, expense, "40.00", nov04, "Home only", home)
	c.add(w, income, "500.00", nov05, "Pay")
	c.add(w, daily, "12.50", "2026-11-06", "Lunch", health)
	c.add(w, expense, "99.00", "2026-12-01", "Next month", home)

	var got struct {
		Currency string   `json:"currency"`
		Month    string   `json:"month"`
		Tags     []object `json:"tags"`
		Untagged object   `json:"untagged"`
	}
	c.call(http.MethodGet, wsPath(w)+"/tags-summary?month="+novMonth, nil, http.StatusOK, &got)
	if got.Currency != brl || got.Month != novMonth || len(got.Tags) != 2 {
		t.Fatalf("tags summary = %+v, want BRL, 2026-11 and the 2 tags used", got)
	}
	// Tags come sorted by name: Health, then Home.
	wantHealth := object{
		"tag_id": health, keyName: "Health", "color": "blue",
		income: zero, expense: "100.00", daily: "12.50", saving: zero, card: zero,
	}
	wantHome := object{
		"tag_id": home, keyName: homeName, "color": "blue",
		income: zero, expense: "140.00", daily: zero, saving: zero, card: zero,
	}
	if !equalJSON(got.Tags[0], wantHealth) || !equalJSON(got.Tags[1], wantHome) {
		t.Errorf("tags = %v, want %v then %v", got.Tags, wantHealth, wantHome)
	}
	wantUntagged := object{income: "500.00", expense: zero, daily: zero, saving: zero, card: zero}
	if !equalJSON(got.Untagged, wantUntagged) {
		t.Errorf("untagged = %v, want %v", got.Untagged, wantUntagged)
	}
}

func TestViews_Refusals(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	w := c.newWorkspace(mainName)
	stranger := newClient(t).with(t)
	path := wsPath(w)

	for _, route := range []string{
		"/days?month=" + novMonth, "/days/" + nov03, "/horizon", "/months/" + novMonth, "/years/2026", "/tags-summary?month=" + novMonth,
	} {
		stranger.refused(http.MethodGet, path+route, nil, http.StatusNotFound, "workspace.not_found")
		c.call(http.MethodGet, path+route, nil, http.StatusOK, nil)
	}

	c.refused(http.MethodGet, path+"/days?month=2026-13", nil, http.StatusBadRequest, codeMonthBad)
	c.refused(http.MethodGet, path+"/days?month=november", nil, http.StatusBadRequest, codeMonthBad)
	c.refused(http.MethodGet, path+"/months/2026-1", nil, http.StatusBadRequest, codeMonthBad)
	c.refused(http.MethodGet, path+"/tags-summary?month=x", nil, http.StatusBadRequest, codeMonthBad)
	c.refused(http.MethodGet, path+"/days/2026-02-30", nil, http.StatusBadRequest, codeDateInvalid)
	c.refused(http.MethodGet, path+"/years/abc", nil, http.StatusBadRequest, "year.invalid")
	c.refused(http.MethodGet, path+"/days?month="+novMonth+"&type=bogus", nil, http.StatusUnprocessableEntity, "movement.type_unknown")
	c.refused(http.MethodGet, path+"/days/2026-10-31", nil, http.StatusUnprocessableEntity, "day.before_start_date")
	c.refused(http.MethodGet, "/api/v1/workspaces/not-an-id/days?month="+novMonth, nil, http.StatusBadRequest, "id.invalid")
}
