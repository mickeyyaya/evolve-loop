# Throughput T4d: a retry cycle starts from the prior diff, and the spend limit defers and re-plans

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T4d (sections 5, 6.1, 6.2, 7 and 8). Research: `docs/research/pipeline-throughput-10x-2026-11.md`, findings F4.3, P4.4 and P4.6 and requirement R10. Both files are in PR #1967 and are not on `main` yet.
>
> ADR: [ADR-0158](adr/0158-a-repair-round-runs-only-for-a-finding-the-lane-can-fix-and-the-auditor-applies-a-small-prescribed-fix.md) owns the spend limit. Slice 3 of this spec changes its decision 16 and needs an amendment first (T4d-Q2). The rules of each stage key are in [the shadow-stage contract](shadow-stage-contract.md). The continuation binding is in [internal-continuation](packages/internal-continuation.md) and [the adoption boundary](continuation-adoption-boundary.md).
>
> Sibling specs, not on `main` on 2026-12-01: T0 at `docs/architecture/throughput-t0.md`, T4a at `docs/architecture/throughput-t4a.md`, T3b at `docs/architecture/throughput-t3b.md` and T2b at `docs/architecture/throughput-t2b.md`. T4b, T3c and T4c have no spec that passed review.
>
> Local substrate: ADR-0177 at `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`. On 2026-12-01, it is staged in the worktree of the branch `cl/local-first-integration`, and its status is Proposed. Section 6 gives what it changes for T4d.
>
> **Status:** proposed, 2026-12-01. **Item:** `throughput-t4d-repair-prior-diff-spend-gate`.

**Terms used throughout:**

- **Repair round:** inside one cycle, the tdd or build round after an audit FAIL. It runs in the worktree of the cycle.
- **Retry cycle:** a later cycle of the same item, after a cycle of that item that did not ship.
- **Snapshot:** the commit that `snapshotPreservedWorktree` makes of the worktree of a failed cycle (`go/internal/core/continuation_stamp.go:21-45`).
- **Binding:** the continuation record of a snapshot: the manifest in the workspace and the registry entry for each item id (`continuation_stamp.go:70-98`).
- **Prior diff:** the diff from the base of a snapshot to the snapshot.
- **Seed:** the retry cycle starts its worktree from the snapshot and merges `main` into it. Today only a clean snapshot seeds.
- **Overlay:** the retry cycle starts from `main`. It gets the prior diff as a patch file and as an optional section of its build prompt. The pipeline never applies the patch.
- **Over:** the first phase boundary where the spend of a cycle passes a limit.
- **Stop point:** the first boundary, at or after the over, with a FAIL verdict and a legal edge to retro. That is a failed audit. Enforce stops the cycle here today.
- **False stop:** a `would_stop` on a cycle that then shipped with PASS ([shadow-stage contract](shadow-stage-contract.md), terms).
- **Defer:** the end of a cycle at the stop point. The cycle keeps its binding, writes its summary and releases its item to the lane queue.
- **Summary:** `continuation-summary.json`, a record that code writes for the retry cycle. No model writes it.
- **Stage chain:** the hash-chained shadow evidence that `evolve stage verify` reads.
- **Full wave:** a wave whose first cycle ran with the code and the value under test.

Ids F<n>, D<n>, AT<n> and T4d-Q<n> belong to this file. An id from the plan, the research or a sibling spec has its source name before it, as in "plan Q1" or "plan D9".

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Dependencies and the local substrate](#6-dependencies-and-the-local-substrate)
7. [The shadow and the enforce bar](#7-the-shadow-and-the-enforce-bar)
8. [Rollback](#8-rollback)
9. [Acceptance tests, red first](#9-acceptance-tests-red-first)
10. [Build slices](#10-build-slices)
11. [Limits](#11-limits)
12. [Open questions](#12-open-questions)

## 1. Request

The operator approved the 10x plan on 2026-11-30. The plan states T4d in one line: "A repair round starts from the prior diff. The spend limit defers and re-plans" (plan, section 6.1). Plan decision D9 gives the rule: "The spend limit enforces only after shadow evidence. A stopped cycle defers and re-plans with a summary. A repair round carries the prior diff."

The item adds the fix: "When the spend limit stops a cycle, the cycle defers and re-plans with a summary. It never restarts cold." It also names the evidence: "The current shadow stopped cycles 2707 and 2709, and both shipped (after 1,149 and 1,063 lane-minutes)." The last table of section 12 maps each acceptance line of the item to its test.

The research gives the reason (P4.6): "A restart that offered the interrupted diff as an optional overlay raised resolution from 66.6% to 71.8%. A cold restart reached 66.8%." It also gives the risk (P4.4): "Uninterrupted continuation beat learned restart policies in 216 of 224 budget settings."

## 2. Goals

| Goal | Measure | Target | Today |
|---|---|---|---|
| G1. A retry cycle starts from the prior diff | retry cycles that get no prior diff for a cause other than "the snapshot landed" | 0 | 26 prior diffs dropped for a conflict with `main`, in the logs of cycles 2076 to 2741 (F3) |
| G2. The spend shadow records the stop that enforce makes | `would_stop` records on the stage chain at the stop point | one record for each stop point | 0 records: `evolve stage verify` gives `empty-chain` (F8). The signal marks the over, not the stop point (F6, F7). |
| G3. A spend stop never restarts cold and never routes the item to the console | spend stops that seal `handed-off`; spend stops that keep no prior diff | 0 at `enforce` | each enforce stop seals `handed-off` and routes the item to the console (F10) |
| G4. A retry cycle gets a summary of the cycle before it | retry cycles with a seed or an overlay whose build context holds the summary | each one | none: the context holds only the audit findings, and only after a seed (F5) |
| G5. The limit enforces only on evidence | false stops on the stage chain in two full waves | 0 (ADR-0158 decision 26) | 4 of 7 stop points in wave 194 shipped (F7) |

The order is G2, G3, G4, G1, G5. G2 comes first because each later decision about the limit needs a correct shadow. G1 does not need the spend limit, but its first part is larger than the shadow fix.

## 3. The problem, with measured evidence

Each finding has its source. "Synthesis" marks our inference. The counts come from commands that this spec ran on 2026-12-01 over local records. These records are the run directories, the wave logs, the stage chain and the code. No GitHub CI result is evidence in this file (ADR-0177).

### 3.1 The repair round and the retry cycle

**F1** A repair round already starts from the prior diff. A cycle provisions its worktree one time (`go/internal/core/cyclerun.go:288`, `:301`). The only other writes of `cs.ActiveWorktree` are the teardown (`cyclerun.go:345`) and the seed of an adoption (`continuation_stamp.go:239`). A `grep` of 2026-12-01 found no other write. The build prompt of a repair round says "You are rebuilding in the SAME cycle" (`go/internal/phases/build/build.go:80`).

*Implication:* the gap of T4d is the retry cycle, not the repair round. A test of the repair round is a guard (AT7).

**F2** A failed cycle stamps a binding only when its snapshot is clean against `main` (`continuation_stamp.go:56-64`, called from `cyclerun.go:208-211`). After triage, a retry cycle of the same item looks for a binding. If the snapshot is still clean, the cycle seeds from it and merges `main` (`continuation_stamp.go:210-259`, `continuation_baseadvance.go:12-30`). If the snapshot conflicts, the cycle keeps its fresh worktree and releases the binding (`continuation_stamp.go:222-227`, `:310-327`).

*Implication:* a conflict drops the whole prior diff. The retry cycle starts cold.

**F3** The 70 loop logs under `.evolve/logs/` cover cycles 2076 to 2741. They hold these continuation lines, each counted one time for each cycle:

| Event | Count |
|---|---|
| A snapshot stamped for resumption | 129 |
| A retry cycle adopted a snapshot (seed) | 86 |
| A retry cycle rejected a snapshot. Each of the 21 reasons is "the snapshot conflicts with main". | 21 |
| A snapshot not stamped: already landed (`verdict=0`) | 14 |
| A snapshot not stamped: conflict (`verdict=2`) | 5 |
| A snapshot that failed | 1 |

*Implication:* 26 prior diffs (21 plus 5) were dropped because of a conflict only. G1 counts them.

**F4** The run directories hold cycles 2434 to 2741, and 288 of them have a lane scope. A cycle is a retry cycle when an earlier cycle in the directories has the same item id. A seed is a line "cycle N ADOPTED continuation" in the logs of F3.

| Class | Cycles | Shipped | Share |
|---|---|---|---|
| First cycle of an item in the directories | 238 | 155 | 65% |
| Retry cycle with a seed | 34 | 27 | 79% |
| Retry cycle with no seed | 16 | 10 | 63% |

Seven of the 16 cold retry cycles rejected a snapshot for a conflict: 2623, 2634, 2663, 2664, 2669, 2676 and 2706. The 28 seeded cycles that shipped took a median of 152 minutes from their first signal to `ship verdict=PASS`. The 164 other cycles that shipped took a median of 134 minutes.

*Implication:* a seed goes with a higher ship rate, in a small sample that a test cannot prove causal. A seed does not make the retry cycle shorter. Synthesis.

**F5** A retry cycle gets the audit findings of the cycle before it only after a seed or a settle (`continuation_stamp.go:261-295`). The build prompt reads them as `continuation_findings` (`build.go:71-73`). After a rejection, the retry cycle gets no findings and no diff. No signal records a seed or a rejection: both are lines of stderr (`continuation_stamp.go:223`, `:257`). The signals of cycles 2733 and 2739, two seeded cycles, hold no continuation code.

*Implication:* a retry cycle after a conflict has no record of the work before it. A seed and an overlay need a signal so that G1 has a measure.

### 3.2 The spend limit

**F6** `checkCycleSpend` runs at the end of each phase boundary (`go/internal/core/cyclerun_record.go:145`). It reads `llm-calls.ndjson` and the audit rounds of the cycle state (`cycle_spend_limit.go:27-31`, `go/internal/cyclespend/spend.go:30-50`). At `enforce`, it stops only when the last verdict is FAIL and the state machine allows retro (`cycle_spend_limit.go:39`). The package note says that this is a failed audit (`docs/architecture/packages/internal-cyclespend.md:25`). At `shadow`, `Judge` returns `would_stop`, so the stop case never matches. The code then emits one `would_stop` at the first over (`cycle_spend_limit.go:32-50`).

*Implication:* the shadow marks the over, not the stop point. The shadow and enforce do not run one decision, which rule S2 of the shadow-stage contract asks for.

**F7** A replay of the run directories reads the first `CYCLE_SPEND_LIMIT` signal of each cycle. It joins that signal with the first `audit verdict=FAIL` at or after it, and with `ship verdict=PASS` in the same cycle. Each of the 87 cycles has `stage=shadow` and `decision=would_stop`. Cycle 2669 failed in the debugger phase after its over, and the debugger has no edge to retro. So 2669 has no stop point.

| Window | Overs (`would_stop` today) | Overs that shipped | Stop points | Stop points that shipped |
|---|---|---|---|---|
| Cycles 2435 to 2739 | 87 | 62 | 26 | 12 |
| Wave 194 (cycles 2687 to 2721) | 11 | 5 | 7 | 4 (2688, 2707, 2709, 2720) |
| Wave 195 (cycles 2711 and 2723 to 2741) | 5 | 3 | 1 | 0 |

`evolve wave status --json` of 2026-12-01 gives the same over counts for waves 194 and 195: `spend_limit_would_stops` 11 and 5, and `false_stops` 5 and 3. Three readers count a cycle by its last `CYCLE_SPEND_LIMIT` decision: `go/internal/pipelinerates/cycles.go:180-182`, `go/internal/wave/facts.go:292-293` and `go/internal/wavemeasure/cost.go:95-110`. The wave reader gives its value to the wavemeasure reader (`go/internal/wave/measure.go:56`).

*Implication:* the reports count 11 `would_stop` decisions for wave 194, but enforce stops 7 cycles. They count 5 false stops, but enforce stops 4 cycles that shipped. The research F4.3 count of 11 is the over count.

**F8** `evolve stage verify workflow.cycle_spend.stage --json` on the runtime chain gives `"error":"empty-chain"` and 0 decisions. For `workflow.retry_ladder.stage`, the same verb gives a chain digest and records of earlier decision versions. The retry ladder writes its decision to the chain with a `would_stop` field (`go/internal/core/retry_ladder.go:274`, `:283-287`). The seal of each cycle records if the cycle shipped (`go/internal/core/stage_evidence.go:83`). The default scorer counts a false stop from those two facts (`go/internal/stageevidence/score.go:165-176`).

*Implication:* the machine for the bar of D9 exists. The spend shadow does not feed it.

**F9** The LLM minutes at the stop point do not separate the two outcomes. The method sums `duration_ms` of each call of `llm-calls.ndjson` that ended at or before the stop point.

| Stop points of F7 | Count | LLM minutes at the stop point |
|---|---|---|
| The cycle then shipped | 12 | 40 to 170 |
| The cycle did not ship | 14 | 15 to 204 |

*Implication:* on this sample, no value of `max_llm_minutes` stops only cycles that do not ship. P4.4 gives the same result for mid-run monitors: an AUC of about 0.50 to 0.62. Synthesis: the limit bounds the waste of a cycle, and it does not predict the outcome.

**F10** At `enforce`, the stop seals the cycle `handed-off` (`cycle_spend_limit.go:40-44`, `go/internal/core/repair_handoff.go:123-141`). The seal adds a `HANDOFF_ROUTE` diagnostic (`repair_handoff.go:137`). That code has the disposition `RouteConsole` (`go/internal/cyclestate/result.go:109-112`), and the failure outcome routes the item to the console (`go/internal/cycleoutcome/cycleoutcome.go:97-121`). The sequential loop does not count it as a FAIL (`go/cmd/evolve/cmd_loop_sequential_outcome.go:13-17`). ADR-0158 decision 16 says: "At the limit, the cycle stops and hands off".

*Implication:* enforce takes the item out of the lane queue. That is not "defer and re-plan". A change needs an amendment of ADR-0158 (T4d-Q2).

**F11** The 12 stop points that shipped took 25 to 544 wall-clock minutes from the stop point to `ship verdict=PASS`, 2,547 minutes in total. The 14 that did not ship ran 2,130 wall-clock minutes from the stop point to their last signal. Five of those 14 ran 2 minutes or less: 2494, 2589, 2703, 2705 and 2717.

For 8 of the 14, a later cycle of the same item shipped:

| Stopped cycle | Later cycle that shipped | Seed |
|---|---|---|
| 2560 | 2623 | no |
| 2576 and 2589 | 2619 | yes, from 2593 |
| 2579 | 2598 | no |
| 2585 | 2594 | yes |
| 2586 | 2596 | yes |
| 2587 | 2595 | yes |
| 2717 | 2739 | yes |

*Implication:* at the current limits, enforce saves at most 2,130 minutes and puts 12 same-cycle ships at risk. A stop that keeps the item in the lane queue with its snapshot loses less than a hand-off. Synthesis.

**F12** The gate registry holds the key `workflow.cycle_spend.stage` (`go/internal/gateregistry/seed_stages.go:61`). The ratchet entry of the key names the signal `CYCLE_SPEND_SHADOW`. It lists two rules that the entry meets today, `no-registry-entry` and `no-signal` (`go/internal/gateregistry/stage_contract_ratchet.json:268-282`). The baseline of known violations holds four rows of the key: `string-typed-stage`, `signal-unregistered`, `no-would-fields` and `no-emit-site` (`stage_contract_ratchet.json:1169-1182`). The seed also names the signal `CYCLE_SPEND_SHADOW`, but the code emits `CYCLE_SPEND_LIMIT` (`cycle_spend_limit.go:13`).

The row `string-typed-stage` comes from the field `CycleSpendPolicy.Stage string` (`go/internal/policy/workflow_cycle_spend.go:13`). The baseline holds 39 rows of that rule (`grep -c` of 2026-12-01). Fix item F7 of the shadow-stage contract covers this key. The gate registry is on the protected surface (`go/internal/guards/integrity_surface.go:270`).

*Implication:* the bar of T4d has one home: the registry entry and `evolve stage verify`. T4d must not build a second scorer.

**F13** The package `attemptpostmortem` renders the abnormal ends of one phase inside one cycle (`go/internal/attemptpostmortem/render.go:20-42`). It holds commands and a pane tail. It does not hold the spend, the verdicts or the diff of the cycle.

*Implication:* the summary of the cycle before needs its own record. The postmortem is one of its sources.

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. Seed, overlay and defer | The spend shadow marks the stop point. Enforce defers with a summary. A conflict gives an overlay. The stage joins the gate registry. |
| B. Forced three-way apply | On a conflict, the retry cycle applies the prior diff with `git apply --3way` and leaves the conflict markers for the builder. |
| C. New limit values only | The hand-off stays. The limits move to values from the distribution of shipped cycles (fix item F7 of the shadow-stage contract). |
| D. Retire the stop | The limit stays a measure at `shadow` for ever. Only the overlay and the summary come. |
| E. A summary from a model | At the stop, a model writes a summary. The retry cycle starts from `main` with the summary only (P4.7). |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reason of each score is below the table.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| Keeps the prior diff (R10, P4.6) | 5 | 5 | 1 | 5 | 2 |
| A stop never restarts cold (item) | 5 | 4 | 1 | 5 | 2 |
| The shadow can count false stops (S4, D9) | 5 | 2 | 2 | 3 | 3 |
| The tree of a lane stays clean | 5 | 1 | 5 | 5 | 5 |
| A first slice that is small and needs no T4b, T3c or T4c | 5 | 3 | 4 | 4 | 2 |
| Reuse of built parts | 5 | 3 | 4 | 4 | 2 |
| Meets plan D9 and the item | 5 | 3 | 2 | 1 | 2 |
| **Total** | **35** | **21** | **19** | **27** | **18** |

**Why each score.**

- **Prior diff.** A seeds a clean snapshot, as today, and offers a snapshot in conflict. B applies both. C keeps the drop of F2. E keeps text only, and P4.6 measured a cold restart with text at 66.8%.
- **Cold restart.** B starts from the diff, but a large conflict leaves the builder a broken tree. E starts from `main`.
- **Shadow.** A and C both can fix the signal, but only A puts the stop point on the stage chain. D keeps a shadow with no flip, so its evidence decides nothing.
- **Clean tree.** B writes conflict markers into the worktree. A marker that the builder misses reaches the floor and the audit.
- **First slice.** The first slice of A changes one file of `cyclespend`, one file of `core` and their tests (section 10). B and E change the adoption path first. E also needs a model call that code cannot check.
- **Reuse.** A uses the binding, the stage chain, the default scorer and the readers of F7. E adds a model call to a path that code runs today.
- **Plan D9.** D removes the stop that D9 asks for. C keeps the hand-off that the item rejects.

**Why A wins.** A meets every line of the item and of D9 with parts that exist. Its first slice changes no verdict, and it makes the shadow answer the D9 question. D stays the fallback. If two full waves at each candidate limit give a false stop, the operator chooses D (D20).

## 5. The design

### 5.1 The flow

```mermaid
flowchart TD
  PB[Phase boundary] --> J{Spend over a limit?}
  J -->|no| N[Next phase]
  J -->|first over, no FAIL| OV[Signal decision=over, one time]
  OV --> N
  J -->|audit FAIL with a retro edge| SP{Stage}
  SP -->|shadow| WS[Signal would_stop and a chain record]
  WS --> N
  SP -->|enforce| ST[Signal stop and a chain record]
  ST --> DF[Defer: retro, summary, binding, release to the lane queue]
  DF --> RC[Retry cycle of the item, after triage]
  RC --> AD{Snapshot against main}
  AD -->|clean| SE[Seed from the snapshot, with the summary]
  AD -->|conflict| OL[Fresh worktree, prior-diff.patch and the summary]
  AD -->|landed| NO[No prior diff]
```

The seal of the cycle adds the ship outcome to the stage chain (F8). A shadow cycle that ships after its `would_stop` is a false stop.

### 5.2 The policy

| Key | Values | Default | Rollback value |
|---|---|---|---|
| `workflow.cycle_spend.stage` | `off`, `shadow`, `enforce` | `shadow` (`go/internal/policy/workflow_cycle_spend.go:56-57`) | `shadow` |
| `workflow.cycle_spend.max_*` | the four limits and their ranges of ADR-0158 | 90 minutes, 2,500,000 fresh tokens, 40,000,000 cache-read tokens, 2 audit rounds (`workflow_cycle_spend.go:10`) | unchanged |

T4d adds no key. The defer is the enforce actor of the stage that exists. The overlay has no key (D14, T4d-Q4). The runtime policy holds no `workflow.cycle_spend` block, so the runtime runs at the default `shadow` (`jq .workflow.cycle_spend` of `.evolve/policy.json` gives `null`).

### 5.3 Decisions: the spend shadow

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | One pure function decides the stop point at both stages: `cyclespend.Decide` in `go/internal/cyclespend/limits.go`. Its inputs are the spend, the limits and five facts of the boundary (below). It returns `none`, `over`, `would_stop` or `stop`. `core` gets the facts, calls `Decide`, emits the result and records it. `core` makes no decision value, so the change of `d.Action` at `cycle_spend_limit.go:47-49` goes away. | F6; rules S2 and E4 of the shadow-stage contract | The function in `core`: `core` imports `cyclespend`, and not the reverse, so `core` is outside the closure of the registry row. An edit of the rule then keeps the version, and old evidence counts under a new rule. Two branches as today: the shadow marks a point that enforce never stops at (F7). |
| D2 | At both stages, the first over that is not a stop point emits `decision=over` one time. | F6, F7 | `would_stop` at the over, as today: 87 such signals, and only 26 stop points. |
| D3 | At the stop point, the shadow emits `decision=would_stop` one time, and the cycle goes on. Enforce emits `decision=stop` and acts (D6). | F6, F8 | One `would_stop` for each FAIL after the over: enforce stops only at the first, so the later ones forecast nothing. |
| D4 | The stop-point signal carries the spend at that point: `llm_minutes`, `fresh_tokens`, `cache_read_tokens`, `audit_rounds` and `would_stop=true`. The chain record also holds `unmeasured_calls`. | F9. The signal center keeps 12 fields at most (`signalcenter.MaxFields`), and the fields of today plus the new ones are 13, so the signal omits `unmeasured_calls`. The build found this: a first version with 13 fields lost `would_stop` and `partial` to the cap. | The limit and the value only, as today: a replay at other limit values then needs the ledger again. |
| D5 | At the stop point, both stages write one record to the stage chain, under `workflow.cycle_spend.stage`, as the retry ladder does. The key is the constant `StageKeyCycleSpend` in `go/internal/core/cycle_spend_limit.go`. | F8 | A new spend reader: the chain, the seal and the default scorer already count false stops. The constant beside `StageKeyRetryLadder` (`go/internal/core/stage_evidence.go:14`): that file is protected (`integrity_surface.go:272`). |

The five facts of D1 are:
- the stage is `enforce`;
- the last verdict is FAIL;
- the edge to retro is legal;
- an over came before;
- a stop point came before.

The fifth fact puts the rule of D3 inside the closure of the registry row. So an edit of that rule starts a new decision version.

When the first over is also the stop point, the shadow emits `would_stop` alone. Enforce does the same today: it emits `stop` alone (`cycle_spend_limit.go:39-44`). The pin `TestCheckCycleSpend_ShadowRecordsWouldStopOnceAndChangesNoFlow` holds that case (`go/internal/core/cycle_spend_limit_test.go:88-100`).

**The closure of the decider.** The registry row of the key names the closure `internal/cyclespend` (`seed_stages.go:61`). The production recorder hashes only that closure and the policy subtree (`go/cmd/evolve/cmd_stage_chain.go:70`). `go list -deps ./internal/cyclespend` of 2026-12-01 gives four module-local packages: `cyclespend`, `cyclestate`, `llmcalls` and `adapters/flock`. None of them imports `core`, `config`, `policy` or a phase. So `cyclespend` is a small leaf package of the decision.

The digest covers each part of the decision: the spend sum (`spend.go:30-50`), the over test (`limits.go:34-54`) and the new stop rule. `Decide` gets the stage as a fact of the boundary and does not import `config`, because `config` adds four packages to the closure (`go list -deps ./internal/config`). A new package for the stop rule alone imports `cyclespend`, so it adds one package to the same closure for no gain.

**No new field of `cycleRun`.** The struct is in `go/internal/core/cyclerun.go:49-60`, and that file is protected (`integrity_surface.go:122`). Slice 1 uses `spendLimitSeen` for the first over and `spendLimitStopped` for the stop point at both stages. Only `checkCycleSpend` reads the two fields (`cycle_spend_limit.go:24`, `:45`; a `grep` of 2026-12-01 found no other reader). When the shadow sets `spendLimitStopped` after its `would_stop`, the check ends for the cycle.

So the shadow writes one record, and the flow does not change. At `shadow`, the field keeps its name and means "the stop point came".

**Field literals.** `emitSpendLimit` writes `"would_stop"` and each other field of D4 as a string literal in its own body. It makes one field map, and the signal and the chain record of D5 use that map. The emit-site check of `gateregistry` looks for each registry field as a literal in the body of the emit function (`go/internal/gateregistry/stage_conformance_test.go:54-79`). A field name from `stageevidence.FieldWouldStop` or from a helper fails that check in slice 2.

### 5.4 Decisions: the defer and the summary

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D6 | At `enforce`, the stop point defers. Retro runs, the cycle ends FAIL, and the cycle writes no `HANDOFF_ROUTE` diagnostic. | F10, F11; plan D9 | The hand-off of today: it takes the item out of the lane queue. |
| D7 | A deferred cycle releases its item with one failure bump. The task retry ceiling of 2 then sends it to quarantine (`go/internal/policy/policy_failure.go:75-76`). | ADR-0126: converge or escalate | A release with no bump: a cycle that always passes the limit loops with no end. |
| D8 | A deferred cycle counts as a FAIL for the breaker of consecutive FAILs. | the hard rule "Stop after two consecutive cycles that ship nothing" | The exemption of a hand-off (F10): a deferred cycle needs no console, so no exemption applies. |
| D9 | Each failed cycle that stamps a binding writes `continuation-summary.json` (5.6). Code builds it from the workspace. No model writes it. | F5, F13; agent rule 5 | A summary from a model (design E): it needs a seat, and code cannot check it. |
| D10 | A retry cycle with a seed or an overlay gets the summary as DATA in its build context, beside `continuation_findings`. | F5 | The summary in triage now: the binding is read after triage (`continuation_stamp.go:210-218`). That change belongs with the size gate of T4b (slice 6, T4d-Q5). |

The defer keeps the snapshot and the binding of the cycle. `preserveOnVerdict` keeps each FAIL, and the stamp follows it (`cyclerun.go:208-211`). So the retry cycle seeds or gets an overlay. It never starts cold, except when the snapshot landed.

### 5.5 Decisions: the prior diff

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D11 | When adoption rejects a snapshot for a conflict, the retry cycle keeps its fresh worktree. It also writes the prior diff into its workspace as `prior-diff.patch`. | F2, F3, F4; P4.6 | No diff, as today: 21 retry cycles lost the prior diff (F3). |
| D12 | The build context gets an optional section: the patch path, its files and the rule "reuse what still applies to `main`". The pipeline never applies the patch. | P4.6: "an optional overlay" | Design B: conflict markers in the worktree. |
| D13 | A seed emits `CONTINUATION_ADOPTED`, and an overlay emits `CONTINUATION_OVERLAY`. Each signal names the earlier cycle, the snapshot and the file counts of the patch. | F5 | stderr lines only, as today: G1 then has no measure. |
| D14 | The overlay has no stage key. It changes no verdict, and the default scorer has no class for an offer (`go/internal/stagescore/stagescore.go:12-16`). | F12 | A stage key: it needs a forecast kind and a scorer that do not exist, for a section that changes no verdict. T4d-Q4 asks the operator. |
| D15 | The overlay keeps the release of the binding of today (`releaseDeclinedBinding`). So the gate of the defect ledger does not change. | `continuation_stamp.go:310-327`; the ledger directory is protected (`integrity_surface.go:135`) | A kept binding: the ledger gate then asks for dispositions of a diff that the cycle did not adopt. |
| D16 | A snapshot that conflicts when the failed cycle stamps it gets an overlay binding in a later slice. | F3: 5 cases | The same slice as D11: it adds a mode to the schema of the binding, which more readers parse. |

**The count of files that apply.** For the signal of D13, the cycle runs `git apply --check` on each file of the patch against its fresh worktree. The count measures how much of the prior diff still applies. The cycle does not apply the patch (D12).

### 5.6 Data

**The signal `CYCLE_SPEND_LIMIT` after slice 1.**

| Field | Values |
|---|---|
| `stage` | `shadow`, `enforce` |
| `decision` | `over`, `would_stop`, `stop` |
| `limit`, `value`, `max` | as today (`cycle_spend_limit.go:61`) |
| `phase`, `partial` | as today |
| `llm_minutes`, `fresh_tokens`, `cache_read_tokens`, `audit_rounds`, `unmeasured_calls` | the spend of the cycle at this boundary, on `would_stop` and `stop` only |
| `would_stop` | `true` on `would_stop` and `stop`, absent on `over` |

The chain record of D5 has the same fields. The default scorer reads `would_stop` at both stages, so it scores a record at `enforce` as it scores a record at `shadow`. The flip itself starts a new decision version. The version hashes the policy subtree `workflow.cycle_spend` (`subtreeOf`, `seed_stages.go:157-163`; `canonicalPolicySubtree`, `go/internal/stageevidence/version.go:89-117`), and that subtree holds `stage`. D19 lists each event that starts a new version.

**The summary `continuation-summary.json`.** Code writes it next to `continuation-manifest.json`, at the stamp of the binding.

| Field | Source |
|---|---|
| `cycle`, `items` | the cycle and the lane scope |
| `stop` | the fields of the stop-point signal, or absent |
| `spend` | `cyclespend.Read` of the workspace (`spend.go:45-50`) |
| `phases` | each phase with its verdict and round, from the cycle state |
| `findings_path` | the path of `audit-fail-reason.json`, as `FindingsPath` of the binding |
| `files` | the paths of the prior diff with their added and removed lines, from `git diff --numstat` |
| `postmortems` | the paths of the `*-attempt-*-postmortem.json` files of the workspace (F13) |

The build section renders the summary in at most 40 lines. A path or a number is DATA, as the section of `continuation_findings` says today (`build.go:72`).

### 5.7 Files

| File | Change | Slice |
|---|---|---|
| `go/internal/cyclespend/limits.go` and `limits_test.go` | D1: the decider `Decide` | 1 |
| `go/internal/core/cycle_spend_limit.go` and `cycle_spend_limit_test.go` | D1 to D5: the facts, the call, the signal and the record | 1 |
| `go/internal/core/repair_round_worktree_test.go` (new), `go/internal/phases/build/audit_repair_prompt_test.go` | the guard AT7 | 1 |
| `docs/architecture/packages/internal-cyclespend.md`, `docs/architecture/policy-config.md`, `docs/architecture/packages/internal-wavemeasure.md`, `docs/architecture/packages/internal-pipelinerates.md`, `docs/architecture/packages/internal-core.md` | the decider, and the meaning of `over` and `would_stop` | 1 |
| `docs/architecture/signal-codes.md` | generated again from the code text of slice 1 | 1 |
| `go/internal/gateregistry/seed_stages.go`, `stage_contract_ratchet.json` (protected) | the entry of D17, the promotion data of D18, and the three rows that leave the baseline (D21) | 2 |
| `go/cmd/evolve/cmd_stage_chain_test.go` (protected) | the wiring test AT17 | 2 |
| `go/internal/core/cycle_spend_limit.go`, `go/internal/core/repair_handoff.go`, `go/internal/cycleoutcome/` | the defer of D6 to D8 | 3 |
| `docs/architecture/adr/0158-*.md` | the amendment of decision 16 (T4d-Q2) | 3 |
| `go/internal/continuation/`, `go/internal/core/continuation_stamp.go`, `go/internal/phases/build/build.go` | the summary of D9 and D10 | 4 |
| `go/internal/core/continuation_stamp.go`, `go/internal/phases/build/build.go` | the overlay of D11 to D15 | 5 |
| `go/internal/continuation/continuation.go`, `go/internal/core/continuation_stamp.go` | the overlay binding of D16 | 6 |

The file `go/internal/cyclespend/limits.go` of the item gets the decider. The files `go/internal/attemptpostmortem/` and `go/internal/cyclespend/verdict.go` of the item do not change. The summary reads the postmortem paths and the spend through their exported functions.

### 5.8 Failure modes

| Failure | Behavior | Evidence |
|---|---|---|
| The ledger is not readable | The check uses the part that loaded and sets `partial=true`, as today (`cycle_spend_limit.go:27-30`). | the field `partial` |
| The stage chain is not wired | `recordStage` returns at once (`stage_evidence.go:68-72`). The signal still goes out. | `ORCHESTRATOR_STAGE_EVIDENCE_FAULT` for a seal fault (`stage_evidence.go:84-86`) |
| The recorder cannot get the decision version: `policy.json` is absent, or `go list` fails | `Recorder.Record` faults and writes no record (`go/internal/stageevidence/recorder.go:67-70`). The close record carries the fault (`recorder.go:94-96`), and the seal marks the whole cycle scope incomplete (`seal.go:156-160`). The scorer then skips each record of the cycle, and the retry-ladder records of the cycle too (`score.go:321-324`). | `ORCHESTRATOR_STAGE_EVIDENCE_FAULT` from `stageEvidenceSite.fault` (`cmd_stage_chain.go:74-76`). AT17 proves that the version resolves for the key. |
| A cycle resumes after a crash | The resume path does not check the spend (`internal-cyclespend.md:49`). A stop point after the resume has no record. | a cycle with a FAIL after the over and no record; Limit L3 |
| The patch cannot be written | The retry cycle goes on with no overlay and prints a WARN. Adoption of today does not change. | the absence of `CONTINUATION_OVERLAY` |
| The summary cannot be written | The binding is stamped as today, with no summary. The WARN names the file. | the absence of the summary field in the build context |

### 5.9 Worked example: cycle 2707

The facts are from `.evolve/runs/cycle-2707/signals.ndjson`.

1. Build passed at seq 180. At seq 181 (05:21:00Z), the shadow emitted `would_stop` on `max_llm_minutes 98.8 of 90`. Today this is the only spend signal of the cycle.
2. Audit passed at seq 243. Ship took three recovery paths after `main` moved, at seq 250, 266 and 286.
3. At seq 305 (12:56:52Z), audit failed on the integration tier. This is the stop point. Enforce stops here today, and the cycle seals `handed-off`.
4. Two repair rounds ran. Audit passed at seq 481 and 507. Ship passed at seq 518 (20:09:55Z), 433 minutes after the stop point.

After slice 1, step 1 emits `decision=over`, and step 3 emits `decision=would_stop` with the spend at seq 305. The chain holds one decision record. The seal records the ship, so `evolve stage verify` counts one false stop. The research F4.3 claim for 2707 holds, at seq 305 and not at seq 181.

After slice 3 at `enforce`, step 3 defers. The snapshot of the worktree stays, and the item goes back to the lane queue with one failure bump. The retry cycle of the item seeds from the snapshot when it is clean, or gets the overlay. It gets the summary with the stop fields and the integration-tier findings. Cycle 2709 has the same shape: `would_stop` at seq 259, a stop point at seq 377 (15:55:46Z) and a ship 382 minutes later.

## 6. Dependencies and the local substrate

**The first slice needs no other throughput component.** It changes one file of `cyclespend`, one file of `core`, their tests, two other test files, five documents and one generated document. It needs no T0 measure, because the readers of F7 and the stage chain of F8 exist. It needs local-first S1 to land (below).

| Need | Slices | Why |
|---|---|---|
| Local-first S1 merged | 1 to 6 | Each slice lands through `evolve integration batch` at `integration.main_source: local`. On 2026-12-01, S1 is not on `main`. |
| T4b, the spec gate and the size gate | 6 (the summary in triage) | The plan index lists T4b as the need of T4d. A re-plan that splits the item uses the size rule of T4b. Slices 1 to 5 do not split. |
| T3c, T4c | none | T4d selects no tests and adds no check in the pane. |
| T0 | none | The readers of F7 give the counts of each wave. T0 can add `base.spend_stop` later, as T4a adds `base.repo_contract_pack` (T4a, section 6). |
| The console and the operator | 1 to 6 as units; 2 and 3 for the content | Each slice is a console unit until local-first S3. The gate registry and `go/cmd/evolve/cmd_stage*` are protected (F12). The defer changes an ADR decision (T4d-Q2). |

**Requirements on T0.** None for slice 1. If T0 builds a per-wave frame of stops, it reads the stage chain of D5 and does not count signals again.

**The local substrate (ADR-0177).** T4d changes no landing. These points apply, as in T4a section 6:

- **Landing.** Each slice is a console unit. The console records it with `evolve integration record --branch <branch> --reviewed`. It lands the unit at a boundary through `evolve integration batch` at `integration.main_source: local` (ADR-0177 decisions 4, 16 and 18; local-first plan, section 6.2). Decision 18 sends the console landing to `local` at once. No slice opens a GitHub PR or pushes to GitHub (ADR-0177 decision 2).
- **The need of local-first S1.** On 2026-12-01, `git grep -l main_source main -- go` gives 0 files. The S1 code is staged only in the worktree of `cl/local-first-integration`, and ADR-0177 is Proposed. So no slice lands before S1 merges.
- **No lane before local-first S3.** At `local`, `evolve wave next` refuses until S3 (ADR-0177 decision 19; local-first plan D23). At `github`, a lane landing pushes GitHub main, which ADR-0177 decision 2 forbids. After S3, a lane can build a slice that touches no protected file: slices 1, 4 and 5.
- **Plan Q1.** The operator decided that lane landings stay boundary-only until T2b enforces. T4d keeps that rule: each slice lands at a boundary, and T4d changes no landing rule.
- **Plan Q2.** The operator approved no new spend, and T0 to T4 come first. T4d adds no runner, no seat and no model call (D9), so it obeys that decision.
- **Evidence.** Each count and each rule of this file reads local records: the run directories, the wave logs and the stage chain. No GitHub CI run is evidence (ADR-0177, decisions 8 and 9).
- **Red-first tests.** Each test of section 9 is red, then green, in a local `go test -count=1` run on the head of the integration main (ADR-0177, decision 1).
- **Waves.** The two shadow waves of section 7 run only at `integration.main_source: local`, after local-first S4 and S3. At `local`, `evolve wave next` refuses until S3 (ADR-0177, decision 19).
- **No wave at `github`.** At `github`, each lane landing pushes to GitHub main, which decision 2 of ADR-0177 forbids. The counts of waves 194 and 195 are context only.

## 7. The shadow and the enforce bar

### 7.1 What the shadow records

After slice 1, the shadow writes one chain record at each stop point, and the seal adds the ship outcome. After slice 2, the registry entry of the key holds the promotion data. Slice 2 makes these decisions:

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D17 | The key joins the gate registry by fix item F7 of the shadow-stage contract. Signal `CYCLE_SPEND_LIMIT`, the field `would_stop` and the fields of D4, emit site `emitSpendLimit`, closure `internal/cyclespend`, the default scorer. The `Enforce` wiring comes in slice 3. It needs the defer actor and the `StageActor` port of rule S3, and that port is not in the code on 2026-12-01. The ratchet entry changes in the same commit (below). | F12 | A spend scorer of T4d: rule S5 asks for one home. |
| D18 | The promotion data: `MaxFalseStops` 0 and `MinDecisions` 3. `WindowCycles` stays 0, because `Score` does not read it (`go/internal/stageevidence/score.go:295-333`). The window of two full waves is procedural (7.2). | ADR-0158 decision 26; plan D9; F7 | `MaxFalseStopPct` 2 of the contract draft: D9 asks for stops of cycles that do not ship. A `WindowCycles` value: no code reads it, so it promises a check that does not occur. |
| D21 | The row `string-typed-stage` of the key stays in the baseline after slice 2. | F12: 39 rows of that rule. Section 5 of the shadow-stage contract moves the stage constants into one type in one leaf package. | A typed `CycleSpendPolicy.Stage` in slice 2: it changes the policy parser of one key before the change for all keys. The two patterns then conflict (agent rule 7). |

**The ratchet in slice 2.** The ratchet entry of the key changes in the commit of the seed. Its signal `CYCLE_SPEND_SHADOW` becomes `CYCLE_SPEND_LIMIT`, because a ratchet signal that differs from the seed fails `ratchetEntryProblems` (`go/internal/gateregistry/stage_contract_ratchet.go:72-74`). The entry gets the fields, the emit site, the promotion data and the rules that the entry then meets. The rows `signal-unregistered`, `no-would-fields` and `no-emit-site` leave the baseline. `go/internal/policy/stage_keys.go` does not change, because it is protected (`integrity_surface.go:274`).

### 7.2 The bar

The limit moves to `enforce` only when all of these hold:

1. Slices 1, 2 and 3 are merged, and their tests are green in a local run.
2. Two full waves ran at `shadow` and at `local` after slice 2, under one decision version (D19).
3. `evolve stage verify workflow.cycle_spend.stage` returns `ready` on an intact chain.
4. That verdict counts 0 false stops and at least 3 decisions in the two waves.
5. The operator approves the flip, because it is a change of gate configuration (ADR-0158 decision 25).

The console writes the flip by the procedure of the shadow-stage contract, section 6.1. It records the flip, the approval and the output of `evolve stage verify` with `evolve wave note add`.

**The policy block comes first.** The runtime `policy.json` has no `workflow.cycle_spend` block today (section 5.2). The first write of that block starts a new version (D19). So before the first of the two waves, the console writes the block with `stage: shadow` and the four limit values. The block must name all four, because the defaults are outside the closure and the subtree (L10).

**The window is procedural.** `Score` does not check a window of cycles (`score.go:295-333`). With `evolve wave note add`, the console records the first cycle, the last cycle and the version digest of the two waves. Item 4 reads only the records of that version in those cycles.

**A `ready` verdict before slice 2 is not the bar.** Before slice 2, the seed entry has zero promotion data (`seed_stages.go:143-155`). `evolve stage verify` reads that data (`go/cmd/evolve/cmd_stage.go:90`), and `Score` then needs only one decision and 0 false stops (`score.go:327-332`). So after slice 1, one correct stop point can give `ready`. The console does not act on a verdict of this key before slice 2 merges. Item 1 also needs slice 3, because the enforce actor of slice 1 still hands off.

**Why two full waves.** ADR-0158 decision 25 asks for one wave. The plan sets two full waves of verified green shadow for each component. Wave 195 had 1 stop point (F7), so one wave can hold fewer than 3 decisions.

**What changes our mind (D19 and D20).**

| Id | Decision | Because |
|---|---|---|
| D19 | Each of the five events below starts a new decision version, and the window of two waves then starts again. `evolve stage verify` prints the records of other versions, so the console sees each restart. | rule E4 of the shadow-stage contract; `DecisionVersion` (`version.go:31-54`) |
| D20 | If the two waves show a false stop, the console does not flip. It replays candidate limits on the same cycles, from the spend fields of D4. It gives the operator a new limit set, or design D. | F9 |

The five events of D19:

1. A change of a limit value.
2. The flip, because `stage` is in the subtree.
3. The first write of the `workflow.cycle_spend` block into the runtime `policy.json`. The digest hashes the presence of the subtree (`version.go:48-52`).
4. An edit of a non-test Go file of the closure: `cyclespend`, `cyclestate`, `llmcalls` or `adapters/flock`.
5. A change of the `go.mod` lines that the digest reads (`version.go:35-44`).

Synthesis: F9 makes 0 false stops unlikely at any value of the limits of today. In that case, D20 gives the operator design D, and slices 1, 3, 4 and 5 still keep their value. A stop that defers is cheaper than a hand-off, and the overlay and the summary serve each retry cycle.

**What the shadow cannot prove.** Two waves with 0 false stops show no false stop in that sample. They do not prove that a later stop point never comes before a ship. The defer of D6 limits the cost of a false stop: the item keeps its snapshot and returns to the lane queue.

## 8. Rollback

- **The limit.** Set `workflow.cycle_spend.stage` to `shadow`. The defer actor then does not act, and the chain records go on. AT16 proves it.
- **Slice 1.** A revert stops new chain records. The chain is append-only, so the old records stay. They name their decision version.
- **The summary.** A revert of slice 4 stops new files. A summary in an old workspace is inert data.
- **The overlay.** A revert of slice 5 stops new patch files. The adoption of today does not change, so the revert needs no data change (D14, D15).
- **The order of a full rollback.** First set the stage to `shadow`. Then revert the code.

## 9. Acceptance tests, red first

Each test is red today at the head of the integration main, in a local `go test -count=1` run, for the reason in its row. The builder writes each test first and gives it its name.

| Id | Behavior | Home | Red today because | Slice |
|---|---|---|---|---|
| AT1 | At `shadow`, the harness `spendRun` replays the phase order of cycle 2707 on its cycle-2035 ledger (`cycle_spend_limit_test.go:17-37`). The order is a build boundary over the limit, an audit PASS, an audit FAIL, then a second audit FAIL. It gives `over` at the build boundary, no signal at the audit PASS, `would_stop` at the first audit FAIL, and no signal at the second. | `core`, `cycle_spend_limit_test.go` | The shadow emits `would_stop` at the first over (`cycle_spend_limit.go:45-50`). | 1 |
| AT2 | At `shadow`, a cycle over the limit with no later audit FAIL emits `over` only, and writes no chain record. | `core`, `cycle_spend_limit_test.go` | The shadow emits `would_stop`. | 1 |
| AT3 | A table test of `Decide`. The same spend, limits and facts give the same stop point at `shadow` and at `enforce`, with `would_stop` at shadow and `stop` at enforce. A FAIL with no legal edge to retro is no stop point, as in cycle 2669 (F7). `Decide` gives `over` only when no over came before, and `none` after it. | `cyclespend`, `limits_test.go` | `Decide` does not exist, and the shadow has no stop point (F6). | 1 |
| AT4 | At the stop point, both stages call the stage recorder one time with the key `StageKeyCycleSpend`, `would_stop=true` and the spend fields of D4. | `core`, `cycle_spend_limit_test.go` | No record exists (F8). | 1 |
| AT5 | Through `WithStageEvidence` with a fake recorder and sealer, a shadow cycle with a `would_stop` that then ships gives one false stop in `stageevidence.Score`. | `core`, `cycle_spend_limit_test.go` | No record exists. | 1 |
| AT6 | At `shadow`, the cycle of AT1 has the same scheduled phases and the same final verdict as at `off`. | `core`, `cycle_spend_limit_test.go` | Not red: a guard of "changes nothing". | 1 |
| AT7 | A repair round after an audit FAIL keeps `cs.ActiveWorktree`, and its build prompt holds the section "You are rebuilding in the SAME cycle". | `core`, `repair_round_worktree_test.go` (new); `build`, `audit_repair_prompt_test.go` | Not red: a guard of F1. | 1 |
| AT8 | At `enforce`, the stop point schedules retro. The result is FAIL and not `handed-off`, and the phase timings hold no `HANDOFF_ROUTE` diagnostic. | `core` | The stop seals `handed-off` (`cycle_spend_limit.go:42-44`). | 3 |
| AT9 | The failure outcome of a deferred cycle releases its item with one failure bump and does not route it to the console. | `cycleoutcome` | The outcome routes the item to the console (F10). | 3 |
| AT10 | A failed cycle that stamps a binding writes `continuation-summary.json` with the fields of 5.6. With a stop point, the field `stop` holds its fields. | `core` | No summary exists. | 4 |
| AT11 | A retry cycle that seeds gets the summary in its build prompt, beside the findings. | `core`, `build` | The prompt has the findings only (`build.go:71-73`). | 4 |
| AT12 | Adoption rejects a snapshot for a conflict. The retry cycle keeps its fresh worktree, and its workspace holds `prior-diff.patch` equal to the diff from base to snapshot. Its build prompt holds the optional section, and the binding is released. | `core` | The cycle gets no patch and no section (F2). | 5 |
| AT13 | After an overlay, the tree of the worktree equals the tree of `main`. | `core` | Not red: a guard of D12. | 5 |
| AT14 | A seed emits `CONTINUATION_ADOPTED`, and an overlay emits `CONTINUATION_OVERLAY` with the file count and the count that `git apply --check` accepts. | `core` | No code exists (F5). | 5 |
| AT15 | The stage-contract tests of `gateregistry` pass with the entry of D17 and a ratchet entry whose signal is `CYCLE_SPEND_LIMIT`. The baseline then holds one row of the key: `string-typed-stage` (D21). | `gateregistry` | The ratchet entry names `CYCLE_SPEND_SHADOW`, and the baseline has four rows of the key (F12). | 2 |
| AT16 | With the stage at `enforce`, the stop point defers. With `shadow` for the same inputs, the cycle goes on to ship. | `core` | Enforce hands off (AT8). The shadow half is a guard. | 3 |
| AT17 | With a `policy.json` fixture, `stageEvidenceSite.versionOf()` returns a version and no error for `workflow.cycle_spend.stage`. It uses the fixture of `TestStageEvidenceSiteVersionNamesWhyADecisionVersionIsMissing` (`cmd_stage_chain_test.go:287-303`), which tests only the two errors. | `cmd/evolve`, `cmd_stage_chain_test.go` (protected) | Not red: a wiring guard of D5. The seed entry exists (`seed_stages.go:61`). | 2 |

**Mutation probes.** Probes 1 and 2 run against `Decide`.

1. Give `Decide` a shadow rule of its own, for example the first over: AT1 and AT3 fail. AT5 does not: the one record then comes at the over, and the scorer still counts one false stop.
2. Make `Decide` ignore the retro edge: AT3 fails at its row of cycle 2669.
3. Ignore the fact "a stop point came before" in `Decide`, or drop it from the facts in `core`: AT3 and AT1 fail. `checkCycleSpend` has no guard of its own for a stopped cycle.
4. Remove the chain record: AT4 and AT5 fail.
5. Set a field that changes the flow at `shadow`: AT6 fails.
6. Keep the `HANDOFF_ROUTE` diagnostic at the stop: AT8 and AT9 fail.
7. Apply the patch in the overlay: AT13 fails.

**The pins.** Slice 1 changes no assertion of a pin. These pins of `cycle_spend_limit_test.go` hold: `TestCheckCycleSpend_Cycle2035AtEnforceStopsAndHandsOff` (`:39-72`), `TestCheckCycleSpend_AFixabilityHandoffOnTheSameAuditKeepsOneRoute` (`:74-86`), `TestCheckCycleSpend_ShadowRecordsWouldStopOnceAndChangesNoFlow` (`:88-100`), `TestCheckCycleSpend_NoCheckOffOrUnderTheLimitOrAtTheEnd` (`:102-120`), `TestRecordAndBranch_ChecksTheCycleSpendAtEachBoundary` (`:122-133`) and `TestCheckCycleSpend_AnUnreadableLedgerWarnsAndChecksTheRest` (`:135-154`). The last two count one shadow signal at a boundary with no FAIL. After slice 1, that signal is `over`, and the two pins assert no decision value. Slice 3 changes two pins, and a stricter test keeps each meaning:

| Pin | What it holds today | Its replacement |
|---|---|---|
| `TestCheckCycleSpend_Cycle2035AtEnforceStopsAndHandsOff` (`cycle_spend_limit_test.go:39-72`) | the stop seals `handed-off` with a `HANDOFF_ROUTE` diagnostic and the salvage pointer | the same stop point and signals, then AT8 for the defer |
| `TestBlockerSignal_ASpendLimitHandoffNamesTheMissingRoute` (`go/internal/core/blocker_signal_test.go:290-306`) | a spend hand-off with two items names the route that it cannot find | a spend defer with two items releases both items, with no route signal |

Each slice keeps its changed functions at 100% coverage (item acceptance 6). The builder deletes no pin to make the floor green.

## 10. Build slices

| Slice | Content | Tests | Route | Needs |
|---|---|---|---|---|
| 1 | The spend shadow marks the stop point: D1 to D5 | AT1 to AT7 | a console unit; a lane only after local-first S3 | local-first S1 merged |
| 2 | The registry entry and the promotion data: D17, D18, D21 | AT15, AT17 | a console unit (protected surface) | slice 1; local-first S1 merged |
| Shadow waves | Two full waves at `shadow` and `local` (section 7) | `evolve stage verify` | the console runs the waves | slice 2; local-first S4 and S3; the policy block of section 7.2 |
| 3 | The defer at `enforce`: D6 to D8; the amendment of ADR-0158 | AT8, AT9, AT16 | a console unit (an ADR amendment) | slice 1; T4d-Q2; the `StageActor` port of rule S3 |
| The flip | `enforce` at a boundary, by the bar of section 7 | the bar | the console, with the operator | the shadow waves, slice 3, the operator |
| 4 | The summary: D9, D10 | AT10, AT11 | a console unit; a lane only after local-first S3 | slice 1 |
| 5 | The overlay at adoption: D11 to D15 | AT12, AT13, AT14 | a console unit; a lane only after local-first S3 | slice 4; T4d-Q4 and T4d-Q6 |
| 6 | The overlay binding of D16, and the summary in triage with the size rule of T4b | new tests of that slice | a console unit | slice 5; T4b |

Slices 3, 4 and 5 do not need the shadow waves. Only the flip needs them. Each slice lands at a boundary through the local landing of local-first S1 (section 6). Each lane landing stays boundary-only until T2b enforces (plan Q1).

**The first slice, small enough for one landing unit.** The paths below are all the paths of slice 1. Each one gives `false` for `guards.IsProtectedSurface`. On 2026-12-01, a replay of `matchesManifest` (`integrity_surface.go:334-346`) matched each path against the 284 fragments of `ProtectedSurfaceManifest`. It found no match. The slice still goes to the console as a unit, because no lane lands before local-first S3 (section 6).

- `go/internal/cyclespend/limits.go`: the decider `Decide` and its input type of facts (D1). `Decide` calls `Judge`.
- `go/internal/cyclespend/limits_test.go`: AT3, and the mutation probes 1 and 2.
- `go/internal/core/cycle_spend_limit.go`:
  - the facts of the boundary and one call of `Decide` at both stages, with no change of `d.Action` (D1);
  - `spendLimitSeen` at the first over (D2) and `spendLimitStopped` at the stop point at both stages (D3), with no new field of `cycleRun`;
  - the spend fields of D4, as string literals in the body of `emitSpendLimit`, in one map for the signal and the record;
  - the constant `StageKeyCycleSpend`, and one `recordStage` call at the stop point at both stages (D5);
  - the new text of the code `CYCLE_SPEND_LIMIT` (`cycle_spend_limit.go:19`).
- `go/internal/core/cycle_spend_limit_test.go`: AT1, AT2, AT4, AT5 and AT6 on the harness `spendRun` (`:17-37`), and the pins above. `spendRun` gets variadic `Option` values and keeps its call in `blocker_signal_test.go`. AT4 and AT5 pass the `stageRig()` option of `stage_evidence_test.go`, which they only read.
- `go/internal/core/repair_round_worktree_test.go` (new) and `go/internal/phases/build/audit_repair_prompt_test.go`: AT7.
- `docs/architecture/packages/internal-cyclespend.md` (line 23), `docs/architecture/policy-config.md` (line 334), `docs/architecture/packages/internal-wavemeasure.md` (lines 32-33) and `docs/architecture/packages/internal-pipelinerates.md` (lines 23-24): the new meaning of `over` and `would_stop`. The note of `cyclespend` also names `Decide`.
- `docs/architecture/packages/internal-core.md`: the stop-point record of `checkCycleSpend`, beside the emit-site line of the retry ladder (line 1007).
- `docs/architecture/signal-codes.md`: generated again with `evolve signals codes generate`.

Slice 1 touches none of these protected paths: `go/internal/core/cyclerun.go` (`integrity_surface.go:122`), `go/internal/core/stage_evidence*` (`:272`), `go/internal/gateregistry/` (`:270`), `go/internal/stageevidence/` (`:271`), `go/internal/policy/stage_keys*` (`:274`) and `go/cmd/evolve/cmd_stage*` (`:275`). If the build needs one of them, it stops, and the change goes to a console build.

**A `ready` verdict after slice 1 is not the bar.** The registry entry of slice 1 still has zero promotion data, so `evolve stage verify` can give `ready` on one decision (section 7.2). The console acts on no verdict of this key before slice 2 merges.

**What slice 1 changes in the reports.** The readers of F7 count the last decision of a cycle (`pipelinerates/cycles.go:180-182`, `wave/facts.go:292-293`, `wavemeasure/cost.go:95-110`). After slice 1, a shadow cycle with no stop point ends at `over`. So `spend_limit_would_stops` and the spend part of `false_stops` fall from the over count to the stop-point count. For wave 194, the replay of F7 gives 7 in place of 11, and 4 in place of 5. The slice changes no verdict and no flow.

The builder runs the tests of `gateregistry`, and confirms that `stage_contract_ratchet.json` does not change.

## 11. Limits

- **L1.** The overlay offers text. It does not make the builder reuse the diff. P4.6 measured a gain of 5 points with an offer, on another benchmark.
- **L2.** A seed goes with a higher ship rate (F4), but the sample is 50 retry cycles, and the classes are not random. This spec does not claim that a seed causes a ship.
- **L3.** The resume path does not check the spend (`internal-cyclespend.md:49`). A stop point after a resume has no chain record. That cycle then does not count, and the bar reads fewer decisions.
- **L4.** The chain counts a false stop only when the stopped cycle itself ships. A stop whose item ships in a retry cycle counts as a correct stop, though the item shipped (F11).
- **L5.** F9 makes 0 false stops unlikely at the limits of today. The bar can stay unmet. D20 then gives the operator design D.
- **L6.** The summary reaches the build only. Triage does not read it until slice 6. So in slices 1 to 5, the re-plan is the build of the retry cycle with the summary. It is not a split.
- **L7.** A deferred cycle counts toward the task retry ceiling of 2 (D7). An item that passes the limit two times goes to quarantine and needs a person.
- **L9.** `cyclestate` is in the closure only through `auditRounds` of `spend.go`, and `checkCycleSpend` replaces that value with the live count of audit dispatches. So 8 of the 13 edits of L8 start a new version for a value that the live decision does not use. A later change can move the read of the cycle state out of the closure. Slice 1 does not do it: it changes the closure of a registry row, which slice 2 owns.
- **L10.** The defaults of the limits (`policy/workflow_cycle_spend.go`) are outside the closure and, while the runtime block is absent, outside the subtree. A change of a default changes decisions with no new version. So the policy block of section 7.2 must name the stage and all four limits. Evidence from before that block does not count.
- **L11.** Slice 1 writes chain records for a key before the wiring test AT17 exists. If the decision version of the key fails to resolve, the retry-ladder records of that cycle stop counting (section 5.8). AT17 is in `go/cmd/evolve/cmd_stage_chain_test.go`, a protected file. Slice 1 touches no protected file, so it accepts this risk until slice 2 lands AT17. The risk is to evidence only and changes no verdict.
- **L12.** ADR-0177 can stay unaccepted, or local-first S1 can slip. Then slice 1 stays built and reviewed on its branch. It lands through the landing path that exists then. It needs no code change, because it reads no landing setting.
- **L8.** An edit of the closure starts a new version (D19). From 2026-11-01 to 2026-11-30, 13 commits changed a non-test file of the closure, 8 of them in `cyclestate` (`git log` of 2026-12-01). So the two waves of the bar can need more than two waves of time.

## 12. Open questions

| Id | Question | Recommendation |
|---|---|---|
| T4d-Q1 | The research F4.3 says that the shadow "stopped cycles 11 times". F7 gives 7 stop points in wave 194. Does the owner of PR #1967 correct the research? | Yes. The research then states 11 overs and 7 stop points, 4 of which shipped. |
| T4d-Q2 | D6 changes decision 16 of ADR-0158: a defer in place of a hand-off. Does the operator approve an amendment of ADR-0158 before slice 3 merges? | Yes. Plan D9 already states the defer, and the operator approved the plan on 2026-11-30. |
| T4d-Q3 | D18 sets `MinDecisions` to 3, an assumption. Who sets the final number? | The operator, at the review of slice 2, from the decision counts of the first shadow wave. |
| T4d-Q4 | The overlay has no stage key (D14). A rule of the operator asks for a shadow first. Does the operator accept the overlay with no shadow? | Yes. It changes no verdict, the scorer has no class for it, and a revert is the rollback. If no, the overlay waits for a forecast kind `would_offer` in the stage contract. |
| T4d-Q5 | The plan index lists T4b as the need of T4d. Slices 1 to 5 do not use the size rule of T4b, and slice 6 moves the read of the summary before triage with it. Does the operator approve that slices 1 to 5 go ahead before T4b, and that slice 6 waits for T4b? | Yes. Slices 1 to 5 split nothing, so they need no size rule. |
| T4d-Q6 | Item acceptance 2 says: "a repair round applies the prior diff of the attempt as an overlay before it starts". This spec does not apply a diff. A repair round keeps its worktree, so the prior diff is already its tree (F1). After a conflict, the retry cycle gets the diff as an offer, and the pipeline never applies it (D12). Does the operator accept "offer, never apply" in place of "apply"? | Yes. P4.6 measured "an optional overlay", which is an offer. An apply puts conflict markers in the worktree (design B). If no, slice 5 waits for a new design. |

**Operator approvals.** None on 2026-12-01. The console writes each approval of T4d-Q2 to T4d-Q6, and of the flip, into this section with its date and the words of the operator.

**The acceptance of the item, against this spec:**

| Item acceptance | This spec |
|---|---|
| 1. The red test of the plan: a repair round starts from the prior diff, and the spend limit defers and re-plans | AT7 and AT12 for the prior diff; AT8, AT9 and AT11 for the defer and the re-plan |
| 2. A repair round applies the prior diff as an overlay before it starts (P4.6) | A proposed change, until the operator answers T4d-Q6. AT7: a repair round keeps its worktree, so the prior diff is its tree. A seed starts the retry cycle from the snapshot (F2), and AT11 proves only that the summary reaches that build. AT12: after a conflict, the overlay offers the diff and does not apply it (D12). |
| 3. A cycle that the spend limit stops defers and re-plans with a summary, and never restarts cold | AT8, AT9, AT10, AT11 |
| 4. In shadow, the limit records each cycle that it stops and changes nothing; the record shows if the cycle ships | AT1 to AT6 |
| 5. The limit moves to enforce only when the shadow shows that the stopped cycles do not ship (D9) | section 7, D17 to D21, AT15, AT17 |
| 6. The rollback value returns the limit to shadow; changed functions at 100% coverage | AT16; section 9 |
