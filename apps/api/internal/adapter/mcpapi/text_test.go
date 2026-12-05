package mcpapi

import (
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
)

const (
	zero = "0.00"
	brl  = "BRL"
)

func zeroDay(date string) dto.DayBody {
	return dto.DayBody{
		Date: date, Income: zero, Expense: zero, Daily: zero, Saving: zero, Card: zero,
		TransfersIn: zero, TransfersOut: zero, Forecast: zero,
	}
}

func TestDaysText(t *testing.T) {
	t.Parallel()
	first := zeroDay("2026-11-01")
	first.Daily, first.EndBalance, first.Status, first.Checked = "23.40", "226.60", "ok", true
	second := zeroDay("2026-11-02")
	second.EndBalance, second.Status = "-0.50", "negative"
	third := zeroDay("2026-11-03")
	third.Income, third.Expense, third.TransfersIn, third.TransfersOut, third.Forecast = "600.00", "157.55", "10.00", "5.00", "41.67"
	third.EndBalance, third.Status = "1093.43", "comfortable"

	got := daysText(dto.DaysOutputBody{Currency: brl, Days: []dto.DayBody{first, second, third}})
	want := `Balance table in BRL, 2026-11-01 to 2026-11-03. Each line: the date, the end balance, its status, the amounts that are not zero, and "checked" on a checked day.
2026-11-01 end=226.60 ok daily=23.40 checked
2026-11-02 end=-0.50 negative
2026-11-03 end=1093.43 comfortable income=600.00 expense=157.55 transfers_in=10.00 transfers_out=5.00 forecast=41.67`
	if got != want {
		t.Errorf("daysText() =\n%s\nwant\n%s", got, want)
	}
}

func TestDaysTextOfACurrencyWithoutDecimals(t *testing.T) {
	t.Parallel()
	day := dto.DayBody{
		Date: "2026-11-01", Income: "0", Expense: "1200", Daily: "0", Saving: "0", Card: "0",
		TransfersIn: "0", TransfersOut: "0", Forecast: "0", EndBalance: "0", Status: "low",
	}
	got := daysText(dto.DaysOutputBody{Currency: "JPY", Days: []dto.DayBody{day}})
	want := `Balance table in JPY, 2026-11-01 to 2026-11-01. Each line: the date, the end balance, its status, the amounts that are not zero, and "checked" on a checked day.
2026-11-01 end=0 low expense=1200`
	if got != want {
		t.Errorf("daysText() =\n%s\nwant\n%s", got, want)
	}
}

func TestLinesText(t *testing.T) {
	t.Parallel()
	next := 2
	page := dto.ListMovementsOutputBody{Currency: brl, NextOffset: &next, Movements: []dto.LineBody{
		{
			MovementID: "01a24774-0000-7000-8000-000000000001", Date: "2026-11-03", Type: "expense", Amount: "45.90",
			Description: `Market "Bom Preço"`, TagIDs: []string{"01a24774-0000-7000-8000-0000000000a1", "01a24774-0000-7000-8000-0000000000a2"},
		},
		{
			MovementID: "01a24774-0000-7000-8000-000000000002", Occurrence: "2026-11-10", Date: "2026-11-12", Type: "card",
			Amount: "333.33", Description: "Phone", TagIDs: []string{}, Part: 1, Parts: 3,
		},
	}}

	want := `Movement lines in BRL. Each line: the date, the type, the amount, the description, then the movement id, the occurrence of a series and the tag ids.
2026-11-03 expense 45.90 "Market \"Bom Preço\"" movement=01a24774-0000-7000-8000-000000000001 tags=01a24774-0000-7000-8000-0000000000a1,01a24774-0000-7000-8000-0000000000a2
2026-11-12 card 333.33 "Phone" part=1/3 movement=01a24774-0000-7000-8000-000000000002 occurrence=2026-11-10
More lines: call again with offset=2.`
	if got := linesText(page); got != want {
		t.Errorf("linesText() =\n%s\nwant\n%s", got, want)
	}

	empty := dto.ListMovementsOutputBody{Currency: brl, Movements: []dto.LineBody{}}
	if got, want := linesText(empty), "Movement lines in BRL: none in this range."; got != want {
		t.Errorf("linesText(empty) = %q, want %q", got, want)
	}
}

func TestYearText(t *testing.T) {
	t.Parallel()
	rate, band, average := "27.14", "within", "41.10"
	past := dto.MonthSummaryBody{
		Month: "2026-01", Performance: zero, PerformanceLabel: "money_left", CostOfLiving: zero, CostLabel: "within_income",
	}
	november := dto.MonthSummaryBody{
		Month: "2026-11", Performance: "-120.00", PerformanceLabel: "short", SavingsRate: &rate, SavingsBand: &band,
		CostOfLiving: "5100.00", CostLabel: "above_income", AverageDaily: &average,
	}
	year := dto.YearSummaryOutputBody{
		Currency: brl, Year: 2026, Months: []dto.MonthSummaryBody{past, november},
		Totals: dto.CalculationsBody{
			Performance: "-120.00", PerformanceLabel: "short", SavingsRate: &rate, SavingsBand: &band,
			CostOfLiving: "5100.00", CostLabel: "above_income", AverageDaily: &average,
		},
	}

	want := `Year 2026 in BRL. Each month: the performance and its label, the savings rate and its band, the cost of living and its label, the average daily spending; future months are projections.
2026-01 performance=0.00 money_left cost_of_living=0.00 within_income
2026-11 performance=-120.00 short savings_rate=27.14% within cost_of_living=5100.00 above_income average_daily=41.10
Year performance=-120.00 short savings_rate=27.14% within cost_of_living=5100.00 above_income average_daily=41.10`
	if got := yearText(year); got != want {
		t.Errorf("yearText() =\n%s\nwant\n%s", got, want)
	}
}

func TestTagTotalsText(t *testing.T) {
	t.Parallel()
	nothing := dto.TagTotalsBody{Income: zero, Expense: zero, Daily: zero, Saving: zero, Card: zero}
	home := nothing
	home.Expense, home.Daily = "45.90", "12.00"
	untagged := nothing
	untagged.Income = "1000.00"
	totals := dto.TagsSummaryOutputBody{Currency: brl, Month: "2026-11", Untagged: untagged, Tags: []dto.TagSummaryRow{
		{TagID: "01a24774-0000-7000-8000-0000000000a1", Name: "Home", Color: "blue", TagTotalsBody: home},
	}}

	want := `Totals per tag in BRL, 2026-11. Each line: the tag, its id and its totals that are not zero; a movement with several tags counts under each.
"Home" tag=01a24774-0000-7000-8000-0000000000a1 expense=45.90 daily=12.00
untagged income=1000.00`
	if got := tagTotalsText(totals); got != want {
		t.Errorf("tagTotalsText() =\n%s\nwant\n%s", got, want)
	}

	none := dto.TagsSummaryOutputBody{Currency: brl, Month: "2026-12", Untagged: nothing, Tags: []dto.TagSummaryRow{}}
	want = `Totals per tag in BRL, 2026-12. Each line: the tag, its id and its totals that are not zero; a movement with several tags counts under each.
untagged: nothing`
	if got := tagTotalsText(none); got != want {
		t.Errorf("tagTotalsText(none) =\n%s\nwant\n%s", got, want)
	}
}
