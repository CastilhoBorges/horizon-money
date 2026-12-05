// Command horizon-money runs the Horizon Money server and its admin commands.
//
// Usage:
//
//	horizon-money [serve]                       migrate the database, then start the HTTP + MCP server (default)
//	horizon-money migrate                       apply pending database migrations and exit
//	horizon-money healthcheck                   exit 0 when the local server answers /healthz
//	horizon-money openapi <file>                write the HTTP API's OpenAPI document to file
//	horizon-money users reset-password <email>  give an account a new password and end its sessions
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
	"runtime/debug"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // users' timezones resolve in any image, distroless included

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/mcpapi"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/web"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/config"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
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
	case "users":
		return users(ctx, cfg, args[1:], stdout)
	default:
		return fmt.Errorf("unknown command %q (want serve, migrate, healthcheck, openapi or users)", command)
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

	services := newServices(pool, cfg, logger)
	cookie := httpapi.SessionCookie{Secure: cfg.CookieSecure}
	pages, err := web.New(web.Deps{
		Logger:         logger,
		Accounts:       services.Accounts,
		Workspaces:     services.Workspaces,
		Cookie:         cookie,
		TrustedProxies: cfg.TrustedProxies,
		BaseURL:        cfg.AppBaseURL,
		SignUpEnabled:  cfg.SignUpEnabled,
	})
	if err != nil {
		return fmt.Errorf("prepare the account pages: %w", err)
	}
	server := &http.Server{
		Addr: net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler: httpapi.NewRouter(httpapi.Deps{
			Logger: logger,
			Auth:   httpapi.Credentials{Accounts: services.Accounts, Cookie: cookie},
			App:    services,
			Pages:  pages.Register,
			MCP: mcpapi.Handler(mcpapi.NewServer(mcpapi.Deps{
				App: services, Logger: logger, Version: buildVersion(), Caller: httpapi.CallerID,
			})),
			MCPAuth: httpapi.Bearer{Accounts: services.Accounts},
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

// newServices builds the use cases over the database with the production adapters.
func newServices(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger) app.Services {
	return app.New(postgres.NewStore(pool, logger), systemClock{}, logger, app.AccountsConfig{
		Passwords:     argon2id.New(argon2id.Default, argon2id.DefaultSlots),
		Limiter:       ratelimit.New(time.Now, ratelimit.DefaultMaxKeys),
		SignUpEnabled: cfg.SignUpEnabled,
	})
}

// users runs the account commands of whoever hosts the install. Only reset-password exists: it gives
// an account a new random password, printed once on stdout, and ends its sessions. Its logs go to
// stderr, so stdout carries only that.
func users(ctx context.Context, cfg config.Config, args []string, stdout io.Writer) error {
	if len(args) != 2 || args[0] != "reset-password" {
		return errors.New("usage: horizon-money users reset-password <email>")
	}
	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	password, err := newServices(pool, cfg, newLogger(cfg, os.Stderr)).Accounts.ResetPassword(ctx, args[1])
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return errors.New("no account with that email")
	case errors.Is(err, domain.ErrEmailInvalid):
		return errors.New("that is not an email address")
	case err != nil:
		return fmt.Errorf("reset the password: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "The password was reset. The new password is:\n\n    %s\n\n"+
		"Sign in with it. Every session of this account has ended; its personal access tokens still work.\n", password)
	return err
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

// buildVersion is the version the server announces to MCP clients.
func buildVersion() string { return versionOf(debug.ReadBuildInfo()) }

// versionOf is the module's version, or the commit of a build from a checkout, or "dev".
func versionOf(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && s.Value != "" {
			return s.Value
		}
	}
	return "dev"
}
