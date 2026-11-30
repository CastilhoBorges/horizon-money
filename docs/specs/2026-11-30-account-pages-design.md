# Account pages design (issue #10)

- **Date:** 2026-11-30
- **Status:** Approved
- **Closes:** #10, after #39 (`2026-11-30-accounts-api-design.md`) has merged
- **Builds on:** `2026-11-27-product-and-backend-design.md` (§4.2, §4.13b, §6.7, §6.9), ADR-0011,
  ADR-0017, ADR-0018 and the accounts API design
- **Skills consulted:** superpowers:brainstorming, golang-how-to, golang-security, tdd,
  documentation-and-adrs, frontend-design

## 1. Intent

A person opens their Horizon Money install in a browser and creates an account. They create their first
workspace, then leave with what their agent needs: the MCP URL and, when their tool asks for one, a
personal access token.

These pages are the only door that takes a password (accounts API design, decision 2). The OAuth
consent page (#13) and Google sign-in (#11) join them later. ADR-0011 has the Go server render them
without a frontend framework, and they stay plain until the web app restyles them.

## 2. Goals, non-goals, anti-goals

**Goals**
- Pages for sign-up, log-in, log-out, onboarding (the first workspace) and "connect your agent". The
  last one shows the MCP URL and the steps per client, and creates, lists and revokes tokens.
- pt-BR and en, with every string taken from a message catalogue whose keys are in English.
- A strict Content-Security-Policy. Every page works without JavaScript.
- Usable on a phone and with a keyboard or a screen reader.

**Non-goals**
- A profile or settings page. Settings and password changes go through the API until the web app.
- The consent page (#13), the Google button (#11), and "forgot password" by email (#12). Until #12, the
  log-in page says that whoever runs the install can reset a password.
- Storing the user's language (#12).
- A distinctive visual identity. That belongs to the web app.

**Anti-goals**
- An inline script or style, or an asset from another origin.
- A template string that is not in the catalogue.
- A personal access token readable again after the response that created it: not cached, not in a URL,
  not in a log.
- An open redirect through `next`.
- A password echoed back into a form.
- A business rule in a page handler.

## 3. Decisions taken with the maintainer

1. **Two PRs:** the accounts API (#39) first, then these pages.
2. **The pages are the only door for credentials;** the API has no JSON sign-in.
3. **Test seams:** as in section 10.
4. **The balance field has a money mask** instead of asking for a format (section 5).

## 4. Approaches considered (page mechanics)

| | Trade-off |
|---|---|
| **A. `html/template`, a catalogue, `CrossOriginProtection`, no JavaScript needed** (chosen) | Matches ADR-0011 and §6.7. A CSP of `'self'` holds easily. The forms stay plain. |
| B. A small JS library for partial updates (htmx and the like) | Smoother forms, but a vendored dependency and a looser CSP for four pages that do not need it. |
| C. Synchronizer CSRF tokens in every form | They also cover old browsers, but §6.7 already chose `CrossOriginProtection`, which needs no state. Tokens would add a stored secret per form for no gain on current browsers. |

## 5. Pages and flow

| Route | Does |
|---|---|
| `GET /` | Signed out → `/login`. Signed in → `/onboarding` while the user has no workspace, `/connect` otherwise. |
| `GET`, `POST /signup` | Name, email and password, plus a hidden timezone field (below). Success sets the session cookie and redirects (303) to `/onboarding`. With `SIGNUP_ENABLED=false`, the page says sign-up is closed and the `POST` is refused. |
| `GET`, `POST /login` | Email and password, with an optional `next`. Success sets the cookie and redirects to `next` or `/`. |
| `POST /logout` | Deletes the session, clears the cookie, and redirects to `/login`. |
| `GET`, `POST /onboarding` | The first workspace: name, currency and today's balance. D0 is today (§4.13b). It calls `Workspaces.Create`, then redirects to `/connect`. |
| `GET /connect` | The MCP URL (`<APP_BASE_URL>/mcp`), the steps per client, the user's tokens with a revoke button each, and a form to create one. |
| `POST /connect/tokens` | Creates a token and renders `/connect` with it shown once (200). There is no redirect, so the token is never in a URL. |
| `POST /connect/tokens/{id}/revoke` | Revokes it and redirects to `/connect`. |
| `GET /static/…` | The stylesheet and the one script, embedded in the binary. |

**Navigation**
- A signed-out visit to a signed-in page redirects to `/login?next=<path>`.
- A signed-in visit to `/login` or `/signup` redirects to `/`.
- `next` is followed only when it is a local path: it starts with one `/`, and not with `//` or `/\`.
  Anything else is ignored. The rule lives in one function, which #13 reuses for consent.
- The pages identify the user by the session cookie only. A bearer token means nothing here.

**Each handler calls one use case** (golden rule 8)
- Sign up, log in and log out, from #39.
- `Workspaces.Create` for onboarding. `GET /` uses `Workspaces.List` to choose where to send the user.
- `ListTokens` for `/connect`, plus `CreateToken` and `RevokeToken` for the forms.

**Forms**
- A refused form is shown again with a translated message. The status comes from the shared status table
  (`httpapi.StatusOf`): 422 for a broken rule, 401 for wrong credentials, 409 for a taken email, and
  429 with `Retry-After` when rate-limited.
- Fields keep what the user typed, except passwords.
- The client IP comes from the shared function of #39.
- **The timezone at sign-up** *(my call)*: a hidden field that `/static/app.js` fills from
  `Intl.DateTimeFormat().resolvedOptions().timeZone`. Without JavaScript it stays empty, and the use
  case keeps the default.
- **Onboarding's currency** *(my call)*: a three-letter text field, prefilled with `BRL`, with a
  `datalist` of common codes. #15 swaps it for the rate provider's list.
- **Onboarding's balance** (decision 4): a money mask. The person types digits only, and the field fills
  the amount from the cents up, in the page's language and with the currency field's decimals: `123456`
  shows `1.234,56` in pt-BR and `1,234.56` in en, and `123.456` for JPY. A typed `0` stays `0,00`. The
  placeholder is the empty amount (`0,00`), not an instruction.
  - A negative balance: a minus sign typed anywhere, or an "the balance is negative" box under the field,
    since phone keypads often have no minus key *(added after review)*.
  - The mask is `/static/money.js`, a module that `app.js` loads.
  - Without JavaScript, the field still takes the language's own format (`1.234,56` or `1234,56`;
    `1,234.56` or `1234.56`). One function in the page adapter turns it into the decimal text the use
    case parses, and refuses anything ambiguous, such as `12.5` in pt-BR.
- **"Connect your agent"** shows the steps for:
  - the Claude apps (add a custom connector with the URL; OAuth arrives in #13);
  - Claude Code (`claude mcp add --transport http …`, with the token header);
  - other clients (the URL and an `Authorization: Bearer` header).

  Until #14 merges, the URL is shown, but nothing answers there yet.
- Copy buttons are progressive enhancement from the same script. Without JavaScript, the text can still
  be selected.

## 6. Language

- **Choosing it, in order** *(my call)*:
  1. a `?lang=pt-BR` or `?lang=en` link, which also sets an `hm_lang` cookie (one year, `SameSite=Lax`);
  2. that cookie;
  3. `Accept-Language`, where any `pt*` gives pt-BR and any `en*` gives en;
  4. en, which a visitor who reads neither is more likely to follow.
- Every page offers the switch, and `<html lang>` follows the choice.
- **Catalogue:**
  - one embedded JSON file per language, with flat English keys such as `signup.title` and
    `error.user.email_taken`;
  - named placeholders such as `{name}`;
  - templates read it through one function, `t`.
- **Every domain error code has a message in both languages** (`error.<code>`), so a page can show any
  refusal. A test walks `domain.Errors()` to check it.

## 7. Security headers and caching

- **Every page sends:**
  - `Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self';
    form-action 'self'; frame-ancestors 'none'; base-uri 'none'`;
  - `Referrer-Policy: same-origin`;
  - `Cache-Control: no-store`, because pages hold personal data and, once, a token.
- **`form-action 'self'`** will need the OAuth client's redirect added on the consent page (#13); this
  spec notes it for that issue.
- **Static files** are cacheable and carry `X-Content-Type-Options: nosniff`.
- **CSRF:** the `CrossOriginProtection` of #39 refuses every cross-origin `POST`. The forms need no tokens.
- **Password fields** use `autocomplete="current-password"` or `"new-password"`, and the email field
  `autocomplete="email"`.
- The `/api/docs` page keeps its own policy. This one covers the account pages only.

## 8. Look and accessibility

- **One stylesheet** and a system font stack, with no web fonts. That means no outside request, no file
  to license, and less to restyle when the web app arrives *(my call)*.
- **A small token set:** 4–6 named colours and one type scale, chosen for a calm, plain money tool. Before
  the PR leaves draft, the maintainer sees a screenshot of each page in both languages and on a phone.
- **The floor:**
  - works from 320 px wide;
  - visible keyboard focus;
  - every input has a `<label>`;
  - errors are listed at the top of the form and tied to their fields with `aria-describedby`;
  - WCAG AA contrast;
  - no motion.
- **Copy:** plain, in the active voice, and in sentence case. Buttons name what they do ("Create
  account", "Sign in", "Create workspace", "Create token"), and the confirmation uses the same verb.

## 9. Code shape

- **A new adapter, `internal/adapter/web`** (product spec §6.1): handlers, embedded templates, the
  catalogues and the static files.
- **It mounts on the same server as the API**, behind the same request id, access line and
  `CrossOriginProtection`.
- **Reused from #39:** the cookie helper, the client IP function and the status table.
- **`APP_BASE_URL`** is already in `internal/config` (#39, where it is checked against `COOKIE_SECURE`).
  The pages build the MCP URL from it.

## 10. Testing (strict TDD; seams agreed with the maintainer)

| Seam | Catches | Leaves out |
|---|---|---|
| Catalogue unit | both languages have the same keys; every key a template uses exists; every domain error has a message | the quality of the wording |
| Rendering unit, no Docker | every page renders in both languages with its headers; no template holds an inline `<script>`, a `style` attribute or an outside URL | the look |
| Language unit | `?lang`, the cookie, `Accept-Language`, the fallback | — |
| Local number unit | the pt-BR and en formats, and malformed input | — |
| Money mask unit (`node --test`, in the CI tooling job) | digits filling from the cents, grouping per language, the currency's decimals, the minus sign | the caret and the browser's events, checked by hand |
| `next` unit | local paths pass; `//host`, `/\host`, `https://…` and the like are dropped | — |
| **Pages through `httptest` on a real Postgres** (`integration`) | sign-up sets the cookie with its flags; onboarding creates the workspace, which the API then lists; `/connect` shows the MCP URL; a created token is shown once and works as a bearer on the API; revoking; log-in gives one error for both wrong cases; sign-up closed; log-out ends the session; the 429 page; a signed-out visit goes to log-in with `next`; a cross-origin form `POST` is refused | the look, which the maintainer reviews from screenshots |

## 11. Docs

- **ADR:** the account pages' language choice, the catalogue format, the CSP, and CSRF without tokens.
- **Architecture:** a new `docs/architecture/account-pages.md` and the architecture README.
- **Glossary:** "connect your agent", if it is missing.
- **`.env.example`:** `APP_BASE_URL` already has an entry; its note now names the pages and the MCP URL.
- **Devlog** entry; the PR body says what was reused and `Closes #10`.

## 12. Left to the builder

- Template and handler names, the layout template, and how the catalogue is loaded.
- The token set and the stylesheet, within section 8.
- The exact wording in both catalogues, following the copy rules above.
