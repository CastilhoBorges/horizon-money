package mcpapi

import (
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// The tools' inputs. A tool whose HTTP route takes a body embeds the body's DTO, so its fields keep their
// HTTP names and descriptions; the parameters HTTP takes in the path or query are fields here. The
// parameters several tools share are exported types, because Huma merges only exported embedded structs
// into a schema.

// WorkspaceParam names a workspace of the caller.
type WorkspaceParam struct {
	WorkspaceID string `json:"workspace_id" doc:"The workspace id, from horizon_list_workspaces. When the user has several workspaces and named none, ask which one."`
}

// MovementParam names a movement of the caller: a one-off, or a series.
type MovementParam struct {
	MovementID string `json:"movement_id" doc:"The movement id, as horizon_list_movements and horizon_get_day return it in movement_id."`
}

// OccurrenceParams address occurrences of a series; a one-off takes neither.
type OccurrenceParams struct {
	Occurrence string `json:"occurrence,omitempty" doc:"For a series: the occurrence's date as the lists return it in occurrence, YYYY-MM-DD."`
	Scope      string `json:"scope,omitempty" doc:"For a series: this occurrence, the following ones or all of them. Ask the user; never choose for them."`
}

// MonthParam names a month.
type MonthParam struct {
	Month string `json:"month" doc:"The month, YYYY-MM."`
}

// DayParam names a day.
type DayParam struct {
	Date string `json:"date" doc:"The day, YYYY-MM-DD."`
}

type noInput struct{}

type listWorkspacesIn struct {
	IncludeArchived bool `json:"include_archived,omitempty" doc:"Also list archived workspaces."`
}

type updateWorkspaceIn struct {
	WorkspaceParam
	dto.UpdateWorkspaceInputBody
}

type setForecastIn struct {
	WorkspaceParam
	dto.ReplaceForecastInputBody
}

type createMovementIn struct {
	WorkspaceParam
	dto.CreateMovementInputBody
}

type updateMovementIn struct {
	MovementParam
	OccurrenceParams
	dto.UpdateMovementInputBody
}

type deleteMovementIn struct {
	MovementParam
	OccurrenceParams
}

type listMovementsIn struct {
	WorkspaceParam
	From   string `json:"from" doc:"First day, YYYY-MM-DD, inclusive. Days before the workspace's start date never count."`
	To     string `json:"to" doc:"Last day, YYYY-MM-DD, inclusive."`
	Type   string `json:"type,omitempty" doc:"Only this movement type."`
	TagID  string `json:"tag_id,omitempty" doc:"Only movements with this tag, from horizon_list_tags."`
	Limit  int    `json:"limit,omitempty" doc:"Page size, 1–200; 50 when left out."`
	Offset int    `json:"offset,omitempty" doc:"Lines to skip: the previous page's next_offset."`
}

type transferIn struct {
	TransferID string `json:"transfer_id" doc:"The transfer id, as horizon_get_day returns it in transfer_id."`
}

type dayIn struct {
	WorkspaceParam
	DayParam
}

type dayDetailIn struct {
	WorkspaceParam
	DayParam
	Type string `json:"type,omitempty" doc:"Only this movement type, in the row's totals and the movement lines."`
}

type monthIn struct {
	WorkspaceParam
	MonthParam
}

type monthTableIn struct {
	WorkspaceParam
	MonthParam
	Type string `json:"type,omitempty" doc:"Keep only this movement type's total in each row; the end balances stay the full balance."`
}

type horizonIn struct {
	WorkspaceParam
	From   string `json:"from,omitempty" doc:"The first month, YYYY-MM; the current month when left out."`
	Months int    `json:"months,omitempty" default:"3" doc:"How many months, 1–12; 3 when left out."`
}

type yearIn struct {
	WorkspaceParam
	Year string `json:"year" doc:"The year, YYYY."`
}

// The values the input schemas declare for the properties the domain checks.
var (
	movementTypes = []string{
		string(domain.TypeIncome), string(domain.TypeExpense), string(domain.TypeDaily),
		string(domain.TypeSaving), string(domain.TypeCard),
	}
	frequencies = []string{
		dto.NoRepetition, string(domain.FrequencyDaily), string(domain.FrequencyWeekly),
		string(domain.FrequencyMonthly), string(domain.FrequencyInstallments),
	}
	scopes    = []string{string(domain.ScopeThis), string(domain.ScopeFollowing), string(domain.ScopeAll)}
	tagColors = []string{
		string(domain.TagGray), string(domain.TagBlue), string(domain.TagYellow), string(domain.TagGreen),
		string(domain.TagRed), string(domain.TagPurple), string(domain.TagPink), string(domain.TagBrown),
	}
	typeEnum  = enum{property: "type", values: movementTypes}
	scopeEnum = enum{property: "scope", values: scopes}
)

// withID parses an id and runs the tool's use case with it.
func withID[O any](raw string, fn func(domain.ID) (O, error)) (O, error) {
	id, err := domain.ParseID(raw)
	if err != nil {
		var zero O
		return zero, err
	}
	return fn(id)
}
