//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/pgtest"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/port"
)

// Dates several tests share.
const (
	nov03 = "2026-11-03"
	nov06 = "2026-11-06"
)

// shared is one migrated database for the whole package. Tests isolate their data by creating their own
// users, so they run in parallel without truncating anything.
var shared struct {
	once sync.Once
	pool *pgxpool.Pool
	drop func(context.Context) error
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if shared.pool != nil {
		shared.pool.Close()
	}
	if shared.drop != nil {
		if err := shared.drop(context.Background()); err != nil {
			code = 1
		}
	}
	os.Exit(code)
}

func sharedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := pgtest.AdminURL()
	if admin == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	shared.once.Do(func() {
		ctx := context.Background()
		var dbURL string
		if dbURL, shared.drop, shared.err = pgtest.Create(ctx, admin); shared.err != nil {
			return
		}
		if shared.pool, shared.err = postgres.Connect(ctx, dbURL); shared.err != nil {
			return
		}
		shared.err = postgres.Migrate(ctx, shared.pool)
	})
	if shared.err != nil {
		t.Fatalf("shared test database: %v", shared.err)
	}
	return shared.pool
}

// newStore is a store over the shared database.
func newStore(t *testing.T) *postgres.Store {
	t.Helper()
	return postgres.NewStore(sharedPool(t), slog.New(slog.DiscardHandler))
}

// uniqueEmail is a fictional address no other test uses.
func uniqueEmail(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random email: %v", err)
	}
	return "person-" + hex.EncodeToString(b) + "@example.test"
}

// newUser creates a user and returns its id.
func newUser(t *testing.T, repos port.Repositories) domain.ID {
	t.Helper()
	u, err := repos.Users.Create(t.Context(), port.NewUser{Email: uniqueEmail(t), DisplayName: "Test Person"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u.ID
}

func TestStore_InTxCommitsOrRollsBackEverything(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	userID := newUser(t, store.Repositories())
	ctx := t.Context()
	failure := errors.New("the use case gave up")

	var discarded domain.Workspace
	err := store.InTx(ctx, func(repos port.Repositories) error {
		discarded = newWorkspace(t, repos, userID, "Discarded")
		create(t, repos, userID, oneOff(t, discarded, nov03, domain.TypeDaily, 100))
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("InTx error = %v, want the callback's error", err)
	}
	if _, err := store.Repositories().Workspaces.Get(ctx, userID, discarded.ID); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("workspace written in a failed transaction: Get error = %v, want %v", err, port.ErrNotFound)
	}

	var kept domain.Workspace
	if err := store.InTx(ctx, func(repos port.Repositories) error {
		kept = newWorkspace(t, repos, userID, "Kept")
		return nil
	}); err != nil {
		t.Fatalf("InTx error = %v", err)
	}
	if _, err := store.Repositories().Workspaces.Get(ctx, userID, kept.ID); err != nil {
		t.Errorf("workspace written in a committed transaction: Get error = %v", err)
	}
}

// A refused rule must not poison the surrounding transaction: the use case may go on after it.
func TestStore_AfterARuleRefusalTheTransactionGoesOn(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	ctx := t.Context()
	owner := newUser(t, store.Repositories())
	from, to := newWorkspace(t, store.Repositories(), owner, "From"), newWorkspace(t, store.Repositories(), owner, "To")
	newTransfer(t, store.Repositories(), owner, from, to, nov03)
	newTag(t, store.Repositories(), owner, "taken")
	email := uniqueEmail(t)
	if _, err := store.Repositories().Users.Create(ctx, port.NewUser{Email: email, DisplayName: "First"}); err != nil {
		t.Fatalf("create user: %v", err)
	}

	refusals := map[string]struct {
		refuse func(repos port.Repositories) error
		want   error
	}{
		"tag name taken": {func(repos port.Repositories) error {
			_, err := repos.Tags.Create(ctx, owner, port.NewTag{Name: "TAKEN", Color: domain.TagRed})
			return err
		}, domain.ErrTagNameTaken},
		"workspace has transfers": {func(repos port.Repositories) error { return repos.Workspaces.Delete(ctx, owner, from.ID) }, domain.ErrWorkspaceHasTransfers},
		"email taken": {func(repos port.Repositories) error {
			_, err := repos.Users.Create(ctx, port.NewUser{Email: email, DisplayName: "Second"})
			return err
		}, domain.ErrEmailTaken},
	}
	for name, c := range refusals {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var after domain.Workspace
			err := store.InTx(ctx, func(repos port.Repositories) error {
				if err := c.refuse(repos); !errors.Is(err, c.want) {
					t.Errorf("refusal error = %v, want %v", err, c.want)
				}
				w, err := repos.Workspaces.Create(ctx, owner, port.NewWorkspace{Name: "After", Currency: brl(t), Start: mustDate(t, nov03)})
				after = w
				return err
			})
			if err != nil {
				t.Fatalf("InTx error = %v, want the transaction to go on after the refusal", err)
			}
			if _, err := store.Repositories().Workspaces.Get(ctx, owner, after.ID); err != nil {
				t.Errorf("workspace written after the refusal: Get error = %v", err)
			}
		})
	}
}

// recorder is a slog handler that keeps every record, to assert on levels.
type recorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (*recorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *recorder) Handle(_ context.Context, rec slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, rec)
	return nil
}
func (r *recorder) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *recorder) WithGroup(string) slog.Handler      { return r }

func (r *recorder) errorLines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, rec := range r.records {
		if rec.Level >= slog.LevelError {
			out = append(out, rec.Message)
		}
	}
	return out
}

// A client that goes away is not an infrastructure failure: no error-level line, and the cause stays visible.
func TestStore_AClientThatCancelsIsNotLoggedAsAnError(t *testing.T) {
	t.Parallel()

	rec := &recorder{}
	store := postgres.NewStore(sharedPool(t), slog.New(rec))
	userID := newUser(t, store.Repositories())

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()

	for name, c := range map[string]struct {
		run  func(context.Context) error
		want error
	}{
		"fail, canceled":          {func(ctx context.Context) error { _, err := store.Repositories().Tags.List(ctx, userID); return err }, context.Canceled},
		"fail, deadline exceeded": {func(ctx context.Context) error { _, err := store.Repositories().Tags.List(ctx, userID); return err }, context.DeadlineExceeded},
		"done, canceled": {func(ctx context.Context) error {
			_, err := store.Repositories().Workspaces.ForecastCategories(ctx, userID, userID)
			return err
		}, context.Canceled},
		"done, deadline exceeded": {func(ctx context.Context) error {
			_, err := store.Repositories().Workspaces.ForecastCategories(ctx, userID, userID)
			return err
		}, context.DeadlineExceeded},
	} {
		ctx := cancelled
		if errors.Is(c.want, context.DeadlineExceeded) {
			ctx = expired
		}
		if err := c.run(ctx); !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", name, err, c.want)
		}
	}
	if lines := rec.errorLines(); len(lines) != 0 {
		t.Errorf("error-level lines for a client that went away = %v, want none", lines)
	}
}
