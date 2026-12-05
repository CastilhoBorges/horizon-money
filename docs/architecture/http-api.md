# Use cases and HTTP API (`internal/app`, `internal/adapter/httpapi`)

The use cases are what HTTP and MCP can ask of Horizon Money, and the HTTP API is one door onto them; the
MCP door ([`mcp.md`](mcp.md)) is the other, and returns the same DTOs. The design is
`docs/specs/2026-11-30-use-cases-and-http-api-design.md`; the decisions are ADR-0017 (the caller's
identity), ADR-0018 (HTTP conventions) and ADR-0019 (series edits and currency changes). Accounts and the
authenticator are in [`accounts.md`](accounts.md) (ADR-0020, ADR-0021).

## Files

| Path | Holds |
|---|---|
| `internal/app/app.go` | `Services` (one service per aggregate), `New`, and what they share: `today`, `finish`, `notFound` |
| `internal/app/<aggregate>.go` | workspaces (with the forecast), tags, movements, transfers, checked days and the read views |
| `internal/adapter/httpapi/router.go` | `NewRouter`, `OpenAPI`, the Huma configuration, `operation` and `withID` |
| `internal/adapter/httpapi/auth.go` | the `Authenticator` slot, `Caller`, `NoAccounts`, the middleware that runs it, and `requireCaller` for a mounted door such as `/mcp` |
| `internal/adapter/httpapi/credentials.go` | `Credentials`, the production authenticator, `Bearer` (a token only, for `/mcp`), and `SessionCookie` |
| `internal/adapter/httpapi/clientip.go` | `ClientIP`, the client's address behind trusted proxies |
| `internal/adapter/httpapi/problem.go` | `Problem` (RFC 9457), the status of each code, Huma's own errors as problems |
| `internal/adapter/httpapi/observe.go` | the request id and the one access line per request |
| `internal/adapter/httpapi/<aggregate>.go` | the operations of each aggregate, with their Huma input and output wrappers |
| `internal/adapter/dto/` | the response bodies and request mappers HTTP and MCP share; a type's name is its OpenAPI component name |
| `internal/logging/` | the request id and user id carried in the context onto every log line |
| `openapi.json` | the generated OpenAPI 3.1 document, committed and checked in CI |

## A request, end to end

1. `observe` gives the request an id: a well-formed `X-Request-Id` is kept, and anything else is
   replaced. The id is put in the context and returned.
2. `CrossOriginProtection` refuses a cross-origin browser write with 403 `request.cross_origin`.
3. Huma routes it. On an `/api/v1` operation, the auth middleware asks the `Authenticator` who is calling.
   A refusal is a 401, and a token on a session-only operation is a 403; the caller goes in the context.
4. The handler parses ids and dates with the domain's parsers, then calls **one** use case with the
   caller's id. Amounts go in as decimal text.
5. The use case:
   - validates with `internal/domain`;
   - loads what it names, scoped to the caller, so another user's id is `<entity>.not_found`;
   - applies the product rules;
   - writes through the ports, in one `Store.InTx` when several rows change;
   - logs `info` on success and `warn` with the code on a refusal.
6. The handler maps the result to a DTO, or the error to a problem (`problemFrom`).
7. `observe` logs `http.request.served` with the method, route pattern, status, duration and ids.

## Operations (`/api/v1`)

| Resource | Operations |
|---|---|
| Workspaces | `GET`/`POST /workspaces`, `GET`/`PATCH`/`DELETE /workspaces/{id}` (archive with `PATCH`) |
| Forecast | `GET`/`PUT /workspaces/{id}/forecast` (the categories, replaced whole) |
| Tags | `GET`/`POST /tags` |
| Movements | `POST`/`GET /workspaces/{id}/movements` (create, list a date range), `GET`/`PATCH`/`DELETE /movements/{id}` |
| Transfers | `POST /transfers`, `GET`/`DELETE /transfers/{id}` |
| Checked days | `PUT`/`DELETE /workspaces/{id}/days/{date}/check` |
| Read views | `/workspaces/{id}/days?month=`, `/days/{date}`, `/horizon`, `/months/{month}`, `/years/{year}`, `/tags-summary?month=` |
| Me | `GET`/`PATCH /me` (profile, settings and `today`), `PUT /me/password`, `GET`/`POST /me/tokens`, `DELETE /me/tokens/{id}`; password and tokens take a session only |

`/healthz`, `/api/openapi.json` and `/api/docs` need no caller. `/mcp` is the MCP door
([`mcp.md`](mcp.md)).

**Me.** The profile carries `today`, the caller's date in their timezone from the `Clock`: the day the
forecast counts from, which an agent's own clock may not match.

**Read views.** They build the workspace's ledger once per request (`Views.loadLedger`) and never return a
day before D0. A `type` filter keeps only that type's total in each row, and the end balances stay
whole. In the day detail it also filters the movement lines, while transfers always show. A summary
with no income has `savings_rate` and `savings_band` as `null`, and `average_daily` is `null` while no
day has elapsed.

**Series.** An occurrence of a series is addressed by the movement id **and** the date the series
produced (`occurrence`). The movement list returns both on every line. `PATCH` and `DELETE` on a series
need `?occurrence=YYYY-MM-DD&scope=this|following|all`. `domain.SeriesGroup` plans the change and the
use case writes the plan in one transaction (ADR-0019).

## Rules that live in the use cases

- **Workspace.**
  - D0 moves later only while no one-off movement or transfer would fall before it; the 409 lists them.
  - The currency changes only while there is no data, and then every stored amount keeps its written
    number (ADR-0019).
- **Movement.** A one-off before D0 is refused, while a series may start before it. Tag ids must be the
  caller's.
- **Transfer.** Both workspaces are the caller's and differ. Each amount is parsed in its own workspace's
  currency, and the received amount may be left out when the currencies match. A date before either D0
  is refused.
- **Checked day.** A day before D0 is refused.

## Tests

| Suite | Where | Needs |
|---|---|---|
| Unit | `api_test.go`: every operation needs a caller, statuses per code, request ids, the access line, a stable OpenAPI document | nothing |
| Integration | `<aggregate>_test.go` with `harness_test.go`: the use cases through `httptest`, another user's ids, exact DTO fields, the §4.14 fixture | `TEST_DATABASE_URL` |

The harness uses a fixed clock and an authenticator whose token is the user id; the account tests use the
real one (`accounts.md`). `pgtest.Shared` gives the
package one migrated database. Only the authenticator is fake: there are no in-memory repositories.
