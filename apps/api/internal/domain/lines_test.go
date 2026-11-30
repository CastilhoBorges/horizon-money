package domain_test

import (
	"errors"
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

func TestTotals_Only(t *testing.T) {
	t.Parallel()

	all := domain.Totals{Income: 1, Expense: 2, Daily: 3, Saving: 4, Card: 5}
	tests := []struct {
		kind domain.MovementType
		want domain.Totals
	}{
		{domain.TypeIncome, domain.Totals{Income: 1}},
		{domain.TypeExpense, domain.Totals{Expense: 2}},
		{domain.TypeDaily, domain.Totals{Daily: 3}},
		{domain.TypeSaving, domain.Totals{Saving: 4}},
		{domain.TypeCard, domain.Totals{Card: 5}},
		{"", all},
	}
	for _, tt := range tests {
		if got := all.Only(tt.kind); got != tt.want {
			t.Errorf("Only(%q) = %+v, want %+v", tt.kind, got, tt.want)
		}
	}
}

func TestTotalsByTag(t *testing.T) {
	t.Parallel()

	home, fixed := id(t, tagHome), id(t, tagFixed)
	lines := []domain.MovementLine{
		{Type: domain.TypeExpense, Amount: 1000, TagIDs: []domain.ID{home, fixed}},
		{Type: domain.TypeExpense, Amount: 250, TagIDs: []domain.ID{home}},
		{Type: domain.TypeIncome, Amount: 9000},
		{Type: domain.TypeDaily, Amount: 70},
	}
	byTag, untagged := domain.TotalsByTag(lines)

	if want := (domain.Totals{Expense: 1250}); byTag[home] != want {
		t.Errorf("home = %+v, want %+v", byTag[home], want)
	}
	if want := (domain.Totals{Expense: 1000}); byTag[fixed] != want {
		t.Errorf("fixed = %+v, want %+v", byTag[fixed], want)
	}
	if want := (domain.Totals{Income: 9000, Daily: 70}); untagged != want {
		t.Errorf("untagged = %+v, want %+v", untagged, want)
	}
	if len(byTag) != 2 {
		t.Errorf("%d tags, want only the 2 used", len(byTag))
	}
}

func TestTransfer_Leg(t *testing.T) {
	t.Parallel()

	from, to, other := id(t, rentID), id(t, rentID2), id(t, tagHome)
	tr := domain.Transfer{
		FromWorkspaceID: from, ToWorkspaceID: to, AmountSent: 50050, AmountReceived: 9000, Date: date(t, "2026-11-20"),
	}

	leg, counterpart, ok := tr.Leg(from)
	if want := (domain.TransferLeg{Date: tr.Date, Amount: 50050}); !ok || leg != want || counterpart != to {
		t.Errorf("Leg(from) = %+v, %v, %v; want the outgoing %+v against %v", leg, counterpart, ok, want, to)
	}
	leg, counterpart, ok = tr.Leg(to)
	if want := (domain.TransferLeg{Date: tr.Date, Amount: 9000, Incoming: true}); !ok || leg != want || counterpart != from {
		t.Errorf("Leg(to) = %+v, %v, %v; want the incoming %+v against %v", leg, counterpart, ok, want, from)
	}
	if _, _, ok := tr.Leg(other); ok {
		t.Error("Leg(other) ok = true, want false for a workspace outside the transfer")
	}
}

func TestMovementType_ValidateFilter(t *testing.T) {
	t.Parallel()

	for _, ok := range []domain.MovementType{"", domain.TypeIncome, domain.TypeExpense, domain.TypeDaily, domain.TypeSaving, domain.TypeCard} {
		if err := ok.ValidateFilter(); err != nil {
			t.Errorf("ValidateFilter(%q) error = %v, want nil", ok, err)
		}
	}
	if err := domain.MovementType("bogus").ValidateFilter(); !errors.Is(err, domain.ErrUnknownMovementType) {
		t.Errorf("ValidateFilter(bogus) error = %v, want movement.type_unknown", err)
	}
}
