# ADR-0016: A five-level balance scale with preset lines per workspace

## Status
Accepted

## Date
2026-11-28

## Context
The horizon paints each day by how healthy its end balance is. The product spec (§4.9) had three
statuses: `negative`, `low` and `ok`. ADR-0012 decision 1 set `low` as `0 ≤ end < low_balance_threshold`,
with a default threshold of 0, so a new workspace never showed a warning. A reference app the maintainer
used rates the same balance on five levels, from dark red to strong green, and works with no setup.
The full design is `docs/specs/2026-11-28-balance-scale-design.md`.

## Decision
- A day has one of five statuses: `comfortable`, `ok`, `low`, `negative` and `critical`.
- Each workspace stores three lines (`domain.BalanceScale`). Zero is a fixed fourth line, so a balance
  below zero is always `negative` or `critical`.
- The lines must hold `critical ≤ 0 ≤ low ≤ comfortable`. Out of order is refused with
  `workspace.balance_thresholds_out_of_order`, and a Postgres `CHECK` is the second lock. Equal lines are
  allowed and empty the status between them.
- A new workspace starts at 2,000 / 1,000 / -1,000 in its currency's major units
  (`domain.DefaultBalanceScale`). The repository writes them on create, because a currency-dependent
  default cannot be a column default.
- The status rates the balance alone. It predicts nothing: the projection already does that.
- This supersedes ADR-0012 decision 1.

## Alternatives considered
- **Lines relative to the coming outflows** ("the balance covers 60 days of spending"). The maintainer
  rejected it: it reads as a prediction the balance cannot make, and one large expense would repaint
  the whole horizon.
- **Lines relative to the lowest and highest balance on screen**, like a spreadsheet color scale. The
  same balance would change color as the visible months change.
- **Lines the user must fill in before they work.** The scale would show nothing useful on a new
  workspace.

## Consequences
- The web app maps the five statuses to colors. The API and MCP return only the codes.
- The ±1,000 defaults are estimates. The reference app only bounded these lines, so they may move once
  real use shows better values.
- Workspaces created before migration `00002` (development databases only) keep their old three levels:
  the comfortable line takes the old low line, and the critical line sits at zero.
