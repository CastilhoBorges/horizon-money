package mcpapi

import (
	"testing"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

func TestEveryDomainCodeHasAHint(t *testing.T) {
	t.Parallel()
	for _, e := range domain.Errors() {
		if hints[e.Code] == "" {
			t.Errorf("code %s has no hint", e.Code)
		}
	}
}
