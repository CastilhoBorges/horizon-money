# ADR-0022: Account pages: the language, the message catalogue, a strict CSP and CSRF without tokens

## Status
Accepted

## Date
2026-11-30

## Context
The account pages (#10) are server-rendered by Go (ADR-0011) in pt-BR and en, and golden rule 2 takes
every string they show from a message catalogue with English keys. The product spec (§6.7) asks for a
strict Content-Security-Policy and CSRF-protected forms. It names `http.CrossOriginProtection` for
cross-site requests. It leaves open how a page picks its language, what the catalogue looks like, and
whether forms also need tokens. The design is `docs/specs/2026-11-30-account-pages-design.md`.

## Decision
- **Language.** A page picks its language in this order:
  1. a `?lang=pt-BR|en` link, which every page offers and which a year-long `hm_lang` cookie remembers;
  2. that cookie;
  3. `Accept-Language`, through `golang.org/x/text/language`, so any `pt*` is pt-BR and weights count;
  4. English, which a visitor who reads neither is likelier to follow.

  The user's language is not stored yet; #12 adds it when emails need it.
- **Catalogue.**
  - One embedded JSON file per language, with flat English keys (`signup.title`,
    `error.user.email_taken`) and named `{placeholders}`. Templates read it through `t` and `msg`.
  - Every domain error code has a message in both languages.
  - Tests keep the two files' keys equal, check every key a template names, and allow no letter in a
    template outside an action.
- **CSP.** Every page sends `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self';
  form-action 'self'; frame-ancestors 'none'; base-uri 'none'`, plus `Referrer-Policy: same-origin` and
  `Cache-Control: no-store`.
  - Pages load one stylesheet and one module script from `/static/`. A test refuses an inline script, a
    style attribute, an event handler or an asset from another origin in any template.
  - Static files are revalidated on every load (`no-cache`), so an upgrade never leaves stale styles.
- **CSRF.** `http.CrossOriginProtection` (ADR-0020) refuses every cross-origin `POST`; forms carry no
  token.
- **JavaScript is an enhancement.** Every page works without it. With it:
  - the sign-up form sends the browser's time zone;
  - copy buttons appear;
  - the error summary takes focus;
  - the balance field is a money mask: the person types digits and the field writes the amount in the
    page's language, with the currency's decimals. A box beside it marks the balance negative, for
    keypads without a minus key;
  - a form posts once: its submit button is disabled until the browser comes back to the page.
- **Pages call one use case each.** The page that shows a new token leaves the token list out and links
  to it, rather than calling a second use case.

## Alternatives considered
- **The language from the user's profile.** It needs a stored language, which only #12's emails need,
  and the sign-up and log-in pages have no user yet.
- **Go-defined catalogues or gettext files.** Go maps hide translations in code. gettext adds a toolchain.
  JSON keeps each language in one file that translators can read.
- **Synchronizer CSRF tokens.** They also cover old browsers, but they add per-form state.
  `CrossOriginProtection` covers every browser since 2023 without state, and §6.7 already chose it.
- **A JS library for partial updates (htmx and the like).** It would make smoother forms, but it brings
  a vendored dependency and a looser CSP for four pages that do not need it.

## Consequences
- A new string means a key in both JSON files; the tests fail until both exist.
- The consent page of #13 needs the OAuth client's redirect in `form-action`, and reuses the `next` rule
  (`localPath`) for where log-in leads.
- The web app (Next.js) signs in through these pages (ADR-0011), and can restyle them later.
