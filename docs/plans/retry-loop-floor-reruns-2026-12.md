# Plan: stop retry loops from re-running the whole floor

- **Status:** proposed, 2026-12-07 (exception round). The hold budget is removed. The identity names package and test. A scoped green stays out of the receipt and design E. This is a design only. No code changes in this document.
- **Research:** [Retry loops and the whole floor](../research/retry-loop-floor-reruns-2026-12.md). Findings R1 to R10 and F-ids come from it.
- **Decision:** no ADR now. The plan adds one stage key, `floor_scope.stage`, at `shadow`. The identity repair needs no key. The step to `enforce` changes what a seat check proves, so it gets an ADR at that step.
- **Specs that change:** the package notes of `internal/core` and `internal/testselect`. No new package.
- **Boundaries:** design E (same-tree floor reuse), the whole-tree guards plan (T2a), the retake controller, `floorConvergence`, `internal/testselect`, `internal/scopedset` and the retry ladder. Section 3 states each line.

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals, non-goals and the boundary](#3-goals-non-goals-and-the-boundary)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Protected files](#7-protected-files)
8. [Red-first tests](#8-red-first-tests)
9. [Stage and order](#9-stage-and-order)
10. [Verification in a real wave](#10-verification-in-a-real-wave)
11. [Risks and limits](#11-risks-and-limits)
12. [Open questions](#12-open-questions)
13. [Revision history](#13-revision-history)

## 1. Request

The operator asked on 2026-12-07 why wave 200 lost 17 hours to lock waits, and what to do. The console reading ranks the retry loops of failing cycles first. The research asks one question: with the mechanisms on main, why did cycles 2816 and 2832 still run the floor 13 and 9 times? The answer is in research section 3.1. This plan is the smallest change to the existing mechanisms that closes the three measured gaps.

**Terms used throughout.** The terms floor, hold, caller, round and retake are the terms of the research dossier. Two more:

- **Closing run:** the full floor run of the `gate` caller. It is the only floor run whose result feeds the audit and the ship.
- **Scoped run:** a floor run of the packages that `internal/testselect` selects, not the whole changed set.

## 2. Facts

| Id | Fact | Source |
|---|---|---|
| P-a | Five cycles held the lock 48 times (the console reading counts 47; research F1.1 gives the reason). The holds beyond the first three of each cycle last 3.00 hours. | research F1.1, F1.2 |
| P-b | `floorConvergence` granted round 3 of 2816 on 2 findings before and 2 after, while the failed tests stayed the same. Its finding identity moved. | research F3.9 |
| P-c | `floorConvergence` was right for 2832 (3 findings to 1). | research F3.10 |
| P-d | `seat` and `before-close` have 24 holds and 2.32 hours in the five cycles. No mechanism sees them. | research F3.12 |
| P-e | `testselect` and `scopedset` run at the composed re-check only, at the constant stage `shadow`. Their records hold 79 escapes. The 2824 record holds escapes on `acs/cycle10`, and `acs/cycle10` also appears in the round 2 text of 2816. This is an inference: a partial match in a record of another cycle. | research F3.9, F3.11 |
| P-f | The retake controller limits one thing: the second run of a red package. | research F3.1, F3.2 |
| P-g | Cycle 2824 ran a ship recovery loop with a cap of 11. Its gate holds last one minute each. No mechanism of this plan acts on it (open question Q3). | research F2.3, F1.3 |
| P-h | A correction round changes the tree. Designs E and T2a reuse a verdict for one tree only. | research F3.6 |
| P-i | The rule `-count=1` still blocks the Go test cache for the floor. | research F4.4 |
| P-j | The lock order and the classes belong to the host lock plan. | research F3.7 |

**A worked example.** Cycle 2816 (research section 3.1). Round 2 ends at 19:25:53 with two findings. Round 1 had the same failed tests. With this plan, the identity is the set of (package, test) pairs.

This is a refinement of the old identity. It stops round 3 only if the round 2 text has an unpaired `FAIL <pkg>` line or a cut text. Research F3.9 quotes `acs/cycle10` and `TestC1761_009_OnlyTargetPackagesTouched` in round 2 only. If step 1 of section 9 shows a new pair, the pair identity grants round 3 as well. The saving is then 0.

If step 1 shows an unpaired line or a cut text, the two rounds have one identity. `floorFindingsConverge` returns false and `grant` refuses. The cycle ends after round 2 with the existing typed abort. The six holds of round 3 (0.61 hours) do not happen. The seven holds before it stay. If step 1 shows a new pair, D1 uses its fallback.

## 3. Goals, non-goals and the boundary

| Goal | Measure |
|---|---|
| G1 A cycle runs fewer holds beyond its first three. A1 gives 0.61 hours; A3 gives the rest. | Count of `HOST_VERIFY_LOCK_HELD` with `source=build-floor` beyond the third, for each cycle and each wave (section 10, M1). |
| G2 A failing cycle ends before it burns a round that the findings do not justify. | Count of `BUILD_FLOOR_CONVERGING` grants with an equal finding set, and the minutes between the refused grant and the old end of the cycle. |
| G3 No green result of a scoped run reaches the audit. | The gate caller runs the full floor in each cycle. Zero escapes in the shadow record (M2). |

Non-goals:

- It does not change the lock order, the queue or the classes. The host lock plan owns them. It changes no line of `internal/verifylock`.
- It does not reuse a verdict for one tree. Design E does that.
- It does not skip the composed re-check after an identical rebase. T2a does that.
- It does not change the floor scope of the gate caller, and it does not change `-count=1`.
- It does not promote `internal/scopedset`. Its set is the overlap of a lane and `main` after a rebase, and a build round has no such overlap (section 4, A5).
- It does not change the ship recovery cap of 11 (open question Q3).

**The boundary, mechanism by mechanism.**

| Mechanism | What it decides | Stage | What this plan does with it |
|---|---|---|---|
| Design E (`same-tree-floor-reuse-2026-12.md`, worktree `cl-10x-same-tree-floor-reuse-design`) | Seat and before-close judge one tree. Its key is the cycle, the tree digest and the digest of the check names. Its D6 keeps the floor scope. | converged design, not on main | Nothing in the key and nothing in its files. A3 at `enforce` runs a narrower set for the two advisory callers, which differs from D6 of design E on purpose (D10). A scoped run never writes a green receipt or a design E verdict, so a scoped result never matches a full-floor lookup. |
| T2a | An identical rebase | converged design | Nothing. |
| Retake controller (`build_floor_retake_controller.go`) | The second run of one red package | enforce | Nothing. |
| `floorConvergence` (`floor_convergence.go`) | One more correction round, on changed trees | enforce, bound 1 | Repair `findingIdentity` (C1). |
| `testselect` (`go/internal/testselect/`) | Which packages a diff can turn red, with fallbacks to the whole set | shadow at the composed re-check | A new caller at `seat` and `before-close` through the port of C4. The port forms the union of D6, so `testselect` takes no new input. Missing fallbacks go into this package once (C5). |
| `scopedset` (S8) | Packages of the lane that a new `main` can break | shadow | Not used. |
| Retry ladder | The rung of a capability failure | shadow for build | Not used. Open question Q2. |
| Gate, ship and retry waste plan (S8, ship recovery cap) | The ship recovery loop and `scopedset` | converged design | Nothing. `scopedset` is not used (A5). The ship recovery cap of 11 stays out of scope (Q3). |

## 4. Candidate designs

Six approaches. Each names the existing component that it extends. A0 is the design of round 0, kept so that the reason for its removal stays on record.

| Id | Approach | Existing component that it extends |
|---|---|---|
| A0 | A new package `floorrounds` with a ledger file, a signature memory, a selector and a budget (round 0) | None. It restates `floorConvergence`, `testselect` and the escape record. **Removed.** |
| A1 | Repair the finding identity of the judge of progress | `floorConvergence` (`go/internal/core/floor_convergence.go`: `grant` :36-48, `floorFindingsConverge` :64-73, `findingIdentity` :83-100) |
| A2 | A budget of holds per cycle, counted from the held signals | `floorConvergence.grant`. **Removed in round 2** (see below). |
| A3 | A scoped run at `seat` and `before-close`, a full run at the gate | `testselect.Select` and its shadow record (`cmd_composition_selection.go`) |
| A4 | A wave-level retry budget that lowers the lock priority of a cycle | The queue of `verifylock` |
| A5 | Promote `scopedset` (S8) from shadow | `scopedset.Compute` |
| A6 | A result cache for each package | None (a new key) |

### 4.1 Savings in wave 200 (inference)

Basis: the holds of research section 1 and section 3.1. The numbers are arithmetic on measured holds. They are not a forecast.

| Id | Hours saved | How we got the number |
|---|---|---|
| A1 | 0.61, conditional on step 1 of section 9 | The six holds of round 3 of 2816, after 19:25:53 (36.8 minutes). The saving holds only if the real texts of 2816 show an unpaired `FAIL` package line or a cut text (D1). If they show a new pair, A1 saves 0 and the fallback of D1 applies. 2832 saves 0 (research F3.10). 2824 saves 0. |
| A2 (removed) | 0.06 after A1 | Only the 4 gate holds of 2824 are past a budget of 9 that no round cap bounds (3.7 minutes, ship recovery loop, Q3). Every other hold past the 9th (2816, 4 holds) is inside a round that a cap or A1 already ends. The budget cannot refuse a gate hold. **Removed.** |
| A3 | up to 0.9 | `seat` and `before-close` holds beyond the first of each cycle: 19 holds, 1.81 hours. A1 removes 0.41 hours of them (round 3 of 2816). The rest, 1.40 hours, falls by 65% if the scoped run lasts 35% of a full run. The 35% is an unverified inference: no signal says that the 2.8-minute holds of 2816 (research F1.5) ran a reduced set. Read the saving as the range 0 to 0.9 hours. It is 0 until the escapes of F3.11 are closed. |
| A4 | 0 | The queue is work-conserving. A lower priority moves wait time to another cycle. It saves no hold time. |
| A5 | 0 | It never runs in a build round (research F3.11). |
| A6 | 1.0 to 1.9 | The same order as A3, with the risk of a hole in the key. |
| A1 + A3 | 0.61 to 1.5, with the A1 part conditional | The bounds are A3 at 0 and A3 at 0.9. The gate caller always runs the full floor, so the closing run is not part of the saving. |

A saving of 0.61 to 1.5 hours is 7% to 18% of 8.53 hours, the build-floor hold time of wave 200 (*measured, wave 200 signals*). The wait of a queue grows faster than its load, so the wait falls by more than this share (inference). We state no wait figure.

### 4.2 Risk, files and measure

| Id | Risk of a false green | Files (P = protected, research F3.4) | Measure in a real wave |
|---|---|---|---|
| A1 | None. A refused grant ends the cycle. The risk is a lost ship if a third round can fix the cycle. | `floor_convergence.go` | `BUILD_FLOOR_CONVERGING` grants with an equal finding set; the share of refused cycles that a later wave ships |
| A2 | Not applicable. Removed. | None | None |
| A3 | Low. A scoped green is advisory. It never writes the green receipt or a design E verdict (D10). The gate caller runs the full floor, so no scoped result feeds a verdict. The risk is a late red at the gate, which costs a round. | `testselect/` (P); `policy/stage_keys` (P); `builder_selfcheck.go`; `phasecmd/build_selfcheck.go`; `cmd/evolve` composition | Escapes: a red of the gate outside the scoped set; hold time of scoped against full runs |
| A4 | None for the verdict. The risk is starvation. | `verifylock` queue (the host lock plan owns it) | Wait time of cycles inside and outside the share |
| A5 | Not applicable. | `scopedset/` | None |
| A6 | High. A hole in the key gives a false hit (research F5.6). | New cache; `build_floor_reviewer.go` (P) | Hit rate and escapes |

### 4.3 Scores

Two knockout criteria: **K1** no new path to a false green. **K2** no change of the lock order or classes. A third, **K3**, is new in round 1: the approach adds no component that restates an existing one.

Four scored criteria, 1 to 5, where five is best: **S1** hours saved. **S2** fit to the measured gaps. **S3** size of the protected edit. **S4** how well a real wave measures it.

| Id | K1 | K2 | K3 | S1 | S2 | S3 | S4 | Verdict |
|---|---|---|---|---|---|---|---|---|
| A0 | pass | pass | **fail** | 3 | 3 | 1 | 4 | removed |
| A1 | pass | pass | pass | 2 | 5 | 5 | 5 | keep, first |
| A2 | pass | pass | **fail** | 0 | 1 | 4 | 3 | removed in round 2 |
| A3 | pass with the gate rule | pass | pass | 4 | 5 | 2 | 4 | keep, at `shadow` first |
| A4 | pass | **fail**: it changes the queue | pass | 1 | 1 | 2 | 3 | reject |
| A5 | pass | pass | pass | 0 | 1 | 4 | 2 | reject: wrong caller |
| A6 | **fail**: a key hole gives a false green | pass | pass | 4 | 3 | 2 | 3 | reject |

Reasons:

- A0 fails K3. Its signature memory decides "same failure as the last round", and `floorConvergence` decides it already. Its selector and escape record are `testselect` and its record. Two homes for one belief drift apart.
- A4 fails K2. The host lock plan owns the queue order. A4 also saves no hold hours.
- A5 does not fit the caller. `scopedset.Compute` returns the overlap of the reverse import closure of the lane and of the new commits of `main`. A build round has no new commits of `main` in its diff. Its record holds 68 escapes, and its own bar is 0 in 2 waves.
- A6 fails K1 because the Go cache cannot key the floor (research F4.2), so we must build a key. A key with a hole is the failure that Datadog and Bazel warn about (research F5.5, F5.6).
- A2 fails K3. Its budget of 9 restates the round caps. `contract_correction_retries` is 2 in code and 1 in the runtime policy, and `floor_convergence_rounds` is 1 with a maximum of 3. A second literal overrules a cap that an operator raises. The only holds that no cap bounds are the gate holds of the ship recovery loop of 2824 (3.7 minutes, 0.06 hours). The budget never skips the gate caller, so we remove it.
- A1 is first because it closes the 2816 gap with a repair of one function, and it needs no stage key. A3 carries the larger saving, and it needs the escapes of F3.11 closed before `enforce`.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Repair `findingIdentity` and `floorFindingsConverge` so that two rounds with the same failures give one identity. The identity is the sorted set of (package, test) pairs, and each test pairs with the package of its own `FAIL` block. The label is used only when no test is named, and timings and order do not enter it. The condition under the table says when it stops 2816. `floorConvergence` stays the one judge of "same failure as the last round". D1 is built after the first red test (section 8), which uses the real texts of 2816 to show which part moved (research F3.9). | R3. The existing judge granted round 3 of 2816 on equal findings (research F3.9). A bare test name repeats across packages (160 names in the repository), so the identity must name the package too, or two real failures merge. | A second memory of signatures (A0): two normalizations that disagree in exactly the 2816 case. The set of test names alone: it merges `TestX` red in package P with `TestX` red in package Q. |
| D2 | The closing rule belongs to the caller. The `gate` caller always runs the full floor. Only `seat` and `before-close` may run a scoped set. No scoped result enters the review input of the audit, the receipt or a design E verdict (D10). | G3. A rule on "the run after a scoped green" leaves a gap. After a scoped red, a scoped green at the gate can feed the audit. | A rule on the previous run (round 0): it covers one sequence. |
| D3, D4 | Removed in round 2. They were the hold count and the budget of 9 (A2). | A2 fails K3 (section 4.3). | None. |
| D5 | The scoped run at `seat` and `before-close` calls `testselect.Select` with the round diff. The caller gets the selector through a port that `core` owns and `cmd/evolve` implements. The port returns the whole set when `Select` returns `Whole`, when the diff is unreadable, or when the selection is over half. The port forms the union of D6, so `testselect` takes no new input. | One selector, one list of fallbacks, one escape record (K3). `core` does not import `testselect`. One side owns the union. | A new selector in `core` (A0). |
| D6 | The set is the output of `Select` plus every package that failed in an earlier round. The port forms it (D5). | TIA selects "impacted tests" and "previously failing tests" (research F5.4). A fix in package X can break package Y. | Only the failed packages (gotestsum style). |
| D7 | Close the measured escapes in `testselect` before `enforce`. They are the acs cycle packages that read the tree, the closure gap of 23 packages and the tail cut of the 2824 record. Add any further fallback to `testselect` once, never to a second list. Candidates are untracked non-Go files, the protected manifest and the policy file. | P-e. A promotion today misses the tests that held 2816 red. | Promote with the escapes open. |
| D8 | The stage key `floor_scope.stage` (`off`, `shadow`, `enforce`) starts at `shadow`. At `shadow` each caller runs the full floor, as today. `testselect.Record` gets a field for the caller. The gate caller appends the escapes of its red against the last record of `seat` or `before-close`. | The shadow-stage contract. The record and `testselect.Escapes` exist. | A new record file. `enforce` at once: the build round has no escape count yet. |
| D9 | The lock order, the queue and the classes do not change. A scoped run takes the same claim as a full run and holds it for less time. | P-j. | A new light class: the host lock plan owns it. |
| D10 | A scoped run never writes a green to the self-check receipt (`builder-selfcheck-receipt.json`) and never writes or reads a design E verdict. Both keep the meaning "the full floor passed on this tree". A scoped green is recorded only in the `testselect` record. Before-close then finds no green receipt and runs its own scoped check, and the gate shadow record is not suppressed. At `enforce`, A3 differs on purpose from D6 of design E ("the floor scope is not changed"), for the two advisory callers only. The gate caller keeps the full floor. | The receipt green today is `checked.OK` (`go/internal/cli/phasecmd/build_selfcheck.go:34-36`), and before-close returns early on it (`go/internal/core/builder_selfcheck.go:81-84`). A scoped green in the receipt can make before-close skip its floor, and a later reader can read a narrower belief. This choice adds no key field. | A scope field in the receipt and in the design E key: two more homes for the scope, and a reader that must compare it. |
| D11 | One stage key for each mechanism. A1 has no key: its bound `retry.floor_convergence_rounds` exists. A3 has `floor_scope.stage`. The composed re-check keeps its constant `shadowStage` (`go/cmd/evolve/cmd_composition_shadow.go:17`). It decides a different thing (the re-check after a rebase), so it does not move to the new key. | One key flips one mechanism, so each step of section 9 is one flip. | One key for both selectors: it ties two decisions with two evidence bases. |

**The condition of D1.** The pair identity is a refinement of the old identity. It stops cycle 2816 at round 2 only if the round 2 text shows an unpaired `FAIL <pkg>` line or a cut text. If the real texts show a new pair, the fallback derives the identity from the structured failure list. The retake events name the same nine tests in both rounds. The fallback stays inside `floorConvergence`, so the belief keeps one home.

**Consequences.** The good: fewer holds, shorter holds, and no new package. The bad: a cycle that a third round can fix now fails when its two rounds show the same failed (package, test) pairs. A late red at the gate costs one more round. `testselect` gets a second caller, and an escape of one caller now tightens the other. The plan does not bound the 2824 ship recovery loop (Q3).

**What changes our mind.** One escape of a scoped run at the gate gives D7 a new fallback before `enforce`. If a later wave ships an item for which D1 refused a grant, the bound of `floor_convergence_rounds` rises, not the identity.

## 6. Components

| Id | Component | Home (extends) |
|---|---|---|
| C1 | **Identity repair.** `findingIdentity` keys on the sorted (package, test) pairs. `floorFindingsConverge` keeps its rule. | `go/internal/core/floor_convergence.go` |
| C2, C3 | Removed in round 2 (D3, D4). | None |
| C4 | **Scoped run at the two advisory callers.** A port `FloorScope` in `core`. The composition in `cmd/evolve` implements it with `testselect.Select` and the earlier red packages (D6). A scoped green writes no receipt green and no design E verdict (D10). The port has two composition sites: the `Floor` field of `phasecmd.BuildSelfCheck` (the seat check, its own process) and the orchestrator (before-close). Each site has one wiring proof (section 8). | `builder_selfcheck.go`; `phasecmd/build_selfcheck.go`; `cmd/evolve` composition; `testselect/` |
| C5 | **Selector fixes.** The rows and fallbacks of D7. | `go/internal/testselect/` |
| C6 | **Policy key.** `floor_scope.stage`. | `policy/stage_keys` |
| C7 | **Escape record.** The gate caller appends the escapes with `testselect.Escapes` and `testselect.Append`. | `cmd/evolve` composition |

**The path of one round.** The diagram projects D1. It is not a second home for the rule.

```mermaid
flowchart TD
  A[A floor run is due] --> B{Caller}
  B -- gate --> F[Full floor, always]
  B -- seat or before-close --> D{floor_scope.stage is enforce and the port can judge?}
  D -- no --> F2[Full floor]
  D -- yes --> I[Scoped run: no green receipt, no design E verdict]
  F --> G{Red?}
  G -- yes --> H{floorConvergence: fewer findings, or a new package and test pair?}
  H -- yes --> N[One more correction round]
  H -- no --> E[End the cycle with the existing abort]
  G -- no --> V[Audit]
```

## 7. Protected files

The manifest is `go/internal/guards/integrity_surface.go`, read at commit `ddbf4b116`. Edits in these files stay with the console until the admission of held proposals reaches `enforce`.

| File | Class | Edit |
|---|---|---|
| `go/internal/testselect/` | GateGuarantee (:290) | C5: the fallbacks. C4 adds no input to `testselect`: the port forms the union (D5, D6). |
| `go/internal/policy/stage_keys` | GateGuarantee (:279) | C6: the stage key `floor_scope.stage` |

`build_floor_reviewer.go` (:110), `build_handoff_floor.go` (:201), `cyclerun.go` (:123) and `ship_recovery.go` (:144) do not change. The gate caller keeps its full floor, and a test pins it (section 8).

These files are not in the manifest, so a lane can build them. They are `go/internal/core/floor_convergence.go`, `builder_selfcheck.go` and `go/internal/cli/phasecmd/build_selfcheck.go` (the receipt rule of D10). One more is the composition files of `cmd/evolve`.

## 8. Red-first tests

Each test goes through the real entry point and names a case. Each is red before the code. The fixtures of the two traces are the real finding texts of cycles 2816 and 2832. The build copies them once into `testdata`. The file header names the cycle and the event as the source. So the tests need no workspace of a past cycle.

| Test | Component | What it proves |
|---|---|---|
| `TestFloorConvergence_Cycle2816ShapeDoesNotGrantRound3` | C1 | The two corrections of 2816 (two findings, the same failed tests) through `newFloorConvergence`, `observe` and `grant`. `grant` returns false. |
| `TestFloorConvergence_Cycle2832ShapeGrants` | C1 | Three findings, then one. `grant` returns true. |
| `TestFindingIdentity_OrderAndTimingsDoNotChangeIt` | C1 | Two texts with the same (package, test) pairs, in another order and with other timings, give one identity. |
| `TestFindingIdentity_ADifferentFailedTestChangesIt` | C1 | A different test name in the same package gives a new identity. |
| `TestFindingIdentity_SameTestNameInAnotherPackageIsANewFailure` | C1 | Two packages share a test name. Round 1 has it red in package P. Round 2 has it red in package Q. The identities differ, and `grant` allows the round. This test is red against any identity that keys on bare test names. |
| `TestGateCaller_RunsTheFullFloorAfterAScopedRedAndAScopedGreen` | D2 | The sequence scoped red, scoped green, gate: the gate runs the full floor, and the audit input names that run. |
| `TestSelfCheck_AScopedResultNeverEntersTheAuditInput` | D2 | The audit input holds no scoped result. |
| `TestSelfCheck_AScopedGreenNeverWritesAFullGreenReceiptOrVerdict` | D10 | A scoped green at `seat` leaves `green` false in `builder-selfcheck-receipt.json`, and writes no design E verdict. Before-close then runs its own check, and the gate shadow record is written. A full-floor lookup never finds a scoped result. |
| `TestFloorConvergence_ResumedLoopUsesTheSameIdentity` | C1, Q1 | The entry points `go/internal/core/cyclerun_correction.go:205` and `go/internal/core/resume.go:485` both refuse the grant for the 2816 shape. |
| `TestBuildSelfCheck_ProductionCompositionSuppliesTheFloorScopePort` | C4 | The wiring proof of the seat site. The production composition of `phasecmd.BuildSelfCheck` sets the `Floor` field with the scoped port, and the check calls it. Red while the field is nil. |
| `TestOrchestrator_BeforeCloseReceivesTheFloorScopePort` | C4 | The wiring proof of the before-close site. The production composition of the orchestrator passes the port to the before-close check, and a scoped run happens through it. Red while the orchestrator passes no port. |
| `TestFloorScope_AnUnreadableDiffRunsFull` | C4 | The port returns the whole set. |
| `TestFloorScope_UnionOfSelectAndEarlierRedPackages` | C4, D6 | The set holds both. |
| `TestTestselect_Cycle2824EscapeIsCovered` | C5 | The diff of the 2824 record selects `acs/cycle10`, `acs/cycle1946` and `acs/cycle1950`. |
| `TestShadow_SeatAndBeforeCloseRunTheFullFloorLikeToday` | D8 | At `shadow` each caller runs the full floor. |
| `TestShadow_RecordsAnEscapeWhenTheGateRedIsOutsideTheSet` | C7 | The record names the package and the test. |
| `TestPolicy_TheFloorScopeStageRejectsAnUnknownStage` | C6, D11 | A typo in the stage fails closed. |
| `TestDepDirection_VerifylockImportsNoDomainPackage` | D9 | `internal/verifylock` imports no `core`, no `testselect` and no gate package. |
| `TestLockOrder_AScopedRunTakesTheSameClaim` | D9 | The lock source and the caller are the same as for a full run. |

## 9. Stage and order

| Step | Content | Key it flips | Stage |
|---|---|---|---|
| 1 | The first red test of C1 with the real texts of 2816. It shows which part of the old identity moved. It decides the 0.61 hours of A1. An unpaired `FAIL` package line or a cut text keeps the pair identity. A new pair switches D1 to its fallback. | None | review |
| 2 | C1: the identity repair, with the trace tests and the same-name test. It changes a verdict of `grant` only for equal findings. | None. The bound `retry.floor_convergence_rounds` exists. | enforce |
| 3 | C5, C4, C7 and D10: the selector fixes, the port, the shadow record and the receipt rule. Nothing changes in a run. | `floor_scope.stage` is added and set to `shadow`. | `shadow` |
| 4 | Read two waves of the record. The gate for step 5 is zero escapes over at least two waves and at least 10 gate runs that follow a scoped candidate. | None | review |
| 5 | `floor_scope.stage` to `enforce`, with an ADR, because it changes what `seat` and `before-close` run. | `floor_scope.stage`: `shadow` to `enforce` | `enforce` for C4 |

Order of value: C1 first (0.61 hours, no new key), then C4 (the larger saving, the larger risk). C1 cannot produce a false green. Steps 1 to 3 can run in one wave.

## 10. Verification in a real wave

**M1, the primary measure.** Holds with `source=build-floor` beyond the third, for each cycle, from `HOST_VERIFY_LOCK_HELD`. Wave 200 baseline: 33 holds and 3.00 hours in five cycles (research F1.2). The comparison follows the noise rule of [loop-eval](../architecture/loop-eval.md) (section 7, the limits of n). We compare the sum of the wave and the median of the cycles that failed or repeated. One wave is not a proof of a rate.

**M2, the safety measure.** Escapes: reds of the gate caller outside the scoped set of the last `seat` or `before-close` record. The gate for `enforce` is zero over at least two waves and at least 10 gate runs that follow a scoped candidate.

**M3, the cost of a refusal.** The share of cycles that D1 ended and that a later wave ships for the same item. If this share passes 20%, the bound of `floor_convergence_rounds` rises, not the identity.

**Layers.** We measure each layer, as the [layered latency design](../architecture/layered-latency.md) requires.

| Layer | Measure | Source |
|---|---|---|
| LLM call | Builder rounds for each cycle, and the wall time of each builder dispatch | `phase.dispatched` and `phase.outcome` of the build phase |
| Command | Hold time of each floor run, full against scoped | `HOST_VERIFY_LOCK_HELD`, the `caller` field and the record of C7 |
| Phase | Minutes of the build phase, and of the correction loop | `ORCHESTRATOR_GATE_CORRECTION` to `phase.outcome` |
| Cycle | Lane time of a failing cycle, and the minutes between a refused grant and the old end | `BUILD_FLOOR_CONVERGING`, `ORCHESTRATOR_CYCLE_FAILED` |
| Wave and CUJ | Lock wait sum and ships for each hour for the wave (wave 200: 17.1 hours, console reading) | the wave status, `lanetime` |

**Static and critical-path tests.** The tests of section 8 run in the Go suite. A critical-path test replays the trace of 2816 through the real orchestrator entry and counts the holds. The expected count is 13 before and 7 after (the holds that end before 19:25:53).

## 11. Risks and limits

| Risk | Handling |
|---|---|
| The repaired identity merges two real failures, so a cycle ends that a third round can fix. | The identity keys on (package, test) pairs. `TestFindingIdentity_ADifferentFailedTestChangesIt` and `TestFindingIdentity_SameTestNameInAnotherPackageIsANewFailure` pin it. M3 sets the gate. |
| The scoped run misses a failure that the gate finds. | D2: the gate caller runs the full floor. M2 counts escapes. D7 closes the known ones. The port fails closed. |
| A scoped green is read as a full green. | D10: no receipt green and no design E verdict. A red test pins it. |
| A scoped run reads a stale diff. | The port takes the tree digest at the start and at the end, as design E does. A change in between gives the whole set. |
| The plan changes a file that other plans change. | Section 7 lists the files. The plan does not edit `build_floor_reviewer.go`, the file that design E and the whole-tree guards plan edit. |
| The cause of F3.9 is not the package part of the identity. | Step 1 of section 9 is the first red test with the real texts. D1 is built only after it shows which part moved. |

Limits:

- The plan does not make one floor run faster. The host lock plan and the sharding of `cmd/evolve` do that.
- A cycle with a new cause in each round (2832) still runs the gate caller in each round. It has a fourth round after an audit repair grant. The plan changes nothing there.
- Cycle 2824 saves 0 hours of lock time. Its wall time is the ship recovery loop, which no mechanism of this plan bounds (Q3).
- The savings are arithmetic on five cycles of one wave. The measure of section 10 replaces them.
- A test cannot prove that the selector is complete. M2 is a measure over real waves, not a proof.

## 12. Open questions

| Id | Question | Our default |
|---|---|---|
| Q1 | Does the identity repair of D1 also cover the resumed loop at `go/internal/core/resume.go:485`? | Yes. Both sites use `floorConvergence`, so one repair covers both. `TestFloorConvergence_ResumedLoopUsesTheSameIdentity` runs both entry points. |
| Q2 | Does a refused grant hand off to the rung R3 of the retry ladder, or end the cycle? | End the cycle. The ladder is at `shadow` for build (research F3.5). |
| Q3 | Does the ship recovery loop of 2824 need its own cap? | Out of scope. This plan does not bound it. Its cap is 11, and its gate holds last one minute each. A cap of the loop is a second plan. |
| Q4 | Not used. The id stays so that the other ids keep their meaning. | None |
| Q5 | Which plan edits the composition of the composed gates first? | The console confirms. This plan adds a second caller of `testselect` in the composition. |

## 13. Revision history

| Round | Change |
|---|---|
| 0 | First design: a new package `floorrounds` with a ledger, a signature memory, a selector and a budget. Five approaches. |
| 1 | Round 1: re-scoped onto the existing mechanisms. The research answers why 2816 and 2832 ran on with `floorConvergence`, `testselect` and the retake controller on main. The new package is removed. The signature stop becomes the repair of `findingIdentity`. |
| 1 (cont.) | The selector and its record become a second caller of `testselect`. The ledger becomes a read of the held signals, so `verifylock` does not change. The budget of 9 follows from the round caps. The closing rule belongs to the gate caller. |
| 2 | Round 2: the hold budget (A2, D3, D4, C2, C3) is removed. It restated the round caps and bounded no loop that a cap did not. The identity names (package, test) pairs, and a red test covers two packages with one test name. A scoped green never enters the receipt or a design E verdict (D10). Each mechanism has one stage key (D11), and section 9 names the key of each step. The boundary rows are corrected. |
| exception round (operator) | The flowchart states the condition as D1 does. D1 and the worked example say that the pair identity stops 2816 only on an unpaired `FAIL` package line or a cut text. The 0.61 hours of A1 depend on step 1, and D1 names a fallback in `floorConvergence`. Each composition site of the scoped port gets a wiring test. A red test covers the resumed loop (Q1). Small fixes touch the A1 rows, section 7 and Q4. |
