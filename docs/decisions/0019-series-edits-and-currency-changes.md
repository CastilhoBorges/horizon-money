# ADR-0019: Series edits under a date change, and currency changes that keep the written numbers

## Status
Accepted

## Date
2026-11-30

## Context
ADR-0012 fixed how an occurrence edit is stored (a full snapshot keyed by the date the series produced)
and that a `following` split keeps the anchor day. Building the use cases (#9) raised two questions the
product spec leaves open, both of which change stored money. The design is
`docs/specs/2026-11-30-use-cases-and-http-api-design.md` §3 and §5.
- What happens to a series, and to its edited occurrences, when a `following` or `all` edit changes the
  date?
- A workspace may change currency while it has no movements or transfers, but its initial balance, its
  balance-scale lines and its forecast categories are stored in the old currency's minor units.

## Decision
**Scoped edits** (`domain.SeriesGroup.Edit` and `Delete`, a pure plan the use case writes in one
transaction):
- An edit carries only the fields it changes. With `this` it may change date, amount, description and
  tags. With `following` and `all` it may also change the type. The frequency and the installment count
  never change by edit.
- `following` reaches the occurrence and every later occurrence of the group, later halves included.
  `all` reaches every half.
- A date change moves the rule: monthly series and installments take the new day of the month, weekly
  series the new weekday, and daily series the same shift in days. An end date moves with the rule, so
  the series keeps its number of occurrences.
- Occurrence edits stay attached **by position**: the n-th occurrence keeps its edit, re-keyed to the date
  the moved rule produces. The snapshot itself keeps its own date and amount (ADR-0012 §5). A `following`
  split moves the edits from the split point to the new half.
- The addressed occurrence's own edit takes the changed fields too, so the occurrence the user picked
  shows what they asked.
- The scope is checked first: a missing or unknown scope is `series.scope_unknown` before anything else.

**Currency changes** (decided with the maintainer):
- While a workspace has no movements or transfers, changing its currency keeps every stored amount's
  written number. 250.00 BRL becomes 250.00 USD, and 2,000.00 BRL becomes ¥2,000.
- `Amount.Rescale` moves an amount between scales without rounding. An amount with more decimals than the
  new currency has refuses the whole change with `amount.too_many_decimals`, and nothing is written.
- Once the workspace has data, the change is refused with `workspace.currency_frozen` (409).

## Alternatives considered
- **Clearing the edits a date change touches.** It is simpler, but the spec promises that individually
  edited occurrences keep their edit.
- **Moving each kept snapshot by the same shift.** It changes dates the user set by hand.
- **Requiring the amounts again on a currency change, or fixing the currency at creation.** Both are more
  explicit, but the usual case is a currency picked by mistake, where the written numbers are already
  right. Converting at a rate would invent one (golden rule 9).

## Consequences
- `port.Movements.ReplaceEdits` writes a half's whole edit set, which is the simplest write for a plan
  that re-keys, moves and clears edits.
- A rule moved past the end of a month (day 31 to day 30, say) takes the new day in every month. That is
  what the user asked for on the occurrence they edited.
- Extends ADR-0012; it supersedes none of its decisions.
