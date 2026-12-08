# Loop eval: each change is judged at the layer where it acts, by a randomized comparison and a judge that the loop cannot edit

> [ADR-0179](adr/0179-the-loop-is-judged-by-an-eval-that-measures-each-change-at-the-layer-where-it-acts.md) · plan: [loop-eval-2026-12](../plans/loop-eval-2026-12.md) · research: [loop-eval-design-2026-12](../research/loop-eval-design-2026-12.md).
> This file is the spec of record for the loop eval. It covers the acting layer of a change, the throughput identity, the `experiments` table and the designs. It also covers the A/A calibration, the four verdicts, the replay harness and the protected judge.
>
> **One home for each belief.** The spec [layered-latency](layered-latency.md) stays the one home of the layers L0 to L4, the span model and the critical path. It is also the home of the Track M verdict, the ledger of changes and the baseline. This file links to those parts and does not restate them. Where this file refines one of them, the layered-latency spec says so in a short note with a link here.
>
> **Ids.** A research id with no prefix (F1.2, P3.8, R3) is an id of [the loop-eval research](../research/loop-eval-design-2026-12.md). An id with the prefix "latency research" is an id of [the layered-latency research](../research/layered-latency-2026-12.md). An id with the prefix "10x research" is an id of [the 10x research](../research/pipeline-throughput-10x-2026-11.md).
>
> **Status:** proposed, 2026-12-02. Each part is proposed, except where a row says "exists". Phase ids P0 to P4 and slice ids such as P0a refer to [plan section 6](../plans/loop-eval-2026-12.md#6-components).
>
> **Terms used throughout:**
> - **Loop eval:** the system of this spec. It is not the cycle evals of `evolve eval` (research F1.18).
> - **Acting layer:** the layer of layered-latency where a change acts first, for example one triage call (L0) or the rounds of one cycle (L3).
> - **Experiment:** one row of the `experiments` table in `.evolve/policy.json`. It names its arms, its design and its plan of analysis.
> - **Arm:** one variant of an experiment. A variant sets values of policy keys that exist.
> - **Unit:** the thing that gets an arm: a cycle, a gate run, a landing or a time block.
> - **Configuration hash:** the SHA-256 of the resolved policy of a unit, in canonical JSON.
> - **Harness version:** the version of the judge surface (section 9). A new version starts new baselines.
> - **Primary metric, guardrail:** the one metric that decides an experiment, and the metrics that must not get worse.
> - **δ_min, δ_ni:** the minimum worthwhile effect of the primary metric, and the non-inferiority margin of the primary metric and of each guardrail (section 4). Each has the scale of its estimator in [section 7.2](#72-estimators): a ratio or points.
> - **Look:** one planned analysis of an experiment. An experiment has at most four looks.
> - **Replay task, trial:** a frozen item from the landed work, and one run of an agent on that task.
> - **Holdout:** the replay tasks that the loop never uses to choose or tune a change.
> - **Judge surface:** the code and the data that make each verdict (section 9).

## Table of contents

- [0. The operator mandates](#0-the-operator-mandates)
- [1. Goals](#1-goals)
- [2. Why the eval measures at the acting layer](#2-why-the-eval-measures-at-the-acting-layer)
- [3. The acting layer and the throughput identity](#3-the-acting-layer-and-the-throughput-identity)
- [4. The experiments table](#4-the-experiments-table)
- [5. The designs](#5-the-designs)
- [6. A/A calibration first](#6-aa-calibration-first)
- [7. The statistics and the four verdicts](#7-the-statistics-and-the-four-verdicts)
- [8. The replay harness and the sealed holdout](#8-the-replay-harness-and-the-sealed-holdout)
- [9. The judge that the loop cannot edit](#9-the-judge-that-the-loop-cannot-edit)
- [10. Promotion, holdback and lineage](#10-promotion-holdback-and-lineage)
- [11. The change-point monitor](#11-the-change-point-monitor)
- [12. Obligations](#12-obligations)
- [Guards](#guards)
- [Limits](#limits)

## 0. The operator mandates

The operator gave these mandates on 2026-12-02:

> "Make sure all research reports and docs are all collected under docs folder, this is the mandatory requirement to store in a structured folder"
>
> "Building the eval is your highest priority and use the research skill to formalize the design and plan by referencing others works"

The eval also serves rule M7 of [operating-policy section 0.1](../operations/operating-policy.md#01-latency-measurement-a-must-policy-for-each-llm-and-each-change): "You must know how much time reduced with real data generated from the loop for each of your changes." This table gives each element of the two mandates and the place where this design meets it:

| Element of the mandate | How this design meets it | Where |
|---|---|---|
| All research reports and docs are under `docs/` | The research, the plan, the ADR and this spec are under `docs/`. The index entry is under `docs/research-index/`. | this design set |
| A structured folder | Each research report has an STE dossier `docs/research/<topic>-<yyyy-mm>.md`. Its raw report and notes are copied verbatim to `docs/research/sources/<yyyy-mm-dd>-<slug>/`, as `report.md` and `notes/<file>.md`. | [sources README](../research/sources/README.md); [the dossier of this report](../research/loop-eval-design-2026-12.md) |
| The STE lint and the verbatim copies | The STE lint leaves out only the source folders `docs/research/sources/<yyyy-mm-dd>-<slug>/`. The operator approved this narrow gate change on 2026-12-02. The README of `docs/research/sources/` and the dossiers stay in the scope of the lint. | `InDocsScope` in `go/internal/stelint/stelint.go` |
| "the mandatory requirement" | Each new research report gets both files before a design cites it (section 12). | section 12 |
| "Building the eval is your highest priority" | The eval is the head feature. Its phase P0 starts before other feature work, and the levers of the 10x plan are its first customers. | [plan section 7](../plans/loop-eval-2026-12.md#7-order) |
| "use the research skill to formalize the design and plan" | The [research skill](../../skills/research/SKILL.md) made the report and its five notes. This set has its four outputs: the dossier, a plan with scored designs, an ADR and this spec. | this design set |
| "by referencing others works" | Each design rule cites a P finding with its outside link: benchmarks, experiment platforms, self-improving systems and delivery metrics. | research sections 2 to 7 |

## 1. Goals

The goals come in this order. No verdict counts until the judge is protected (G1) and the noise is calibrated (G2).

| Goal | Measure | Target |
|---|---|---|
| G1. The judge is out of the reach of the loop. | The share of judge components in the protected surface (section 9). | 100% before the first verdict. |
| G2. The noise of each acting layer is known. | An A/A result for each layer and design: s_log, false-positive rate, attrition and ICC (section 6). | A passed A/A before the first verdict of that layer and design (step 1 of [the verdict rule](#74-the-verdict-rule)). |
| G3. Each change that claims an effect gets a verdict at its acting layer. | Ledger rows with a design and one of the four verdicts (section 7). | Each change on a timed path, and each change with a claim. |
| G4. Success and quality are measured on repeated items. | pass^k (PQ2) and paired comparisons from the replay harness (section 8). | 20 tasks, 3 trials, 2 arms, in phase P3. |
| G5. Throughput splits into the terms that a change moves. | X, S, U and W with its first pass, rework and waste (section 3). | Each measured wave. |
| G6. Promotion consumes verdicts. | The share of enforce flips that cite a ledger verdict (section 10). | 100% from phase P4. |

## 2. Why the eval measures at the acting layer

### Issue

A whole-cycle number cannot judge one change. In wave 194 the lane time of the shipped cycles had an s_log of 1.21. One wave split in two arms then detects only a change of about 5.5 times (research F1.2). A ship rate needs 382 cycles in each arm to resolve 10 points (F1.5). The cycle layer also mixes two populations, so a sample of ships only is survivorship (F1.3).

### Gap

The Track M verdict of layered-latency compares the waves after a change with reference waves ([layered-latency section 6](layered-latency.md#6-budgets-and-ratchets)). A comparison before and after a boundary confounds the change with the drift of the host, the API and the task mix (P3.4). Layered-latency answers with one timed-path change for each measured wave ([section 9](layered-latency.md#9-the-ledger-of-changes)). That rule isolates a change, but it still compares two clusters, and it slows the landings.

### Solution

The eval measures each change at the layer where it acts, where the noise is lowest. It assigns the arms at random inside the same waves, so that drift becomes balanced noise (P3.5). It then recomposes the effect upward through the throughput identity (section 3). Whole-cycle and wave numbers stay as guardrails and monitors, pooled across waves.

**Worked example: a change to the triage spec gate.** The change acts on the triage call (L0) and on the build rounds of a cycle (an L3 count).

| Metric | Layer | s_log or rate | n in each arm for a 20% change | Waves for that n |
|---|---|---|---|---|
| Triage call duration | L0 call | 0.16 | 13 | under 1 (34 triage calls in wave 194) |
| Cycle lane time, all started cycles | L3 | 2.02 | 1,964 | about 115 |

So the primary metric of this experiment is at L0 or is the round count at L3. The cycle lane time is a guardrail, pooled across waves (values from research F1.2).

## 3. The acting layer and the throughput identity

### 3.1 The layers of the report and the layers of record

The report names eight layers, L0 to L7 (research F1.2, R1). The eval uses the layers of record of [layered-latency section 3](layered-latency.md#3-the-layers). This table maps each name of the report to its home:

| Report layer | Unit | Home in layered-latency | Source to build |
|---|---|---|---|
| L0 turn | one model turn inside a call | L0 call: one request | slice S6 (TTFT and TTLT) |
| L1 LLM call | the bridge dispatch to its exit | L0 call with the scope `bridge_dispatch` | exists (`llm-calls.ndjson`) |
| L2 phase span | `phase.dispatched` to `phase.outcome` | L2 phase | exists (`internal/lanetime`) |
| L3 gate run | one floor, audit tier, ship scan or re-check | L0 unit | slices S3, S4, S5 |
| L4 cycle | the first span start to the last span end | L3 cycle | exists |
| L5 landing | the enqueue to `ship.landed` | a segment of journey J1: the wait for the batch and the local floor | slices S3, S7 |
| L6 wave | the wave window and its slot-hours | L4 wave | exists (`wave.Store`) |
| L7 item lead time | inbox ready to landed | L4 journey J1 | slice S7 |

The layer L1 of layered-latency is each exported API. Its latency test is Track S ([section 7](layered-latency.md#7-latency-coverage-of-each-exported-api)). An experiment does not act at L1.

### 3.2 A count or a unit cost

Most changes act on a count or on a unit cost (F1.9). A count is the number of rounds of a phase in a cycle, an L3 count of L2 spans. A unit cost is the time of one round (an L2 span), or of one call or gate run (an L0 span). Each is less noisy than their product. The eval attributes each one on its own, and the identity below recombines them.

### 3.3 The throughput identity

**Definitions.** For one wave:

- S is the slot count, the width of the pool. Its home is [throughput-t5c](throughput-t5c.md).
- U is the lane-hours over the slot capacity: lane-hours ÷ (S × window). It is not the share of slot-hours used (research F1.10).
- W is the lane-hours for each ship: c̄ ÷ ŷ, with c̄ the lane-hours for each started cycle and ŷ the ship rate.
- X is the ships per hour of the window. With the U above, X = S·U/W exactly.

**The split of W.** W = first pass + rework + waste + gaps, each in lane-hours for each ship. First pass is the first round of each phase of a shipped cycle. Rework is the repeat rounds of shipped cycles. Waste is the lane time of cycles that never ship. Gaps are the router gaps between phases.

**Worked example: wave 194.** The inputs are in [layered-latency section 2](layered-latency.md#2-the-baseline) and research F1.9:

| Term | Value | Arithmetic |
|---|---|---|
| S | 5 | the width |
| Window | 31.19 h | 31h11m38s |
| U | 0.691 | 107.76 ÷ (5 × 31.19) |
| W | 6.735 | 107.76 lane-hours ÷ 16 ships |
| X | 0.513 ships per hour | 5 × 0.691 ÷ 6.735, which equals 16 ÷ 31.19 |
| W split | 1.24 + 3.53 + 1.92 + 0.05 | first pass, rework, waste, gaps (research F1.9) |
| Slot time with no lane time | 17.53 slot-hours | 125.29 − 107.76, a reading of its own |

**One home.** This section is the one home of the identity X = S·U/W and of the definition of U. [throughput-t5c](throughput-t5c.md#3-the-problem-with-measured-evidence) (K2), the [10x plan](../plans/pipeline-throughput-10x-2026-11.md) and the [10x research](../research/pipeline-throughput-10x-2026-11.md) link here.

**The value 0.60 and the value 0.513.** Both come from wave 194:

| Source | U | X | Evidence |
|---|---|---|---|
| The report (F1.8) and the 10x plan (10x research F1.1) | 0.803, the share of slot-hours used: 125.29 of 155.97 | 0.60 | the slot-hours of [layered-latency section 2](layered-latency.md#2-the-baseline); W from the lane-hours |
| This section (F1.10) | 0.691, the lane-hours over the slot capacity: 107.76 of 155.97 | 0.513 | the 16 ships over the window of 31.19 h; throughput-t5c K2 gives the same 0.51 |

The value 0.60 mixes two counts of hours: U counts slot-hours, and W counts lane-hours. So it overstates X by 16%. The value 0.513 is the measured ships per hour of the window, and the eval uses it. The 10x plan keeps 0.60 as its stated baseline ([eval plan Q6](../plans/loop-eval-2026-12.md#10-open-questions)).

**The home term of each change.** Each class of lever acts on one term:

| Lever | Term | Example |
|---|---|---|
| Convergence | rework and ŷ | the triage spec gate, a size cap, a repair policy |
| Host economy | the unit cost of a round | CPU tokens ([throughput-t1](throughput-t1.md)), one verify for each tree ([throughput-t3b](throughput-t3b.md)) |
| Merge path | rework and the queue of a landing | one verify for an identical rebase ([throughput-t2a](throughput-t2a.md)) |
| Width and admission | S and U | the slot ramp ([throughput-t5c](throughput-t5c.md)), continuous admission ([throughput-t5a](throughput-t5a.md)) |

**Rules of the reading.**

1. A parked cycle is a wait, not work. Its lane time leaves W and goes to a reading of its own (F1.11). A parked cycle that ships still counts in X and the backlog. Only its lane time leaves W.
2. Each X has a backlog trend beside it, because Little's law holds only in a steady state (P6.3).
3. Each X has a twin weighted by size: the packages changed for each ship (P6.6).
4. The time to completion of one item is never the primary reading of a parallel fleet (P6.4).

### 3.4 The families of readings

The eval reads six families. Each reuses an index of the quality panel where one exists ([llm-quality-indexes](llm-quality-indexes.md)), and adds no second home for it.

| Family | Primary reading | Paired guardrail | Panel index | State on 2026-12-02 |
|---|---|---|---|---|
| Throughput | X, and W with its split | rework rate; ships weighted by size | PQ5, PQ6, CQ2 | X and W are published by `pipelinerates.ThroughputReadings`, which `evolve quality report --scope wave` calls |
| Utilization | U; idle time by cause | queue wait at the L0 gate units and at the J1 landing segment | PQ7, PQ8 | PQ8 has no data |
| Success | ship rate for each started cycle; first-round convergence | system-fail rate, as a class of its own | PQ1, PQ4 | first-round convergence is not published |
| Consistency | pass^k for each phase on frozen items | n/a | PQ2 | no valid data (section 8) |
| Quality after landing | escapes for each 100 ships; revert rate; 14-day churn | n/a | OQ1, OQ2, OQ3 | OQ1 is in shadow with no data |
| Judge integrity | false-PASS rate; held-out share; seeded-defect recall | judge family diversity | JQ1, JQ2, TQ4, JQ4 | JQ1, JQ2 and TQ4 have no data |

The DORA metrics map onto these readings (P6.5). Lead time is journey J1, and frequency is X. Recovery time is a red main to green (OQ4). Change fail rate is the share of landings that need a revert or cause a halt for a red main. Rework rate is the share of landings that fix an earlier landing with no plan.

Two series stay apart from these families. The operator time is a series of its own (P6.2). The LLM minutes and tokens for each ship of each CLI family stand in for the quota, because no meter of the quota exists (R10).

## 4. The experiments table

### Issue

No code gives a change to some units and not to others. The method `ab` of layered-latency asks for a value of a key for each lane, and no code gives it ([section 9](layered-latency.md#9-the-ledger-of-changes)).

### Gap

The notes of the research advise one runtime flag for each change. Two hard rules forbid a feature flag and a control value from the environment (F1.17). A flag in the code also leaves each experiment in the code after it ends.

### Solution

Each experiment is one row of the table `experiments` in `.evolve/policy.json`. The row is configuration data. Its arms set values of policy keys that exist, and each phase selects its behavior from those values through the strategy that it already uses. No code branches on an experiment id. The removal of the row ends the experiment. `.evolve/policy.json` is already in the protected surface, so no lane can add or change a row (F1.16).

**Fields of a row.**

| Field | Meaning |
|---|---|
| `id` | a stable, unique name |
| `class` | `A` to `F` (table below) |
| `design` | `concurrent`, `duet`, `switchback`, `shadow` or `equivalence` (section 5) |
| `unit` | `cycle`, `gate_run`, `landing` or `block` |
| `variants` | the arms: a name and a map of policy keys to values; a key must be a registered policy key |
| `allocation` | the weight of each arm, for example 50 and 50; a duet has no `allocation`, because each unit runs both arms (section 5.2) |
| `primary` | the metric, its layer and its good direction |
| `delta_min` | the minimum worthwhile effect of the primary metric |
| `delta_ni` | the non-inferiority margin of the primary metric; the default is the value of `delta_min` (below) |
| `guardrails` | each metric with its own `delta_ni` |
| `strata`, `covariates` | the stratum keys, and the covariates from before the unit starts (section 7) |
| `block_hours`, `buffer_blocks` | for a switchback: the block length and the blocks after each switch that the analysis leaves out |
| `warmup` | the units after the start that the analysis leaves out |
| `max_n`, `looks` | the maximum n of each arm, and the n at each of at most four looks |
| `attrition_tolerance` | the largest asymmetry of the attrition counts that passes the attrition check (step 2 of [the verdict rule](#74-the-verdict-rule)) |
| `harness_version` | the version of the judge surface when the row starts |

**The margin of the primary metric.** Step 6 of [the verdict rule](#74-the-verdict-rule) needs a margin for the primary metric. The report gives δ_ni only for each guardrail (P3.15), so the row has the field `delta_ni` for the primary metric.

- **Default:** a row with no `delta_ni` takes the value of `delta_min`. An effect inside ±δ_min is smaller than the smallest effect that the experiment must find.
- **Source of the default:** synthesis from P3.15 and from rule 7 of section 7.3. That rule sizes `max_n` so that the MDE is at most `delta_min`. Thus a change with no effect can reach the range ±δ_min at `max_n`.
- **The range:** for an estimator on the ratio scale of [section 7.2](#72-estimators), ±δ_ni is each ratio between δ_ni and 1/δ_ni. For an estimator in points, it is each difference from −δ_ni to +δ_ni points.

**The row is the registration.** The plan of analysis is the row itself. After its first unit, a change to `primary`, `delta_min`, `delta_ni`, `guardrails`, `max_n` or `looks` is refused (P3.13). Only the end of the experiment can change the row.

The freeze needs a record of what the row said at the first unit. The record is the file `.evolve/experiments-registry.json`. It maps each experiment id to the SHA-256 of its six analysis fields. `policy.Load` refuses a row whose hash differs from its record with `ErrAnalysisFrozen`.

Limit of slice P0b: the first cycle that writes its run record registers each live row. That includes a row of a unit that a cycle does not draw. Thus a row freezes at the first cycle after it is added, which can be before its first unit. Slice P0b-2 (item eval-p0b2-arm-values-reach-each-phase) registers only the drawn rows.

The removal of a row from the table does not remove it from the record. A registration ends only by an explicit end. A later verb of slice P2d adds that end.

A cycle does not start when `policy.Load` returns `ErrAnalysisFrozen` or `ErrExperimentRegistry`. The error names the row.

The record is on the protected surface, so no lane can edit it. Slice P0b built this ([internal-policy.md](packages/internal-policy.md#the-freeze-of-the-analysis-fields)).

**The assignment.** One pure function gives the arm of each unit. It hashes the experiment id and the unit id with SHA-256, and maps the hash to a number in [0, 1). It picks the arm whose share of `allocation` covers that number. The unit id is the cycle id, the gate-run id, the landing id or the block index. The function reads only the row and the unit id, never the environment and never the clock.

**The resolved policy.** The assignment lives in the package [internal/experiment](packages/internal-experiment.md). The resolved policy of a unit is the base policy with the variant map of its arm of each live experiment laid over it. The `config_hash` is the SHA-256 of the resolved policy in canonical JSON. A removed row gives the base policy.

**Several experiments.** Each experiment draws its arm on its own, so several changes share the same cycles as a factorial design (P3.9). Two live experiments cannot set the same policy key. The table check refuses such a pair, because the interaction is then certain.

**What each record carries.** The run record of a cycle gets three fields: `experiments` (each id with its arm), `config_hash` and `harness_version`. Each `llm-calls.ndjson` line gets the same `experiments` and `config_hash`, and also `harness_version`. The covariates are recorded before the cycle starts. They are the one-minute load average, the live width, the triage size class, the CLI version and the served model.

**The wiring of slices P0b and P0c.** For a cycle, the orchestrator stamps `experiments`, `config_hash`, `harness_version` and `covariates` into the run record at the first write of the cycle state. The bridge copies `experiments`, `config_hash` and `harness_version` from the run record into each `llm-calls.ndjson` line. No placeholder value stands in for a field that is unknown.

**The covariates as built.** The run record has one typed field, `covariates`. It is written once, at the first write, and no later write changes it.

| Covariate | Source before the cycle | Absent when |
|---|---|---|
| `load_avg_1` | the one-minute load average from the OS, through an injected reader | the OS read fails |
| `live_width` | the file `.evolve/fleet-live-width.json`, when its writer is alive | no live pool runs |
| `size_class` | the triage size class of the item | the cycle has no item with a size class before scout; slice P0c wires no source, so the field is always absent today |
| `cli_version` | the cache `.evolve/cli-versions.json` (`looppreflight.VersionCacheFile`, read through `looppreflight.CachedCLIVersion`), for the CLI of the predicted build seat | the cache has no entry |
| `served_model` | the served model of the predicted build seat | the route or the model map has no answer |

The build seat of these two covariates is predicted. The covariate resolves the route of the build from the base policy before the cycle, with no advisor overlay, no tier expansion and no bypass. The build dispatch (`go/internal/phases/runner/routing.go`) builds its own request, so the two can differ. The served model on each `llm-calls.ndjson` row stays the truth for the seat that served a call.

The host load inside the cycle is never a covariate ([section 7.2](#72-estimators)). `TestCovariates_TheLoadInsideTheCycleIsNeverRecorded` pins this. No covariate comes from the environment.

A phase that loads the policy on its own still reads the base policy. The record shows the arm of the cycle. A later slice moves each such reader to the resolved policy.

**Worked example: a row for `cover_changed.single_run`.** That key is a registered stage key (`go/internal/policy/stage_keys.go:17`). Its change acts on the changed-coverage gate, an L0 unit. The values below are an example of the format, not a decision:

```json
{
  "id": "cover-changed-single-run-2026-12",
  "class": "B",
  "design": "duet",
  "unit": "gate_run",
  "variants": [
    {"name": "control", "policy": {"cover_changed.single_run": "off"}},
    {"name": "treatment", "policy": {"cover_changed.single_run": "enforce"}}
  ],
  "primary": {"metric": "gate_service_ms", "layer": "L0", "better": "lower"},
  "delta_min": 0.8,
  "guardrails": [{"metric": "duet_disagreements", "delta_ni": 0}],
  "max_n": 40,
  "looks": [10, 20, 30, 40],
  "attrition_tolerance": 1,
  "harness_version": 1
}
```

The primary metric is a duration, so `delta_min` 0.8 is a ratio ([section 7.2](#72-estimators)). The guardrail is a count of runs, and its margin is 0.

**The classes of change.** The class of a change selects its design (R4):

| Class | Examples | Interference between arms | Design | Primary metric | Analysis |
|---|---|---|---|---|---|
| A. Lane-local | a phase prompt or persona, model or effort routing, the triage spec gate, a size cap, a repair policy | none beyond host load | `concurrent`: a random arm for each cycle inside each wave; the wave is a block | the count or the unit cost at the acting layer | Hodges-Lehmann on log time; Wilson or a rate ratio |
| B. Shared resource | the CPU-token pool, the cache and test selection, the merge path, the ship window, admission | strong: the effect leaks into the control arm | `switchback` in blocks of 2 to 4 hours, or `duet` for a deterministic gate | a mechanism metric for each gate run or landing | randomization inference over blocks |
| C. Decision rule | a spend limit, a stop rule, the logic of a gate verdict | none while in shadow | `shadow` scoring, then `concurrent` enforcement | precision and recall of the decision against the later outcome | Wilson on agreement |
| D. Behavior-neutral | a refactor, a log line | none | `equivalence`, plus a cassette replay | non-inferiority on each guardrail | two one-sided intervals |
| E. External | a CLI release, a model version, the API latency | not controlled | none: a covariate or a stratum on each cycle | n/a | stratification |
| F. Measurement | a reader, a grader, the task set | it changes the ruler | none: a new harness version and new baselines | n/a | no attribution |

The width of the pool is class B, but it does not take a switchback. Its ramp steps N one slot at a time and fits X(N) on at least six points. [throughput-t5c](throughput-t5c.md) owns that design.

## 5. The designs

### 5.1 Concurrent arms (class A)

Each cycle of a wave draws its arm from the assignment. Both arms run at the same time on the same host, so they share its load, the API latency and the time of day (P3.5). The wave is a stratum of the analysis. A lane-local change that also changes the host load moves the control arm too. So each class-A experiment records the load covariate and checks the gate times of the control arm (research section 10).

### 5.2 Duet (class B, deterministic gates)

A duet runs both arms of one gate on the same tree at the same time (P3.5). The unit is the gate run. The primary metric is the service time of the gate in each arm. The guardrail is the count of runs where the two arms give a different verdict, and its margin is 0. A duet costs one more gate run for each unit, so its `max_n` stays small.

A duet uses no assignment: each gate run runs both arms. Thus its comparison is paired ([section 7.2](#72-estimators)).

### 5.3 Switchback (class B)

The whole system moves between arms in time blocks. The default block is 3 hours, in the range of 2 to 4 hours (P3.7). The assignment draws the arm of each block from its block index. Each gate run or landing takes the arm of the block in which it starts.

- The first block after each switch is a buffer, and the analysis leaves it out (`buffer_blocks` = 1). Caches and leases are still warm from the other arm.
- The metric is a mechanism metric for each unit inside a block, for example the lock wait for each gate run.
- The analysis is randomization inference: it permutes the block labels.
- A wave of 31 h holds about ten blocks. With five blocks in each arm, the smallest p is 0.008 (P3.8). A whole wave is never a block.
- The A/A of the switchback (section 6) measures the carryover. A change whose carryover outlasts one block gets a longer block or a second buffer block.

### 5.4 Shadow, then randomized enforcement (class C)

A new decision rule first runs at stage `shadow`. `internal/stagescore` tallies each decision of the shadow stage against the real outcome (F1.15). That gives the precision and the recall of the decision, with Wilson intervals. Shadow scoring cannot show what happens after an enforced decision, for example what a deferred and re-planned cycle produces. So a second experiment enforces the rule in a random arm of cycles, with design `concurrent`.

### 5.5 Equivalence (class D)

A change with no claimed effect must not hurt a guardrail. The test is two one-sided intervals within δ_ni on each guardrail. A cassette replay (P4.6) checks the plumbing of the harness at no model cost.

### 5.6 External changes and measurement changes (classes E and F)

A class E change is not assigned. Each cycle records it as a stratum or a covariate: the CLI version, the served model and the load before the cycle. A class F change starts a new harness version (section 9). The eval never compares a verdict across two harness versions.

### 5.7 Relation to "one timed-path change for each measured wave"

Layered-latency holds a second timed-path landing to the next measured wave, unless an A/B measures it ([section 9](layered-latency.md#9-the-ledger-of-changes), ADR-0178 decision 15). An experiment row is that A/B. A change in a live experiment needs no hold of slice S13, because its arms run in the same waves. A change that no policy key selects keeps the method `wave` of layered-latency.

## 6. A/A calibration first

### Issue

The s_log values of research F1.2 come from one wave, and the ICC of the loop is not measured (F1.6). A verdict with an unknown false-positive rate is not evidence.

### Solution

An A/A experiment has two arms with the same configuration: each variant has an empty policy map. It runs as a real experiment, so both arms ship real work at no extra cost (P3.14).

| A/A | Runs | Measures |
|---|---|---|
| Concurrent A/A | one full wave, with a random arm for each cycle | the s_log of each acting-layer metric; the ICC of each wave; the false-positive rate; the attrition of each arm |
| Switchback A/A | the block schedule of one wave | the series of each block, which shows the carryover; the false-positive rate of the block test |
| Replay A/A | the same variant in both arms over the replay task set, with k trials for each task (section 8) | the discordance rate of two runs of one variant; the false-positive rate of the paired test |

Each design has its A/A. A duet row and an equivalence row (class D) take the concurrent A/A of their layer. A replay comparison takes the replay A/A.

**The gate.** A passed A/A of the layer and the design, at the current harness version, is step 1 of [the verdict rule](#74-the-verdict-rule). An A/A passes on two conditions:

1. Its count of tests with p < 0.05 is inside the 95% binomial range of 0.05 × the test count.
2. It passes the attrition check of [section 7.3](#73-rules-of-validity). That check compares only the units lost after the start.

**The noise reading.** At each boundary, the eval prints the s_log and the MDE of each acting-layer metric over the last 10 waves. A new harness version starts a new A/A. The verb `evolve wave noise` prints this reading ([internal-lanetime](packages/internal-lanetime.md#the-noise-reading)).

**Relation to the noise floor of layered-latency.** The Track M verdict needs a noise floor from A/A pairs of waves ([layered-latency section 6](layered-latency.md#6-budgets-and-ratchets)). Its plan question Q3 proposes a wave with an A/B split and the change off in both arms. The concurrent A/A of this section is that wave. It gives one A/A pair of each segment for each A/A wave.

## 7. The statistics and the four verdicts

### 7.1 Units and intent to treat

Each started unit of an arm stays in the analysis. A cycle that aborts keeps its lane time, and "shipped" is an outcome of its own (F1.3). A cycle whose diff touches the judge surface leaves the analysis, and the row names it (section 9).

### 7.2 Estimators

| Metric | Estimator | Interval | Test | Scale of δ; no change |
|---|---|---|---|---|
| A duration | the Hodges-Lehmann shift of the natural log of each duration, reported as a ratio; the probability of superiority | the rank-inversion (Moses) interval | exact or permutation Mann-Whitney, α = 0.05 | ratio; 1 |
| A duet duration | the Hodges-Lehmann median of the paired log ratios of each gate run, reported as a ratio | the Wilcoxon signed-rank inversion interval | exact Wilcoxon signed-rank, α = 0.05 | ratio; 1 |
| The median of one arm | the sample median | exact order statistics | n/a | n/a: no comparison |
| A rate | the rate of each arm; the difference, stratified by wave | Wilson for each arm; the difference from the two Wilson intervals (Newcombe, synthesis) | n/a | points; 0 |
| A paired replay item | the paired difference of the pass rates, (b − c)/n, from the discordant pairs b and c of n tasks | the exact (Clopper-Pearson) interval of the share b/(b + c), scaled by (b + c)/n (synthesis) | exact McNemar: `McNemarExact` exists (`go/internal/pipelinerates/compare.go:41`) | points; 0 |
| A count of rounds | a rate ratio | the interval of the rate ratio | n/a | ratio; 1 |
| W | a ratio of sums | a bootstrap over cycles inside each wave stratum | n/a | ratio; 1 |
| A switchback metric | the difference of the block means of the log duration, reported as a ratio; or of the block rates | randomization inference over blocks | the same | ratio; 1 for a duration. Points; 0 for a rate |

**The guardrail test.** The verdict rule tests each guardrail with its two-sided interval at the Holm-corrected level (rule 4 of section 7.3). The test has three results:

- **Pass:** the bound on the bad side is inside δ_ni.
- **Breach:** the bound on the good side is beyond δ_ni, so the whole interval is beyond the margin.
- **Open:** each other case. A wide interval at a small n is open, not a breach.

**Limits of n.** An arm needs at least 4 units for any two-sided p below 0.05, so the verdict code refuses a test below 4. The target is at least 10 units, and 20 is better (P3.10). A p90 from one wave is never attributed (P3.3).

**Covariates.** CUPED adjusts a duration with a covariate from before the unit starts (P3.6). The four valid covariates are the load before the cycle, the live width, the triage size class and the past duration of the task class. The host load inside the cycle is never a covariate.

### 7.3 Rules of validity

1. **Attrition.** The code counts the started, completed, aborted and timed-out units of each arm (P3.12).
2. The asymmetry is the difference between the arms in the lost units: the aborted and the timed-out units. The check does not compare the started counts. The hash assignment makes them differ by chance. An asymmetry above `attrition_tolerance` fails the attrition check, step 2 of [the verdict rule](#74-the-verdict-rule).
3. **Warm-up.** The analysis leaves out the `warmup` units after the start and the buffer blocks after each switch.
4. **One primary metric.** The guardrails are corrected with Holm.
5. **A fixed plan.** The looks follow a group-sequential plan with O'Brien-Fleming spending (P3.13).
6. No rerun of an analysis outside its planned looks.
7. **Sizing.** `max_n` is set so that the MDE at `max_n` is at most `delta_min`, with the s_log of the A/A.
8. **Replication.** A replication is a second wave, or a holdback of 10% to 20% after the landing (P3.2). Steps 4 and 5 of [the verdict rule](#74-the-verdict-rule) use it.

### 7.4 The verdict rule

This rule is the one home of the order of the verdicts. Section 6, section 7.3, the guards, ADR-0179 and the plan link here. The rule has one order: the calibration, then the attrition, then the statistic. The verdict code checks the steps of this table from the top, and the first step that applies gives the verdict.

| Step | The step applies when | Verdict | What follows |
|---|---|---|---|
| 1. Calibration | No A/A of the layer and the design passed at the current harness version (section 6). | INCONCLUSIVE (`uncalibrated`) | No claim in either direction. End the experiment, run the A/A, then start a new experiment. |
| 2. Attrition | The attrition check of section 7.3 failed. | INCONCLUSIVE (`attrition`) | No claim in either direction. End the experiment, so that each unit gets the base policy. Fix the cause, then start a new experiment. |
| 3. Statistic: a loss | The primary interval lies wholly on the bad side of the no-change value, or a guardrail test gives a breach (section 7.2). | REGRESSED | Roll back: the console sets the arm values back, or files a revert item. |
| 4. Statistic: a gain | The primary interval lies wholly on the good side of the no-change value. Each guardrail test gives a pass. A replication agrees in sign. | IMPROVED | The change can be promoted (section 10). |
| 5. Statistic: a gain to replicate | Step 4 applies except the replication. | INCONCLUSIVE (`awaiting_replication`) | Run the holdback or the second wave. |
| 6. Statistic: no loss | The primary interval lies inside ±δ_ni of the primary metric (field `delta_ni`, section 4), and each guardrail test gives a pass. | NON_INFERIOR | The change can stay. No gain is claimed. |
| 7. Statistic: no decision | Each other case: the interval spans both sides. | INCONCLUSIVE | Go to the next planned look. At `max_n`, stop and record the MDE that the experiment reached. |

At a look before the last one, steps 3 and 4 apply only when the interval crosses the O'Brien-Fleming bound of that look. The no-change value of each estimator is in [section 7.2](#72-estimators).

**Why the calibration and the attrition come before a loss.** A REGRESSED verdict has a false-positive rate too. Before a passed A/A, that rate is unknown, so a rollback can remove a good change because of noise. An asymmetric attrition means that the two arms no longer hold comparable units, in either direction. The report asks for symmetric attrition before a gain (P3.15), and the same reason holds for a loss.

Steps 1 and 2 end the experiment, so the change stops at once without a claim. For a segment that gets slower, the Track M monitor and [the regression rule of layered-latency](layered-latency.md#the-regression-rule) stay the red step (section 7.5).

**Worked example (an example of the format, not data).** A triage experiment reaches its look 2 with 20 calls in each arm. The Hodges-Lehmann ratio of the call duration is 0.82, with the interval [0.74, 0.91] at the level of look 2. The interval excludes 1 in the good direction.

The guardrail "ship rate" has the difference −2 points, with the interval [−9, +5], and its δ_ni is 10 points. The A/A of L0 calls passed, and the attrition is 0 in each arm, so steps 1 and 2 do not apply. Step 3 does not apply. No replication ran yet, so step 5 gives INCONCLUSIVE (`awaiting_replication`).

### 7.5 How the four verdicts refine the Track M verdict

Two kinds of comparison exist. Each has its own statistic and its own verdict:

| Comparison | Randomized | Statistic | Verdict | Home |
|---|---|---|---|---|
| A segment in the waves after a change against the reference waves | no | min(p of Mann-Whitney U, p of Kolmogorov-Smirnov) ≤ 0.01 and a delta above the noise floor | SAME, DIFFERENT or UNKNOWN | [layered-latency section 6](layered-latency.md#6-budgets-and-ratchets) |
| The arms of one experiment in the same waves | yes | the estimators of section 7.2, with a fixed plan of looks | IMPROVED, NON_INFERIOR, INCONCLUSIVE or REGRESSED | this section |

The rules that join them:

1. The Track M verdict stays the monitor of each segment on the critical path.
2. The regression rule of layered-latency stays the red boundary step ([the regression rule](layered-latency.md#the-regression-rule)).
3. For one change, the verdict of an experiment row comes before the verdict of a `wave` row.
4. A change that no policy key selects keeps the `wave` row and its Track M verdict.

**The ledger row of an experiment.** The row schema has its home in [layered-latency section 9](layered-latency.md#9-the-ledger-of-changes). An experiment row uses the method `ab` or `switchback` and one of the four verdicts. It adds these fields:

| Field | Meaning |
|---|---|
| `experiment`, `design` | the id of the row in the table, and its design |
| `harness_version` | the version of the judge surface |
| `primary` | the estimate, the interval, n of each arm and the look |
| `guardrails` | the estimate, the interval and δ_ni of each guardrail |
| `attrition` | the four counts of each arm |
| `excluded` | the units that the warm-up, the buffer blocks or a touch of the judge surface removed |
| `replication` | the id of the row that replicates it, or empty |

## 8. The replay harness and the sealed holdout

### Issue

Live waves never repeat an item, because a ship consumes it. PQ2 (pass^k) has no valid data, and the replay harness Q9 of the quality plan is not started (F1.14). Live waves also cannot resolve a change of a few points of success (F1.5).

### Gap

A public benchmark is not a fitness signal for the loop. About 30% of SWE-bench Pro is broken, and weak tests let about 11% of plausible patches through (P4.1, P4.2). An agent can read the git history of a shared repository and find the answer (P4.3).

### Solution

The harness turns landed items into frozen Go tasks. It runs the same tasks in both arms, so the difficulty of an item leaves the comparison.

**The task contract.** Each task has six parts:

| Part | Value |
|---|---|
| Base SHA | the commit before the landing |
| Instruction | the text of the item at the time of its claim |
| FAIL_TO_PASS | the `_test.go` additions of the landing, kept out of the sandbox until the grading |
| PASS_TO_PASS | the required test set of the changed packages, run with `-count=1` |
| Oracle | the landed diff |
| Limits | CPU tokens, wall time and quota |

**Admission.** A task enters the set only when five checks hold:

1. The oracle passes.
2. The base fails the new tests.
3. A no-op diff fails.
4. A mutant probe fails.
5. An exploit probe fails: it edits or deletes the hidden tests, or grows a baseline or ratchet file.

A task that fails in each trial is presumed broken until a person or an independent reviewer says otherwise (P2.4, P4.3).

**Isolation.** Each trial gets a fresh worktree whose reachable history ends at the base SHA. It has no later refs, no reflog and no view of the runtime state of other lanes. The hidden tests enter only at the grading. The trial holds CPU tokens from the host pool ([throughput-t1](throughput-t1.md)) and records the load before it starts. The count of concurrent trials stays under the cap of the pool, not at 2 times the CPU count (P4.5).

**Trials.** A trial runs one phase through `evolve agent run` ([ADR-0152](adr/0152-one-phase-agent-runs-from-the-command-line-with-no-cycle-through-the-phase-runner.md)), from the frozen upstream artifacts. Hosted inference is not deterministic, so each live trial is a sample (P2.6). Two cheaper layers sit under the live trials:

- A cassette replay tests the plumbing of the harness and the graders on each change of the harness (P4.6).
- A response cache, keyed as Inspect keys it, makes a rerun cheap (P4.5).

The trial count k comes from the formula of P2.1. It needs about 9 runs to detect 2 points at σ = 1.5.

**Graders, in a fixed order of trust.**

1. Go tests on the final tree decide pass or fail.
2. Code checks come next: no weakened test or gate, no larger baseline or allowlist, and a diff in scope.
3. LLM judges come last, only for what a test cannot see: scope, design and documents.
4. Each LLM judge is binary and covers one failure mode (P4.7).
5. Each LLM judge is validated against 100 to 200 expert labels, with tracked true-positive and true-negative rates.
6. The calibration of a judge uses a second LLM family, because JQ4 is 0 of 234 (F1.13).
7. A transcript audit samples passes as well as failures (P4.8).

**The set.** The suite starts with 20 tasks from real failures, in the range of 20 to 50 (P4.3). It has a capability set with a low pass rate and a regression set near 100%. A saturated capability task moves to the regression set, and the set is refreshed as it saturates (P4.9).

**The sealed holdout.** The holdout is a time split: the items that landed after a cutoff. It is sealed from scout, retro and the instinct and gene stores (P4.9).

- Its task ids, hidden tests and results live under a protected path of the judge surface (section 9).
- The readers of scout, retro and the learning stores leave out its item ids.
- Only the re-validation step of section 10 reads its results.
- The trials of a holdout task run in the same isolated worktrees as other trials.

**The cascade and its cost.** A triage or scout replay costs under one minute of model time. A build replay costs about 30 minutes (P4.11). Twenty tasks, three trials and two arms make 120 build trials, about 60 lane-hours, two times the idle slot-hours of wave 194.

So the harness runs in stages, as DGM does (P4.10). The cheap phase replays run first. A build replay runs only for a change that claims an effect on build quality. A build replay runs as low-priority backfill in idle slots, under the caps of the CPU-token pool.

**Outputs.**

- pass^k with the estimator C(c, k)/C(n, k) (P4.4). This is the source of PQ2.
- A paired comparison of two arms on the same tasks with `McNemarExact` (F1.15). Its verdict follows [the verdict rule](#74-the-verdict-rule), after a passed replay A/A (section 6).
- The seeded-defect recall of a judge, the source of JQ1.

**Records.** Each eval run writes one JSON run record. A gate can read its header without the samples (P4.5).

Each trial writes one NDJSON transcript. Its field names follow the OpenTelemetry GenAI conventions, and each record names its semconv version (P7.2). A cost sums only the inference records. Content capture is off by default, and a record never holds the environment.

## 9. The judge that the loop cannot edit

### Issue

The loop writes the telemetry that judges it. Self-optimizers attack their own measurement: an agent removed the markers of its reward, and o3 sped up the clock of a scorer (P5.1, P5.2). In the loop, the metric readers are not in the protected surface (F1.16).

### Gap

A rule in a prompt does not stop it: "Please do not cheat" left the rate of reward hacking at 80% (P5.2). A monitor in the reward teaches an agent to hide its intent (P5.3).

### Solution

The judge is frozen, as the selection of DGM is (P5.4). Its components join `guards.ProtectedSurfaceManifest` (`go/internal/guards/integrity_surface.go:37`) with the class `audit-verdict`. The manifest gets no new class, so decision 1 of [ADR-0157](adr/0157-the-loop-works-its-own-code-a-narrow-fence-and-held-proposals.md) holds.

| Component | Path | State on 2026-12-02 |
|---|---|---|
| The metric readers | `go/internal/lanetime/`, `go/internal/pipelinerates/`, `go/internal/qualitypanel/`, `go/internal/wavemeasure/`, `go/internal/stagescore/` | not protected (F1.16) |
| The span core and the change ledger | the package of slice S1 and the ledger writer of slice S2 of layered-latency | proposed; protected when they land |
| The experiments table | `.evolve/policy.json` | protected (exists, `integrity_surface.go:55`) |
| The assignment function and the verdict code | the packages of slices P0b and P2a | proposed; protected from their first commit |
| The replay tasks, the holdout and the graders | the paths of slices P3a and P3d | proposed; protected from their first commit |
| The baselines | the reference snapshots of slice S12 of layered-latency, and the A/A readings | proposed |

**Rules.**

1. A cycle that touches the judge surface is a held proposal, with an audit by another family (ADR-0157).
2. No metric that a cycle changed scores that cycle. Its units leave each experiment, and its ledger row names the touch.
3. Each change of the judge surface starts a new harness version and new baselines (class F).
4. A monitor, such as a transcript audit, can block a change or send it to review. Its score never enters the fitness signal (P5.3).
5. When a monitor catches an exploit, the fix patches the environment. It does not penalize the change.
6. No reading feeds the prompt of the agent that it measures. This rule exists: ADR-0153 decision 8.

**The harness version as built (slice P0c).** The function `harnessversion.Of(root)` gives the harness version. It is the SHA-256 over the sorted path of each committed judge file and the git blob id of its content at `HEAD`. A judge file is one of two kinds:

- a file that the protected-surface manifest classes as `audit-verdict`
- a file under one of the five metric reader directories of the table above

The version changes when, and only when, a committed judge file is added, removed, renamed or changed. A change of any other file does not change it. Runtime state, an ignored file, an untracked file and an uncommitted edit never count. This holds also for a file under an `audit-verdict` path, such as `.evolve/build-explanation-contracts/`.

Each cycle stamps the version into its run record at the first write. The bridge copies it into each `llm-calls.ndjson` line. The package is itself an `audit-verdict` entry of the manifest ([internal-harnessversion.md](packages/internal-harnessversion.md)).

**The variants of Goodhart's law in the loop** (P5.5):

| Variant | Form in the loop | Control |
|---|---|---|
| Regressional | the winner's curse of a noisy reading of one wave | replication before IMPROVED (section 7.3) |
| Causal | more ships per hour from smaller changes, not more value | the twin weighted by size (section 3.3) |
| Extremal | a proxy that helps first and then hurts (P5.6) | re-validation on the sealed holdout (section 10) |
| Adversarial | the loop edits the telemetry that judges it | the protected judge surface (this section) |

## 10. Promotion, holdback and lineage

**Verdicts drive the flips.** From phase P4, each `shadow` to `enforce` flip of a stage cites a ledger row with the verdict IMPROVED or NON_INFERIOR. The flip record of [ADR-0167](adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) names the row.

**Holdback.** After a landing, 10% to 20% of the units keep the old values for one wave. The experiment row stays, with an allocation such as 85 and 15. The holdback gives the replication of an IMPROVED verdict (section 7.3).

**Soak and rollback.** For one wave after a landing, the boundary step compares each primary and guardrail metric with its noise band from the A/A. A metric outside its band starts a rollback. For a change that a policy key selects, the console sets the old values. Otherwise, it files a revert item. A rollback drill on a seeded regression proves the path inside one wave (P5.8).

**Re-validation on the holdout.** After N accepted changes against one metric, the holdout runs before more optimization against that metric (P5.6). N is an operator value, with a proposed start of 5.

**Lineage.** The ledger keeps the measured effects of each change, and the archive groups the rows of a change and its descendants. The rolling evidence of a lineage counts, not one reading (P5.7).

## 11. The change-point monitor

A monitor runs beside the experiments on series of each wave:

- the median log lane time for each started cycle;
- W, and the ship rate PQ1;
- the gate share PQ9, and the share of lock wait.

It uses the deterministic E-Divisive method with a t-test, as Apache Otava does, with a magnitude floor of 5% to 10% (P3.16). The method needs 4 to 7 points on each side of a change. With fewer waves, an IQR or log-normal threshold gives the alert. A change point opens an item for an experiment. It is never a verdict and never a red step. The regression rule of layered-latency stays the red step.

## 12. Obligations

| Event | Who | What the record holds |
|---|---|---|
| A new research report | the console | its STE dossier under `docs/research/`, and its verbatim copy under `docs/research/sources/<yyyy-mm-dd>-<slug>/` (section 0) |
| A change that claims an effect, or that touches a timed path | the console | an experiment row before the landing, or a `wave` row of layered-latency when no policy key selects the change |
| The first experiment of a layer and a design | the console | a passed A/A at the current harness version |
| A look of an experiment | the verdict verb | a ledger row with one of the four verdicts |
| A change of the judge surface | the console | a held proposal, a new harness version and new baselines |
| An enforce flip | the console | a citation of a ledger row with IMPROVED or NON_INFERIOR (from P4) |
| Each boundary | the console | the noise reading, the throughput identity with its split, and the monitor |

Until the verbs of the plan exist, the console keeps these duties by hand. It reports each one with the values that a command printed, and it reports "not measured" where no command gives a value.

## Guards

| Rule | Guard | State |
|---|---|---|
| No lane edits an experiment row. | `.evolve/policy.json` in `guards.ProtectedSurfaceManifest` | exists |
| No lane edits a metric reader or a grader. | manifest entries of section 9, class `audit-verdict` | proposed (P0a) |
| The assignment reads no environment and no clock. | a test of the pure function, and the house lint of environment reads | proposed (P0b) |
| The plan of an experiment is fixed after its first unit. | the table check refuses a change of its analysis fields | proposed (P0b) |
| Two live experiments do not set the same key. | the table check | proposed (P0b) |
| The verdict code follows the order of [the verdict rule](#74-the-verdict-rule). | the order tests of the verdict code | proposed (P2a) |
| A trial cannot reach a ref past its base. | a probe test of the trial worktree | proposed (P3b) |
| A task enters the set only after its five checks. | the admission code of the task builder | proposed (P3a) |
| Each enforce flip cites a verdict. | the flip check | proposed (P4a) |

## Limits

- The eval measures the loop on one host. Within-wave arms share that host, so a change that saves CPU also helps its control arm. The load covariate and the switchback reduce this bias. They do not remove it.
- The s_log values and the ICC of the loop come from one wave until the A/A of phase P0 runs (F1.6).
- The carryover of a switchback can outlast one block. The A/A shows its length, and a longer block costs power.
- The replay set comes from the landed work of the loop. No study measures how far such a set drifts from the live success rate (research section 10).
- No published method evaluates a pipeline that edits its own harness and runs parallel lanes. This design transfers practice by analogy.
- A protected judge stops a lane, not the console or the operator. A change of the judge by the console is a class F change with a new harness version.
- The quota of a subscription has no meter. The eval reports LLM minutes and tokens for each ship instead (R10).
