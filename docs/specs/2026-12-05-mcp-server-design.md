# MCP server design (issue #14)

- **Date:** 2026-12-05
- **Status:** Approved
- **Closes:** #14, and #43 (the `openapi.json` fix of section 7.1)
- **Builds on:** `2026-11-27-product-and-backend-design.md` (§1, §6.6, §6.7, §6.8, §6.10),
  `2026-11-30-use-cases-and-http-api-design.md`, `2026-11-30-accounts-api-design.md`, ADR-0004, ADR-0017,
  ADR-0018, ADR-0020
- **Skills consulted:** superpowers:brainstorming, mcp-builder, golang-how-to, go-mcp-server-generator,
  tdd, documentation-and-adrs

## 1. Intent

The MCP connector is Horizon Money's main face (product spec §1). This work opens that door: `/mcp`, in
the same binary, so a person's own agent can log spending, edit series, read the balance table and close
a month by talking to it. The tools call the same use cases as HTTP, so both doors give the same numbers.

Until #13 brings OAuth, the door takes personal access tokens only. Claude Code, Cursor and scripts can
connect as soon as this merges; the Claude apps need #13.

## 2. Goals, non-goals, anti-goals

**Goals**
- `/mcp` over stateless Streamable HTTP with the official Go SDK (`github.com/modelcontextprotocol/go-sdk`
  v1.9.0), authenticated by a personal access token.
- One tool for every use case except authentication: 27 tools (section 6).
- Responses an agent can afford: the data as structured content, plus a compact text where the JSON
  would be large (section 7).
- Server instructions and three prompts: close my month, can I afford it, log today's spending (section 9).
- The agent asks when a request has more than one reasonable reading, and the server never picks for it
  (section 9.1).
- A parity test: every read view gives the same body through HTTP and MCP.

**Non-goals (owned elsewhere)**
- OAuth 2.1 and the `resource_metadata` challenge: #13.
- The transfer suggestion, the consolidated view and the currency list, which need rates: #15.
- `idempotency_key` on create tools: #16.
- The demo dataset and the MCP evaluations: #17.
- Password, sessions and personal access tokens over MCP. They stay on the account pages.
- The server asking the user directly (elicitation through multi round-trip, protocol 2026-07-28). The
  agent asks in the conversation instead, which every client supports. It can become an issue once the
  clients support it.
- MCP resources, stdio, server notifications and sessions.

**Anti-goals**
- HTTP and MCP giving different numbers for the same question.
- A business rule in a tool, or a number computed by a text renderer.
- The server picking a workspace, a series scope or a movement type the user did not give.
- A session cookie accepted on `/mcp`.
- An argument, amount or description in a log line; internal error text reaching the agent.
- A tool without a description, an output schema and annotations.

## 3. Decisions taken with the maintainer

1. **Coverage:** one tool per use case, except authentication (password, tokens, sessions).
2. **Agent context:** approach B (section 4).
3. **Ask, don't guess:** in the prompts, in the tool descriptions, and as a lock in the server (section 9.1).
4. **Close my month** shows the month's summary, then asks the user what to do next (section 9.2).
5. **`today` on the profile** (section 7.1), in HTTP and MCP alike. The two tests that compare the whole
   `/me` body change first to expect it (red), then the implementation follows (green).
6. **Test seams:** as in section 10.

## 4. Approaches considered (agent context)

MCP clients commonly hand the model a tool result's **text** content, not its structured content. The MCP
spec recommends that a tool with structured content also returns that JSON as text, and the SDK does it
when the tool sets no text. So
"structured content plus a short summary" (product spec §6.6) would leave the agent without the numbers:
the text is what costs context. The largest result is the balance table: the default three-month
horizon is about 92 rows of 13 fields, around 21 KB of JSON, most of it `"0.00"`.

| Approach | Trade-off |
|---|---|
| A. The HTTP DTOs, as JSON text | The DTOs move to a shared package and MCP returns them. Parity holds by construction and there is no new formatting code, but the agent pays about 6,000 tokens each time it reads the horizon. |
| **B. The HTTP DTOs as structured content, a compact text for the agent** (chosen) | Parity holds by construction: the structured content is the very DTO HTTP serializes. The text is a compact rendering of that DTO (section 7.2), about five times smaller for the balance table. The cost is one renderer per large response, each tested against a DTO and never computing a number. |
| C. MCP's own compact DTOs | A second mapping of every view, output schemas that drift from OpenAPI, parity resting on a test alone, and JSON still repeating every key on every row. |

## 5. The door

**Wiring.** A new adapter package builds one `*mcp.Server` (name `horizon-money`, title "Horizon
Money", the build version, the instructions of section 9.1, the tools and the prompts). It is served by
`mcp.NewStreamableHTTPHandler` with `Stateless: true` and `JSONResponse: true`: every POST is
independent and gets one JSON reply, with no session id and no event stream. `cmd` mounts it at `/mcp`
through `httpapi.Deps`, the way the pages are mounted, so it sits behind the request id, the access line
and the cross-origin protection like every other route.

**Authentication.** `/mcp` goes through the same `Authenticator` slot as `/api/v1` (ADR-0017), with an
authenticator that reads only `Authorization: Bearer hm_pat_…` through `Accounts.TokenCaller`. A session
cookie is ignored. A refusal is the usual 401 problem `auth.unauthenticated` with `WWW-Authenticate:
Bearer`. #13 adds OAuth access tokens to that authenticator and `resource_metadata` to the challenge.
The caller goes in the context, and each tool passes its user id to the use case.

The SDK's `auth.RequireBearerToken` is not used, because in v1.9.0 it:
- sends no challenge header for a missing token unless resource metadata is configured;
- refuses a token without an expiry, and personal access tokens have none;
- answers a verifier's infrastructure error with a 500 whose body is the error text.

If the slot's middleware is Huma-only today, the builder extracts the part both doors need rather than
writing a second copy.

**Logging.** Every tool call writes one line, `mcp.tool.served`, with the tool name, the outcome (`ok`,
the domain code, or `error`) and the duration. The request id and user id come from the context
(`internal/logging`). Prompt requests write `mcp.prompt.served`. Arguments and results are never logged.
The use cases keep logging their own `info` and `warn` lines.

## 6. Tools

Names carry the `horizon_` prefix. Hints: **R** `readOnlyHint`, **D** `destructiveHint`,
**I** `idempotentHint`. `openWorldHint` is false on every tool. A tool without R declares D explicitly,
true or false.

| Tool | Use case | Hints |
|---|---|---|
| `horizon_list_workspaces` | `Workspaces.List` (with `include_archived`) | R |
| `horizon_get_workspace` | `Workspaces.Get` | R |
| `horizon_create_workspace` | `Workspaces.Create` | |
| `horizon_update_workspace` | `Workspaces.Update` (archiving included) | I |
| `horizon_delete_workspace` | `Workspaces.Delete` | D, I |
| `horizon_get_forecast` | `Workspaces.Forecast` | R |
| `horizon_set_forecast` | `Workspaces.ReplaceForecast` (the whole set) | D, I |
| `horizon_list_tags` | `Tags.List` | R |
| `horizon_create_tag` | `Tags.Create` | |
| `horizon_create_movement` | `Movements.Create` (one-off, recurring, installments) | |
| `horizon_list_movements` | `Views.Movements` (range, type, tag, paginated) | R |
| `horizon_get_movement` | `Movements.Get` | R |
| `horizon_update_movement` | `Movements.Update` (`occurrence` and `scope` on a series) | I |
| `horizon_delete_movement` | `Movements.Delete` (`occurrence` and `scope` on a series) | D, I |
| `horizon_create_transfer` | `Transfers.Create` | |
| `horizon_get_transfer` | `Transfers.Get` | R |
| `horizon_delete_transfer` | `Transfers.Delete` | D, I |
| `horizon_check_day` | `CheckedDays.Set` | I |
| `horizon_uncheck_day` | `CheckedDays.Unset` | I |
| `horizon_get_month_table` | `Views.Month` (optional type filter) | R |
| `horizon_get_horizon` | `Views.Horizon` (default 3 months, at most 12) | R |
| `horizon_get_day` | `Views.Day` | R |
| `horizon_get_month_summary` | `Views.MonthSummary` | R |
| `horizon_get_year_summary` | `Views.YearSummary` | R |
| `horizon_get_tag_totals` | `Views.TagTotals` | R |
| `horizon_get_settings` | `Accounts.Me` | R |
| `horizon_update_settings` | `Accounts.UpdateSettings` (name, timezone, main currency, savings band) | I |

**Inputs.** Ids, dates (`YYYY-MM-DD`), months (`YYYY-MM`) and amounts (decimal text in the workspace's
currency) go in as strings and are parsed by the same domain parsers HTTP uses. Enums (`type`,
`frequency`, `scope`) are declared in the input schema. A field is required exactly when the use case
requires it; the server fills in no workspace, scope or type. The HTTP helpers that map inputs to use-case
inputs and do more than call a parser (such as `targetInput.target` and `movementChange`) move to the
shared package of section 7.1, so the two doors do not hold two copies.

**Descriptions** are short, in English, name the pt-BR terms in parentheses ("daily (diário)"), and say
when the agent must ask the user (section 9.1).

## 7. Responses

### 7.1 Shared DTOs

The HTTP response bodies and their mapping functions (`dayDTO`, `calculationsDTO`, `movementDTO`,
`lineDTO`, `workspaceDTO`, …) move from `httpapi` to a shared adapter package (proposed:
`internal/adapter/dto`) and become exported. `httpapi` wraps them in Huma's `Body`; each tool returns one
as its output. The structured content of a tool is therefore the same JSON the HTTP route sends.

- The HTTP responses do not change. `openapi.json` changes by the `today` field below and by one fix.
- A field's description is written once. The MCP output schema is built from the same source as the
  OpenAPI schema, never from a second set of tags.

**The fix.** Today four schemas in `openapi.json` leave out fields their responses carry:
`MonthSummaryBody`, `MonthSummaryOutputBody`, `TagSummaryRow` and `CreatedTokenBody`. Each embeds an
unexported struct (`calculationsBody`, `monthSummaryBody`, `tagTotalsBody`, `tokenBody`). Huma v2.41.0
skips unexported fields when it builds a schema, while `encoding/json` still sends them, and every schema
has `additionalProperties: false`. The SDK checks each tool result against its output schema, so with
these schemas the month summary, year summary and tag totals tools would fail on every call. The move
exports or flattens the embedded structs, and `CreatedTokenBody` is fixed the same way although no tool
returns it. The defect is #43, which this PR also closes.

**`today`.** The profile response gains `today`: the caller's current date in their timezone, from the
`Clock`. It is one DTO, so `GET` and `PATCH /api/v1/me`, `horizon_get_settings` and
`horizon_update_settings` all carry it. The product's "today" decides where the forecast starts, and an
agent's own clock or timezone may not match it.

### 7.2 Text content

| Response | Text |
|---|---|
| Month table, horizon | A header (currency, first and last date), then one line per day: date, end balance, status, and only the amounts that are not zero, by name; `checked` when the day is checked. |
| Year summary | One line per month (performance and its label, savings rate, cost of living, average daily), then the totals. |
| Movement list | One line per movement line: date, type, amount, description, movement id, `occurrence` when it is one, tag ids; then the next offset when there is one. |
| Tag totals | One line per tag with its non-zero totals, then the untagged totals. |
| Everything else | The DTO's JSON, which the SDK writes when the tool sets no text. |

- A renderer takes only the DTO and prints its strings as they are. It never adds, rounds or converts.
- Ids appear where the agent needs them to act, and nowhere else.
- The structured content is always the full DTO.

## 8. Errors

A refusal is a tool result with `isError`, whose text is `<code>: <hint>`. The hint says what to do next
in English: for example, `day.before_start_date: the day is before the workspace's start date; read it
with horizon_get_workspace and use a day on or after it`.

- **Hints:** one table keyed by code, in the MCP adapter. A unit test walks `domain.Errors()` and fails
  on a code without a hint, as the HTTP status table does.
- **Not found** (including another user's id): `<entity>.not_found`, with a hint to list and pick an id.
- **Malformed input** (`id.invalid`, `date.invalid`, `amount.invalid`, …): the same code as HTTP's 400.
- **A choice only the user can make** (a series edit without `occurrence` or `scope`): the hint says to
  ask the user, so an agent that skipped the description still comes back to ask.
- **Infrastructure failure:** `internal: the server failed; try again later`, with the request id. It is
  logged once at `error`, and no internal text leaves the server.
- **Protocol errors** (an unknown tool, arguments that fail the input schema): the SDK's own handling.

## 9. Instructions and prompts

### 9.1 Server instructions

Sent at initialization, in English:
- **What it is:** day-by-day balance forecasts per workspace, one currency each.
- **Formats:** amounts are decimal text in the workspace's currency; dates are `YYYY-MM-DD` in the
  user's timezone; `horizon_get_settings` gives today's date.
- **pt-BR terms:** entrada = income, saída = expense, diário = daily, economia = saving,
  cartão = card, previsão = forecast, dia conferido = checked day, parcela = part.
- **Ask, don't guess:**
  - which workspace, when the user has more than one and named none;
  - this, following or all, on every edit or delete of a series occurrence;
  - the movement type, when nothing in the request points to one (suggest one and confirm);
  - the date, when it could fall in this month or the next;
  - before deleting a workspace, a movement or a transfer.
- **Ids:** never invent one; list and pick.
- **Language:** answer in the user's language.

The tool descriptions repeat the rule that concerns them, and the error hints back it (section 8).

### 9.2 Prompts

Prompt texts are in English and tell the agent to answer in the user's language. Each prompt is a
script for the agent, built only from the tools above.

| Prompt | Arguments | The agent |
|---|---|---|
| Close my month | `month` (optional, `YYYY-MM`), `workspace` (optional) | Shows the month summary: performance, savings rate, cost of living, average daily against the forecast. Then asks what the user wants: review the past days with no daily spending logged, mark days as checked, or stop at the summary. It logs or checks only what the user confirms. |
| Can I afford it? | `amount`, `date` (optional), `workspace` (optional) | Reads the horizon from the date, and reports the lowest end balance and the first day that would turn low, negative or critical if the amount were spent on that date. It logs nothing. |
| Log today's spending | `workspace` (optional) | Asks for the spending, suggests the user's existing tags, confirms the type when unclear, creates the movements dated today, then shows today's end balance. |

An argument left out is asked for, under the rules of section 9.1.

## 10. Testing (strict TDD; seams agreed with the maintainer)

| Seam | Catches | Leaves out |
|---|---|---|
| Text renderers, unit, no Docker | each compact text from a DTO literal, against a known-good expected text: zero amounts hidden, ids where the agent acts, the next offset | the wire |
| Server definition, unit, no Docker | the 27 tool names; each has a description, input and output schemas and the hints of section 6; every domain code has a hint; the instructions and the three prompts with their arguments | behaviour |
| Tools through an SDK client over `httptest` on Postgres (`integration` tag), with the harness's fake authenticator | each tool end to end; another user's id → `not_found`; a malformed id → `id.invalid`, never a crash; a series edit without a scope → the error that says to ask; the result shapes; the §4.14 fixture's balances through MCP | the real token |
| Parity (integration) | every read view on the §4.14 fixture: the HTTP body equals the MCP structured content, and validates against its schema in `openapi.json` (the fix of section 7.1) | — |
| Authentication (integration, real authenticator) | a personal access token works; no token, a wrong one and a revoked one → 401 with `WWW-Authenticate: Bearer`; a session cookie alone → 401 | OAuth (#13) |
| Router unit, no Docker | `/mcp` answers 401 without a credential | — |
| Existing HTTP suites | the DTO move changes no HTTP behaviour: they pass unchanged, except the two that compare the whole `/me` body (`TestAuth_SessionCookieIdentifiesTheCaller`, `TestMe_EditsTheSettings`), which first expect `today` and go red, then green | — |

There are still no in-memory repositories. The only fake is the authenticator.

## 11. Docs

- **ADR-0023:** the MCP door. It records the shared DTOs with compact text (approach B), bearer-only
  access through the `Authenticator` slot until #13, "ask, don't guess" with the server as the lock,
  `today` on the profile, and elicitation left for later.
- **Product spec:** amendment notes in §6.6 (the tool list, the text content carrying the data, the
  prompts), the way the balance-scale spec amended it.
- **Architecture:**
  - a new `docs/architecture/mcp.md`;
  - `http-api.md` (the DTO package and `today` on `/me`);
  - the architecture README;
  - `GLOSSARY.md`, for any new term.
- **Devlog** entry, which names the `openapi.json` fix.
- **PR body:** what was reused (the use cases, `TokenCaller`, the `Authenticator` slot, the domain
  parsers, `domain.Errors()`), what was extracted (the DTOs and input mappers), `Closes #14` and
  `Closes #43`.

## 12. Left to the builder

- Package names (the MCP adapter, the DTO package) and how the DTOs are named once exported.
- Exact input field names, following the HTTP JSON names.
- How the output schemas reuse the OpenAPI descriptions, as long as each description is written once.
- The wording of descriptions, hints, instructions and prompt texts, within sections 8 and 9.
- Prompt names.
- Whether a response not named in section 7.2 earns a renderer.

Each one is recorded in the plan as it is made. Any that changes a public behaviour goes in the ADR.
