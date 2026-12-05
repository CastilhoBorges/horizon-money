package dto

import (
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// MovementBody is a stored movement: a one-off, or a series' template with its repetition.
type MovementBody struct {
	ID          string          `json:"id" format:"uuid"`
	WorkspaceID string          `json:"workspace_id" format:"uuid"`
	Type        string          `json:"type" doc:"income, expense, daily, saving or card."`
	Amount      string          `json:"amount" doc:"The amount of the one-off or of every occurrence; for installments, of every part but the last."`
	Currency    string          `json:"currency"`
	Date        string          `json:"date" format:"date" doc:"The one-off's day, or the series' first occurrence."`
	Description string          `json:"description"`
	TagIDs      []string        `json:"tag_ids"`
	Repetition  *RepetitionBody `json:"repetition,omitempty" doc:"Present for a series only."`
}

// RepetitionBody is how a series repeats.
type RepetitionBody struct {
	Frequency    string `json:"frequency" doc:"daily, weekly, monthly or installments."`
	EndDate      string `json:"end_date,omitempty" format:"date"`
	Installments int    `json:"installments,omitempty" doc:"The part count N of an installments purchase."`
	FirstPart    int    `json:"first_part,omitempty" doc:"The part number of the first occurrence of this series."`
	LastAmount   string `json:"last_amount,omitempty" doc:"The last part, which takes the remainder of the total."`
}

// Movement maps a stored movement.
func Movement(m app.Movement) MovementBody {
	c := m.Currency
	out := MovementBody{
		ID: m.ID.String(), WorkspaceID: m.WorkspaceID.String(), Currency: c.Code(),
		Description: m.Description, TagIDs: IDStrings(m.TagIDs),
		Type: string(m.Entry.Type), Amount: m.Entry.Amount.Format(c), Date: m.Entry.Date.String(),
	}
	if s := m.Series; s != nil {
		out.Type, out.Amount, out.Date = string(s.Type), s.Amount.Format(c), s.Start.String()
		rep := &RepetitionBody{Frequency: string(s.Frequency)}
		if !s.End.IsZero() {
			rep.EndDate = s.End.String()
		}
		if s.Frequency == domain.FrequencyInstallments {
			rep.Installments, rep.FirstPart, rep.LastAmount = s.Parts, s.FirstPart, s.LastAmount.Format(c)
		}
		out.Repetition = rep
	}
	return out
}

// NoRepetition is the frequency of a one-off, which a new movement may also state.
const NoRepetition = "none"

// CreateMovementInputBody is a new one-off movement or series.
type CreateMovementInputBody struct {
	Type        string            `json:"type" example:"expense" doc:"income, expense, daily, saving or card. The type gives the sign: income adds, every other type subtracts."`
	Amount      string            `json:"amount" example:"45.90" doc:"Above zero. For installments, the total, split into equal parts with the remainder on the last."`
	Date        string            `json:"date" example:"2026-11-03" doc:"The day of a one-off, or the first occurrence of a series. A one-off before the workspace's initial balance date is refused; a series may start before it."`
	Description string            `json:"description,omitempty" doc:"Up to 100 characters."`
	TagIDs      []string          `json:"tag_ids,omitempty"`
	Repetition  *RepetitionStruct `json:"repetition,omitempty"`
}

// RepetitionStruct is how a new series repeats.
type RepetitionStruct struct {
	Frequency    string `json:"frequency" doc:"none, daily, weekly, monthly or installments."`
	EndDate      string `json:"end_date,omitempty" doc:"Optional last day of a daily, weekly or monthly series."`
	Installments int    `json:"installments,omitempty" doc:"2–360 parts, for installments."`
}

// Input is the use case's input for a movement of the workspace.
func (b CreateMovementInputBody) Input(workspaceID domain.ID) (app.NewMovementInput, error) {
	day, err := domain.ParseDate(b.Date)
	if err != nil {
		return app.NewMovementInput{}, err
	}
	tags, err := ParseIDs(b.TagIDs)
	if err != nil {
		return app.NewMovementInput{}, err
	}
	in := app.NewMovementInput{
		WorkspaceID: workspaceID, Type: domain.MovementType(b.Type), Amount: b.Amount, Date: day,
		Description: b.Description, TagIDs: tags,
	}
	if rep := b.Repetition; rep != nil && rep.Frequency != NoRepetition {
		in.Repetition = app.Repetition{Frequency: domain.Frequency(rep.Frequency), Installments: rep.Installments}
		if in.Repetition.End, err = OptionalDate(rep.EndDate); err != nil {
			return app.NewMovementInput{}, err
		}
	}
	return in, nil
}

// UpdateMovementInputBody is a change to a movement or to occurrences of a series; a field left out keeps
// its value.
type UpdateMovementInputBody struct {
	Type        *string   `json:"type,omitempty" doc:"Not with scope this: one occurrence keeps the series' type."`
	Amount      *string   `json:"amount,omitempty" doc:"For installments, the value per part from the occurrence on."`
	Date        *string   `json:"date,omitempty" doc:"With following or all, the series' rule follows the new date."`
	Description *string   `json:"description,omitempty"`
	TagIDs      *[]string `json:"tag_ids,omitempty"`
}

// Change is the use case's input.
func (b UpdateMovementInputBody) Change() (app.MovementChange, error) {
	ch := app.MovementChange{Amount: b.Amount, Description: b.Description}
	if b.Type != nil {
		t := domain.MovementType(*b.Type)
		ch.Type = &t
	}
	if b.Date != nil {
		d, err := domain.ParseDate(*b.Date)
		if err != nil {
			return app.MovementChange{}, err
		}
		ch.Date = &d
	}
	if b.TagIDs != nil {
		tags, err := ParseIDs(*b.TagIDs)
		if err != nil {
			return app.MovementChange{}, err
		}
		ch.TagIDs = &tags
	}
	return ch, nil
}

// Target addresses a one-off by its id, or an occurrence of a series by its id, the date the series
// produced for it and the scope of the change.
func Target(id, occurrence, scope string) (app.Target, error) {
	movementID, err := domain.ParseID(id)
	if err != nil {
		return app.Target{}, err
	}
	original, err := OptionalDate(occurrence)
	if err != nil {
		return app.Target{}, err
	}
	return app.Target{MovementID: movementID, Occurrence: original, Scope: domain.Scope(scope)}, nil
}

// LineBody is a movement as it counts on a date.
type LineBody struct {
	MovementID  string   `json:"movement_id" format:"uuid"`
	Occurrence  string   `json:"occurrence,omitempty" format:"date" doc:"For a series: the date it produced, which addresses this occurrence in an edit or delete."`
	Date        string   `json:"date" format:"date"`
	Type        string   `json:"type"`
	Amount      string   `json:"amount"`
	Description string   `json:"description"`
	TagIDs      []string `json:"tag_ids"`
	Part        int      `json:"part,omitempty" doc:"The installment number, as in 3/12."`
	Parts       int      `json:"parts,omitempty"`
}

// Line maps a movement line in the workspace's currency.
func Line(l domain.MovementLine, c domain.Currency) LineBody {
	out := LineBody{
		MovementID: l.MovementID.String(), Date: l.Date.String(), Type: string(l.Type), Amount: l.Amount.Format(c),
		Description: l.Description, TagIDs: IDStrings(l.TagIDs), Part: l.Part, Parts: l.Parts,
	}
	if !l.Original.IsZero() {
		out.Occurrence = l.Original.String()
	}
	return out
}

// ListMovementsOutputBody is one page of a workspace's movement lines.
type ListMovementsOutputBody struct {
	Currency   string     `json:"currency"`
	Movements  []LineBody `json:"movements"`
	NextOffset *int       `json:"next_offset,omitempty" doc:"The offset of the next page; absent on the last page."`
}

// Lines maps a page of movement lines.
func Lines(page app.LinesPage) ListMovementsOutputBody {
	out := ListMovementsOutputBody{
		Currency: page.Currency.Code(), NextOffset: page.NextOffset, Movements: make([]LineBody, 0, len(page.Lines)),
	}
	for _, l := range page.Lines {
		out.Movements = append(out.Movements, Line(l, page.Currency))
	}
	return out
}

// ParseIDs reads a list of ids; one malformed id refuses the list.
func ParseIDs(raw []string) ([]domain.ID, error) {
	out := make([]domain.ID, 0, len(raw))
	for _, s := range raw {
		id, err := domain.ParseID(s)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// IDStrings writes a list of ids.
func IDStrings(ids []domain.ID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

// MovementsQuery asks for a page of a workspace's movement lines, as the doors receive it.
type MovementsQuery struct {
	From, To, Type, TagID string
	Limit, Offset         int
}

// Query is the use case's input for the workspace.
func (q MovementsQuery) Query(workspaceID domain.ID) (app.LinesQuery, error) {
	out := app.LinesQuery{WorkspaceID: workspaceID, Type: domain.MovementType(q.Type), Limit: q.Limit, Offset: q.Offset}
	var err error
	if out.From, err = domain.ParseDate(q.From); err != nil {
		return app.LinesQuery{}, err
	}
	if out.To, err = domain.ParseDate(q.To); err != nil {
		return app.LinesQuery{}, err
	}
	if q.TagID != "" {
		if out.TagID, err = domain.ParseID(q.TagID); err != nil {
			return app.LinesQuery{}, err
		}
	}
	return out, nil
}
