package domain

import "slices"

// Scope says which occurrences of a series an edit or a delete reaches (§4.5).
type Scope string

// The edit scopes.
const (
	// ScopeThis reaches one occurrence.
	ScopeThis Scope = "this"
	// ScopeFollowing reaches the occurrence and every later one of the series group.
	ScopeFollowing Scope = "following"
	// ScopeAll reaches every occurrence of the series group.
	ScopeAll Scope = "all"
)

func (s Scope) isValid() bool { return s == ScopeThis || s == ScopeFollowing || s == ScopeAll }

// OccurrenceChange holds what an edit changes. A nil field stays as it is. The type changes only with the
// following and all scopes, since an occurrence edit is a snapshot of date and amount (ADR-0012 §5).
type OccurrenceChange struct {
	Type        *MovementType
	Date        *Date
	Amount      *Amount
	Description *string
	TagIDs      *[]ID
}

// validate checks the new values on their own, before any series is touched.
func (c OccurrenceChange) validate() error {
	switch {
	case c.Type != nil && !c.Type.isValid():
		return ErrUnknownMovementType
	case c.Date != nil && c.Date.IsZero():
		return ErrInvalidDate
	case c.Amount != nil && *c.Amount <= 0:
		return ErrAmountNotPositive
	}
	if c.Amount != nil {
		if err := withinRange(*c.Amount); err != nil {
			return err
		}
	}
	if c.Description != nil {
		return ValidateDescription(*c.Description)
	}
	return nil
}

// SeriesGroup is a series group as stored: its halves, one movement each, and their occurrence edits by
// movement id. A series never split is a group of one half.
type SeriesGroup struct {
	Halves []Movement
	Edits  map[ID][]OccurrenceEdit
}

// PlannedHalf is one half a plan writes: the movement (a zero ID for a new half) and its complete set of
// occurrence edits, which replaces the stored one.
type PlannedHalf struct {
	Movement Movement
	Edits    []OccurrenceEdit
}

// SeriesPlan is what a scoped edit or delete writes back: the halves to save, in order, and the ids of the
// halves to delete. Halves it leaves out are untouched.
type SeriesPlan struct {
	Save   []PlannedHalf
	Delete []ID
}

// Edit plans the change of the occurrence the target half produces on original, with the scope given.
func (g SeriesGroup) Edit(target ID, original Date, scope Scope, change OccurrenceChange) (SeriesPlan, error) {
	if !scope.isValid() {
		return SeriesPlan{}, ErrUnknownScope
	}
	if err := change.validate(); err != nil {
		return SeriesPlan{}, err
	}
	halves, i, err := g.locate(target, original)
	if err != nil {
		return SeriesPlan{}, err
	}
	h := halves[i]

	switch scope {
	case ScopeThis:
		if change.Type != nil && *change.Type != h.Series.Type {
			return SeriesPlan{}, ErrTypeChangeNeedsScope
		}
		snapshot := g.occurrenceEdit(h, original)
		change.applyTo(&snapshot)
		return SeriesPlan{Save: []PlannedHalf{{Movement: h, Edits: withEdit(g.Edits[h.ID], snapshot)}}}, nil
	case ScopeFollowing, ScopeAll:
		return g.editFrom(halves, i, original, scope, change)
	default:
		return SeriesPlan{}, ErrUnknownScope
	}
}

// editFrom applies the change to the halves the scope reaches: every half for all, and for following the
// addressed half i and the later ones, with half i split at original when that is past its first
// occurrence.
func (g SeriesGroup) editFrom(halves []Movement, i int, original Date, scope Scope, change OccurrenceChange) (SeriesPlan, error) {
	from := 0
	if scope == ScopeFollowing {
		from = i
	}
	var plan SeriesPlan
	for j := from; j < len(halves); j++ {
		h, edits := halves[j], g.Edits[halves[j].ID]
		if j == i && scope == ScopeFollowing && original != h.Series.Start {
			head, tail, err := h.Series.SplitAt(original)
			if err != nil {
				return SeriesPlan{}, err
			}
			before, after := splitEdits(edits, original)
			plan.Save = append(plan.Save, PlannedHalf{Movement: h.withSeries(head), Edits: before})
			h = Movement{
				WorkspaceID: h.WorkspaceID, Description: h.Description, TagIDs: slices.Clone(h.TagIDs),
				GroupID: h.GroupID, Series: &tail,
			}
			edits = after
		}
		if j == i {
			edits = changeEdit(edits, original, change)
		}
		if change.Date != nil {
			moved, err := h.Series.moved(original, *change.Date)
			if err != nil {
				return SeriesPlan{}, err
			}
			edits = rekey(edits, *h.Series, moved)
			h = h.withSeries(moved)
		}
		changed, err := change.applyToHalf(h)
		if err != nil {
			return SeriesPlan{}, err
		}
		plan.Save = append(plan.Save, PlannedHalf{Movement: changed, Edits: slices.Clone(edits)})
	}
	return plan, nil
}

// applyToHalf sets the changed template fields on a copy of one half.
func (c OccurrenceChange) applyToHalf(h Movement) (Movement, error) {
	s := *h.Series
	if c.Type != nil {
		s.Type = *c.Type
	}
	if c.Amount != nil {
		var err error
		if s, err = s.WithAmount(*c.Amount); err != nil {
			return Movement{}, err
		}
	}
	h = h.withSeries(s)
	if c.Description != nil {
		h.Description = *c.Description
	}
	if c.TagIDs != nil {
		h.TagIDs = slices.Clone(*c.TagIDs)
	}
	return h, nil
}

// withSeries returns a copy of the movement with its own copy of s.
func (m Movement) withSeries(s Series) Movement {
	m.Series = &s
	m.TagIDs = slices.Clone(m.TagIDs)
	return m
}

// changeEdit applies the change to the stored edit of the addressed occurrence, if it has one: the user is
// editing that occurrence, so it shows what they asked.
func changeEdit(edits []OccurrenceEdit, original Date, change OccurrenceChange) []OccurrenceEdit {
	out := slices.Clone(edits)
	for k := range out {
		if out[k].Original == original {
			change.applyTo(&out[k])
		}
	}
	return out
}

// splitEdits parts the edits into those of occurrences before at and those from at on.
func splitEdits(edits []OccurrenceEdit, at Date) (before, after []OccurrenceEdit) {
	for _, e := range edits {
		if e.Original.Before(at) {
			before = append(before, e)
		} else {
			after = append(after, e)
		}
	}
	return before, after
}

// Delete plans the removal of the occurrence the target half produces on original, with the scope given.
func (g SeriesGroup) Delete(target ID, original Date, scope Scope) (SeriesPlan, error) {
	if !scope.isValid() {
		return SeriesPlan{}, ErrUnknownScope
	}
	halves, i, err := g.locate(target, original)
	if err != nil {
		return SeriesPlan{}, err
	}
	h := halves[i]

	switch scope {
	case ScopeThis:
		deletion := OccurrenceEdit{Original: original, Exception: Exception{Deleted: true}}
		return SeriesPlan{Save: []PlannedHalf{{Movement: h, Edits: withEdit(g.Edits[h.ID], deletion)}}}, nil
	case ScopeFollowing:
		if original == h.Series.Start {
			return SeriesPlan{Delete: idsOf(halves[i:])}, nil
		}
		head, _, err := h.Series.SplitAt(original)
		if err != nil {
			return SeriesPlan{}, err
		}
		before, _ := splitEdits(g.Edits[h.ID], original)
		return SeriesPlan{
			Save:   []PlannedHalf{{Movement: h.withSeries(head), Edits: before}},
			Delete: idsOf(halves[i+1:]),
		}, nil
	case ScopeAll:
		return SeriesPlan{Delete: idsOf(halves)}, nil
	default:
		return SeriesPlan{}, ErrUnknownScope
	}
}

// locate sorts the halves by start and finds the target, which must produce a live occurrence on original.
func (g SeriesGroup) locate(target ID, original Date) ([]Movement, int, error) {
	halves := slices.Clone(g.Halves)
	slices.SortFunc(halves, func(a, b Movement) int { return a.Series.Start.Compare(b.Series.Start) })
	i := slices.IndexFunc(halves, func(m Movement) bool { return m.ID == target && m.Series != nil })
	if i < 0 || !halves[i].Series.isRuleDate(original) {
		return nil, 0, ErrNotAnOccurrence
	}
	for _, e := range g.Edits[target] {
		if e.Original == original && e.Exception.Deleted {
			return nil, 0, ErrNotAnOccurrence
		}
	}
	return halves, i, nil
}

// occurrenceEdit is the occurrence of h on original as a snapshot: its stored edit, or what the series
// produces there.
func (g SeriesGroup) occurrenceEdit(h Movement, original Date) OccurrenceEdit {
	for _, e := range g.Edits[h.ID] {
		if e.Original == original {
			return e
		}
	}
	return OccurrenceEdit{
		Original:    original,
		Exception:   Exception{Date: original, Amount: h.Series.amountOf(original)},
		Description: h.Description,
		TagIDs:      slices.Clone(h.TagIDs),
	}
}

// applyTo sets the changed fields on an occurrence snapshot. The type is not part of a snapshot.
func (c OccurrenceChange) applyTo(e *OccurrenceEdit) {
	if c.Date != nil {
		e.Exception.Date = *c.Date
	}
	if c.Amount != nil {
		e.Exception.Amount = *c.Amount
	}
	if c.Description != nil {
		e.Description = *c.Description
	}
	if c.TagIDs != nil {
		e.TagIDs = slices.Clone(*c.TagIDs)
	}
}

// withEdit returns the edits with e in place of any earlier edit of the same occurrence, by original date.
func withEdit(edits []OccurrenceEdit, e OccurrenceEdit) []OccurrenceEdit {
	out := slices.DeleteFunc(slices.Clone(edits), func(x OccurrenceEdit) bool { return x.Original == e.Original })
	out = append(out, e)
	slices.SortFunc(out, func(a, b OccurrenceEdit) int { return a.Original.Compare(b.Original) })
	return out
}

func idsOf(halves []Movement) []ID {
	out := make([]ID, 0, len(halves))
	for _, h := range halves {
		out = append(out, h.ID)
	}
	return out
}

// moved is the series with its rule following a date change of the occurrence on original to d, which may
// belong to another half of the group: monthly series and installments take d's day of the month (in the
// month as far from their start as d is from original), weekly and daily series shift by the same number
// of days. An end date moves too, so the series keeps its number of occurrences.
func (s Series) moved(original, d Date) (Series, error) {
	n := s
	switch s.Frequency {
	case FrequencyMonthly, FrequencyInstallments:
		n.Start = anchoredDate(MonthOf(s.Start).Add(monthsBetween(MonthOf(original), MonthOf(d))), d.Day())
		n.AnchorDay = d.Day()
	case FrequencyDaily, FrequencyWeekly:
		n.Start = s.Start.AddDays(d.DaysSince(original))
		n.AnchorDay = n.Start.Day()
	}
	if !s.End.IsZero() {
		n.End = n.nth(len(s.ruleDates(s.Start, s.End)) - 1)
	}
	return n, n.Validate()
}

// position is how many occurrences come before the one the series produces on d.
func (s Series) position(d Date) int {
	switch s.Frequency {
	case FrequencyDaily:
		return d.DaysSince(s.Start)
	case FrequencyWeekly:
		return d.DaysSince(s.Start) / 7
	case FrequencyMonthly, FrequencyInstallments:
		return monthsBetween(MonthOf(s.Start), MonthOf(d))
	}
	return 0
}

// nth is the date of the occurrence at position k, counting from 0, with no regard for the end.
func (s Series) nth(k int) Date {
	switch s.Frequency {
	case FrequencyDaily:
		return s.Start.AddDays(k)
	case FrequencyWeekly:
		return s.Start.AddDays(7 * k)
	case FrequencyMonthly, FrequencyInstallments:
		return anchoredDate(MonthOf(s.Start).Add(k), s.AnchorDay)
	}
	return s.Start
}

// rekey moves each occurrence edit from the series before to the same position in the series after, so
// the n-th occurrence keeps its edit. An edit whose position after no longer produces is dropped. The
// snapshot itself, its date included, is kept as it was (ADR-0012 §5).
func rekey(edits []OccurrenceEdit, before, after Series) []OccurrenceEdit {
	out := make([]OccurrenceEdit, 0, len(edits))
	for _, e := range edits {
		if !before.isRuleDate(e.Original) {
			continue
		}
		e.Original = after.nth(before.position(e.Original))
		if after.isRuleDate(e.Original) {
			out = append(out, e)
		}
	}
	return out
}
