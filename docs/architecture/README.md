# Architecture

This folder describes the code **as it is**. Add one file per area as the area is built (`http.md`,
`mcp.md`, `persistence.md`, `auth.md`, …) and list it below. The target design is in
[`../specs/`](../specs/).

## Areas

- [`domain.md`](domain.md): money, dates, series, forecast, balances and summaries (`internal/domain`)
- [`persistence.md`](persistence.md): schema, migrations, sqlc queries, repositories and their tests
- [`http-api.md`](http-api.md): the use cases (`internal/app`) and the HTTP API (`internal/adapter/httpapi`)
- [`mcp.md`](mcp.md): the MCP server, its tools, prompts and compact texts (`internal/adapter/mcpapi`)
- [`accounts.md`](accounts.md): passwords, sessions, personal access tokens, rate limits and the authenticator
- [`account-pages.md`](account-pages.md): sign-up, log-in, onboarding and "connect your agent" (`internal/adapter/web`)

## Repository layout

```
horizon-money/
├─ apps/
│  ├─ api/                 Go module: the horizon-money binary
│  └─ web/                 Next.js app (later)
├─ packages/               shared TS packages (e.g. generated API client, later)
├─ docs/                   this documentation
├─ .agents/skills/         agent skills for every coding agent (linked into .claude/skills/)
├─ .github/workflows/      CI
└─ compose.yaml            Postgres + server (+ Mailpit in the dev profile)
```

## The Go server (`apps/api`): hexagonal

```
cmd/horizon-money/         entrypoint: `serve` and admin commands; wiring only
internal/
├─ config/                 environment configuration (12-factor)
├─ domain/                 pure rules: money, dates, recurrence, forecast, balances, summaries
├─ app/                    use cases (primary ports); authorize, call domain and secondary ports
├─ logging/                the request id and user id on every log line
├─ port/                   secondary ports: repositories, RateProvider, Clock, mailer, …
└─ adapter/
   ├─ httpapi/             HTTP routes (driving)
   ├─ mcpapi/              MCP tools and prompts at /mcp (driving)
   ├─ dto/                 the response bodies HTTP and MCP share
   ├─ postgres/            repositories over sqlc (driven)
   ├─ argon2id/            password hashing (driven)
   ├─ ratelimit/           rate-limit budgets in memory (driven)
   ├─ web/                 the account pages (driving)
   └─ …                    bcb, google, smtp, oauth (as they are built)
```

Dependencies point inward. Adapters depend on `app` and `port`, `app` depends on `domain` and `port`,
and `domain` depends on nothing. The boundaries are enforced by lint, not by convention
(`apps/api/.golangci.yml`):
- `depguard` stops `internal/domain` from importing adapters, `app`, `net/http`, `database/sql` or pgx,
  and stops `internal/app` from importing adapters or pgx. Test files in `internal/app` are exempt, so
  the use-case tests can build the real adapters;
- `forbidigo` stops `internal/domain` and `internal/app` from calling `time.Now`, so time always comes
  from the `Clock` port.

## Current state

| Area | Status |
|---|---|
| Entry point (`serve`, `healthcheck`, graceful shutdown, slog JSON) | Built |
| Entry point `migrate` | Built: applies pending migrations and exits |
| Entry point `openapi` | Built: writes the OpenAPI document (`pnpm gen`, checked in CI) |
| Entry point `users reset-password` | Built: a new random password for an account, its sessions ended |
| Configuration from env | Built (port, log level, database URL, sign-up, cookie, trusted proxies, public URL) |
| Domain (`internal/domain`) and the `Clock` port | Built: money, dates, series, forecast, balances, summaries |
| Persistence (`db/`, `internal/port`, `internal/adapter/postgres`) | Built: money schema, migrations, repositories |
| Use cases (`internal/app`) | Built: workspaces, forecast, tags, movements with scoped edits, transfers, checked days, read views |
| HTTP (`internal/adapter/httpapi`) | Built: `/api/v1` on Huma, RFC 9457 problems, OpenAPI, session and token authentication |
| MCP (`internal/adapter/mcpapi`) | Built: 27 tools, 3 prompts, compact texts, personal access tokens; OAuth comes with #13 |
| Accounts | Built: passwords, sessions, personal access tokens, settings, rate limits |
| Account pages (`internal/adapter/web`) | Built: sign-up, log-in, onboarding and "connect your agent", in pt-BR and en |
| Everything else | See the v0.1 milestone |
