# ADR-0020: Accounts: hashed sessions and personal access tokens, no JSON sign-in

## Status
Accepted

## Date
2026-11-30

## Context
Until #39, the API answered every call with 401: `httpapi.NoAccounts` held the identity slot closed
(ADR-0017). Accounts need passwords, browser sessions and tokens for scripts and agents. The product
spec (§6.7) fixed argon2id, opaque hashed sessions in an `HttpOnly`, `SameSite=Lax` cookie, and named
personal access tokens stored as SHA-256. It left the lifetimes, the token format, which credential may
do what, and the JSON routes to the builder. The design is
`docs/specs/2026-11-30-accounts-api-design.md`.

## Decision
- **No JSON sign-up, log-in or log-out.** The account pages (#10) are the only door that takes a
  password; the future web app signs in through them (ADR-0011). The API keeps `/me`, `/me/password`
  and `/me/tokens`. This amends the `/auth/*` suggestion of product spec §6.5.
- **Passwords:**
  - argon2id with OWASP's parameters (19 MiB, 2 passes, parallelism 1), stored as PHC strings, so a
    log-in rehashes a password made with older parameters;
  - at most four hashes at a time;
  - 15 to 128 characters with no composition rules, after NIST SP 800-63B-4 for a single factor.
    There is no list of common passwords yet.
- **Opaque tokens:** 128 random bits (`crypto/rand.Text`). Only their SHA-256 is stored, and lookups go
  by it.
  - A personal access token reads `hm_pat_…`, so the authenticator can route a bearer token and secret
    scanners can spot a leak.
  - Tokens have no expiry and no scopes in v1. Revoking deletes the row.
- **Sessions** end after 30 days without use or 90 days after creation.
  - The cookie is `__Host-hm_session` (`Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`), and its
    `Max-Age` is the 90 days. The server never rewrites it and enforces the idle limit on its own.
  - With `COOKIE_SECURE=false` it is `hm_session`, and start-up refuses that value with an https
    `APP_BASE_URL`.
  - A log-in always starts a new session. A password change ends the user's other sessions, and the
    operator's `users reset-password` ends all of them.
- **The authenticator:** `Authorization: Bearer hm_pat_…` is a token caller, and with no
  `Authorization` header the session cookie is read. A request that has an `Authorization` header never
  falls back to the cookie.
- **A credential cannot mint credentials.** `/me/password` and `/me/tokens` declare only the `session`
  scheme, and a token there gets 403 `auth.session_required`. Every other operation declares both
  schemes.
- **CSRF:** `http.CrossOriginProtection` wraps the whole server, since a cookie now authenticates the
  API. Clients that send no browser headers pass.
- **Log-in says nothing about which part was wrong.** An unknown email, a wrong password and an account
  without a password all give `auth.invalid_credentials`, after the same amount of hashing.

## Alternatives considered
- **JSON log-in next to the pages.** It would make curl sign-in easy, but it is a second password door
  to rate-limit and protect. Scripts have personal access tokens for that.
- **Signed, stateless session cookies.** They would need no table, but they cannot be revoked one by one
  or ended by a password change.
- **A sliding cookie rewritten on use.** Every API response would carry a `Set-Cookie`. A cookie that
  lives as long as the absolute limit, with the idle limit kept on the server, gives the same result.
- **Tokens that can manage tokens.** It is convenient for scripts, but a leaked token could then keep
  itself alive forever.

## Consequences
- `cmd` wires `httpapi.Credentials`. `NoAccounts` stays for the OpenAPI document and the unit tests.
- An `Authenticator` now returns a `Caller` (the user id, plus the session when there is one) and an
  error that is `app.ErrUnauthenticated` for a refusal. Any other error is a 500.
- Nobody can sign up until the account pages (#10) merge.
- #13 gives OAuth access tokens their own prefix, and the authenticator routes them.
