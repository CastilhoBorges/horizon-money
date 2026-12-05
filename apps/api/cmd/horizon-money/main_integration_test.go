//go:build integration

package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/argon2id"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/postgres/pgtest"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/ratelimit"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
)

func TestMigrateCommandAppliesTheSchema(t *testing.T) {
	t.Parallel()

	dbURL := pgtest.New(t)
	getenv := func(key string) string {
		if key == "DATABASE_URL" {
			return dbURL
		}
		return ""
	}
	if err := run(context.Background(), []string{"migrate"}, getenv, &bytes.Buffer{}); err != nil {
		t.Fatalf("run(migrate) error = %v", err)
	}

	conn, err := pgx.Connect(t.Context(), dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(t.Context())) }()
	var users int
	if err := conn.QueryRow(t.Context(), "select count(*) from users").Scan(&users); err != nil {
		t.Fatalf("the users table is missing after migrate: %v", err)
	}
}

// TestServeAnswersHealthcheckAndStopsOnCancel moved here from the unit suite when serve started to need a
// database (persistence spec, Decision 3). serve migrates before it listens.
func TestServeAnswersHealthcheckAndStopsOnCancel(t *testing.T) {
	t.Parallel()

	port := strconv.Itoa(freePort(t))
	dbURL := pgtest.New(t)
	getenv := func(key string) string {
		switch key {
		case "PORT":
			return port
		case "DATABASE_URL":
			return dbURL
		}
		return ""
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var logs bytes.Buffer
	go func() { done <- run(ctx, []string{"serve"}, getenv, &logs) }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		err := run(context.Background(), []string{"healthcheck"}, getenv, &bytes.Buffer{})
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("healthcheck never succeeded: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	expectMCPDoor(t, port)

	conn, err := pgx.Connect(t.Context(), dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	var users int
	if err := conn.QueryRow(t.Context(), "select count(*) from users").Scan(&users); err != nil {
		t.Errorf("serve answered before migrating: %v", err)
	}
	_ = conn.Close(context.WithoutCancel(t.Context()))

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v after cancel, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop after cancel")
	}
}

func TestUsersResetPasswordPrintsAPasswordThatSignsIn(t *testing.T) {
	t.Parallel()

	dbURL := pgtest.New(t)
	getenv := func(key string) string {
		if key == "DATABASE_URL" {
			return dbURL
		}
		return ""
	}
	if err := run(context.Background(), []string{"migrate"}, getenv, &bytes.Buffer{}); err != nil {
		t.Fatalf("run(migrate) error = %v", err)
	}
	pool, err := postgres.Connect(t.Context(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	logger := slog.New(slog.DiscardHandler)
	accounts := app.New(postgres.NewStore(pool, logger), systemClock{}, logger, app.AccountsConfig{
		Passwords:     argon2id.New(argon2id.Params{Memory: 64, Time: 1, Threads: 1}, 1),
		Limiter:       ratelimit.New(time.Now, ratelimit.DefaultMaxKeys),
		SignUpEnabled: true,
	}).Accounts
	const email = "ana@example.test"
	in, err := accounts.SignUp(t.Context(), app.SignUpInput{
		Email: email, DisplayName: "Ana", Password: "correct horse battery staple", ClientIP: netip.MustParseAddr("192.0.2.1"),
	})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := run(context.Background(), []string{cmdUsers, cmdResetPassword, "ANA@example.test"}, getenv, &out); err != nil {
		t.Fatalf("run(users reset-password) error = %v", err)
	}
	m := regexp.MustCompile(`(?m)^    (\S+)$`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("stdout = %q, want the new password on a line of its own", out.String())
	}
	if strings.Contains(out.String(), `"msg"`) {
		t.Errorf("stdout carries a log line: %q", out.String())
	}

	if _, err := accounts.LogIn(t.Context(), app.LogInInput{Email: email, Password: m[1], ClientIP: netip.MustParseAddr("192.0.2.1")}); err != nil {
		t.Errorf("the printed password does not sign in: %v", err)
	}
	if _, err := accounts.SessionCaller(t.Context(), in.SessionToken); !errors.Is(err, app.ErrUnauthenticated) {
		t.Errorf("the old session: %v, want it ended", err)
	}

	err = run(context.Background(), []string{cmdUsers, cmdResetPassword, "nobody@example.test"}, getenv, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no account with that email") {
		t.Errorf("an unknown email: %v, want \"no account with that email\"", err)
	}
}

// expectMCPDoor checks that the server mounts the MCP door: a request without a token is refused with a
// Bearer challenge, where a server without the door answers 404.
func expectMCPDoor(t *testing.T, port string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1:"+port+"/mcp", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /mcp: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || !strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("POST /mcp without a token: %d, want 401 with a Bearer challenge from the MCP door", res.StatusCode)
	}
}
