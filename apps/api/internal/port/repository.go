package port

import (
	"context"
	"errors"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

// ErrNotFound means the record does not exist for this user. A record of another user is reported the
// same way, so callers can never tell the two apart.
var ErrNotFound = errors.New("port: not found")

// ErrCorrupt means a stored row is one the domain rejects: the data is damaged, not the request. It is the
// server's fault, so it never carries a domain error (which a door would turn into a client error) and a
// door answers it as an internal error.
var ErrCorrupt = errors.New("port: corrupt stored data")

// NewUser is what creating a user takes; the settings start at their seeded defaults. An empty
// PasswordHash leaves the account without a password.
type NewUser struct {
	Email        string
	DisplayName  string
	PasswordHash string
}

// Users stores people, their settings and their password hashes. A hash never travels inside
// domain.User, so it cannot reach a response by accident (golden rule 13).
type Users interface {
	Create(ctx context.Context, u NewUser) (domain.User, error)
	Get(ctx context.Context, userID domain.ID) (domain.User, error)
	// ByEmail finds a user by email, ignoring case, with their password hash ("" when they have none).
	ByEmail(ctx context.Context, email string) (domain.User, string, error)
	// PasswordHash is the user's password hash, "" when they have none.
	PasswordHash(ctx context.Context, userID domain.ID) (string, error)
	SetPasswordHash(ctx context.Context, userID domain.ID, hash string) error
	// UpdateSettings saves the display name, timezone, main currency and savings band.
	UpdateSettings(ctx context.Context, u domain.User) error
}

// Sessions stores signed-in browsers by the hash of their token. A token is the identity, so lookups by
// hash are not scoped to a user.
type Sessions interface {
	// Create stores a session that begins, and was last seen, at at.
	Create(ctx context.Context, userID domain.ID, tokenHash []byte, at time.Time) (domain.Session, error)
	ByTokenHash(ctx context.Context, tokenHash []byte) (domain.Session, error)
	Touch(ctx context.Context, sessionID domain.ID, at time.Time) error
	// Delete ends the session with that token hash; ending an unknown one changes nothing.
	Delete(ctx context.Context, tokenHash []byte) error
	// DeleteForUser ends every session of the user but keep (the zero id keeps none).
	DeleteForUser(ctx context.Context, userID, keep domain.ID) error
	// DeleteExpired ends the user's sessions last seen at or before seenBefore, or created at or before
	// createdBefore.
	DeleteExpired(ctx context.Context, userID domain.ID, seenBefore, createdBefore time.Time) error
}

// AccessTokens stores personal access tokens by the hash of their value.
type AccessTokens interface {
	Create(ctx context.Context, userID domain.ID, name string, tokenHash []byte, at time.Time) (domain.AccessToken, error)
	ByTokenHash(ctx context.Context, tokenHash []byte) (domain.AccessToken, error)
	Touch(ctx context.Context, tokenID domain.ID, at time.Time) error
	// List returns the user's tokens, oldest first.
	List(ctx context.Context, userID domain.ID) ([]domain.AccessToken, error)
	// Delete revokes a token of the user; another user's token is ErrNotFound.
	Delete(ctx context.Context, userID, tokenID domain.ID) error
}

// NewWorkspace is what creating a workspace takes. Its balance scale starts at its currency's defaults
// (domain.DefaultBalanceScale) and its divisor at the seeded default.
type NewWorkspace struct {
	Name           string
	Currency       domain.Currency
	InitialBalance domain.Amount
	Start          domain.Date
}

// Workspaces stores a user's workspaces and their forecast categories.
type Workspaces interface {
	Create(ctx context.Context, userID domain.ID, w NewWorkspace) (domain.Workspace, error)
	Get(ctx context.Context, userID, id domain.ID) (domain.Workspace, error)
	// List returns the workspaces in creation order, the archived ones only when asked.
	List(ctx context.Context, userID domain.ID, includeArchived bool) ([]domain.Workspace, error)
	// Update saves every field but the id and the archived flag.
	Update(ctx context.Context, userID domain.ID, w domain.Workspace) error
	SetArchived(ctx context.Context, userID, id domain.ID, archived bool) error
	// HasData reports whether the workspace has movements or transfers, which freeze its currency.
	HasData(ctx context.Context, userID, id domain.ID) (bool, error)
	// Delete removes the workspace with its movements, categories and checked days. A workspace with
	// transfers is refused with domain.ErrWorkspaceHasTransfers.
	Delete(ctx context.Context, userID, id domain.ID) error
	ForecastCategories(ctx context.Context, userID, workspaceID domain.ID) ([]domain.ForecastCategory, error)
	// ReplaceForecastCategories swaps the whole set at once.
	ReplaceForecastCategories(ctx context.Context, userID, workspaceID domain.ID, categories []domain.ForecastCategory) error
}

// NewTag is what creating a tag takes.
type NewTag struct {
	Name  string
	Color domain.TagColor
}

// Tags stores a user's tags. A name is unique per user, ignoring case (domain.ErrTagNameTaken).
type Tags interface {
	Create(ctx context.Context, userID domain.ID, t NewTag) (domain.Tag, error)
	// List returns the tags sorted by name, ignoring case.
	List(ctx context.Context, userID domain.ID) ([]domain.Tag, error)
}

// Transfers stores transfers, one row with both sides. Both workspaces must be the caller's.
type Transfers interface {
	// Create ignores t.ID. A workspace that is missing or another user's gives ErrNotFound.
	Create(ctx context.Context, userID domain.ID, t domain.Transfer) (domain.Transfer, error)
	Get(ctx context.Context, userID, id domain.ID) (domain.Transfer, error)
	Delete(ctx context.Context, userID, id domain.ID) error
	// ListForWorkspace returns the transfers into or out of the workspace dated from..to, inclusive, by
	// date. A zero from means no lower bound. A workspace that is missing or another user's gives ErrNotFound.
	ListForWorkspace(ctx context.Context, userID, workspaceID domain.ID, from, to domain.Date) ([]domain.Transfer, error)
}

// CheckedDays stores the display-only "I reviewed this day" marks.
type CheckedDays interface {
	// Set marks the day; marking it again changes nothing.
	Set(ctx context.Context, userID, workspaceID domain.ID, day domain.Date) error
	// Unset clears the mark; clearing a day never marked changes nothing.
	Unset(ctx context.Context, userID, workspaceID domain.ID, day domain.Date) error
	List(ctx context.Context, userID, workspaceID domain.ID, from, to domain.Date) ([]domain.Date, error)
}

// Movements stores one-off movements and series, with their tags and occurrence edits. A workspace,
// movement or tag that is missing or another user's gives ErrNotFound.
type Movements interface {
	// Create stores m with its tags and ignores m.ID. A series starts its own group unless m.GroupID
	// names one, as the tail of a following split does.
	Create(ctx context.Context, userID domain.ID, m domain.Movement) (domain.Movement, error)
	Get(ctx context.Context, userID, id domain.ID) (domain.Movement, error)
	// Update saves the template, the repetition, the group, the description and the tags.
	Update(ctx context.Context, userID domain.ID, m domain.Movement) error
	// Delete removes the movement with its tags and occurrence edits.
	Delete(ctx context.Context, userID, id domain.ID) error
	// Group lists the movements of a series group by start date, for all edits.
	Group(ctx context.Context, userID, groupID domain.ID) ([]domain.Movement, error)
	// PutEdit stores the change of one occurrence, replacing any earlier change of the same occurrence.
	PutEdit(ctx context.Context, userID, movementID domain.ID, e domain.OccurrenceEdit) error
	// ReplaceEdits swaps the series' whole set of occurrence edits for edits, as a scoped edit plans it.
	ReplaceEdits(ctx context.Context, userID, movementID domain.ID, edits []domain.OccurrenceEdit) error
	// Edits lists a series' occurrence edits by original date.
	Edits(ctx context.Context, userID, movementID domain.ID) ([]domain.OccurrenceEdit, error)
	// ForLedger loads what the workspace's ledger up to the date to needs (persistence spec §6). A balance
	// builds up from D0, so the range always starts at the workspace's D0: the one-offs from D0 through to,
	// every series that can produce an occurrence there, and their edits by movement id.
	// domain.NewLedger turns them into the ledger.
	ForLedger(ctx context.Context, userID, workspaceID domain.ID, to domain.Date) ([]domain.Movement, map[domain.ID][]domain.OccurrenceEdit, error)
}

// Store hands out the repositories. InTx runs several repository calls in one transaction: it commits
// when fn returns nil and rolls everything back otherwise.
type Store interface {
	Repositories() Repositories
	InTx(ctx context.Context, fn func(Repositories) error) error
}

// Repositories are every repository, bound to one connection or one transaction.
type Repositories struct {
	Users        Users
	Sessions     Sessions
	AccessTokens AccessTokens
	Workspaces   Workspaces
	Tags         Tags
	Movements    Movements
	Transfers    Transfers
	CheckedDays  CheckedDays
}
