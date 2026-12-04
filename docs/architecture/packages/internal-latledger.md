# internal/latledger

> Plan: [layered-latency-2026-12](../../plans/layered-latency-2026-12.md), slice S2. Spec: [layered-latency](../layered-latency.md), section 9. Callers: `evolve wave change add | list | show` and `evolve wave latency --layers`.

## Purpose

`internal/latledger` holds the ledger of changes. Each row says which change moved which segment, by how much and with what n. It also holds the rules that say what counts as a gain.

## Design

- **Store.** `Store{Path}` appends one JSON row for each line to `.evolve/latency/changes.ndjson`. It never rewrites a row. `List` reads all rows and names the line of a bad row.
- **Row.** `NewRow(spec, baseline, after)` computes a row from two samples. For each side it stores the waves, n, p50 and the samples. It also stores the delta in seconds and in percent, the two p values and the noise floor.
- **Verdict.** A row with no sample on a side has the verdict `not measured`. A row of the method `shadow` has the verdict `UNKNOWN`, because a shadow time is a prediction. Any other row takes the verdict of `internal/latverdict`. The case `n too small` becomes `UNKNOWN`.
- **No row.** `StatusOf(rows, id)` gives `not measured` for a change that has no row. A report never calls such a change a gain.
- **Gain.** `Row.Gain` is true only for the verdict `DIFFERENT` with a negative delta. `Row.Loss` is true only for `DIFFERENT` with a positive delta. `Gained(rows, id)` reads the latest row of the change.

## Choices where the spec is silent

- The latest row of a change speaks for the change. A later row can replace an earlier `UNKNOWN`.
- The row keeps the samples, so `show` can print them and a reader can check the verdict.
- The row has no p90, no interval, no `context` and no `confounded_with`. The first measured wave can add them.
- The landing wave of a row is the recorded wave just before the first wave after the change. The baseline is up to three closed waves before the landing wave. The `evolve` verb finds the baseline with the same function as the report reference.
- The caller passes the noise floor in `Spec.NoiseFloor`, and the row stores it. The value `not measured` lives in `internal/latverdict`.

## Invariants

- The store only appends.
- Every function has 100% coverage.
