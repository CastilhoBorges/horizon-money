// Command horizon-money runs the Horizon Money server and its admin commands.
//
// Usage:
//
//	horizon-money [serve]         migrate the database, then start the HTTP + MCP server (default)
//	horizon-money migrate         apply pending database migrations and exit
//	horizon-money healthcheck     exit 0 when the local server answers /healthz
//	horizon-money openapi <file>  write the HTTP API's OpenAPI document to file
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // users' timezones resolve in any image, distroless included

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/config"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

const shutdownTimeout = 15 * time.Second

func main() {
	if err := runWithSignals(); err != nil {
		fmt.Fprintln(os.Stderr, "horizon-money:", err)
		os.Exit(1)
	}
}

// runWithSignals stops the process cleanly on SIGINT or SIGTERM.
func runWithSignals() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return run(ctx, os.Args[1:], os.Getenv, os.Stdout)
}

// run dispatches the subcommand. It takes its dependencies as arguments so tests can drive it.
func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	command := "serve"
	if len(args) > 0 {
		command = args[0]
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	switch command {
	case "serve":
		return serve(ctx, cfg, stdout)
	case "migrate":
		return migrate(ctx, cfg, stdout)
	case "healthcheck":
		return healthcheck(ctx, cfg)
	case "openapi":
		return writeOpenAPI(args[1:])
	default:
		return fmt.Errorf("unknown command %q (want serve, migrate, healthcheck or openapi)", command)
	}
}

func newLogger(cfg config.Config, stdout io.Writer) *slog.Logger {
	return slog.New(logging.NewHandler(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))
}

// systemClock is the wall clock behind the Clock port.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// writeOpenAPI writes the OpenAPI document to the file named in args. pnpm gen and CI run it, so the
// committed apps/api/openapi.json stays in step with the code.
func writeOpenAPI(args []string) error {
	if len(args) != 1 {
		return errors.New("openapi takes the file to write, e.g. horizon-money openapi openapi.json")
	}
	doc, err := httpapi.OpenAPI()
	if err != nil {
		return err
	}
	if err := os.WriteFile(args[0], doc, 0o600); err != nil { //nolint:gosec // the operator names the file on the command line
		return fmt.Errorf("write the OpenAPI document: %w", err)
	}
	return nil
}

// openDatabase connects to DATABASE_URL, which serve and migrate require.
func openDatabase(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	return postgres.Connect(ctx, cfg.DatabaseURL)
}

// migrate applies the pending migrations and exits.
func migrate(ctx context.Context, cfg config.Config, stdout io.Writer) error {
	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}
	newLogger(cfg, stdout).Info("db.migrate.applied")
	return nil
}

func serve(ctx context.Context, cfg config.Config, stdout io.Writer) error {
	logger := newLogger(cfg, stdout)

	// The server never runs on a half-migrated schema: a migration failure stops it here.
	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}
	logger.Info("db.migrate.applied")

	services := app.New(postgres.NewStore(pool, logger), systemClock{}, logger, app.AccountsConfig{
		Passwords:     argon2id.New(argon2id.Default, argon2id.DefaultSlots),
		Limiter:       ratelimit.New(time.Now, ratelimit.DefaultMaxKeys),
		SignUpEnabled: cfg.SignUpEnabled,
	})
	server := &http.Server{
		Addr: net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler: httpapi.NewRouter(httpapi.Deps{
			Logger: logger,
			Auth:   httpapi.Credentials{Accounts: services.Accounts, Cookie: httpapi.SessionCookie{Secure: cfg.CookieSecure}},
			App:    services,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("server.serve.started", "port", cfg.Port)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("server stopped: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("server stopped: %w", err)
	}
	logger.Info("server.serve.stopped")
	return nil
}

// healthcheck lets container runtimes probe the server without curl in the image.
func healthcheck(ctx context.Context, cfg config.Config) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	url := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port)) + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build healthcheck request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
}
