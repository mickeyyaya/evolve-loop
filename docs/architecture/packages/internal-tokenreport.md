# internal/tokenreport

> Plan: [token-telemetry-2026-10](../../plans/token-telemetry-2026-10.md), task T7. Caller: `evolve tokens report --source llm-calls` (`go/cmd/evolve/cmd_tokens.go`).

## Purpose

`internal/tokenreport` sums the rows of `llm-calls.ndjson` into one report. The report gives the token totals, the CWU, the CWU for each landed cycle (M2), the split by dimension and the share of unmeasured rows. The old phase-timing view gave 18.60 M cache-read tokens where the rows hold 26.25 M. This package reads the rows, so its total equals the row sum.

## Design

- **Row source.** `Build` reads each selected cycle through `llmcalls.ReadWorkspace`. A line that cannot be parsed counts as one unmeasured row, as in `cyclespend`.
- **Selection.** `--cycles LO-HI` takes the cycles in the range. `--waves LO-HI` takes the cycles of each wave. `--last N` is the default.
- **Wave bounds.** A wave holds the cycles from its `cycle_floor` up to the floor of the next wave. The last wave has no upper bound.
- **Inclusive floor.** The floor is inclusive here. `internal/wave` `Bounds.Holds` treats the floor as exclusive. The ACS fixture of cycle 2799 fixes the inclusive reading.
- **CWU.** `Weights.CWU` is `input + w_cw × cache write + w_cr × cache read + w_out × output`, in millions. The defaults are 1.25, 0.1 and 5.
- **Weights.** `LoadWeights` reads `telemetry.token_weights.<family>` from `policy.json`. A weight that the key omits keeps its default. A negative or unknown weight fails and names its key.
- **Family.** `WeightSet.For` maps the CLI of a row to its family through `llmroute.Family`. A family with no key uses the defaults.
- **M2.** It is the CWU of a window divided by its landed cycles. A cycle landed when its `run.json` has `shipped: true`. With no landed cycle, M2 is `null` in JSON and `not defined` in text. It is never 0.
- **Split.** `--by` takes `phase`, `profile`, `purpose`, `cli`, `family` and `model`. An empty value groups under `(unset)`, so the groups always sum to the totals. An unknown name fails and the error names it.
- **Unmeasured share.** A row whose `usage_status` is not `measured` is unmeasured. The report prints the share, also when it is 0.0%.
- **No `step` dimension.** The row of the ledger has no step field. The plan item T3 owns the turn ledger. The dimension waits for it.

## Verification

`go/internal/tokenreport` tests and `go/acs/cycle2799` drive the real `evolve tokens report`.
