# Throughput T4b: triage sends back an item with no interface or with more files than the cap

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T4b (sections 5, 6.1, 6.2, 7 and 8). Research: `docs/research/pipeline-throughput-10x-2026-11.md`, findings F4.1, F4.2, F4.4, P4.1, P4.2 and P4.9, and requirements R9 and R13. Both files are in PR #1967 and are not on `main` yet. ADR: none, because the plan asks for an ADR only for T2b.
>
> Sibling specs, not on `main` on 2026-12-01: T0 at `docs/architecture/throughput-t0.md`, T3b at `docs/architecture/throughput-t3b.md` and T4a at `docs/architecture/throughput-t4a.md`. T3c and T4c have no reviewed spec on 2026-12-01. Section 6 gives what T4b needs from each.
>
> Local substrate: ADR-0177 at `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`, on the branch `cl/local-first-integration`. Its status is Proposed (2026-12-01). GitHub receives only official releases, and all evidence is local.
>
> The rules of each stage key are in [the shadow-stage contract](shadow-stage-contract.md). This file does not repeat them.
>
> **Status:** proposed, 2026-12-01. Revised on 2026-12-01 after review round 1. **Item:** `throughput-t4b-spec-and-size-gate`.

**Terms used throughout:**

- **First round:** the first build of a cycle and the first audit verdict on that build.
- **First-round pass:** the first audit verdict is `PASS` or `WARN`. A `WARN` goes to ship with no repair round (F2).
- **First-round pass rate (FRP):** first-round passes over the cycles that reached an audit verdict.
- **Card:** one entry of `top_n` in `triage-decision.json`. Each lane cycle of the sample had one card (F3).
- **Declared files:** the count of the `files` entries of the card that `triagedecision.DeclaredFilePath` accepts (`go/internal/triagedecision/parse.go:156-165`).
- **Material paths:** `material_paths` of `build-explanation.json`: the files with material change in the base-bound build diff.
- **Work files:** the files of a ship commit outside `.evolve/`, `go/acs/` and `docs/explain/builds/`.
- **Spec gate:** the rule that an item has its requirements, its files and its interface.
- **Size gate:** the rule that a card declares no more files than the cap.
- **Item gate:** both gates together. One decider decides both (D1).
- **Decider:** the pure function that makes the decision of a stage. Its package closure is the decision version of the stage (shadow-stage contract E4).
- **Acting decision:** a decision with `would_send_back=true`.
- **Send back:** triage removes the card from `top_n` and routes the item to the console with a reason. The console splits the item or adds its interface.
- **Bucket:** a range of declared files, for example 1 to 3.
- **Full wave:** a wave whose first cycle ran with the code and the policy value under test.

Ids F, D, AT and Q belong to this file. An id from the plan, the research or a sibling spec has its source name before it, for example "plan D11", "plan Q1" or "T0 D15".

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Dependencies and gaps](#6-dependencies-and-gaps)
7. [Shadow and the enforce bar](#7-shadow-and-the-enforce-bar)
8. [Rollback](#8-rollback)
9. [Acceptance tests, red first](#9-acceptance-tests-red-first)
10. [Build slices](#10-build-slices)
11. [Limits](#11-limits)
12. [Open questions](#12-open-questions)

## 1. Request

The operator approved the 10x plan on 2026-11-30. The plan states T4b in one line: "A task with no interface text or with more than the file cap is split or sent back at triage" (plan, section 6.1). Research R9 gives the rule: "A spec gate, a size gate and an in-pane fast check must follow a measurement."

The plan gives no target for the first-round pass rate. Its section 8 says "set by T4b". It gives the cap as "about three files" (plan, section 6.2, from research P4.1 and P4.2). The console asked T4b to measure the current first-round pass rate and the files of each task, and to set both numbers from that evidence. Section 3 measures them. Section 7 sets them.

## 2. Goals

| Goal | Measure | Target |
|---|---|---|
| G1. Fewer rounds after the first | FRP of the items that the gate passes, in each wave | 0.83 or more (D14). The floor is 0.80 (D15). The baseline is 0.788 (F1). |
| G2. The cap follows the data of this pipeline | the FRP of the items over each count of declared files | the smallest count whose items above it have an FRP below 0.70 (D13) |
| G3. No loss of work size | size-weighted throughput of each wave (D16) | not below the baseline of the shadow waves (plan D11) |
| G4. Each item decision is on record | one decision for each rule and each committed card, with its rule results and its declared files | each committed card of each cycle, at `shadow` and at `enforce` |
| G5. The wave record holds the class of each first-round FAIL | the counts of each class of F8 in each wave | each first-round FAIL has a class |

The order is G4, G2, G1, G5 and G3. G4 comes first, because each later goal reads the decision record.

**The target and the floor.** 0.83 is a goal, an estimate that assumes that the spec rule sends back the investigation items (D14). 0.80 is the floor that the bar of 7.2 and the stop rule of 7.3 check. It is the FRP of the items at or under the cap in F4. The bar asks only for the floor, because the spec rule has no evidence yet (7.1).

## 3. The problem, with measured evidence

**The method.** The sample is each run directory `.evolve/runs/cycle-2560` to `cycle-2741` of the runtime that holds `cycle-state.json`: 169 cycles. Waves 194 and 195 are cycles 2646 to 2741 (T4a, section 3). A pass of `jq` and `awk` read these files on 2026-12-01:

- `signals.ndjson`: the `phase.outcome` lines of build and audit, in order;
- `triage-decision.json`: the card and its `files`;
- `build-explanation.json`: `material_paths`;
- `audit-report.round1.md`, else `audit-report.md`: the `evolve-verdict` comment of the first audit;
- `.evolve/ledger.jsonl`: the ship entries (`role` `ship`, `kind` `agent_subprocess`, `exit_code` 0, `git_head`) and the `ship_error` entries;
- the inbox item of each card, by id, under `.evolve/inbox/`;
- `git show --numstat` of each `git_head`. Each of the 108 heads is an ancestor of `main` at `7e3fd9f188`.

No GitHub CI result is evidence in this file (ADR-0177). The pass was one-time console work. Slice 2 makes it a verb, so that a re-measure runs the same rule (D17). Step 0 of section 10 keeps the inputs of the sample before GC removes them.

**F1** 132 of the 169 cycles reached an audit verdict. 104 passed the first round: 83 `PASS` and 21 `WARN`. The FRP is 104/132 = 0.788. For cycles 2560 to 2645 it is 46/63 = 0.730. For waves 194 and 195 it is 58/69 = 0.841. The other 37 cycles had no build verdict.

*Implication:* about one in five items needs a second round. The rate moves by 0.11 between two samples, so one wave is not a sound base.

**F2** In each of the 132 cycles, exactly one `build verdict=` outcome comes before the first audit verdict. A `WARN` goes to ship: in cycle 2729, `audit verdict=WARN` (seq 203) comes before the first ship error (seq 210). The second build of 2729 came from ship recovery: "recovers by rebuild" (seq 245).

*Implication:* the first audit verdict decides the first round. A later build after a pass is a ship recovery, which T2a and T2b own.

**F3** Each of the 152 cycles with a card had exactly one card. The files of each task:

| Measure | n | p25 | p50 | p75 | p90 | max |
|---|---|---|---|---|---|---|
| Declared files of the card | 152 | 2 | 3 | 4 | 5 | 11 |
| Material paths of the build | 146 | 2 | 3 | 6 | 11 | 43 |
| Work files of the ship commit | 108 | 4 | 8 | 13 | 22 | 99 |
| Production Go files of the ship commit (no `_test.go`) | 108 | 1 | 3 | 5 | 8 | 37 |
| Changed lines in work files of the ship commit | 108 | 166 | 376 | 694 | 1285 | 6585 |

The counts of declared files are 1: 17, 2: 49, 3: 32, 4: 33, 5: 13, 6: 4, 7: 2, 9: 1 and 11: 1.

*Implication:* the median task already declares three files. "About three" of the plan is the median of this pipeline, not a limit on the tail.

**F4** The FRP by declared files:

| Declared files | n | First-round passes | FRP |
|---|---|---|---|
| 1 | 16 | 14 | 0.875 |
| 2 | 43 | 30 | 0.698 |
| 3 | 27 | 23 | 0.852 |
| 4 | 27 | 23 | 0.852 |
| 5 | 13 | 11 | 0.846 |
| 6 or more | 6 | 3 | 0.500 |
| **1 to 3** | 86 | 67 | 0.779 |
| **4 to 5** | 40 | 34 | 0.850 |

Waves 194 and 195 alone give the same shape. The FRP is 36/44 = 0.818 for 1 to 3 files and 21/22 = 0.955 for 4 to 5. It is 1/3 = 0.333 for 6 or more.

*Implication:* the FRP does not fall after three files. It falls after five. A cap of 3 sends back 46 of the 132 items, and their FRP is 37/46 = 0.804. That is not below the FRP of the items under the cap. A cap of 4 sends back 19 items with an FRP of 14/19 = 0.737. A cap of 5 sends back 6 items with an FRP of 3/6 = 0.500.

**F5** The FRP by material paths, the size after the build:

| Material paths | n | First-round passes | FRP |
|---|---|---|---|
| 0 to 3 | 73 | 60 | 0.822 |
| 4 to 5 | 26 | 23 | 0.885 |
| 6 to 10 | 20 | 14 | 0.700 |
| 11 or more | 13 | 7 | 0.538 |

*Implication:* the real size of the change shows the same knee after five files. Research P4.2 says that this relation is correlational. The local data agrees in direction.

**F6** The declared count is an estimate. In 52 of the 132 cycles, the material paths are more than the declared files. In 28 they are equal, and in 52 they are fewer. 9 of the 126 audited cards with 5 or fewer declared files had more than 10 material paths. These are cycles 2564, 2584, 2587, 2595, 2669, 2672, 2683, 2717 and 2732.

The `files` of the item predict less than the card. For 3 items with 6 or more item files, the FRP is 3/3. The card declared more files than the item in 52 cycles, and fewer in 17. For example, item `split-cmd-evolve-gccmd` names 2 files, and its card in cycle 2688 names 11.

*Implication:* the gate must read the card, which triage writes after it reads the code. A gate before the claim sees only the item (section 4). But 9 of the 13 changes with more than 10 material paths declared 5 files or fewer. No gate at triage sees them (section 11).

**F7** The shadow spend limit `CYCLE_SPEND_LIMIT` fired in 60 of the 169 cycles. The share of the audited cycles where it fired, by declared files:

- 1 to 3 files: 35 of 86 (0.41);
- 4 to 5 files: 20 of 40 (0.50);
- 6 or more files: 5 of 6 (0.83).

*Implication:* the items over five files also cost the most model time. This supports the cap of D13 from a second measure.

**F8** The first-round FAILs have four classes. The class comes from the reason of the `audit verdict=FAIL` outcome:

| Class | Count | Reason text |
|---|---|---|
| Auditor FAIL | 16 | `audit verdict=FAIL` with no suffix |
| Integration tier | 9 | `audit verdict=FAIL: the integration tier ...` |
| EGPS red | 2 | `audit verdict=FAIL: EGPS: red_count=1 ...` |
| Evidence | 1 | `audit verdict=FAIL: closure claim without a citation ...` |

The 16 auditor FAILs carry their defects in the `evolve-verdict` comment. Their `failure.class` is `code-audit-fail` in each case, so it gives no class. Our reading of the first defect (H1) of each, as synthesis:

- **Acceptance not delivered, 9:** cycles 2560, 2579, 2622, 2683, 2703, 2705, 2717, 2723 and 2736.
- **A defect in the change, 4:** cycles 2575, 2610, 2710 and 2739.
- **Test integrity, 3:** cycles 2632, 2688 and 2731.

*Implication:* the largest class is an acceptance that the change did not deliver. The spec gate aims at that class. The integration tier class is host work for T3c and T4c. Research F4.4 says that no part of the pipeline counts these classes today.

**F9** Each item states its requirements, but no item states an interface. 151 of the 152 claimed items had at least one `acceptance` line and at least one `files` path. `inboxbatch.Item` has no interface field (`go/internal/inboxbatch/item.go:23-58`). On 2026-12-01, `.evolve/inbox/` held 317 open items. Of these, 21 name more than five files, and 8 have no acceptance. 41 have no files, and none has an interface field.

*Implication:* a rule that asks only for acceptance changes almost nothing. The interface is the part of research P4.1 that the items lack.

**F10** The items that ask for an investigation fail more. Nine cycles ran items of the family `latency-wave-breach-from-wave-N`, and 4 of 9 passed the first round. Five of the 28 first-round FAILs of F8 are in this family: four auditor FAILs and the one evidence FAIL. Item `latency-wave-breach-from-wave-173` has this fix text: "Run evolve wave latency --wave 192, find where the live lanes or the host gate time went, and fix the cause at its source." Its first acceptance line is "evolve wave latency --check reports the newest wave ok or left out."

A word test on the fix text, for "find", "investigate", "measure", "diagnose", "root cause" or "where", matched 15 items. Their FRP is 8/15 = 0.533, against 96/117 = 0.821 for the other items. But 3 of the 15 matches are not investigations: cycles 2621, 2638 and 2640.

*Implication:* the change of an investigation item is not known when the item is filed. It has no interface to state. A word test finds this class, but it gives false matches, so it cannot be the gate (section 4).

**F11** The code has three patterns that the gate can reuse, and one that it must not copy:

- **A route at triage.** `routeTopNCards` moves a card on a protected surface from `top_n` to `escalate_block` (`go/internal/phases/triage/triage.go:323-338`). It calls `triagedecision.ApplyRoutes` (`go/internal/phases/triage/protected_route.go:68-92`, `go/internal/triagedecision/derive.go:200-230`). The diagnostic text says "routed to the console by the host (escalate_block), not committed" (`protected_route.go:146`).
- **A reviewer at triage.** `CapReviewer.Review` reads the triage report and the decision file of the workspace (`go/internal/triagecap/reviewer.go:60-119`). At a stage other than `enforce`, it logs "would-block" and approves (`:101`). `cmd_cycle.go` adds it to the reviewer chain (`go/cmd/evolve/cmd_cycle.go:656-658`). `ReviewInput` gives the reviewer `Cycle`, `RunID`, `Workspace`, `ProjectRoot` and `Signals` (`go/internal/core/reviewer.go:12-32`). `ChainReviewers` stops at the first reviewer that does not approve (`core/reviewer.go:104-113`).
- **A typed stage field.** `comment_floor.history_stage` has the type `config.GateStageSetting` (`go/internal/policy/budgets_recovery.go:173`). Its JSON reader refuses a word other than `off`, `shadow` or `enforce` (`go/internal/config/gate_stage_setting.go:10-20`).
- **Not a pattern to copy.** `workflow.cycle_spend` holds limits with a range check (`go/internal/policy/workflow_cycle_spend.go:30-54`), and the gate reuses that range check. But its `Stage` field is a plain `string` (`workflow_cycle_spend.go:13`). The key has four rows in the violation baseline of `go/internal/gateregistry/stage_contract_ratchet.json`, and one of them is `string-typed-stage`. A new key with a plain string stage fails `TestNoStringTypedStageField`.

*Implication:* the gate needs no new route writer and no new stage pattern. Its two stage fields use `config.GateStageSetting`.

**F12** A send-back costs less than one round. `evolve wave latency --cycles 2646-2741 --json` gives these phase times:

| Phase | Spans | Time | Mean for each span |
|---|---|---|---|
| scout | 89 | 3928.5 s | 44.1 s |
| triage | 89 | 3700.3 s | 41.6 s |
| build | 127 | 479730.6 s | 62.96 min |
| audit | 143 | 154828.9 s | 18.0 min |

*Implication:* a card that triage sends back costs about 1.4 minutes of scout and triage. A second round costs about 81 minutes of build and audit, before the host work of ship.

**F13** The plan index puts T3c as the need of T4b (plan, section 6.1). The plan order gives the reason: "A repeat round costs less once floors are cached and scoped" (plan, section 7, item 7). The gate reads item fields and the card. It reads no test result.

*Implication:* the dependency is an order of value, not a technical need. The shadow of T4b needs nothing from T3c.

**F14** `go/internal/cyclespend/limits.go` holds the spend limits and `Judge` (`limits.go:20-40`). The plan lists it under T4b and under T4d (plan, section 6.2). The spend gate of T4d defers and re-plans a cycle. T4b reads no spend value.

*Implication:* T4b changes no line of `limits.go`. F7 uses its signal only as evidence.

**F15** The decision version of a stage is a digest of the module-local closure of its `Closure` packages. `hashClosure` walks the closure with `go list -deps` and `ModuleLocalReach` (`go/internal/stageevidence/version.go:134-144`, `:163-188`). It hashes the Go files that are not tests (`version.go:137`). `Score` does not count a record of another version (`go/internal/stageevidence/score.go:314`). `go list -deps` at head `8c239d5e60` gives these closures:

| Package | Module-local packages in the closure | Commits that changed a non-test Go file of the closure, 2026-11-17 to head `8c239d5e60` (2026-11-30) |
|---|---|---|
| `internal/triagecap` | 163 | 165 |
| `internal/core` | 150 | not measured |
| `internal/inboxbatch` | 37 | 75 |
| `internal/triagedecision` | 3 (`atomicwrite`, `committedset`, `triagedecision`) | 1 |

*Implication:* a decider that imports `triagecap`, `core` or `inboxbatch` gets a new version several times each day, and its evidence starts again each time. The shadow-stage contract D6 names this fault: a large closure "can keep `MinDecisions` out of reach". The decider must sit in a leaf whose closure is `triagedecision` and its two leaves.

**F16** A new stage key with a signal must pass four tests that a lane cannot change, because each is on the protected surface:

- `TestRegistryRatchet` fails when the ratchet has fewer entries than the registry: "add each new entry to the ratchet" (`go/internal/gateregistry/stage_contract_ratchet_test.go:59-61`). The ratchet has 55 entries, 87 violations and `baseline_ceiling` 87 (`stage_contract_ratchet.json`, read on 2026-12-01).
- `TestStageSeeds_PinTheDescriptorOfEachPopulatedRow` compares each seed row with a hand-pinned table (`go/internal/gateregistry/stage_conformance_test.go:478-518`). A new row with a signal fails until the table has its row.
- `emitSiteProblem` reads the body of the emit function (`stage_conformance_test.go:69-77`). The body must name the `Ref` constant or the code literal of the row. It must hold each field of the row as a string literal. A non-test file in the same directory must call the function (`:90`). A generic function that takes the code as a parameter fails `no-emit-site`.
- `probeFor` sets `enforce` for each key whose default is not `enforce` (`go/internal/policy/stage_keys_test.go:96-104`). `policyWith` calls `t.Fatalf` when `policy.Parse` fails (`:128`). A key that refuses `enforce` needs its own row in `effectiveStageProbes` (`:83`).

The seed row has no promotion field (`stageSeed`, `go/internal/gateregistry/seed_stages.go:16-22`), and each of the 55 ratchet entries has promotion numbers of 0.

*Implication:* slice 1 changes five protected files, each with a known diff (5.6).

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. A judge after triage, with a route to the console | A pure decider reads the item and the card after the triage phase. At `shadow` it records. At `enforce` it routes the card to the console through `triagedecision.ApplyRoutes`. |
| B. A filter on the lane menu, before the claim | The judge runs in `PartitionLaneMenu` (`go/internal/inboxmover/dispatchability.go:125-140`), as `deferCompanions` does (`:100-123`). An item that fails goes to the console list. |
| C. A refusal at intake | `evolve inbox add` and `evolve inbox lint` refuse an item that fails (`go/internal/cli/inboxcmd/cmd_inbox.go:306-319`). |
| D. Repair in the lane | A failed item turns on the build-planner phase, which writes the interface. `Classify` of that phase checks only for an empty file today (`go/internal/phases/buildplanner/buildplanner.go:67-73`). |
| E. A word test or an LLM grade | Triage grades the item with the word test of F10, or the triage agent rates the spec. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reason of each score is below the table.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| Reads the size that predicts (F6) | 5 | 2 | 2 | 5 | 4 |
| Catches the investigation class (F10) | 4 | 4 | 4 | 2 | 3 |
| One record for each item, joined to its outcome (G4) | 5 | 2 | 1 | 4 | 4 |
| Low cost of a send-back (F12) | 4 | 5 | 5 | 2 | 4 |
| Deterministic and testable (plan D4, project rule 5) | 5 | 5 | 5 | 2 | 1 |
| Reuse of built parts (F11) | 5 | 4 | 3 | 3 | 2 |
| Size of the first slice | 4 | 4 | 3 | 2 | 3 |
| **Total** | **32** | **26** | **23** | **20** | **21** |

**Why each score.**

- **Size.** Only A and D run after triage has read the code and written the card. B and C see the `files` of the item, and the item undercounts (F6). E reads the card, but its spec grade is a guess.
- **Investigation class.** A, B and C read the explicit interface field of D3, and an investigation item cannot fill it. D asks the lane to write the interface, so the investigation stays in the lane. That is the failure of F10.
- **Record.** A records once for each card of each accepted triage report. B runs at seven call sites of the menu, each several times (section 5.6). C runs once at filing, before any outcome exists.
- **Cost.** B and C cost nothing in a lane. A costs about 1.4 minutes for each send-back (F12). D costs a full planner phase.
- **Deterministic.** An LLM grade is not a gate: the grader is the agent that the gate checks. The word test gave 3 false matches in 15 (F10).
- **Reuse.** A reuses the route of the protected surface, the reviewer chain and the typed stage field (F11).

**Why A wins.** A reads the card, which is the only size that predicts the first round (F4, F6). It gives one decision record for each card, joined to its first-round outcome, which the enforce bar needs (section 7). It reuses the route that triage already uses for a protected card.

**What changes our mind.**

- We add B as a later slice, with the same decider, if the send-back share at `enforce` passes 5% of the claimed items. B then saves the lane time of those claims.
- We add C as a WARN at intake if more than half of the new items have no interface for two waves after slice 1.
- We drop the size gate if the shadow record shows an FRP of 0.70 or more for the items over the cap.

## 5. The design

### 5.1 The flow

```mermaid
flowchart TD
  T[Triage writes the report and triage-decision.json] --> C[Classify: the protected route of today]
  C --> O[Reviewer chain: each other reviewer approves]
  O --> R[Last reviewer: itemgatereview.Reviewer]
  R --> L[Load the committed cards and their items]
  L --> J[itemgate.Judge: spec rule and size rule]
  J --> E[emitSpecDecision and emitSizeDecision]
  E --> M{stage of the rule}
  M -->|shadow| P[Change nothing]
  M -->|enforce and the rule fails, slice 3| S[StageActor port: ApplyRoutes moves the card to escalate_block]
  S --> K[The console splits the item or adds its interface]
  P --> B[TDD, build, audit as today]
  M -->|enforce and the rule passes| B
```

The reviewer is the last reviewer of the chain. `ChainReviewers` stops at the first refusal (`core/reviewer.go:104-113`), so the reviewer judges only a triage report that each other reviewer approved. The cards of a refused report do not go on, so they need no decision. A second triage after a refusal therefore gives no second decision (D10).

### 5.2 The policy

| Key | Type | Values | Default | Rollback value |
|---|---|---|---|---|
| `workflow.item_gate.spec.stage` | `config.GateStageSetting` | `off`, `shadow`, `enforce` | `shadow` | `shadow` |
| `workflow.item_gate.size.stage` | `config.GateStageSetting` | `off`, `shadow`, `enforce` | `shadow` | `shadow` |
| `workflow.item_gate.size.max_files` | integer | 1 to 20 | 5 | the last value with a green shadow record |

Each stage key is a key of the shadow-stage contract, with a row in the stage registry (D7). The two rules have two keys, so that each rule enforces on its own evidence (D6). Slice 1 refuses `enforce` at policy load, because the send-back actor comes in slice 3 (D8). The policy subtree of the size key is `workflow.item_gate.size`, because `subtreeOf` drops the last segment of the key (`seed_stages.go:149`).

The default of 5 is the constant `itemgate.DefaultMaxFiles`, inside the closure of the decider, and `policy` reads it. A change of the default or of a `max_files` that `policy.json` sets therefore gives a new decision version (shadow-stage contract E4). At the flip, the console pins `max_files` in `.evolve/policy.json`, a protected file.

### 5.3 The interface field

Slice 1 adds the field `interface` to `inboxbatch.Item`, with the tag `json:"interface,omitempty"`: a list of entries. Each entry names one thing that the change adds or changes, with a prefix for its class:

| Prefix | Class | Example |
|---|---|---|
| `go:` | a Go package symbol, with its signature when it is a function | `go:internal/itemgate.Judge(in Input, c Config) Decision` |
| `cli:` | an `evolve` verb and its flags | `cli:evolve wave latency --json .base.first_round` |
| `policy:` | a policy key | `policy:workflow.item_gate.size.max_files` |
| `signal:` | a signal code | `signal:TRIAGE_SIZE_GATE` |
| `file:` | a file and the part of it that changes | `file:docs/architecture/throughput-t4b.md#7` |

The prefix makes the check deterministic: the decider reads a prefix, not prose. An item of `deliverable_kind` `document` (`go/internal/config/vocabulary.go:79`) can name only `file:` entries. Each other item needs at least one entry that is not `file:`. A `file:` entry alone tells the builder where, not what.

**The edit path.** `RoleOf` gives an unlisted key the owner `AuthorOwned` (`go/internal/inboxbatch/fieldowner.go:141-146`), and `evolve inbox edit` refuses a field that the curator does not own (`go/internal/inboxmover/lifecycle/edit.go:148-152`). Slice 1 therefore adds `"interface": curated(ListValue)` to `fieldRoles` (`fieldowner.go:96`). The console can then add the field to an open item with `evolve inbox edit`, and no item needs a hand edit (Q7).

**A side effect on routing.** `mentionedFiles` scans each authored field of an item. It skips only `files`, `injected_by` and the stamps (`go/internal/inboxbatch/item.go:229-274`), so it scans an `interface` entry as it scans a path in `summary`. For an item with no `files`, an entry with the full repository path of a protected file routes the item to the console (`go/internal/inboxbatch/consoleroute.go:80-84`). A `go:` entry such as `go:internal/x.Y` has no leading `go/`, so it does not route. The routing is intended.

### 5.4 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | The decider is the leaf package `go/internal/itemgate`, with `Judge(in Input, c Config) Decision`. `Input` is a plain value: `Acceptance`, `ItemFiles`, `Interface` and `CardFiles` (each `[]string`), `IsDocument` and `ItemFound` (each `bool`). `Config` holds `MaxFiles`. The package imports no module package other than `triagedecision`, and it reads no file and no clock. The adapter `go/internal/itemgatereview` holds the reviewer, the loads and the two signal codes with their emit functions. It computes `IsDocument` with `config.DeliverableKindDocument` (review round 3, accepted). | F15: the closure of `itemgate` is 3 packages, with 1 commit in 14 days. Shadow-stage contract D6, E4, S2 and S5. | One package: the reviewer imports `core` and `triagecap`, so the closure is 163 packages. `Judge(it inboxbatch.Item, ...)`: the closure is 37 packages, with 75 commits in 14 days. The decider inside `triagecap`: the same 163 packages, and `triagecap` is the capacity clamp of a gate outside the stage list (`go/internal/policy/stage_keys_test.go:14-17`). |
| D2 | The spec rule fails for each absent part: `spec:no-acceptance`, `spec:no-files` or `spec:no-interface`. It lists each reason that holds. `spec:no-files` holds when the count of D4 is 0. | F8, F9, F10. One count of files serves both rules. | One reason only: the console then fixes one part and the item fails again. `Item.DeclaredSurface()` (`item.go:108`) for "has files": it is the routing rule of `inboxbatch`, it reads the item only, and it is outside the closure. |
| D3 | The interface rule reads the field `interface` with the prefixes of 5.3. An entry with an unknown prefix, or an empty value, does not count. | F9, F10, research P4.1 | The word test of F10: 3 false matches in 15. An LLM grade: the grader is the agent that the gate checks. |
| D4 | The size rule counts the `CardFiles` entries that `triagedecision.DeclaredFilePath` accepts. When it accepts none, the rule counts the `ItemFiles` entries that the same function accepts, and it records `size_source=item`. It fails with `size:files>cap` when the count is more than `MaxFiles`. One path rule serves both lists, and it is inside the closure. | F4, F6. The measure of F3 and F4 uses this rule for the card. | The `files` of the item first: it undercounts (F6). The union of both: the union of F4 was not measured, so the cap of D13 does not apply to it. `inboxbatch.declaredTokens` for the item (`item.go:186-194`): it is the routing rule of the surface, it strips line locators, and it is outside the closure. A second rule then gives a second count for one list. |
| D5 | `triagecap` exports `CommittedCards(artifact, companionPath string) []Card`, with `Card{ID string; Files []string}` in the order of `top_n`. A companion that parses and holds the key `top_n` is the truth. An empty or `null` list then gives zero cards. The prose is the fallback for a companion that is absent, does not parse or has no `top_n` key (review round 3, accepted). `committedCards` and `companionCards` take this rule (`go/internal/triagecap/cardfiles.go:60-79`, `:81-109`). `MissingCardFilesWarning` then gives no warning about a routed card. | The protected route empties `top_n` (`triage.go:307`, `ApplyRoutes`). Today `companionCards` returns false for an empty `top_n` (`cardfiles.go:92`), and the prose still lists the routed cards. One reader serves both callers. | A map from id to files: it loses the order, so the emit order is not deterministic. A second reader of `triage-decision.json`: two readers of one file can disagree. |
| D6 | Two stage keys: `workflow.item_gate.spec.stage` and `workflow.item_gate.size.stage`. Each rule has its own signal: `TRIAGE_SPEC_GATE` and `TRIAGE_SIZE_GATE`, each emitted by its own function. | The size rule has evidence now (F4, F7). The spec rule has none until items carry the field (F9). F16: each row has one emit site. | One key for both: the size rule then waits for the evidence of the spec rule. A list of active rules in one key: a second control inside a stage key. One emit function for both codes: it fails `no-emit-site` (F16). |
| D7 | Each key gets a row in `stageSeeds` (`seed_stages.go:24`), with its signal, its emit site in `internal/itemgatereview/signals.go`, its fields and the closure `internal/itemgate`. Each key also gets a ratchet entry and a row of the pin table (5.6). | F16. `TestEveryStageKeyHasRegistryEntry` and the rules of `stage_conformance_test.go:20-26`. | A key outside the stage list, as T4a D14: these keys have a real shadow value. The closure `internal/itemgatereview`: F15. |
| D8 | In slice 1, the policy refuses `enforce` on both keys, with an error that names slice 3. | Shadow-stage contract S3: no enforce value without an enforce path. Project rule: fail loudly. | Accept `enforce` and do nothing: the policy then claims a behavior that the code does not have. |
| D9 | The reviewer `itemgatereview.Reviewer` runs for the phase `triage` only, as the last reviewer of the chain. It reads the cards with `CommittedCards` (D5). It loads the open items and the items of `processing/cycle-N` with `inboxbatch.ScanOpenAndClaimed(inboxDir string, cycle int)`, and `unifiedInbox` (`go/internal/phases/triage/unified.go:55-70`) calls the same function. The composition root gives the reviewer the block `workflow.item_gate` of the loaded policy. | F11. The reviewer has `Signals`, `Cycle` and `RunID` (`core/reviewer.go:12-32`). One loader for one inbox. | The `Classify` hook of triage: it has no signal center. A step in `core`: more wiring for the same input, in a protected file. A copy of `unifiedInbox`: two loaders can disagree. |
| D10 | The reviewer emits one decision for each rule and each card of a triage report with the verdict `PASS` that the chain approves. A report with another verdict gets no decision, because `reviewWithCorrections` runs the chain for each verdict but `SKIPPED` (review round 3, accepted). Because it is the last reviewer, a refused report gives no decision (5.1). Slice 2 writes at most one chain record for each cycle, card and rule. The reader of `base.first_round` takes the first decision of each cycle, card and rule, which is the one that the chain holds. | F11: `ChainReviewers` stops at the first refusal. Shadow-stage contract E2 and E3. | The reviewer before `CapReviewer`: each re-run of triage after a refusal gives a second decision, and the chain counts both. A dedupe in the scorer: the chain then holds records that the verdict drops. |
| D11 | At `shadow`, the reviewer approves and changes no file. At `enforce` (slice 3), the registry entry holds the `Enforce` function value, and the composition root injects it into the reviewer through a `StageActor` port. The actor routes the card through `triagedecision.ApplyRoutes` with the reason `item-gate: <reasons>`. The reviewer then approves. | Shadow-stage contract S3 and D6. F11: the route of a protected card. F12: a send-back costs about 1.4 minutes. | An enforce branch inside the reviewer: S3 asks for the port. A REVISE verdict: the triage agent cannot split an item or add its interface. A cycle FAIL: it charges the item a failure that its author owns. |
| D12 | A card with no inbox item is not a spec failure. The spec signal has `item_found=false`, `would_send_back=false` and the reason `spec:item-not-found`, and the reviewer prints one WARN line. The size rule judges the card alone. Slice 2 writes no spec record for such a card, so it is not in the bar of 7.2. The verdict of triage does not change for such a card at any stage. | Triage can commit a card that no item backs, for example a branch of `carryforward_candidates` (`triage.go:158`). | `spec:item-unreadable` with `would_send_back=true`: it adds false decisions to the record, and at `enforce` it routes work that is legitimate. A silent pass: the record then has a hole that nobody sees. |
| D13 | The first value of `max_files` is 5. The cap is the smallest count c such that the items with more than c declared files have an FRP below 0.70. | F4: above 3 files the FRP is 0.804, above 4 it is 0.737, and above 5 it is 0.500. F5 and F7 agree. A rule on single buckets is not stable: bucket 2 gives 0.698, and buckets 3 to 5 give more than 0.84. | 3, as the plan says: the 46 items over 3 have an FRP of 0.804 (F4). The cap then sends back good work and lowers size-weighted throughput. |
| D14 | The target of the plan row "First-round pass rate" is 0.83 for the items that the gate passes. | Synthesis. The sample of F1 less the 6 items over the cap and the 9 cycles of the latency family of F10 has 117 items. Their FRP is 97/117 = 0.829. This estimate assumes that the spec rule sends back the investigation items. | 0.90: the estimate gives 0.829, so 0.90 asks for a gain that the evidence does not show. The baseline of 0.788: it asks for no gain. |
| D15 | The floor of the passed group is 0.80, and the bucket target of D13 is 0.70. 0.80 is the FRP of the items at or under the cap, 101/126 = 0.802. 0.70 is that floor less 0.10. 0.10 is one standard error of a bucket of 16 items at that rate. | F4: buckets of 13 to 43 items. | The FRP of the items under the cap as the bucket target: each bucket then fails about half the time by chance. |
| D16 | The size of a ship is its changed lines in work files. Size-weighted throughput of a wave is the sum of these sizes over the wall-clock hours of the wave. | Plan D11 and research R13. T0 Q4 leaves the measure with no owner and no definition. | Lines of all files: `go/acs/` and `.evolve/` are records of the pipeline, not work. Ship count: the plan rejects it (plan, section 3, non-goals). |
| D17 | Slice 2 adds `base.first_round` to the frame of T0 in `evolve wave latency` (T0 D15 to D17). It gives the FRP by bucket and by rule verdict, the class counts of F8 and the measure of D16. | P4.9: the cap is re-measured. Project rule: no scratch script; build the verb. | A one-time script: each re-measure then rebuilds the method. |
| D18 | `base.first_round` also replays the cycles before slice 1 from the snapshot of step 0 (section 10). The replay is an offline line of `base.first_round`. `evolve stage verify` does not count it. It informs the cap of D13, not the verdict of a flip. | F1: the sample of 132 cycles. Shadow-stage contract E3: the verdict is a pure function of the chain. `TestLateDecisionIsRecordedAndNotCounted` refuses a record that comes after its seal. | The replay as chain evidence: it is written after the seal of each cycle, so the contract refuses it. No replay: the cap then has no evidence until the shadow waves end. |
| D19 | One home for each item predicate. `itemgate.AcceptanceLines(lines []string) int` counts the acceptance lines that are not blank. `evolve inbox lint` calls it in place of `hasAcceptance` (`go/internal/cli/inboxcmd/cmd_inbox.go:332-339`), which goes. "Has files" is the count of D4 (D2). The inbox load is `inboxbatch.ScanOpenAndClaimed` (D9). Two filing rules refuse any blank line and stay outside slice 1: `go/internal/inboxfile/inboxfile.go:192` and `go/internal/inboxmover/lifecycle/file.go:199`. | Hard rule: never duplicate logic. Shadow-stage contract S5. The predicate of the decider must be inside its closure (F15). | A `HasAcceptance` in `inboxbatch`: the decider cannot import `inboxbatch` (D1), so the rule then has two homes. |
| D20 | Slice 2 states the bar of 7.2 as `Promotion` data, scored by an item-gate scorer in `stageevidence`. A false stop is an acting decision whose first round passed. An escape is a decision that does not act and whose first round failed. | Shadow-stage contract §4.2 and S4: the condition for `ready` is structured data, and the ratchet holds it. | Lines that only the console reads: a flip then rests on a claim that `evolve stage verify` cannot check. |

### 5.5 Data

**The decision signals.** `TRIAGE_SPEC_GATE` and `TRIAGE_SIZE_GATE`, one for each committed card, in the module `triage`. `emitSpecDecision` emits the first and `emitSizeDecision` the second, both in `internal/itemgatereview/signals.go`. The body of each function names its own code constant and holds each field of its row as a string literal (F16).

| Field | `TRIAGE_SPEC_GATE` | `TRIAGE_SIZE_GATE` | Values |
|---|---|---|---|
| `stage` | yes | yes | `shadow` or `enforce` |
| `item` | yes | yes | the id of the card |
| `would_send_back` | yes | yes | `true` or `false` |
| `sent_back` | yes | yes | `true` at `enforce` when the route was written, else `false` |
| `reasons` | yes | yes | the reasons of D2, D4 or D12, joined with `;` |
| `item_found` | yes | no | `false` when no item backs the card (D12) |
| `acceptance_lines`, `interface_entries` | yes | no | the counts that the spec rule read |
| `declared_files`, `size_source`, `cap` | no | yes | the count of D4, `card` or `item`, and `max_files` |

The `Fields` of each registry row are the fields of its column. The severity is INFO for a pass and WARN for a fail. The Kind is `gate.passed`, as the `CapReviewer` signals use (`go/internal/triagecap/signals.go:28-35`). Slice 3 uses `gate.rejected` for a card that was sent back.

**The first-round record.** Slice 2 reads, for each cycle: the decisions above, the first `audit verdict=` outcome of `signals.ndjson`, and the class of F8 from its reason text. It writes no new file.

### 5.6 Files

**Slice 1, the files that are not protected:**

| File | Change |
|---|---|
| `go/internal/itemgate/` (new) | `Input`, `Config`, `Decision`, `Judge`, `AcceptanceLines` and the prefixes of 5.3 |
| `go/internal/itemgatereview/` (new) | the reviewer of D9 to D12, the codes `TRIAGE_SPEC_GATE` and `TRIAGE_SIZE_GATE`, and `emitSpecDecision` and `emitSizeDecision`, shadow only |
| `go/internal/inboxbatch/item.go` | the field `Interface []string` with the tag `json:"interface,omitempty"` |
| `go/internal/inboxbatch/fieldowner.go` and `fieldowner_test.go` | `"interface": curated(ListValue)`. `TestFieldsOwnedBy_ListsEachOwnersExactKeysSorted` (`:77`) and `TestRoleOf_EachCuratedFieldCarriesTheShapeAnEditParses` (`:63`) name the new key. |
| `go/internal/inboxbatch/dir_scan.go` | `ScanOpenAndClaimed` (D9) |
| `go/internal/phases/triage/unified.go` | `unifiedInbox` calls `ScanOpenAndClaimed` |
| `go/internal/cli/inboxcmd/cmd_inbox.go` | the lint calls `itemgate.AcceptanceLines`, and `hasAcceptance` goes (D19) |
| `go/internal/triagecap/cardfiles.go` | `Card`, `CommittedCards` and the companion rule of D5 |
| `go/internal/policy/workflow_item_rules.go` (new; a file name with `gate` fails the protected-surface name scan), `workflow.go` and `patch.go` | the block `workflow.item_gate`, its two `config.GateStageSetting` fields, its range check, its defaults and the refusal of D8. `max_files` is a `*int`, as in `CycleSpendPolicy`, so that an explicit 0 is refused and a probe that leaves it absent still parses. `patch.go` adds the check to the list of `WorkflowPolicy.validate` (`go/internal/policy/patch.go:77`). |
| `go/cmd/evolve/cmd_cycle.go` | the helper `triageReviewers(cfg, handoffJudge, gate)` holds the capacity, top-n and handoff reviewers of today and adds the item gate reviewer last. `wireOrchestratorDeps` calls it, so the function gets shorter. The function was at its allowance of 181 lines in `go/internal/sizeratchet/offenders.json`. That file does not change (review round 3, accepted). |
| `docs/architecture/policy-config.md`, `docs/operations/runtime-reference.md`, `docs/architecture/packages/internal-itemgate.md` (new), `docs/architecture/packages/internal-itemgatereview.md` (new), `docs/architecture/signal-codes.md` (generated by `evolve signals codes generate`) | the block, the field, the two package notes and the two codes |

`go/internal/policy/strict_keys.go` and `core.go` are protected (`integrity_surface.go:298-299`), and slice 1 changes neither. `refuseUnknownKeys` walks the type `Policy` by reflection (`strict_keys.go:23-34`), so the new block needs no line there. Slice 1 imports the protected `triagedecision` (`:141`) and calls `core.ChainReviewers` (`core/reviewer.go`, `:120`), and it changes no line of either. `cmd_cycle.go` is not protected: the rationale at `integrity_surface.go:221` calls it lane-editable.

**Slice 1, the protected files.** `IsProtectedSurface` matches each of these paths, so a console build takes slice 1 (Q3).

| Protected file | Manifest entry (`go/internal/guards/integrity_surface.go`) | The exact expected diff |
|---|---|---|
| `go/internal/policy/stage_keys.go` | `/go/internal/policy/stage_keys` (`:274`) | 2 readers in `stageReaders` (`:163`), one for each key. `EffectiveStages` fails for a key with no reader. |
| `go/internal/policy/stage_keys_test.go` | `/go/internal/policy/stage_keys` (`:274`) | 2 rows in `effectiveStageDefaults` (`:19`), each `"shadow"`. 2 rows in `effectiveStageProbes` (`:83`), each `{set: "off", want: "off"}`, because the default probe sets `enforce` and D8 refuses it (F16). |
| `go/internal/gateregistry/seed_stages.go` | `/go/internal/gateregistry/` (`:270`) | 2 rows in `stageSeeds` (`:24`). The file imports `itemgatereview` for its `Code` constants, or `signalcenter.IsRegistered` fails in the test binary. Each row has the key, the signal, the emit site, the fields of 5.5 and the closure `internal/itemgate` |
| `go/internal/gateregistry/stage_conformance_test.go` | `/go/internal/gateregistry/` (`:270`) | 2 rows in the pin table of `TestStageSeeds_PinTheDescriptorOfEachPopulatedRow` (`:478-518`), equal to the 2 seed rows |
| `go/internal/gateregistry/stage_contract_ratchet.json` | `/go/internal/gateregistry/` (`:270`) | 2 entries (55 to 57). Each lists the 7 rules of `stage_conformance_test.go:20-26`, its signal, its fields and its emit site. Each promotion number is 0, as in each of the 55 entries today (F16). No new violation, and `baseline_ceiling` stays at 87. |

**Later slices:**

| File | Change | Slice | Protected |
|---|---|---|---|
| `go/internal/lanetime/`, `go/cmd/evolve/cmd_wave_latency.go` | `base.first_round` and the replay (D17, D18) | 2 | no |
| `go/internal/stageevidence/` | the item-gate scorer, its entry in `ScorerFor` (`score.go:191-193`), a first-round field in `Outcome` (`score.go:97-105`) and the rate form of `Score` (7.2) | 2 | yes, `:271` |
| `go/internal/gatecontract/` | the four new `Promotion` fields of 7.2 | 2 | yes, `:269` |
| `go/internal/gateregistry/` | a promotion field in `stageSeed`, the numbers of 7.2 in the 2 rows and the 2 ratchet entries, the ratchet directions of the new fields | 2 | yes, `:270` |
| `go/internal/core/reviewer.go` and `go/internal/core/correction_exhaustion.go` | a recorder field in `ReviewInput`, which `reviewInputFor` (`correction_exhaustion.go:25`) fills from `recordStage` (`core/stage_evidence.go:68`) | 2 | `reviewer.go` yes, `:120` |
| `go/internal/core/stage_evidence.go` | the once rule of D10: one record for each cycle, card and rule | 2 | yes, `:272` |
| `go/internal/itemgatereview/`, `go/internal/gateregistry/seed_stages.go`, `go/cmd/evolve/cmd_cycle.go`, `go/internal/policy/workflow_item_rules.go` | the `StageActor` port and the `Enforce` value of D11, and `enforce` accepted | 3 | `seed_stages.go` yes, `:270` |
| `go/internal/inboxmover/dispatchability.go` | design B, if section 4 asks for it | 4 | no |

The menu of design B has seven production call sites. `RankLaneMenu` has five: `cmd_inbox.go:170`, `orchestrator/supply.go:93`, `triage.go:189`, `triagecap/preempt.go:53` and `triagecap/wave_seed.go:34`. `PartitionLaneMenu` has two more: `cmd_cycle.go:914` and `cmd_inbox_rank.go:129`.

### 5.7 Failure modes

| Failure | Behavior | Evidence |
|---|---|---|
| The block `workflow.item_gate` is not valid: a value out of range, a stage word that is not known, or `enforce` in slice 1 | The policy load refuses it with an error that names the key, as for each block. | AT6 |
| `triage-decision.json` is absent, does not parse or has no `top_n` key | `CommittedCards` reads the report prose (D5). The reviewer adds no warning of its own. `CapReviewer` already warns about a companion that does not parse (`warnMalformedCompanion`, `go/internal/triagecap/signals.go:25`). | AT9 |
| The inbox cannot be read | The reviewer prints one WARN line that names the load fault, records no decision and approves. A warning of the scan about one item goes to the log. | AT10 |
| The triage report has a verdict other than `PASS` | No decision, and the reviewer approves (D10). | AT8 |
| The companion parses with an empty `top_n` | Zero cards and zero decisions (D5). | AT9 |
| No inbox item backs the card | `item_found=false`, `would_send_back=false`, one WARN line. The size rule judges the card alone (D12). | AT10 |
| The card has no usable path and the item has none | `spec:no-files`, and `size_source=item` with `declared_files` 0. | AT5 |
| The signal center is nil | `Emit` returns at once (`go/internal/signalcenter/center.go:107-110`). The verdict does not change. | AT7 |
| Another reviewer refuses the triage report | The chain stops before this reviewer. No decision (D10). | AT12 |

### 5.8 Worked examples

**Cycle 2705, the spec rule.** The card `latency-wave-breach-from-wave-173` declared 2 files. The item has 2 acceptance lines and no interface. The fix text asks for an investigation (F10).

1. With slice 1 at `shadow`, `TRIAGE_SPEC_GATE` has `would_send_back=true` and `reasons=spec:no-interface`. `TRIAGE_SIZE_GATE` passes with `declared_files=2`.
2. The cycle ran as it did: the first audit gave FAIL. The auditor wrote "the diff adds breach attribution ... but fixes no cause".
3. With the spec rule at `enforce`, triage routes the card to the console. The console runs `evolve wave latency --wave 192` and finds the cause. It files a code item whose `interface` names the function that changes.

**Cycle 2688, the size rule.** The card `split-cmd-evolve-gccmd` declared 11 files, and the item named 2.

1. With slice 1 at `shadow`, `TRIAGE_SIZE_GATE` has `would_send_back=true`, `declared_files=11`, `size_source=card` and `cap=5`.
2. The cycle ran as it did: the first audit gave FAIL, "four tests of the moved gc files were deleted without a home". The build had 38 material paths. The ship commit had 99 work files and 5736 changed lines, after 5 audits and 3 ship errors.
3. With the size rule at `enforce`, triage routes the card. The console splits the move by command file into items of 5 files or fewer.

## 6. Dependencies and gaps

**Plan Q1 and plan Q2.** Neither blocks T4b. Plan Q1 keeps the boundary-only landing for lane landings until T2b enforces. Plan Q2 approves no new spend. Plan section 10 lists T4 as not blocked by either, and T4b adds no runner and no seat. Slice 1 lands at a boundary through the console landing, which goes to `local` at once (ADR-0177 decision 18).

**T3c.** The plan index names T3c as the need of T4b. F13 shows that the need is an order of value. Slice 1, slice 2 and the shadow waves need nothing from T3c. The flip of section 7 keeps the order of the plan, unless the operator decides Q2.

**T0.** T0 gives the frame `base` of `evolve wave latency` (T0 D15 to D17). It holds no first-round measure, and T0 Q4 leaves size-weighted throughput with no owner. Slice 2 of T4b adds `base.first_round` and the measure of D16 to that frame. Slice 2 needs T0 slice 1 on the integration main.

**T4c.** The in-pane check of T4c attacks the integration tier class of F8 (9 of 28). T4b does not.

**T4d.** The plan index lists T4b as the need of T4d. T4d defers and re-plans a cycle that passes the spend limit. When T4d routes such an item back, it uses the actor of D11 with its own reason. One route writer then serves both components.

**T2a and T2b.** A second build after a first-round pass is a ship recovery (F2). T4b does not count it, and T2a and T2b own it.

**The shadow-stage contract.** Slice 1 meets each conformance rule that `stage_conformance_test.go` checks. Each key has a registry row, a typed stage field (`TestNoStringTypedStageField`) and a registered signal. Each code has its own emit site outside a test, and that site holds each field of its row (`TestShadowSignalCarriesWouldFields`). The decider sits in a leaf, so its version changes only when the decider changes (E4, F15).

Slice 2 adds the chain records, the scorer and the `Promotion` data. Slice 3 adds the `StageActor` port (S3).

**The local substrate (ADR-0177).** T4b changes no landing, but five points apply:

- **Status.** ADR-0177 is Proposed. Slice 1 can be built now, but it lands only after local-first S1 is on the integration main.
- **Landing.** Each slice lands through the local landing (ADR-0177, decision 4). No slice opens a GitHub PR or pushes to GitHub (decision 2).
- **Evidence.** Each count of this file and of each bar reads local records: the run directories, `.evolve/ledger.jsonl`, `.evolve/inbox/` and the hub store. No GitHub CI run is evidence (decisions 8 and 9).
- **Items.** The items that the console files after a send-back land through the local landing with the inbox tiers, and they open no PR (decision 16).
- **Red-first tests.** Each test of section 9 is red, then green, in a local `go test -count=1` run on the head of the integration main (decision 1).

## 7. Shadow and the enforce bar

### 7.1 What the shadow records

Slice 1 emits one decision for each rule and each committed card of each triage report with the verdict `PASS` that the chain approves (5.5). Slice 2 writes each decision into the chain once (D10). It joins each decision with the first-round outcome of its cycle and with the class of F8.

The replay of D18 gives the same lines for cycles 2560 to 2741, from the snapshot of step 0. Its numbers must equal F1 and F4. AT15 pins the method on a fixture. The replay is an offline line: it informs the cap (7.2), and `evolve stage verify` does not count it.

No item of the sample has the `interface` field (F9), so the replay gives the spec rule no passed group. The evidence of the spec rule comes from the shadow waves, after the console writes the field in the items (Q7).

### 7.2 The bar for each rule

Each rule flips on its own key, on its own chain records, after at least two full waves at `shadow`. "Green" means that `evolve stage verify <key>` returns `ready` on an intact chain. The verdict is a pure function of the chain (shadow-stage contract E3). It reads the `Promotion` data of the entry, and the item-gate scorer of D20 classifies each record.

`Score` today compares counts only (`score.go:327-332`). `ScorerFor` returns the default scorer for every key (`score.go:191-193`). No code reads `MaxFalseStopPct` or `WindowCycles` (only `stage_contract_ratchet.go:97-99` and `gatecontract/shadow.go:44-45` name them). The bar needs rates, because the size of each group grows with the waves. Slice 2 therefore adds four fields to `Promotion`. When a rate field is not 0, `Score` checks the rate in place of the count of its class.

| `Promotion` field | Meaning for the item gate | Ratchet direction | Size rule | Spec rule | The line of the bar |
|---|---|---|---|---|---|
| `MinDecisions` (exists) | fewest scored decisions in the current version | may only rise | 40 | 40 | enough decisions: 10 that act and 30 that do not |
| `MinActs` (new) | fewest scored acting decisions | may only rise | 10 | 10 | enough decisions that act |
| `MaxFalseStopRatePct` (new) | most percent of the scored acting decisions that are false stops | may only fall | 65 | 65 | the sent-back group fails more: its FRP is 0.65 or less |
| `MaxEscapeRatePct` (new) | most percent of the scored decisions that do not act and are escapes | may only fall | 20 | 20 | the passed group holds the floor: its FRP is 0.80 or more (D15) |
| `MaxActSharePct` (new) | most percent of the scored decisions that act | may only fall | 10 | 50 | the share stays small (F4 gives 6/132 = 4.5% for the size rule) |
| `MaxFalseStops`, `MaxEscapes` (exist) | count caps; the rate fields replace them for these keys | may only fall | 0 | 0 | none |
| `WindowCycles`, `MaxFalseStopPct` (exist) | not used by the item gate | as today | 0 | 0 | none |

A decision of a cycle with no audit verdict has no first-round outcome. The scorer does not score it, as F1 leaves such cycles out.

65 is the floor 0.80 less the gap of 0.15 that the first bar asked for. It is below the bucket target 0.70 of D15. With 10 decisions at an FRP of 0.5, the standard error is about 0.16, so a gap of 0.15 is about one standard error. The numbers 10, 40, 65, 20, 10 and 50 are assumptions that Q4 gives to the operator.

**How long the size rule waits.** At the share of F4 (6/132), 10 acting decisions need about 220 audited cards. Waves 194 and 195 had 69 audited cycles (F1), so 220 cards take about 6 waves of that size. If the waves give fewer than 10 acting decisions, the shadow runs on until the count holds. The version of the size key changes only when the closure of `itemgate` or the subtree `workflow.item_gate.size` changes (F15, 5.2).

**The cap at the flip.** Before the flip of the size rule, the console reads `base.first_round` over the replay and the shadow waves. It keeps `max_files` when the rule of D13 gives the same value. A change of the cap writes a new decision version, so the count of 7.2 starts again (shadow-stage contract E4).

**The flip.** A flip is a gate-config change, so the operator approves it (Q3). The console runs `evolve stage verify` on the key, gives its output, sets the key at a boundary and records the flip with `evolve wave note add`.

### 7.3 Stop rules after the flip

The first full wave at `enforce` is the measured wave. The console sets the key back to `shadow` at the next boundary if one rule fails:

| Rule | Source | Bound |
|---|---|---|
| Size-weighted throughput holds (G3) | D16, from `base.first_round` | at least the median of the shadow waves |
| The passed group holds the floor (0.80) | `base.first_round` | 0.80 or more (D15) |
| The send-back share holds | `sent_back=true` over the cards of the wave | at most 10% for the size rule, 50% for the spec rule |
| Each send-back reaches the console | the routes in `escalate_block` against `sent_back=true` | equal counts. A wiring check of D11. |

**What the shadow cannot prove.** The relation of size and first-round pass is correlational (research P4.2). The shadow shows that the sent-back group failed more in its sample. It does not prove that a split item passes. The stop rule on size-weighted throughput catches the case where splits lose work.

## 8. Rollback

- **A rule.** Set its stage key to `shadow`. The reviewer then records and changes nothing, and the actor is not called. AT19 proves it in slice 3, when `enforce` first exists. In slice 1 each key is at `shadow` and `enforce` is refused, so slice 1 has no enforce to roll back.
- **The cap.** Set `max_files` back to the last value with a green shadow record.
- **A revert of code.** Slice 1 adds no state outside the signals. A revert removes the reviewer. The `interface` field stays in the items, and the JSON reader of an older binary ignores it.
- **The routes.** A card that slice 3 routed stays with the console. The console returns the item to the lanes with `evolve inbox route-lane`.

## 9. Acceptance tests, red first

Each test is red at the head of the integration main, in a local `go test -count=1` run, for the reason in its row. The builder writes each test first and gives it its name.

| Id | Behavior | Home | Red because | Slice |
|---|---|---|---|---|
| AT1 | The red test of the plan. A card whose item has no interface entry gives `spec:no-interface`. A card with 6 files and `MaxFiles` 5 gives `size:files>cap`. | `itemgate` | The package does not exist. | 1 |
| AT2 | The spec rule lists each absent part: an item with no acceptance, no files and no interface gives three reasons. A blank acceptance line does not count. `evolve inbox lint` flags the same item through `AcceptanceLines`. | `itemgate`, `inboxcmd` | The package does not exist. | 1 |
| AT3 | A card with exactly `MaxFiles` usable paths passes the size rule. A card with one more fails. Paths with `..`, `*` or no `/` do not count. | `itemgate` | The package does not exist. | 1 |
| AT4 | An entry with an unknown prefix or an empty value does not count. A code item with only `file:` entries fails. A `document` item with one `file:` entry passes. | `itemgate` | The package does not exist. | 1 |
| AT5 | With no usable card path, the size rule counts the item entries that `DeclaredFilePath` accepts and records `size_source=item`. A card with 2 usable paths and an item with 4 gives `declared_files=2` and `size_source=card`. With no usable path in either, the result is `spec:no-files` and `declared_files=0`. | `itemgate` | The package does not exist. | 1 |
| AT6 | The policy reads `shadow`, `shadow` and 5 when the block is absent. It refuses `max_files` 0 and 21 and a stage word that is not known. It refuses `enforce` with an error that names slice 3. | `policy` | The block does not exist. | 1 |
| AT7 | At `shadow`, a fixture cycle with two cards emits two `TRIAGE_SPEC_GATE` and two `TRIAGE_SIZE_GATE` signals, in the order of `top_n`, with the fields of 5.5. `triage-decision.json` is byte-equal after the review, and the result approves. | `itemgatereview` | The reviewer does not exist. | 1 |
| AT8 | The reviewer does nothing for a phase other than `triage`, for a report with a verdict other than `PASS`, and when both rules are `off`. One rule at `off` leaves the other rule recorded. | `itemgatereview` | The reviewer does not exist. | 1 |
| AT9 | A companion with `top_n` `[]` and `escalate_block` `[X]`, and a report prose that lists X, gives zero cards and zero decisions. A companion with a `top_n` that is `null` gives zero cards. A companion that is absent, or that has no `top_n` key, gives the cards of the prose. `CommittedCards` keeps the order of `top_n`. | `triagecap`, `itemgatereview` | `CommittedCards` does not exist. Today `companionCards` returns false for an empty `top_n` (`cardfiles.go:92`). | 1 |
| AT10 | The id of a card is in neither the open inbox nor `processing/cycle-N`. The spec signal has `item_found=false`, `would_send_back=false` and `spec:item-not-found`. The reviewer prints one WARN line and approves. The size signal judges the card. | `itemgatereview` | The reviewer does not exist. | 1 |
| AT11 | The registry conformance. Red step 1: the keys exist and the seed rows do not, and `TestEveryStageKeyHasRegistryEntry` fails. Red step 2: the rows exist and the pin rows do not, and `TestStageSeeds_PinTheDescriptorOfEachPopulatedRow` fails. Red step 3: the ratchet entries do not exist, and `TestRegistryRatchet` fails. Green: these three tests, `TestNoStringTypedStageField`, `TestEverySignalCodeHasNonTestEmitter`, `TestShadowSignalCarriesWouldFields`, `TestEffectiveStagesMatchEachKeyDefault` and `TestEffectiveStages_ReadEachKeyFromItsOwnBlockAndNoOther` pass. | `gateregistry`, `policy` | The keys and the rows do not exist. | 1 |
| AT12 | `wireOrchestratorDeps` builds the triage reviewers with the helper `triageReviewers`, which puts the item gate reviewer last, after the handoff judge. A source test pins the call. A triage report that a reviewer before the item gate refuses gives no decision. The next report, which each reviewer approves, gives one decision of each rule for each card. | `cmd/evolve` | The reviewer is not wired. | 1 |
| AT13 | `inboxbatch.Item` reads and writes `interface` with no loss, and an item with no field reads as an empty list. `RoleOf("interface")` is a curated list. `evolve inbox edit` adds an entry to `interface` and removes it again. | `inboxbatch`, `inboxmover/lifecycle` | The field does not exist, and `edit` refuses an author-owned key (`edit.go:148-152`). | 1 |
| AT14 | The non-test files of `itemgate` import no module package other than `triagedecision`. The test parses the imports with `go/parser`. | `itemgate` | The package does not exist. | 1 |
| AT15 | A fixture of five cycles from the snapshot of step 0 holds stored items, cards and audit outcomes. On it, `base.first_round` gives the FRP of each bucket, the class counts of F8 and the measure of D16. | `lanetime` | No reader exists. | 2 |
| AT16 | The item-gate scorer gives the class false stop to an acting decision with a first-round pass. It gives the class escape to a decision that does not act and has a first-round FAIL. `Score` gives `not ready` for 9 acting decisions, and `ready` for the numbers of 7.2. A replay line is not a chain record, and a decision of a cycle with no audit verdict is not scored. | `stageevidence` | `ScorerFor` returns the default scorer (`score.go:191-193`). | 2 |
| AT17 | Two reviews of one accepted triage report in one cycle give one chain record for each card and rule. | `core`, `itemgatereview` | No recorder reaches the reviewer. | 2 |
| AT18 | At `enforce`, a counting spy injected through the `StageActor` port acts for a failed card. The card leaves `top_n` and enters `escalate_block` with `item-gate:` in its reason. The signal has `sent_back=true`. A passed card stays. | `itemgatereview`, `cmd/evolve` | No enforce path exists. | 3 |
| AT19 | The rollback: a key set back to `shadow` after a fail leaves the decision file byte-equal, and the spy of AT18 is not called. | `itemgatereview` | No enforce path exists. | 3 |

**Mutation probes.**

1. Count the item paths before the card paths: AT5 fails. Its card has 2 paths, and its item has 4.
2. Use `>=` in place of `>` for the cap: AT3 fails.
3. Accept an entry with no prefix: AT4 fails.
4. Return after the first spec reason: AT2 fails.
5. Write the decision file at `shadow`: AT7 fails.
6. Put the reviewer before `CapReviewer`: AT12 fails, because the refused report gives a decision.
7. Remove the call of one emit function: AT7 fails, and `TestEverySignalCodeHasNonTestEmitter` fails in AT11.
8. Make `companionCards` read the prose for an empty `top_n`: AT9 fails.
9. Import `inboxbatch` in `itemgate`: AT14 fails.
10. Give a card with no item `would_send_back=true`: AT10 fails.
11. Make a stage field a plain `string`: `TestNoStringTypedStageField` fails in AT11.

Each slice keeps its changed functions at 100% coverage (item acceptance, last line).

## 10. Build slices

| Step | Content | Tests | Needs |
|---|---|---|---|
| 0 | The console takes a snapshot of the sample of section 3, before the next GC of the run directories. | the counts of F1 and F4 on the snapshot | none |
| 1 | D1 to D10, D12 and D19: the decider, the adapter, the field, the reviewer at `shadow`, the keys and the registry rows | AT1 to AT14 | local-first S1 on the integration main for the landing; Q1 for the default cap; Q3 for the five protected files |
| 2 | D10 (the chain write), D16 to D18 and D20: `base.first_round`, the replay, the chain records, the scorer and the `Promotion` data | AT15 to AT17 | step 0, slice 1, T0 slice 1; Q3 and Q8 for its protected files |
| Shadow waves | At least two full waves at `shadow` on both keys, until 7.2 holds | the lines of 7.2 | slice 2 |
| 3 | D11: the `StageActor` port and the send-back at `enforce` | AT18, AT19 | slice 1; Q3 for its protected file; the flip waits for the shadow waves and Q3 |
| 4 | Design B on the lane menu, with the same decider | a test of `PartitionLaneMenu` | slice 3, and the condition of section 4 |

**Step 0, the snapshot.** On 2026-12-01, the oldest run directory of the runtime is `cycle-2434`. Cycles 2560 to 2741 still hold 169 `cycle-state.json` files. Slice 2 waits for T0 slice 1, so GC can remove the sample before the replay exists.

For each cycle of the sample, the snapshot keeps the card, the first audit outcome line and the item. It also keeps `material_paths` and the numstat of the ship head. It goes to `docs/research/pipeline-health-readings/2026-12-01/`, beside the readings of earlier dates. D18 reads it, and AT15 takes five of its cycles as a fixture.

Each slice lands through the local landing of local-first S1. No slice and no wave pushes to GitHub.

**The first slice, one console unit.** It changes no verdict at its landing, because each key is at `shadow` and `enforce` is refused (D8). It changes the five protected files of 5.6, so the console builds it. It needs no other throughput component. It reads the item and the card, which exist today. From its landing, the console writes the `interface` field in each new item with `evolve inbox edit`, so that the spec rule gets a passed group (7.2).

- `go/internal/itemgate/` and its tests: AT1 to AT5 and AT14.
- `go/internal/itemgatereview/` and its tests: AT7 to AT10.
- `go/internal/inboxbatch/item.go`, `fieldowner.go`, `fieldowner_test.go` and `dir_scan.go`: AT13.
- `go/internal/phases/triage/unified.go` and `go/internal/cli/inboxcmd/cmd_inbox.go`: D9 and D19, with AT2.
- `go/internal/triagecap/cardfiles.go` and its test: AT9.
- `go/internal/policy/workflow_item_rules.go`, `workflow.go`, `patch.go` and the test of the block: AT6.
- The five protected files of 5.6: AT11.
- `go/cmd/evolve/cmd_cycle.go`: AT12.
- The five documents of 5.6.

## 11. Limits

- The size rule reads a declared count. 9 of the 13 changes with more than 10 material paths declared 5 files or fewer (F6). The gate at triage cannot see them. A check of the diff size after the first build is outside T4b.
- The gate does not split an item. Splitting needs judgment, so the console does it. `evolve inbox split` splits by protected path only (`go/internal/inboxsplit/split.go:62`).
- The gate attacks two of the four classes of F8 at most: acceptance not delivered, through the spec rule, and part of the large changes. The integration tier class (9 of 28) is for T3c and T4c.
- The spec rule checks that the interface is stated, not that it is right. An item with a wrong interface passes the gate.
- The class of an auditor FAIL is our reading of its first defect (F8). Slice 2 counts only the four classes that the reason text gives. A finer class needs a field in the audit verdict (Q5).
- The replay is not evidence of a verdict (D18). The size rule therefore waits for 10 acting decisions on the chain, about 6 waves (7.2).
- Step 0 is not done on 2026-12-01. Until it is, D18 depends on run directories that GC can remove.
- Both stage keys name the one closure `internal/itemgate`. A change of the spec rule therefore gives a new version of the size key, and its evidence starts again. The review of round 3 suggested two leaf packages. We reject this for slice 1, because one package is simpler. The console makes no change of the spec rule while the size shadow runs. If it must change the rule, a later slice splits the package.
- The commit counts of F15 count each commit that changed a non-test Go file of a closure. They do not show how many of these commits changed a digest that a stage had recorded.

## 12. Open questions

| Id | Question | Recommendation |
|---|---|---|
| Q1 | The item says that the first cap follows the plan, "about three files". D13 sets 5 from F4. Does the operator accept 5? | Yes. A cap of 3 sends back 35% of the items, and their FRP is 0.804, not below the rest (F4). |
| Q2 | The plan index lists T3c as the need of T4b. F13 shows no technical need. Can the flip of each rule come before T3c enforces? | Yes. The gate reads no test result. The flip still waits for the bar of 7.2. |
| Q3 | Slice 1 changes the five protected files of 5.6, with the diffs that 5.6 gives. Slices 2 and 3 change the protected files of their rows in 5.6. Each flip is a gate-config change. Does the operator approve slice 1 with these five diffs, and later each slice and each flip on its record? | Yes for slice 1. Each later slice on its own diff, and each flip on its record of 7.2. |
| Q4 | The bar holds six assumptions: 40 decisions, 10 acting decisions, the rates 65% and 20%, and the shares 10% and 50%. Who sets the final numbers? | The operator, at the flip, from the shadow record. Each change goes into this file. A change that loosens a number after the entry lands fails the ratchet. |
| Q5 | The auditor FAIL gives the class `code-audit-fail` only (F8). Does the audit verdict get a field for the class of its first defect? | Yes, as an item for the audit phase. It is outside T4b. |
| Q6 | Who writes the `interface` field of an item that the loop files, for example the latency alarm of F10? | The alarm stays an investigation item and goes to the console. The console files the code item with its interface. |
| Q7 | None of the 317 open items has the `interface` field (F9). The share line of 7.2 blocks the spec flip until most lane items have it. Does the console add the field to the open lane items with `evolve inbox edit`? | Yes, at a boundary, before the spec flip. Each item that the console cannot specify stays an investigation item. |
| Q8 | Slice 2 adds four fields to `gatecontract.Promotion`, a type that each stage shares (7.2). Does the operator accept this extension of the contract? | Yes. The ratchet holds numbers only in `Promotion` (shadow-stage contract §4.2 and C1). A rate inside the scorer of one stage is a number that the ratchet cannot see. |

Plan Q1 and plan Q2 are decisions of the plan, not of this file. Section 6 states how T4b stands with each.

**Operator approvals.** None on 2026-12-01. The console writes each approval here, with its date and the words of the operator.

**The acceptance of the item, against this spec:**

| Item acceptance | This spec |
|---|---|
| 1. The red test of the plan: a task with no interface text or over the file cap is split or sent back | AT1 at `shadow`; AT18 at `enforce` |
| 2. Triage checks each item for its requirements and its interface | AT2, AT4 |
| 3. The cap is a value in `.evolve/policy.json`; over the cap is sent back; at the cap passes; first value | AT3, AT6, AT18; the first value is 5, not 3 (D13, Q1) |
| 4. At `shadow` the gate records each verdict and changes nothing; the wave record holds the class of each audit FAIL and the FRP by size | AT7; AT15 in slice 2, which T4b owns because T0 does not hold it (section 6) |
| 5. The gate enforces at the size where the FRP falls below the target, and T4b sets the target | D13 to D15, D20, 7.2 |
| 6. After enforce, size-weighted throughput does not fall below the baseline | D16, the stop rule of 7.3 |
| 7. The rollback value returns the gate to shadow; 100% coverage | AT19; section 8 |
