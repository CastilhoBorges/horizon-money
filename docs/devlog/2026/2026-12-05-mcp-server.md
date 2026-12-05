# MCP server

**Date:** 2026-12-05

## What happened

- Designed #14 with the maintainer: `docs/specs/2026-12-05-mcp-server-design.md`, decided in ADR-0023.
- **The door.** `internal/adapter/mcpapi` serves 27 tools and three prompts at `/mcp` on the official Go
  SDK (v1.9.0), stateless with JSON replies, mounted through `httpapi.Deps`.
  - Only a personal access token opens it, through the new `httpapi.Bearer`.
  - Every call logs one `mcp.tool.served` line with the tool and the outcome, never its data.
- **Shared DTOs.** The HTTP response bodies and request mappers moved to `internal/adapter/dto`. A tool's
  structured content is the body HTTP sends, and the parity test now compares the two on every read view.
  The schemas are built by Huma's registry from the same types.
- **Compact texts.** The month table, the horizon, the movement list, the year summary and the tag
  totals read as one line per row with the zero amounts left out, about five times smaller than their
  JSON.
- **Ask, don't guess.** The instructions, the descriptions and the refusal hints all tell the agent to
  ask: which workspace, which occurrences a series edit reaches, which type, and before a delete.
- **`today`.** `GET`/`PATCH /me` and the settings tools now carry the caller's date in their timezone.
- **The OpenAPI fix (#43).** Four schemas left out the fields of embedded DTOs: `MonthSummaryBody`,
  `MonthSummaryOutputBody`, `TagSummaryRow` and `CreatedTokenBody`. The embedded structs are now
  exported. A unit test checks every schema against its Go type, and the parity test validates every
  read view's body against its schema.

## Learned

- Huma merges only exported embedded structs into a schema, while `encoding/json` sends unexported ones
  too, and every schema forbids additional properties. The SDK checks each result against its output
  schema, so the defect would have failed three tools on every call. It surfaced while designing the
  output schemas, not in a test: no test compared a body with its schema until then.
- Moving anonymous nested structs to another package renamed their OpenAPI components. Named types
  (`RepetitionStruct`, `BalanceScaleStruct`) kept `openapi.json` unchanged.
- MCP clients mostly hand the model a result's text. A "short summary" next to the structured content
  would have left the agent without the numbers.
- In stateless mode the SDK runs a tool with the HTTP request's context, so the caller put there by the
  authenticator reaches the tool without the SDK's own auth.
- The SDK's DNS-rebinding guard refuses a reverse proxy on the same machine. A door that takes only a
  bearer token gains nothing from it, so it is off.
