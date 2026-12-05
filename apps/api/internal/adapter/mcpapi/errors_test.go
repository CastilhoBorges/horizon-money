package mcpapi

import (
	"errors"
	"fmt"
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/logging"
)

func TestEveryDomainCodeHasAHint(t *testing.T) {
	t.Parallel()
	for _, e := range domain.Errors() {
		if hints[e.Code] == "" {
			t.Errorf("code %s has no hint", e.Code)
		}
	}
}

func TestRefusalOfAServerFailureCarriesOnlyTheRequestID(t *testing.T) {
	t.Parallel()
	ctx := logging.WithRequestID(t.Context(), "req-7")
	got := refusal(ctx, errors.New("pgx: connection refused at 10.0.0.5")).Error()
	if want := "internal: the server failed; try again later (request req-7)"; got != want {
		t.Errorf("refusal() = %q, want %q", got, want)
	}
}

func TestRefusalOfARuleIsItsCodeAndHint(t *testing.T) {
	t.Parallel()
	got := refusal(t.Context(), fmt.Errorf("load: %w", domain.ErrWorkspaceNotFound)).Error()
	if want := "workspace.not_found: " + hints["workspace.not_found"]; got != want {
		t.Errorf("refusal() = %q, want %q", got, want)
	}
}
