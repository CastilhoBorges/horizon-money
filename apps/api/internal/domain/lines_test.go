package domain_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func describeLines(lines []domain.MovementLine) string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		original := "-"
		if !l.Original.IsZero() {
			original = l.Original.String()
		}
		id := l.MovementID.String()
		out = append(out, fmt.Sprintf("%s %s (from %s) %s %d %d/%d %s",
			l.Date, id[len(id)-2:], original, l.Type, l.Amount, l.Part, l.Parts, describeText(l.Description, l.TagIDs)))
	}
	return strings.Join(out, "\n")
}

func TestMovementLines(t *testing.T) {
	t.Parallel()

	pharmacy := domain.Movement{
		ID: id(t, rentID2), Description: "Pharmacy", TagIDs: []domain.ID{id(t, tagHome)},
		Entry: domain.Entry{Date: date(t, "2026-11-03"), Type: domain.TypeExpense, Amount: 4500},
	}
	before := domain.Movement{
		ID:    id(t, "01938f6e-0000-7000-8000-0000000000a3"),
		Entry: domain.Entry{Date: date(t, "2026-10-30"), Type: domain.TypeExpense, Amount: 100},
	}
	rent := monthlyRent(t, rentID)
	phoneSeries, err := domain.NewInstallments(domain.TypeCard, 100000, 3, date(t, "2026-10-10"))
	if err != nil {
		t.Fatalf("NewInstallments() error = %v", err)
	}
	phone := domain.Movement{ID: id(t, "01938f6e-0000-7000-8000-0000000000a4"), Description: "Phone", Series: &phoneSeries}
	edits := map[domain.ID][]domain.OccurrenceEdit{rent.ID: {
		{
			Original: date(t, "2026-11-05"), Exception: domain.Exception{Date: date(t, "2026-11-07"), Amount: 130000},
			Description: "paid late", TagIDs: []domain.ID{id(t, tagFixed)},
		},
		{Original: date(t, "2026-12-05"), Exception: domain.Exception{Deleted: true}},
	}}

	lines, err := domain.MovementLines([]domain.Movement{rent, pharmacy, before, phone}, edits, date(t, nov01), date(t, dec31))
	if err != nil {
		t.Fatalf("MovementLines() error = %v", err)
	}

	want := `2026-11-03 a2 (from -) expense 4500 0/0 "Pharmacy"[c1]
2026-11-07 a1 (from 2026-11-05) expense 130000 0/0 "paid late"[c2]
2026-11-10 a4 (from 2026-11-10) card 33333 2/3 "Phone"[]
2026-12-10 a4 (from 2026-12-10) card 33334 3/3 "Phone"[]`
	if got := describeLines(lines); got != want {
		t.Errorf("lines =\n%s\nwant\n%s", got, want)
	}
}

func TestMovementLinesRefusesACorruptSeries(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	rent.Series.AnchorDay = 0
	if _, err := domain.MovementLines([]domain.Movement{rent}, nil, date(t, nov01), date(t, dec31)); err == nil {
		t.Error("MovementLines() of a corrupt series error = nil, want an error")
	}
}
