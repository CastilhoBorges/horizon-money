# Account pages

**Date:** 2026-11-30

## What happened

- Built the second half of #10 on the accounts API (#39): the pages a person signs up and connects an
  agent with, in `internal/adapter/web`.
  - Pages: sign-up, log-in, log-out, onboarding (the first workspace, D0 today) and "connect your agent"
    (the MCP URL, the steps for the Claude apps, Claude Code and other clients, and personal access
    tokens).
  - pt-BR and en from JSON catalogues with English keys. Every domain error has a message in both.
  - A strict CSP, and no inline script or style. Static files are revalidated on every load.
  - The pages work without JavaScript. With it, the balance field is a money mask, the sign-up sends the
    browser's time zone, and copy buttons appear.
- They mount on the API's server, behind its request id, access line and `CrossOriginProtection`.
- ADR-0022 records the language choice, the catalogue, the CSP and CSRF without tokens.

## Learned

- A test that strips template actions and tags and finds no letter left keeps every word in the
  catalogue, more cheaply than reviewing templates by eye.
- `max-age` on static files kept an old stylesheet in the browser during the screenshots. Revalidating
  on every load costs a few kilobytes and rules out stale styles after an upgrade.
- The maintainer preferred a money mask to a format hint for the balance: digits only, cents first, the
  currency's decimals. Without JavaScript the server still reads the language's own format.
- The page that shows a new token leaves out the token list, so its handler calls one use case.
