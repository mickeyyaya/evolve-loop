# Plan: a rebase that moves the Build base does not abort the cycle at the next explanation refresh

- **Status:** proposed, 2026-11-29. Inbox item: `failure-class-69eac37a3500` (retro auto-filed, recurrence 1, class `tdd|unknown|4ed933534cd3`).
- **Specs that change:** [Build explanation documentation contract](../architecture/build-explanation-contract.md), section "Recovery behavior" (addendum dated 2026-11-29).
- **Decision:** no ADR. The change is reversible and it adds no guarantee. The cause is a missing state, not a new boundary.
- **Related:** [ADR-0105](../architecture/adr/0105-identity-preserving-fleet-rebase.md) (the rebase and the rebind), [incident, cycle 1822](../incidents/2026-10-07-cycle-1822-explanation-refresh-abort.md) (the refresh that aborts on content), [gate, ship and retry waste](gate-ship-retry-waste-2026-11.md).

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Verification](#8-verification)
9. [Risks](#9-risks)
10. [Open questions](#10-open-questions)

## 1. Request

The retro autofiler raised item `failure-class-69eac37a3500` on 2026-11-29 with this action and this single acceptance line:

> "Stop recurring failure class tdd|unknown|class-69eac37a3500 (1 occurrences)" and "Root cause fixed so failure class tdd|unknown|class-69eac37a3500 stops recurring"

The acceptance line cannot be tested. This plan names the root cause, gives the red tests, and replaces the line with test names (section 6).

Terms used throughout:

- **Marker.** The host activation file `.evolve/build-explanation-contracts/cycle-<N>.json`. It holds the sealed worktree and `base_sha`.
- **Snapshot.** The host result file `cycle-<N>-result.json` beside the marker. It holds the approved explanation view, with its own `base_sha`.
- **Seal.** The host step that writes a new snapshot after Build passes its floor.
- **Refresh.** `explanationdocs.RefreshResult`. It runs after each write-capable phase that follows Build. It checks that the snapshot is still true.
- **Rebase.** The fleet rebase that ship recovery runs when main moved after the audit.

## 2. Facts

**F2.1** Cycle 2700 ended in a `FAIL` with the text `refresh Build explanation after tdd: host explanation snapshot does not match the active cycle/run contract` (`knowledge-base/cycles/cycle-2700.md:96`). The phases table of the same file shows this order: ship `FAIL`, build, tdd, retro.
*Implication:* the abort came after a ship failure, not on the first pass.

**F2.2** The ship error was `GIT_FLEET_REBASE_NEEDED` with `original_code=AUDIT_BINDING_HEAD_MOVED`, `audited=3332c84f…` and `current=ef147438…` (`.evolve/runs/cycle-2700/ship-error.json` in the runtime checkout, read 2026-11-29). The signal log shows `ORCHESTRATOR_SHIP_RECOVERY_PATH` at 22:03:09Z.
*Implication:* ship recovery ran the rebase, and the base moved from `3332c84f` to `ef147438`.

**F2.3** The identity proof did not rebind. When the proof declines, the code first calls `explanationdocs.RebaseBuildAndPersist`. Then it returns to Build (`go/internal/core/ship_recovery.go:155-161`). The call moves only the marker (`go/internal/explanationdocs/contract_state.go:195-230`, `advanceMarker` at line 215). It leaves the snapshot on the old base.

The test `TestRebaseBuild_UpdatesBaseAndInvalidatesApprovedSnapshot` (`go/internal/explanationdocs/explanationdocs_test.go:331`) names this as the design: "invalidates approved snapshot".
*Implication:* after a rebase that is not identical, a stale snapshot is the intended state until Build seals again.

**F2.4** On the run files in the runtime checkout (read 2026-11-29), the marker `cycle-2700.json` has `base_sha` `ef147438…`. The snapshot `cycle-2700-result.json` has `view.base_sha` `3332c84f…`, and `run_id`, `contract_version` and `cycle` equal the marker. Only the base differs.
*Implication:* the failing field is `BaseSHA` of the snapshot view. It is not `RunID`, `ContractVersion` or `Cycle`.

**F2.5** The second Build did not seal. At 22:20:20Z the signal log shows `ORCHESTRATOR_PHASE_ABORTED`: `build aborted after verdict=PASS: build floor: this cycle's own TDD predicate failed byte-identically across a Build correction; Build may not edit go/acs/cycle<N>/, so TDD re-authors the predicate`. The seal runs in the Build review (`go/internal/core/build_explanation_handoff.go:206-218`, `SealResult`), and the abort left it out. The router then sent the cycle to tdd.
*Implication:* the cycle reached tdd with a marker on the new base and a snapshot on the old base. The abort was a legal state, not a corrupt one.

**F2.6** The refresh gate asks only if Build ever completed. `explanationRefreshEligible` returns true when `CompletedPhases` holds `build` (`go/internal/core/build_explanation_handoff.go:135-138`). The first Build had completed, so tdd passed the gate. `RefreshResult` then reads the snapshot (`go/internal/explanationdocs/contract_state.go:99-105`).

`readResultSnapshot` compares `View.BaseSHA` with the marker base (`contract_state.go:295-297`) and returns the generic text. The tdd call site treats any error that is not `ErrContent` as an abort (`go/internal/core/cyclerun_postreview.go:15-22`, `build_explanation_handoff.go:147-148`).
*Implication:* a legal wait for a seal reads as a contract fault.

**F2.7** The text at `contract_state.go:296` and `contract_state.go:312` is the same for every fault. The second site joins 10 conditions with `||` (`contract_state.go:311`). They cover these fields:

- the host schema, the contract version, the cycle and the run id;
- the material hash and the view diff hash;
- the view schema, the view contract version, the view cycle and the view base.

No message names the field.
*Implication:* the retro cannot classify the failure (`class unknown`), and a person must open three files to find the field.

**F2.8** The refresh also runs on resume (`go/internal/core/resume_execution.go:206-210`). It uses the same `RefreshResult`.
*Implication:* a fix in `explanationdocs` covers both call sites. A fix in `applyPostReviewGuards` alone does not.

**F2.9** The state machine treats tdd as a writer whose every path reaches Build (`go/internal/core/safety_invariants.go:184`, used at `build_explanation_handoff.go:166`). Such a round is free of the repair budget.
*Implication:* a route back to Build after tdd costs nothing and loses no work. Build was next anyway.

**F2.10** Outside practice splits a stale precondition from an invalid request. Kubernetes keeps `metadata.resourceVersion` as a precondition. A write with an old version gets a 409 Conflict. The standard client re-reads, re-applies and retries ([Optimistic concurrency in Kubernetes](https://www.linkedin.com/pulse/optimistic-concurrency-kubernetes-mahesh-regmi) and [Optimistic concurrency control](https://en.wikipedia.org/wiki/Optimistic_concurrency_control), searched 2026-11-29).

One project, Gardener, advises against a blind retry ([kubernetes-clients.md](https://github.com/gardener/gardener/blob/master/docs/development/kubernetes-clients.md), searched 2026-11-29).

Temporal uses typed errors to split a permanent failure from a transient failure ([resumable activity](https://docs.temporal.io/design-patterns/resumable-activity), searched 2026-11-29). A note on state machines says that a stale command and an invalid command need different handling ([State machines need invalid transitions](https://rsw.lol/notes/state-machines-need-invalid-transitions/), searched 2026-11-29).
*Implication (synthesis):* a snapshot that waits for a seal is a stale precondition. The code must name it with its own type and route it to the owner of the fix. The code must keep the abort for a real identity fault. The search found no source that covers this exact case.

### Worked example: cycle 2700

| Step | Time (UTC) | Marker `base_sha` | Snapshot `view.base_sha` | Result |
|---|---|---|---|---|
| Build 1 and its seal | 21:40 | `3332c84f` | `3332c84f` | equal |
| Ship fails, rebase, identity proof declines, `RebaseBuildAndPersist` | 22:03 | `ef147438` | `3332c84f` | differ (legal, by design) |
| Build 2 aborts at the floor, no seal | 22:20 | `ef147438` | `3332c84f` | differ (legal) |
| tdd passes, then `RefreshResult` | 22:21 | `ef147438` | `3332c84f` | abort with the generic text |

The fix changes only the last row: the refresh sees "awaits a seal" and sends the cycle to Build.

## 3. Goals and non-goals

Goals:

- G1. A cycle that holds a marker on a new base and a snapshot on the old base never aborts at a refresh. It goes to Build, which seals.
- G2. A real identity fault still aborts, and its message names the field.
- G3. The retro can tell the two cases apart, so the class is no longer `unknown`.

Non-goals:

- N1. This plan does not change when Build aborts to tdd on a red TDD predicate. That is a separate rule.
- N2. This plan does not change the identity proof (`RebindIdenticalRebase`). It stays as ADR-0105 B2 gives it.
- N3. This plan does not seal a snapshot in place after a rebase. Only Build can author the explanation for the new base.

## 4. Candidate designs

| Id | Design |
|---|---|
| A | Names only. Split the two mismatch texts by field. Keep the abort. |
| B | Skip the refresh when the snapshot waits for a seal. Return no error and no route. |
| C | A typed `ErrAwaitingSeal` from the reader. `RefreshResult` turns it into `requiresBuild = true`. Split the texts by field for real faults. |
| D | Seal a new snapshot at rebase time, with a flag "needs Build". |
| E | A new cycle-state field `ExplanationSealedBase`. `explanationRefreshEligible` requires that it equals `WorktreeBaseSHA`. |

Criteria, each from 1 (bad) to 5 (good):

- **Fixes the abort** (G1).
- **One source of truth.** No second copy of a fact that the host files hold.
- **No lost guard.** Audit cannot start on a stale snapshot.
- **Small change.** Files and lines.
- **Diagnosable** (G2 and G3).

| Design | Fixes the abort | One source of truth | No lost guard | Small change | Diagnosable | Total |
|---|---|---|---|---|---|---|
| A | 1 | 5 | 5 | 5 | 4 | 20 |
| B | 5 | 5 | 2 | 4 | 2 | 18 |
| C | 5 | 5 | 5 | 4 | 5 | 24 |
| D | 3 | 3 | 3 | 2 | 3 | 14 |
| E | 5 | 2 | 4 | 2 | 3 | 16 |

C wins on the criterion "No lost guard" together with "Fixes the abort". B also stops the abort, but it returns "fine" for a stale snapshot. If the router then chooses Audit after tdd, Audit reads a change with a stale explanation. C returns `requiresBuild`, so the next phase is always Build.

Why the others lose:

- A: the cycle still aborts. Only the text changes. Fact F2.6 shows that the abort is the harm.
- B: it hides the state (see above). It also gives the retro no signal.
- D: the snapshot needs a document authored on the new base (F2.3, N3). A seal without that document approves text that nobody checked. It also breaks the named test `TestRebaseBuild_UpdatesBaseAndInvalidatesApprovedSnapshot`.
- E: the marker and the snapshot already hold the fact. A third copy in cycle state can drift from them (the resume code already reconciles two copies, `go/internal/core/resume_bootstrap.go:40-60`). It also needs a schema change in `CycleState`.

Rejected by fact: a retry of `RefreshResult` after a wait. Nothing changes between the calls, because only a Build seal changes the snapshot.

## 5. Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D1 | `readResultSnapshot` returns `ErrAwaitingSeal` when the snapshot matches the marker in schema, contract version, cycle and run, and only the view base differs. | F2.4, F2.5 | Keep one text: F2.7 shows that it hides the field. |
| D2 | `RefreshResult` maps `ErrAwaitingSeal` to `requiresBuild = true` with no error. | F2.6, F2.8, F2.9 | Skip with no route (B): a stale snapshot can reach Audit. |
| D3 | The identity mismatch text lists the field names that differ, in a fixed order. | F2.7 | One text for all faults (A). |
| D4 | `ErrAwaitingSeal` is its own sentinel. It does not wrap `ErrContent`. | `routeAfterExplanationRefresh` sends each `ErrContent` error through `chargeExplanationReauthor`. That call charges the repair budget for a writer whose paths do not all reach Build (`build_explanation_handoff.go:147-153` and `:165-176`). The incident ([cycle 1822](../incidents/2026-10-07-cycle-1822-explanation-refresh-abort.md), section "The fix") added that rule for stale citations in the Builder's document. A wait for a seal is no fault of the writer, so it charges nothing. | Reuse `ErrContent`: a non-free writer, such as test amplification, pays a round for a state that it did not cause. |
| D5 | The route emits one WARN signal, `ORCHESTRATOR_EXPLANATION_RESEAL_ROUTED`, with `fields.writer` and `fields.marker_base`, `fields.snapshot_base`. | G3: the retro and the console need a code to count. | No signal: the stderr line cannot be counted. |
| D6 | Marker and snapshot stay the only sources of the state. No new field in `CycleState`. | E rejected above. | A field in cycle state. |
| D7 | The check applies at both call sites through `RefreshResult`. | F2.8 | A guard in `applyPostReviewGuards` only. |

Consequence, good: a ship rebase that is followed by an aborted Build no longer ends the cycle. The lane keeps its work. Consequence, cost: one more signal code and one more branch in `RefreshResult`. We revisit D2 if a cycle shows the pair `ORCHESTRATOR_EXPLANATION_RESEAL_ROUTED` more than twice with no Build seal between them (a loop).

## 6. Components

All components are in `go/internal/explanationdocs` or `go/internal/core`. The builder follows the TDD order and writes each red test first. The red test names below are new. Run `evolve code` to find the fixtures `newFixture` (`go/internal/explanationdocs/explanationdocs_test.go`) and `newStaleExplanationFixture` (`go/internal/core/explanation_refresh_reauthor_test.go:24`).

| Id | Component | Red test first | Acceptance | Owner |
|---|---|---|---|---|
| C1 | Add `ErrAwaitingSeal` and return it from `readResultSnapshot` (`contract_state.go:290-299`) when only the view base differs. | `TestReadResultSnapshot_ARebasedMarkerWithAnOldSnapshotIsAwaitingSeal` (seal, `RebaseBuild`, then read: `errors.Is(err, ErrAwaitingSeal)`). `TestReadResultSnapshot_ADifferentRunIsNotAwaitingSeal` (the same read with another `RunID`: not `ErrAwaitingSeal`). | Both tests pass. `go test ./internal/explanationdocs -count=1` has no regression. | console |
| C2 | Name the differing fields in `readResultSnapshotIdentity` (`contract_state.go:301-316`). | `TestReadResultSnapshotIdentity_NamesEachFieldThatDiffers` (table: `ContractVersion`, `Cycle`, `RunID`, `MaterialSHA256` empty, `View.BaseSHA` empty, `View.DiffSHA256` empty). Each row expects its field name in the text and not the other names. | Each message names exactly the differing field. The old text is gone from both sites. | console |
| C3 | `RefreshResult` maps `ErrAwaitingSeal` to `(true, nil)` (`contract_state.go:99-105`). | `TestRefreshResult_ARebasedMarkerBeforeTheReSealRequiresBuild` (same setup as C1: `requiresBuild == true`, `err == nil`). `TestRefreshResult_AnIdentityFaultStillReturnsAnError` (a different `RunID`: `err != nil`, `errors.Is(err, ErrContent) == false`). | Both pass. `TestRefreshResult_UnreadableOrUnboundFailureIsNotAContentFailure` (`refresh_content_failure_test.go:49`) still passes. | console |
| C4 | Register and emit `ORCHESTRATOR_EXPLANATION_RESEAL_ROUTED` in `routeAfterExplanationRefresh` (`build_explanation_handoff.go:140-150`) when the route comes from an awaiting seal. | `TestApplyPostReviewGuards_ATDDAfterARebaseThatLeftTheSnapshotOnTheOldBaseRoutesToBuildAndEmitsTheSignal`. | One signal with the three fields. `cr.scheduledNext == PhaseBuild`. `AuditRepairAttempts` is unchanged. | console |
| C5 | The cycle 2700 replay on the core fixture. | `TestCycle2700Replay_ARebaseThenABuildAbortThenTDDDoesNotAbortTheCycle` (rebase through `RebaseBuildAndPersist`, no seal, then `applyPostReviewGuards(PhaseTDD, passed(PhaseTDD))`). It must fail on `origin/main` with the text of F2.1. | FAIL_TO_PASS: red before C1 to C4, green after. `action != loopAbort` and no `refresh Build explanation after tdd` text. | console |
| C6 | The resume twin of C5. | `TestRunCycleFromPhase_AResumedTDDAfterARebaseRoutesToBuildInsteadOfAborting` (use `resumeRig`, `explanation_refresh_reauthor_test.go:332`). | `cursor` schedules Build. No `resume refresh Build explanation` error. | console |
| C7 | The spec addendum in `docs/architecture/build-explanation-contract.md` (written with this plan). | A docs-review pass: the addendum names `ErrAwaitingSeal` and the new signal. | `evolve docs ste-lint --strict` has 0 findings. | console |

Retro class check (replaces the generic acceptance line of the item): `TestCycle2700Replay_…` (C5) is the FAIL_TO_PASS proof. After it passes, the string `refresh Build explanation after tdd: host explanation snapshot does not match the active cycle/run contract` must not appear in the abort path for a marker-ahead state. The fingerprint `tdd|unknown|4ed933534cd3` comes from that text, so the class cannot form from this cause.

Two existing tests must stay green:

- `TestApplyPostReviewGuards_BindingMismatchStillAbortsAsBatchFatal` (`go/internal/core/explanation_refresh_reauthor_test.go:265`). It changes the worktree, so it fails in `resolveBuildActivation` before the snapshot read.
- `TestRecoverRebaseSplit_RecognizesNewMarkerWithOldApprovedSnapshot` (`go/internal/explanationdocs/explanationdocs_test.go:831`).

## 7. Order

1. C1, then C2, then C3, in `explanationdocs` (one package, one commit). C3 needs the type from C1.
2. C4, C5 and C6 in `core`. They need C3.
3. C7 lands with C1 to C6, so the spec stays true.

The order is bottom up. Each step has a red test that the next step uses.

## 8. Verification

| Goal | Measure |
|---|---|
| G1 | C5 and C6 fail on `origin/main` and pass after the build. Name them in the commit body with the red output. |
| G2 | C2 table: 6 rows, each names one field. C3 second test: a real fault still returns an error. |
| G3 | C4: one `ORCHESTRATOR_EXPLANATION_RESEAL_ROUTED` signal in the replay. |
| No regression | `go test ./internal/explanationdocs ./internal/core -count=1` with `-race`, then the whole-tree ratchets (`apicover-check`, `cover changed`) for the changed files. |

The proof has two layers, as the console rule asks. The static layer is the test run. The authentic layer is the FAIL_TO_PASS on the replay, plus a mutant. The mutant changes C3 to return `(false, nil)` for the awaiting state. That is design B, so C5 or C4 must fail and kill it.

What a test cannot prove: the real order of events on a live fleet. The replay builds the three states (marker ahead, no seal, refresh) with the real functions, but it does not run ship. The first wave after the build gives the live check: count `ORCHESTRATOR_EXPLANATION_RESEAL_ROUTED` signals and the `tdd|unknown|4ed933534cd3` fingerprint.

## 9. Risks

| Risk | Control |
|---|---|
| A loop: Build aborts to tdd, tdd routes to Build, and so on. | Build abort rounds and the ship recovery budget (`attempt 1/6` in the signal of F2.5) bound the loop. The revisit rule at the end of section 5 names the live check. |
| The state "marker ahead of snapshot" comes from a cause other than a rebase, such as a partial write. | `RecoverRebaseSplit` (`contract_state.go`, tested at `explanationdocs_test.go:831`) already handles the partial write on resume and runs before the refresh. C1 limits `ErrAwaitingSeal` to the case where all other identity fields match. |
| A snapshot that stays stale past ship. | `verifyNativeExplanation` (`go/internal/phases/ship/native_explanation_gate.go:13`) still checks the binding at ship. D2 also makes Build the next phase, so the seal comes first. |
| `ErrAwaitingSeal` hides a base that moved backward. | C1 requires only a different base. `RebaseBuild` already checks that the new base is a valid commit (`contract_state.go:206-208`). An open question covers the ancestor check (section 10). |

## 10. Open questions

- Q1. Does `ErrAwaitingSeal` need an ancestor check of the snapshot base against the marker base? Such a check makes a base that moved backward a real fault. Only the identity proof checks ancestry today (`rebind.go`, `isAncestor`). Default in this plan: no check, because `RebaseBuild` is the only writer of the marker base after the first seal.
- Q2. The abort of Build at the floor sends the cycle to tdd while the old snapshot stands. Does the abort path need to seal a "waits for Build" record? This plan says no (N1). A later plan can decide it when the live count of D5 shows how often the state occurs.
- Q3. The failure classifier gives `unknown` for all explanation faults. A later item can map `ErrAwaitingSeal` and the identity faults to named classes. It is out of scope here, because C4 removes the cause of this class.
