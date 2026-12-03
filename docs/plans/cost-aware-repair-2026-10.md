# Plan: a cycle stops on a blocker that the lane cannot fix, and a small prescribed fix costs one patch, not one build

- **Status:** partly built, 2026-11-19 (8 of 11 items on main, 1 partial, 2 not started). Earlier status: accepted 2026-10-27 (operator, "build now"). Item 1 (`cost-per-shipped-cycle-measure`) is built: `evolve wave status` prints the cost, and `evolve quality report --scope wave` publishes PQ5; items 2 and 3 have two builds. §11 compares them and gives the parts that move onto the build on `main`. Item 4 is built at `shadow` with its part of item 11: the spend check at each phase boundary. At `enforce`, the stop of ADR-0158 decision 16 (plan D8) acts only at a failed audit, and a passing audit still ships.
- **Decision:** [ADR-0158](../architecture/adr/0158-a-repair-round-runs-only-for-a-finding-the-lane-can-fix-and-the-auditor-applies-a-small-prescribed-fix.md). **Research:** [cost-aware-repair-2026-10](../research/cost-aware-repair-2026-10.md). **Case:** [cycle 2035](../incidents/2026-10-27-cycle-2035-repair-loop.md). **Design of record for the rungs:** [retry-ladder.md](../architecture/retry-ladder.md).

## Table of contents

- [1. Request](#1-request)
- [2. Facts](#2-facts)
- [3. Goals and non-goals](#3-goals-and-non-goals)
- [4. Candidate designs](#4-candidate-designs)
- [5. Decisions](#5-decisions)
- [6. Components](#6-components)
- [7. Order](#7-order)
- [8. Verification](#8-verification)
- [9. Risks](#9-risks)
- [10. Open questions](#10-open-questions)
- [11. Status of the build](#11-status-of-the-build)

## 1. Request

The operator, on 2026-10-27:

> "Do the deep dive and write this 2035 example in the docs, research the best strategy and policy we could apply to improve this problem."

> "I want to take cycle 2035 as an example that we waste all our token for that small changes higher level model can fix immediately, I want to make sure audit will involving fix and trigger another review for it's changes. I need to balance to cost and output otherwise, this project is no use."

Decisions that the operator took before this plan:

- `retry.contract_correction_retries` is 1 ([#1169](https://github.com/mickeyyaya/evolve-loop/pull/1169)).
- The retry ladder L5 and L6 get an `audit_fix` rung in the decider ([#1173](https://github.com/mickeyyaya/evolve-loop/pull/1173)).
- The auditor fixes small prescribed findings in its loaded session. A different fresh seat reviews only that patch, the gates run again, and one escalation then a stop follow.
- A fix of a protected file is a held proposal ([ADR-0157](../architecture/adr/0157-the-loop-works-its-own-code-a-narrow-fence-and-held-proposals.md)).

## 2. Facts

| Fact | Research id |
|---|---|
| Cycle 2035 used 160.1 LLM minutes and 87.4 M cache-read tokens, and it did not ship. | F1.1 |
| 65% of those minutes came after the first audit, which already named the protected blocker. | F1.2 |
| The blocker M1 is on the fence, and two deterministic gates run it. No lane diff can pass. | F1.3 |
| The repair decision reads only the failure class. It has no lane-fixability input. | F1.4 |
| A repair round restarts tdd and build, also for a fix of one test helper. | F1.5 |
| Build is 70% of the minutes and 77% of the cache-read tokens. | F1.6 |
| Two floor refusals cost two new dispatches with the full prompt. | F1.7 |
| Deterministic gates found the blockers. The audits found none of F1, F2 or the empty tests. | F1.8, F1.9 |
| An empty test satisfied a guard. | F1.10 |
| The lane deadline is the 95th percentile of lane times. It grows with each long failure. | F1.11 |
| Triage admitted the same item ten times for 628 LLM minutes. | F1.12 |
| The cycle spent about 41 LLM minutes after the console took its item. | F1.13 |
| The wave cost 101.2 LLM minutes for each shipped cycle. | F1.14 |
| The `audit_fix` decision exists at `shadow`, with no handler. | F1.16 |
| Practice: classify an error before a retry, stop on a failed precondition, and budget the retries. | P2.6 to P2.9 |
| Practice: self-repair gains decay fast, and the quality of the feedback decides the gain. | P2.11 to P2.14 |
| Practice: the reviewer applies a small exact patch, and a second person reviews it. | P2.1 to P2.4 |

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1. Less cost for each shipped cycle | LLM minutes and tokens for each shipped cycle, over one wave | from 101.2 to 75 LLM minutes or less |
| G2. No repair round that cannot converge | repair rounds that start with a hand-off finding that blocks | 0 |
| G3. A small prescribed fix costs a patch, not a build | LLM minutes of an `audit_fix` round | 15 or less, against about 50 for a tdd and build round |
| G4. No loss of quality | escaped HIGH defects found after a ship; the ship rate | no rise; no fall |
| G5. No new way to game a guard | empty tests in changed test files | 0 |

The order of the goals is the order of the operator: cost first, then output. G4 and G5 are limits that the cost cuts must not break.

Non-goals:

- This plan does not change the fence. ADR-0157 owns the fence and the held proposals.
- This plan does not add a new model tier. The retry ladder owns the climb (ADR-0142).
- This plan does not remove the audit. The audit changes its focus.

## 4. Candidate designs

Each design is scored 1 to 5 on each criterion, and 5 is the best. "Build cost" is the cost to build the design, so 5 means cheap. The 2035 column is an estimate of the LLM minutes of cycle 2035 under the design, from the sum of `llm-calls.ndjson` over time.

| Id | Design | 2035 (LLM min, estimate) | Cost per shipped cycle (×2) | Quality (×2) | Safety | Build cost | Weighted sum |
|---|---|---|---|---|---|---|---|
| C0 | Today, with #1169 and #1173 at `shadow` | 160.1 | 1 | 2 | 4 | 5 | 15 |
| C1 | The `audit_fix` rung only | 160.1 | 2 | 3 | 3 | 3 | 16 |
| C2 | The lane-fixability check only, at triage and before each round | 12.3 at triage; 55.8 after round 1 | 4 | 3 | 5 | 4 | 23 |
| C3 | A hard spend limit for each cycle only (90 LLM min) | 90.1 | 3 | 2 | 5 | 4 | 19 |
| C4 | A higher model for each repair round (the cascade alone) | 160 or more | 1 | 3 | 4 | 4 | 16 |
| C5 | C2 + C1 + C3, with the builder self-check, the vacuous-test guard, the final-diff audit and the supersede signal, all at `shadow` first | 12.3 | 5 | 4 | 4 | 2 | 24 |

How each score comes from the facts:

- **C0.** The cost stays at F1.14. The quality score is low, because the audits missed F1, F2 and the empty tests (F1.9).
- **C1.** In cycle 2035, `ChooseAuditFix` declines in round 1 and in round 3 with `unprescribed` (F1.17). Thus C1 alone saves nothing in this case. In a case with one small lane finding, it replaces about 50 LLM minutes of tdd and build with a patch and a review (estimate). The safety score is 3, because the auditor writes code. The second seat (P2.2, P2.4) is the control.
- **C2.** The companion console item existed at triage (F1.12). The estimate is that a triage check stops the cycle after 12.3 LLM minutes. If the triage check misses, the check before round 1 stops it at 55.8, because the audit proved M1 red by an overlay (D3). The item goes to the console, where it took 44 minutes. The quality score is 3, because C2 does not make the audit find F1 or F2.
- **C3.** If the limit had applied, it stops the cycle at 20:29Z, after audit round 2 (F1.15). The estimate is a cut of about 70 LLM minutes, but the limit also stops a good cycle that runs long. Thus its quality score is low.
- **C4.** A stronger model does not reach a protected file (F1.3). It costs more for each round. The research (P2.10) supports a climb only on a measured capability failure, which the ladder already does.
- **C5.** C2 stops cycle 2035 at triage. C1 handles the cases that C2 lets through. C3 is the backstop for each case that the other checks miss. The guard, the audit focus and the self-check raise the quality. The build cost is the highest, so the order in §7 puts the cheapest high-value parts first.

**Why C5 wins.** C2 gives the largest single cut and is cheap, and C5 contains C2. C5 adds the parts that the operator asked for: the audit fix and a second review. It also adds the parts that close the quality gaps of F1.9 and F1.10. C5 wins by one point over C2, so the order builds C2 first. If the shadow wave shows that C1 does not fire, the plan stops after C2 and C3 (see §10).

**Worked example.** With C5 at `enforce`, the triage of cycle 2035 sees the open item `retro-minting-files-through-inbox-add-lane-ac-5-console`. Its `files` are in the fence, and its id starts with the id of the lane item. Triage defers the lane item until the console item is consumed, after 12.3 LLM minutes. The estimate of the wave cost for each shipped cycle is then (506.1 − 160.1 + 12.3) / 5 = 71.7 LLM minutes, against 101.2. It assumes the same five ships.

## 5. Decisions

| Id | Decision | Research id |
|---|---|---|
| D1 | Sort each finding into a lane finding or a hand-off finding, before triage admits an item and before each repair round. | R1, R3 |
| D2 | A hand-off finding cites a fence path (`guards.IsProtectedSurface`) or names an open console item. | F1.3, F1.17 |
| D3 | A hand-off finding that blocks stops the cycle at once, with salvage. A finding blocks when a deterministic gate fails on it, the audit proves a red test on it, or it is HIGH or above. | R2, P2.8 |
| D4 | `ChooseAuditFix` judges only the lane findings. | F1.17 |
| D5 | The auditor applies the patch in its loaded session, inside the files that the prescriptions cite. | R4, P2.1 |
| D6 | A fresh seat of another family reviews only the patch, and the gates run again. | R4, P2.2, P2.4 |
| D7 | One escalation follows a failed patch review: a raised build with the L6 digest. Then stop. | R5, P2.14 |
| D8 | A spend limit for each cycle: LLM minutes, fresh tokens, cache-read tokens and audit rounds. | R6, P2.6, P2.13 |
| D9 | The lane deadline stays as a hang guard, from the times of shipped lanes only. | F1.11 |
| D10 | The build session runs the handoff floor checks before it closes. | R7, F1.7 |
| D11 | A guard refuses an empty test body in a changed test file. | R8, P2.19 |
| D12 | The audit takes the gate results as facts, reviews the final diff and asks if each fix is honest. | R9, P2.21 |
| D13 | A live cycle stops at its next phase boundary when the console claims its item. | R10, F1.13 |
| D14 | `evolve wave status` prints the cost for each shipped cycle, the rounds and the convergence rate. | R11, P2.16 |
| D15 | Each component starts at `shadow`. It moves to `enforce` after one wave on measured evidence and an operator flip. | ADR-0155 decisions 17, 18 |

## 6. Components

The inbox items carry the full acceptance. The rank is the build order of §7.

| Rank | Item id | Component | Red test first | Route |
|---|---|---|---|---|
| 1 | `cost-per-shipped-cycle-measure` | D14: cost and rounds in the wave measures | a wave with 2 shipped and 1 failed cycle prints the sum of the LLM minutes divided by 2 | lane |
| 2 | `repair-fixability-handoff` | D1 to D4 before each repair round | a failure block with a fence-path finding and a gate FAIL returns a stop, not a repair round | lane |
| 3 | `triage-defers-item-with-pending-console-companion` | D1, D2 at triage and admission | a lane item with an open console companion is deferred, with the reason | lane |
| 4 | `cycle-spend-limit-stop-and-handoff` | D8 | a cycle above `max_llm_minutes` at a phase boundary records `CYCLE_SPEND_LIMIT`; at `enforce` it stops with salvage | lane |
| 5 | `vacuous-test-guard` | D11 | `func TestX(t *testing.T) {}` in a changed test file fails the guard | console-manual |
| 6 | `audit-fix-rung-handler` | D5 to D7, through `core.RungHandler` | a chosen `audit_fix` applies a cited patch, dispatches a fresh review seat and runs the gates | lane |
| 7 | `audit-reviews-the-final-diff` | D12 | the audit prompt carries the gate results as facts and the honesty question | console-manual (built as prompt data: the facts block and the rubric; the check of the two report sections is the follow-up `audit-facts-empty-tests`) |
| 8 | `builder-selfcheck-before-close` | D10 | a build that closes with no GREEN self-check for its tree gets the findings in the same session | console-manual |
| 9 | `cycle-stops-when-console-takes-its-item` | D13 | a console claim of the item of a live cycle stops the cycle at the next boundary with `superseded` | lane |
| 10 | `lane-deadline-from-shipped-lanes` | D9 | the deadline from 3 shipped and 2 long failed lanes ignores the failed lanes at `shipped` | lane |
| 11 | `wire-cost-aware-repair-call-sites` | D3, D5, D8, D13 | with the fixability stage at `enforce`, cycle 2035 stops after audit round 1 as `handed-off` | console-manual |

Items 5, 7, 8 and 11 are console-manual, because each one changes a fence path. The paths are `go/acs/regression/` (`integrity_surface.go:37`), the audit persona and rubric (`:44`, `:159`) and the build floor (`:88`). Item 11 changes the phase loop and the cycle seal in `internal/core` (`:87`, `:99`, `:100`) and the audit phase (`:140`).

Items 2, 4, 6 and 9 build pure packages, which are lane work. Their call sites are on the fence, so item 11 wires each package when it lands.

## 7. Order

1. `cost-per-shipped-cycle-measure`. The other parts need a before and after number.
2. `repair-fixability-handoff`. It is the largest cost cut for its size (C2).
3. `triage-defers-item-with-pending-console-companion`. It stops the repeat of F1.12.
4. `cycle-spend-limit-stop-and-handoff`. It is the backstop for each miss of 2 and 3.
5. `vacuous-test-guard`. It is cheap and closes a way to game a guard now.
6. `audit-fix-rung-handler`. #1173 is on main. It needs item 2 to remove hand-off findings first.
7. `audit-reviews-the-final-diff`. It goes with item 6, because the patch review uses the same focus.
8. `builder-selfcheck-before-close`. It needs a way to send findings into a live session (§10, Q2).
9. `cycle-stops-when-console-takes-its-item`.
10. `lane-deadline-from-shipped-lanes`. Item 4 is the cost stop, so this item only makes the hang guard tighter.
11. `wire-cost-aware-repair-call-sites`. The console wires each pure package of items 2, 4, 6 and 9 as soon as that package lands. Without the wiring, no package changes a cycle.

After items 1 to 4 and their wiring (item 11) run one wave at `shadow`, the operator flips them to `enforce`. Items 6 to 10 follow the same rule. Item 5 enforces at once, with its baseline.

## 8. Verification

| Goal | Before (measured) | After (how to measure) |
|---|---|---|
| G1 | 101.2 LLM minutes for each shipped cycle, waves 141 and 142 | `evolve wave status` measures (item 1), one wave at `enforce` |
| G2 | 2 repair rounds with a hand-off finding that blocks in cycle 2035 | count of cycles sealed `handed-off` with the reason `handoff_blocker`, against the repair rounds that start with such a finding |
| G3 | about 50 LLM minutes for the tdd and build of a repair round (cycle 2035, round 2: 51.6) | LLM minutes of each `audit_fix` round in `llm-calls.ndjson` |
| G4 | 2 HIGH regressions escaped the audits of cycle 2035 | HIGH findings of the console reviews after a ship; the ship rate of the wave |
| G5 | 3 empty tests in cycle 2035 | the guard of item 5 on each changed test file |

At `shadow`, each component records what it does at `enforce`. The shadow wave proves two numbers before a flip:

- The cut: the LLM minutes after each `would` stop.
- The false stops: the `would` stops on a cycle that then shipped. The target is 0.

## 9. Risks

| Risk | Control |
|---|---|
| The fixability check stops a cycle that the lane can win. | It stops only on a hand-off finding that blocks. The shadow wave counts false stops before the flip. |
| The auditor writes a large or wrong patch. | The `audit_fix` bounds of #1173 (3 files, 40 lines, 10 code lines, no new production logic). A fresh seat of another family reviews the patch, and the gates run again. |
| The auditor judges its own patch. | The review seat is a new session of another family. It reads only the patch and the prescriptions. |
| The spend limit stops a good long cycle. | The limit is 1.5 to 2 times the largest shipped value (F1.15). The stop writes salvage, so the console can land the work. |
| The empty-test guard refuses a valid placeholder. | A baseline of today's offenders. A test with `t.Skip` and a reason passes. |
| A protected fix escapes the fence through `audit_fix`. | A fence path is a hand-off finding (D2). Under ADR-0157 enforce, a patch on a fence path is a held proposal. |
| More stops mean more console work. | The stop moves work to the place where it converges. The console needed 44 wall minutes (its tokens are not recorded), where the lane spent 104 LLM minutes and did not ship (F1.2). |

## 10. Open questions

- **Q1.** Does `audit_fix` fire often enough to pay for its build? The shadow wave of #1173 records `LADDER_AUDIT_FIX`. If it records `would` on fewer than 1 cycle in 20, build items 1 to 4 and their wiring (item 11), and stop.
- **Q2.** Can the bridge send findings into a live build session before it closes? If not, item 8 becomes a hard rule in the build contract: no handoff without a GREEN self-check receipt for the tree.
  - Answer (2026-11-02): yes, for each `*-tmux` driver. The REPL waiter of the bridge runs the check when the deliverable first appears and pastes the findings into the pane. A driver without a live pane (`claude-p`) runs the flow of today. See item 8 in §11.
- **Q3.** Which family reviews an `audit_fix` patch when the chain has only one family that is healthy? The proposal is to decline the rung and take the repair round of today.
- **Q4.** The spend limit counts fresh tokens and cache-read tokens apart. A cost in money needs a price for each family, which the policy does not have. The plan [token-telemetry-2026-10](token-telemetry-2026-10.md) proposes these weights as policy data (D8).

## 11. Status of the build

Items 2 and 3 have two builds:

- Cycle 2039 landed item 2 on `main` as commit `13ec27e4c`. It added the package `go/internal/fixability`, the key `workflow.repair.fixability.stage` and the ACS `go/acs/cycle2039`, which pins the API.
- The console built items 2 and 3 and their part of item 11 in [#1188](https://github.com/mickeyyaya/evolve-loop/pull/1188), with a different `go/internal/fixability`. [#1189](https://github.com/mickeyyaya/evolve-loop/pull/1189) (item 4) is on top of #1188.

The console keeps the build on `main`, because it shipped and the ACS pins it. The branch `feat/adr0158-fixability-gaps` moves each behaviour of #1188 that `main` does not have onto the API of `main`. It adds no second package and does not change the ACS of cycle 2039. The branch `feat/cycle-spend-limit-v2` moves #1189 onto that branch.

| Behaviour | Acceptance | `main` (cycle 2039) | #1188 | Result |
|---|---|---|---|---|
| Lane and handoff findings, the severity rule, the red paths, the salvage pointer, the stage key | item 2, criteria 1 to 5 | yes | yes | `main` stays |
| A gate failure that names a cited path, the package of a cited Go file, or a test of the finding blocks | D3, "a deterministic gate fails on it" | no | yes | moved: `Input.GateFailures` |
| The words "tests fail" or "predicate failed" in the defect block | D3, "the audit proves a red test"; round 1 has no gate failure | no; only a red path from the caller | yes | moved |
| A console item id must be whole | D2 | no; a substring matches | yes | moved |
| The fence is an input function | not in the acceptance | no; `guards.IsProtectedSurface` | yes | `main` stays; `core` gets the check through `core.WithRepairFixability`, because `guards` imports `core` |
| The name of the rule that blocks, and JSON tags on the findings | not in the acceptance | no | yes | not moved |
| `Companions` and `OpenConsole` | item 3, criteria 1 to 3 | no | yes | moved into `go/internal/fixability` |
| Triage, the census, the wave seed and `evolve inbox batches` defer a lane item with a console companion | item 3, criterion 4 | no | yes, in `inboxmover.RankLaneMenu` | moved into `inboxmover.PartitionLaneMenu`, so the no-work check and `evolve inbox rank` agree with triage |
| The check before a repair round: `REPAIR_HANDOFF`, `repair-handoff.json`, the `handed-off` seal, `HANDOFF_ROUTE`, no code FAIL count, the resume path | item 11 for items 2 and 3 | no | yes | moved |
| `evolve wave status` prints `handed-off (<reason>: <blockers>)` | §8, G2 | no | yes | moved |
| The wave measures and PQ5 count the stops, the `would_stop` decisions and the false stops | §8, the shadow wave numbers | no | yes | moved on `feat/cycle-spend-limit-v2`, with item 4 |

Item 3 names `go/internal/admission/admission.go` as its file. #1188 puts the check in `inboxmover.RankLaneMenu`. This branch puts it in `inboxmover.PartitionLaneMenu`, because all readers of the lane menu call it. The readers are triage, the census, the wave seed, the no-work check, `evolve inbox batches` and `evolve inbox rank`.

Item 8 (`builder-selfcheck-before-close`) landed. `.evolve/policy.json` sets `workflow.builder_selfcheck.stage` to `enforce`. The compiled default is `shadow`:

- `evolve selfcheck build` and `evolve phase verify build` write a receipt with the tree digest of the worktree ([internal-cli-phasecmd](../architecture/packages/internal-cli-phasecmd.md)).
- At `shadow`, the wait runs no floor. The orchestrator records the findings of the review gate as `would_return_in_session` when the build has no GREEN receipt for its tree ([internal-core](../architecture/packages/internal-core.md)).
- At `enforce`, a build dispatch carries a check before the close. The bridge runs it inside the deadline of the wait and pastes the findings into the live session one time ([internal-bridge](../architecture/packages/internal-bridge.md)). The record says `delivered` or `delivery_failed`. The review gate runs the floor again after the close.
- The key is `workflow.builder_selfcheck.stage` ([policy-config](../architecture/policy-config.md)).

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| 1 `cost-per-shipped-cycle-measure` | done | [`d229dc2`](https://github.com/mickeyyaya/evolve-loop/commit/d229dc2291dacc93d13f6e5a37f0002f2ff8b874), [#1184](https://github.com/mickeyyaya/evolve-loop/pull/1184) | none |
| 2 `repair-fixability-handoff` | done | [`13ec27e`](https://github.com/mickeyyaya/evolve-loop/commit/13ec27e4cfe9937f7a7c23537679e8a2d62be306) (cycle 2039), [`0509161`](https://github.com/mickeyyaya/evolve-loop/commit/0509161c19ebe24a5b7a0eb362a5a05b2f4feae6) ([#1188](https://github.com/mickeyyaya/evolve-loop/pull/1188) gaps, in [#1198](https://github.com/mickeyyaya/evolve-loop/pull/1198)) | none |
| 3 `triage-defers-item-with-pending-console-companion` | done | [`0509161`](https://github.com/mickeyyaya/evolve-loop/commit/0509161c19ebe24a5b7a0eb362a5a05b2f4feae6), [#1198](https://github.com/mickeyyaya/evolve-loop/pull/1198) | none |
| 4 `cycle-spend-limit-stop-and-handoff` | done, at `shadow` as §11 says | [`1dab573`](https://github.com/mickeyyaya/evolve-loop/commit/1dab5730260eb219ea7090728f6c2ec5480d1f96), [#1205](https://github.com/mickeyyaya/evolve-loop/pull/1205), [#1206](https://github.com/mickeyyaya/evolve-loop/pull/1206) | none |
| 5 `vacuous-test-guard` | not started | No `emptytests` package on main. | `empty-test-body-guard-in-the-build-floor` |
| 6 `audit-fix-rung-handler` | done | [`9c735c7`](https://github.com/mickeyyaya/evolve-loop/commit/9c735c7d2), [`9b5df33`](https://github.com/mickeyyaya/evolve-loop/commit/9b5df33a6), [`fee4d9c`](https://github.com/mickeyyaya/evolve-loop/commit/fee4d9c4c), [#1236](https://github.com/mickeyyaya/evolve-loop/pull/1236) | none |
| 7 `audit-reviews-the-final-diff` | not started | No change on main. | `audit-reviews-the-final-diff` |
| 8 `builder-selfcheck-before-close` | done | [`75e9d98`](https://github.com/mickeyyaya/evolve-loop/commit/75e9d984d), [`fa70b7d`](https://github.com/mickeyyaya/evolve-loop/commit/fa70b7dde), [#1236](https://github.com/mickeyyaya/evolve-loop/pull/1236) | none |
| 9 `cycle-stops-when-console-takes-its-item` | done | [`d81eb95`](https://github.com/mickeyyaya/evolve-loop/commit/d81eb9540fbe0ddef32072bcf1f896be3e49409e) (cycle 2105) | none |
| 10 `lane-deadline-from-shipped-lanes` | done | [`e919bfd`](https://github.com/mickeyyaya/evolve-loop/commit/e919bfd1d1cbc78282f3f109704b5094cd7b5951) (cycle 2540) | none |
| 11 `wire-cost-aware-repair-call-sites` | partial | The wiring of fixability, spend, handoff and `audit_fix` landed with items 2, 4, 6 and 9 (commits above). The item stays open for the rest. | `wire-cost-aware-repair-call-sites` |

Items 5, 7 and the rest of item 11 are left. Each has an open inbox item, routed `console-manual`. The item for row 5 is named `empty-test-body-guard-in-the-build-floor`, and its name differs from the plan id. Item 11 is partial because its test, "cycle 2035 stops after audit round 1 as `handed-off`", was not checked here: unverified.

## Addendum (2026-11-29): the empty-test fact and the check of the honesty section (item 7, follow-up `audit-facts-empty-tests`)

This addendum adds to §6 row 7 and to the delivery status above. It does not change an earlier decision. It designs the follow-up that row 7 names. Inbox item: `audit-facts-empty-tests`, priority P2, route `console-manual`. Decisions: ADR-0158 decisions 19 and 21 (see §5, D11 and D12).

### Request

The item says: "Add the empty-test fact once [internal/emptytests] is" on main. It is on main now (`go/internal/emptytests/emptytests.go:32`). The item has three acceptance lines:

1. A fixture diff has an empty test body. A fake auditor gives an honesty section that names it.
2. A report that leaves a host-listed empty test unnamed fails "the audit-final-diff grammar at enforce".
3. No second empty-body predicate exists. `auditfacts` calls `internal/emptytests`.

### Terms used here

| Term | Meaning |
|---|---|
| Facts block | The text that `auditfacts.Block` renders into the audit prompt (`go/internal/core/auditfacts/auditfacts.go:56`). |
| Honesty section | The report section `## Guard Honesty Check` (`auditfacts.go:14`). |
| Hollow row | A line of the honesty section that says `hollow` for a test. |
| Section check | The new host check of a report section against the facts. It is proposed here. |

### Findings

**F12.1** `auditfacts` has `Block()` and the prompt string `Rubric`. It has no function that reads a report. `HonestyHeading` appears only inside `Rubric` (`auditfacts.go:14`, `:28`). A search of `go/` for `HonestyHeading` outside tests finds no other use.
*Implication:* acceptance 2 names a grammar and a stage that do not exist. The item cannot be built as a one-slice change.

**F12.2** `emptytests` exports `Scan(goDir)`, which walks a directory on disk, and `Check`. The function `scanFile` takes a file system and a path, and is not exported (`emptytests.go:32`, `:58`, `:118`). The only caller is the gate seed (`go/internal/gateregistry/seed_emptytests.go:25`).
*Implication:* the facts block cannot reuse the predicate until `emptytests` exports a function for source bytes. This is a small change to a protected package (`go/internal/guards/integrity_surface.go:282`, class `GateGuarantee`).

**F12.3** The facts input already holds what the new fact needs: the diff, the untracked files and a `ReadFile` function (`auditfacts.go:43`). `changed()` already lists the changed test functions as `file:Name` (`auditfacts.go:116`). `facts_seed.go` fills these from the worktree (`go/internal/phases/audit/facts_seed.go:33`).
*Implication:* the fact needs no new input. It is the changed test functions that `emptytests` also flags.

**F12.4** The audit phase already checks one report section at classification time. `newAuditClassification` calls `validateExplanationReview`, which reads the section with `reportdoc.Section` and turns a failure into `fail(...)` (`go/internal/phases/audit/classification.go:34`, `:53`, `:63`; `go/internal/phases/audit/explanation_review_gate.go:14`; `go/internal/reportdoc/reportdoc.go:22`).
*Implication:* a section check has a home and a pattern. The check does not need a new stage in the phase loop.

**F12.5** Stage keys with `shadow` and `enforce` exist as a pattern: `workflow.builder_selfcheck.stage` has a typed reader, a range check and a registry row (`go/internal/policy/workflow_builder_selfcheck.go:17`, `go/internal/policy/stage_keys.go:177`). The signal code pattern is `core.CodeBuilderSelfCheck` (`go/internal/core/builder_selfcheck.go:16`).
*Implication:* the stage costs one key, one validator and one signal code. ADR-0158 decisions 24 to 26 already say how a stage moves.

**F12.6** Outside practice agrees on the split. An empty test has zero executable statements. A detector checks that the statement list is empty ([AgNose, 2025](https://sol.sbc.org.br/index.php/encompif/article/download/36481/36268); [AromaDr, 2025](https://sol.sbc.org.br/index.php/sbes/article/download/37078/36863/)). A schema on the output of a judge fixes the form, not the quality. A host needs a check of the content after the schema ([Future AGI, 2026](https://futureagi.com/blog/evaluating-llm-structured-output-modes-2026/); [Comet](https://www.comet.com/site/blog/structured-generation-llm-as-a-judge/)). The Comet page has no date.

*Implication:* synthesis. A host check that runs after the report exists follows from these sources. The host decides which tests exist. The auditor only judges them.

### Candidate designs

| Approach | What it does | Detector stays single | Auditor still judges | Catches an unnamed empty test | Cost and risk |
|---|---|---|---|---|---|
| A. Fact only | Add `empty_test_bodies` to the facts block. Change the rubric text. No report check. | yes | yes | no: the report can skip the line | Lowest cost. Acceptance 2 stays open. |
| B. Fact and section check | A, plus `Problems(report, in)` that requires a row for each listed empty test. The audit phase calls it at classification, at `shadow` first. | yes | yes | yes | One new function, one key, one signal code. A row can still say `honest` for a hollow test. |
| C. The host writes the rows | The host appends a `hollow` row for each empty test. The auditor writes nothing for them. | yes | no for these tests | yes, by construction | The host decides `hollow` with no reading of the test. A test body that is empty on purpose (a placeholder in a skipped file) gets a wrong verdict. |
| D. A gate in the commit chain | Run `emptytests` over the diff in the build floor and ignore the audit report. | yes | n/a | n/a | Decision 19 already puts the guard in the build floor (§6 row 5). D adds no check of the audit report, which decision 21 needs. |

Criteria and scores, 0 to 3, my judgment:

| Criterion | A | B | C | D |
|---|---|---|---|---|
| Meets acceptance 1 to 3 | 1 | 3 | 2 | 0 |
| Keeps one predicate | 3 | 3 | 3 | 3 |
| Keeps the auditor judging (D12: "is this fix honest?") | 3 | 3 | 0 | 3 |
| Cost of a wrong host verdict | 3 | 2 | 0 | 3 |
| Size of the change to protected files | 3 | 2 | 2 | 1 |
| Total | 13 | 13 | 7 | 10 |

A and B tie on the total, but A fails acceptance 1 to 3 as a set, so it does not close the item. B wins. It is the only design that makes the host fact binding and still leaves the judgment to the auditor.

### Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D12.1 | `emptytests` exports `ScanSource(name string, src []byte) ([]Offender, error)`. `scanFile` and `Scan` call it, so there is one predicate. | F12.2 | A copy of the check in `auditfacts`: acceptance 3 forbids it. |
| D12.2 | `auditfacts.EmptyTestBodies(in Inputs) (names []string, known bool)` returns each changed test function (from `changed()`) that `ScanSource` also flags, as `file:Name`. `Block` prints it as `- empty_test_bodies: <list or none or not recorded>`. | F12.3 | All empty tests in a changed file: it blames the diff for old code. |
| D12.3 | The line grammar of the honesty section is `<path>:<Test> - honest|hollow, <reason>`. A row can start with `- ` and can wrap the name in backticks. The check reads the first token of a row. | `Rubric` already says `path:Test - honest or hollow, why` (`auditfacts.go:28`) | A new table format: the persona and the reference file already teach the line form (`agents/evolve-auditor-reference.md:242`). |
| D12.4 | `auditfacts.Problems(report string, in Inputs) (problems, warnings []string)` adds one problem for each listed name that has no row. It adds one for a row with no reason. It adds one when the section is missing and the list is not empty. It returns nothing when the list is `none` or `not recorded`. | F12.1, F12.4 | Fail on `not recorded`: the host cannot decide, so a failure punishes the auditor for a host fault. The block already says `not recorded` (`auditfacts.go:22`). |
| D12.5 | A hollow row is allowed. A row that says `honest` for a listed empty test gives a warning in every stage, not a problem. | F12.6: the host fixes the form, and the auditor keeps the judgment | A failure on `honest`: the host then judges, as in design C. |
| D12.6 | The audit phase calls `Problems` in `newAuditClassification`, next to `validateExplanationReview`. At `shadow` it records the signal `AUDIT_HONESTY_ROWS` with `would_fail` and adds a warning. At `enforce` it calls `fail("guard honesty rows", ...)`. | F12.4, F12.5 | A check in `internal/core`: `core` cannot import `guards`, and the audit phase already owns its report checks. |
| D12.7 | The key is `workflow.audit_honesty.stage`, default `shadow`, with a range check. It moves to `enforce` by decisions 25 and 26: one wave at `shadow` and zero false stops. A false stop is a `would_fail` on a cycle whose report names every test. | F12.5, ADR-0158 decisions 24 to 26 | `enforce` at once: the row grammar has no field data. |

Consequences. The good: the auditor cannot skip a listed empty test without a trace. The bad: a report with a mistyped path fails the check. The problem text must show the expected token. What changes D12.6: the first shadow wave records a `would_fail` on a report that names every test. Then keep `shadow` and loosen the token match.

### Limits

- The check proves that each listed test has a row. It cannot prove that the row is true. The honesty of a row stays with the auditor and the code review of the fix.
- A test that is not empty but has no assertion is not in the list. The predicate of decision 19 flags only an empty body (`emptytests.go:58`).
- When the diff is unknown, the fact says `not recorded` and no check runs.
- The fixture has a path in `core/testdata`, which the item names, but the test lives in `auditfacts`. A builder can keep the path of the item. Go test data usually sits beside the test. Open question, see Q5.

### Worked example

The fixture diff adds this file, and the file has one empty test and one real test:

```
+func TestVacuous(t *testing.T) {}
+func TestReal(t *testing.T) { if got := 1 + 1; got != 2 { t.Fatal(got) } }
```

The facts block lists `changed_tests: go/lib/lib_test.go:TestReal go/lib/lib_test.go:TestVacuous` and `empty_test_bodies: go/lib/lib_test.go:TestVacuous`. A report that has the row `go/lib/lib_test.go:TestReal - honest, asserts the sum` and no row for `TestVacuous` gets one problem: `go/lib/lib_test.go:TestVacuous has no row in ## Guard Honesty Check`. The row `go/lib/lib_test.go:TestVacuous - hollow, empty body` clears it.

### Components

The build order is 1, 2, 3, 4, 5. Slice A is components 1 to 3. Slice B is components 4 and 5. Each component is console-manual because it touches a fence path or an apicover surface (`integrity_surface.go:282`, `:170`, `:171`, `:190`, `:191`).

| No | Component | Files | Red test first | Acceptance |
|---|---|---|---|---|
| 1 | D12.1 `ScanSource` | `go/internal/emptytests/emptytests.go`, its test, `go/.apicover-enforce` row | `ScanSource("x_test.go", "package p\nimport \"testing\"\nfunc TestA(t *testing.T) {}")` returns one offender with `Func` `TestA` | `Scan` returns the offenders that it returned before. An apicover name test exists for `ScanSource`. A test compares `ScanSource` with `Scan`, so a second predicate fails it. |
| 2 | D12.2 the fact and the fixture | `go/internal/core/auditfacts/auditfacts.go`, `go/internal/core/testdata/audit-honesty/empty-test.diff` | `Block` over the fixture prints `empty_test_bodies: go/lib/lib_test.go:TestVacuous` and no `TestReal` | Acceptance 1 and 3 of the item. A test asserts the import of `emptytests`. It asserts that `auditfacts` has no function that walks a test body. The list is `none` for a clean diff and `not recorded` for an unknown diff. |
| 3 | D12.3 the rubric and the persona | `Rubric` in `auditfacts.go`, `agents/evolve-auditor-reference.md` | a test that `Rubric` names `empty_test_bodies` and the row grammar, and that the reference file quotes the same line | one source for the grammar string: the reference file links to `Rubric`; no second copy of the grammar in the persona |
| 4 | D12.4 and D12.5 `Problems` | `go/internal/core/auditfacts/problems.go`, its test | A fake-auditor report has a row for `TestReal` and none for `TestVacuous`. It returns one problem that names `TestVacuous`. A report with the hollow row returns none. A missing section with a non-empty list returns one problem. | Acceptance 2 of the item, at function level. `not recorded` and `none` return no problem. An `honest` row for a listed test returns a warning. All new lines are covered. |
| 5 | D12.6 and D12.7 the stage | `go/internal/phases/audit/classification.go`, `go/internal/policy/workflow_audit_honesty.go`, `go/internal/policy/stage_keys.go`, the signal code, `docs/architecture/policy-config.md` | At `shadow`, the report of component 4 gives the signal `AUDIT_HONESTY_ROWS` with `would_fail`, and the verdict stays. At `enforce`, the same report gives verdict `FAIL` with `overrodeBy` `guard honesty rows`. | An unknown stage value refuses the policy load with the key name. A test in `go/cmd/evolve/policy_readers_strict_test.go` covers the key. The full CI floor runs before the ship: apicover-check, `-race` and the STE lint. |

Order of landing: slice A lands first and adds the fact in the prompt with no host check. Slice B lands at `shadow`. The operator flips the key after one wave, as decision 25 says.

### Open questions

- **Q5.** Does the fixture stay in `core/testdata` as the item says, or move to `go/internal/core/auditfacts/testdata`? The proposal is to follow the item, so the acceptance line stays true. The builder can move the file and update the item in the same change.
- **Q6.** Does the row check need the section at the `## ` level only? `reportdoc.Section` stops at the next `## ` or `# ` line (`reportdoc.go:46`), so a `###` sub-heading inside the section stays in it. The proposal is to accept this.

Amended by: this addendum amends §6 row 7, because the check of the two report sections now has a design. It also amends the open item for row 7 in the delivery status. The original text stays as written.

