// Package app holds the use cases: what HTTP and MCP can ask of Horizon Money. Each use case takes the
// caller's user id as a parameter, never from the context, validates its input with internal/domain,
// loads what it names scoped to that user, applies the rules of the product spec and writes through the
// ports. Both doors call the same methods, so they return the same numbers.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Services are the use cases, one service per aggregate.
type Services struct {
	Accounts    *Accounts
	Workspaces  *Workspaces
	Tags        *Tags
	Movements   *Movements
	Transfers   *Transfers
	CheckedDays *CheckedDays
	Views       *Views
}

// New builds every service over the same store, clock and logger. The account use cases also take
// their password hashing, rate limits and sign-up switch.
func New(store port.Store, clock port.Clock, logger *slog.Logger, accounts AccountsConfig) Services {
	c := core{store: store, clock: clock, log: logger}
	return Services{
		Accounts:    &Accounts{core: c, cfg: accounts, dummy: &dummyHash{}},
		Workspaces:  &Workspaces{c},
		Tags:        &Tags{c},
		Movements:   &Movements{c},
		Transfers:   &Transfers{c},
		CheckedDays: &CheckedDays{c},
		Views:       &Views{c},
	}
}

// core is what every service shares.
type core struct {
	store port.Store
	clock port.Clock
	log   *slog.Logger
}

func (c core) repos() port.Repositories { return c.store.Repositories() }

// today is the caller's current date in their timezone (§4.2), with the user it loaded.
func (c core) today(ctx context.Context, userID domain.ID) (domain.Date, domain.User, error) {
	u, err := c.repos().Users.Get(ctx, userID)
	if err != nil {
		return domain.Date{}, domain.User{}, fmt.Errorf("load the caller: %w", err)
	}
	today, err := c.todayOf(ctx, u)
	return today, u, err
}

// todayOf is the user's current date in their timezone.
func (c core) todayOf(ctx context.Context, u domain.User) (domain.Date, error) {
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		c.log.ErrorContext(ctx, "app.user.timezone_invalid", "user_id", u.ID.String())
		return domain.Date{}, fmt.Errorf("%w: user timezone", port.ErrCorrupt)
	}
	return domain.Today(c.clock.Now(), loc), nil
}

// finish ends a use case: a broken rule is logged once at warn as <event>.denied with its code, and the
// error goes back as is. Infrastructure failures were already logged where they happened.
func (c core) finish(ctx context.Context, event string, err error) error {
	if rule, ok := errors.AsType[*domain.Error](err); ok {
		c.log.WarnContext(ctx, event+".denied", "code", rule.Code)
	}
	return err
}

// notFound names the missing record: a port's ErrNotFound becomes the entity's code.
func notFound(err error, as *domain.Error) error {
	if errors.Is(err, port.ErrNotFound) {
		return as
	}
	return err
}
