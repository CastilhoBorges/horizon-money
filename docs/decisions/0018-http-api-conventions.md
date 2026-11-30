# ADR-0018: HTTP API conventions: problems, statuses, amounts as text and pages

## Status
Accepted

## Date
2026-11-30

## Context
The HTTP API (#9) is the first public door, and the MCP server (#14) will expose the same use cases.
The product spec (§6.5) fixed Huma, `/api/v1`, RFC 9457 errors with a `code`, and decimal-string amounts.
It left the status of each code, where amounts are parsed, and pagination to the builder. The design is
`docs/specs/2026-11-30-use-cases-and-http-api-design.md` §6.

## Decision
- **Problems.** Every error is `application/problem+json` with `type` (`about:blank`), `title`, `status`
  and a stable `code`. Field-level details go in `errors[]` as `location` and `message`. Huma's own
  errors are rewritten into the same shape, and a request that breaks the schema is a 400
  `request.invalid`.
- **Statuses by code**, in one table in `internal/adapter/httpapi/problem.go`:
  - 400: input that does not parse (`id.invalid`, `date.invalid`, `month.invalid`, `amount.invalid`,
    `request.invalid`);
  - 401: `auth.unauthenticated` (ADR-0017);
  - 404: `<entity>.not_found`, for a record that is missing or another user's;
  - 409: conflicts with stored data (`tag.name_taken`, `user.email_taken`, `workspace.has_transfers`,
    `workspace.currency_frozen`, `workspace.data_before_start_date`);
  - 422: every other broken rule;
  - 500: `internal`, with no detail, logged once where it happened.
- **Every code is classified.** `internal/domain` registers each code it declares (`domain.Errors()`),
  and a test pins the status of each one. A new code fails that test until someone classifies it.
- **Amounts enter use cases as decimal text** and are parsed there with `domain.ParseAmount`, against the
  workspace's currency. Only the use case knows that currency, and both doors share one parse. Use cases
  return domain values plus the currency, and each door formats them.
- **Ids and dates are parsed at the door**, with the domain's parsers, so a malformed one is a 400 with
  the domain's code.
- **Pages.** A list takes `limit` (default 50, maximum 200; `domain.DefaultPageLimit` and
  `domain.MaxPageLimit`) and `offset`. It answers `next_offset` until the last page. Lines are sorted by
  date, then movement, then original date, so pages are stable.
- **Lean bodies.** Huma's `$schema` field and `Link` header are turned off; a body carries only what
  clients use (golden rule 13).
- **OpenAPI.** It is served at `/api/openapi.json`, with docs at `/api/docs`. `horizon-money openapi
  <file>` writes the same document, `pnpm gen` keeps `apps/api/openapi.json` committed, and CI fails when
  it is stale.

## Alternatives considered
- **422 for every client error.** Clients could not tell "fix the format" from "this rule refused it".
- **Amounts parsed at the door.** The door would have to load the workspace first to know its currency,
  which is a second use case call per request and a business lookup in a handler.
- **Opaque cursors.** They resist inserts between pages better, but one person's data changes slowly,
  and an offset is easier for an agent to reason about.

## Consequences
- The MCP door maps the same codes to actionable messages instead of statuses.
- Huma's `NewError` is replaced once per process (`useProblems`), so every Huma API in the binary writes
  problems.
- The year path segment and any future parse use the same 400 rule.
