package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

func TestHandlerAddsTheRequestIdentityOnce(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	// Wrapped twice, as when a door wraps a logger the process already wrapped.
	logger := slog.New(logging.NewHandler(logging.NewHandler(slog.NewJSONHandler(&out, nil))))
	ctx := logging.WithUserID(logging.WithRequestID(context.Background(), "req-1"), "user-1")
	logger.InfoContext(ctx, "workspaces.create.created", "workspace_id", "w-1")

	var line map[string]any
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("log line %q is not one JSON object: %v", out.String(), err)
	}
	if line["request_id"] != "req-1" || line["user_id"] != "user-1" || line["workspace_id"] != "w-1" {
		t.Errorf("line = %v, want request_id, user_id and workspace_id", line)
	}
	if n := bytes.Count(out.Bytes(), []byte(`"request_id"`)); n != 1 {
		t.Errorf("request_id appears %d times, want 1: %s", n, out.String())
	}
}

func TestHandlerWithoutARequest(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	record := slog.NewRecord(time.Time{}, slog.LevelInfo, "server.serve.started", 0)
	if err := logging.NewHandler(slog.NewJSONHandler(&out, nil)).Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if bytes.Contains(out.Bytes(), []byte("request_id")) || bytes.Contains(out.Bytes(), []byte("user_id")) {
		t.Errorf("line = %s, want no request identity", out.String())
	}
}
