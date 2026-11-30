# Accounts API design (issue #39, split from #10)

- **Date:** 2026-11-30
- **Status:** Approved
- **Closes:** #39. The account pages that complete #10 follow in their own PR and spec
  (`2026-11-30-account-pages-design.md`).
- **Builds on:** `2026-11-27-product-and-backend-design.md` (§4.2, §6.5, §6.7, §6.9),
  `2026-11-27-persistence-design.md`, `2026-11-30-use-cases-and-http-api-design.md`, ADR-0010, ADR-0011,
  ADR-0014, ADR-0017, ADR-0018
- **Skills consulted:** superpowers:brainstorming, golang-how-to, golang-security, tdd,
  documentation-and-adrs, supabase-postgres-best-practices

## 1. Intent

Today every `/api/v1` call answers 401, because no one can prove who they are (ADR-0017). This work
gives Horizon Money its accounts: the credentials, the account use cases and the real `Authenticator`.
Afterwards the API answers to a session cookie or a personal access token, and `cmd` wires the real
authenticator in place of `NoAccounts`. No existing use case changes.

The account pages (#10) are the browser's door to sign-up and log-in. They come in the next PR and call
the use cases built here.

## 2. Goals, non-goals, anti-goals

**Goals**
- Migration `00004`: a password hash on `users`, plus `sessions` and `personal_access_tokens`.
- Use cases:
  - sign up, log in and log out;
  - identify the caller from a session or a personal access token;
  - create, list and revoke personal access tokens;
  - read and edit the user's settings;
  - change a password, and reset one from the command line.
- The real `Authenticator` (session cookie or bearer token), wired in `cmd`.
- `http.CrossOriginProtection` on the whole server.
- Rate limits per IP and per account on sign-up, log-in, password change and token creation.
- `SIGNUP_ENABLED`, `COOKIE_SECURE`, `TRUSTED_PROXIES` and `APP_BASE_URL`.
- `/api/v1/me`, `/api/v1/me/password` and `/api/v1/me/tokens`.
- `horizon-money users reset-password <email>`.
- A test that no password or token hash is ever serialized (golden rule 13).

**Non-goals (owned elsewhere)**
- The pages, the message catalogue and the CSP: #10.
- JSON routes to sign up, log in or log out (decision 2).
- Google (#11), SMTP and reset by email (#12), OAuth (#13), the MCP door (#14), `Idempotency-Key` (#16).
- Changing the email, deleting the account, listing sessions, and token expiry or scopes.
- Storing the user's language. #12 adds it when emails need it.

**Anti-goals**
- A secret (password, session token, personal access token) stored, logged or returned in readable form.
  The only exceptions are a new token in its creation response and a reset password printed by the CLI.
- Log-in telling whether an email has an account, through its answer or its timing.
- A credential that mints credentials: a personal access token cannot create tokens or change the password.
- Any switch that selects an identity without a credential (ADR-0017 still holds).
- A rate limit that a forged `X-Forwarded-For` can dodge or turn against someone else.

## 3. Decisions taken with the maintainer

1. **Two PRs.** This one (#39) comes first, then the pages (#10).
2. **No JSON sign-up or log-in.** The account pages are the only door that takes a password. ADR-0011
   already has the future Next.js app sign in through them. This amends the `/auth/signup|login|logout`
   suggestion of product spec §6.5. Until the pages merge, nobody can sign up, which is the case today.
3. **Test seams:** as in section 11. The use-case tests live in `internal/app`, under the `integration`
   tag, and build the real adapters. To allow it, depguard's `app` rule skips test files (`!$test`):
   production code in `internal/app` still cannot import an adapter.

## 4. Approaches considered (how to split #10)

| | Trade-off |
|---|---|
| **A. The accounts API, then the pages** (chosen) | The first PR stays in the layers and test seams #9 built. The second adds the only new adapter (templates, catalogue, CSP) and reviews on its own. The sign-up and log-in use cases have no door until the second PR. |
| B. Vertical slices: "sign in", then "connect your agent" | Each slice is usable, but the first needs the whole page infrastructure and ends up almost the size of #10. |
| C. One PR | One review of everything, but it mixes credentials, a new adapter and i18n in a single, very large diff. |

## 5. Data (migration `00004`)

- **`users.password_hash text`**, nullable.
  - It holds an argon2id hash in PHC string form (`$argon2id$v=19$m=…,t=…,p=…$salt$hash`).
  - Null means the account has no password, as Google-only accounts will in #11.
  - A `check` allows only null or a value starting with `$argon2id$`.
- **`sessions`**
  - `id uuid` primary key (`uuidv7()`), `user_id → users on delete cascade`.
  - `token_hash bytea not null unique`, 32 bytes (checked).
  - `created_at timestamptz not null` and `last_seen_at timestamptz not null`.
  - An index on `user_id`.
- **`personal_access_tokens`**
  - `id uuid` primary key (`uuidv7()`), `user_id → users on delete cascade`.
  - `name text not null`, 1–50 characters (checked).
  - `token_hash bytea not null unique`, 32 bytes (checked).
  - `created_at timestamptz not null` and `last_used_at timestamptz` (null until first use).
  - An index on `user_id`.
- The unique constraint on `token_hash` is the lookup index.
- Unlike the other tables, these times are written by the use cases from the `Clock`, not by `now()`,
  so expiry can be tested with a fixed clock *(my call)*.

## 6. Credentials

**Passwords**
- **Hashing:** argon2id with the OWASP parameters (19 MiB of memory, 2 passes, parallelism 1), a 16-byte
  random salt and a 32-byte key.
  - The PHC string keeps the parameters. When they rise later, a successful log-in rehashes the password.
  - Each hash takes 19 MiB, so at most 4 run at once and the rest wait on their context *(my call)*.
- **Comparison:** a hash is compared in constant time.
- **Policy** *(my call)*: 15 to 128 characters, counted as runes. There are no composition rules.
  - The minimum of 15 follows NIST SP 800-63B-4 for a password that is the only factor.
  - There is no list of common passwords in v1, which NIST also asks for. It can come later.
- **Where it lives:** behind a port (`port.Passwords`: hash, and verify with "needs rehash"). The adapter
  is `internal/adapter/argon2id`. A port keeps a slow, memory-bound resource out of the use cases, the
  way the database is. Tests use the real adapter, so there is no fake *(my call)*.

**Opaque tokens (sessions and personal access tokens)**
- **Value:** 128 random bits from `crypto/rand` (`rand.Text()`, 26 base32 characters).
- **Prefix:** a personal access token reads `hm_pat_<26 characters>`; a session token has no prefix.
  - The prefix lets the authenticator route a bearer token; OAuth tokens get their own in #13.
  - It also lets secret scanners spot a leaked token.
- **Storage:** only the SHA-256 of the token is stored, and lookups go by that hash. The plain token
  lives only in the cookie, or in the response that creates a personal access token.

**Sessions**
- **Creation:** sign-up and log-in each create a new session. A session is never reused across a
  log-in, so a session id planted before log-in is useless (no fixation).
- **Expiry:** a session ends after 30 days without use or 90 days after creation, whichever comes first.
  Both durations are constants in `internal/domain` *(my call)*.
  - `last_seen_at` is refreshed at most once an hour, to keep writes rare.
- **Cookie:** `__Host-hm_session` with `Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, no `Domain`, and a
  `Max-Age` of 90 days.
  - The cookie's own lifetime is the absolute limit, so the server never rewrites it. Only the server
    enforces the 30-day limit.
  - With `COOKIE_SECURE=false` the cookie is `hm_session` without `Secure`, because the `__Host-` prefix
    requires it.
  - One helper owns the cookie's name and attributes. The authenticator reads with it, and the pages
    (#10) write with it.
- **Ending:**
  - log-out deletes the session;
  - a password change deletes every other session of the user;
  - a reset deletes all of them;
  - each log-in deletes that user's expired sessions, so the table stays small without a job.

**Personal access tokens**
- **Name:** 1–50 characters, not unique.
- **Expiry and scope:** none in v1. A token can do everything the user can do through the API, except
  managing credentials (section 8).
- **Shown once:** the creation response carries the token. Lists show the id, name, `created_at` and
  `last_used_at`.
- **Use:** `last_used_at` is refreshed at most once a minute.
- **Revoking** deletes the row. Another user's token id is `token.not_found` (404).

## 7. Use cases (`internal/app`, a new `Accounts` service)

| Use case | Takes | Rules |
|---|---|---|
| Sign up | email, display name, password, optional timezone, client IP | Refused with `auth.signup_disabled` when `SIGNUP_ENABLED=false`. Returns the user and a new session token. |
| Log in | email, password, client IP | An unknown email, a wrong password and an account without a password all return `auth.invalid_credentials`. An unknown email still verifies against a fixed dummy hash, so the timing matches. Returns a new session token. |
| Log out | session token | Deletes the session. |
| Session caller | session token | The user id while the session is valid; refreshes `last_seen_at`. |
| Token caller | token | The user id of a stored token; refreshes `last_used_at`. |
| Me | user id | The user with their settings. |
| Update settings | user id; each field optional | Display name, timezone, main currency and the savings band. |
| Change password | user id, session, current and new password | A wrong current password is `user.password_incorrect`. Deletes the user's other sessions. |
| Create, list and revoke tokens | user id; a name to create | As in section 6. |
| Reset password | email | For the CLI only (section 9). |

**Validation** (limits are constants in `internal/domain`, golden rule 12)
- **Email:** trimmed, 3–254 characters, one `@` with text on both sides, and no spaces or control
  characters. Otherwise `user.email_invalid`.
  - It is stored as typed. Comparisons ignore case through the existing unique index on `lower(email)`.
  - `user.email_taken` (409) already exists.
- **Display name:** 1–100 characters of storable text (`user.display_name_length`). The existing
  `validText` is reused.
- **Password:** section 6 (`user.password_length`).
- **Timezone:** an IANA name that `time.LoadLocation` accepts, not `Local` (`user.timezone_unknown`). An
  empty timezone at sign-up keeps the default, `America/Sao_Paulo`.
- **Main currency:** any code `ParseCurrency` accepts, as for workspaces, until #15 narrows the list.
- **Savings band:**
  - each bound is percent text with up to two decimals, such as `"20"` or `"27.50"`. A new
    `domain.ParsePercent` reads it into `BasisPoints`; malformed text is `percent.invalid` (400);
  - the bounds must satisfy 0 ≤ min ≤ max ≤ 100 (`user.savings_target_out_of_order`);
  - responses reuse `BasisPoints.Format`.

**Rate limits** *(values are my call)*

| What | Counted per | Limit |
|---|---|---|
| Sign-up attempts that pass validation | client IP | 5 per hour |
| Log-in attempts | client IP | 20 per 10 minutes |
| Log-in failures | account (email, ignoring case) | 5 per 15 minutes |
| Wrong current password | account | 5 per 15 minutes |
| Token creation | account | 10 per hour |

- A refusal is `auth.rate_limited` (429), with how long to wait. The doors send it as `Retry-After`.
- **Sign-up runs in this order:** validate the input, spend the IP budget, hash, then insert *(my call)*.
  - A typo never spends the budget.
  - A taken email does, which throttles probing for accounts through `user.email_taken`, and limits who
    can queue argon2id hashes.
- Only failures count: a log-in or a password change spends one event before the password is checked
  and gives it back when it is right. Concurrent guesses therefore cannot all slip past an empty budget
  while they wait for a hash *(changed after review)*. The window is short because anyone can lock out an
  email by failing on purpose.
- An IPv6 client counts by its /64 *(added after review)*.
- **The rules live in the use cases, behind a port** (`port.RateLimiter`), so the pages and any later
  door share them. The doors pass the client IP in the input, the way they pass the user id.
- **The adapter keeps its counters in memory** (token buckets that can give an event back).
  - The number of keys is bounded, so a flood of addresses cannot exhaust memory. A full map first drops
    budgets that have refilled, which loses nothing.
  - One install runs one process, so the counters need no database. A restart resets them (ADR, section 11).

**Logging:** `info` on each state change and `warn` with the code on each refusal, as #9 does. Logs carry
user and token ids only: never an email, an IP, a password or a token.

## 8. HTTP

**Authenticator** (`httpapi`, built in `cmd` with the `Accounts` service and the cookie helper)
- `Authorization: Bearer hm_pat_…` → token caller. Any other bearer token is refused until #13 adds its
  prefix.
- A request with no `Authorization` header falls back to the session cookie → session caller.
- A request that has an `Authorization` header never falls back to the cookie.
- A refusal stays the 401 `auth.unauthenticated` of ADR-0017.
- **What the authenticator returns:** the caller is now the user id plus how they signed in (session or
  token). `NoAccounts` and the harness's `tokenAuth` follow; the fake answers as a token caller.

**Security schemes**
- The OpenAPI document declares two: `session` (an API key in the cookie) and `bearer`.
- Every operation accepts either, except credential management (`/me/password` and `/me/tokens`). Those
  declare only `session`, and a token there gets 403 `auth.session_required`.

**Operations**

| Operation | Does |
|---|---|
| `GET /me` | The caller's profile and settings |
| `PATCH /me` | Edits `display_name`, `timezone`, `main_currency`, `savings_rate_target_min` and `_max` |
| `PUT /me/password` | `{current_password, new_password}`, session only, 204 |
| `GET /me/tokens` | The caller's tokens, session only |
| `POST /me/tokens` | `{name}` → 201 with the token, session only |
| `DELETE /me/tokens/{id}` | 204, session only |

**DTOs**
- `/me`: `id`, `email`, `display_name`, `timezone`, `main_currency`, and `savings_rate_target_min` and
  `_max` as percent strings (`"20.00"`).
- A token: `id`, `name`, `created_at`, and `last_used_at` (RFC 3339, or null). The creation response
  adds `token`.

**New statuses:**
- 400: `percent.invalid`;
- 401: `auth.invalid_credentials`;
- 403: `auth.session_required` and `auth.signup_disabled`;
- 404: `token.not_found` and `user.not_found` (an account deleted under a live credential, and the CLI's
  unknown email);
- 429: `auth.rate_limited`;
- 422: every other new code.

Each one joins the `statuses` map in `api_test.go`.

**Cross-origin protection**
- `http.CrossOriginProtection` wraps the whole handler. It covers the cookie-authenticated API now and
  the pages' forms in #10.
- Clients that send neither `Sec-Fetch-Site` nor `Origin` (curl, agents, scripts) pass, and safe methods
  always pass.
- A refusal is a 403 problem `request.cross_origin`. There are no trusted extra origins in v1.

**Client IP**
- One function, shared by the API and the pages, reads the client IP.
- Without `TRUSTED_PROXIES`, it is the connection's address.
- When the connection comes from a trusted proxy, it is the right-most `X-Forwarded-For` address that is
  not itself trusted. A client cannot forge its way past the proxy that appended the real address.
- Without the setting, everyone behind one proxy or tunnel shares a single IP budget. The per-account
  limits still hold.

## 9. The `users reset-password` command

- `horizon-money users reset-password <email>` needs `DATABASE_URL`. It does not migrate.
- It generates a new password (`rand.Text()`, 26 characters) and stores its hash *(my call: no prompt
  and no argument, so the password never lands in the shell history)*.
- It deletes every session of the user and keeps their tokens *(my call)*.
- It prints the password once on stdout, with a line telling the user to sign in with it. Logs go to
  stderr for this command, so stdout carries only that.
- An unknown email exits 1 with "no account with that email". The operator is trusted, so this reveals
  nothing.
- It calls the `Accounts` reset use case, so the hashing and the policy live in one place.

## 10. Configuration

| Variable | Default | Meaning |
|---|---|---|
| `SIGNUP_ENABLED` | `true` | `false` refuses sign-up with `auth.signup_disabled` |
| `COOKIE_SECURE` | `true` | `false` only for plain-HTTP local development (section 6) |
| `TRUSTED_PROXIES` | empty | Comma-separated CIDRs or addresses whose `X-Forwarded-For` is believed (section 8) |
| `APP_BASE_URL` | `http://localhost:<PORT>` | The public URL. Here it only checks the cookie setting; the pages (#10) build the MCP URL from it. |

- An invalid value stops start-up with a clear error, as `PORT` does.
- **`COOKIE_SECURE` must match `APP_BASE_URL`** *(my call)*. Otherwise the server refuses to start and says
  which line to fix.
  - An `https` URL needs `COOKIE_SECURE=true`. There is no reason to send the session over HTTPS without
    `Secure`.
  - `COOKIE_SECURE=true` needs an `https` URL, because a browser drops a `Secure` cookie over plain HTTP
    and log-in would fail without a word.
  - `localhost` and `127.0.0.1` are exempt from both checks.
- **`.env.example`**
  - It keeps `COOKIE_SECURE=false`, because it is the file for local development over plain HTTP. Its
    comment says that the server refuses that value with an `https` `APP_BASE_URL`.
  - It gains `TRUSTED_PROXIES`, with notes for a reverse proxy on the same host and for Cloudflare Tunnel.

## 11. Testing (strict TDD; seams agreed with the maintainer)

| Seam | Catches | Leaves out |
|---|---|---|
| `internal/domain` unit | email, display name, password and percent validation; the token hash; the session expiry rule | storage |
| `argon2id` adapter unit | a PHC round trip, a wrong password, "needs rehash", the concurrency bound | — |
| Rate limiter adapter unit, with an injected clock | the buckets, counting failures only, the wait, the bound on keys | sharing across processes |
| Client IP unit | trusted proxies; a forged `X-Forwarded-For` ignored | — |
| `config` unit | the four new variables; `COOKIE_SECURE` against `APP_BASE_URL` | — |
| **Use cases against a real Postgres** (`integration` tag; a new seam) | sign-up, log-in, log-out and reset, which have no door until #10; the limits; the same error for an unknown email and a wrong password | equal timing, which is not measured |
| HTTP through `httptest` on Postgres, with the **real** authenticator | cookie and bearer callers; expiry through the clock; a revoked token; session-only operations; `/me`; tokens; another user's token → 404; the new statuses | the pages |
| Router unit, no Docker | every operation still answers 401 without a credential (the existing test); a cross-site `POST` answers 403 | — |
| Leak test | no response schema in the OpenAPI document has a property named like a hash or password (unit); stored hashes never appear in any account response body (integration) | — |
| CLI, `run` with arguments (integration) | the printed password logs in; the sessions are gone; an unknown email | — |

- The `tokenAuth` fake in `harness_test.go` stays for the other resources' tests.
- `app.New` gains the accounts dependencies; the harness passes the real adapters.
- There are still no in-memory repositories.

## 12. Docs

- **ADRs:**
  - accounts and credentials: opaque hashed tokens, the cookie, the lifetimes, the token prefix,
    credential management only from a session, no JSON sign-in, and the argon2id parameters and policy;
  - rate limits in memory, and the client IP behind trusted proxies.
- **Product spec:** amendment notes in §6.5 (no JSON auth routes) and §6.9 (`TRUSTED_PROXIES`), the way
  the balance-scale spec amended it.
- **Architecture:** a new `docs/architecture/accounts.md`; `http-api.md` (the authenticator, the schemes
  and the operations); the architecture README; `GLOSSARY.md` (session, personal access token, trusted
  proxy).
- **Devlog** entry and `.env.example`. (`THIRD_PARTY_NOTICES.md` lists the vendored agent skills only, so
  `golang.org/x/crypto` needs no entry there.)
- **PR body:** what was reused (`BasisPoints.Format`, `validText`, `finish` and `notFound`, `repo.inTx`,
  the status table) and `Closes #39`.

## 13. Left to the builder

- Package, type and port names, and where the cookie helper lives, as long as there is one copy.
- Code strings beyond those named here, following `<entity>.<rule>`.
- How often `last_seen_at` and `last_used_at` refresh, within the bounds above.
- How the limiter evicts keys.

Each one is recorded in the plan as it is made. Any that changes a public behaviour goes in the ADR.
