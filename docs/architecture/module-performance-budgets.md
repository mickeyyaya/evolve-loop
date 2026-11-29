# Module performance budgets: a counter budget for each building block, and silence is a breach

> [ADR-0173](adr/0173-module-performance-budgets-gate-on-deterministic-counters-and-an-absent-reading-is-a-breach.md) · plan: [module-performance-budgets-2026-11](../plans/module-performance-budgets-2026-11.md) · research: [architecture-quality-review-2026-11](../research/architecture-quality-review-2026-11.md).
> This file is the spec of record for the performance budgets of the Go packages and of the building blocks of a wave. The research holds the evidence and the index of today. The plan holds the order of work. [ADR-0144](adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md) and [latency-gates-2026-10](../plans/latency-gates-2026-10.md) hold the latency gates that this design extends.
>
> **Status:** proposed (2026-11-29). This file describes the design after the plan is built. Each name that it marks "proposed" does not exist in the code yet.

**Terms used throughout:**

- **Building block (`BB<n>`):** one unit of work on the hot path of a wave, for example the verify lock (`BB7`).
- **SLI:** the measure of one block, with its unit.
- **Counter budget:** a limit on a count of work: CPU seconds after the speed index, process starts or allocations.
- **Ceiling:** a limit on a wall time, for example the p95 of a ship try. A ceiling is always a soft gate.
- **Owned control:** a limit that another plan owns, for example the spend limit of a cycle.
- **Baseline:** the recorded value that a budget compares against.
- **Speed index:** the median ratio of run CPU to baseline CPU over the other packages of one CI run.
- **Readings file:** one file for each wave, with one row for each block and lane.
- **Breach:** a reading above its budget, or a reading that is absent.
- **Meta-guard:** the test that keeps the registry and the code in step.
- **Sensitivity check:** an injected regression that must breach before a flip.

## Table of contents

1. [Goals](#1-goals)
2. [The registry of building blocks](#2-the-registry-of-building-blocks)
3. [Counter budgets in CI](#3-counter-budgets-in-ci)
4. [The readings file](#4-the-readings-file)
5. [Ceilings for the production blocks](#5-ceilings-for-the-production-blocks)
6. [How a breach fails loudly](#6-how-a-breach-fails-loudly)
7. [Stages and what the operator flips](#7-stages-and-what-the-operator-flips)
8. [Guards](#8-guards)
9. [Limits](#9-limits)

## 1. Goals

| Goal | Measure | Target |
|---|---|---|
| A strict budget on each Go package | Packages with 2 s or more of CPU that have a baseline on linux and darwin | all of them |
| A budget on each block | Blocks with a budget or an owned control | 16 of 16 |
| No silent block | A block with no reading in a wave, or an emitter with no row | always a breach |
| No false stop from noise | Hard gates whose SLI is wall time | 0 |
| A flip on evidence | The share of false stops of a flipped budget in its shadow window | 0.10 or less |
| A fast reaction | The time from a breach to an actor | one wave or less |

The budget on each Go package comes first, because its gate exists and is dormant (research F8.3). The rule on silence comes before any new budget, because a budget on a silent block protects nothing (research F5.5).

## 2. The registry of building blocks

### Issue

The limits of today live in eight homes, and no file lists the blocks:

- the workflow file (the wall budget and the timeouts, `.github/workflows/go.yml`);
- the constants of the CPU judge (`go/cmd/testlatency/cpujudge.go:13-16`);
- the ratchet file of the baselines (`go/.test-latency.json`);
- the record of the git starts in tests (`go/internal/gitstarts`);
- four policy types: `go/internal/policy/wave_latency.go`, `workflow_cycle_spend.go`, `fleet_adaptive.go` and `fleet_orchestrator.go`.

A block with no budget is therefore invisible. Six blocks have no measurement, and 2 of 16 have a time budget that acts (research F8.7, F8.11).

### Gap

A table of the blocks in a document drifts from the code, as the plan statuses did (research F3.5, F8.10). A guard over a hand-written list stays green when a new emitter appears (research F5.5).

### Solution

Each block has one seed row in `gateregistry` (proposed file `go/internal/gateregistry/seed_perf_budgets.go`). The registry already holds seeds for floors, ratchets and stages, and it is a protected surface (`go/internal/guards/integrity_surface.go:270`). A generator writes the table below from the rows, so the table has one home: the code.

| Field | Meaning | Example: `BB7` |
|---|---|---|
| `block` | the id of the block | `BB7` |
| `owner` | the owner packages | `verifylock` |
| `sli` | the measure and its unit | the lock-wait share of the wave, a ratio |
| `kind` | `counter`, `ceiling` or `owned` | `owned` |
| `budget` | the limit, or the key that holds it | the gate-share ceiling of 0.25 (`go/internal/policy/wave_latency.go:16-20`) |
| `baseline` | the path of the recorded value | none: an owned control |
| `stage` | the stage key | the key of the owner control |
| `reader` | the declared reader of a breach | one item after two breached waves |
| `owner_plan` | the plan that owns the control | the stall plan |

The registry after the plan is built (the stage column is the stage before any flip):

| Block | Kind | SLI | Source of the budget | Stage | Reader |
|---|---|---|---|---|---|
| `BB1` Seat launch | ceiling | the p95 of `boot_ms` | the readings (plan MB7) | shadow | the boundary line |
| `BB2a`, `BB2b` LLM phases | owned | LLM minutes and tokens for each cycle; liveness | the spend limit ([cost-aware-repair-2026-10](../plans/cost-aware-repair-2026-10.md)); the phase watchdog | shadow (spend); enforce (liveness) | the owner plan |
| `BB2c` Dispatch walk | owned | tries for each phase | the retry ladder | shadow | the owner plan |
| `BB3` Worktree provision | counter and ceiling | process starts for each provision; the p95 time | a recorded file; the readings | enforce (counter); shadow (ceiling) | the CI step; the boundary line |
| `BB4` Git operations | counter and ceiling | process starts for each operation; the p95 time | a recorded file; the readings | enforce (counter); shadow (ceiling) | the CI step; the boundary line |
| `BB5` Test floors | counter | CPU after the speed index; git starts in tests | `go/.test-latency.json`; the record of `gitstarts` | enforce (git starts); dormant (CPU) until MB0 | the CI step |
| `BB6` Ship gates | ceiling | the p95 of a ship try | the readings | shadow | the boundary line |
| `BB7` Verify lock | owned | the lock-wait share | the gate share of the wave check; the [stall plan](../plans/wave-stall-detection-and-verification-capacity-2026-11.md) | built (an item) | one item after two breached waves |
| `BB8` Ledger | counter | allocations for each append | a recorded file | enforce | the CI step |
| `BB9` Signal center | counter | allocations for each emit | a recorded file | enforce | the CI step |
| `BB10` Inbox mover | counter | process starts and file operations for each claim | a recorded file | enforce | the CI step |
| `BB11` Merge train | owned | the time to merge | the train plans ([wave-integration-2026-10](../plans/wave-integration-2026-10.md)) | shadow | the owner plan |
| `BB12` Wave tick | owned | the live share | the live share of the wave check; the [host window](../plans/fleet-host-adaptive-window-2026-11.md) | built (an item) | one item after two breached waves |
| `BB13` Advisor, judge and observer calls | ceiling | calls and tokens for each cycle | the readings | shadow | the boundary line |
| `BB14` gc and recycle | ceiling | the p95 gc wall | the readings | shadow | the boundary line |
| `BB15` Code index | counter | process starts for one index build | a recorded file | enforce | the CI step |
| `BB16` CI jobs | owned | the job wall | the job timeouts; the T5 gate of [latency-gates-2026-10](../plans/latency-gates-2026-10.md) | enforce (timeout) | GitHub; the owner plan |

## 3. Counter budgets in CI

### Issue

The CPU judge is built and wired into CI (`go.yml:74`, `:212`), and it judges nothing, because the ratchet file has no `cpu` key (research F8.3). The judge skips a package with no baseline and prints no line for it (`cpujudge.go:80-83`). Six blocks on the hot path have no count at all (research F8.7).

### Gap

A gate on wall time cannot fill the hole. Wall time on a shared runner is noisy (research P9.2), and ADR-0144 forbids a hard gate on the clock. The `tighten` verb can seed a baseline, but no workflow runs it, and a lane cannot reach the CI artifacts (research F8.3, F8.4).

### Solution

- The console seeds the baselines from one clean main run (plan MB0, the open item `ratchet-cpu-baseline-seed`).
- The judge lists each absent state by name (plan MB1). The two states are a heavy package with no baseline, and a baseline with no run.
- At `shadow`, the list is a report. At `enforce`, the CI step fails.
- On darwin, the judge reads `go/.darwin-set` as its scope. A change that removes a package from the set also removes its darwin baseline.
- Each of the six blocks gets a counter test (plan MB2), in the pattern of `gitstarts.Verify` (`go/internal/gitstarts/gitstarts.go:212-237`). The test fails above the record, and it fails when the record is absent.
- The record of a counter is the count of today, so the test blocks only a new rise. It is hard from the start ([ADR-0172](adr/0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md), rule 17).
- `tighten` lowers a record (`go/cmd/testlatency/ratchet.go:86-114`). A rise changes the record in the same change, with a reason line that the diff shows.

**Worked example: the CPU judge.** The constants are real (`cpujudge.go:13-16`). They are a ratio of 1.35, a floor of 15 s, a reference CPU of 2 s and 3 reference packages. The package values are an example, because no real baseline exists yet (research F8.3).

| Step | Value |
|---|---|
| The baseline of package P on darwin | 20.0 s |
| The speed index of this run: the median ratio of run to baseline over the other packages | 1.10 |
| The run CPU of P | 40.0 s |
| The CPU of P after the speed index: 40.0 / 1.10 | 36.4 s |
| Test 1 (`cpujudge.go:64`): is 36.4 more than 1.35 × 20.0 = 27.0? | yes |
| Test 2: is 36.4 − 20.0 = 16.4 more than the floor of 15? | yes |
| Verdict | FAIL: the CI step of the PR fails |

A second run at 34.0 s gives 30.9 s after the index. Test 1 is true, because 30.9 is more than 27.0. Test 2 is false, because 10.9 is less than 15, so P passes. The floor keeps a small package from a failure on noise.

## 4. The readings file

### Issue

The readings of today are in four places: the phase timing, the lane time, the lock-wait events and the CI artifacts (research F4.2, F8.11). The snapshot series in `docs/research/pipeline-health-readings/` stopped at wave 174, and the runtime ran to wave 194 (research F4.6). The event has no wave or lane id (research F5.1).

### Gap

A snapshot by hand lapses. A reader that skips a row with no source hides the gap: the reader of wave 174 skipped 71 phase outcomes (research F4.7).

### Solution

At the wave stop, one writer (proposed) writes `perf-readings.ndjson` into the folder of the wave. It reads files that exist, and it writes one row for each block and lane.

| Field | Type | Meaning |
|---|---|---|
| `wave` | int | the wave number |
| `lane` | string | the lane key, or empty for a block of the whole wave |
| `cycle` | int | the cycle number |
| `phase` | string | the phase, or empty |
| `attempt` | int | the try number |
| `block` | string | `BB1` to `BB16` |
| `sli` | string | the name of the measure |
| `value` | number | the reading |
| `unit` | string | `s`, `count`, `ratio` or `allocs` |
| `n` | int | the count of samples behind the value |
| `state` | string | `ok`, `breach` or `missing` |

A block with no source writes a row with the state `missing`. An absent reading is thus a breach, and not a gap in the file. The boundary snapshot reads the file (plan MB8), so the series cannot lapse while waves run. If the writer fails, the wave has no file, and the snapshot reports a breach of each block. The ids match the fields `Cycle`, `Phase` and `Attempt` of the signal event (`go/internal/signalcenter/event.go:245-261`). The file adds the wave and the lane, which the event lacks.

## 5. Ceilings for the production blocks

### Issue

Five production blocks have a reading and no budget, and ship holds 27% of the lane time (research F8.8, F8.9). Wall time in production moves with the load of the host (research F3.9).

### Gap

A hard ceiling on wall time stops work on noise (research P9.2). A stop of a wave is the most costly false action, because it costs a wave of LLM spend and a wake of the operator. An SLO burn alert needs a volume that a wave does not have (research P9.8).

### Solution

- A ceiling starts at shadow, with a `would_breach` field in each decision (plan MB7).
- The first value of a ceiling comes from the first 10 waves of readings. It is the p95 times a headroom factor that the row holds. The first factor is 1.5, an estimate.
- The value is data in the registry row, not a constant in the code.
- A breach at enforce follows ADR-0144: a relative threshold, an absolute floor, and two breaches in a row file one item.
- A ceiling never stops a wave. A stop belongs to the deadline, the watchdog, the spend limit and the brakes.
- A flip needs `evolve stage verify <key>` to return `ready`, and a passed replay. The replay doubles the recorded values of one block, and the ceiling of that block must breach.

## 6. How a breach fails loudly

### Issue

A signal with no reader that acts is the repeated failure. `LOOP_ORCH_LANE_STALLED` fired 9 times in wave 185, and nobody acted for hours (research F4.5). One WARN line hid the loss of the events of five roles (research F5.5).

### Gap

A breach code with no declared reader is detection that nobody consumes. A guard over a hand-written list misses a new emitter (research F5.5).

### Solution

```mermaid
flowchart TD
  R[Reading of a block] --> J{Above its budget, or absent?}
  J -- no --> OK[Row state ok]
  J -- yes --> K{Kind of the budget}
  K -- counter --> CI[The CI step fails, and the PR cannot merge]
  K -- ceiling --> S{Stage of the ceiling}
  S -- shadow --> W[would_breach in the record, and a boundary line]
  S -- enforce --> T{Second breach in a row?}
  T -- no --> L[A boundary line]
  T -- yes --> I[One item for the block]
  K -- owned --> O[The owner control decides]
  CI --> E[PERF_BUDGET_BREACHED with block, sli, value, budget, wave and lane]
  W --> E
  L --> E
  I --> E
```

- Each breach emits one registered code (proposed `PERF_BUDGET_BREACHED`). Its fields are `block`, `sli`, `value`, `budget`, `wave`, `lane` and `stage`.
- The registry row of each block names its reader: the CI step, the boundary line or one item. The meta-guard fails on a row with no reader.
- The budgets file at most one item for each block in each wave, and they never stop a wave. The stage key is the kill switch.
- The meta-guard reads the call sites of the breach code, not a list. A call site that names no registered block fails.

**Worked example: wave 185 through the design.** The values are real ([incident 2026-11-21](../incidents/2026-11-21-wave-185-verification-lock-stall.md)).

| Step | Wave 185 (2026-11-21) | With this design |
|---|---|---|
| The reading | 75 lock timeouts of 15 minutes, about 18.75 lane-hours of about 45.6 (8 lanes for 5.7 hours). The lock-wait share is about 0.41, an upper bound (the record, lines 109-117). | The readings file holds the share for wave 185 and for each lane, with the wave and lane ids. |
| The budget | The gate-share ceiling is 0.25, and its breach line names the lock-wait share (`go/internal/lanetime/check.go:138-141`). | The row `BB7` names this budget and its owner, the stall plan. |
| The breach | `LATENCY_BUDGET_EXCEEDED` after two breached waves, and one filed item (`fileLatencyBreach` and `runWaveLatencyCheck`, `go/cmd/evolve/cmd_wave_latency_check.go:114-159`). | The same, plus one `PERF_BUDGET_BREACHED` line at the boundary that names `BB7`. |
| The reader | Nobody acted for 3.8 hours ([stall plan](../plans/wave-stall-detection-and-verification-capacity-2026-11.md), line 46). | The owner is named. The in-wave brake reads the code when the stall plan builds it (plan Q4). |
| Silence | not detected | A lane with no lock event writes a `missing` row. |

The example shows the limit of the design. For an owned block, the design makes the breach loud and owned, and the owner plan still builds the actuator.

## 7. Stages and what the operator flips

| Key | Default | Flip condition | Who flips |
|---|---|---|---|
| `perf_budgets.cpu_absent.stage` (proposed) | `shadow` | One week of PR reports with no false entry, after the seed. | The operator, after `evolve stage verify`. |
| `perf_budgets.<block>.stage` (proposed), one for each ceiling: `BB1`, `BB3`, `BB4`, `BB6`, `BB13` and `BB14` | `shadow` | `evolve stage verify <key>` returns `ready`, the share of false stops is 0.10 or less over 10 waves, and the replay breaches. | The operator. The K5 flip does it at a boundary once K5 exists. |
| The counter tests of `BB3`, `BB4`, `BB8`, `BB9`, `BB10` and `BB15`, and the CPU judge | hard from the start | none: the record is the count of today | nobody |
| The owned controls of `BB2`, `BB7`, `BB11`, `BB12` and `BB16` | their own stage | the rules of their own plan | their own plan |

To roll back a flip, set its stage key back to `shadow`: the key is the kill switch. The flip and the rollback follow §6 of the [shadow-stage contract](shadow-stage-contract.md). Today `evolve stage` has the verbs `verify`, `report` and `migrate`. The verb `stage flip` and the K5 flip are proposed ([shadow-contract-k5-stage-flip-2026-11](../plans/shadow-contract-k5-stage-flip-2026-11.md)).

## 8. Guards

| Rule | Guard | State |
|---|---|---|
| Each block has one row | the meta-guard, rule 1 (plan MB6) | proposed |
| Each emitter of the breach code names a row | the meta-guard, rule 3: a scan of the call sites | proposed |
| Each row has a reader | the meta-guard, rule 4 | proposed |
| No counter row has a wall-time unit | the meta-guard, rule 6 | proposed |
| A heavy package has a CPU baseline | the absent list of the CPU judge (plan MB1) | proposed; the judge exists (`go/cmd/testlatency/cpujudge.go`) |
| A counter does not rise | each counter test against its record (plan MB2); `gitstarts.Verify` for git starts | proposed; `gitstarts` is built |
| An absent record fails | the counter tests; `gitstarts.Verify` (`gitstarts.go:212-237`) | proposed; built for `gitstarts` |
| A flip has evidence | `evolve stage verify`; the replay test (plan MB7) | `verify` is built; the replay is proposed |
| The registry cannot weaken silently | the protected-surface row of `gateregistry` (`integrity_surface.go:270`) | built |

## 9. Limits

- The design does not stop a wave on a wall-time ceiling.
- A counter catches more work, not slower work of the same count, for example a slow system call.
- The design sets no value for a ceiling: the readings set it.
- The design does not build the in-wave brake, the retune of the spend limit, the host window or the train. Their plans own them.
- A replay proves that a ceiling can fire on a known regression, not that it catches each regression.
- A row in the readings file proves that a block reported, not that its value is right.
- The CPU judge needs 3 reference packages in a run. A CI job with fewer packages judges nothing (`cpujudge.go:98-100`).
