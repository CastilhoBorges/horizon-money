# Balance scale: five levels for each day's balance

- **Date:** 2026-11-28
- **Status:** Draft
- **Amends:** `2026-11-27-product-and-backend-design.md` §4.3 (workspace settings), §4.9 (day status) and §7.1
- **Builds on:** ADR-0012 (decision 1 is superseded), the domain package as built (`internal/domain/ledger.go`)
  and the persistence design (`workspaces.low_balance_threshold`)
- **Skills consulted:** superpowers:brainstorming, documentation-and-adrs, supabase-postgres-best-practices

## 1. Intent

The horizon paints each day by how healthy its balance is, so a glance at the coming months shows where
money gets tight. A reference app the maintainer used works this way, and the maintainer wants the same
behavior here.

Today the spec has three levels: `negative`, `low` and `ok`. The reference app has five, a scale from
dark red to strong green. The status tells how big the balance is on that day. It is not a prediction.
The prediction is already in the balance: the projected end balance (§4.9) includes the daily forecast
on future days, recurring card bills and expenses on their dates, savings and transfers.

## 2. Goals, non-goals, anti-goals

**Goals**
- Five statuses per day, computed by the domain from the day's end balance (§4.9).
- The boundaries are preset when a workspace is created, so the scale works with no setup. They can be
  edited later.
- HTTP and MCP return the same status, so an agent can say "on the 14th you go into dark red".

**Non-goals**
- The colors themselves. The web app (phase 2) maps each status to a color. The API returns codes.
- A smooth gradient inside a level. The web app may add one later without an API change, because it
  can read the boundaries.

**Anti-goals**
- A status that tries to predict spending the projection does not know about.
- A scale that needs configuring before it shows anything useful.

## 3. The rule

`end` is the day's end balance (§4.9). The workspace has three boundaries, in its currency's minor units.

| Status | Color in the reference app | Condition | Default boundary |
|---|---|---|---|
| `comfortable` | strong green | `end ≥ comfortable_balance_threshold` | 2,000.00 |
| `ok` | light green | `low_balance_threshold ≤ end < comfortable_balance_threshold` | 1,000.00 |
| `low` | yellow | `0 ≤ end < low_balance_threshold` | |
| `negative` | light red | `critical_balance_threshold ≤ end < 0` | -1,000.00 |
| `critical` | dark red | `end < critical_balance_threshold` | |

- **Zero is fixed.** A balance below zero is always red, so the line between yellow and light red is
  not a setting.
- **Ordering:** `critical_balance_threshold ≤ 0 ≤ low_balance_threshold ≤ comfortable_balance_threshold`.
  Equal values are allowed and empty the level between them. For example, `low = comfortable` removes
  light green. Out of order is refused with `workspace.balance_thresholds_out_of_order`. A Postgres
  `CHECK` is the second lock.
- **Defaults:** the same number in every currency's major units (2,000.00 BRL is `200000`, 2,000 JPY is
  `2000`). They are written when the workspace is created. The 2,000 line is the one observed in the
  reference app. The ±1,000 lines are estimates: the maintainer's examples only bounded them, from a
  few hundred up to just under 2,000 on the positive side, and from a few hundred to a few thousand
  below zero.
- **A type filter does not change the status.** The balance table filtered to one type (§4.12) still
  rates the end balance.
- **Checked against the reference app.** With the defaults, every balance in the maintainer's examples
  gets the same color as in the reference app.

## 4. Approaches

1. **Fixed boundaries per workspace, preset by the app (chosen).** Easy to explain, and it matches
   the reference app. The cost is two new settings.
2. **Relative to the coming outflows** ("the balance covers 60 days of spending"). Rejected by the
   maintainer. It reads as a prediction the balance cannot make. A big expense next week would also
   repaint the whole horizon.
3. **Relative to the lowest and highest balance on screen**, like a spreadsheet color scale. Dropped,
   because the same balance would change color as the visible months change.

## 5. What changes

- **Domain:**
  - `Status` gains `comfortable` and `critical`. `ok`, `low` and `negative` keep their names, with the
    narrower meanings above.
  - `Ledger.LowThreshold` becomes the three boundaries.
  - A function gives the defaults for a currency.
  - The ordering check and its error code.
- **Schema:**
  - A new migration adds `comfortable_balance_threshold` and `critical_balance_threshold` (`bigint not
    null`) to `workspaces`.
  - It adds the ordering `CHECK`.
  - `low_balance_threshold` keeps its name and meaning. Only its default changes.
- **Doors (#9, #14):** the workspace DTO reads and updates the three boundaries. Every day row carries
  `status`.
- **Docs:**
  - a new ADR supersedes ADR-0012 decision 1, and ADR-0012's status line points to it;
  - the product spec gets a one-line pointer at §4.3 and §4.9;
  - the glossary gets the five statuses.

## 6. Left to the builder

- Migration mechanics. A currency-dependent default cannot be a plain column default. The use case
  writes the defaults on create. Suggested: the migration backfills any existing rows from each
  workspace's currency, then drops the column defaults. Before v0.1 there is no production data.
- DTO field names and the MCP tool shape for editing the boundaries.
- Whether the work lands before #9 or inside it. Suggested order: after #31 merges and before #9, as one
  small PR, so #9 exposes the five statuses from the start.
