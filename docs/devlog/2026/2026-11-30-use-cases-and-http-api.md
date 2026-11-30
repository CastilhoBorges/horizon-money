# Use cases and HTTP API

**Date:** 2026-11-30

## What happened

- Designed #9 with the maintainer (`docs/specs/2026-11-30-use-cases-and-http-api-design.md`) and built
  it in one PR together with #32 and #33.
- **Domain (#32 and more).**
  - The limits only the schema enforced now live in `internal/domain`, with codes, so the doors answer
    with a 4xx.
  - `Amount.Rescale` keeps the written number when a workspace changes currency.
  - `SeriesGroup.Edit` and `Delete` plan `this`, `following` and `all` changes.
  - `MovementLines` expands series with their edits, and `NewLedger` now reuses it.
  - Every error code is registered, so the doors can prove they classify them all.
- **Persistence (#33).**
  - Migrations take a session lock.
  - Rule refusals run in a savepoint.
  - A corrupt row is `port.ErrCorrupt`.
  - Client cancels are not logged as errors.
  - `ListForWorkspace` returns `ErrNotFound` for a stranger's workspace.
  - `transfers(user_id)` is indexed (`00003`).
  - New: `Workspaces.HasData` and `Movements.ReplaceEdits`.
- **Use cases.** `internal/app` holds workspaces (with the forecast), tags, movements, transfers, checked
  days and the read views, each taking the caller's user id as a parameter.
- **HTTP.**
  - `/api/v1` runs on Huma, with RFC 9457 problems, a request id and one access line per request.
  - A committed `openapi.json` is written by `horizon-money openapi` and checked by CI.
  - Every call is a 401 until accounts exist (ADR-0017).
- ADR-0017, ADR-0018 and ADR-0019 record the decisions.

## Learned

- #10's onboarding needs the workspace use case, so #9 had to come first. The identity slot let it ship
  without a dev-mode switch.
- A currency change of a workspace without data looked like it needed a rate. It does not: the user picked
  the wrong label, and the written numbers are already right.
- A date change on a series quietly orphaned occurrence edits keyed by the old dates. Keying them by
  position keeps the spec's promise that individual edits survive an `all` edit.
- Huma does not read path parameters from an embedded struct; an input struct names them itself.
- Decoding JSON into a reused Go value keeps the fields a response leaves out. Tests decode into a fresh
  value each time.
