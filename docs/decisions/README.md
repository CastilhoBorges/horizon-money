# Architecture Decision Records

One file per decision, never rewritten. A changed decision gets a new ADR that supersedes the old one.

<!-- index:start -->
| ADR | Decision | Status |
|---|---|---|
| [0001](0001-go-backend-nextjs-frontend.md) | Go backend, Next.js frontend | Accepted |
| [0002](0002-postgres-pgx-sqlc-goose.md) | PostgreSQL with pgx, sqlc and goose | Accepted. The PostgreSQL version is superseded by [ADR-0013](0013-postgresql-19.md). |
| [0003](0003-hexagonal-core-lint-enforced.md) | Hexagonal core with lint-enforced boundaries | Accepted |
| [0004](0004-mcp-server-in-api-binary.md) | MCP server inside the API binary | Accepted |
| [0005](0005-money-minor-units-decimal-strings.md) | Money as minor units inside, decimal strings at the edge | Accepted |
| [0006](0006-mit-license.md) | MIT license | Accepted |
| [0007](0007-turborepo-pnpm-monorepo.md) | Turborepo and pnpm monorepo | Accepted |
| [0008](0008-docs-grow-sideways.md) | Docs grow sideways | Accepted |
| [0009](0009-superpowers-and-shared-agent-skills.md) | Superpowers workflow and agent skills shared by every agent | Accepted |
| [0010](0010-built-in-oauth-authorization-server.md) | Built-in OAuth 2.1 authorization server for MCP | Accepted |
| [0011](0011-account-pages-rendered-by-go.md) | Account pages rendered by the Go server | Accepted |
| [0012](0012-domain-calculation-details.md) | Calculation details the domain spec leaves open | Accepted. Decision 1 is superseded by ADR-0016. |
| [0013](0013-postgresql-19.md) | PostgreSQL 19 | Accepted |
| [0014](0014-uuidv7-ids-and-per-user-ownership-keys.md) | UUIDv7 ids and per-user ownership keys | Accepted |
| [0015](0015-integration-tests-on-a-shared-postgres.md) | Integration tests on a shared Postgres, not testcontainers | Accepted |
| [0016](0016-balance-scale.md) | A five-level balance scale with preset lines per workspace | Accepted |
| [0017](0017-caller-identity-through-one-slot.md) | The caller's identity enters through one slot, closed until accounts exist | Accepted |
| [0018](0018-http-api-conventions.md) | HTTP API conventions: problems, statuses, amounts as text and pages | Accepted |
| [0019](0019-series-edits-and-currency-changes.md) | Series edits under a date change, and currency changes that keep the written numbers | Accepted |
| [0020](0020-accounts-sessions-and-personal-access-tokens.md) | Accounts: hashed sessions and personal access tokens, no JSON sign-in | Accepted |
| [0021](0021-rate-limits-in-memory-and-the-client-ip.md) | Rate limits in memory, per IP and per account, and the client IP behind trusted proxies | Accepted |
| [0022](0022-account-pages-language-catalogue-and-csp.md) | Account pages: the language, the message catalogue, a strict CSP and CSRF without tokens | Accepted |
| [0023](0023-mcp-door.md) | The MCP door: shared DTOs with a compact text, a bearer token only, and "ask, don't guess" | Accepted |
<!-- index:end -->
