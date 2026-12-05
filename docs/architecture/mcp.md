# MCP server (`internal/adapter/mcpapi`)

The MCP door is how an agent talks to Horizon Money: the connector. It calls the same use cases as the
HTTP API ([`http-api.md`](http-api.md)) and returns the same DTOs. The design is
`docs/specs/2026-12-05-mcp-server-design.md`; the decisions are ADR-0004 and ADR-0023.

## Files

| Path | Holds |
|---|---|
| `internal/adapter/mcpapi/server.go` | `Deps`, `NewServer`, `Handler`, the generic `tool` and `add`, the `mcp.tool.served` line, the annotations |
| `internal/adapter/mcpapi/schema.go` | `schemaOf`: a tool's input or output schema built by Huma's registry, with enums added |
| `internal/adapter/mcpapi/inputs.go` | the tools' input structs, the shared params, and the enum values from domain constants |
| `internal/adapter/mcpapi/tools_*.go` | the tools of workspaces, forecast, tags and settings; movements, transfers and checked days; the read views |
| `internal/adapter/mcpapi/text.go` | the compact texts of the five large results |
| `internal/adapter/mcpapi/errors.go` | `refusal` and the hint of every domain code |
| `internal/adapter/mcpapi/prompts.go` | the server instructions and the three prompts |
| `internal/adapter/dto/` | the response bodies and request mappers both doors share; type names are the OpenAPI component names |
| `internal/adapter/httpapi/credentials.go` | `Bearer`, the door's authenticator |
| `internal/adapter/httpapi/auth.go` | `requireCaller`, which guards `/mcp`, and `CallerID`, which tools read the caller from |

## A call, end to end

1. `observe` gives the POST a request id, and `CrossOriginProtection` refuses a cross-origin browser
   write, as on every route.
2. `requireCaller` asks `MCPAuth` (`httpapi.Bearer` in `cmd`) who is calling. Without a valid personal
   access token it answers 401 `auth.unauthenticated` with `WWW-Authenticate: Bearer` and never reaches
   the SDK. The caller goes in the context, and the response is `Cache-Control: no-store`.
3. The SDK's stateless Streamable HTTP handler decodes the JSON-RPC call and checks the arguments
   against the tool's input schema: types, required fields, enums and defaults (`months` is 3).
4. The tool parses ids, dates and months with the domain's parsers, and calls **one** use case with the
   caller's id (`httpapi.CallerID`).
5. The result is a `dto` type: the SDK checks it against the output schema and sends it as structured
   content. A large result also gets its compact text; any other gets its JSON as text.
6. A refusal is a result with `isError` and the text `<code>: <hint>`; a server failure is `internal`
   with the request id. Either way the tool logs `mcp.tool.served` with the tool, the outcome (`ok`, the
   code, or `error`) and the duration, and never an argument or a result.

## Tools

The hints are `R` read-only, `D` destructive, `I` idempotent; `openWorldHint` is false on every tool.

| Area | Tools |
|---|---|
| Workspaces | `horizon_list_workspaces` R, `horizon_get_workspace` R, `horizon_create_workspace`, `horizon_update_workspace` I, `horizon_delete_workspace` DI |
| Forecast | `horizon_get_forecast` R, `horizon_set_forecast` DI |
| Tags | `horizon_list_tags` R, `horizon_create_tag` |
| Settings | `horizon_get_settings` R (with `today`), `horizon_update_settings` I |
| Movements | `horizon_create_movement`, `horizon_get_movement` R, `horizon_update_movement` I, `horizon_delete_movement` DI, `horizon_list_movements` R |
| Transfers | `horizon_create_transfer`, `horizon_get_transfer` R, `horizon_delete_transfer` DI |
| Checked days | `horizon_check_day` I, `horizon_uncheck_day` I |
| Read views | `horizon_get_month_table` R, `horizon_get_horizon` R, `horizon_get_day` R, `horizon_get_month_summary` R, `horizon_get_year_summary` R, `horizon_get_tag_totals` R |

A write with nothing to return answers `{"ok": true}`. An occurrence of a series is addressed as in
HTTP: the movement id, `occurrence` and `scope`.

**Schemas.** `schemaOf` asks a Huma registry for the Go type's schema, the same one `openapi.json`
publishes, and converts it to the SDK's JSON Schema with its `$defs`. Enums for the movement type,
frequency, scope and tag color are added to the input schemas only (ADR-0023).

**Compact texts.** The month table and the horizon have one line per day: the date, end balance, status,
the non-zero amounts by name, and `checked`. The movement list has one line per movement line with the
ids an edit needs, then the next offset. The year summary has one line per month, then the year. The tag
totals have one line per tag, then the untagged. A renderer prints the DTO's strings as they are and
tells zero by its digits; it never adds, rounds or converts.

## Instructions and prompts

The instructions (sent at initialization) give the formats, the pt-BR terms and the rule to ask rather
than guess: the workspace when there are several, the scope of every series edit, the type when nothing
points to one, an ambiguous date, and before any delete. Ids are never invented.

| Prompt | Arguments | Script |
|---|---|---|
| `close_month` | `month`, `workspace` (both optional) | Show the month summary, then ask what to do next |
| `can_i_afford` | `amount`; `date`, `workspace` optional | Read the horizon and report the lowest balance and the first day that would turn low, negative or critical; log nothing |
| `log_spending` | `workspace` (optional) | Ask for the spending, suggest tags, confirm the type, log it dated today, show today's end balance |

Every prompt ends with the shared rules and "answer in the user's language".

## Tests

| Suite | Where | Needs |
|---|---|---|
| Unit | `mcpapi/server_test.go`: the 27 tools with their schemas and hints, the prompts, the instructions; `errors_test.go`: a hint for every code, the refusal texts; `text_test.go`: each compact text against a known-good text | nothing |
| Unit | `httpapi/router_test.go`: `/mcp` refuses a request without a caller, and passes the caller on | nothing |
| Integration | `httpapi/mcp_test.go` with `mcp_harness_test.go`: every tool through the SDK's client over `httptest`, the refusals, the log line, the compact texts, and the real `Bearer` (token, none, unknown, revoked, cookie) | `TEST_DATABASE_URL` |
| Integration | `httpapi/parity_test.go`: every read view of the §4.14 fixture, the HTTP body equal to the MCP structured content | `TEST_DATABASE_URL` |
| Integration | `cmd/horizon-money`: `serve` mounts the door | `TEST_DATABASE_URL` |
