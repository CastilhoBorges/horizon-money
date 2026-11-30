package domain_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// Ids of the halves and tags the series-edit tests use.
const (
	rentID   = "01938f6e-0000-7000-8000-0000000000a1"
	rentID2  = "01938f6e-0000-7000-8000-0000000000a2"
	groupID  = "01938f6e-0000-7000-8000-0000000000f1"
	tagHome  = "01938f6e-0000-7000-8000-0000000000c1"
	tagFixed = "01938f6e-0000-7000-8000-0000000000c2"

	mar05 = "2026-03-05"
)

// monthlyRent is rent of 1,500.00 on the 5th from Jan 5, 2026, tagged home.
func monthlyRent(t *testing.T, movementID string) domain.Movement {
	t.Helper()
	s, err := domain.NewRecurring(domain.TypeExpense, domain.FrequencyMonthly, 150000, date(t, "2026-01-05"), domain.Date{})
	if err != nil {
		t.Fatalf("NewRecurring() error = %v", err)
	}
	return domain.Movement{
		ID: id(t, movementID), WorkspaceID: id(t, idA), Description: "Rent",
		TagIDs: []domain.ID{id(t, tagHome)}, Series: &s, GroupID: id(t, groupID),
	}
}

// describePlan writes a plan as text, one line per saved half and per deleted id, so a test can compare it
// with an expected literal.
func describePlan(p domain.SeriesPlan) string {
	var lines []string
	for _, h := range p.Save {
		m, s := h.Movement, h.Movement.Series
		name := "new"
		if !m.ID.IsZero() {
			name = m.ID.String()[len(m.ID.String())-2:]
		}
		line := fmt.Sprintf("save %s group=%s %s %s %s start=%s end=%s anchor=%d amount=%d",
			name, m.GroupID.String()[len(m.GroupID.String())-2:], s.Type, s.Frequency, describeText(m.Description, m.TagIDs),
			s.Start, describeDate(s.End), s.AnchorDay, s.Amount)
		if s.Frequency == domain.FrequencyInstallments {
			line += fmt.Sprintf(" last=%d parts=%d first=%d", s.LastAmount, s.Parts, s.FirstPart)
		}
		var b strings.Builder
		b.WriteString(line)
		for _, e := range h.Edits {
			if e.Exception.Deleted {
				fmt.Fprintf(&b, " | %s deleted", e.Original)
				continue
			}
			fmt.Fprintf(&b, " | %s→%s %d %s", e.Original, e.Exception.Date, e.Exception.Amount, describeText(e.Description, e.TagIDs))
		}
		lines = append(lines, b.String())
	}
	for _, d := range p.Delete {
		lines = append(lines, "delete "+d.String()[len(d.String())-2:])
	}
	return strings.Join(lines, "\n")
}

func describeText(description string, tags []domain.ID) string {
	names := make([]string, 0, len(tags))
	for _, t := range tags {
		names = append(names, t.String()[len(t.String())-2:])
	}
	slices.Sort(names)
	return fmt.Sprintf("%q[%s]", description, strings.Join(names, ","))
}

func describeDate(d domain.Date) string {
	if d.IsZero() {
		return "-"
	}
	return d.String()
}

func TestSeriesGroup_EditThis(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	group := domain.SeriesGroup{Halves: []domain.Movement{rent}}

	plan, err := group.Edit(rent.ID, date(t, mar05), domain.ScopeThis, domain.OccurrenceChange{
		Amount: ptr(domain.Amount(90000)), Date: ptr(date(t, "2026-03-07")),
	})
	if err != nil {
		t.Fatalf("Edit() error = %v", err)
	}

	want := `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=- anchor=5 amount=150000 | 2026-03-05→2026-03-07 90000 "Rent"[c1]`
	if got := describePlan(plan); got != want {
		t.Errorf("plan =\n%s\nwant\n%s", got, want)
	}
}

func TestSeriesGroup_EditThisChangesAnEditedOccurrenceAgain(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	earlier := domain.OccurrenceEdit{
		Original:    date(t, mar05),
		Exception:   domain.Exception{Date: date(t, "2026-03-07"), Amount: 90000},
		Description: "Rent", TagIDs: []domain.ID{id(t, tagHome)},
	}
	group := domain.SeriesGroup{Halves: []domain.Movement{rent}, Edits: map[domain.ID][]domain.OccurrenceEdit{rent.ID: {earlier}}}

	plan, err := group.Edit(rent.ID, date(t, mar05), domain.ScopeThis, domain.OccurrenceChange{
		Description: ptr("Rent and fees"), TagIDs: ptr([]domain.ID{id(t, tagHome), id(t, tagFixed)}),
	})
	if err != nil {
		t.Fatalf("Edit() error = %v", err)
	}

	want := `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=- anchor=5 amount=150000 | 2026-03-05→2026-03-07 90000 "Rent and fees"[c1,c2]`
	if got := describePlan(plan); got != want {
		t.Errorf("plan =\n%s\nwant\n%s", got, want)
	}
}

func TestSeriesGroup_DeleteThis(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	group := domain.SeriesGroup{Halves: []domain.Movement{rent}}

	plan, err := group.Delete(rent.ID, date(t, mar05), domain.ScopeThis)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	want := `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=- anchor=5 amount=150000 | 2026-03-05 deleted`
	if got := describePlan(plan); got != want {
		t.Errorf("plan =\n%s\nwant\n%s", got, want)
	}
}

func TestSeriesGroup_RefusesWhatItCannotPlan(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	deleted := domain.OccurrenceEdit{Original: date(t, "2026-04-05"), Exception: domain.Exception{Deleted: true}}
	group := domain.SeriesGroup{Halves: []domain.Movement{rent}, Edits: map[domain.ID][]domain.OccurrenceEdit{rent.ID: {deleted}}}
	amount := domain.OccurrenceChange{Amount: ptr(domain.Amount(100))}

	tests := []struct {
		name     string
		target   string
		original string
		scope    domain.Scope
		change   domain.OccurrenceChange
		expected error
	}{
		{name: "a date the series does not produce", target: rentID, original: "2026-03-06", scope: domain.ScopeThis, change: amount, expected: domain.ErrNotAnOccurrence},
		{name: "a date before the series starts", target: rentID, original: "2025-12-05", scope: domain.ScopeThis, change: amount, expected: domain.ErrNotAnOccurrence},
		{name: "a deleted occurrence", target: rentID, original: "2026-04-05", scope: domain.ScopeAll, change: amount, expected: domain.ErrNotAnOccurrence},
		{name: "a movement outside the group", target: rentID2, original: mar05, scope: domain.ScopeThis, change: amount, expected: domain.ErrNotAnOccurrence},
		{name: "an unknown scope", target: rentID, original: mar05, scope: "some", change: amount, expected: domain.ErrUnknownScope},
		{name: "a type change on one occurrence", target: rentID, original: mar05, scope: domain.ScopeThis, change: domain.OccurrenceChange{Type: ptr(domain.TypeCard)}, expected: domain.ErrTypeChangeNeedsScope},
		{name: "an unknown type", target: rentID, original: mar05, scope: domain.ScopeAll, change: domain.OccurrenceChange{Type: ptr(domain.MovementType("gift"))}, expected: domain.ErrUnknownMovementType},
		{name: "a zero amount", target: rentID, original: mar05, scope: domain.ScopeFollowing, change: domain.OccurrenceChange{Amount: ptr(domain.Amount(0))}, expected: domain.ErrAmountNotPositive},
		{name: "a long description", target: rentID, original: mar05, scope: domain.ScopeThis, change: domain.OccurrenceChange{Description: ptr(strings.Repeat("a", 101))}, expected: domain.ErrDescriptionTooLong},
		{name: "a zero date", target: rentID, original: mar05, scope: domain.ScopeThis, change: domain.OccurrenceChange{Date: ptr(domain.Date{})}, expected: domain.ErrInvalidDate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := group.Edit(id(t, tt.target), date(t, tt.original), tt.scope, tt.change); !errors.Is(err, tt.expected) {
				t.Errorf("Edit() error = %v, want %v", err, tt.expected)
			}
		})
	}

	if _, err := group.Delete(rent.ID, date(t, "2026-03-06"), domain.ScopeThis); !errors.Is(err, domain.ErrNotAnOccurrence) {
		t.Errorf("Delete() of a date the series does not produce: error = %v, want %v", err, domain.ErrNotAnOccurrence)
	}
}

// splitRent is rent already split once: 1,500.00 from Jan 5 to Mar 4, then 1,700.00 from Mar 5 on.
func splitRent(t *testing.T) (first, second domain.Movement) {
	t.Helper()
	first = monthlyRent(t, rentID)
	first.Series.End = date(t, "2026-03-04")
	second = monthlyRent(t, rentID2)
	second.Series.Start = date(t, mar05)
	second.Series.Amount = 170000
	return first, second
}

func edited(t *testing.T, original string, amount domain.Amount) domain.OccurrenceEdit {
	t.Helper()
	return domain.OccurrenceEdit{
		Original:    date(t, original),
		Exception:   domain.Exception{Date: date(t, original), Amount: amount},
		Description: "Rent", TagIDs: []domain.ID{id(t, tagHome)},
	}
}

func TestSeriesGroup_EditFollowing(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	first, second := splitRent(t)

	tests := []struct {
		name     string
		group    domain.SeriesGroup
		target   string
		original string
		change   domain.OccurrenceChange
		want     string
	}{
		{
			name: "splits the series and moves the later edits to the new half",
			group: domain.SeriesGroup{Halves: []domain.Movement{rent}, Edits: map[domain.ID][]domain.OccurrenceEdit{
				rent.ID: {edited(t, "2026-02-05", 140000), edited(t, "2026-04-05", 160000)},
			}},
			target: rentID, original: mar05,
			change: domain.OccurrenceChange{Amount: ptr(domain.Amount(170000)), Description: ptr("Rent 2026")},
			want: `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=2026-03-04 anchor=5 amount=150000 | 2026-02-05→2026-02-05 140000 "Rent"[c1]
save new group=f1 expense monthly "Rent 2026"[c1] start=2026-03-05 end=- anchor=5 amount=170000 | 2026-04-05→2026-04-05 160000 "Rent"[c1]`,
		},
		{
			name:   "reaches the later halves of the group",
			group:  domain.SeriesGroup{Halves: []domain.Movement{second, first}},
			target: rentID, original: "2026-02-05",
			change: domain.OccurrenceChange{Amount: ptr(domain.Amount(180000))},
			want: `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=2026-02-04 anchor=5 amount=150000
save new group=f1 expense monthly "Rent"[c1] start=2026-02-05 end=2026-03-04 anchor=5 amount=180000
save a2 group=f1 expense monthly "Rent"[c1] start=2026-03-05 end=- anchor=5 amount=180000`,
		},
		{
			name:   "edits a half whole from its first occurrence and leaves the earlier halves",
			group:  domain.SeriesGroup{Halves: []domain.Movement{first, second}},
			target: rentID2, original: mar05,
			change: domain.OccurrenceChange{Type: ptr(domain.TypeCard), TagIDs: ptr([]domain.ID{id(t, tagFixed)})},
			want:   `save a2 group=f1 card monthly "Rent"[c2] start=2026-03-05 end=- anchor=5 amount=170000`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan, err := tt.group.Edit(id(t, tt.target), date(t, tt.original), domain.ScopeFollowing, tt.change)
			if err != nil {
				t.Fatalf("Edit() error = %v", err)
			}
			if got := describePlan(plan); got != tt.want {
				t.Errorf("plan =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestSeriesGroup_EditFollowingInstallments(t *testing.T) {
	t.Parallel()

	s, err := domain.NewInstallments(domain.TypeCard, 120000, 12, date(t, "2026-01-10"))
	if err != nil {
		t.Fatalf("NewInstallments() error = %v", err)
	}
	phone := domain.Movement{ID: id(t, rentID), Description: "Phone", Series: &s, GroupID: id(t, groupID)}
	group := domain.SeriesGroup{Halves: []domain.Movement{phone}}

	plan, err := group.Edit(phone.ID, date(t, "2026-05-10"), domain.ScopeFollowing, domain.OccurrenceChange{Amount: ptr(domain.Amount(12000))})
	if err != nil {
		t.Fatalf("Edit() error = %v", err)
	}

	want := `save a1 group=f1 card installments "Phone"[] start=2026-01-10 end=2026-05-09 anchor=10 amount=10000 last=10000 parts=12 first=1
save new group=f1 card installments "Phone"[] start=2026-05-10 end=- anchor=10 amount=12000 last=12000 parts=12 first=5`
	if got := describePlan(plan); got != want {
		t.Errorf("plan =\n%s\nwant\n%s", got, want)
	}
}

func TestSeriesGroup_EditAll(t *testing.T) {
	t.Parallel()

	first, second := splitRent(t)
	group := domain.SeriesGroup{Halves: []domain.Movement{first, second}, Edits: map[domain.ID][]domain.OccurrenceEdit{
		first.ID:  {edited(t, "2026-02-05", 140000)},
		second.ID: {edited(t, "2026-04-05", 160000)},
	}}

	// Addressed from an occurrence with its own edit: that one takes the change, the other edit stays.
	plan, err := group.Edit(second.ID, date(t, "2026-04-05"), domain.ScopeAll, domain.OccurrenceChange{
		Type: ptr(domain.TypeCard), Amount: ptr(domain.Amount(175000)),
	})
	if err != nil {
		t.Fatalf("Edit() error = %v", err)
	}

	want := `save a1 group=f1 card monthly "Rent"[c1] start=2026-01-05 end=2026-03-04 anchor=5 amount=175000 | 2026-02-05→2026-02-05 140000 "Rent"[c1]
save a2 group=f1 card monthly "Rent"[c1] start=2026-03-05 end=- anchor=5 amount=175000 | 2026-04-05→2026-04-05 175000 "Rent"[c1]`
	if got := describePlan(plan); got != want {
		t.Errorf("plan =\n%s\nwant\n%s", got, want)
	}
}

func TestSeriesGroup_DeleteWithScope(t *testing.T) {
	t.Parallel()

	first, second := splitRent(t)
	group := domain.SeriesGroup{Halves: []domain.Movement{first, second}, Edits: map[domain.ID][]domain.OccurrenceEdit{
		first.ID: {edited(t, "2026-01-05", 140000), edited(t, "2026-02-05", 145000)},
	}}

	tests := []struct {
		name     string
		target   string
		original string
		scope    domain.Scope
		want     string
	}{
		{
			name: "following ends the half the day before and deletes the later halves", target: rentID, original: "2026-02-05", scope: domain.ScopeFollowing,
			want: `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=2026-02-04 anchor=5 amount=150000 | 2026-01-05→2026-01-05 140000 "Rent"[c1]
delete a2`,
		},
		{name: "following from a later half's first occurrence deletes that half on", target: rentID2, original: mar05, scope: domain.ScopeFollowing, want: "delete a2"},
		{name: "following from the group's first occurrence deletes the group", target: rentID, original: "2026-01-05", scope: domain.ScopeFollowing, want: "delete a1\ndelete a2"},
		{name: "all deletes every half", target: rentID2, original: "2026-04-05", scope: domain.ScopeAll, want: "delete a1\ndelete a2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan, err := group.Delete(id(t, tt.target), date(t, tt.original), tt.scope)
			if err != nil {
				t.Fatalf("Delete() error = %v", err)
			}
			if got := describePlan(plan); got != tt.want {
				t.Errorf("plan =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestSeriesGroup_EditMovesTheDate(t *testing.T) {
	t.Parallel()

	rentUntilAugust := monthlyRent(t, rentID)
	rentUntilAugust.Series.End = date(t, "2026-08-20")
	first, second := splitRent(t)

	weeklyStart := date(t, "2026-11-02") // a Monday
	weekly, err := domain.NewRecurring(domain.TypeDaily, domain.FrequencyWeekly, 20000, weeklyStart, domain.Date{})
	if err != nil {
		t.Fatalf("NewRecurring() error = %v", err)
	}
	market := domain.Movement{ID: id(t, rentID), Description: "Market", Series: &weekly, GroupID: id(t, groupID)}

	daily, err := domain.NewRecurring(domain.TypeDaily, domain.FrequencyDaily, 3000, date(t, nov01), date(t, "2026-11-05"))
	if err != nil {
		t.Fatalf("NewRecurring() error = %v", err)
	}
	coffee := domain.Movement{ID: id(t, rentID), Description: "Coffee", Series: &daily, GroupID: id(t, groupID)}

	installments, err := domain.NewInstallments(domain.TypeCard, 120000, 12, date(t, "2026-01-10"))
	if err != nil {
		t.Fatalf("NewInstallments() error = %v", err)
	}
	phone := domain.Movement{ID: id(t, rentID), Description: "Phone", Series: &installments, GroupID: id(t, groupID)}

	tests := []struct {
		name     string
		group    domain.SeriesGroup
		target   string
		original string
		scope    domain.Scope
		to       string
		want     string
	}{
		{
			name: "monthly following: the new day of the month, the end and the edits move by position",
			group: domain.SeriesGroup{Halves: []domain.Movement{rentUntilAugust}, Edits: map[domain.ID][]domain.OccurrenceEdit{
				rentUntilAugust.ID: {edited(t, "2026-02-05", 140000), edited(t, "2026-04-05", 160000)},
			}},
			target: rentID, original: mar05, scope: domain.ScopeFollowing, to: "2026-03-10",
			want: `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-05 end=2026-03-04 anchor=5 amount=150000 | 2026-02-05→2026-02-05 140000 "Rent"[c1]
save new group=f1 expense monthly "Rent"[c1] start=2026-03-10 end=2026-08-10 anchor=10 amount=150000 | 2026-04-10→2026-04-05 160000 "Rent"[c1]`,
		},
		{
			name: "monthly all from a later half moves every half; the addressed edit takes the new date",
			group: domain.SeriesGroup{Halves: []domain.Movement{first, second}, Edits: map[domain.ID][]domain.OccurrenceEdit{
				first.ID:  {edited(t, "2026-02-05", 140000)},
				second.ID: {edited(t, "2026-04-05", 160000)},
			}},
			target: rentID2, original: "2026-04-05", scope: domain.ScopeAll, to: "2026-04-12",
			want: `save a1 group=f1 expense monthly "Rent"[c1] start=2026-01-12 end=2026-02-12 anchor=12 amount=150000 | 2026-02-12→2026-02-05 140000 "Rent"[c1]
save a2 group=f1 expense monthly "Rent"[c1] start=2026-03-12 end=- anchor=12 amount=170000 | 2026-04-12→2026-04-12 160000 "Rent"[c1]`,
		},
		{
			name: "weekly following: the new weekday", group: domain.SeriesGroup{Halves: []domain.Movement{market}},
			target: rentID, original: "2026-11-16", scope: domain.ScopeFollowing, to: "2026-11-18",
			want: `save a1 group=f1 daily weekly "Market"[] start=2026-11-02 end=2026-11-15 anchor=2 amount=20000
save new group=f1 daily weekly "Market"[] start=2026-11-18 end=- anchor=18 amount=20000`,
		},
		{
			name: "daily all: the same shift in days, end included", group: domain.SeriesGroup{Halves: []domain.Movement{coffee}},
			target: rentID, original: "2026-11-03", scope: domain.ScopeAll, to: "2026-11-04",
			want: `save a1 group=f1 daily daily "Coffee"[] start=2026-11-02 end=2026-11-06 anchor=2 amount=3000`, //nolint:dupword // the type, then the frequency
		},
		{
			name: "installments following keep their part numbers", group: domain.SeriesGroup{Halves: []domain.Movement{phone}},
			target: rentID, original: "2026-05-10", scope: domain.ScopeFollowing, to: "2026-05-15",
			want: `save a1 group=f1 card installments "Phone"[] start=2026-01-10 end=2026-05-09 anchor=10 amount=10000 last=10000 parts=12 first=1
save new group=f1 card installments "Phone"[] start=2026-05-15 end=- anchor=15 amount=10000 last=10000 parts=12 first=5`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan, err := tt.group.Edit(id(t, tt.target), date(t, tt.original), tt.scope, domain.OccurrenceChange{Date: ptr(date(t, tt.to))})
			if err != nil {
				t.Fatalf("Edit() error = %v", err)
			}
			if got := describePlan(plan); got != tt.want {
				t.Errorf("plan =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestSeriesGroup_TheScopeIsCheckedFirst(t *testing.T) {
	t.Parallel()

	rent := monthlyRent(t, rentID)
	group := domain.SeriesGroup{Halves: []domain.Movement{rent}}

	// Neither a scope nor an occurrence: the scope is what the caller must fix first.
	if _, err := group.Edit(rent.ID, domain.Date{}, "", domain.OccurrenceChange{}); !errors.Is(err, domain.ErrUnknownScope) {
		t.Errorf("Edit() error = %v, want %v", err, domain.ErrUnknownScope)
	}
	if _, err := group.Delete(rent.ID, domain.Date{}, ""); !errors.Is(err, domain.ErrUnknownScope) {
		t.Errorf("Delete() error = %v, want %v", err, domain.ErrUnknownScope)
	}
}
