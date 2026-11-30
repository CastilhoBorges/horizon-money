# Use cases and HTTP API design (issue #9, with #32 and #33)

- **Date:** 2026-11-30
- **Status:** Approved
- **Closes:** #9, #32, #33 (one PR, by the maintainer's choice)
- **Builds on:** `2026-11-27-product-and-backend-design.md` (§4, §6.1, §6.5, §6.8, §6.10),
  `2026-11-27-persistence-design.md`, `2026-11-28-balance-scale-design.md`, ADR-0003, ADR-0005,
  ADR-0012, ADR-0014, ADR-0015, ADR-0016
- **Skills consulted:** superpowers:brainstorming, golang-how-to, golang-design-patterns,
  golang-error-handling, golang-security, golang-observability, golang-testing, tdd,
  documentation-and-adrs

## 1. Intent

`internal/domain` computes balances and summaries, and the repositories store the data, but nothing
exposes either. This work adds the use cases (`internal/app`) and the first public door, the HTTP API.

Every remaining v0.1 issue stands on it:
- the onboarding of #10 creates the first workspace through these use cases;
- the MCP tools of #14 map 1:1 to them, and a parity test compares both doors;
- #15 and #16 extend them.

It folds in #32, so bad input is refused in the domain with a 4xx instead of reaching a schema `CHECK`
as a 500. It also folds in #33, the persistence hardening these use cases build on.

## 2. Goals, non-goals, anti-goals

**Goals**
- Use cases for:
  - workspaces: create, get, list, update (balance scale and divisor included), archive, unarchive, delete;
  - forecast categories: get, replace the set;
  - tags: create, list;
  - movements: create a one-off, a recurring series or installments; get; update and delete with a scope;
  - transfers: create, get, delete;
  - checked days: set, unset.
- Read views (product spec §4.12, without the consolidated view):
  - the balance table of a month, optionally filtered to one type;
  - the day detail;
  - movements in a date range, filtered by type and tag, paginated;
  - per-tag totals of a month, split by type;
  - the monthly summary, the yearly summary and the horizon.
- The HTTP API on Huma, under `/api/v1`, with RFC 9457 errors carrying a stable `code`.
- OpenAPI 3.1 served at `/api/openapi.json`, docs at `/api/docs`, and a committed
  `apps/api/openapi.json` that CI keeps fresh.
- The caller's identity through one slot that stays closed until #10 (section 4).
- A request id and one access-log line per request. Use cases log per golden rule 7.
- Every checklist item of #32 and #33.

**Non-goals (owned elsewhere)**
- Sign-up, login, sessions, personal access tokens, `/me` and editing the user settings (timezone, main
  currency, savings band): #10. The PR leaves a note on #10, whose text does not name the settings yet.
- Rates, `/currencies`, `/rates`, the transfer suggestion, the consolidated view, and limiting workspace
  currencies to the rate provider's list: #15.
- `Idempotency-Key`: #16. The MCP server: #14. Issues #34 and #35.
- Renaming or deleting a tag, and editing a transfer. No port supports them and the v1 tool list does not
  name them; they can become an issue later.

**Anti-goals**
- A route that answers without a caller identity, or any switch (env, header, flag) that lets the
  production binary pick a test or development identity.
- A business rule in a handler.
- A 500 for bad input: a malformed id, an unknown enum, a broken limit.
- A computed value read from a request: balances, totals, installment parts, rates.
- A database row serialized, or an amount or description logged.
- Use-case inputs or outputs tied to HTTP types, which the MCP door could not reuse.

## 3. Decisions taken with the maintainer

1. **One PR** closes #9, #32 and #33.
2. **Caller identity:** approach A (section 4).
3. **Test seams:** as in section 9.
4. **Scope:** what is left out goes to #10, #15 and #16 (section 2).
5. **A currency change keeps the written numbers.** While a workspace has no movements or transfers,
   changing its currency relabels its amounts: 250.00 BRL becomes 250.00 USD. It is not a conversion,
   so no rate is invented (golden rule 9). The usual case is a currency picked by mistake. Section 5 has
   the details.

## 4. Approaches considered (caller identity before #10)

Today the repositories take the user id and filter by it, but the schema has no credentials and nothing
outside the tests can create a user.

| Approach | Trade-off |
|---|---|
| **A. One slot, closed until #10** (chosen) | Use cases take the user id as a parameter. HTTP asks an `Authenticator` who is calling. The production one refuses every call until #10 replaces it; tests use a fake. The API answers only 401 in production until #10, which costs nothing, since no one can sign up before then. |
| B. A development identity from the env or a header | Usable with curl at once, but it puts an insecure switch in a public, self-hosted app. One wrong env var in production opens every account. |
| C. Personal access tokens pulled into this PR | A usable API at merge, but it grows a PR that already closes three issues and splits #10 in two. |

## 5. Use cases (`internal/app`)

**Shape**
- One service per aggregate (workspaces, tags, movements, transfers, checked days, views). Each is built
  with `port.Store`, `port.Clock` and a `*slog.Logger` by constructor injection in `cmd`.
- Every method takes `(ctx, userID domain.ID, input)`. The user id is a parameter, never read from the
  context, so the MCP door (#14) calls the same methods with the id from its token.
- Inputs carry parsed ids, dates and months. **Amounts arrive as decimal text** and the use case parses
  them with `domain.ParseAmount` against the workspace's currency, since only it knows that currency.
  Both doors then share one parse. Outputs carry domain values plus the currency; each door formats them.
- **Today** is `domain.Today(clock.Now(), user's timezone)`. A use case that needs it loads the user.

**Order inside a use case**
1. Domain validation of the input (#32).
2. Loading the records it names, scoped to the caller. Another user's id is `port.ErrNotFound`.
3. The use-case rules below.
4. The write. A change that touches several rows runs in one `Store.InTx`.

**Use-case rules** (product spec §4; the schema only backs them up)
- **Workspace.**
  - The currency is any ISO 4217 code `ParseCurrency` accepts, until #15 narrows the list *(my call)*.
  - Moving D0 later is refused with `workspace.data_before_start_date` while a one-off movement or a
    transfer would fall before it. The error lists the offending items by id and date.
  - The currency cannot change once the workspace has movements or transfers.
  - **Before that, a currency change keeps every stored amount's written number** (decision 5). This
    covers the initial balance, the three balance-scale lines and the forecast categories, all rescaled
    in the same transaction: 250.00 BRL becomes 250.00 USD, and 2,000.00 BRL becomes ¥2,000.
    - One pure function in `internal/domain` moves an amount between scales, with no rounding.
    - If an amount has more decimals than the new currency allows (250.55 BRL to JPY), the change is
      refused with `amount.too_many_decimals`, and nothing is written.
  - The balance scale passes `BalanceScale.Validate`, and the divisor stays within 28–31.
  - Delete with transfers: `workspace.has_transfers` (already in the repository).
- **Forecast categories.** The set is replaced whole. Names are not empty, and amounts are parsed in the
  workspace's currency and must be above zero.
- **Movement.**
  - A one-off dated before D0 is refused. A series may start before D0.
  - Tag ids must be the caller's: another user's tag is a 404.
  - Installments go through `NewInstallments`, whose parts sum to the total.
- **Transfer.**
  - Both workspaces are the caller's and differ.
  - Each amount is parsed in its own workspace's currency and is above zero.
  - A transfer dated before either workspace's D0 is refused *(my call: it mirrors the one-off rule, and
    the D0 rule already counts transfers)*.
- **Checked day.** A day before D0 is refused, since the table never shows it (ADR-0012 §4)
  *(my call)*.

**Scoped edits and deletes** (§4.5)
- The planning is a **pure function in `internal/domain`**. The use case loads the series group and its
  occurrence edits, asks the domain for a plan, and applies it in one `Store.InTx`.
- An occurrence is addressed by the movement id and its **original date**, the date the series produced.
  The read views return it with every occurrence.
- **What an edit may change** *(my call)*:
  - a one-off: every field;
  - an occurrence with `this`: date, amount, description and tags, the full snapshot of ADR-0012 §5;
  - `following` and `all`: also the type.
  - The frequency and the installment count never change by edit; deleting and creating covers that.
- **Scopes**
  - `this`: an occurrence edit (snapshot) or a deletion of that occurrence.
  - `following`: that occurrence and every later one **in the series group**, later halves included.
    The half that holds it is split with `SplitAt`; at the half's first occurrence it is edited whole.
    For installments an amount is per part from there on.
  - `all`: every half of the group. Individual occurrence edits are kept (ADR-0012 §5).
  - Deleting with `following` from the group's first occurrence deletes the whole group.
- **A date change with `following` or `all`** *(my call)*:
  - the addressed occurrence lands on the new date, and the rule follows it: the new day of the month
    for monthly series and installments (`WithStart`), the new weekday for weekly, the same shift in
    days for daily;
  - every half the scope reaches takes the same rule. With `following` that is the addressed half from
    the occurrence on and every later half; with `all` it is every half, earlier ones included;
  - an end date the user set moves with the rule, so the series keeps its number of occurrences.
- **Occurrence edits under `following` and `all`** *(my call)*:
  - they stay attached **by position**, so the n-th occurrence keeps its edit, and a `following` split
    moves the edits at or after the split point to the new half. An edit whose position no longer exists
    is dropped;
  - a kept edit is a full snapshot (ADR-0012 §5), so its own date and amount do not move: an occurrence
    moved by hand to the 10th stays on the 10th when the rule moves to the 15th;
  - the addressed occurrence is the exception: the user is editing it, so its own edit takes the changed
    fields too, and it shows what they asked. An edit carries only the fields it changes, so a field the
    user left alone keeps its value.
  - Moving, re-keying and clearing stored edits needs new `Movements` port methods; their shape is the
    builder's.

**Logging** (golden rule 7)
- `info` for each successful state change, `warn` for each business denial with its code.
- Event names follow `domain.function.what_happened`.
- Attributes are ids and codes only.

## 6. HTTP adapter (`internal/adapter/httpapi`)

**Server**
- Huma v2 on `net/http` (the `humago` adapter), base path `/api/v1`, JSON.
- Resources follow product spec §6.5 without the parts left to #10, #15 and #16. Exact paths are the
  builder's.
- `/healthz`, `/api/openapi.json` and `/api/docs` are public; every `/api/v1` operation is authenticated.

**Authentication slot**
- `httpapi` declares `Authenticator`: it takes the request and returns the caller's `domain.ID` or a
  refusal. A middleware runs it on every `/api/v1` operation, and a refusal is a 401 problem with code
  `auth.unauthenticated`.
- `cmd` wires the production authenticator, which refuses every request. No env var, header or flag
  selects another one. #10 replaces it with the session cookie and personal access tokens.
- Integration tests build the router with a fake that maps a test token to a user the test created.

**Errors** (RFC 9457, `application/problem+json`)
- Fields: `type`, `title`, `status` and `code`. Field-level details go in `errors[]`: Huma's schema
  errors and the offending items of `workspace.data_before_start_date`.
- Status by code, kept in one table in `httpapi`:

  | Status | When | Codes |
  |---|---|---|
  | 400 | input that does not parse | `id.invalid`, `date.invalid`, `month.invalid`, `amount.invalid`, `request.invalid` (schema) |
  | 401 | no caller | `auth.unauthenticated` |
  | 404 | missing or another user's | `<entity>.not_found`, naming the entity |
  | 409 | conflicts with stored data | `tag.name_taken`, `workspace.has_transfers`, the frozen currency, `workspace.data_before_start_date` |
  | 422 | any other broken rule | every other `domain.Error` |
  | 500 | anything unexpected | `internal`, with no detail; logged once where it happened |

- A test walks every domain error and checks it maps to a status, so a new code cannot fall through.

**DTOs**
- One DTO per response; a row never leaves as is.
- Amounts are decimal strings at the currency's scale, next to the `currency`. Dates are `YYYY-MM-DD`,
  months `YYYY-MM`, and ids canonical UUID text. Rates are decimal strings such as `"27.14"`, never
  floats.
- A test pins that no response carries `user_id`.

**Requests and logging**
- A request id: a well-formed incoming `X-Request-Id` is kept, and anything else is replaced. It goes in
  the context, every log line of the request carries it, and the response returns it.
- One access line per request, `http.request.served`, with the method, route pattern, status, duration
  and request id, plus the user id once known.
- JSON responses send `X-Content-Type-Options: nosniff`, and authenticated responses send
  `Cache-Control: no-store`.

## 7. OpenAPI and harness

- **The `horizon-money openapi` command** writes `apps/api/openapi.json` from the registered operations.
  It needs no database and no configuration, and it writes the same bytes every run.
- **`gen`:** the `gen` script of `apps/api` runs sqlc and then the `openapi` command.
- **CI:** the `Go` job gets an "OpenAPI is fresh" step that runs the command and then
  `git diff --exit-code apps/api/openapi.json`.
- **Huma:** `github.com/danielgtaylor/huma/v2` joins `go.mod`, pinned to the latest release.
  `pnpm docs:index` refreshes `THIRD_PARTY_NOTICES.md`.

## 8. Issues #32 and #33

**#32: limits the schema enforces today move into `internal/domain`**, as constants and validators with
codes named `<entity>.<rule>`:
- a movement or transfer description is at most 100 characters;
- a tag name is 1–30 characters, and its color is one of the eight `domain.TagColor` values;
- a workspace or forecast-category name is not empty;
- a transfer goes between two different workspaces, and both amounts are above zero;
- a one-off has a known type, an amount above zero and a date.

Characters count the way Postgres `char_length` does (runes), so the domain and the schema never
disagree.

**#33: persistence hardening**
- **Migration lock.** `postgres.Migrate` takes goose's Postgres session locker.
- **Aborted transaction.** Single-statement methods that map a rule error (`tag.name_taken`,
  `workspace.has_transfers`, `user.email_taken`) run inside a savepoint (`repo.inTx`). A use case can
  then go on inside `Store.InTx` after the refusal.
- **Corrupt rows.** A corrupt row returns a new `port.ErrCorrupt`, with the domain error formatted with
  `%v`. A door can never show internal corruption as the client's validation error.
- **Client cancels.** `context.Canceled` and `context.DeadlineExceeded` from the request are returned
  without an `error` log.
- **Consistency.** `Transfers.ListForWorkspace` returns `ErrNotFound` for a workspace that is not the
  caller's, like the other workspace-scoped reads.
- **Test gap.** A test pins that another user's tag passed to `Movements.Update` or `PutEdit` is
  `ErrNotFound`.
- **Index.** A new migration indexes `transfers(user_id)`.

## 9. Testing (strict TDD; seams agreed with the maintainer)

| Seam | Catches | Leaves out |
|---|---|---|
| `internal/domain` unit tests, no Docker | the #32 validators; the scope planner (this, following, all, date moves, edits by position) | wiring and storage |
| HTTP through `httptest` on a real Postgres (`integration` tag), with a fake `Authenticator` | the use cases end to end; scoping (another user's id → 404, malformed id → 400); code → status; DTO fields; the §4.14 fixture giving the domain's balances through HTTP | MCP parity (#14) |
| `postgres` repositories (existing suite) | the #33 items | — |
| Router with the production authenticator, unit, no Docker | every registered `/api/v1` operation answers 401 | — |
| `openapi` command, unit | it writes a valid, deterministic document | freshness, which the CI diff checks |

There are no `internal/app` unit tests with in-memory repositories, since fakes would have to imitate
Postgres (unique names, cascades, transactions) and would drift from it. The only fake is the
`Authenticator`.

## 10. Docs

- **ADRs:**
  - caller identity as a use-case parameter, through an `Authenticator` slot closed until #10;
  - the HTTP conventions: the problem shape, the status table, amounts as text into use cases, and
    pagination;
  - series edits under a date change, and a currency change that keeps the written numbers (the calls
    in section 5 that extend ADR-0012).
- **Architecture:** a new `docs/architecture/http-api.md` (the `app` layer and the HTTP door), the
  architecture README, and `GLOSSARY.md` for any new term (e.g. "original date").
- **Devlog:** an entry for the change.
- **PR body:** what was reused or extracted, and the note left on #10.

## 11. Left to the builder

- Exact paths, operation ids, and package and type names inside `app`.
- The code strings of new rules, following `<entity>.<rule>`.
- How a not-found names its entity, and how the D0 refusal carries its offending items.
- The pagination style and its default and maximum page sizes. The limits are constants in
  `internal/domain` (golden rule 12).
- The docs UI, under a CSP that allows it.
- How the scope planner is shaped, as long as it is pure and unit-tested.
- Whether the balance table's type filter is one view or a parameter of the same view.

Each one is recorded in the plan as it is made. Any that changes a public behaviour goes in the ADR.
