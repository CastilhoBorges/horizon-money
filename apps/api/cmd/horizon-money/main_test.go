package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/httpapi"
)

func freePort(t *testing.T) int {
	t.Helper()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = l.Close() }()
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address %v is not TCP", l.Addr())
	}
	return addr.Port
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	err := run(context.Background(), []string{"bogus"}, func(string) string { return "" }, &out)
	if err == nil {
		t.Fatal("run(bogus) error = nil, want an error")
	}
}

func TestRunRequiresDatabaseURL(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"serve", "migrate"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			port := strconv.Itoa(freePort(t))
			getenv := func(key string) string {
				if key == "PORT" {
					return port
				}
				return ""
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			err := run(ctx, []string{command}, getenv, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
				t.Fatalf("run(%s) without DATABASE_URL error = %v, want one naming DATABASE_URL", command, err)
			}
		})
	}
}

func TestHealthcheckFailsWhenNothingListens(t *testing.T) {
	t.Parallel()

	port := strconv.Itoa(freePort(t))
	getenv := func(key string) string {
		if key == "PORT" {
			return port
		}
		return ""
	}
	if err := run(context.Background(), []string{"healthcheck"}, getenv, &bytes.Buffer{}); err == nil {
		t.Fatal("healthcheck error = nil with no server, want an error")
	}
}

func TestRunOpenAPIWritesTheDocument(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "openapi.json")
	// No configuration at all: the document needs neither a database nor a port.
	if err := run(context.Background(), []string{"openapi", path}, func(string) string { return "" }, &bytes.Buffer{}); err != nil {
		t.Fatalf("run(openapi) error = %v", err)
	}
	got, err := os.ReadFile(path) //nolint:gosec // the test's own temporary file
	if err != nil {
		t.Fatalf("read the written document: %v", err)
	}
	want, err := httpapi.OpenAPI()
	if err != nil {
		t.Fatalf("OpenAPI() error = %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Error("the written document differs from httpapi.OpenAPI()")
	}
}

func TestRunOpenAPINeedsAPath(t *testing.T) {
	t.Parallel()

	if err := run(context.Background(), []string{"openapi"}, func(string) string { return "" }, &bytes.Buffer{}); err == nil {
		t.Fatal("run(openapi) without a path error = nil, want an error")
	}
}

// The users command and its one subcommand, as the operator types them.
const cmdUsers, cmdResetPassword = "users", "reset-password"

func TestRunUsersNeedsAKnownSubcommandAndAnEmail(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{cmdUsers},
		{cmdUsers, cmdResetPassword},
		{cmdUsers, "delete", "ana@example.test"},
		{cmdUsers, cmdResetPassword, "ana@example.test", "extra"},
	} {
		err := run(context.Background(), args, func(string) string { return "" }, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "users reset-password <email>") {
			t.Errorf("run(%v) error = %v, want the usage", args, err)
		}
	}
}

func TestVersionOfTheBuild(t *testing.T) {
	t.Parallel()
	checkout := func(settings ...debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: settings}
	}
	for name, tc := range map[string]struct {
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		"a module version":       {&debug.BuildInfo{Main: debug.Module{Version: "v1.4.0"}}, true, "v1.4.0"},
		"a checkout":             {checkout(debug.BuildSetting{Key: "vcs.revision", Value: "5990e8e1d2c3"}), true, "5990e8e1d2c3"},
		"a checkout without vcs": {checkout(), true, "dev"},
		"no build info":          {nil, false, "dev"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := versionOf(tc.info, tc.ok); got != tc.want {
				t.Errorf("versionOf() = %q, want %q", got, tc.want)
			}
		})
	}
}
