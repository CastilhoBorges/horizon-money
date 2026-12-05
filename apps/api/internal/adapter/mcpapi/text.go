package mcpapi

import (
	"strconv"
	"strings"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
)

// The compact texts of the large results (MCP server design §7.2): what an agent reads, about five times
// smaller than the JSON for a balance table. A renderer takes only the DTO and prints its strings as they
// are: it never adds, rounds or converts. The structured content still carries the whole DTO.

// daysText is a balance table: a month or the horizon.
func daysText(v dto.DaysOutputBody) string {
	if len(v.Days) == 0 {
		return "Balance table in " + v.Currency + ": no days."
	}
	var b strings.Builder
	b.WriteString("Balance table in " + v.Currency + ", " + v.Days[0].Date + " to " + v.Days[len(v.Days)-1].Date +
		`. Each line: the date, the end balance, its status, the amounts that are not zero, and "checked" on a checked day.`)
	for _, d := range v.Days {
		b.WriteString("\n" + d.Date + " end=" + d.EndBalance + " " + d.Status)
		writeAmounts(&b, []field{
			{"income", d.Income},
			{"expense", d.Expense},
			{"daily", d.Daily},
			{"saving", d.Saving},
			{"card", d.Card},
			{"transfers_in", d.TransfersIn},
			{"transfers_out", d.TransfersOut},
			{"forecast", d.Forecast},
		})
		if d.Checked {
			b.WriteString(" checked")
		}
	}
	return b.String()
}

// linesText is a page of movement lines, with the ids an agent needs to edit or delete one.
func linesText(page dto.ListMovementsOutputBody) string {
	if len(page.Movements) == 0 {
		return "Movement lines in " + page.Currency + ": none in this range."
	}
	var b strings.Builder
	b.WriteString("Movement lines in " + page.Currency +
		". Each line: the date, the type, the amount, the description, then the movement id, the occurrence of a series and the tag ids.")
	for _, l := range page.Movements {
		b.WriteString("\n" + l.Date + " " + l.Type + " " + l.Amount + " " + strconv.Quote(l.Description))
		if l.Parts > 0 {
			b.WriteString(" part=" + strconv.Itoa(l.Part) + "/" + strconv.Itoa(l.Parts))
		}
		b.WriteString(" movement=" + l.MovementID)
		if l.Occurrence != "" {
			b.WriteString(" occurrence=" + l.Occurrence)
		}
		if len(l.TagIDs) > 0 {
			b.WriteString(" tags=" + strings.Join(l.TagIDs, ","))
		}
	}
	if page.NextOffset != nil {
		b.WriteString("\nMore lines: call again with offset=" + strconv.Itoa(*page.NextOffset) + ".")
	}
	return b.String()
}

// yearText is a year's summary: one line per month, then the year's.
func yearText(v dto.YearSummaryOutputBody) string {
	var b strings.Builder
	b.WriteString("Year " + strconv.Itoa(v.Year) + " in " + v.Currency +
		". Each month: the performance and its label, the savings rate and its band, the cost of living and its label, the average daily spending; future months are projections.")
	for _, m := range v.Months {
		b.WriteString("\n" + m.Month)
		writeCalculations(&b, m.CalculationsBody)
	}
	b.WriteString("\nYear")
	writeCalculations(&b, v.Totals)
	return b.String()
}

func writeCalculations(b *strings.Builder, c dto.CalculationsBody) {
	b.WriteString(" performance=" + c.Performance + " " + c.PerformanceLabel)
	if c.SavingsRate != nil {
		b.WriteString(" savings_rate=" + *c.SavingsRate + "%")
		if c.SavingsBand != nil {
			b.WriteString(" " + *c.SavingsBand)
		}
	}
	b.WriteString(" cost_of_living=" + c.CostOfLiving + " " + c.CostLabel)
	if c.AverageDaily != nil {
		b.WriteString(" average_daily=" + *c.AverageDaily)
	}
}

// tagTotalsText is a month's totals per tag, then the untagged movements'.
func tagTotalsText(v dto.TagsSummaryOutputBody) string {
	var b strings.Builder
	b.WriteString("Totals per tag in " + v.Currency + ", " + v.Month +
		". Each line: the tag, its id and its totals that are not zero; a movement with several tags counts under each.")
	for _, t := range v.Tags {
		b.WriteString("\n" + strconv.Quote(t.Name) + " tag=" + t.TagID)
		writeAmounts(&b, totalsFields(t.TagTotalsBody))
	}
	b.WriteString("\nuntagged")
	if !writeAmounts(&b, totalsFields(v.Untagged)) {
		b.WriteString(": nothing")
	}
	return b.String()
}

func totalsFields(t dto.TagTotalsBody) []field {
	return []field{{"income", t.Income}, {"expense", t.Expense}, {"daily", t.Daily}, {"saving", t.Saving}, {"card", t.Card}}
}

// field is a named amount.
type field struct{ name, amount string }

// writeAmounts writes the amounts that are not zero, and reports whether it wrote any.
func writeAmounts(b *strings.Builder, fields []field) bool {
	wrote := false
	for _, f := range fields {
		if !isZero(f.amount) {
			b.WriteString(" " + f.name + "=" + f.amount)
			wrote = true
		}
	}
	return wrote
}

// isZero reports whether a decimal amount is zero in any currency's format (0, 0.00, 0.000), by its
// digits alone.
func isZero(amount string) bool {
	return strings.Trim(strings.TrimPrefix(amount, "-"), "0.") == ""
}
