# internal/lanetime

> Plan: [wave-latency-2026-10](../../plans/wave-latency-2026-10.md) (D7, W0). Research: [wave-latency-2026-10](../../research/wave-latency-2026-10.md) (F2.1, F3.1, F3.2, F4.1). Operator use: [wave-operations.md](../../operations/wave-operations.md) §2. The verb: `evolve wave latency` in [cmd-evolve.md](cmd-evolve.md).

## Purpose

`internal/lanetime` measures where the time of a wave goes. The research of 2026-10-19 did this with a script outside the repository, and no one can run it again. This package holds the same measures as code that a test pins.

The package is a leaf. It imports the standard library only, and it must not import `internal/core`. It reads files and writes none.

## Terms

- **Slot-hour:** one slot for one hour. Capacity is the `target` of the pool in each time slice. Use is its `live`.
- **Lane time:** the wall time of a cycle, from its first `phase.dispatched` to its last `phase.outcome` or `phase.aborted`.
- **Model time:** the part of a phase span that `llm-calls.ndjson` covers with a call of the same phase.
- **Host time:** the phase span minus the model time. The host runs the deterministic gates in it.
- **Lock wait:** the host time that a run waited at the host verification lock. It comes from `HOST_VERIFY_LOCK_WAIT` signals in the span.
- **Gate time:** the time from the end of a call to the next event. The next event is the start of the next call of the same span, or the end of the span.

## Design

| Measure | Function | Source | Rule |
|---|---|---|---|
| Slot use | `SlotUse(samples, from, to, now)` | `LOOP_ORCH_*` signals with `fields.live` and `fields.target` (`ReadSamples`) | Each sample holds until the next one. The last sample holds until `to`. When `to` is zero, it holds until `now`, and never ends before the last sample. A zero `now` ends the window at the last sample. `evolve wave latency` and `evolve wave layers` pass the clock of the command. Average live lanes is the used slot-hours over the window hours. |
| Wave samples | `WaveSamples(samples, pid, from, to)` | the samples of a wave and its time window | A wave with a pid gets the samples of that pid and a cleared `from`. A wave with no pid keeps all samples and the window. It returns the samples, `from` and `to`. `evolve wave latency` and `internal/pipelinerates` both call it. |
| Idle slot-hours for each cause | `IdleUse(samples, from, to)` | `LOOP_ORCH_POOL_IDLE` and `LOOP_ORCH_POOL_UNDERFILLED` samples. `Sample` carries `Code` and `Cause` (`fields.cause`). | The same window and the same hold rule as `SlotUse`. A sample adds `target` − `live` free slots times its hold hours to its cause. An idle event with no cause counts as `unknown`. A zero-length or negative span adds nothing, and no span goes past `to`. |
| Lane time by phase, model and host split, lock wait, gate time | `Phases(cycles)` | `signals.ndjson` and `llm-calls.ndjson` of each run dir (`ReadCycles`) | A span opens at the first `phase.dispatched` of a phase. The next `phase.outcome` or `phase.aborted` of that phase closes it. Each positive `HOST_VERIFY_LOCK_WAIT` signal adds its `wait_ms` to `lock_wait` of the first span that holds its time, clamped to `host`. The share is the span time over the total lane time. The gaps between spans are one row. |
| Share with the null rule | `Share(part, whole)` | two counts | A whole of 0 gives null (a nil pointer), never 0. `internal/integration` calls it for `p_int` and the flake share (throughput T0, R-T0.5). |
| Lane time to a PASS per CLI family | `LaneTimeToPass(cycles, last)` | the same run dirs | See the next section. |

## The input of W4

`LaneTimeToPass(cycles []Cycle, last int) []FamilyLane` is the measure that D4 of the plan imports. `DefaultBuilds` (20) is the window.

W4 must call only this pure function. The caller reads the run dirs, at the loop boot or at a wave boundary, and passes the result to `internal/cliroute`. W4 must not read the whole history on the dispatch path.

- The family of a cycle is the `cli` of its first build call without the `-tmux` and `-p` suffixes: `claude`, `agy` or `agy-claude` (`Cycle.BuildFamily`). The first dispatch owns the cycle, so an escalation target does not get the lane time of the family that struggled first.
- A cycle with a phase still open is a live cycle, and a cycle with no closed span has no lane time. The function leaves both out.
- The function sorts the cycles by id and keeps the last `last` build cycles of each family. W0 passes 20.
- A cycle passed when the last verdict of its audit or ship phase is `PASS` (`Cycle.Passed`). A cycle with no verdict has not passed.
- `PerPass` is the lane time of all kept builds over the count of passes. A failed build thus adds to the cost of a pass. A family with no pass has `PerPass` of 0, which means no measure.
- The result is sorted by family name. A family with no build call is absent.

The consumer (W4, 2026-10-19): at each wave boundary, `runPreWaveProbes` in `cmd/evolve` calls `recordLaneTimes`. It writes the result to `.evolve/lane-time.json`, and the routing host of each cycle reads that file ([internal-cliroute.md](internal-cliroute.md), *The headroom order*).

`ReadCycles(evolveDir, 0, 0)` reads the whole history that gc has kept. The caller can pass a floor and a ceiling to read a range.

## Limits

- An outcome signal with no dispatch signal has no start. Run dirs from before the dispatch signal existed give such outcomes. `ReadCycles` skips them and returns a warning with the count. The span of a phase that is still open (a live cycle) is also absent.
- Model time is an estimate. The bridge ends a call about 0.1 minutes before the artifact is read (F3.4), and a call can overlap a span only in part. The overlap is clipped to the span.
- A malformed line is skipped and counted in a warning. A file that cannot be read is an error. A run dir with no `signals.ndjson` is counted in a warning, because gc prunes run dirs.
- The measure compares different tasks, so the per-family value is an estimate and not a controlled result (F3.3).

- Two phases can run in parallel, and then the shares can sum to more than 100%.
- The model time of a span is clipped to the span time.
- A cycle passes on the audit or ship verdict. The sealed verdict that `wave status` uses can differ, for example when a ship fails after an audit PASS. W4 can refine the rule later.
- `Slots.Utilization` is live over target in the pool. It is not the `utilization` of `wavemeasure`, which is busy lane time over the sized width.
- The family measure covers the history that gc keeps, not the history as of the wave that `--wave` names.
- The leaf rule is tested as stdlib only. The package therefore keeps its own copy of the signal names and the shapes of the two ndjson files.
- A lock wait without a positive `wait_ms` or outside every span counts for nothing. Each phase clamps `lock_wait` to `host`.

## The noise reading

> Spec: [loop-eval](../loop-eval.md), section 6. Plan: slice P0d of [loop-eval-2026-12](../../plans/loop-eval-2026-12.md). The verb: `evolve wave noise`.

`NoiseOf(waves [][]CycleSample) []NoiseRow` is a pure function. It reads no file, no clock and no environment. The caller passes the samples of each wave (`SamplesOf`), one slice for each wave.

| Metric | Sample | Rule |
|---|---|---|
| `<phase> call duration` | the model time of each span of that phase | One row for each phase name in the samples, sorted by name. A span with no model time gives no sample, so `ship` has n 0. |
| `lane time, shipped cycles` | the lane time of each cycle that has a `ship` span with the verdict `PASS` | Always present. |
| `lane time, all started cycles` | the lane time of each cycle with a positive lane time | Always present. |

- **s_log** is the square root of the pooled within-wave variance of the natural log of each duration in seconds. Each wave gives its sum of squares about its own mean. The divisor is the sum of (n − 1) over the waves. For one wave, s_log is the sample standard deviation. A wave mean that differs from another wave mean adds nothing.
- **Geometric mean** is the exponential of the mean of all logs.
- **MDE ratio** is exp(4 · s_log / √(n / 2)). It is the smallest ratio that the rule n ≈ 16σ²/δ² (α = 0.05, 80% power) can find when the sample splits in two equal arms.
- **n per arm** for a ratio r is ceil(16 · s_log² / ln(r)²), and never below 4 (the floor of a rank test). The row gives it for r = 1.2 and for r = 2.
- **n too small:** a metric gets `too_small` when n is below 4. It gets the same when no wave has two samples (no degree of freedom). The row then has no s_log, MDE or n per arm.

The check on wave 194 is `TestNoiseReading_ReproducesTheWave194Values`. It reads the committed snapshot. It finds F1.2 of the [design research](../../research/loop-eval-design-2026-12.md) for the triage, scout and audit calls. It finds F1.2 also for the lane time of the shipped cycles.

The router, TDD and build rows of F1.2 count single calls. The samples hold one model time for each span. So these three rows do not reproduce from the samples.

## The T0 base

> Spec: [throughput-t0](../throughput-t0.md) (D13 to D17, D22). `BaseOf(evolveDir, floor, ceiling)` gives the `base` object of `evolve wave latency`.

`BaseOf` reads the run dirs in its own pass. It does not use `ReadCycles` or `Cycle`. So only the report and the stage-flip evidence reader can read a T0 line. The guard `TestT0Guard_NoStepDecisionReadsAT0SignalOrBaseOf` in `cmd/evolve` pins the callers.

The reader keeps its own copy of the holder and outcome values (`holderShip`, `holderRecovery`, `outcomeGranted`). The guard `TestT0Guard_TheOutcomeAndHolderValuesOfLanetimeAreThoseTheWindowEmits` fails when a copy differs from the `shipwindow` constant. A `wait_ms` or `hold_ms` that does not parse gives no seconds: the line counts in `n`, and the totals and percentiles skip it.

The first measure is `ship_window`. It reads `SHIP_WINDOW_ACQUIRED` and `SHIP_WINDOW_RELEASED`.

| Field | Rule |
|---|---|
| `n` | The count of `SHIP_WINDOW_ACQUIRED` lines. It includes a `cancelled` or `error` grant. `unleased` counts those two. |
| `wait_*` | The total, the p50 and the p90 of `wait_ms` over each grant line. The percentile is the nearest rank. |
| `hold_*` | The total and the p90 of `hold_ms` over each release line. |
| `by_holder` | The same fields for `ship` and for `recovery`. A holder with no line is absent. |
| `markers` | The count of cycles with a `ship` span that has the verdict PASS. |
| `coverage` | The marker cycles that have a grant line, over `markers`. It is `null` when `markers` is 0, so a division by zero never reaches the JSON. |
| `first_cycle` | The first cycle of the range that has a window line. A grant line and a release line are each a window line. |
| `open_holds`, `abandoned_holds` | A grant with no release. The grant is `open` when the same process wrote the end of its holder scope after the grant. Otherwise it is `abandoned`. A scope end in the same second as the grant is not after it, so the hold is `abandoned`. |
| `checks` | `open_holds_zero` and `release_has_grant`. The list is empty when no window line exists. |
| `citable` | `n` above 0, coverage of 1.0 and each check passed. |

The end of the scope of the `ship` holder is a `phase.outcome` or `phase.aborted` of the phase `ship`. The end of the scope of the `recovery` holder is the same line, or a `phase.dispatched` of another phase. The holder writes other lines while it holds the window, so any later line is not proof that the hold went on.

A value with no data is `null`, never 0.

### The split of each recovery hold (plan W0)

> Plan: ship-window-verify-outside, slice W0 (the plan document is not yet in the repository). The split only records. No decision reads it.

`ship_window.hold_split` divides each recovery hold into four parts.

The pairing has one home: the window collector in `base.go`. It pairs each `SHIP_WINDOW_ACQUIRED` grant with the next `SHIP_WINDOW_RELEASED` of the same process and the same holder, in first-in first-out order. The split uses that pairing and has no rule of its own. A release with no grant of its process is an orphan: it fails the check `release_has_grant` and gives no split. Only the holder `recovery` gives a split.

The hold takes two lines of the same process: the first `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW` decision and the first `SHIP_LAND_STARTED` stamp. A line from another process belongs to no hold. When a process holds a second grant before the first release, a line goes to the newest open hold.

| Part | Rule |
|---|---|
| `gates_s` | `recheck_ms` of the decision, but not more than the time from the grant to the decision. |
| `rebase_s` | The time from the grant to the decision, minus `gates_s`. |
| `ship_try_s` | The time from the decision to the land stamp. With no stamp, it runs to the release. |
| `land_s` | The time from the land stamp to the end of the hold. With no stamp, it is 0. |

The end of the hold is the grant time plus `hold_ms`. So the four parts add up to `hold_s` with no gap. A hold has an unknown split in these cases: no decision, an unreadable `hold_ms`, a missing or unreadable `recheck_ms`, or a line outside the hold. It counts in `holds` and `unknown`. It adds no seconds to any part, and no part is guessed. `hold_s` is the sum of the known holds only.

The text report shows one `hold-split:` line. Pinned by `TestHoldSplit_TheRebaseGatesShipTryAndLandPartsAddUpToTheHold`, `TestHoldSplit_AHoldWithNoDecisionReportsItsSplitAsUnknown` and `TestHoldSplit_ARecordThatDoesNotFitTheHoldIsUnknownAndOtherHoldsAreIgnored`.

The same test file pins the other rules. They are the release of another process, the lines of another process and the clamp of `gates_s`. They are also the first decision, the first stamp, a bad `recheck_ms` and a second grant before a release. The test `TestHoldSplit_AReleaseFromAnotherProcessClosesNoHoldAndTheReportAgreesWithItsOrphanCheck` pins the pairing.

A wave from before this slice has no land stamp. Its known holds then show a ship try that runs up to the release and includes the land step.

## The wave check

`Check(WaveInput, Bounds) Verdict` judges one wave for `evolve wave latency --check`. The status is `ok`, `breach` or `left_out`.

| Rule | Source | Result |
|---|---|---|
| The wave has no end. | `WaveInput.End` | Left out: the wave is still open. |
| A quota pause. | The signal `ORCHESTRATOR_QUOTA_PAUSED` in the project stream (`ReadStream`) or in a run dir (`Cycle.Paused`). | Left out, with the reason "quota pause". |
| A main red park. | The signal `GATE_REPO_MAIN_RED_PARKED` in a run dir. `Cycle.Paused` is set, and `Cycle.Parks` holds the code. | Left out, with the reason "main red park". |
| A loop stop. | A `loop.halt` signal with a `stop_reason`. The brake carries `loop_operator_brake`. | Left out, with a reason that names the stop or the brake. |
| Live lanes. | `SlotUse` utilization below `Bounds.MinLiveShare`. A `LOOP_ORCH_SUPPLY_SHORT` signal of the wave skips the rule. Idle slot-hours with cause `supply_empty`, `family_held`, `operator_stop`, `system_halt` or `run_cap` leave the capacity. When the share of the rest is at the floor or above, or no capacity is left, the wave is left out with a reason. | Breach. |
| Host gate share. | Host time minus lock wait, over the span time of `Phases`, above `Bounds.MaxGateShare`. A share equal to the bound passes. | Breach. The verdict carries `lock_wait_share`, and the breach reason names it. |

A signal belongs to a wave when its pid is the pid of the wave or its time lies in the wave window. A wave with no sample and no span is left out.

`BreachRun(verdicts)` returns the trailing breaches. A left-out wave neither counts nor ends the run. `BreachRunToAlarm` (2) breaches in a row raise the alarm. The package reads no policy: the command passes the two bounds from `wave_latency.min_live_share` and `wave_latency.max_gate_share` of `policy.json`.

## Tests

The fixture `testdata/evolve` holds five run dirs and one orchestration file with round times. The expected values are computed by hand:

- average live lanes 2.0 (`TestSlotUse_WeightsLiveAndTargetByTime`);
- build 65% and gap 2.5% of the lane time (`TestPhases_SharesAreOfTheTotalLaneTimeWithTheGapsCounted`);
- claude 62.5 minutes and agy 70 minutes per pass (`TestLaneTimeToPass_DividesTheLaneTimeOfTheLastBuildsByTheirPasses`);
- the last-N cap (`TestLaneTimeToPass_OnlyTheLastNBuildsOfAFamilyCount`).

The package is at 100% statement coverage (`go/.cover-strict`).
