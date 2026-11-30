package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const movementsTag = "Movements"

// movementBody is a stored movement: a one-off, or a series' template with its repetition.
type movementBody struct {
	ID          string          `json:"id" format:"uuid"`
	WorkspaceID string          `json:"workspace_id" format:"uuid"`
	Type        string          `json:"type" doc:"income, expense, daily, saving or card."`
	Amount      string          `json:"amount" doc:"The amount of the one-off or of every occurrence; for installments, of every part but the last."`
	Currency    string          `json:"currency"`
	Date        string          `json:"date" format:"date" doc:"The one-off's day, or the series' first occurrence."`
	Description string          `json:"description"`
	TagIDs      []string        `json:"tag_ids"`
	Repetition  *repetitionBody `json:"repetition,omitempty" doc:"Present for a series only."`
}

type repetitionBody struct {
	Frequency    string `json:"frequency" doc:"daily, weekly, monthly or installments."`
	EndDate      string `json:"end_date,omitempty" format:"date"`
	Installments int    `json:"installments,omitempty" doc:"The part count N of an installments purchase."`
	FirstPart    int    `json:"first_part,omitempty" doc:"The part number of the first occurrence of this series."`
	LastAmount   string `json:"last_amount,omitempty" doc:"The last part, which takes the remainder of the total."`
}

func movementDTO(m app.Movement) movementBody {
	c := m.Currency
	out := movementBody{
		ID: m.ID.String(), WorkspaceID: m.WorkspaceID.String(), Currency: c.Code(),
		Description: m.Description, TagIDs: idStrings(m.TagIDs),
		Type: string(m.Entry.Type), Amount: m.Entry.Amount.Format(c), Date: m.Entry.Date.String(),
	}
	if s := m.Series; s != nil {
		out.Type, out.Amount, out.Date = string(s.Type), s.Amount.Format(c), s.Start.String()
		rep := &repetitionBody{Frequency: string(s.Frequency)}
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

type movementOutput struct{ Body movementBody }

type createMovementInput struct {
	WorkspaceID string `path:"id" doc:"The workspace id."`
	Body        struct {
		Type        string   `json:"type" example:"expense" doc:"income, expense, daily, saving or card. The type gives the sign: income adds, every other type subtracts."`
		Amount      string   `json:"amount" example:"45.90" doc:"Above zero. For installments, the total, split into equal parts with the remainder on the last."`
		Date        string   `json:"date" example:"2026-11-03" doc:"The day of a one-off, or the first occurrence of a series. A one-off before the workspace's initial balance date is refused; a series may start before it."`
		Description string   `json:"description,omitempty" doc:"Up to 100 characters."`
		TagIDs      []string `json:"tag_ids,omitempty"`
		Repetition  *struct {
			Frequency    string `json:"frequency" doc:"none, daily, weekly, monthly or installments."`
			EndDate      string `json:"end_date,omitempty" doc:"Optional last day of a daily, weekly or monthly series."`
			Installments int    `json:"installments,omitempty" doc:"2–360 parts, for installments."`
		} `json:"repetition,omitempty"`
	}
}

// targetInput addresses a one-off by its id, or an occurrence of a series by its id, occurrence and scope.
type targetInput struct {
	ID         string `path:"id" doc:"The movement id."`
	Occurrence string `query:"occurrence" doc:"For a series: the date the series produced for the occurrence (its original date, as the lists return it)."`
	Scope      string `query:"scope" doc:"For a series: this, following or all."`
}

type updateMovementInput struct {
	ID         string `path:"id" doc:"The movement id."`
	Occurrence string `query:"occurrence" doc:"For a series: the date the series produced for the occurrence (its original date, as the lists return it)."`
	Scope      string `query:"scope" doc:"For a series: this, following or all."`
	Body       struct {
		Type        *string   `json:"type,omitempty" doc:"Not with scope this: one occurrence keeps the series' type."`
		Amount      *string   `json:"amount,omitempty" doc:"For installments, the value per part from the occurrence on."`
		Date        *string   `json:"date,omitempty" doc:"With following or all, the series' rule follows the new date."`
		Description *string   `json:"description,omitempty"`
		TagIDs      *[]string `json:"tag_ids,omitempty"`
	}
}

type listMovementsInput struct {
	WorkspaceID string `path:"id" doc:"The workspace id."`
	From        string `query:"from" required:"true" example:"2026-11-01" doc:"First day, inclusive. Days before the initial balance date never count."`
	To          string `query:"to" required:"true" example:"2026-11-30" doc:"Last day, inclusive."`
	Type        string `query:"type" doc:"Only this movement type."`
	TagID       string `query:"tag_id" doc:"Only movements with this tag."`
	Limit       int    `query:"limit" doc:"Page size, 1–200; 50 when left out."`
	Offset      int    `query:"offset" doc:"Lines to skip; the previous page's next_offset."`
}

// lineBody is a movement as it counts on a date.
type lineBody struct {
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

type listMovementsOutput struct {
	Body struct {
		Currency   string     `json:"currency"`
		Movements  []lineBody `json:"movements"`
		NextOffset *int       `json:"next_offset,omitempty" doc:"The offset of the next page; absent on the last page."`
	}
}

func lineDTO(l domain.MovementLine, c domain.Currency) lineBody {
	out := lineBody{
		MovementID: l.MovementID.String(), Date: l.Date.String(), Type: string(l.Type), Amount: l.Amount.Format(c),
		Description: l.Description, TagIDs: idStrings(l.TagIDs), Part: l.Part, Parts: l.Parts,
	}
	if !l.Original.IsZero() {
		out.Occurrence = l.Original.String()
	}
	return out
}

func registerMovements(api huma.API, uc *app.Movements, views *app.Views) {
	create := operation(http.MethodPost, "/workspaces/{id}/movements", "create-movement", "Log a movement or a series", movementsTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, createMovement(uc))

	huma.Register(api, operation(http.MethodGet, "/workspaces/{id}/movements", "list-movements",
		"List the movements of a date range", movementsTag), listMovements(views))

	huma.Register(api, operation(http.MethodGet, "/movements/{id}", "get-movement", "Get a movement or a series", movementsTag),
		func(ctx context.Context, in *struct {
			ID string `path:"id" doc:"The movement id."`
		},
		) (*movementOutput, error) {
			return withID(in.ID, func(id domain.ID) (*movementOutput, error) {
				m, err := uc.Get(ctx, caller(ctx), id)
				return &movementOutput{Body: movementDTO(m)}, err
			})
		})

	update := operation(http.MethodPatch, "/movements/{id}", "update-movement", "Change a movement, or occurrences of a series", movementsTag)
	update.DefaultStatus = http.StatusNoContent
	huma.Register(api, update, func(ctx context.Context, in *updateMovementInput) (*struct{}, error) {
		target, err := (&targetInput{ID: in.ID, Occurrence: in.Occurrence, Scope: in.Scope}).target()
		if err != nil {
			return nil, problemFrom(err)
		}
		ch, err := movementChange(in)
		if err != nil {
			return nil, problemFrom(err)
		}
		if err := uc.Update(ctx, caller(ctx), target, ch); err != nil {
			return nil, problemFrom(err)
		}
		return nil, nil
	})

	remove := operation(http.MethodDelete, "/movements/{id}", "delete-movement", "Delete a movement, or occurrences of a series", movementsTag)
	remove.DefaultStatus = http.StatusNoContent
	huma.Register(api, remove, func(ctx context.Context, in *targetInput) (*struct{}, error) {
		target, err := in.target()
		if err != nil {
			return nil, problemFrom(err)
		}
		if err := uc.Delete(ctx, caller(ctx), target); err != nil {
			return nil, problemFrom(err)
		}
		return nil, nil
	})
}

func createMovement(uc *app.Movements) func(context.Context, *createMovementInput) (*movementOutput, error) {
	return func(ctx context.Context, in *createMovementInput) (*movementOutput, error) {
		return withID(in.WorkspaceID, func(workspaceID domain.ID) (*movementOutput, error) {
			b := in.Body
			day, err := domain.ParseDate(b.Date)
			if err != nil {
				return nil, err
			}
			tags, err := parseIDs(b.TagIDs)
			if err != nil {
				return nil, err
			}
			input := app.NewMovementInput{
				WorkspaceID: workspaceID, Type: domain.MovementType(b.Type), Amount: b.Amount, Date: day,
				Description: b.Description, TagIDs: tags,
			}
			if rep := b.Repetition; rep != nil && rep.Frequency != "none" {
				input.Repetition = app.Repetition{Frequency: domain.Frequency(rep.Frequency), Installments: rep.Installments}
				if input.Repetition.End, err = optionalDate(rep.EndDate); err != nil {
					return nil, err
				}
			}
			m, err := uc.Create(ctx, caller(ctx), input)
			return &movementOutput{Body: movementDTO(m)}, err
		})
	}
}

func listMovements(views *app.Views) func(context.Context, *listMovementsInput) (*listMovementsOutput, error) {
	return func(ctx context.Context, in *listMovementsInput) (*listMovementsOutput, error) {
		return withID(in.WorkspaceID, func(workspaceID domain.ID) (*listMovementsOutput, error) {
			q := app.LinesQuery{WorkspaceID: workspaceID, Type: domain.MovementType(in.Type), Limit: in.Limit, Offset: in.Offset}
			var err error
			if q.From, err = domain.ParseDate(in.From); err != nil {
				return nil, err
			}
			if q.To, err = domain.ParseDate(in.To); err != nil {
				return nil, err
			}
			if in.TagID != "" {
				if q.TagID, err = domain.ParseID(in.TagID); err != nil {
					return nil, err
				}
			}
			page, err := views.Movements(ctx, caller(ctx), q)
			if err != nil {
				return nil, err
			}
			out := &listMovementsOutput{}
			out.Body.Currency, out.Body.NextOffset = page.Currency.Code(), page.NextOffset
			out.Body.Movements = make([]lineBody, 0, len(page.Lines))
			for _, l := range page.Lines {
				out.Body.Movements = append(out.Body.Movements, lineDTO(l, page.Currency))
			}
			return out, nil
		})
	}
}

// target reads the movement id, and for a series the occurrence and the scope.
func (in *targetInput) target() (app.Target, error) {
	id, err := domain.ParseID(in.ID)
	if err != nil {
		return app.Target{}, err
	}
	occurrence, err := optionalDate(in.Occurrence)
	if err != nil {
		return app.Target{}, err
	}
	return app.Target{MovementID: id, Occurrence: occurrence, Scope: domain.Scope(in.Scope)}, nil
}

func movementChange(in *updateMovementInput) (app.MovementChange, error) {
	b := in.Body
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
		tags, err := parseIDs(*b.TagIDs)
		if err != nil {
			return app.MovementChange{}, err
		}
		ch.TagIDs = &tags
	}
	return ch, nil
}

// parseIDs reads a list of ids; one malformed id refuses the list.
func parseIDs(raw []string) ([]domain.ID, error) {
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

func idStrings(ids []domain.ID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}
