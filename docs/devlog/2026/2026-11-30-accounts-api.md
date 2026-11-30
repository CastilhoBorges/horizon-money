# Accounts API

**Date:** 2026-11-30

## What happened

- Designed #10 with the maintainer and split it in two: this accounts API (#39), then the account pages
  (#10). Both designs are in `docs/specs/2026-11-30-accounts-api-design.md` and
  `2026-11-30-account-pages-design.md`.
- **Credentials.** Migration `00004` adds `users.password_hash`, `sessions` and
  `personal_access_tokens`. Only hashes are stored: argon2id for passwords, SHA-256 for 128-bit tokens.
- **Use cases.** A new `app.Accounts` service:
  - signs up, logs in and logs out;
  - identifies sessions and personal access tokens;
  - edits the user's settings;
  - changes and resets passwords;
  - creates, lists and revokes tokens.

  Rate limits per IP and per account sit behind a port, with token buckets in memory.
- **HTTP.**
  - `httpapi.Credentials` replaces `NoAccounts` in `cmd`. It reads a token from the `Authorization`
    header, or else the session cookie.
  - `/me`, `/me/password` and `/me/tokens` are new. Changing the password and managing tokens take a
    session only.
  - `CrossOriginProtection` wraps the server, and rate-limit refusals carry `Retry-After`.
- **CLI.** `horizon-money users reset-password <email>` prints a new random password and ends the
  account's sessions.
- **Config.** `SIGNUP_ENABLED`, `COOKIE_SECURE`, `TRUSTED_PROXIES` and `APP_BASE_URL`. The cookie
  setting must agree with the URL's scheme.
- ADR-0020 and ADR-0021 record the decisions.

## Learned

- With no JSON sign-in, sign-up and log-in have no door until the pages. Testing the use cases against
  Postgres, with depguard exempting test files in `internal/app`, kept them under test anyway.
- An authenticator that turns every error into a 401 would hide a database outage as "sign in again". It
  now tells `app.ErrUnauthenticated` apart from a failure, which is a 500.
- A cookie whose lifetime is the absolute limit, with the idle limit kept on the server, needs no
  `Set-Cookie` on every API response.
- `COOKIE_SECURE=false` in `.env.example` would follow anyone who copies it into an https install. The
  start-up check against `APP_BASE_URL` turns that mistake into a clear error.
- The review found that counting a failure only after the hash let concurrent guesses pass an empty
  budget. Spending first and refunding on success closes it, and needed a limiter that can refund.
- A `go build ./cmd/horizon-money` run inside `apps/api` writes the binary there; one was committed by
  mistake. The path is now ignored.
