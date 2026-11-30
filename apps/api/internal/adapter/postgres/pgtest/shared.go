//go:build integration

package pgtest

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
)

// Shared is one migrated throwaway database a whole test package shares. Tests isolate their data by
// creating their own users, so they run in parallel without truncating anything. Declare one per package
// and call Close from TestMain.
type Shared struct {
	once sync.Once
	pool *pgxpool.Pool
	drop func(context.Context) error
	err  error
}

// Pool creates and migrates the database on first use and returns its pool. It skips the test when
// TEST_DATABASE_URL is unset.
func (s *Shared) Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := AdminURL()
	if admin == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	s.once.Do(func() {
		ctx := context.Background()
		var dbURL string
		if dbURL, s.drop, s.err = Create(ctx, admin); s.err != nil {
			return
		}
		if s.pool, s.err = postgres.Connect(ctx, dbURL); s.err != nil {
			return
		}
		s.err = postgres.Migrate(ctx, s.pool)
	})
	if s.err != nil {
		t.Fatalf("shared test database: %v", s.err)
	}
	return s.pool
}

// Close closes the pool and drops the database, if a test made one.
func (s *Shared) Close(ctx context.Context) error {
	if s.pool != nil {
		s.pool.Close()
	}
	if s.drop != nil {
		return s.drop(ctx)
	}
	return nil
}
