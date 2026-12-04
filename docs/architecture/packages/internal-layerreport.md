# internal/layerreport

> Plan: [layered-latency-2026-12](../../plans/layered-latency-2026-12.md), slice S2. Spec: [layered-latency](../layered-latency.md), sections 10 and 11. Callers: `evolve wave latency --layers` and `evolve wave change add`.

## Purpose

`internal/layerreport` reads the records of today and gives the layered report. It maps each cycle to a span tree and finds the critical path with `internal/critpath`. It collects one value for each cycle and segment. It compares the values with a reference through `internal/latverdict`.

## Design

- **Span adapter.** `TreeOf(cycle)` maps one `lanetime.Cycle` to spans:
  - the root `cycle-N` at layer L3 runs from the first phase start to the last phase end;
  - each phase span is a child of the root at L2;
  - each call of `llm-calls.ndjson` is an L0 `<phase> call` span under the phase that holds its start;
  - each `HOST_VERIFY_LOCK_WAIT` signal is an L0 `<phase> lock wait` span that ends at the time stamp and starts `wait_ms` before it.
- **Span ids.** An id names its parent, for example `cycle-7.build.1.lock.0`. The number after the phase is the index of the span in the cycle.
- **Path.** `PathOf(cycle)` runs `critpath.Analyze` with an overlap allowance of one second. The records have time stamps in whole seconds. A cycle that `critpath` refuses, for example a span that ends before it starts, is an error. `Collect` skips it and lists it in `Skipped`.
- **Values.** `Collect` keeps one value for each cycle and segment that is on the path. An L2 value is the wall time of the phase spans of the cycle, summed. An L0 value is the exclusive time of the span on the path. The L3 value is the lane time.
- **Rate.** A segment that is off the path of a cycle has no value for that cycle. The rate of a segment is the share of cycles that have it.
- **Residual.** For each phase, the residual is the exclusive time on the path divided by the wall time. It is the time that no named unit explains.
- **Report.** `Build(in, ref, noiseFloor)` gives one row for each segment, the lane row and the residual rows. L2 rows come before L0 rows, and the largest total comes first. A row has its p50 only when its n is 8 or more. A row has the verdict `no reference` when the reference has no value.

## Choices where the spec is silent

- A lock wait span is placed by the time stamp of its signal, and a call span by its start. A call that starts outside every span of its phase has no span.
- The L2 row shows the wall time of the phase, not its exclusive time. The residual row shows the exclusive share.
- The report prints the p50 only. The p90 needs 48 samples, and a wave rarely has them.
- The overlap allowance is one second, and it is a constant of the package.
- The adapter maps only the calls and `HOST_VERIFY_LOCK_WAIT`. The local-ci tiers, the host-verify hold times and the base-red times are in the L2 residual until a later slice maps them.
- `lanetime.Span.HoldsCall` and `HoldsLockWait` decide which phase holds a call or a lock wait. `Cycle.SpanOfCall` gives the last such span, because the stamp of a call is its start. `Cycle.SpanOfLockWait` gives the first such span, because the stamp of a lock wait is its end. The samples view and the layered report both take each record from these two methods.
- The caller passes the noise floor to `Build`. A row gives its delta in percent as `delta_pct`, the same unit as the ledger.
- The verdict values `no reference` and `not measured` live in `internal/latverdict` with the other verdicts.

## Invariants

- No function changes its input.
- Every function has 100% coverage.
- The package reads no file. The caller reads the records.
