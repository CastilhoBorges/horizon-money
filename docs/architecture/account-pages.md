# Account pages (`internal/adapter/web`)

The pages a person sees in a browser: sign-up, log-in, onboarding (the first workspace) and "connect
your agent". The design is `docs/specs/2026-11-30-account-pages-design.md`; the decisions are ADR-0011
(rendered by Go) and ADR-0022 (language, catalogue, CSP, CSRF). They sit on the accounts of
[`accounts.md`](accounts.md).

## Files

| Path | Holds |
|---|---|
| `pages.go` | `Deps`, `New`, `Register`, the headers every page sends, rendering, sessions and refusals |
| `handlers.go` | one handler per route |
| `view.go` | what templates read, and the page titles |
| `lang.go` | the page's language and the `hm_lang` cookie |
| `catalogue.go`, `messages/*.json` | every string, per language, under English keys |
| `number.go` | an amount typed the language's way, turned into decimal text |
| `next.go` | `localPath`, which keeps a redirect on this server |
| `templates/*.html` | the layout and one template per page |
| `static/` | `app.css`, `app.js` (a module), `money.js` (the balance mask) and `icon.svg` |

## Routes

| Route | Does |
|---|---|
| `GET /` | to `/login` signed out; to `/onboarding` without a workspace; to `/connect` otherwise |
| `GET`, `POST /signup` | sign up and sign in; closed (403) when `SIGNUP_ENABLED=false` |
| `GET`, `POST /login` | log in, then to `next` when it is a local path |
| `POST /logout` | end the session and clear the cookie |
| `GET`, `POST /onboarding` | the first workspace; D0 is today; a box marks the balance negative |
| `GET /connect` | the MCP URL (`APP_BASE_URL/mcp`), steps per client, the token list |
| `POST /connect/tokens` | a new token, shown once on this response |
| `POST /connect/tokens/{id}/revoke` | revoke, then back to the list |
| `GET /static/…` | the embedded files, revalidated on every load |

A signed-out visit to a page leads back to it after log-in (`next`); a form posted signed out does not,
since its path answers POST only, and each page's language switch links to the page's own GET address.

`cmd` builds the pages with `web.New` and mounts them through `httpapi.Deps.Pages`. They share the API's
request id, access line and `CrossOriginProtection`. They identify the user by the session cookie only.

## A form, end to end

1. `page` sets the CSP, `Referrer-Policy` and `Cache-Control: no-store`, and picks the language.
2. The handler checks the session where the page needs one, reads the form and calls one use case. The
   client IP comes from `httpapi.ClientIP`.
3. On success, it sets or clears the cookie and redirects with 303.
4. On a refusal, it shows the form again with the message, the field it concerns (`aria-describedby`)
   and the status of the shared table (`httpapi.StatusOf`). A rate-limit refusal adds `Retry-After`.

## Tests

| Suite | Where | Needs |
|---|---|---|
| Unit | `catalogue_test.go`, `render_test.go`, `lang_test.go`, `number_test.go`, `next_test.go` | nothing |
| Unit | `money.test.mjs` (`node --test`, in the CI tooling job) | Node |
| Integration | `pages_test.go`: the whole server over TLS with a cookie jar | `TEST_DATABASE_URL` |
