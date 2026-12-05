# Accounts (`internal/app/accounts.go` and its adapters)

Accounts are how a person proves who they are: a password for the account pages, a session cookie for
the browser, and personal access tokens for scripts and agents. The design is
`docs/specs/2026-11-30-accounts-api-design.md`. The decisions are ADR-0020 (credentials and sessions) and
ADR-0021 (rate limits and the client IP).

## Files

| Path | Holds |
|---|---|
| `internal/domain/account.go` | email, name, password and token-name checks; percent text; the token hash; session expiry; the rate limits |
| `internal/port/accounts.go` | `Passwords` (hash, verify) and `RateLimiter` (allow, check) |
| `internal/port/repository.go` | `Users` (with the password hash kept out of `domain.User`), `Sessions`, `AccessTokens` |
| `internal/app/accounts.go` | the `Accounts` service: every account use case |
| `internal/adapter/argon2id/` | argon2id hashing as PHC strings, at most four at a time |
| `internal/adapter/ratelimit/` | token buckets in memory that can refund an event, at most 10,000 keys |
| `internal/adapter/postgres/sessions.go`, `access_tokens.go` | the credential repositories |
| `internal/adapter/httpapi/credentials.go` | `Credentials` (the production authenticator) and `SessionCookie` |
| `internal/adapter/httpapi/clientip.go` | `ClientIP`, the address behind `TRUSTED_PROXIES` |
| `internal/adapter/httpapi/me.go` | `/me`, `/me/password` and `/me/tokens` |
| `db/migrations/00004_credentials.sql` | `users.password_hash`, `sessions`, `personal_access_tokens` |

## What is stored

| Credential | Stored as | Ends |
|---|---|---|
| Password | argon2id PHC string in `users.password_hash` (null: no password) | when changed or reset |
| Session | SHA-256 of a 128-bit token, with `created_at` and `last_seen_at` | 30 days unused, 90 days old, log-out, a password change (other sessions) or a reset (all) |
| Personal access token | SHA-256 of `hm_pat_` + a 128-bit token, with a name, `created_at` and `last_used_at` | when revoked |

The plain tokens exist only in the cookie and in the response that creates a personal access token.
Session and token times come from the `Clock`, so tests can move them.

## The use cases (`app.Accounts`)

| Use case | Door | Notes |
|---|---|---|
| `SignUp` | account pages (#10) | refused when `SIGNUP_ENABLED=false`; signs the user in |
| `LogIn`, `LogOut` | account pages (#10) | `auth.invalid_credentials` for every failure, after the same hashing |
| `SessionCaller`, `TokenCaller` | the authenticator | `app.ErrUnauthenticated` when nothing valid is found; record use at most hourly or once a minute |
| `Me`, `UpdateSettings` | `GET`/`PATCH /me` | display name, timezone, main currency, savings band |
| `ChangePassword` | `PUT /me/password` (session only) | ends the user's other sessions |
| `CreateToken`, `ListTokens`, `RevokeToken` | `/me/tokens` (session only) | the secret is in the creation response only |
| `ResetPassword` | `horizon-money users reset-password <email>` | prints a new random password; ends every session; keeps tokens |

**Rate limits.** The use cases spend budgets through `port.RateLimiter`, keyed by what they count:
`signup-ip:`, `login-ip:`, `login-account:`, `password-account:` and `token-account:`. An IPv6 address
counts by its /64. A log-in or a password change spends before the password is checked and refunds when
it is right, so only failures count, even when guesses arrive together. A refusal is a `*app.RateLimitedError`: its code is `auth.rate_limited`, and it
carries the wait, which HTTP sends as `Retry-After`.

## A request, from the credential's side

1. `CrossOriginProtection` refuses a cross-origin browser write with 403 `request.cross_origin`.
2. The authenticator (`httpapi.Credentials`) reads `Authorization: Bearer hm_pat_…`. With no
   `Authorization` header, it reads the session cookie (`__Host-hm_session`, or `hm_session` when
   `COOKIE_SECURE=false`).
3. A refusal is 401 `auth.unauthenticated`. A token on a session-only operation is 403
   `auth.session_required`.
4. The `Caller` (user id, plus the session when there is one) goes in the context, and the handler
   calls one use case.

## Tests

| Suite | Where | Needs |
|---|---|---|
| Unit | `internal/domain/account_test.go`, the `argon2id` and `ratelimit` packages, `clientip_test.go`, `auth_test.go` (CSRF, the cookie, the schemes each operation declares, no hash or password in any response schema) | nothing |
| Integration | `internal/app/accounts_test.go`: every account use case against Postgres, with a clock the test moves | `TEST_DATABASE_URL` |
| Integration | `internal/adapter/httpapi/accounts_test.go`: the real authenticator, `/me`, tokens, `Retry-After`, no stored hash in any response | `TEST_DATABASE_URL` |
| Integration | `cmd/horizon-money`: `users reset-password` | `TEST_DATABASE_URL` |

The `internal/app` tests build the real adapters, which depguard allows in test files only. The HTTP
tests of the other resources keep their fake authenticator, whose token is the user id.
