# Layered latency: each layer measures its time, finds its critical path and locks it

> [ADR-0178](adr/0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md) · plan: [layered-latency-2026-12](../plans/layered-latency-2026-12.md) · research: [layered-latency-2026-12](../research/layered-latency-2026-12.md).
> This file is the spec of record for the latency layers, the span model, the critical path, the budgets and the ratchets. It is also the spec of record for latency coverage, the static journey tests, the report, the ledger of changes and the baseline. The MUST rules M1 to M8 are in [operating-policy section 0.1](../operations/operating-policy.md#01-latency-measurement-a-must-policy-for-each-llm-and-each-change), and this file gives their detail.
>
> The research holds the evidence. The plan holds the candidate designs and the build slices. The ADR holds the decision.
>
> **Refined by the loop eval.** [loop-eval](loop-eval.md) ([ADR-0179](adr/0179-the-loop-is-judged-by-an-eval-that-measures-each-change-at-the-layer-where-it-acts.md)) refines three parts of this file. They are the verdict of a randomized change, the method `ab` of the ledger and the source of the A/A pairs. Each refined part below says so in a note.
>
> **Status:** proposed, 2026-12-02. Each part of sections 4 to 10 is proposed, except where a row says "exists". Slice ids (S1 to S13) refer to [plan section 6](../plans/layered-latency-2026-12.md#6-components).
>
> **Terms used throughout:**
> - **Layer:** one of the five sizes of timed unit. L0 is one LLM call or one smallest unit. L1 is one exported API. L2 is a phase, L3 a cycle (a lane), and L4 a journey or a wave.
> - **Span:** one timed unit, with a start, an end, a parent, a layer, a class and a mode.
> - **Class:** `work` or `wait`. A wait span names its kind: `lock`, `queue`, `retry`, `boot` or `ci`.
> - **Mode:** `sync` if the parent waits for the span, `async` if the parent does not wait.
> - **Self time:** the wall time of a span that no child covers.
> - **Critical path:** the chain of spans that sets the end time of the root.
> - **Exclusive time:** the part of a span on the critical path that no child on the critical path covers.
> - **Slack:** the time by which an off-path span can grow before it ends after the on-path sibling that skipped it (section 5, step 5). It is a conservative bound. Past that point, the span moves the end time of the root only if a later unit on the path waits for it. The records do not say if one waits.
> - **Track S and Track M:** the static track (deterministic tests and hard gates) and the measured track (wall time from real waves, with statistics).
> - **Journey:** a critical user journey (CUJ) seen from the high level, for example J1 "an inbox item is filed, and it lands on the local main". Section 3 gives the rule for the set of journeys.
> - **Timed path:** a package or a configuration key whose code runs inside a span at run time. The list is data (section 9).
> - **Other uses of the names L0 to L5.** The CI telemetry spec [ci-telemetry-and-critical-path](ci-telemetry-and-critical-path.md) (the design of [ADR-0135](adr/0135-ci-measures-itself-before-it-changes-its-shape.md)) names its CI units with the levels L1 (test) to L5 (workflow). The guidance registry names its digest layer L0. Neither is a layer of this spec. This spec writes "CI level" before a CI level, for example "CI level L2 (package)". The CI critical path of section 5 is a path over CI levels, not over these layers.

## Table of contents

- [1. Goals](#1-goals)
- [2. The baseline](#2-the-baseline)
- [3. The layers](#3-the-layers)
- [4. The span model](#4-the-span-model)
- [5. The critical path](#5-the-critical-path)
- [6. Budgets and ratchets](#6-budgets-and-ratchets)
- [7. Latency coverage of each exported API](#7-latency-coverage-of-each-exported-api)
- [8. Static journey tests](#8-static-journey-tests)
- [9. The ledger of changes](#9-the-ledger-of-changes)
- [10. The report](#10-the-report)
- [11. Map of each record to a layer](#11-map-of-each-record-to-a-layer)
- [12. Obligations](#12-obligations)
- [Guards](#guards)
- [Limits](#limits)

## 1. Goals

The goals come in this order, because each later goal reads the spans of G1.

| Goal | Rule | Measure | Target |
|---|---|---|---|
| G1. Each layer records its spans. | M1, M2 | The share of lane time that a named L0 span covers. | 95% or more for build, ship and audit. |
| G2. Code calculates the critical path of each layer. | M4 | The report prints the path of each layer. | Each measured wave. |
| G3. Each exported API has a latency test. | M3 | Latency coverage (section 7). | 100% for new code. The floor of the tree only goes up. |
| G4. Each layer is locked. | M5 | A budget and a ratchet for each layer. | A regression is a red gate with its reason ([the regression rule](#the-regression-rule)). |
| G5. Static tests go from the journey down. | M6 | Tests T1 to T6 (section 8). | Each layer, with no wall clock. |
| G6. Each change has its measured delta. | M7 | Rows of the ledger (section 9). | Each change on a timed path. |
| G7. A measured wave comes before more feature work. | M8 | A layered report against the baseline. | After each major change. |

The 95% target of G1 comes from F1.6 and F1.7 of the research. One ship span of 3h19m had no named part. CRISP truncated under 5% of the time of its traces (P4.5), so a 5% residual is a known working limit.

## 2. The baseline

This section is the one home of the baseline numbers. Other documents link here and do not copy the numbers.

**Source of each number.** The read-only verb `evolve wave latency` printed each value below. It ran on the runtime hub `/Users/danleemh/ai/claude/evolve-loop/runtime`, with `--project-root`, at 2026-12-01T22:45Z (06:45 local time on 2026-12-02). Each row names its flag.

| Number | Wave 194 (`--wave 194`) | Wave 195 (`--wave 195`) |
|---|---|---|
| Cycles | 34 (2687 to 2721) | 19 (2723 to 2741) |
| Lane time | 107h45m36s | 67h38m52s |
| Wave window | 31h11m38s | 14h58m6s |
| Average live lanes | 4.02 of 5.00 | 4.64 of 5.00 |
| Slot-hours used | 125.29 of 155.97 (80.3%) | 69.40 of 74.84 (92.7%) |
| Build: time, share | 53h1m19s, 49.2% | 30h17m52s, 44.8% |
| Build: model, host, lock wait | 26h23m1s, 26h38m18s, 5h58m54s | 17h7m3s, 13h10m49s, 3h14m30s |
| Build: `gates`, `gate-med` | 77, 18m48s | 44, 18m47s |
| Ship: time, share (all host) | 29h6m56s, 27.0% | 26h27m21s, 39.1% |
| Audit: time, share | 20h10m9s, 18.7% | 7h12m21s, 10.7% |
| Audit: model, host, lock wait | 3h58m5s, 16h12m4s, 2h35m25s | 1h17m5s, 5h55m16s, 1h13m30s |
| Audit: `gates`, `gate-med` | 60, 16m15s | 28, 13m14s |
| tdd: time, share | 2h59m11s, 2.8% | 2h37m11s, 3.9% |
| Gap between phases | 1h12m41s, 1.1% | 35m0s, 0.9% |

**Lane time to a PASS.** Both runs printed the same lines, because the verb takes the last 20 builds of each family and not one wave (`go/cmd/evolve/cmd_wave_latency.go:214-224`).

| Family | Builds | Passes | Lane time | Per pass |
|---|---|---|---|---|
| agy | 20 | 15 | 75h27m18s | 5h1m49s |
| claude | 20 | 15 | 85h13m33s | 5h40m54s |
| agy-claude | 1 | 1 | 18m3s | 18m3s |

**How to read three columns.** These notes prevent three wrong readings:

- `gates` counts the LLM calls in the spans of the phase. `gate-med` is the median host gap after a call (`go/internal/lanetime/phases.go:53-63`, `:111`). So "77 gates" means 77 build calls, not 77 gate runs.
- The lock wait is a part of the host time. The code clamps it to the host time of each span in one place (`go/internal/lanetime/samples.go:36-51`). The phase totals are the sums of these spans. So the samples of a wave always add up to its phase totals. Model plus host equals the phase time. The rebuilt snapshot of waves 194 and 195 has the same phase totals as the first one, so no number in the tables above changed.
- "About 5 h for each PASS" is the agy line, 5h1m49s. It is a rolling value of each family.

**The reference.** Waves 194 and 195 are the fixed reference of each Track M comparison (section 6). Only an operator decision changes the reference. A new reference gets a row in this section with its command, its hub and its date.

**The keeper of the reference samples.** A Track M verdict compares samples, not totals. So it needs the values of each cycle and each segment of waves 194 and 195, and the tables above hold only totals.

- Today these values exist only in the run dirs of the hub. On 2026-12-02, a listing of `.evolve/runs` on the hub showed a run dir for each number from 2687 to 2741, except 2701 and 2722. That is 34 run dirs for wave 194 and 19 for wave 195, the cycle counts that the verb printed. The snapshot (`missing_cycles`) names three cycles with no readable run dir: 2686 and 2701 for wave 194, and 2722 for wave 195. The cycle 2686 is below the first run dir of wave 194 in that listing, so the listing does not show it.
- gc has no pin for a run dir. It lists each run dir under `runs/` for removal (`go/internal/gc/discover.go:42-66`), so a later gc can remove a reference cycle.
- Slice S12 adds the flag `--samples` to `evolve wave latency --json`. The flag prints the lane time of each cycle and the time, model, host and lock wait of each phase span. It also prints each L0 unit that the records of today time (section 11).
- The console writes the output for each reference wave to `docs/research/pipeline-health-readings/<date>/latency-reference-194.json` and `latency-reference-195.json`, and adds the two paths to this section. Each Track M verdict reads these files, not the run dirs. The snapshot of 2026-12-02 is in [the readings folder](../research/pipeline-health-readings/2026-12-02/README.md).
- S12 is the first slice of the plan order, because gc can act before any other slice lands.

**Limit.** If gc removes a reference cycle before S12 runs, the snapshot names the cycle as missing, and the n of the reference drops by one. The totals in the tables above stay as the verb printed them, and they are not samples.

## 3. The layers

### Issue

The code of 2026-12-02 has time records at each layer, but four defects stop a layered view:

- An `llm-calls.ndjson` row times a whole bridge try, so no record gives the time for the API to generate the result (research F2.1, F2.2). No production driver records the first output or the last output of one request (F2.3, F2.3a).
- A phase has two durations with the same name and different scopes (F2.7).
- Ship, the largest host phase of wave 195, has no timed part (F2.6).
- `gates` counts calls, not gates (section 2).

### Gap

The current records join by the phase name and by time stamps only. No record has a span id or a parent (F2.11). So no code can nest the units or walk a critical path.

### Solution

Each layer has one unit, one start event and one end event. The column "Source to build" names the slice that adds the source.

| Layer | Unit | Start and end | Source today | Source to build |
|---|---|---|---|---|
| L0 call | one LLM API request | send, first output (TTFT), last output (TTLT) | none for one request. Each driver records the bridge try (F2.1), and `claude-tmux` records one time stamp for each assistant message (F2.3a) | S6: the TTFT and the TTLT of each request, for each driver, with a timing contract |
| L0 unit | one gate step, one test or tool run, one lock or queue wait | the call and the return of the unit | floor steps, verify-lock waits, local-CI tiers (F2.5) | S3, S4, S5: ship, build and audit units |
| L1 API | one exported function or method | at run time: the L0 spans that the API runs, grouped by `api` (a view, section 4); in tests: one measured call | none (F3.2) | S10: the latency test of each API; S1: the `api` field |
| L2 phase | scout, triage, tdd, build, audit or ship | `phase.dispatched` to `phase.outcome` or `phase.aborted` | `internal/lanetime` spans (exists) | S2: the span adapter |
| L3 cycle | one lane run of one cycle | the first span start to the last span end | `internal/lanetime/cycle.go` (exists) | S7: the lane pair `LOOP_ORCH_LANE_LAUNCHED` to `LOOP_ORCH_LANE_EXITED` |
| L4 journey | each journey of the CUJ set (below) | J1: `Item.FiledAt` to the commit time of the landing | none (F2.10) | S7: the journey join |
| L4 wave | one wave and its integration batch | `wave.started` to `wave.ended` | `wave.Store` records (exists) | S7: the wave critical path |

**L0 for each driver: what the code records today.** The lanes run the tmux drivers. `bareDriverMap` maps `claude` to `claude-tmux`, `codex` to `codex-tmux` and `agy` to `agy-tmux` (`go/internal/bridge/driver.go:68-73`). Each `llm-calls.ndjson` row has `timing_scope` `bridge_dispatch`, with `started_at`, `ended_at` and `duration_ms` of the whole try (research F2.1). The column "Rows" counts the `llm-calls` rows of the run dirs of cycles 27xx on 2026-12-02.

| Driver | Rows | Each try | Each request (assistant message) | TTFT and TTLT of one request |
|---|---|---|---|---|
| `claude-tmux` | 534 | the `llm-calls` row | one `llm-turns.ndjson` line with `ts`, tokens and tools (F2.3a) | none |
| `agy-tmux` | 13 | the `llm-calls` row | one `llm-turns.ndjson` line with tokens and no `ts` (F2.3a) | none |
| `agy-claude-tmux` | 6 | the `llm-calls` row | no line | none |
| `codex-tmux` | 0 | the `llm-calls` row | no source of turns (F2.3a) | none |
| `claude-p` | 0 | the `llm-calls` row | stream-json, only with `stream_output` (F2.3) | `ttft_ms` is in the stream, and no production code reads it |

So no driver of the lanes gives the L0 call of M1 today. The `boot_ms` of a phase is not a wall time either: it counts the sleeps of the boot loop (F2.3b).

**S6: the L0 instrumentation to build.** For each driver, S6 adds the time of the send, of the first output and of the last output of each request. Each value names its source in `first_output_source`. Each source gets a timing contract and a red test first, as the design of model telemetry asks (`docs/architecture/model-attempt-telemetry.md:88-91`). The candidate sources are these. None of them is a measurement until its contract test is green:

- `claude-tmux`: the time stamps of the transcript lines that the token scanner reads now. The send is the user or tool result line before an assistant message. The first output and the last output are the first and the last line of that message id. A probe must first prove what a transcript time stamp means (research section 13).
- `agy-tmux` and `agy-claude-tmux`: a time source in the agy conversation data, or `none` with its reason. Without a source, L0 stops at the try for these drivers.
- `codex-tmux`: a time source in the Codex session output, or `none` with its reason.
- The OpenTelemetry fields of the CLIs (P6.5) need an exporter and a collector. The design rejects a new service (plan D2), so S6 uses them only if a CLI writes them to a local file.

Until S6 is green for a driver, the L0 call span of that driver is the bridge try, and the report names its scope `bridge_dispatch`.

Each L0 call record keeps retries out of its TTFT window, as the Anthropic cookbook does (P6.4). A retry is a `wait` span of kind `retry`.

**The CUJ set.** M1 asks for each critical user journey at L4. A journey is in the set when it meets three conditions:

1. It starts at an event that the operator or a person makes, such as a filed item.
2. It ends at a result that the operator uses, such as a landing on the local main.
3. Two recorded events mark its start and its end, so a marker contract can test it (T2).

The set is data: the key `journeys` of the proposed file `go/.latency-layers.json` (S7). A new journey enters in the order of its impact, with an operator target (P10.4, plan Q2). On 2026-12-02 the set has one journey, J1: "an inbox item is filed, and it lands on the local main". The wave is the other unit of L4, and M1 names it apart from the journeys.

The journey registry `go/test/journeys/journeys.json` has 5 rows. Each row names one protected functional test of one regression issue, for example `cloud-launch-reaches-the-cli`. These rows are correctness journeys, not CUJs of this set: no row has a start event and an end event that a lane records. They get no journey latency test from this spec. M3 covers the exported APIs that their tests run (section 7).

**Clocks.** All units run on one host. An interval inside one process uses the monotonic reading of Go `time.Time`. A wall time stamp orders units across processes. Each record names its clock: `mono`, `wall` or `virtual`. Two processes can stamp two serial siblings with a small overlap, so the walk of section 5 has an overlap allowance.

**The two phase durations.** The report uses the lanetime span as the time of a phase. It names the `duration_ms` of `phase-timing.json` "dispatch scope" and never adds it to a lane total (F2.7).

## 4. The span model

### Issue

The units of a cycle exist as signals, rows and files with different fields. A reader can not tell which unit holds which, or which units run in parallel.

### Gap

`signalcenter.Event` has `Fields map[string]string` and no span identity (`go/internal/signalcenter/event.go:247-263`). An OpenTelemetry SDK adds a dependency and a collector, and agy has no exporter (P6.5). So the span stays inside the signal stream that each reader already reads.

### Solution

Each timed unit closes with one signal of the proposed code `LATENCY_SPAN` (slice S1). Its fields are these:

| Field | Meaning | Example |
|---|---|---|
| `span` | the id of the span, unique in its trace | `c2710.build.4.floor.lock.2` |
| `parent` | the id of the parent span | `c2710.build.4` |
| `trace` | the wave run id, so that one trace holds one wave | `wave-194` |
| `layer` | `L0` to `L4` | `L0` |
| `name` | the unit name | `verify-lock` |
| `api` | the exported API that runs the unit | `verifylock.Acquire` |
| `class` | `work` or `wait` | `wait` |
| `wait` | the kind of a wait | `lock` |
| `mode` | `sync` or `async` | `sync` |
| `start`, `end` | RFC 3339 time stamps with nanoseconds | `2026-12-01T06:41:03Z` |
| `ms` | the duration on the named clock | `348000` |
| `clock` | `mono`, `wall` or `virtual` | `mono` |
| `source` | the emitter | `build-floor` |

An L0 call span also carries `ttft_ms`, `ttft_source`, `tokens_in`, `tokens_out` and `cache_read`.

**Rules of the model.**

1. A child lies inside its parent. The reader truncates an overflow, drops a span wholly outside, and counts both.
2. The union of the children plus the self time equals the wall time of the parent. Parallel children overlap, so their sum can be larger than the wall time. The report prints the self time as the residual.
3. At one level, `work` and `wait` do not overlap. A nested class, such as a lock wait inside host time, carries its parent.
4. An `async` span stays in the report and leaves the critical path.
5. Each span names its clock and its source. A value without a source is not a measurement (M2).
6. Until an emitter writes spans, the S2 adapter maps its records to spans (section 11).
7. A failed span write never fails its unit. The emitter signals the failure, and the report counts the time as residual.
8. A span that only fills the residual of its parent is not a named unit for goal G1.

**Layers in the tree.** The tree nests the spans in the order of the calls at run time. So the children of a span can be at any lower layer, not only at the next layer. For example, a build phase (L2) holds a lock wait (L0) directly, as the example below shows.

L1 is not a level of the tree at run time. It is a view: the L0 spans of a path, grouped by their `api` field. In a test, an L1 span is one measured call of the API (section 7). Section 5 shows how each layer gets its path from this tree.

**Worked example: cycle 2710 of wave 194.** `evolve wave latency --cycles 2710-2710` printed a lane time of 6h12m10s. The phase spans of `runs/cycle-2710/signals.ndjson` give this tree:

```text
L3 cycle-2710                      6h12m10s
├── L2 scout, triage, tdd ×3        13m46s
├── L2 build ×4                   1h4m5s   (model 40m59s, host 23m7s, lock wait 13m22s)
│   └── build #4                     20.6 min
│       ├── L0 build call             4.8 min  (work, model)
│       ├── L0 lock wait              5.8 min  (wait, lock, build-floor)
│       ├── L0 lock wait              7.5 min  (wait, lock, build-floor)
│       └── self time                 2.5 min  (host, no named unit)
├── L2 audit ×5                     41m27s
├── L2 ship ×3                    4h8m2s   (199.5 + 22.6 + 26.0 min, all FAIL, no named unit)
└── self time (gap)                  4m50s   (router calls, no phase span)
```

The phases of a lane run in series, so each phase is on the critical path of the cycle. Ship holds 66.6% of the path, and no span names any part of it. In build #4, the two lock waits are 64.6% of the phase span. The call and the two waits sum to 18.1 min, under the 20.6 min of the span.

That sum fits a serial order. But no record of today proves the order, because the records have no span id and no parent.

## 5. The critical path

### Issue

The only code that calculates a critical path is the CI telemetry (`go/internal/citelemetry/citelemetry.go:105-115`). It takes the longest unit at each level. That rule is right for a parallel fan-out and wrong for units in series. The loop has no critical path at L0 to L4 (F2.13).

### Gap

A share of lane time is not a critical path. A phase can hold much time and give no gain, if it is off the path (P4.1). Total lock wait is not the lock wait on the path (P4.10).

### Solution

The package of slice S1 calculates the path of one span tree in six steps. It is a pure function with no clock.

```text
criticalPath(root):
  1. sanitize:  truncate each child to its parent; drop a child outside it; count both
  2. prune:     drop each async child from the walk (it stays in the report)
  3. walk:      path = [root]
                children = sync children of root, sorted by end, latest first
                if none: return path
                lfc = children[0]; path += criticalPath(lfc)
                for c in children[1:]:
                    if c.end <= lfc.start + allowance:
                        c.end = min(c.end, lfc.start)      (trim a stamp overlap; count it)
                        path += criticalPath(c); lfc = c
                    else:
                        skippedBy[c] = lfc                 (c is off the path)
  4. exclusive: for each span on the path, its time minus the union of its children on the path
  5. slack:     for each child c off the path, with s = skippedBy[c] (s.end after its trim):
                    slack(c) = max(0, s.end - c.end)
  6. potential: for each child s on the path, with C = the children that s skipped:
                    improvement(s) = max(0, s.end - max(c.end for c in C)), or s.end - s.start if C is empty
```

The walk is the last-finishing-child walk of CRISP and Jaeger (P4.2). It is correct only for `sync` children (P4.4), so step 2 comes first. A tie in `end` sorts by `span` id, so the result is deterministic.

**Choices where the steps are silent.** S1 fixes these choices, and a test pins each one:

- Step 1 cuts a child to the bounds of its parent after the trim of step 3 for that parent. A grandchild is cut to the trimmed end of its parent.
- A child is wholly outside its parent when it ends before the parent starts or starts after the parent ends. A child that only touches a bound is cut to a span of zero length. It is not dropped.
- A span counts once in the truncation count, also when the cut moves both of its ends.
- Step 1 comes before step 2. An async child that is wholly outside its parent is dropped, and it is not in the async list. An async child that overflows is cut, counted, and then listed as async.
- The root is never the child of a span. A root with a parent id in its own tree reads as a root. A span that the root does not reach is ignored, also when its parent chain loops.
- The potential improvement of the root is 0.

**The overlap allowance.** Different processes stamp serial siblings with the wall clock (section 3), so a sibling can end a little after the next one starts. CRISP saw such overlaps with a P50 of 204 µs and a maximum of 1696 µs, and it allows 1 ms (P4.5). The allowance is a configured value with a start of 1 ms, under the proposed key `walk.overlap_allowance_ms` of `go/.latency-layers.json`. S1 measures the overlaps of the reference records and sets the value. A T3 fixture proves that a serial sibling with a stamp overlap stays on the path.

**Why step 5 gives a conservative bound.** Step 3 takes each child with `c.end <= lfc.start + allowance` onto the path. A child c that the walk skips comes after s = `skippedBy[c]` in the sort, and it fails that test against s. So c ends inside s: `s.start + allowance < c.end <= s.end`, with the end of s before its trim. Two cases follow:

- While c grows by no more than `s.end - c.end`, c still ends inside s. s started more than the allowance before c ended, so the walk takes it that s did not wait for the end of c. The path already waits for s until `s.end`, so no unit on the path waits longer for c.
- Past `s.end`, c ends after s. The next unit on the path starts at `s.end`, up to the allowance. That unit is the next on-path sibling, or self time of the parent. The records do not say if that unit waits for c. If it waits, the end of the root moves. If it does not wait, nothing moves.

The walk cannot tell the two parts of the second case apart. So it takes the value that holds if the unit waits: `slack(c) = s.end - c.end`. This is the slack that the records can prove. The slack of the research (P4.7) is the growth before the end-to-end time grows. That value needs the dependencies between siblings, and no record of today gives them.

**Why steps 5 and 6 clamp at 0.** A trim in step 3 can move `s.end` back by up to the allowance. A child that s skipped ends no later than the end of s before the trim. So it can end up to the allowance after the trimmed `s.end`, and then `s.end - c.end` is negative. Steps 5 and 6 give 0 in that case.

**From layer to layer.** The tree nests spans by calls, so the children on a path can be at any lower layer (section 4). The path of each layer comes from the paths below it (M4) in this way:

| Layer | What the walk finds | How it comes from the layer below |
|---|---|---|
| L4 wave | the lane that ends last, the lane whose slot it took, and so on back to the wave start, plus the integration batch | the L3 paths of these lanes |
| L4 journey J1 | the queue wait before the claim, the lane, the wait for the batch and the local floor of the batch | the L3 path of the lane and the L0 units of the batch |
| L3 cycle | each phase, because the phases of a lane run in series | the L2 path of each phase |
| L2 phase | the calls, gates and waits of the phase that set its end | the chain of its on-path L0 spans |
| L1 API | the L0 spans on the path, grouped by their `api` field: exclusive time for each API | a view of the same L0 chain, not a level of the tree |
| L0 | the leaf units | none |

So the L2 path is a chain of L0 spans. The L1 view of that chain gives the exclusive time of each API on it.

**What the report gives for each node on the path.** Each value comes from the steps above:

- the exclusive time, and the inclusive (wall) time;
- the class and the kind of wait;
- the potential improvement: how much the node can shrink before an off-path sibling ends later than it (Buck2, P4.8);
- over n runs: the rate on the path, which is the share of runs with the node on the path (Datadog, P4.9);
- over n runs: the P50 and the P90 of its exclusive time, with n (CRISP, P4.6).

The report ranks the nodes by exclusive time multiplied by the rate on the path. It never ranks them by a raw share of lane time.

**Lock wait.** The report gives two numbers for each lock: the total wait, and the wait on the critical path. Only the second counts toward a regression of a layer (P4.10). A lock wait on the path names the holder from `HOST_VERIFY_LOCK_LONG_WAIT`.

**Parallelism.** The report prints two ratios for each wave. The parallelism is the lane time divided by the wave window. The path ratio is the length of the critical path divided by the wave window, as Soong does (P4.8). Wave 194 had a parallelism of 3.45 of 5 (research F1.8).

**Worked example 1: a fan-out.** This fixture is the first diff test of slice S1. The times are in seconds, and the allowance is 1 ms (0.001 s). A phase P runs from 0 to 100. It has five children:

| Child | Start | End | Mode |
|---|---|---|---|
| A | 0 | 30 | sync |
| B | 30 | 90 | sync |
| C | 30 | 60 | sync |
| D | 35 | 100 | async |
| E | 5 | 20 | sync |

The six steps give these values:

1. Sanitize: each child lies inside P (0 to 100). Nothing is truncated or dropped.
2. Prune: D is async, so the walk drops it.
3. Walk: the sort by end gives B (90), C (60), A (30), E (20). The LFC is B (start 30), so B is on the path.
   - C: is 60 ≤ 30 + 0.001? No. The walk skips C, with `skippedBy[C] = B`.
   - A: is 30 ≤ 30 + 0.001? Yes. A is on the path. The trim gives A.end = min(30, 30) = 30, so nothing changes. A is the new LFC (start 0).
   - E: is 20 ≤ 0 + 0.001? No. The walk skips E, with `skippedBy[E] = A`.
4. Exclusive: in time order, the path is P, A, B. A has no children, so A = 30 − 0 = 30. B = 90 − 30 = 60. A and B cover 0 to 90, so P = 100 − 90 = 10, the time from 90 to 100.
5. Slack: C = max(0, B.end − C.end) = max(0, 90 − 60) = 30. E = max(0, A.end − E.end) = max(0, 30 − 20) = 10.
6. Potential improvement: B skipped C, so B = max(0, 90 − 60) = 30. A skipped E, so A = max(0, 30 − 20) = 10.

The sum of the exclusive times is 30 + 60 + 10 = 100, the wall time of P. A test asserts this identity on each fixture.

**Check of step 5 on this fixture.** A rerun of the walk with a longer C or E gives these results:

- C grows by 30 or less. C ends at 90 or earlier, inside B, so no unit on the path waits longer.
- C grows by 31, so C runs from 30 to 91:
  - The sort gives C (91), B (90), A (30), E (20). C is the LFC (start 30).
  - B: is 90 ≤ 30 + 0.001? No, so the walk skips B.
  - A: is 30 ≤ 30 + 0.001? Yes, so A stays on the path.
  - After 90, the next unit on the path is the self time of P from 90 to 100. If it waits for C, P ends at 101. If not, P still ends at 100.
- E grows by 10 or less. E ends at 30 or earlier, inside A, so no unit on the path waits longer.
- E grows by 11, so E runs from 5 to 31:
  - The sort gives B (90), C (60), E (31), A (30). B is the LFC (start 30).
  - C: is 60 ≤ 30 + 0.001? No, so B skips C.
  - E: is 31 ≤ 30 + 0.001? No, so B skips E.
  - A: is 30 ≤ 30 + 0.001? Yes, so A stays on the path.
  - So the path does not change, and E does not take the place of A. E now ends 1 s after B starts. If B waits for E, B and each unit after it start 1 s later, and P ends at 101. If not, nothing moves.

In both cases, the walk cannot tell if the next unit waits. So the slack values 30 and 10 are the conservative values of step 5.

**Worked example 2: a stamp overlap.** A phase P runs from 0 to 100 s. A (sync) runs from 0 to 40.0005 s, and B (sync) runs from 40 to 100 s. Two processes stamped them, so A ends 0.5 ms after B starts.

1. Sanitize: A and B lie inside P. Nothing is truncated or dropped.
2. Prune: A and B are sync. Nothing is dropped.
3. Walk: the sort gives B (100), A (40.0005). The LFC is B (start 40). A: is 40.0005 ≤ 40 + 0.001? Yes. A is on the path. The trim gives A.end = min(40.0005, 40) = 40, and the walk counts one trim.
4. Exclusive: A = 40 − 0 = 40. B = 100 − 40 = 60. A and B cover 0 to 100, so P = 100 − 100 = 0.
5. Slack: no child is off the path.
6. Potential improvement: A and B skipped no child. So A = 40 − 0 = 40, and B = 100 − 40 = 60.

The sum is 40 + 60 + 0 = 100.

With no allowance, the test is 40.0005 ≤ 40, which is false. The walk then skips A, with `skippedBy[A] = B`, and the path is P, B. The exclusive time of P becomes 100 − 60 = 40, so the 40 s of A count as time of P. A also gets a slack of 100 − 40.0005 = 59.9995 s that it does not have.

## 6. Budgets and ratchets

### Issue

Two latency limits exist, and neither is a budget with a ratchet for a layer:

- Package test time: `go/.test-latency.json` holds 352 test packages, and its tool only lowers a value (F3.7). It measures test packages, not APIs.
- The phase-latency ceiling: the policy key `retry.phase_latency_ceiling_s`, default 900 s (`go/internal/policy/fleet.go:13`, `:51`). `checkPhaseLatency` of cycle health compares it with each `duration_ms` of `phase-timing.json` and reports a WARN anomaly (`go/internal/cyclehealth/cyclehealth.go:435-467`). That value has the dispatch scope, not the lanetime span (F2.7), and one fixed value is not a ratchet (F2.16).

The lane deadline is a moving p95 (F2.9), and the wave check is advisory (F2.12). Nothing stops a slow change.

**What the design does with the ceiling.** The ceiling stays a cycle-health warning, as a fail-safe for one long phase. It is not a budget of this spec. Slice S9 moves `checkPhaseLatency` onto the lanetime span of the phase, so that the two phase durations do not mix. The policy key stays.

### Gap

A wall-time threshold on one run gives false reds on this host: wall time spread 1.7 to 2.1 times at one load (F3.6). With 4,777 per-API gates (F3.1), even a false-red rate of 0.01% for each gate gives at least one red on 38% of runs (P8.6). So a hard gate needs exact values, and wall time needs statistics.

### Solution: two tracks

| Track | Values | Where it runs | Verdict | Blocks a merge |
|---|---|---|---|---|
| S (static) | allocations, operation counts, virtual time, recorded spans | the normal test flow and each gate tier | exact: over budget or over ratchet is red | yes |
| M (measured) | wall time of real waves, with n and percentiles | the boundary, through `evolve wave latency` | SAME, DIFFERENT or UNKNOWN | no. A DIFFERENT regression is red at the boundary and holds feature work ([the regression rule](#the-regression-rule)) |

This split follows ADR-0144 decision 1: "A hard gate never reads the wall clock."

**Track S budgets.**

| Layer | Budget values | File (proposed) |
|---|---|---|
| L0 unit, L1 API | `allocs`, `exec` (subprocess runs), `git`, `fs`, `lock`, `llm` (calls), `wait_ms` on an injected clock | `go/.latency-budgets.json` |
| L2 to L4 | the virtual makespan and the critical path of the recorded replay (T5) | `go/.latency-replay.json` |
| L2 phase | the LLM calls and the output tokens of each phase on a recorded run (P6.3) | `go/.latency-replay.json` |

A Track S value over its budget is red. A value under its budget lowers the budget only through a tighten verb, and a raise needs an operator change of its own (F3.5).

**Budget arithmetic.** A static test checks each parent budget against its children. For children in series, the budget at percentile x_e is valid if Σ(100 − x_i) ≤ 100 − x_e (Ursa, P5.2). For children in parallel, the budget applies to the LFC child, and the others need only their slack. A plain sum of child P99 values is not a valid P99 of the parent.

**Track M budgets.** Each layer has a stacked target "p50 ≤ A and p90 ≤ B" for each segment on the path, as the SRE book writes targets (P5.1). The operator owns each target. It lives in `.evolve/policy.json` under the proposed key `latency.budgets`, with a compiled default in `internal/policy`.

**The sample count.** A percentile is printed only with its n and its 95% interval. These minimums come from the exact binomial (research P5.8):

| Percentile | Minimum n for a narrowest 95% interval with an upper bound below the maximum (research P5.8 gives the rule) | What it means here |
|---|---|---|
| p50 | 8 | one wave of 34 cycles is enough |
| p90 | 48 | a cycle p90 needs two waves or more |
| p95 | 99 | a cycle p95 needs about three waves |
| p99 | 535 | only L0 calls and L0 units reach it in one wave |

Below the minimum, the report prints the percentile as "n too small" and gives no verdict.

**The verdict.** For a segment, the report compares the waves after a change with the reference (section 2) and with the last three measured waves. Its verdict is one of three (P5.10):

1. DIFFERENT: min(p of Mann-Whitney U, p of Kolmogorov-Smirnov) ≤ 0.01, and the delta of the median is above the noise floor.
2. UNKNOWN: a p between 0.01 and 0.05, or an n below the minimum. The next wave adds samples.
3. SAME: all other cases.

The noise floor is the 95th percentile of the absolute delta between A/A pairs of waves (P9.2). Until two A/A pairs exist, the floor has a proposed start value of 10%. That is the size of slowdown that same-host tests in a random order detected (P9.1). Plan decision D12 gives the condition that changes it. What a DIFFERENT regression does is in [the regression rule](#the-regression-rule).

**Refined by the loop eval.** This verdict compares waves that are not randomized. The concurrent A/A of [loop-eval section 6](loop-eval.md#6-aa-calibration-first) gives the A/A pairs of the noise floor. The arms of an experiment get the four verdicts of [loop-eval section 7](loop-eval.md#7-the-statistics-and-the-four-verdicts) instead. [Its section 7.5](loop-eval.md#75-how-the-four-verdicts-refine-the-track-m-verdict) gives the rules that join the two verdicts.

**The owner of the verdict code.** Slice S2 builds the verdict: the two tests, the noise floor and the minimum n of the table above. Its first readers are in S2 too: the report of `--layers` and the ledger. S9 reads the verdict of S2 for the exit code of `--check`, and builds no verdict of its own. Until S2 lands, no code prints a p value, a noise floor or a sample of a segment. So each Track M result is UNKNOWN, and each change is "not measured" (M2).

**Choices where the verdict is silent.** S2 fixes these choices, and a test pins each one ([internal-latverdict](packages/internal-latverdict.md)):

- The minimum n of a verdict is 8 on each side, the p50 row of the table above. The verdict compares medians.
- A sample below the minimum gives the value `n too small`. The report prints these words. The ledger stores `UNKNOWN`, as the verdict list above says.
- The two p values use the normal approximation of Mann-Whitney with the tie correction and the continuity correction, and the asymptotic distribution of Kolmogorov-Smirnov. A test checks each against a published value.
- A reference median of 0 or less gives a delta of 0.

**Track M ratchet.** The proposed file `go/.latency-layers.json` holds, for each segment on the path, the confirmed p50 and p90 with their n and their waves. Only a DIFFERENT gain lowers a value. The new value keeps a margin: the upper bound of its 95% interval. A raise needs an operator change with a written reason (P5.13). A second comparison with the fixed reference catches a slow drift of small regressions (P5.12).

### The regression rule

This is the one home of the rule for a latency regression. The other sections and documents link here.

1. **Track S, each layer, at the merge.** A value over its budget or its ratchet is a red gate in the normal flow. L0 and L1 go red through `latencycover` (section 7). L2 to L4 go red through the replay budgets of `go/.latency-replay.json` (test T5, section 8). The red gives the API or the segment, the value, the budget and the delta, and it blocks the merge.
2. **Track M, L2 to L4, at the boundary.** One DIFFERENT regression of a segment on the path is red. The boundary step `evolve wave latency --layers --check` exits with a non-zero code (proposed, S9). It gives the layer, the segment, n, the percentiles, the interval and the ledger rows. The red does three things:
   - It files one inbox item for the segment. The item closes when the segment recovers, as ADR-0144 decision 5 says.
   - It holds feature work (M8) until a fix, a revert, or a justification that the operator accepts closes the item.
   - It does not stop the next wave, because the fix, the revert or more samples need a wave.
3. **One verdict, not two breaches in a row.** ADR-0144 decision 3 asks for two breaches in a row, because a soft gate reads one value of one run. A DIFFERENT verdict already pools at least one wave of samples. It also needs p ≤ 0.01 and a delta above the A/A noise floor. So one verdict is enough, and M5 makes a regression red at once.
   - This change applies only to Track M verdicts.
   - The soft gates of ADR-0144 keep decision 3: CI times, package wall times and the advisory wave check (F2.12).
4. **UNKNOWN is not red.** It asks for the next wave. It is never a gain and never a regression.
5. **Who enforces.**
   - Until S2, the console runs `evolve wave latency --wave N` at each boundary and writes the totals that it printed in the wave note. That verb prints totals only (its flags are `--json`, `--check`, `--project-root`, `--wave` and `--cycles`, `go/cmd/evolve/cmd_wave_latency.go:100`). So the console makes no verdict by hand: each Track M result is UNKNOWN, and each change is "not measured" (M2).
   - From S2 to S9, the console reads the verdict that `evolve wave latency --layers` prints and applies this rule to it.
   - After S9, the console reads the exit code of the boundary step before feature work.
6. **A gain gets the same record as a regression** (P5.11).

**How this rule meets M5.** M5 asks for a budget and a ratchet at each layer, and a red gate with its reason for each regression. Track S gives each layer, L0 to L4, a budget, a ratchet and a red merge gate on exact values. Track M gives L2 to L4 a wall-time ratchet and a red boundary step with its reason.

The Track M red does not block a merge. Its data comes from the waves after the merge, and a hard gate never reads the wall clock (ADR-0144 decision 1). It blocks feature work instead (M8).

## 7. Latency coverage of each exported API

### Issue

The tree has 4,777 exported functions and methods (F3.1). About 10 have a benchmark, no gate runs a benchmark, and none has a budget (F3.2).

### Gap

`apicover` proves that a test executes each API (F3.4). It says nothing about the cost of a call. A wall-time benchmark for each API is too slow and too noisy (P8.4, P8.6).

### Solution

Slice S10 builds three parts. They follow the two-signal shape of `apicover`.

**The helper.** A non-test package, `internal/latencytest`, gives tests one call: `latencytest.Measure(t, api, run, budget)`.

- The key is the exact name of the function value, from `runtime.FuncForPC`. It is not a loose name match.
- The gated values are exact: allocations from `testing.AllocsPerRun`, operation counts through the existing seams (`sysexec.RunFunc`, `gitexec.Git`), and the wait on an injected clock (F3.10).
- The wall time of the call is recorded as an advisory value and is never gated.
- The helper writes one record line through `t.Logf`: the fixed prefix `latencytest:` and one JSON object.
- Under `-race`, the helper skips with a reason, because the race detector changes the allocations (F3.6).
- A latency test does not call `t.Parallel`, because `AllocsPerRun` panics in a parallel test (F3.9).

**The latency pass, and how a record reaches its store.** Go prints the `t.Log` text of a passing test only when `-test.v` is set (`$GOROOT/src/testing/testing.go:1327-1331`, go1.27.2). `go test -json` sets `-test.v=test2json` (`$GOROOT/src/cmd/go/internal/test/testflag.go:349-354`), so the text of a passing test is in its JSON stream. The non-race pass of `make apicover-enforce` runs `go test -count=1 -tags integration -coverprofile=…` with no `-v` and no `-json` (`go/Makefile:314`). In that pass, the record of each passing test is lost. So the latency pass is a pass of its own:

1. `latencycover` finds the claiming tests with the AST: each test function whose body calls `latencytest.Measure`.
2. It runs `go test -json -count=1 -tags integration -run '<the claiming tests>'` on the packages of `go/.latency-cover`, with no `-race` and no `-cover`.
3. It reads the `output` events of the test2json stream with `encoding/json`, and keeps each `latencytest:` line in `go/coverage.latency.txt`. The ignore pattern `coverage.*.txt` (`.gitignore:214`) keeps this build output out of git.
4. It classifies each API from that file (the table below). A claiming test that passes and prints no record is FALSE-GREEN.

Other mechanisms do not fit today. `b.ReportMetric` needs a benchmark run. A file under `t.TempDir` is removed when the test ends. `T.Attr` came in go1.25 and `T.ArtifactDir` in go1.26 (`$GOROOT/api/go1.25.txt`, `go1.26.txt`), so both are newer than the `go 1.23` directive of the module (F3.8). S10 has a red test that proves that the record of a passing test reaches `go/coverage.latency.txt`.

**The tool.** `internal/latencycover`, with `cmd/latencycover` and `evolve latencycover`, classifies each exported function and method:

| Class | Meaning | Exit |
|---|---|---|
| COVERED | a test claims the API, a record exists, a budget exists, and the value is within it | 0 |
| UNCOVERED | no test claims the API | 1 |
| FALSE-GREEN | a test claims the API, and no record exists (skipped, tagged out or failed) | 1 |
| UNBUDGETED | a record exists, and `go/.latency-budgets.json` has no entry | 1 |
| OVER-BUDGET | a value is above its budget | 1 |

The lister is `apicover.Enumerate`, with functions and methods only. A directive `//latencycover:ignore reason=…` exempts an API that no test can call, and each report lists it. The diff scope `ChangedFilesByDir` of `apicover` gives the rule for new code and the split of debt that exists.

**Coverage and its ratchet.** Latency coverage of a package is COVERED ÷ (functions + methods − ignored). The floors file `go/.latency-cover` uses the grammar of `.cover-strict`. A floor only goes up. New and changed code has 100% coverage. A new package enters at 100.

Today `floorListRegressions` does not guard this file. It reads only two files by name, `.apicover-enforce` and `.cover-strict` (`go/internal/core/floor_lists_regression.go:26-33`). So S10 extends it to `go/.latency-cover`, with a red test first. In that test, a lowered floor and a dropped package of `go/.latency-cover` each give a finding (plan section 6).

**Leaf APIs.** 782 exports are leaf bodies (F3.1). M3 has no exemption for them. One table test can measure many leaves, and each row is one measurement with its own budget. The Go test TestCountMallocs of `strconv` uses this shape (P8.1).

**Tiers.** The tool runs where `apicover` runs: the build floor, the composed gates, the audit gate, `evolve floor run` and the release CI. It also runs at the commit gate and in the local batch. A stage key moves it from `shadow` to `enforce` after a green shadow (ADR-0167).

**Proof that the gate detects.** For each enrolled package, a mutation adds one allocation or one subprocess run to an API, and the gate must turn red. This is the API benchmarking score of Laaber and Leitner (P8.2).

## 8. Static journey tests

### Issue

The lane and wave layers have deterministic tests (`internal/lanetime` fixtures, `TestWaveSimulation`). No test asserts the time of a journey, and no test proves that a layer writes its spans (F2.14).

### Gap

A test that reads the wall clock is slow or flaky (P7.1). A test that stubs each boundary detects nothing (P7.6). The tests must replay recorded time and run the real code.

### Solution

Six kinds of test run in the normal test flow. They read no wall clock. They start at the journey and go down.

| Test | Layer | What it proves | How |
|---|---|---|---|
| T1 journey replay | L4 | J1 and one cycle of wave 194 give the expected critical path, and an injected hour turns the budget check red | recorded and redacted spans, the real analyzer, a golden file |
| T2 marker contract | L0 to L4 | each start has an end or an abort with a reason | the expected-signal pairs of `internal/signalcenter/expected.go`, with new pairs for call, gate, lane, cycle and journey |
| T3 algorithm diff | all | the walk, the exclusive time, the slack, the potential improvement and the sum identity | synthetic span trees: serial, fan-out, async, overflow, outside, stamp overlap, tie, empty; the two worked examples of section 5 |
| T4 emission | each emitter | each emitter writes a span with exact milliseconds | an injected clock; no `time.Now` in an emitter |
| T5 orchestration replay | L3, L4 | the virtual makespan and the critical path of a wave | the real pool, as in `TestWaveSimulation`, with fakes that wait recorded times on an injected clock |
| T6 mutation proof | all | the tests detect a latency fault | add a delay or drop a span in a fixture; a test must fail |

**Recorded fixtures.** T1 and T5 read fixtures that slice S8 cuts from the runtime hub. The cut removes secrets and normalizes ids and absolute time stamps, as cagent does (P7.6). A fixture records the CLI version that made it.

**Virtual time.** T5 uses the injected clocks of F3.10 now. The module targets `go 1.23`, so `testing/synctest` needs a change of the `go` directive (F3.8, plan Q1).

**The separation.** Track S tests prove the instrument and its arithmetic. Track M gives the numbers of real waves. No Track S test asserts a wall time, and no Track M number decides a Track S verdict (P7.2).

## 9. The ledger of changes

**Status:** proposed. Slice S2 builds the ledger and the verdict. Slice S13 builds the timed-path list and a hold from one wave to the next, which no code has today (below). Until S13, the console keeps one timed-path change in each measured wave by hand (below). Until S2, the console writes in the wave note of each measured wave only the values that `evolve wave latency` printed, and each row is "not measured".

### Issue

19 branches landed on the local main on 2026-12-01, and no wave started after them (research F2.15). Seven of them are slices of the 10x throughput plan. No record says which change moved which segment, by how much, or with what n.

### Gap

`evolve wave latency` measures a wave, not a change. A wave holds many changes and other noise, such as the task mix, the host load and the speed of the providers (P6.4). The integration batch lands many cycles in one wave: the wave record of pool 2722 lists 13 landed cycles in 11 batches. So "one change for each measured wave" needs a rule that code can check.

### Solution

**Timed path.** M7 applies to each change that touches a timed path. A timed path is a Go package or a configuration key whose code runs inside a span of L0 to L4 at run time. The list is data, not judgment:

- It lives under the key `timed_paths` of the proposed file `go/.latency-layers.json`, as package patterns and policy keys.
- S13 fills it from the `source` and `api` fields of the spans on the L2 paths of the reference waves. It takes each package with 1% or more of the exclusive time on these paths, and each policy key that such a package reads.
- Until S2 can calculate the paths, the list holds the packages that write the records of section 11. It also holds the policy keys of the fleet width, the retries and each stage of the 10x plan.
- A change is on a timed path when its diff changes a non-test file of a listed package, or a listed key. A test-only or docs-only change is not.
- The check reads the list of the base, not the list in the tree of the change. So a diff that removes its own package from the list is still on a timed path. S13 also registers `go/.latency-layers.json` as a ratchet file in the anti-gaming lists of [plan section 6](../plans/layered-latency-2026-12.md#6-components). Then an edit of the list cannot pass as a scope change.
- A change that claims a latency effect is on a timed path, whatever its diff.

**One timed-path change for each measured wave.** A measured wave isolates one timed-path change in one of three ways. The row names the way in its `method` field:

1. **A flip by configuration data** (`wave`).
   - The change lands with its new behavior behind a stage key at `off`. At `off`, the new code does not run. So the landing needs no isolation, and many such landings can share one batch.
   - The deliverable declares the key and its value in a new field, `latency_key`, of its record (`DeliverableRecord`, `go/internal/integration/deliverable.go:33`). S13 adds a batch check of this field. The key must be a registered stage key (`policy.StageKeys`, `go/internal/policy/stage_keys.go:53`). The base must hold the declared value, the value must be `off`, and the diff must not change it. A landing that fails the check takes way 3.
   - A stage at `shadow` runs the new decision code and records its decision, and the old behavior stays (ADR-0167). So a landing at `shadow` is a timed-path landing, and it takes way 3.
   - Limit: the batch check proves the state of the key. It does not prove that the changed code runs only when the key is on. So a keyed landing whose changed code also runs at `off` is not caught, and the row of its wave is confounded. F2.15 of the research gives a real case. A flip of `cover_changed.single_run` measures only the single-run part of `c341e4bffc`. Its step-timed writer needs a revert wave.
   - The flip of the key is the change. One flip happens in each measured wave.
2. **A/B over the same items** (`ab`). The wave runs the same items with the key on and off, in a random order (P9.1). Both arms run in one wave, so this method needs no wave of its own. *Refined by the loop eval:* an `experiments` row assigns the arm of each unit ([loop-eval section 4](loop-eval.md#4-the-experiments-table)). A change of a shared resource takes the method `switchback` of [loop-eval section 5.3](loop-eval.md#53-switchback-class-b).
3. **One landing in each measured wave** (`wave`). A change that no configuration key selects lands alone among the timed-path changes of its wave. Landings that are not on a timed path still land. The hold that this needs is new code of S13. No code today holds a deliverable from one wave to the next:
   - `DecideFlush` holds deliverables only inside the wave of one pool. A risky deliverable flushes alone while the others wait for the next pass (`TriggerRiskyAlone`, `go/internal/integration/flush.go:53-69`). With no trigger, the batch waits (`:91-95`). At wave end, with no risky deliverable, it flushes the whole batch (`:71-75`).
   - `Driver.drain` loops until the hold is empty. Otherwise it fails with "the wave end flush did not empty the hold in %d passes" (`go/internal/integration/driver.go:430-444`, with `maxFlushPass` 1024 at `:38`).
   - `FlushRecord` records the trigger, the flush and the hold of each decision (`go/internal/integration/waverecord.go:51-56`). It has no reason field. Its trigger must be one of six registered values (`:192-194`). `validateRefs` refuses a hold entry that is not a member of the same pool (`:175-190`).

**The hold of S13.** S13 builds five new parts. Each part has a red test first, named here and in plan section 6:

1. A registered trigger, `timed_path_hold`, that gives the reason of the hold. It joins the list of `validTrigger`. Test: TestWaveRecord_TimedPathHoldIsARegisteredTrigger.
2. A wave-end exception in `drain`: a timed-path hold stays held, and the drain does not fail on it. Test: TestDrain_ATimedPathHoldDoesNotFailTheWaveEnd.
3. The carry: the held deliverable becomes a member of the record of the next pool, so `validateRefs` accepts it there. It flushes first in that pool. Test: TestDrain_ATimedPathHoldCarriesToTheNextPool.
4. The held queue, with an order, a limit and a rule for a stale branch (below). Tests: TestHeldQueue_TheOldestHoldLandsFirst, TestHeldQueue_AtTheLimitTheRowsAreNotMeasured and TestHeldQueue_AStaleBranchIsEjected.
5. A field of its own, `would_hold`, for the holds that the stage `shadow` of S13 only records. In shadow, the member lands as today. `Hold` keeps its meaning: a member that did not land in that pass. Test: TestFlushHold_ShadowRecordsWouldHoldAndLandsAsToday.

**The held queue.**

- **Order.** The oldest hold lands first. One held deliverable lands in each measured wave.
- **Limit.** The queue holds at most 2 deliverables, so that a landing waits for two measured waves at most. The limit is the proposed policy key `latency.hold_max`, an operator value (plan Q6). At the limit, the batch lands the next timed-path landing as today. Each timed-path row of that wave then names the others in `confounded_with`, with the verdict `not measured`.
- **Stale branch.** A held deliverable can fail to compose onto the base of the next pool. Then it takes the eject path of a member of today: `EnforceActor.ejectMember` writes its ejection brief (`go/internal/integration/enforce_actor.go:190-204`). It then leaves the queue.

**Until S13: the rule by hand.** Before S13, no code holds a timed-path landing to the next wave. So the console keeps the rule at the admission of each measured wave and in its own landings:

- It starts each measured wave with `evolve wave next --only IDS` or `--exclude IDS` (`go/cmd/evolve/cmd_wave.go:32`). The admitted items hold at most one item whose task names a package or a key of the first timed-path list.
- It lands at most one timed-path change of its own in each measured wave. It keeps its other timed-path branches in their worktrees until the next measured wave.
- If a wave still lands a second timed-path change, each timed-path row of that wave names the others in `confounded_with`, with the verdict `not measured`. The admission reads the task of an item, not its diff, so this can occur.
- It records each timed-path landing in the ledger after S2 builds it, and in the wave note before that.

If the operator overrides a hold, each row of that wave names the other change in `confounded_with`, and its verdict is `not measured`.

**Changes that landed before S13.** The branches of research F2.15 landed after wave 195 with no hold, and no wave measured them. The first measured wave W1 measures them together:

- The set gets one combined ledger row. Its `confounded_with` names each branch, and no branch of the set gets a delta of its own from W1.
- A delta for one branch of the set needs a measurement of its own. That is a flip of its key, an A/B of that key, or a revert wave that runs without the branch. F2.15 names the key of each branch where one exists.
- Until then, each branch of the set is "not measured".

**The wave of each row.** The batch records which cycles it landed: the wave record `waves/integration-<pool>.json` (`evolve.wave-record/1`) holds `batches[].members` and `members[n].landed` (`go/internal/integration/waverecord.go:35-49`, `:64-76`). The ledger verb joins each landed cycle with the wave record `waves/wave-<N>.json` of its wave, and writes that wave in the row field `wave`. For a console landing, the verb takes the wave whose window holds the commit time of the landing on the local main. The `after` waves of the row are the measured waves after that wave.

**Path.** `.evolve/latency/changes.ndjson` on the runtime hub, one JSON row for each change, append only. At each boundary, `evolve wave change list --json` writes a snapshot to `docs/research/pipeline-health-readings/<date>/latency-changes.json`, so the repository keeps the record.

**Verbs (proposed).** They follow the shape `evolve <noun> <sub-noun> <verb>` of the CLI convention:

- `evolve wave change add --id ID --layer L --segment S --method M --after WAVES` computes a row from the wave records and appends it.
- `evolve wave change list [--json]` prints the ledger.
- `evolve wave change show ID [--json]` prints one row with its samples.

**Owner.** The console owns the ledger. It adds a row for each landing and each enforce flip that touches a timed path. The verb computes each number from wave records (M2). Nobody edits a row by hand.

**Row schema.**

| Field | Meaning |
|---|---|
| `id`, `kind` | the change id (commit or item) and its kind: `landing`, `enforce-flip` or `config` |
| `wave` | the wave in which the change landed or flipped (above) |
| `confounded_with` | the other timed-path changes of that wave in three cases: an overridden hold, a full held queue, or a landing before S13. Else empty |
| `layer`, `segment` | the layer and the segment of the critical path that the change targets |
| `method` | `wave`, `ab`, `switchback` or `shadow` (below) |
| `baseline` | the waves, n, p50 and p90 with their intervals, and the rate on the path |
| `after` | the same fields for the waves after the change |
| `delta` | the change of p50 and p90, in time and in percent |
| `test` | the two p values and the noise floor |
| `verdict` | `DIFFERENT`, `SAME`, `UNKNOWN` or `not measured`. A row of an experiment takes `IMPROVED`, `NON_INFERIOR`, `INCONCLUSIVE` or `REGRESSED`, and it adds the fields of [loop-eval section 7.5](loop-eval.md#75-how-the-four-verdicts-refine-the-track-m-verdict) |
| `context` | host load, live lanes, family mix and cycle count of each side |
| `recorded_at`, `hub` | when and where the verb ran |

**Methods.** Each row names one of these:

1. `wave`: one change lands, or one stage flips, in each measured wave. The row compares the segment with the waves before it.
2. `ab`: the same items run with the change on and off, in a random order. An `experiments` row assigns it (P9.1, [loop-eval section 4](loop-eval.md#4-the-experiments-table)).
3. `switchback`: the whole system moves between the arms of an experiment in time blocks ([loop-eval section 5.3](loop-eval.md#53-switchback-class-b)).
4. `shadow`: a shadow record gives the time that the change saves, for example `recheck_ms` of `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW`. This value is a prediction. The row stays `UNKNOWN` until a `wave`, an `ab` or a `switchback` row confirms it. *Refined by the loop eval:* an experiment row confirms it with IMPROVED or REGRESSED, not DIFFERENT ([loop-eval section 7.4](loop-eval.md#74-the-verdict-rule)).

**Rules.**

- A change with no row is "not measured". A report never calls it a gain.
- Only a DIFFERENT verdict is a gain or a loss. *Refined by the loop eval:* for a row of an experiment, only IMPROVED is a gain and only REGRESSED is a loss. For one change, the row of an experiment comes before a `wave` row ([loop-eval section 7.5](loop-eval.md#75-how-the-four-verdicts-refine-the-track-m-verdict)).
- The row compares the segment that the change targets, not the whole lane. A segment has less noise than a lane.
- The method is chosen before the data is read, and the wave count is fixed before the first wave (P9.4).

**Choices where the ledger is silent.** S2 fixes these choices, and a test pins each one ([internal-latledger](packages/internal-latledger.md)):

- `evolve wave change add` takes `--after WAVES` and no landing wave. The landing wave is the recorded wave just before the first wave after. The baseline is up to three closed waves before the landing wave. The landing wave is in neither side.
- A row with no sample on a side has the verdict `not measured`. A row of the method `shadow` has the verdict `UNKNOWN`.
- A gain is a `DIFFERENT` verdict with a negative delta. A positive delta is a loss.
- The row keeps its samples and has no p90, no interval, no `context` and no `confounded_with`. The first measured wave can add them.
- The verb accepts the layers L0, L2 and L3. The segment of L3 is `lane`.

## 10. The report

`evolve wave latency` stays the one verb of the wave report. Slice S2 adds the flag `--layers`. For each layer, the report prints the critical path, then the totals:

```text
wave 196: layers (reference: waves 194, 195)                          [example output]
L4 wave   window 12h4m  parallelism 4.41/5  path 11h52m (98.3%)
L3 lane   n=31  p50 3h2m [2h41m..3h30m]  ref p50 3h10m  SAME
L2 path   segment             excl p50  rate  n    ref p50  verdict
          ship                1h31m     1.00  31   1h48m    DIFFERENT -15.7%
          build               58m       1.00  31   1h2m     SAME
          audit               21m       1.00  31   24m      UNKNOWN (p=0.03)
L0 path   ship.lock wait      19m       0.84  26   n/a      new segment
          build.floor.lock    9m        0.61  19   11m      n too small for p90
residual  ship 3.1%  build 2.2%  audit 4.0%
ledger    2 rows this wave: t2a DIFFERENT -15.7% ship; t4d landed at shadow, not measured until its flip
```

The values in this block are an example of the format, not data. `--json` prints the same fields. The report prints wall and self time, work and wait, and serial and parallel parts for each node, as M4 asks.

**Choices where the report is silent.** S2 fixes these choices, and a test pins each one ([internal-layerreport](packages/internal-layerreport.md)):

- The flag `--layers` takes `--wave`, `--cycles`, `--json` and `--ref WAVES`. Without `--ref`, the reference is up to three closed waves before the wave of the report. A report of a cycle range has no reference unless `--ref` names one.
- The report prints the layers L4 (the slot use), L3, L2 and L0. The wave critical path of L4 is slice S7.
- The report prints the p50 and no p90. A p50 needs 8 samples. Below that the report prints "n too small" for the p50 and for the verdict.
- A cycle that the critical path refuses is skipped, and the report names it in a warning.
- The S2 adapter maps the calls of `llm-calls.ndjson` and `HOST_VERIFY_LOCK_WAIT`. It maps no other row of the table in section 11. The time of the other rows stays in the L2 residual.
- One rule places a call or a lock wait in a phase: `lanetime.Span` holds it. The samples view and the layered report both use it. A lock wait stamp on the shared edge of two phases goes to the earlier phase, because the stamp is the end of the wait. A call on the shared edge goes to the later phase, because the stamp is the start of the call.
- One function gives the reference window. The report uses it for the reference, and the ledger uses it for the baseline of a change.
- A delta is in percent in the report and in the ledger. The caller passes the noise floor, and `evolve` passes 0.10 to both.

## 11. Map of each record to a layer

Each record of the tree maps to one layer. The column "State" says what slice S2 does with it.

| Record | Layer | Time fields | State |
|---|---|---|---|
| `llm-calls.ndjson` row | L0 (one bridge try) | `started_at`, `ended_at`, `duration_ms`, `timing_scope` `bridge_dispatch` | exists for each driver; the adapter maps it to a `work` span; S4 and S6 split it |
| `llm-turns.ndjson` line | L0 request | `ts` of each assistant message (`claude-tmux` only); `agy-tmux` lines have tokens and no `ts` | exists (F2.3a); the meaning of `ts` is not proved; S6 reads it after a timing contract |
| Claude stream-json `message_start` | L0 call | `ttft_ms` | only `claude-p` asks for stream-json, and no lane ran `claude-p` in cycles 27xx (F2.3); not read |
| `boot_ms` of a phase | L0 unit (boot) | the sum of the sleeps of the tmux boot loop | exists; not a wall time (F2.3b); S4 replaces it with a `boot` wait span |
| `advisor-span-*.json` | L0 call | `duration_ms` (always 0) | defect (F2.4); S6 fixes the source |
| `BUILD_FLOOR_STEP_TIMED` | L0 unit | `wall_ms` | exists; S4 injects the clock |
| `HOST_VERIFY_LOCK_WAIT`, `_HELD`, `_LONG_WAIT` | L0 wait | `wait_ms`, `held_ms` | exists; S2 maps `HOST_VERIFY_LOCK_WAIT` to a lock-wait span; a later slice maps `_HELD` and `_LONG_WAIT` |
| `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW` | L0 unit | `ms_compile`, `ms_test`, `ms_acs`, `ms_apicover`, `recheck_ms` | exists; a `shadow` source for the ledger |
| `local-ci/<commit>.json` tiers | L0 unit | `seconds` | exists; S2 does not map it, so its time is in the L2 residual; a later slice maps each tier to a serial span |
| `BUILD_BASE_RED_ATTRIBUTED` and the `SHIP_BASE_RED_*` codes | L0 unit | `took` (a Go duration) | exists; S2 does not parse it, so its time is in the L2 residual; a later slice parses it |
| `acs-verdict.json` | L0 unit | `duration_ms` of each test | exists; not read; S5 reads it |
| `gate-spans.ndjson` | L0 unit | gate spans | no production writer (F2.8); S4 wires it |
| `phase.dispatched`, `phase.outcome`, `phase.aborted` | L2 | `ts` | exists; the span of a phase |
| `phase-timing.json` | L2 | `duration_ms` (dispatch scope) | exists; reported as dispatch scope only |
| `phase_latency` anomaly of cycle health | L2 | `duration_ms` of `phase-timing.json` against `retry.phase_latency_ceiling_s` | exists, WARN only (F2.16); S9 moves it onto the lanetime span (section 6) |
| `LOOP_ORCH_LANE_LAUNCHED`, `_LANE_EXITED` | L3 | `ts` | exists, unpaired; S7 pairs them |
| `CYCLE_SPEND_LIMIT` | L3 | `llm_minutes` | exists; a cost, not a span |
| `LOOP_ORCH_POOL_*` samples | L4 wave | `live`, `target` | exists; slot use |
| `wave.started`, `wave.ended` | L4 wave | `ts` | exists |
| `inbox.claimed`, `inbox.released` | L4 journey | `ts` | exists; J1 segment markers |
| `Item.FiledAt`, the `Closes` commit time | L4 journey | time stamps | exists, not joined; S7 joins them |
| `LATENCY_BUDGET_EXCEEDED` | L4 | `waves`, `reasons` | exists; the advisory wave check |

## 12. Obligations

These duties apply each rule of section 0.1 to a person or an agent:

| Event | Who | What the record holds |
|---|---|---|
| A landing or a flip on a timed path (section 9) | the console | a ledger row of method `wave` or `ab` with its wave, and one such change in each measured wave, or an A/B. Until the row has data, its verdict is "not measured" (M7) |
| A change that claims a latency effect | its author | the same as the row above, because a claim puts a change on a timed path (section 9) |
| A measured wave | the console | the output of `evolve wave latency --layers` against the reference, and a snapshot under `docs/research/pipeline-health-readings/` (M8) |
| A major change | the console | a measured wave before the next feature work (M8) |
| A DIFFERENT regression | the console | what [the regression rule](#the-regression-rule) asks: an inbox item, a hold of feature work, and a fix, a revert or a justification (M5) |
| The first slice of the plan | the console | the snapshot of the reference samples (section 2, S12) |

Until slice S2 builds the verbs and the verdict, the console runs `evolve wave latency --wave N`. It writes in the wave note only the values that the verb printed. Each Track M result is then UNKNOWN, and each change is "not measured" ([the regression rule](#the-regression-rule), item 5). The console reports each rule by hand, as section 0.1 says.

## Guards

| Rule | Guard | State |
|---|---|---|
| A hard gate never reads the wall clock. | T4 and a lint of `time.Now` in emitters and in Track S tests | proposed (S1, S8) |
| Each exported API has a latency test. | `evolve latencycover` with `go/.latency-cover` | proposed (S10) |
| A budget only goes down. | `floorListRegressions`, extended to `go/.latency-cover` (it reads only `.apicover-enforce` and `.cover-strict` today), and a base comparison of `go/.latency-budgets.json` | proposed (S10) |
| A passing latency test keeps its record. | the `-json` latency pass of `latencycover` and its red test (section 7) | proposed (S10) |
| The critical path is correct. | T3 diff tests, the sum identity and the overlap fixture | proposed (S1) |
| One timed-path change in each measured wave. | the hold from one wave to the next and the held queue (section 9); until S13, the admission by hand with `evolve wave next --only` | proposed (S13) |
| A keyed landing is exempt only at `off`. | the batch check of the field `latency_key` | proposed (S13) |
| A diff cannot take its own package off the timed-path list. | the check against the list of the base, and `go/.latency-layers.json` as a ratchet file | proposed (S13) |
| The reference samples outlive gc. | the snapshot under `docs/research/pipeline-health-readings/` | proposed (S12) |
| Each start has an end. | T2 marker contract | proposed (S7) |
| A percentile has its n. | the report prints "n too small" below the table of section 6 | proposed (S2) |
| A change with no data is not a gain. | the `not measured` verdict of the ledger | proposed (S2) |
| The guidance rule reaches each CLI. | `latency-measured-layer-by-layer` in the L0 digest | exists |

## Limits

- The design measures the time of the loop on one host. It does not measure the speed of the providers, and it does not make a provider faster.
- Track S proves the instrument and the cost of each API in work units. It cannot prove a wall-time number. Track M gives that number with an interval, and the interval can be wide.
- The critical path assumes that a parent waits for each `sync` child. A wrong `mode` gives a wrong path. T3 tests the walk, not the labels of each emitter. T4 tests the labels.
- On 2026-12-02, no production driver gives the L0 call of M1 (section 3). M1 asks for the time from the dispatch to the first output and to the last output of one request. Until S6 is green for a driver, its L0 call is the bridge try. The try is an upper bound that holds the boot, the tool runs and the floor before close. For a driver with no time source, such as `agy-tmux` today, L0 stays at the try.
- Lanes share one host, its CPU and its locks. A change can move a segment of another lane. The `context` field of the ledger records this, and it does not remove it.
- The noise floor of 10% holds until two A/A pairs of waves exist. A smaller gain stays UNKNOWN until then.
- Each wave tests many segments, so a false DIFFERENT can occur. The noise-floor condition makes it less frequent, and the item of a false red closes when its segment recovers (the regression rule).
- The reference samples are only in the run dirs of the hub until S12 runs (section 2).
- The batch hold of S13 can slow the landing of changes on a timed path. A flip by configuration data and an A/B keep many landings in one wave.
