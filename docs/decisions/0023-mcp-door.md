# ADR-0023: The MCP door: shared DTOs with a compact text, a bearer token only, and "ask, don't guess"

## Status
Accepted

## Date
2026-12-05

## Context
ADR-0004 puts the MCP server in the API binary at `/mcp`, over stateless Streamable HTTP, with tools that
call the same use cases as HTTP. The product spec (§6.6) asks for structured content "plus a short text
summary", compact responses and actionable errors. Agent clients mostly hand the model a result's
**text**, not its structured content, so a short summary would leave the agent without the numbers. Some
requests have several valid readings: which workspace, or which occurrences of a series an edit
reaches. A wrong guess changes the user's money. The design is `docs/specs/2026-12-05-mcp-server-design.md`.

## Decision
- **The door.**
  - `internal/adapter/mcpapi` builds one `*mcp.Server`. It holds 27 tools, one per use case except
    authentication, plus three prompts and the server instructions.
  - It is served with `Stateless` and `JSONResponse`: every POST is independent and gets one JSON reply.
  - `httpapi.Deps` mounts it at `/mcp`, so it sits behind the request id, the access line and the
    cross-origin protection like every route.
  - Each tool calls one use case with the caller's id, which the request's context carries.
- **A bearer token only.**
  - `/mcp` goes through the `Authenticator` slot (ADR-0017) with `httpapi.Bearer`. It reads a personal
    access token from `Authorization` and ignores the session cookie. `Credentials` reuses it for its
    own header.
  - A refusal is the usual 401 problem with `WWW-Authenticate: Bearer realm="horizon-money"`.
  - #13 adds OAuth access tokens and `resource_metadata` to the same authenticator.
- **Responses (approach B).**
  - The HTTP response bodies moved to `internal/adapter/dto`. A tool's structured content is the very
    DTO HTTP serializes, so parity holds by construction, and a test checks it.
  - Output and input schemas are built by Huma's registry from the same Go types and tags as
    `openapi.json`, so a description is written once.
  - The five large results carry a compact text: the month table, the horizon, the movement list, the
    year summary and the tag totals. It has one line per row, and zero amounts are left out. A renderer
    prints the DTO's strings and never computes. Every other result's text is its JSON.
  - A write with nothing to return answers `{"ok": true}`.
- **`today` on the profile.** `GET`/`PATCH /me`, `horizon_get_settings` and `horizon_update_settings`
  carry the caller's date in their timezone. It decides where the forecast starts, and an agent's own
  clock may not match it.
- **Enums in MCP schemas only.** The movement type, frequency, scope and tag color are listed as
  `enum` in the tool input schemas, from domain constants. HTTP keeps answering an unknown value with
  the domain's code, so `openapi.json` and its clients do not change.
- **Errors.** A refusal is a result with `isError` and the text `<code>: <hint>`. The hint says what to
  do next, quoting the domain's limits from their constants. A test fails on a domain code without a
  hint. A server failure says only `internal`, with the request id.
- **Ask, don't guess.**
  - The instructions, the tool descriptions and the hints all say the same: ask for the workspace when
    the user has several, ask for the scope of every series edit, and confirm the type and any delete.
  - No schema defaults a workspace, a scope or a type. A series edit without a scope is refused with a
    hint to ask the user.
- **Prompts.** `close_month`, `can_i_afford` and `log_spending` are scripts built from the tools.
  `close_month` shows the summary, then asks what to do next.
- **Localhost protection off.** The SDK refuses a request that reaches a loopback listener under another
  host name, against DNS rebinding. A reverse proxy on the same machine does exactly that. A rebinding
  page cannot attach the bearer token the door requires, so the guard protects nothing here.
- **Version.** The server announces the module's version, or else the commit of a build from a
  checkout, or `dev`.

## Alternatives considered
- **The DTOs as JSON text (approach A).** No renderers to maintain, but reading the three-month horizon
  (about 21 KB of JSON, mostly `"0.00"`) costs an agent about 6,000 tokens each time.
- **MCP's own compact DTOs (approach C).** A second mapping of every view, output schemas that drift
  from OpenAPI, and parity that rests on a test alone.
- **The SDK's `auth.RequireBearerToken`.** In v1.9.0 it sends no challenge for a missing token without
  resource metadata, refuses tokens without an expiry (personal access tokens have none), and answers a
  verifier's failure with a 500 that carries the error text.
- **`Credentials` on `/mcp`.** Agents hold no cookies. Taking only a bearer token keeps the door's
  contract to one credential, which OAuth will extend.
- **Enums as Huma tags shared by both doors.** HTTP would then refuse an unknown value with
  `request.invalid` instead of the domain's code, which changes a published contract.
- **Elicitation (the server asking the user mid-call).** Clients do not support it widely yet. The
  instructions and hints make the agent ask instead.

## Consequences
- A field added to a response DTO reaches both doors at once. The parity test compares them on every
  read view.
- A new domain code needs a hint, and a new large view should get a renderer.
- #13 extends `Bearer` and the challenge. #16 adds `idempotency_key` to the create tools when HTTP gets
  it. #15 adds the transfer suggestion and consolidated view tools with their use cases.
- Through MCP, a value outside an enum is the SDK's own input refusal, not the domain's code.
