# Balance scale

**Date:** 2026-11-28

## What happened

- Designed the balance scale with the maintainer (`docs/specs/2026-11-28-balance-scale-design.md`) and
  built it for #36:
  - a day's `status` now has five levels, `comfortable`, `ok`, `low`, `negative` and `critical`;
  - each workspace stores three lines (`domain.BalanceScale`), preset from its currency on create
    (2,000 / 1,000 / -1,000 in major units);
  - `BalanceScale.Validate` refuses lines out of order with `workspace.balance_thresholds_out_of_order`,
    and the workspace repository checks it before writing.
- Migration `00002_balance_scale.sql` adds the two new columns and the ordering `CHECK`, and drops the
  old column default.
- ADR-0016 records the decision and supersedes ADR-0012 decision 1.

## Learned

- Screenshots of a reference app pinned one line exactly: a balance falling by the daily forecast turned
  from strong green to light green right as it crossed 2,000.
- Rating the balance against the coming outflows looked automatic, but it reads as a prediction. The
  projection already predicts, so the status only needs to rate the number.
- A default that depends on the currency's scale cannot be a column default. The repository writes it
  on create, and the migration leaves old rows with their previous three levels instead of repeating
  the currency scales in SQL.
