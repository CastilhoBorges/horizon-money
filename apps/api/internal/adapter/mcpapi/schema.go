package mcpapi

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/jsonschema-go/jsonschema"
)

// enum declares the values of one property: of the root object when def is empty, else of the definition
// named def.
type enum struct {
	def, property string
	values        []string
}

// schemaOf is the JSON Schema of a tool's input or output. Huma builds it from the struct tags the
// OpenAPI document is built from (doc, format, example, omitempty), so a field is described once, and the
// definitions it refers to travel in $defs. The enums add the values of properties the domain checks,
// which the HTTP schemas leave to the domain's own refusal.
func schemaOf[T any](enums ...enum) *jsonschema.Schema {
	t := reflect.TypeFor[T]()
	registry := huma.NewMapRegistry("#/$defs/", huma.DefaultSchemaNamer)
	root := convert(registry.Schema(t, false, ""))
	self := huma.DefaultSchemaNamer(t, "") // the registry keeps the root too; it is the schema itself
	for name, def := range registry.Map() {
		if name == self {
			continue
		}
		if root.Defs == nil {
			root.Defs = map[string]*jsonschema.Schema{}
		}
		root.Defs[name] = convert(def)
	}
	for _, e := range enums {
		owner := root
		if e.def != "" {
			owner = root.Defs[e.def]
		}
		prop := owner.Properties[e.property]
		if prop == nil {
			panic(fmt.Sprintf("mcpapi: %T has no property %s.%s", *new(T), e.def, e.property))
		}
		prop.Enum = make([]any, 0, len(e.values))
		for _, v := range e.values {
			prop.Enum = append(prop.Enum, v)
		}
	}
	return root
}

// convert turns a Huma schema into the SDK's, through its JSON.
func convert(s *huma.Schema) *jsonschema.Schema {
	raw, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Sprintf("mcpapi: marshal a schema: %v", err))
	}
	var out jsonschema.Schema
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(fmt.Sprintf("mcpapi: read a schema: %v", err))
	}
	return &out
}
