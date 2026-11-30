package domain

import "slices"

// MovementLine is one movement as it counts on a date: a one-off, or one occurrence of a series with its
// occurrence edit applied, description and tags included.
type MovementLine struct {
	MovementID ID
	// Original is the date the series produced, which addresses the occurrence in an edit. It is the zero
	// Date for a one-off.
	Original    Date
	Date        Date
	Type        MovementType
	Amount      Amount
	Description string
	TagIDs      []ID
	// Part and Parts number an installment ("3/12"); 0 otherwise.
	Part, Parts int
}

// MovementLines lists what the movements put on the days from..to, inclusive, sorted by date, then by
// movement, then by original date. Series are expanded with their edits, and a corrupt series is an error.
func MovementLines(movements []Movement, edits map[ID][]OccurrenceEdit, from, to Date) ([]MovementLine, error) {
	var out []MovementLine
	for _, m := range movements {
		if m.Series == nil {
			if inRange(m.Entry.Date, from, to) {
				out = append(out, MovementLine{
					MovementID: m.ID, Date: m.Entry.Date, Type: m.Entry.Type, Amount: m.Entry.Amount,
					Description: m.Description, TagIDs: m.TagIDs,
				})
			}
			continue
		}
		if err := m.Series.Validate(); err != nil {
			return nil, err
		}
		byOriginal := make(map[Date]OccurrenceEdit, len(edits[m.ID]))
		for _, e := range edits[m.ID] {
			byOriginal[e.Original] = e
		}
		for _, o := range m.Series.Expand(from, to, exceptionsOf(edits[m.ID])) {
			line := MovementLine{
				MovementID: m.ID, Original: o.Original, Date: o.Date, Type: m.Series.Type, Amount: o.Amount,
				Description: m.Description, TagIDs: m.TagIDs, Part: o.Part, Parts: o.Parts,
			}
			if e, ok := byOriginal[o.Original]; ok {
				line.Description, line.TagIDs = e.Description, e.TagIDs
			}
			out = append(out, line)
		}
	}
	slices.SortFunc(out, func(a, b MovementLine) int {
		if c := a.Date.Compare(b.Date); c != 0 {
			return c
		}
		if c := slices.Compare(a.MovementID[:], b.MovementID[:]); c != 0 {
			return c
		}
		return a.Original.Compare(b.Original)
	})
	return out, nil
}

// TotalsByTag sums the lines per tag: a line with several tags counts under each of them. Lines with no tag
// are summed apart. Tags no line uses are not in the map.
func TotalsByTag(lines []MovementLine) (byTag map[ID]Totals, untagged Totals) {
	byTag = make(map[ID]Totals)
	for _, l := range lines {
		if len(l.TagIDs) == 0 {
			untagged.add(l.Type, l.Amount)
			continue
		}
		for _, id := range l.TagIDs {
			t := byTag[id]
			t.add(l.Type, l.Amount)
			byTag[id] = t
		}
	}
	return byTag, untagged
}
