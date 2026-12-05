package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"
)

// TestOpenAPISchemasDocumentEveryField checks that every schema in the OpenAPI document lists each field
// its Go type sends. Huma skips the fields of an unexported embedded struct while encoding/json sends
// them, and every schema refuses additional properties, so such a field would break the document (#43)
// and every MCP output schema built from it.
func TestOpenAPISchemasDocumentEveryField(t *testing.T) {
	t.Parallel()

	registry := newAPI(http.NewServeMux(), Deps{Auth: NoAccounts{}}).OpenAPI().Components.Schemas
	for name, schema := range registry.Map() {
		typ := registry.TypeFromRef("#/components/schemas/" + name)
		if typ == nil || typ.Kind() != reflect.Struct {
			continue
		}
		raw, err := json.Marshal(reflect.New(typ).Elem().Interface())
		if err != nil {
			t.Fatalf("%s: marshal a zero value: %v", name, err)
		}
		var sent map[string]any
		if err := json.Unmarshal(raw, &sent); err != nil {
			t.Fatalf("%s: decode %s: %v", name, raw, err)
		}
		var missing []string
		for field := range sent {
			if _, ok := schema.Properties[field]; !ok {
				missing = append(missing, field)
			}
		}
		slices.Sort(missing)
		if len(missing) > 0 {
			t.Errorf("schema %s leaves out %v", name, missing)
		}
	}
}
