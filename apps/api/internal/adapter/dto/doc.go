// Package dto holds what the doors send and take: the response bodies with the functions that map use-case
// results to them, and the request bodies with the functions that map them to use-case inputs. HTTP and
// MCP share them, so both doors return the same JSON for the same question (ADR-0023).
//
// The type names are the names of the OpenAPI components, which Huma derives from them, so renaming a type
// renames a component of the public document. Every field carries the tags both doors read: json for the
// wire, and Huma's doc, format and example for the schemas, written once.
package dto
