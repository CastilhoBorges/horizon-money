# ADR-0017: The caller's identity enters through one slot, closed until accounts exist

## Status
Accepted

## Date
2026-11-30

## Context
The use cases and the HTTP API (#9) need to know who is calling, because every record belongs to a user
and every read is scoped to them. Accounts, sessions and personal access tokens arrive later, in #10, and
#10 depends on #9: its onboarding creates the first workspace through these use cases. So #9 had to ship
before any real login existed. The design is `docs/specs/2026-11-30-use-cases-and-http-api-design.md` §4.

## Decision
- **Use cases take the user id as a parameter**: `(ctx, userID, input)`. They never read it from the
  context, so the MCP door (#14) calls the same methods with the id from its token.
- **HTTP asks one `httpapi.Authenticator`** who is calling, in a middleware that runs on every operation
  declaring a security requirement, which is every `/api/v1` operation. A refusal is a 401 problem
  `auth.unauthenticated` with a `Bearer` challenge. A caller is put in the context, and its responses are
  sent with `Cache-Control: no-store`.
- **Production wires `httpapi.NoAccounts`**, which refuses every request. #10 replaces it with the
  session cookie and personal access tokens.
- **Nothing else selects an identity.** No env var, header or flag picks a test or development caller in
  the production binary. The integration tests build the router with their own fake authenticator.
- A unit test walks every operation in the OpenAPI document and checks it answers 401 with `NoAccounts`,
  so no route can skip the slot.

## Alternatives considered
- **A development identity from an env var or a header.** It allows curl at once, but it puts an
  insecure switch in a public, self-hosted app: one wrong variable in production opens every account.
- **Pulling personal access tokens into #9.** It gives a usable API at merge, but it grows a PR that
  already closes three issues, and it splits #10 in two.
- **Doing #10 first.** It is impossible, because #10's onboarding needs the workspace use case.

## Consequences
- Until #10 merges, a running server answers every `/api/v1` call with 401. No one can sign up before
  then, so nothing is lost.
- #10 implements `Authenticator` and changes one line in `cmd`; no use case changes.
- The access log and every log line of an authenticated request carry the user id (`internal/logging`).
