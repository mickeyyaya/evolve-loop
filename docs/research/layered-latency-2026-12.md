# Layered latency: how to measure each layer, find its critical path, lock it and attribute each change (research, 2026-12)

> The plan that uses this research: [layered-latency-2026-12](../plans/layered-latency-2026-12.md). The design: [layered-latency](../architecture/layered-latency.md). The decision record: [ADR-0178](../architecture/adr/0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md). The MUST rules M1 to M8: [operating-policy section 0.1](../operations/operating-policy.md#01-latency-measurement-a-must-policy-for-each-llm-and-each-change).

- **Status:** complete, 2026-12-02.
- **Date and method:** 2026-12-02. The research had three parts:
  - live web searches and page reads on 2026-12-02 (sections 4 to 10);
  - read-only runs of `evolve wave latency` on the runtime hub `/Users/danleemh/ai/claude/evolve-loop/runtime` (section 1);
  - code reads with `path:line` at commit `6436ae9273` of the branch `cl/latency-policy` (sections 2 and 3). That commit changes no Go file relative to the local main `7bee2c019d`.
- **Sources of claims:** each local claim names its command or its file. Each outside claim has a link and the date of the source. "acc." marks a page with no date, read on 2026-12-02. "(search summary)" marks a claim that only a search result gave. "Synthesis" marks our own inference.
- **Working notes:** six notes in a session scratchpad held the raw research. This dossier carries each fact, number and link that the policy uses. It also carries each defect that the research found (F1.3, F2.3b, F2.16). So the notes are not a source of the policy.
- **The baseline numbers** of waves 194 and 195 have one home: [the spec, section 2](../architecture/layered-latency.md#2-the-baseline). Section 1 of this dossier gives the findings that come from them, and links the numbers.

## Table of contents

- [What this dossier adds](#what-this-dossier-adds)
- [Terms used throughout](#terms-used-throughout)
- [1. The baseline: waves 194 and 195](#1-the-baseline-waves-194-and-195)
- [2. What the code records at each layer today](#2-what-the-code-records-at-each-layer-today)
- [3. The L1 surface and the apicover model](#3-the-l1-surface-and-the-apicover-model)
- [4. The critical path in practice](#4-the-critical-path-in-practice)
- [5. Budgets, percentiles and ratchets](#5-budgets-percentiles-and-ratchets)
- [6. The latency of one LLM call](#6-the-latency-of-one-llm-call)
- [7. Static, deterministic latency tests](#7-static-deterministic-latency-tests)
- [8. Latency coverage of each exported API](#8-latency-coverage-of-each-exported-api)
- [9. The measured delta of one change](#9-the-measured-delta-of-one-change)
- [10. Critical user journeys](#10-critical-user-journeys)
- [11. Adopt or reject](#11-adopt-or-reject)
- [12. Refinements to adopt](#12-refinements-to-adopt)
- [13. Limits](#13-limits)
- [14. Sources](#14-sources)

## What this dossier adds

Two earlier dossiers cover parts of this subject. This dossier builds on them and does not repeat them.

| Earlier dossier | What it holds | What this dossier adds |
|---|---|---|
| [wave-latency-2026-10](wave-latency-2026-10.md) | Where the time of a wave went in cycles 1930 to 1983: width, phase shares, gates and rework. | The layers L0 to L4, a span model, the critical path of each layer, and the gaps of each layer in the code of 2026-12-02. |
| [latency-gates-2026-10](latency-gates-2026-10.md) | Hard gates that never read the wall clock, soft gates on trends, and the sources G1 to G12. | A latency test for each exported API, a latency coverage gate, the sample count that each percentile needs, and the measured delta of each change. |

This dossier agrees with both earlier dossiers. Two facts moved since October, and section 1 gives the new values:

- Ship was 7.9% of lane time in cycles 1930 to 1983 (wave-latency F3.1). In waves 194 and 195, its share was more than three times and about five times that value (F1.2).
- The October rule G4 says that a wall-time check on a shared runner cannot block a merge. A local measure of 2026-12-02 confirms it on this host (F3.6).

## Terms used throughout

- **Layer:** one of the five sizes of timed unit, L0 to L4, as rule M1 defines them.
- **Span:** one timed unit with a start, an end, a parent and a class.
- **Self time:** the part of a span that no child span covers.
- **Exclusive time on the critical path:** the part of a span on the critical path that no child on the critical path covers.
- **Critical path:** the chain of spans that sets the end-to-end time. A gain off this chain gives no end-to-end gain.
- **Slack:** the time by which a span can grow before the end-to-end time grows (P4.7). That value needs the dependencies between spans. The spec uses a conservative value that the records can prove. It is the growth before an off-path span ends after the on-path sibling that skipped it ([spec section 5](../architecture/layered-latency.md#5-the-critical-path), step 5).
- **Track S:** the static track. It has deterministic tests and hard gates that never read the wall clock.
- **Track M:** the measured track. It has wall-time samples from real waves and statistical verdicts.
- **TTFT and TTLT:** the time to the first output token and the time to the last output token of one LLM call.

## 1. The baseline: waves 194 and 195

The read-only verb `evolve wave latency` ran at 2026-12-01T22:45Z (06:45 local time on 2026-12-02). It read the runtime hub `/Users/danleemh/ai/claude/evolve-loop/runtime` with `--project-root`. It ran with `--wave 194`, `--wave 195` and `--cycles 2710-2710`.

Its numbers for the two waves are in [spec section 2](../architecture/layered-latency.md#2-the-baseline). Its numbers for cycle 2710 are in the worked example of [spec section 4](../architecture/layered-latency.md#4-the-span-model). This section gives the findings that come from them.

**F1.1** In wave 194, build, ship and audit together hold 94.9% of the lane time: the sum of their three shares in spec section 2.
*Implication:* a policy that measures less than these three phases misses most of the time.

**F1.2** The ship share of wave 195 is 12.1 points above the ship share of wave 194. Ship is the largest host phase of wave 195 (spec section 2).
*Implication:* ship has no timed part below the phase (F2.6), so no record says where this time went.

**F1.3** In each phase row of spec section 2, the model time plus the host time equals the phase time. This holds for build and audit of both waves. `Phases` adds each lock wait whose time stamp lies inside a phase span (`go/internal/lanetime/phases.go:106`). Then it clamps the lock wait of the phase to its host time (`:119`).
*Implication:* the lock wait is a part of the host time, not a third part. A report must mark it as nested, or a reader counts it two times.

*Defect:* the model time of a phase is the overlap of its `llm-calls` tries, and a try holds the floor before close (F2.1). So a lock wait in the floor before close lies inside model time. The clamp to host time can then drop it from the lock-wait column. Slice S4 splits the try.

**F1.4** The `gates` column counts the LLM calls inside the spans of a phase. The `gate-med` column is the median host gap after each call (`go/internal/lanetime/phases.go:53-63`, `:121-122`).
*Implication:* the `gates` value of build in wave 194 counts build calls, not gate runs. No record of today counts the gate runs.

**F1.5** The line "lane time to a PASS" is for each family, over the last 20 builds of that family (`go/cmd/evolve/cmd_wave_latency.go:214-224`). It does not depend on `--wave`, so both runs printed the same family lines (spec section 2).
*Implication:* "about 5 h of lane time for each PASS" is the agy line. It is a rolling value for each family, not a value of wave 194.

**F1.6** In cycle 2710 of wave 194, ship took 66.6% of the lane time, all host (spec section 4, from `--cycles 2710-2710`).
*Implication:* in one lane, ship can be two thirds of the time, and no record splits it.

**F1.7** The `phase.dispatched` and `phase.outcome` signals of `runs/cycle-2710/signals.ndjson` give three ship spans, each a FAIL. The fourth build span holds one build call (`llm-calls.ndjson`) and two `build-floor` lock waits. The values are in the tree of spec section 4.
*Implication:* one ship span of more than three hours has no part with a name. The two lock waits are 64.6% of the build span.

**F1.8 (synthesis)** Lane time divided by the wave window gives the parallelism. From the values of spec section 2, it is 3.45 for wave 194 and 4.52 for wave 195. The ideal is 5. Lane time is the work, and the wave window is the span of the work (P4.11).

**F1.9 (synthesis)** Five lanes run in parallel. If the lanes are independent, the chance that at least one lane is slower than its own p90 is 1 − 0.9^5 = 41%. For p95 it is 23%, and for p99 it is 4.9%.
*Implication:* the p90 and the p95 of one lane set the critical path of the wave, as the tail of a fan-out does (P5.3).

## 2. What the code records at each layer today

Each finding gives the file and the line at commit `6436ae9273`. The paths are relative to `go/`.

### L0: one LLM call and the smallest units

**F2.1** One row of `llm-calls.ndjson` is one bridge dispatch try, not one API request. The bridge reads the clock before and after `LaunchArgs` (`internal/bridge/engine.go:509-511`). The time includes the tmux boot, each agent turn, each tool run and the floor before close.
*Implication:* the row cannot give the time for the API to generate the result, which M1 asks for.

**F2.2** The row has a field `first_output_ms` (`internal/llmcalls/record.go:88`) and no writer for it. A test fails if the row contains it (`internal/bridge/engine_launch_tokens_amplify_test.go:257-261`). The design asks for a timing contract for each source first (`docs/architecture/model-attempt-telemetry.md`).
*Implication:* TTFT needs a source that gives a real first token, with the source named in the row.

**F2.3** Claude stream-json carries a provider `ttft_ms` on `message_start`. The fixture `internal/logfilter/testdata/streamjson-input.log` has 4 such lines. Only the `claude-p` driver asks for stream-json, and only when `stream_output` is set (`internal/bridge/driver_claudep.go:12-16`).

The lanes do not run `claude-p`. `bareDriverMap` maps `claude` to `claude-tmux`, `codex` to `codex-tmux` and `agy` to `agy-tmux` (`internal/bridge/driver.go:68-73`). For `claude-tmux`, `stream_output` is a no-op (`driver_claudetmux.go:19-21`). On 2026-12-02, a `jq` count read the `cli` field of the `llm-calls` rows of cycles 27xx on the runtime hub. The counts are 534 `claude-tmux`, 13 `agy-tmux`, 6 `agy-claude-tmux` and 0 `claude-p`. Each of the 553 rows has `timing_scope` `bridge_dispatch`.

*Implication:* no lane output carries a TTFT today. The `duration_api_ms` of a `-p` result covers a whole session, not one request (P6.5), so it is not a TTLT either.

**F2.3a** The record of each request that the lanes write today is the turn sidecar `llm-turns.ndjson`. After each `llm-calls` row, the bridge appends one line for each turn that the token collector found (`internal/bridge/attempt_telemetry.go:144-164`, `internal/llmcalls/turns.go:39-67`). The content of a line depends on the driver:
- `claude-tmux`: the collector reads the Claude transcript. It keys each assistant message by its id and keeps the time stamp of the last transcript line of that id (`internal/tokenusage/scanner.go:155-176`). So each line has `ts`, the tokens and the tools of one assistant message. The cycle-2710 sidecar holds lines such as `"turn":1,"ts":"2026-11-29T05:04:18.379Z"`.
- `agy-tmux`: the collector reads the generation rows of the agy conversation database, which give tokens and no time (`internal/tokenusage/agy.go:84-99`). So each line has tokens and no `ts`.
- `agy-claude-tmux`: the run dirs of cycles 27xx hold no turn line for its 6 calls.
- `codex-tmux`: the collector chain of codex has no turn source (`internal/tokenusage/defaultresolver.go:44-70`).

*Implication:* for `claude-tmux`, one time stamp for each request exists. Its meaning (the start of the message or the time of the write) is not proved (section 13). No driver records the send, the first output or the last output of one request. Slice S6 must build this, with a timing contract for each source (`docs/architecture/model-attempt-telemetry.md:88-91`).

**F2.3b** The `boot_ms` of a phase is not a wall time. The tmux boot loop starts at 2,000 ms for two fixed waits and adds the interval of each poll sleep (`internal/bridge/driver_tmux_boot.go:86-91`). It reports that sum through `OnBoot` (`:122-124`). The time of each pane capture and each check is not in it.
*Implication:* a boot span needs a wall reading at the start and at the prompt. Slice S4 replaces `boot_ms` with a `boot` wait span.

**F2.4** The advisor span takes `duration_ms` from `core.BridgeResponse.DurationMS`, and no bridge code sets that field. The research pass read 111 `advisor-span-*.json` files of cycles 27xx on the runtime hub: all 111 have `duration_ms: 0`. The matching `router` rows of `llm-calls` have 20 to 29 s.
*Implication:* one record of L0 reports a false zero.

**F2.5** These smallest units have a time record:
- the build floor steps, through `BUILD_FLOOR_STEP_TIMED` (`internal/core/build_floor_step_timed.go:13`). It reads `time.Now()` directly (`:32`), and its test checks only that `wall_ms` is a number. No wave ran with it yet;
- the verify-lock waits, through `HOST_VERIFY_LOCK_WAIT`, `HOST_VERIFY_LOCK_HELD` and `HOST_VERIFY_LOCK_LONG_WAIT` (`internal/signalcenter/event.go:228-230`), with a clock that a test can swap (`internal/verifylock/observer.go:14`). The research pass counted 466 `build-floor` waits (23.4 h) and 221 `acs-suite` waits (9.2 h) in 290 kept run dirs;
- the local-CI tiers of the integration batch (`internal/integration/localci.go:35-41`). The record `198cdf15….json` of the runtime hub has seven serial tiers, 2188.1 s in total. `cover-changed` (1012.2 s) and `cover-strict` (1082.8 s) are 95.7% of it.

**F2.6** These units have no time record:
- the audit CI-parity gates: `go vet`, `acs-durable`, `apicover` and the integration tier. `runGate` has a timeout and records no elapsed time (`internal/phases/audit/ciparitygate/command.go:29`);
- the wait on the integration-tier lock;
- the ship lock, `acquireShipLock` → `flock.Lock` (`internal/phases/ship/gitops.go:24-30`), the scanner pack of ship and each sub-step of ship.
*Implication:* ship, the largest host phase of wave 195 (spec section 2), has no timed part.

### L2 and L3: phase, cycle and lane

**F2.7** Two different values carry the name "phase duration". The `duration_ms` of `phase-timing.json` is the scope of the last runner dispatch (`internal/phases/runner/dispatch.go:83`). The span of `internal/lanetime` runs from `phase.dispatched` to `phase.outcome` and includes the gates, the tries and the waits. On the runtime hub, `runs/cycle-2741/phase-timing.json` has one tdd entry of 62395 ms and two ship entries of 229 ms and 462242 ms.
*Implication:* a report must name its clock and its scope for each number.

**F2.8** `cyclespend.NewSampler` (`internal/cyclespend/sampler.go:19`) writes `gate-spans.ndjson` (`gatespan.go:14`). No production code calls it. So `host_minutes_to_verdict` and the host minutes of each shipped cycle stay empty.

**F2.9** The lane deadline is a moving p95 of past lane times (`internal/orchestrator/deadline.go:19`). It is a limit from history, not a ratchet.

### L4: the wave, the journey and the critical path

**F2.10** The end points of the journey "an inbox item is filed, and it lands on the local main" exist as data. They are `Item.FiledAt` (`internal/inboxbatch/item.go:153`) and the commit time of a `Closes` trailer. No code joins them. `MemberState` of the integration batch has `Landed` and no time (`internal/integration/waverecord.go:35-40`).

**F2.11** `signalcenter.Event` has no span identity: no trace, span or parent id (`internal/signalcenter/event.go:247-263`). A reader rebuilds each nesting from the cycle, the phase, the run id and the time stamps.
*Implication:* an exact span tree needs an id and a parent on each timed unit.

**F2.12** The wave check `evolve wave latency --check` is an advisory step of the boundary (`cmd/evolve/cmd_boundary.go:240`). Its bounds are a live share of 0.8 and a gate share of 0.25 (`internal/policy/wave_latency.go:9,17`). Two breaches in a row file an inbox item.

**F2.13** The only code that calculates a critical path is the CI telemetry (`internal/citelemetry/citelemetry.go:105-115`). It takes the longest unit at each level. That is correct for a parallel fan-out and not for steps in series. `phasetiming.ProjectParallelSaving` is a projection, not a path.
*Implication:* the loop has no critical path at L0 to L4.

**F2.14** The tests of `internal/lanetime` are about 40 deterministic tests on a fixture tree. `TestWaveSimulation` (`internal/fleet/pool_simulation_test.go:410`) replays a wave with no clock. No test asserts the time of a journey. The journey registry `go/test/journeys/journeys.json` has 5 rows, and none is about time.
*Implication:* the static tests of M6 start from a strong base at the wave and lane layer, and from nothing at the journey layer.

### Limits that exist, and changes with no measurement

**F2.15** `git log --format='%h %cs %s' 7bee2c019d` printed 34 integrate commits of 19 branches, all dated 2026-12-01. Seven of the branches are slices of the 10x plan. Seven of the other 12 change a non-test file of a package that writes a record of spec section 11:

- The packages are `internal/core`, `internal/phases/ship`, `internal/verifylock` and `internal/acssuite`.
- The branches are `cl/local-first-s1b`, `cl/local-first-s3a-m1`, `cl/m4-one-floor-test-run-r2-rb4`, `cl/resumed-build-reroutes-tdd-rb3`, `cl/swarm-q-01-rb3`, `cl/swarm-q-06-rb3` and `cl/verify-lock-fifo-blocker-rb1-m1`.

For example, `c341e4bffc` adds `go/internal/core/build_floor_step_timed.go`, the writer of `BUILD_FLOOR_STEP_TIMED`. `90096e3a47` changes `internal/acssuite` and `internal/verifylock`.

The column "Key" names the configuration key that selects the change, where one exists. The source is the diff of the branch and the stage registry `go/internal/policy/stage_keys.go`. "None" means that the diff of the branch changes no file under `go/internal/policy/`, so it adds no key. The column "Path to a delta of its own" applies the rule of [spec section 9](../architecture/layered-latency.md#9-the-ledger-of-changes) for changes that landed before S13.

| Branch | Last integrate commit | Key | Verdict | Path to a delta of its own |
|---|---|---|---|---|
| `cl/10x-t1a-local-floor-cap-m1-rb1` | `198cdf1545` | `gates.cpu_token_console`, its rollback value (`docs/architecture/control-flags.md`) | not measured | an A/B or a flip of the key |
| `cl/10x-t2a-identical-rebase` | `c39ca2dd06` | `gates.identical_rebase.stage` (`stage_keys.go:216`) | not measured | an A/B or a flip of the key |
| `cl/10x-t3b-same-tree-reuse` | `ff3ccf67c9` | none | not measured | a revert wave |
| `cl/10x-t3d-darwin-margin` | `63f8d58fda` | none | not measured | a revert wave |
| `cl/10x-t4d-repair-prior-diff` | `37f03d479e` | `workflow.cycle_spend.stage` (`stage_keys.go:176`) | not measured | an A/B or a flip of the key |
| `cl/10x-t5a-continuous-admission` | `3f802759f9` | `fleet.orchestrator.continuous.stage` (`stage_keys.go:197`) | not measured | an A/B or a flip of the key |
| `cl/10x-t5b-linux-runners` | `e9522671ea` | none | not measured | a revert wave |
| `cl/gc-cache-trim-liveness-m1` | `1d79c00c37` | none | not measured | a revert wave |
| `cl/local-first-s1b` | `378204b3ec` | `integration.main_source` (`go/internal/policy/integration_main_source.go:16`) | not measured | a flip of the key |
| `cl/local-first-s1c1` | `9b5a74829c` | none | not measured | a revert wave |
| `cl/local-first-s3a-m1` | `7bee2c019d` | none | not measured | a revert wave |
| `cl/m4-one-floor-test-run-r2-rb4` | `c341e4bffc` | `cover_changed.single_run` (`stage_keys.go:190`) | not measured | an A/B or a flip of the key |
| `cl/resumed-build-reroutes-tdd-rb3` | `403daba03a` | none | not measured | a revert wave |
| `cl/swarm-q-01-rb3` | `ccd80c8696` | none | not measured | a revert wave |
| `cl/swarm-q-02-rb3` | `d32adc5aa7` | none | not measured | a revert wave |
| `cl/swarm-q-06-rb3` | `e958d1a38f` | none | not measured | a revert wave |
| `cl/swarm-q-12-rb4` | `a1e939ad7e` | none: the branch removes the keys `failure_disposition.step` and `cap` | not measured | a revert wave |
| `cl/test-env-guard` | `c9914bd2ee` | none | not measured | a revert wave |
| `cl/verify-lock-fifo-blocker-rb1-m1` | `90096e3a47` | none | not measured | a revert wave |

The local main moved on after `7bee2c019d`. On 2026-12-02, `git log --format='%h %cs %s' 7bee2c019d..main` printed 4 more integrate commits at `3602b65bf0`, all dated 2026-12-02. Their branches are `cl/latency-policy`, `cl/10x-t1b-wave-suite-cap-m1`, `cl/10x-t5c-slot-ramp-m2` and `cl/incidents-2026-12-02`. They are "not measured" too, and the same rule applies.

The last wave record of the runtime hub is `waves/wave-195.json`, which started on 2026-11-30 and has no end time. So no wave started after these landings, and no record gives the measured delta of any of them.
*Implication:* this is the case that M7 forbids. The first measured wave gives the set one combined row. A delta for one branch needs a flip of its key, an A/B or a revert wave. Until then, each branch is "not measured".

**F2.16** A phase-latency ceiling exists. The policy key `retry.phase_latency_ceiling_s` has a default of 900 s (`internal/policy/fleet.go:13`, `:51`). `checkPhaseLatency` of cycle health compares it with each `duration_ms` of `phase-timing.json`, which has the dispatch scope of F2.7. Above the ceiling, it reports a WARN anomaly (`internal/cyclehealth/cyclehealth.go:435-467`).

*Defect:* `docs/architecture/phase-timing-and-diagnostics.md:268-283` says that the check reads the environment variables `EVOLVE_PHASE_LATENCY_CEILING_S` and `EVOLVE_<PHASE>_LATENCY_CEILING_S`. The code reads only the policy key: `cmd/evolve/cmd_cycle_health.go:45` passes `retryCfg.PhaseLatencyCeilingS`, and no non-test Go file reads those variables.
*Implication:* the ceiling is a fixed warning on the dispatch scope, not a budget with a ratchet. The spec keeps it as a warning and moves it onto the lanetime span (spec section 6).

## 3. The L1 surface and the apicover model

**F3.1** A scratch AST count with the same rules as `apicover.Enumerate` found 4,777 exported functions and methods in 402 packages: 3,153 functions and 1,624 methods. Of these, 782 (16%) are leaf bodies with no call and no loop. 1,199 (25%) have a loop, `go`, `select` or a channel send, and 463 (10%) take a `context.Context`. A rougher regex count gave about 5,121.
*Implication:* the L1 gate covers about 4,800 units, so a per-API gate needs a false-red rate of near zero (P8.6).

**F3.2** The tree has 13 `Benchmark` functions in 4 packages: `pkg/phaseproto` (5), `internal/auditledger` (4), `internal/adapters/ledger` (3) and `internal/bridge/panestream` (1). They time about 10 exported APIs. No Make target, workflow or Go caller runs `-bench`, so `go test` compiles them and never runs them.

**F3.3** The tests of the default tree have 31 upper bounds on wall time, 3 lower bounds and 4 checks of a recorded duration. They are in 24 packages. One test asserts allocations (`internal/phaseobserver/hygiene_test.go:20`). The bounds prove that a cancel ends a wait. None is a budget, and none has a ratchet.

**F3.4** `apicover.Classify` (`internal/apicover/classify.go:21-48`) marks a function as covered only if a test names it and its coverage is above 0%. A named function at 0% is a FALSE-GREEN. An unnamed function is UNCOVERED.
*Implication:* the two signals "named" and "executed" carry over to latency coverage, with "measured" in place of "executed".

**F3.5** `make apicover-enforce` runs `go test -count=1 -tags integration -coverprofile=…` with no `-race` (`go/Makefile:305-315`). Its list `go/.apicover-enforce` has 409 package entries. The list only grows: `floorListRegressions` refuses a dropped line (`internal/core/floor_lists_regression.go:21`, `:70`), and `weakenedFloors` refuses a lowered floor (`:81`). The remedy text says that a lowered floor "lands only as an operator change of its own" (`:19`).

**F3.6** The research pass ran the 4 benchmark packages on 2026-12-02 at a host load average of 21 to 41 (darwin/arm64, go1.27.2). Allocations per operation were exact for CPU code and within ±0.1% for file I/O code. Wall time spread 1.7 to 2.1 times across samples.

Under `-race`, `EncodeRequest` took 40 to 75 times longer, and its allocations changed from 10 to 16. The cause is that `sync.Pool.Put` drops 1 item in 4 at random under the race detector (`$GOROOT/src/sync/pool.go:104-108`).
*Implication:* allocations can gate. Wall time on this host cannot. The latency pass must not be a race pass.

**F3.7** `go/.test-latency.json` holds the p90 wall time and the CPU time of 352 test packages. `cmd/testlatency` lowers the values and never raises them. It is the only latency ratchet of the tree, and it measures test packages, not APIs.

**F3.8** The module targets `go 1.23` (`go/go.mod:3`). The host toolchain is go1.27.2. `testing/synctest.Test` exists in that toolchain (`$GOROOT/src/testing/synctest/synctest.go:289`), and `synctest.Sleep` came in go1.27. The vet analyzer `stdversion` reports a use of a standard symbol that is newer than the `go` directive of the module.
*Implication:* synctest needs a change of the `go` directive to 1.25 or later. Until then, a deterministic time test uses an injected clock.

**F3.9** `testing.AllocsPerRun` panics with "testing: AllocsPerRun called during parallel test" (`$GOROOT/src/testing/allocs.go:21-22`).
*Implication:* a latency test that counts allocations must not call `t.Parallel`.

**F3.10** These clock seams exist:
- `Deps.Now` of the bridge (`internal/bridge/engine.go:509`) and `now` of `verifylock` (`observer.go:14`);
- `LocalCI.Now` of the integration batch and `nowFn` of the runner (`dispatch.go:83`);
- the `Clock` interface of the orchestrator (`internal/orchestrator/lease.go:20`).

The subprocess seam `sysexec.RunFunc` (`internal/sysexec/sysexec.go:13`) appears in the non-test `.go` files of 31 directories (a `grep` of `sysexec.RunFunc`, 2026-12-02). Two of them are `cmd/evolve` and the test helper package `test/fixtures`.
*Implication:* a test can count subprocess runs and inject time at the boundaries that hold most of the lane time.

## 4. The critical path in practice

**P4.1** CRISP of Uber defines the critical path as "a maximal-weight path" from start to finish. "To speed up the service, it is strictly necessary to boost the components on the critical path" ([USENIX ATC'22](https://www.usenix.org/conference/atc22/presentation/zhang-zhizhou), 2022-07; [PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf); [Uber blog](https://www.uber.com/en-IL/blog/crisp-critical-path-analysis-for-microservice-architectures), 2021-11-18).

**P4.2** The CRISP algorithm walks back from the end of the root span. It recurses into the last-finishing child (LFC). Then it takes the child that finished just before the start of the LFC, and so on. Time that no child covers belongs to the parent ([paper, Listing 1](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)). The Jaeger UI uses the same walk since 2023-09-04 ([jaeger-ui](https://github.com/jaegertracing/jaeger-ui/tree/main/packages/jaeger-ui/src/components/TracePage/CriticalPath), PR #1582).

**P4.3** CRISP reports inclusive and exclusive time. Example: a span of 100 ms has a child of 80 ms on the critical path, so its exclusive time is 20 ms ([Uber blog](https://www.uber.com/en-IL/blog/crisp-critical-path-analysis-for-microservice-architectures)).

**P4.4** The walk is correct only when the parent waits for its children. Jaeger treats a child as non-blocking only in a producer and consumer relation, and prunes it before the walk (`utils/cpspan.ts`). Yandex Monium states the condition: "If these conditions are violated, such as in asynchronous calls, the critical path may be calculated incorrectly" ([Monium](https://yandex.cloud/en/docs/monium/traces/operations/critical-path), 2026-08-19).

**P4.5** CRISP truncates a child that overflows its parent and drops a child wholly outside its parent. Over 118K traces, serial siblings overlapped by a P50 of 204 µs and a maximum of 1696 µs. So CRISP allows an overlap of 1 ms. The total truncation was under 5%.

**P4.6** The critical path moves. "Once the exposed latency on the critical path is eliminated, a new critical path may emerge" (CRISP, p. 658). CRISP merges the paths of many traces into one tree and reports P50, P95 and P99. 10K traces gave the same top-20 attribution as 1M traces.

**P4.7** Slack is "the amount by which the duration of a segment may increase without increasing the end-to-end latency of the request". A critical segment has zero slack (The Mystery Machine, OSDI'14, [USENIX](https://www.usenix.org/conference/osdi14/technical-sessions/presentation/chow), 2014-08; [summary](https://blog.acolyer.org/?p=1205), 2015-10-07).

**P4.8** `buck2 log critical-path` gives the duration of each node and the part that the user can reduce. It also gives the "potential improvement": how much faster the node must get before it leaves the path. `buck2 log slowest-path` shows the time with overhead ([Buck2](https://buck2.build/docs/users/commands/log), acc.). Android Soong prints the "perfect parallelism ratio": the critical time divided by the elapsed time ([Soong](https://android.googlesource.com/platform/build/soong/+/16c2b8c3d/ui/status/critical_path.go)).

**P4.9** Datadog CI reports `@ci.critical_path.exclusive_time` and the "Rate On Critical Path" of each job. A job of 100 ms in parallel with a job of 80 ms has 20 ms of exclusive time ([Datadog](https://docs.datadoghq.com/continuous_integration/guides/identify_highest_impact_jobs_with_critical_path/), undated). Bazel prints the critical path of each build, and one compile action was 90.44% of it ([Bazel profile](https://bazel.build/advanced/performance/json-trace-profile), acc.).

**P4.10** Idle time is not a reliable measure of a lock bottleneck. "idleness does not necessarily mean the critical section is on the critical path" (Chen and Stenström, SC 2012, [Chalmers](https://research.chalmers.se/publication/?id=177392)). Perfetto builds a wakeup graph from the waker to the woken thread for its critical path ([commit 99328203](https://flutter.googlesource.com/third_party/perfetto/+/993282030a3b872f281e5077e976372441df4442%5E%21), 2024-03-27).
*Implication:* the build lock wait of wave 194 (spec section 2) counts toward the critical path only where a lock wait lies on it.

**P4.11** The work law and the span law: with P workers, T_P ≥ T₁/P and T_P ≥ T∞. T₁ is the work, and T∞ is the length of the critical path ([OpenCilk](https://www.opencilk.org/doc/tutorials/opencilk-concepts/), acc.).

**P4.12** Coz predicts the gain of a speedup before it is built: it slows the other code ("virtual speedups"). Its predictions of 9% and 21% matched real gains of 8% and 20% ([USENIX ;login: 2016](https://www.usenix.org/publications/login/summer2016/curtsinger); [arXiv 1608.03676](https://arxiv.org/pdf/1608.03676)).

**P4.13** Google Dapper found "unnecessary serial requests along the critical path" with traces. Engineers "routinely guess wrong about the root cause of poor end-to-end performance" ([Dapper](https://research.google.com/archive/papers/dapper-2010-1.pdf), 2010). Sampling at 1/1024 added 0.20% latency.

## 5. Budgets, percentiles and ratchets

### Percentiles and budgets

**P5.1** "Most metrics are better thought of as distributions rather than averages." The SRE book uses P50 for the typical case and P99 or P99.9 for the plausible worst case. It writes a stacked target, for example 90% under 1 ms and 99% under 10 ms ([SRE book ch. 4](https://sre.google/sre-book/service-level-objectives/), 2016).

**P5.2** Ursa, Theorem 1: for stages in series, the sum of the stage percentiles x_i bounds the end-to-end percentile x_e if Σ(100 − x_i) ≤ 100 − x_e. It holds for any joint distribution. So two stages at P99.5 bound an end-to-end P99 ([Ursa](https://arxiv.org/pdf/2401.02920), HPCA 2024).
*Implication:* a sum of stage P99 values is not a valid P99 of the chain. A static check can prove each parent budget from its children with this rule.

**P5.3** The tail grows with fan-out. Each server answers in 10 ms and has a P99 of 1 s. Then 63% of the requests that fan out to 100 servers take more than 1 s. In a real service, the P99 was 10 ms for one leaf and 140 ms for all leaves ([source](https://research.google/pubs/pub40801/), 2013-02).

**P5.4** The web.dev LCP split gives about 40% to each of the two work parts and under 10% to each of the two delay parts. "Collectively, they add up to the full LCP time" ([optimize-lcp](https://web.dev/articles/optimize-lcp), updated 2025-03-31). RAIL keeps 50 ms of a 100 ms budget as a reserve for waits ([RAIL](https://web.dev/articles/rail), acc.).
*Implication:* a budget can give wait a small, explicit share.

**P5.5** A deadline goes down the tree as the time that remains. It is 30 s at A, 23 s at B and 19 s at C ([SRE ch. 22](https://sre.google/sre-book/addressing-cascading-failures/)). gRPC sends the deadline as a timeout minus the time already spent ([gRPC](https://grpc.io/docs/guides/deadlines/), 2025-07-07).

**P5.6** Executable budgets return a non-zero exit code. Bazel test sizes have timeouts of 60, 300, 900 and 3600 s ([Bazel](https://bazel.build/reference/test-encyclopedia), acc.). k6 has thresholds such as `p(95)<200` ([k6](https://grafana.com/docs/k6/latest/using-k6/thresholds/), acc.). Tracetest asserts a span duration on a recorded trace ([README](https://raw.githubusercontent.com/kubeshop/tracetest/main/README.md), acc.). Lighthouse CI fails at level `error` and takes the median of N runs ([configuration](https://github.com/GoogleChrome/lighthouse-ci/blob/main/docs/configuration.md), acc.).

### The sample count of a percentile

**P5.7** The IETF draft on LLM benchmarks says: "Testers MUST report sample size alongside percentiles". It asks for at least 100 samples for P50, 1,000 for P99 and 10,000 for P99.9 ([draft-gaikwad-llm-benchmarking-terminology-01](https://datatracker.ietf.org/doc/html/draft-gaikwad-llm-benchmarking-terminology-01), 2026-08-09).

**P5.8** A confidence interval of a quantile with no assumption about the distribution uses two order statistics X(r) and X(s). Its coverage is a sum of binomial terms with parameters n and q ([Penn State STAT 415](https://online.stat.psu.edu/stat415/book/export/html/835), search summary). The research pass computed these 95% values with the exact binomial.

**The rule for the third column.** For each n, the pass takes the narrowest interval: the pair r < s with the smallest s − r whose coverage is 95% or more. A tie goes to the pair with the lower r. The column gives the smallest n at which that interval has s ≤ n − 1, so its upper bound is below the sample maximum. A recheck with a scratch script on 2026-12-02 gave the same values and the same examples. For p90 it gave these values:
- At n = 46, the interval X(1) to X(45) covers 95.2%, but the narrowest interval is X(38) to X(46), which ends at the maximum.
- At n = 48, the narrowest interval is X(38) to X(47), with a coverage of 95.3%.

A rule that takes any interval with 95% coverage gives 8, 46, 93 and 473. At these n, such an interval starts at the sample minimum, so its lower bound gives no information.

| Quantile | n so that the sample maximum bounds it | Minimum n for a narrowest interval with an upper bound below the maximum | Example |
|---|---|---|---|
| p50 | 5 | 8 | n = 34 gives X(11) to X(23) |
| p90 | 29 | 48 | n = 34 gives X(27) to X(34), and the upper bound is the maximum |
| p95 | 59 | 99 | n = 77 gives X(69) to X(77) |
| p99 | 299 | 535 | n = 1,000 gives X(983) to X(996) |

*Implication:* the 34 cycles of wave 194 give a usable p50 and no bounded p90. A cycle p90 needs at least two waves of data.

### Verdicts and ratchets

**P5.9** benchstat reports the median and its 95% interval. It compares two sets with the Mann-Whitney U test at α = 0.05, with "at least 10, ideally 20" runs. It says to interleave the runs and not to rerun until a result turns significant ([benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat), acc.). Its mode `assume=exact` is for noise-free values such as counts.

**P5.10** Chromium Pinpoint has three verdicts. DIFFERENT if p ≤ 0.01, UNKNOWN up to a threshold that falls with the sample count, and SAME otherwise. The p value is the minimum of Mann-Whitney U and Kolmogorov-Smirnov, because "MWU is bad at detecting changes in variance" ([compare.py](https://chromium.googlesource.com/catapult/+/HEAD/dashboard/dashboard/pinpoint/models/compare/compare.py), acc.).

**P5.11** Mozilla Perfherder compares about 12 points before a change with the points after it, and then applies a magnitude threshold of 2% by default. In May 2023 to May 2024, its alert summaries were 56.31% true, 31.21% uncertain and 12.47% false ([arXiv 2503.16332](https://arxiv.org/html/2503.16332v1), 2025-03-20). The author of a regression must answer in 3 business days, or the patch can be backed out ([policy](https://www.mozilla.org/about/governance/policies/regressions/), acc.).

**P5.12** Betterer writes only an improvement back to its committed results file ([Betterer](https://phenomnomnominal.github.io/betterer/docs/results-file), acc.). The Go dashboard compares each commit with the last release, not the previous commit ([Go wiki](https://go.dev/wiki/PerformanceMonitoring), acc.). Chromium marks an alert invalid when the reference build moved at the same time ([sheriffing](https://chromium.googlesource.com/chromium/src/+/a753229/docs/speed/perf_regression_sheriffing.md), acc.).
*Implication:* a ratchet against the last value lets small regressions add up. A second check against a fixed reference stops this drift.

**P5.13** Chromium asks the author of a regression to fix it, revert it, or write a justification before WontFix ([addressing regressions](https://chromium.googlesource.com/chromium/src/+/main/docs/speed/addressing_performance_regressions.md), acc.). The binary-size bot accepts a footer `Binary-Size: $JUSTIFICATION` ([trybot](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/speed/binary_size/android_binary_size_trybot.md), acc.).

## 6. The latency of one LLM call

**P6.1** The tools use the same names with different formulas. TTFT is the time from the send to the first non-empty token. The inter-token latency is (e2e − TTFT) ÷ (output tokens − 1) in GenAI-Perf and vLLM. LLMPerf includes the TTFT in its average ([NVIDIA](https://developer.nvidia.com/blog/llm-benchmarking-fundamental-concepts), 2025-04-02; [vLLM](https://docs.vllm.ai/en/v0.13.0/api/vllm/benchmarks/serve/), v0.13.0).
*Implication:* the policy fixes one formula for each metric and names it.

**P6.2** The time of a call adds up: TTLT = TTFT + TBT × generated tokens. "Latency without token context isn't actionable" ([Azure](https://learn.microsoft.com/en-us/azure/foundry/openai/how-to/latency), 2026-05-14). For a task, TTLT ≈ calls × TTFT + output tokens ÷ OTPS + overhead ([Anthropic cookbook](https://platform.claude.com/cookbook/latency-optimization-latency-optimization), 2026-11-02).

**P6.3** Output tokens cost much more time than input tokens. On Llama 2 70B, an output token took 30 to 60 ms and an input token 0.3 to 0.7 ms ([Anyscale](https://anyscale.com/blog/reproducible-performance-metrics-for-llm-inference), 2023-11-01).
*Implication:* the output tokens and the calls of each phase are static proxies of the model time.

**P6.4** The Anthropic cookbook times a streamed request with `time.perf_counter()`, sets `max_retries=0` so that retries stay out of the window, and runs 154 tasks. Its baseline p90 TTLT moved by 1.6 s between rounds, so it accepts a change only at a bootstrap p < 0.05. "Whether a lever helped or hurt is more reliable than exactly how much" ([cookbook](https://platform.claude.com/cookbook/latency-optimization-latency-optimization), 2026-11-02).

**P6.5** Each CLI reports different fields ([Claude Code](https://code.claude.com/docs/en/monitoring-usage); [Codex](https://learn.chatgpt.com/docs/config-file/config-advanced); [agy](https://antigravity.google/docs/cli/headless); [SigNoz on agy](https://signoz.io/docs/antigravity-cli-monitoring/); all acc.):

| CLI | Time of one API call | TTFT | Time of one run |
|---|---|---|---|
| Claude Code | `claude_code.api_request.duration_ms` | `ttft_ms` on the beta span, and on `message_start` of stream-json (F2.3) | `duration_ms`, `duration_api_ms` and `num_turns` of the `-p` result |
| Codex CLI | `api_request.duration_ms` | `turn.ttft.duration_ms` | `turn.e2e_duration_ms` |
| agy | none | none | `duration_seconds` of the run and of each step |

The agy CLI "has no built-in OpenTelemetry exporter".

*Implication:* these are fields that the CLIs can give. The lane drivers of the loop read none of them today. The lanes run the tmux drivers, and the stream-json and headless outputs need other drivers (F2.3, F2.3a). The OpenTelemetry fields need an exporter. Each field is only a candidate source for slice S6. For agy, L0 falls back to the bridge try until S6 finds a source.

**P6.6** TraceLab traced about 4,300 sessions of Claude Code and Codex. One LLM generation took about 13 s and one tool call about 18 s. The 4% of tool calls over 1 minute held 85% of the tool time ([TraceLab](https://syfi.cs.washington.edu/blog/2026-06-25-tracelab/), 2026-06-25).

**P6.7** The Anthropic prompt cache lives 5 minutes from the start of the request that writes or reads it. A new entry is available only after the first response starts ([prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching), acc.). With a cache, the TTFT on a 100k-token prompt fell from 11.5 s to 2.4 s ([blog](https://claude.com/blog/prompt-caching), 2025-08-14).
*Implication (synthesis):* the median build gap of wave 194 (`gate-med`, spec section 2) is more than three times the 5-minute life of the cache. So the first call after a gate is likely a cache miss. The policy measures the cache-read share of each call and does not assume it.

**P6.8** A monitor that stops its samples during a stall records the stall one time, and the percentiles look better than they are. The fix is to measure from the intended start time (coordinated omission; [Gil Tene, QCon SF 2015](https://videog.infoq.com/downloads/pdfdownloads/presentations/QConSF2015-GilTene-HowNOTtomeasureLatency.pdf), search summary). The SRE book says to track the latency of failed requests too ([SRE book ch. 6](https://sre.google/sre-book/monitoring-distributed-systems/)).
*Implication:* the journey starts at the time that the item was filed, and a FAIL cycle stays in the data.

## 7. Static, deterministic latency tests

**P7.1** "Tests that use real time are always slow or flaky" ([Go blog, Testing Time](https://go.dev/blog/testing-time), 2025-08-26). In synctest, time moves only when each goroutine of the bubble is durably blocked. A mutex, I/O and a system call do not block durably ([synctest](https://pkg.go.dev/testing/synctest), acc.).
*Implication:* a subprocess, a file lock and a socket must sit behind a fake in a virtual-time test.

**P7.2** The industry keeps the check apart from the measurement. Chromium runs `telemetry_perf_unittests` as "functional tests that do not depend on performance" in the commit queue, and the timed runs after the merge ([run_telemetry_tests.md](https://chromium.googlesource.com/catapult/+/refs/heads/122_6261/telemetry/docs/run_telemetry_tests.md), acc.). AndroidX runs each benchmark one loop in a PR with `dryRunMode` and detects regressions on the history ([Android](https://developer.android.com/studio/profile/benchmarking-in-ci), acc.).

**P7.3** Instruction counts repeat to 7 or more significant digits, and wall time to about 1 ([SQLite](https://sqlite.org/cpu.html), updated 2026-01-12). On rustc, the instruction noise was mostly ±0.2%, and the wall noise reached ±9% ([Rust internals](https://internals.rust-lang.org/t/what-is-perf-rust-lang-org-measuring-and-why-is-instructions-u-the-default/9815), 2019-04-14).

**P7.4** On macOS arm64, Valgrind has no working upstream support ([valgrind-macos](https://github.com/LouisBrunner/valgrind-macos)). The hardware counters are only in the private `kperf.framework`, which needs root ([darwin-kperf](https://docs.rs/darwin-kperf)). CodSpeed supports only wall time for Go ([CodSpeed Go](https://codspeed.io/docs/benchmarks/go), acc.).
*Implication:* on this host, the deterministic proxies are allocations, operation counts and virtual time.

**P7.5** Perfetto tests its trace processor with diff tests: a known trace, a query, and an expected output file ([Perfetto testing](https://perfetto.dev/docs/contributing/testing), acc.). The OpenTelemetry Go `tracetest` package records spans in memory for structural asserts ([tracetest v1.47.0](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/trace/tracetest), 2026-10-02).

**P7.6** Chronicle records each non-deterministic boundary and replays a chosen subset ("cut-point replay"). Cut-point tests killed 51 of 192 mutants, and a baseline that stubs every boundary killed 0 ([Chronicle](https://www.alphaxiv.org/abs/2609.20625), 2026-09-17). Docker cagent normalizes the tool call ids before it matches a recording ([cagent](https://www.docker.com/blog/deterministic-ai-testing-with-session-recording-in-cagent/), 2026-01-06).
*Implication:* a static journey test replays recorded spans, runs the real analyzer, and proves that an injected delay turns a test red.

**P7.7** Async wait (45%), concurrency (20%) and test order (12%) are the top root causes of flaky tests. The study is Luo and others, FSE 2014 ([as cited](https://arxiv.org/pdf/1907.01466)). About 1.5% of the test runs at Google gave a flaky result ([Testing Blog](https://testing.googleblog.com/2016/05/), 2016-05).

## 8. Latency coverage of each exported API

**P8.1** The Go source tree (not this repository) has cost contracts for single functions. Its test TestIntendedInlining fails if a listed function is not inlined. The `strconv` test TestCountMallocs fails when `AllocsPerRun` exceeds a budget. The `sort` test TestAdversary fails above `n·lg(n)·4` comparisons ([inl_test.go](https://raw.githubusercontent.com/golang/go/master/src/cmd/compile/internal/test/inl_test.go); [strconv_test.go](https://go.googlesource.com/go/+/refs/heads/master/src/strconv/strconv_test.go); [sort_test.go](https://go.googlesource.com/go/+/refs/heads/master/src/sort/sort_test.go); all acc.).
*Implication:* a static latency test of one API can count allocations or operations and fail on a budget.

**P8.2** No tool reports "an exported API with no benchmark". A golang-nuts prototype checks if tests call each export ([golang-nuts](https://groups.google.com/g/golang-nuts/c/qYc4HAuwMtA/m/Kujyd-F2BAAJ)). The API benchmarking score of Laaber and Leitner is the share of injected slowdowns in public APIs that a suite detects. It was 10% to 100% (MSR 2018, [Chalmers](https://research.chalmers.se/en/publication/?id=501018)).

**P8.3** Performance suites cover little. JMH suites reach 8.8% of methods on average (Imran and others, EASE 2024, [PDF](https://riccardorubei.github.io/files/C_2024_2.pdf)). Go microbenchmarks reach about 40% of the functions that an application benchmark calls (Grambow and others, [PeerJ CS 7:e548](https://peerj.com/articles/cs-548), 2021-05-28).

**P8.4** .NET has tens of thousands of public methods. "If we had 1 benchmark for every public method, it would take two and a half days to run the benchmarks" ([.NET guidelines](https://github.com/dotnet/performance/blob/main/docs/microbenchmark-design-guidelines.md), acc.).
*Implication:* a timed statistical run for each of 4,777 APIs is not affordable. A deterministic run of one call for each API is.

**P8.5** A local probe on 2026-12-02 ran `go test -run='^$' -bench=. -benchtime=1x -coverprofile=…` and then `go tool cover -func`. The function with a benchmark showed 100.0%, and the function with none showed 0.0%. `testing.Benchmark` inside a test took 2.20 s at the default 1 s benchtime.
*Implication:* the coverage profile proves that a measurement executed an API. A full benchmark inside the normal tests is too slow for each API.

**P8.5a (synthesis)** One timed run of the 4,777 APIs of F3.1 takes 4,777 × 2.2 s = 2.9 h in series at the default benchtime. At the .NET average of 6 s for each benchmark (P8.4), it takes 8.0 h.

**P8.6** At a 2.66% coefficient of variation, a 2% wall gate gives a 45% chance of a false positive ([CodSpeed](https://codspeed.io/blog/benchmarks-in-ci-without-noise), 2025-07-30). With k independent gates, each with a false-positive rate p, the chance of at least one false red is 1 − (1 − p)^k. For k = 4,777 (the AST count of F3.1) and p = 0.01%, it is 38.0% (synthesis).
*Implication:* the L1 gate uses values with a false-positive rate of zero: counts and virtual time.

**P8.7** A Microsoft front-end team gave "Every API call … a fixed 2000 ms latency" through a mock server, so the page time isolates the code under test. The suite caught two serial API calls that "could have raised load time by up to 50%" ([Microsoft](https://devblogs.microsoft.com/premier-developer/performance-regression-tests-at-microsoft-security/), 2022-05-24).
*Implication:* an operation count such as LLM calls or subprocess runs catches a new serial call with no clock.

**P8.8** Kubernetes sets a latency target for each pair of resource and verb: P99 ≤ 1 s for each mutating call ([api_call_latency.md](https://raw.githubusercontent.com/kubernetes/community/master/sig-scalability/slos/api_call_latency.md), acc.). Redis gives each command a `complexity` field and a `fast` flag ([ZADD](https://redis.io/docs/latest/commands/zadd/), acc.).

## 9. The measured delta of one change

**P9.1** The same machine and a random order matter. Tests and controls on one cloud instance, in a random order, detected slowdowns of 10% or less with high confidence ([Laaber and others](https://research.chalmers.se/publication/511491), 2019). Randomized Multiple Interleaved Trials randomize the order in each round ([ICPE 2017](https://research.spec.org/icpe_proceedings/2017/proceedings/p287.pdf), search summary).

**P9.2** Meta ServiceLab runs A/A tests (the same code two times) to measure the false-positive rate. It runs A/B tests with injected regressions to measure the false-negative rate. Of its flagged changes, 57% were true, 15% false and 28% unknown ([OSDI 2024](https://usenix.org/system/files/osdi24-chow.pdf)).
*Implication:* a measured delta needs a noise floor that an A/A comparison gives.

**P9.3** The Anthropic cookbook alternates the variants and takes medians, with a bootstrap test at p < 0.05. OpenAI says: "Replay the same conversations before and after each change" ([OpenAI latency guide](https://developers.openai.com/api/docs/guides/latency-optimization), acc.).

**P9.4** "Choose and publish a methodology before looking at the data." "Optional stopping of experiments increases the risk of false positives" ([Abseil tip #88](https://abseil.io/fast/88), 2024-11-07).

**P9.5** MongoDB replaced fixed thresholds with change-point detection, which "dramatically dropped our false positive rate" ([arXiv 2003.00584](https://arxiv.org/abs/2003.00584), 2020). The earlier dossier holds this source as G1.

**P9.6 (synthesis)** A measured change has one of three results against its baseline: DIFFERENT, SAME (no effect) or UNKNOWN (more waves needed). A change with no wave data has no result. M7 calls this "not measured".

## 10. Critical user journeys

**P10.1** "A critical user journey is a sequence of tasks that is a core part of a given user's experience" ([SRE Workbook ch. 2](https://sre.google/workbook/implementing-slos/), 2018). A dependency on the path needs a target at least as high as the target of the journey.

**P10.2** Google models each journey as steps. Each step has a start condition and success or failure conditions, and each step maps to the services it uses. An end-to-end measure "measures its SLIs per user interaction" and joins the request with the final result ([Product-Focused Reliability for SRE](https://sre.google/resources/practices-and-processes/product-focused-reliability-for-sre/), 2023 or later).
*Implication:* the journey "filed to landed" ends at the landing on the local main, not at a ship verdict.

**P10.3** Android code marks each journey with `begin`, `end` and `cancel`. `InteractionJankMonitor` cancels a journey after 2 s, and `LatencyTracker` drops an action after 15 s ([InteractionJankMonitor.java](https://android.googlesource.com/platform/frameworks/base/+/main/core/java/com/android/internal/jank/InteractionJankMonitor.java); [LatencyTracker.java](https://android.googlesource.com/platform/frameworks/base/+/main/core/java/com/android/internal/util/LatencyTracker.java)). Perfetto computes the metric of each journey from the markers in the trace ([android_jank_cuj](https://flutter.googlesource.com/third_party/perfetto/+/7bde364c1f56651e6b95000e007ae7fb85424c26)).
*Implication:* the marker contract "each begin has an end or a cancel with a reason" is a static test.

**P10.4** "It's better not to cover non-critical operations with an SLO than to dilute what you really care about" ([CRE life lessons](https://cloud.google.com/blog/products/gcp/building-good-slos-cre-life-lessons/), 2017-10). The Google Cloud guide orders the journeys by impact and sets each target from historical trends ([guide](https://cloud.google.com/blog/products/management-tools/practical-guide-to-setting-slos?hl=en), 2020-07-11).

## 11. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| The CRISP walk on a span tree (P4.2) | Adopt | It is the common algorithm of CRISP, Jaeger and Grafana, and it is a pure function. |
| Exclusive time and slack on the critical path (P4.3, P4.7, P4.8) | Adopt | A gain off the path gives nothing. |
| Pruning of async children (P4.4) | Adopt | Background work does not hold a phase. |
| Lock wait counts only on the critical path (P4.10) | Adopt | Total idle time misleads. |
| Ursa budget split (P5.2) | Adopt | It is valid for any distribution and is checkable arithmetic. |
| Sample count with each percentile (P5.7, P5.8) | Adopt | A percentile with no n cannot be judged. |
| Three verdicts and a fixed reference (P5.10, P5.12) | Adopt | One threshold on one run gives false reds and drift. |
| Wall-time gate on each API (P8.6) | Reject | With about 4,800 gates, false reds are near certain. |
| Counts, allocations and virtual time on each API (P8.1, P8.7) | Adopt | They are exact on this host (F3.6). |
| Instruction counts (P7.3) | Reject for now | This host has no supported counter (P7.4). |
| synctest | Adopt later | It needs the `go` directive at 1.25 or later (F3.8). |
| An OpenTelemetry SDK and a trace backend | Reject | It adds a dependency and a service, and agy has no exporter (P6.5). |
| Hedged LLM requests (P5.3) | Reject | They duplicate spend. The operator allows no new spend before data. |
| Interleaved A/B and A/A comparisons (P9.1, P9.2) | Adopt | They isolate one change on a shared host. |
| Marker contract for each journey (P10.3) | Adopt | A missing end is a structural failure. |

## 12. Refinements to adopt

- **R1** Model each timed unit as a span with an id, a parent, a layer, a class and a mode. Source: F2.11, P4.4.
- **R2** Calculate the critical path of each layer with the CRISP walk, from the paths of the layer below. Source: P4.2, P4.6.
- **R3** Report wall, self and exclusive time, work and wait, and serial and parallel parts, with the residual that no child covers. Source: F1.3, P4.3, P5.4.
- **R4** Count lock wait toward a regression only where it lies on the critical path, and report the total next to it. Source: P4.10, F1.7.
- **R5** Keep two tracks: Track S gates with deterministic values, and Track M measures wall time with statistics. Source: F3.6, P7.1, P7.2, ADR-0144.
- **R6** Give each exported API a latency test that counts allocations, operations and virtual time. Run it in a non-race pass that keeps the record of a passing test. Source: F3.5, F3.6, F3.9, P8.1, P8.6.
- **R7** Gate latency coverage as `apicover` gates test coverage, with four classes: uncovered, false-green, unbudgeted and over budget. Source: F3.4, F3.5, P8.5.
- **R8** Report a percentile only with its n and its interval, and pool waves until n reaches the table of P5.8. Source: P5.7, P5.8, F1.1.
- **R9** Give Track M verdicts as SAME, DIFFERENT or UNKNOWN, against a fixed reference and a rolling window. Source: P5.10, P5.12, P9.2.
- **R10** Lower a ratchet only on a DIFFERENT gain, and raise it only through an operator change with a written reason. Source: F3.5, P5.12, P5.13.
- **R11** Define TTFT, TTLT and tokens for each lane driver. Name the source of each value with a timing contract, and keep retries out of the window. No lane driver has such a source today. Source: F2.2, F2.3, F2.3a, P6.1, P6.4, P6.5.
- **R12** Test from the journey down with recorded spans, a marker contract, golden diff tests and a mutation proof. Source: F2.14, P7.5, P7.6, P10.3.
- **R13** Measure one change for each wave, or interleave A/B by configuration data, and write each result to a ledger. A change with no data is "not measured". Source: P9.1, P9.2, P9.6, F2.15.
- **R14** Start the journey at the filed time and end it at the landing, and keep FAIL cycles in the data. Source: F2.10, P6.8, P10.2.
- **R15** Instrument first the largest time with no record: ship, then build host and build model, then audit host. Source: F1.1, F1.2, F2.6.

## 13. Limits

- The runtime hub kept 290 run dirs at the time of the research pass on 2026-12-02. The wave record of wave 194 says "21 of 40 cycles shipped", and the verb counted 34 of its cycles. A later listing on 2026-12-02 showed a run dir for each number from 2687 to 2741, except 2701 and 2722. So the counted cycles of waves 194 and 195 still have their files. gc has no pin for a run dir (`go/internal/gc/discover.go:42-66`), so the reference samples need a keeper (spec section 2). The verb warns that it skipped 118 outcomes with no dispatch signal.
- The counts of F2.4, F2.5 and F3.1 to F3.3 come from the research pass of 2026-12-02. They are reads of the runtime hub and of the tree. A later slice turns each into a verb or a test.
- Several outside claims are search summaries only. The text marks them. The full texts of RMIT, Duet and the Luo study were not read.
- The meaning of the time stamp of a transcript message (start of the message or time of the write) is not verified. The `ts` of `llm-turns.ndjson` comes from it (F2.3a). Slice S6 must prove it with a timing contract before it uses it as a source.
- The doc drift of F2.16 is recorded in this dossier only. It still needs an issue record and a fix of `phase-timing-and-diagnostics.md`.
- The p90 of one lane and the 41% of F1.9 assume independent lanes. The lanes share one host and its locks, so the real chance is likely higher.

## 14. Sources

| Topic | Source | Date |
|---|---|---|
| Critical path | [CRISP, USENIX ATC'22](https://www.usenix.org/conference/atc22/presentation/zhang-zhizhou); [PDF](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf); [Uber blog](https://www.uber.com/en-IL/blog/crisp-critical-path-analysis-for-microservice-architectures) | 2022-07; 2021-11-18 |
| Critical path | [Jaeger UI CriticalPath](https://github.com/jaegertracing/jaeger-ui/tree/main/packages/jaeger-ui/src/components/TracePage/CriticalPath); [Jaeger docs](https://www.jaegertracing.io/docs/latest/frontend-ui/) | 2023-09-04; 2026-11-06 |
| Critical path | [Yandex Monium](https://yandex.cloud/en/docs/monium/traces/operations/critical-path) | 2026-08-19 |
| Critical path | [The Mystery Machine](https://www.usenix.org/conference/osdi14/technical-sessions/presentation/chow); [summary](https://blog.acolyer.org/?p=1205) | 2014-08; 2015-10-07 |
| Critical path | [Dapper](https://research.google.com/archive/papers/dapper-2010-1.pdf) | 2010 |
| Critical path | [Buck2 log](https://buck2.build/docs/users/commands/log); [Soong critical_path.go](https://android.googlesource.com/platform/build/soong/+/16c2b8c3d/ui/status/critical_path.go); [Bazel profile](https://bazel.build/advanced/performance/json-trace-profile); [Datadog CI](https://docs.datadoghq.com/continuous_integration/guides/identify_highest_impact_jobs_with_critical_path/) | acc. |
| Locks and threads | [Chen and Stenström, SC 2012](https://research.chalmers.se/publication/?id=177392); [Perfetto critical path](https://flutter.googlesource.com/third_party/perfetto/+/993282030a3b872f281e5077e976372441df4442%5E%21) | 2012; 2024-03-27 |
| Work and span | [OpenCilk](https://www.opencilk.org/doc/tutorials/opencilk-concepts/); [Coz](https://arxiv.org/pdf/1608.03676); [Coz ;login:](https://www.usenix.org/publications/login/summer2016/curtsinger) | acc.; 2015; 2016 |
| Percentiles and targets | [SRE book ch. 4](https://sre.google/sre-book/service-level-objectives/); [ch. 6](https://sre.google/sre-book/monitoring-distributed-systems/); [ch. 22](https://sre.google/sre-book/addressing-cascading-failures/); [Workbook ch. 2](https://sre.google/workbook/implementing-slos/) | 2016; 2018 |
| Budgets | [Ursa](https://arxiv.org/pdf/2401.02920); [The Tail at Scale](https://research.google/pubs/pub40801/); [optimize-lcp](https://web.dev/articles/optimize-lcp); [RAIL](https://web.dev/articles/rail); [gRPC deadlines](https://grpc.io/docs/guides/deadlines/) | 2024; 2013-02; 2025-03-31; acc.; 2025-07-07 |
| Executable budgets | [Bazel test sizes](https://bazel.build/reference/test-encyclopedia); [k6](https://grafana.com/docs/k6/latest/using-k6/thresholds/); [Tracetest](https://raw.githubusercontent.com/kubeshop/tracetest/main/README.md); [Lighthouse CI](https://github.com/GoogleChrome/lighthouse-ci/blob/main/docs/configuration.md) | acc. |
| Sample counts | [IETF draft](https://datatracker.ietf.org/doc/html/draft-gaikwad-llm-benchmarking-terminology-01); [STAT 415](https://online.stat.psu.edu/stat415/book/export/html/835) | 2026-08-09; acc. |
| Verdicts and ratchets | [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat); [Pinpoint compare.py](https://chromium.googlesource.com/catapult/+/HEAD/dashboard/dashboard/pinpoint/models/compare/compare.py); [Perfherder study](https://arxiv.org/html/2503.16332v1); [Mozilla policy](https://www.mozilla.org/about/governance/policies/regressions/); [Betterer](https://phenomnomnominal.github.io/betterer/docs/results-file); [Go dashboard](https://go.dev/wiki/PerformanceMonitoring) | acc.; 2025-03-20 |
| Regression process | [Chromium sheriffing](https://chromium.googlesource.com/chromium/src/+/a753229/docs/speed/perf_regression_sheriffing.md); [addressing regressions](https://chromium.googlesource.com/chromium/src/+/main/docs/speed/addressing_performance_regressions.md); [binary-size trybot](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/speed/binary_size/android_binary_size_trybot.md) | acc. |
| LLM call | [NVIDIA](https://developer.nvidia.com/blog/llm-benchmarking-fundamental-concepts); [vLLM](https://docs.vllm.ai/en/v0.13.0/api/vllm/benchmarks/serve/); [Azure](https://learn.microsoft.com/en-us/azure/foundry/openai/how-to/latency); [Anyscale](https://anyscale.com/blog/reproducible-performance-metrics-for-llm-inference) | 2025-04-02; v0.13.0; 2026-05-14; 2023-11-01 |
| LLM call | [Anthropic cookbook](https://platform.claude.com/cookbook/latency-optimization-latency-optimization); [prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching); [caching blog](https://claude.com/blog/prompt-caching); [OpenAI guide](https://developers.openai.com/api/docs/guides/latency-optimization) | 2026-11-02; acc.; 2025-08-14; acc. |
| CLI telemetry | [Claude Code](https://code.claude.com/docs/en/monitoring-usage); [Codex](https://learn.chatgpt.com/docs/config-file/config-advanced); [agy headless](https://antigravity.google/docs/cli/headless); [SigNoz on agy](https://signoz.io/docs/antigravity-cli-monitoring/); [TraceLab](https://syfi.cs.washington.edu/blog/2026-06-25-tracelab/) | acc.; 2026-06-25 |
| Measurement errors | [Gil Tene, QCon SF 2015](https://videog.infoq.com/downloads/pdfdownloads/presentations/QConSF2015-GilTene-HowNOTtomeasureLatency.pdf) | 2015 (search summary) |
| Static tests | [Go blog, Testing Time](https://go.dev/blog/testing-time); [synctest](https://pkg.go.dev/testing/synctest); [Chromium telemetry tests](https://chromium.googlesource.com/catapult/+/refs/heads/122_6261/telemetry/docs/run_telemetry_tests.md); [Android benchmarks in CI](https://developer.android.com/studio/profile/benchmarking-in-ci) | 2025-08-26; acc. |
| Deterministic cost | [SQLite](https://sqlite.org/cpu.html); [Rust internals](https://internals.rust-lang.org/t/what-is-perf-rust-lang-org-measuring-and-why-is-instructions-u-the-default/9815); [valgrind-macos](https://github.com/LouisBrunner/valgrind-macos); [darwin-kperf](https://docs.rs/darwin-kperf); [CodSpeed Go](https://codspeed.io/docs/benchmarks/go) | 2026-01-12; 2019-04-14; acc. |
| Golden and replay tests | [Perfetto testing](https://perfetto.dev/docs/contributing/testing); [OTel tracetest](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/trace/tracetest); [Chronicle](https://www.alphaxiv.org/abs/2609.20625); [cagent](https://www.docker.com/blog/deterministic-ai-testing-with-session-recording-in-cagent/) | acc.; 2026-10-02; 2026-09-17; 2026-01-06 |
| Flaky tests | [arXiv 1907.01466](https://arxiv.org/pdf/1907.01466); [Testing Blog](https://testing.googleblog.com/2016/05/) | 2019; 2016-05 |
| Per-API contracts | [inl_test.go](https://raw.githubusercontent.com/golang/go/master/src/cmd/compile/internal/test/inl_test.go); [strconv_test.go](https://go.googlesource.com/go/+/refs/heads/master/src/strconv/strconv_test.go); [sort_test.go](https://go.googlesource.com/go/+/refs/heads/master/src/sort/sort_test.go); [Kubernetes SLO](https://raw.githubusercontent.com/kubernetes/community/master/sig-scalability/slos/api_call_latency.md); [Redis ZADD](https://redis.io/docs/latest/commands/zadd/) | acc. |
| Benchmark coverage | [golang-nuts](https://groups.google.com/g/golang-nuts/c/qYc4HAuwMtA/m/Kujyd-F2BAAJ); [Laaber and Leitner, MSR 2018](https://research.chalmers.se/en/publication/?id=501018); [Imran and others, EASE 2024](https://riccardorubei.github.io/files/C_2024_2.pdf); [Grambow and others](https://peerj.com/articles/cs-548); [.NET guidelines](https://github.com/dotnet/performance/blob/main/docs/microbenchmark-design-guidelines.md) | 2018; 2024-06-18; 2021-05-28; acc. |
| Noise | [CodSpeed noise](https://codspeed.io/blog/benchmarks-in-ci-without-noise); [Microsoft Security](https://devblogs.microsoft.com/premier-developer/performance-regression-tests-at-microsoft-security/); [Laaber and others, EMSE 2019](https://research.chalmers.se/publication/511491) | 2025-07-30; 2022-05-24; 2019 |
| One change | [ServiceLab, OSDI 2024](https://usenix.org/system/files/osdi24-chow.pdf); [RMIT, ICPE 2017](https://research.spec.org/icpe_proceedings/2017/proceedings/p287.pdf); [Abseil tip #88](https://abseil.io/fast/88); [MongoDB change points](https://arxiv.org/abs/2003.00584) | 2024-07; 2017; 2024-11-07; 2020 |
| Journeys | [Product-Focused Reliability](https://sre.google/resources/practices-and-processes/product-focused-reliability-for-sre/); [Google Cloud guide](https://cloud.google.com/blog/products/management-tools/practical-guide-to-setting-slos?hl=en); [CRE life lessons](https://cloud.google.com/blog/products/gcp/building-good-slos-cre-life-lessons/) | 2023 or later; 2020-07-11; 2017-10 |
| Journey markers | [InteractionJankMonitor.java](https://android.googlesource.com/platform/frameworks/base/+/main/core/java/com/android/internal/jank/InteractionJankMonitor.java); [LatencyTracker.java](https://android.googlesource.com/platform/frameworks/base/+/main/core/java/com/android/internal/util/LatencyTracker.java); [Perfetto android_jank_cuj](https://flutter.googlesource.com/third_party/perfetto/+/7bde364c1f56651e6b95000e007ae7fb85424c26) | acc. |
| Local | `evolve wave latency --wave 194`, `--wave 195` and `--cycles 2710-2710` on the runtime hub | 2026-12-02 |
| Local | [ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md), [ci-telemetry-and-critical-path](../architecture/ci-telemetry-and-critical-path.md), [model-attempt-telemetry](../architecture/model-attempt-telemetry.md) | 2026-10-20 to 2026-11 |
