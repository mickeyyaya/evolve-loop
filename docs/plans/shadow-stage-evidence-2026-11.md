# Plan: shadow stages that prove themselves on intact, verifiable evidence

- **Status:** partly built, 2026-11-21 (7 of 13 components on main). Earlier status: proposed, 2026-11-15. F5b done 2026-11-19: the `regression_tia` stage retired. Aligned with the final spec and card after review round 1.
- **Research:** [shadow-stage-evidence-2026-11](../research/shadow-stage-evidence-2026-11.md). **Decision:** [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md). **Spec of record:** [shadow-stage-contract](../architecture/shadow-stage-contract.md) (rules S1 to S5, E1 to E4, C1 to C3; fix items F1 to F7). This plan links the spec for each detail and does not repeat it.
- **Related:** [integration-driver-enforce](../architecture/integration-driver-enforce.md) (the EnforceActor card; write-once delivery, rollout section 12), [ADR-0165](../architecture/adr/0165-every-gate-is-a-typed-unit-with-a-conformance-contract.md) (gate contract) and [ADR-0157](../architecture/adr/0157-the-loop-works-its-own-code-a-narrow-fence-and-held-proposals.md) (held proposals).

## Table of contents

- [1. Request](#1-request)
- [2. Facts](#2-facts)
- [3. Goals and non-goals](#3-goals-and-non-goals)
- [4. Candidate designs](#4-candidate-designs)
- [5. Decisions](#5-decisions)
- [6. Components](#6-components)
- [7. Order and dependencies](#7-order-and-dependencies)
- [8. Verification](#8-verification)
- [9. Risks](#9-risks)
- [10. Questions](#10-questions)

## Terms used throughout

- **Stage key, shadow, enforce, escape, false stop:** as in the [research dossier](../research/shadow-stage-evidence-2026-11.md).
- **Evidence record:** one shadow decision, bound into a hash chain.
- **Evidence digest:** a hash over the ordered evidence records of one cycle.
- **Registry:** the existing gate registry (`gatecontract` and `gateregistry`), extended with the shadow-contract fields. There is no second registry.
- **Scorer:** the function that compares a shadow decision with its outcome.
- **Decision version:** a content digest of the Go package closure of the decider, plus the policy subtree that it reads.
- **Grandfather record:** a flip record for a key that was at `enforce` before the contract existed.
- **Seat:** a `console-builder` agent run that builds one component on its own branch.
- **Boundary merge:** the merge of a component branch into `main` by the console at a wave boundary.

## 1. Request

The operator said on 2026-11-15:

- "Carefully review the shadow features and fix the issues if we observed any."
- "Build a strong set of test cases to prevent this type of issue from happening."
- "The evidence and contract is the core of this feature, we must keep both intact and be able to verify, otherwise the whole pipeline is untrustworthy."
- "Start from the research, design, ADR, then building directly from console."

## 2. Facts

| Fact | Research id |
|---|---|
| Pools 2373 and 2378 are "not clean" only because of redelivery. | F2.1 |
| The scan skip keys on the whole tree. It had 2 escapes in about 62 scans (3%). | F2.2 |
| Main CI was red on lint for 5 commits. The main-red stop saw nothing. | F2.3 |
| Two copies of the `pipeline-` rule disagree. The hold stops 5 PASS landings at `enforce`. | F2.4 |
| Three shadow features give no signal. `regression_tia` can skip at most 9 of 44 predicates. | F2.5 |
| The ladder record "unknown at R0 stop R0" comes from `nextItemStartRung`, a hand-coded copy of the decision outside `retryladder`. | F2.6 |
| `max_audit_rounds` 2 stops 40 of 143 shipped cycles. | F2.7 |
| Shadow decisions live in a plain file. The registry is not a protected surface. | F2.8 |
| 10 keys are already at `enforce` (the count of the spec). None has a flip record. | spec section 6.2 |

## 3. Goals and non-goals

| Goal | Measure |
|---|---|
| G1 A shadow decision is a durable, chained record. | An edit, a deletion or a reorder fails `evolve stage verify` in 100% of the mutation tests. |
| G2 A verdict is a function of the chain. | The verdict from a fixture chain equals the golden. |
| G3 A new flip needs a verified verdict. | A new `enforce` without a verified flip record is refused at loop start. |
| G4 The contract cannot weaken unseen. | A removed entry or a lowered threshold fails the ratchet test. |
| G5 The seven known faults close. | The 7 red tests of the spec turn green. |
| G6 An existing enforced key is never refused. | `TestHeadPolicyAccepted` passes with the migration records present. |

Non-goals:

- This plan flips no stage. The operator flips each stage after a `ready` verdict.
- This plan does not defend against a party that rewrites the ledger and the sidecar together (candidate C below addresses it).
- This plan sets no final number for the spend limits. The scorer prints them (F7).

## 4. Candidate designs

Each criterion scores 1 (poor) to 5 (good). A higher total is better. The scores are synthesis from the research findings and the code reads named in each row.

### 4.1 Axis 1: the evidence store

| Candidate | Description |
|---|---|
| A | A per-cycle evidence digest. The seal entry `stage-evidence-seal` of the cycle in the ledger commits to three values. These are the hash of the last record, the record count and the decision counter. The records live in a sidecar file of the cycle. |
| B | A separate hash-chained evidence log with its own tip. The ledger entry cross-links the tip. |
| C | A Merkle log with signed checkpoints (Trillian style). Inclusion and consistency proofs. |

| Criterion | A | B | C | Reason |
|---|---|---|---|---|
| Integrity | 4 | 3 | 5 | A inherits the chain of the ledger. B has two tips that can diverge. C detects a rewrite through old checkpoints (P3.3). |
| Verify cost | 4 | 2 | 5 | A replays only the records of the range. B replays its whole log. C needs O(log n) hashes for one proof. The estimate for A is under 1 second for 10,000 records of 500 bytes. |
| Change size | 4 | 3 | 1 | A adds one ledger entry kind and one package. C adds a log, a signer and a key store. |
| Fit with the ledger | 5 | 3 | 2 | A reuses `entry_seq`, `prev_hash` and `VerifyCycle`. C is a second trust system. |
| Failure modes | 4 | 3 | 2 | A fails closed: a missing record is a count gap. C adds a key to custody and a second trust system to run. |
| **Total** | **21** | **14** | **15** | |

**Recommendation: A.** It scores highest and it needs no new trust system. Choice A matches the seal of spec section 10.2 (E2). Its known limit is a party that rewrites the ledger and the sidecar together. C removes that limit at the cost of key custody. The plan adopts C only if a checkpoint outside the repository becomes necessary (Q3).

### 4.2 Axis 2: the scan-skip key

| Candidate | Description |
|---|---|
| 1 | Exclude impure packages with a hand data list. Add a detector that proposes entries. |
| 2 | Reuse the Go test cache (testlog-tracked environment and files) as the key. |
| 3 | Record the inputs that a package reads (`go test -json` plus the testlog) into the key. |
| 1+ | Candidate 1, plus an escape-driven denylist. An escape adds the package to a stored impure set. |
| 4 | One purity predicate, shared by the scan skip and the TIA. It is the closure of `regressiontia.escapeHatches`. The cache is default-deny: only a package that the predicate proves pure is cacheable. A hand list holds overrides only. |

| Criterion | 1 | 2 | 3 | 1+ | 4 | Reason |
|---|---|---|---|---|---|---|
| Integrity | 2 | 3 | 4 | 3 | 4 | 1 and 1+ fail open: a new impure package is cached until it escapes once, which is the failure class of F2.2. 2 misses `TestMain` files and child processes (P3.5). 4 caches only what it proves, and the escape scorer checks the rule. |
| Verify cost | 5 | 2 | 2 | 5 | 5 | 2 keeps its state in `GOCACHE`, outside the ledger. 3 needs a learn run and a key run. 4 reads the import closure and needs no run. |
| Change size | 5 | 2 | 1 | 4 | 3 | 2 drops `-count=1` and shares one cache across lanes. 3 needs an unstable test-binary option. 4 extracts one function and wires two callers. |
| Fit with the codebase | 3 | 1 | 3 | 3 | 5 | Purity already has a home in `regressiontia`. 1 and 1+ add a second home. 4 reuses the first. |
| Failure modes | 2 | 2 | 3 | 3 | 4 | A list rots (1). A false hit poisons the cache (2). 4 fails closed. Its gap is a standard library path that reads files without an `os` import, and the hatch list data covers it. |
| **Total** | **17** | **10** | **13** | **18** | **21** | |

The scores of candidates 1 and 1+ changed in round 1 of the review. The first scoring ignored the home of purity in `regressiontia` and the fail-open behavior of a list.

**Recommendation: 4.** The fail-open list (1 and 1+) is rejected, because the scan skip can cache the next impure package until it caused an escape. The spec (F2) decides the same. Candidate 3 stays a later option. It needs a stable testlog interface that nobody has verified.

**Comparison: Go's testlog-tracked cache.** The Go test cache is dynamic. It records, at run time, the environment variables and files that the test binary reads. It reruns the test when one changed (P3.5). It does not track files that `TestMain` opens or what a child process reads.

The key of candidate 4 is static: the content hash of the package closure. It is sound only for a package whose closure reaches no input that the hash does not cover. The default-deny predicate guarantees that. For I2 (the `acssuite` and `guards` escapes, which read the environment, `.git` and children), the static rule is stricter than the Go cache.

Candidate 2 stays rejected. The repository rule already says that the Go cache does not see files that tests read through `..` (`CLAUDE.md`). The research notes of 2026-11-15 are the source of this description, not a test run.

## 5. Decisions

| Id | Decision | Because (research and spec) |
|---|---|---|
| D1 | The evidence store is candidate A, matched to the seal entry. | F2.8, P3.3, I4.4; spec E1, E2 |
| D2 | The scan-skip key is candidate 4: one purity predicate, default-deny, a hand list for overrides only. | F2.2, P3.5, I4.7, I4.10; spec F2 |
| D3 | A new stage flips only on a verified, chained flip record. | F2.8, I4.2, I4.3 |
| D4 | One registry home. The shadow contract extends `gatecontract.Entry` and its seeds in `gateregistry`. `core` and `ship` each own a `StageActor` port. `cmd/evolve` builds the entries and injects them. No `stagecontract` package with its own registry exists. | ADR-0165 decisions 15 and 16; spec D2, D6 |
| D5 | The contract tests ship with a baseline of known violations that only shrinks. Each fix removes its entries. | A red test must not break `main` (ADR-0165 decision 8) |
| D6 | The hold uses the routing predicate. Protected paths still hold. | F2.4 |
| D7 | The scorer counts a false stop, an escape and a conflict as three classes. | I4.9 |
| D8 | An empty chain scores `not ready` with a typed error. | I4.2 |
| D9 | The decision version is the digest of the Go package closure of the decider plus the policy subtree that it reads. It is not the build id and not the whole policy. | I4.6; spec E4 |
| D10 | Migration: a grandfather flip record for each key already at `enforce`, written once by `evolve stage migrate`. C2 applies to new flips. | Spec section 6.2 |
| D11 | The C2 check runs in the loop-start preflight, not in the policy loader. | Spec section 6.3 |
| D12 | E2 uses an in-memory decision counter. The seal home is the one in spec section 10.2 (E2). It is its own unconditional `defer` in `runCycle` and in the resume path, registered before the `abnormalEpilogue` defer. It writes one `stage-evidence-seal` ledger entry on every exit. No other seal home exists. | Spec E2 |
| D13 | F6 deletes `nextItemStartRung`. The ladder decision comes from `retryladder.Next`. The ADR-0076 floor stays a separate named rule. The build tier is `max(tier of the ladder target, floor tier)`. No ADR is reversed. | F2.6; spec F6 |
| D14 | A redelivery at `shadow` is information and not a failure (card part 0). Write-once at `enforce` through a `WritePolicy` strategy stays in the card's PR (c), parts 7 and 8. The clean-wave count of `integration.stage` is the `Promotion` data of its registry entry (the one promotion home). | Card sections 10 and 12 |

D5 needs a note. A red test on `main` fails CI. The baseline lists each known violation as a `(key, rule)` pair. The test fails for a violation that is not in the baseline. A fix removes its pairs. A new key cannot add a pair without the operator (C1).

## 6. Components

Each component has its own branch, `console/<id>-<slug>`. A seat builds it with these gates:

1. A failing test first, seen red for the right reason.
2. 100% coverage of the changed functions.
3. No code comment.
4. The review fleet: code-simplifier, then architecture-reviewer and code-reviewer in parallel, then the fixes.
5. A boundary merge by the console.

| Id | Component | Rules and fixes | Red test first | Acceptance |
|---|---|---|---|---|
| K1 | Extend `gatecontract.Entry` with the `Shadow` field (signal, decider, enforce actor, scorer, fields, emit sites, promotion, closure, policy subtree). Seed the entries in `gateregistry`. Add the `StageActor` ports in `core` and `ship`, and the injection in `cmd/evolve`. Unify the stage type. Add the baseline and the conformance tests. | S1 to S5 | `TestEveryStageKeyHasRegistryEntry`, `TestEnforceBranchActsAtEnforce`, `TestEverySignalCodeHasNonTestEmitter`, `TestShadowSignalCarriesWouldFields`, `TestNoStringTypedStageField` | The walk reads the typed policy schema, not the live `policy.json`. The scope and the count of keys come from the schema. A wiring test for each row drives the stage at `enforce` through the production entry point, with a counting spy injected through the `StageActor` port. It does not test that a symbol exists. The test fails for a violation outside the baseline. |
| K2 | Evidence recorder (`stageevidence`), the in-memory decision counter, the evidence record, the per-cycle digest and the seal. | E1, E2 | `TestEvidenceEditFailsVerify`, `TestEvidenceDeleteFailsVerify`, `TestEvidenceReorderFailsVerify`, `TestDeciderReturnWithoutWriteMarksIncomplete`, `TestEvidenceWriteFailureMarksCycleIncomplete`, `TestLateDecisionNotCounted`, `TestFailedCycleEvidenceIsSealedAndScored` | The seal home is the one in spec section 10.2 (E2). It is its own unconditional `defer` in `runCycle` and in the resume path, registered before the `abnormalEpilogue` defer. It writes one `stage-evidence-seal` entry on every exit (10 cases). A decision after the seal is a `late` record that no count includes. Each mutation of the spec turns a named test red. |
| K3 | `evolve stage verify`, `evolve stage report`, the scorer interface and the decision version. | S4, E3, E4 | `TestEveryStageHasScorerAndVerdict`, `TestVerdictRecomputesFromFixtureChain`, `TestScorerMutationChangesGolden`, `TestVersionDigestStableUnderUnrelatedChange`, `TestVersionDigestChangesWithDeciderClosure`, `TestEvidenceOfOtherVersionNotCounted` | The verb prints the range, the digest, the counts and each counted case. A broken chain gives `not ready` and a typed error. The digest covers the closure of the decider and its policy subtree. `TestPromotionReachableByGoodBehavior` replays N cycles with unrelated code and policy edits and expects `ready`. |
| K4 | Protected contract: manifest paths and the ratchet file. | C1 | `TestRegistryRatchet`, `TestViolationBaselineOnlyShrinks`, `TestContractPathsAreProtectedSurface` | The registry, the recorder, the baseline and the tests match `IsProtectedSurface`. A removed entry or a lowered number fails. No second C1 surface exists. |
| K4b | Migration: `evolve stage migrate` writes one grandfather record for each key at `enforce`, and one genesis record. It runs once. | C2 | `TestHeadPolicyAccepted` | The test loads the policy of HEAD with the migration records present and expects acceptance. It also expects that the check is inactive before the genesis record exists. The ratchet holds the genesis record. |
| K5 | Flip verb, loop-start preflight check and `evolve stage status`. | C2, C3 | `TestPreflightRefusesEnforceWithoutFlipRecord`, `TestStageGateRefusesNotReadyVerdict`, `TestStageStatusListsEveryRow`, `TestStageGateRefusesEnforceWithoutActor` | A key at `enforce` with no flip record of any kind is refused at loop start with a typed error. The `policy` package imports neither the ledger nor the scorers. The status verb lists every row of every key and shows `grandfathered` and `flip pending` apart. |
| F6 | Delete `nextItemStartRung`. The ladder decision comes from `retryladder.Next` with a complete input. | S2, S5 | `TestEscalatedBuildTier_UnknownClassStartsNotStop`, `TestNoDecisionLiteralOutsideDecider` | Both tests are red today (spec F6). The ADR-0076 floor is a separate named rule with its own entry and signal. One function names the build tier `max(tier of the ladder target, floor tier)` and has its own test. |
| F5 | Signals for `audit_cascade` and `parallel_evaluate`. Fix F5b retired the `regression_tia` signal and its tests. | S1 | `TestRecordCascadeShadow_EmitsSignal`, `TestOrchestrator_ParallelEvaluateShadowRecordsBatch`, `TestShadowIsNotOff` | Each feature emits one registered signal and one evidence record. `parallel_evaluate` at `shadow` computes the batch and runs serially. The decider moves to the package `parallelevaluate`. |
| F4 | The hold uses the routing predicate. | S5 | `TestSharedRuleHasOnePredicate`, a `Decide` case for `pipeline-repair` | `pipeline-repair` that touches no protected path gives `Hold == false`. A fence path gives a `protected:` reason. The same change adds the "Amended by ADR-0167" note to ADR-0157 decision 8. |
| F2 | Scan skip: the shared `regressiontia.Pure` predicate, default-deny `cacheable` and the override list. | S4 | `TestScanShadow_AmbientEnvChangeDoesNotHit`, `TestCacheable_RefusesPackagesThatReadTheEnvironmentOrGit`, `TestCacheable_DefaultDenyForUnlistedImpurePackage`, `TestScorerCountsFalseStopEscapeConflict` | An unlisted package that imports `os/exec` in its closure is not cacheable. The TIA and the scan skip call the same predicate. An escape proposes an override and writes nothing by itself. |
| F1 | Train delivery at `shadow`: card part 0 (R-a and R-d, the `Redelivered` field and its readers). | S4 | `TestPromotionReachableByGoodBehavior` | A replay of pool 2378 gives a clean wave. A redelivery at `shadow` is information, not a failure. The clean-wave count (N >= 2 clean shadow waves) is the `Promotion` data of the `integration` registry entry. The scorer counts the chained pool outcomes as evidence records. Card part 7 (write-once at `enforce`) and part 8 (H6) stay in the card's PR (c). |
| F3 | Main-red stop for step keys. | S4 | A CI-source test in `main_red_stop_test.go`, and a lane-fixes-the-step test | A red lint step on main opens a stop. A lane that does not fix it gets `CodeMainRedPark`. A lane that fixes it is admitted. An unreadable CI source fails open with a signal. The schema moves to `main-red-stop/v2` with a v1 migration. |
| F7 | Spend limits from the shipped distribution. | S4 | `TestSpendLimitWouldStopShippedCycles` | The 2% and the window of 100 cycles are the `MaxFalseStopPct` and `WindowCycles` fields of the entry, not prose. The test replays a fixture distribution (`testdata/spend_distribution.json`) and does not read the live ledger. The numbers go to `policy.json` from the printed output. |

## 7. Order and dependencies

The spec fixes the order of work (section 8). First come the type unification and registry extension with the baseline. Then come the integrity layer, the migration and the preflight check, and last the fixes. The fix order F6, F5, F4, F2, F1, F3, F7 is a priority, not a dependency chain. Each fix depends only on the components in the table.

| Phase | Components | Depends on | Reason for the place |
|---|---|---|---|
| P0 | K1 | none | The baseline makes each later fix measurable. |
| P1 | K2 and K4, then K3, then K4b, then K5 | K2 and K4 need K1. K3 needs K2. K4b needs K2 and K4. K5 needs K3 and K4b. | A fix without chained evidence cannot prove itself. The check must not be active before the genesis record exists. |
| P2 | F6, F5, F4, F2, F3 | K1 and K2 for each | The cheap fixes that remove a lost escalation or a false stop come first. Each fix emits through the K2 interface. |
| P2 | F7 | K1, K2 and K3 | The scorer prints the distribution. |
| P2 | F1 | K1, K2 and card part 0 | Part 0 ranks first in the card's PR (c). Parts 7 and 8 stay in the card. |
| P3 | The flip of each new stage by the operator | K5 and a `ready` verdict | The preflight refuses a flip without a verified record. |

```mermaid
flowchart LR
  K1 --> K2 --> K3
  K1 --> K4
  K2 --> K4b
  K4 --> K4b
  K3 --> K5
  K4b --> K5
  K1 --> Fixes[F6 F5 F4 F2 F3]
  K2 --> Fixes
  K3 --> F7
  Card[EnforceActor card] --> F1
  K2 --> F1
  K5 --> Flip[operator flip]
```

Two rules for the console:

1. Open each branch from `origin/main`. Do not stack a branch on another open branch.
2. After a rebase, run `evolve pr refresh`.

## 8. Verification

| Check | Command or test | Pass |
|---|---|---|
| Each component | `go test -count=1` for the changed packages | N/N PASS, no regression |
| Changed-function coverage | the apicover and cover-changed gates | 100% |
| Docs | `evolve docs ste-lint --strict --changed refs/remotes/origin/main --added` | 0 findings |
| Integrity | the mutation set of the spec (section 5) | each mutation turns its named test red |
| Wiring | the wiring test of K1 for each row | the spy acted at `enforce` |
| Migration | `TestHeadPolicyAccepted` | the policy of HEAD is accepted |
| Reproducibility | `evolve stage verify <key>` on the fixture chain | equals the golden |
| Contract | `evolve stage status` | every row passes for the flipped key |

The 7 red tests of the spec are the measure of G5. The count of green tests must reach 7 of 7 before the last flip.

## 9. Risks

| Risk | Control |
|---|---|
| A sidecar write fails and the cycle looks complete. | E2: the in-memory counter, the count and the `incomplete` mark. A cycle with a gap never counts. |
| A decider returns without a write. | The counter rises before the write, so the seal sees a counter above the record count. |
| A cycle ends on an exit that skips the seal. | The seal home of spec section 10.2 (E2): its own `defer`, registered before the `abnormalEpilogue` defer, one `stage-evidence-seal` entry on every exit. `TestFailedCycleEvidenceIsSealedAndScored` drives 10 cases. |
| The ledger entry gets too large. | The sidecar holds the records. The seal entry holds the digest only (spec D7). |
| A rewrite of ledger and sidecar together. | The protected paths and the ship gate limit who can. Q3 holds the checkpoint option. |
| A new impure package is cached. | The cache is default-deny. The escape scorer checks the rule and proposes overrides. |
| Evidence never reaches the sample size, because the version changes each cycle. | D9: the version covers the decider closure and its policy subtree only. K3 replays unrelated edits and expects `ready`. |
| The loop refuses its own policy on the first start after the merge. | K4b writes the grandfather records first. The preflight check is inactive until the genesis record exists. |
| The baseline of known violations grows. | The baseline is protected (C1). A new pair needs the operator. |
| F1 needs card part 0. | Part 0 ranks first in the card's PR (c). No other component waits for the card. |

## 10. Questions

The spec decided the other questions of round 1 of this plan. They are closed:

| Round-1 question | Closed by |
|---|---|
| Home of the record in the ledger. | The seal home and the `stage-evidence-seal` entry are those of spec section 10.2 (E2). The entry carries the digest, the count and the counter. The records live in a sidecar. The seat of K2 reads `go/internal/core/ports.go` and the ledger adapter before it picks the field names. |
| The policy digest rule. | D9 and spec E4: the policy subtree that the decider reads. |
| The source of the build id. | Not needed. The version is a content digest. The builder of K3 computes the closure with the closure walk of `regressiontia`. |
| A stable testlog interface. | Only candidate 3 needs it, and candidate 3 stays a later option. |

Open questions for the operator:

- **Q1** The `regression_tia` decision (spec D5): split the corpus into pure and I/O predicates, or retire the stage. The recommendation is to split, and to retire if fewer than 9 predicates are pure. Decided 2026-11-19: 0 of 44 predicates are pure, so the stage retired (F5b).
- **Q2** The minimum sample (`MinDecisions`) of each `Promotion` entry. No source sets it (research section 5). The first scorer run proposes values from the data.
- **Q3** If a checkpoint outside the repository is needed. Decide after K2 and K3 run for one wave.

## Delivery status (2026-11-21)

PR links: [#1473](https://github.com/mickeyyaya/evolve-loop/pull/1473), [#1474](https://github.com/mickeyyaya/evolve-loop/pull/1474), [#1485](https://github.com/mickeyyaya/evolve-loop/pull/1485), [#1536](https://github.com/mickeyyaya/evolve-loop/pull/1536), [#1586](https://github.com/mickeyyaya/evolve-loop/pull/1586), [#1605](https://github.com/mickeyyaya/evolve-loop/pull/1605).

| Component | Status | Change lists | Open item |
|---|---|---|---|
| K1 registry and baseline | partial: the `Shadow` field and the conformance tests are on main. The `StageActor` ports and `TestEnforceBranchActsAtEnforce` do not exist. | [#1473](https://github.com/mickeyyaya/evolve-loop/pull/1473) [`35ad832`](https://github.com/mickeyyaya/evolve-loop/commit/35ad83205) (`go/internal/gatecontract/shadow.go`, `go/internal/gateregistry/stage_conformance_test.go`) | shadow-contract-k1b-stage-actor-ports |
| K2 evidence recorder and seal | done: the recorder, the seal, the ledger reader, the wiring in `core` and `ship`, and the two emitters are on main. | [#1675](https://github.com/mickeyyaya/evolve-loop/pull/1675), [#1801](https://github.com/mickeyyaya/evolve-loop/pull/1801) | none |
| K3 `evolve stage verify`, report, version | done, 2026-11-20 | cycle 2554 [`cd9a257`](https://github.com/mickeyyaya/evolve-loop/commit/cd9a257ff), [#1586](https://github.com/mickeyyaya/evolve-loop/pull/1586) [`e7c2a66`](https://github.com/mickeyyaya/evolve-loop/commit/e7c2a666f) | none |
| K4a typed key list and 6 seeds | done | [#1693](https://github.com/mickeyyaya/evolve-loop/pull/1693) (`go/internal/policy/stage_keys.go`, `go/internal/gateregistry/seed_stage_keys.go`) | none |
| K4b protected contract and ratchet | built, 2026-11-27: `stage_contract_ratchet.json`, `TestRegistryRatchet`, `TestGenesisRequiredIsOneWay`, `TestContractPathsAreProtectedSurface`. The PR number is not known yet. | this change | none |
| K4c migration | built, 2026-11-27: `evolve stage migrate`, the flip record kinds, the pure check and the report-only preflight check. The operator has not run the migration. | this change | the operator runs `evolve stage migrate --dry-run`, then `evolve stage migrate` |
| K5 flip verb and preflight | not started: `cmd_stage.go` has `verify` and `report` only. | none | shadow-contract-k5-stage-flip |
| F6 delete `nextItemStartRung` | done, 2026-11-20 | [#1536](https://github.com/mickeyyaya/evolve-loop/pull/1536) [`88fce05`](https://github.com/mickeyyaya/evolve-loop/commit/88fce058d), cycle 2552 [`5cd11df`](https://github.com/mickeyyaya/evolve-loop/commit/5cd11df69) | none |
| F5 cascade and parallel_evaluate signals | done, 2026-11-17 | [#1485](https://github.com/mickeyyaya/evolve-loop/pull/1485) [`2752dfd`](https://github.com/mickeyyaya/evolve-loop/commit/2752dfd0f), [#1542](https://github.com/mickeyyaya/evolve-loop/pull/1542) [`9115443`](https://github.com/mickeyyaya/evolve-loop/commit/911544392) | none |
| F5b retire `regression_tia` | done, 2026-11-21 | [#1605](https://github.com/mickeyyaya/evolve-loop/pull/1605) [`fd36f33`](https://github.com/mickeyyaya/evolve-loop/commit/fd36f3334) | none |
| F4 hold uses the routing predicate | done, 2026-11-16 | [#1474](https://github.com/mickeyyaya/evolve-loop/pull/1474) [`f1d9c29`](https://github.com/mickeyyaya/evolve-loop/commit/f1d9c29f9) | none |
| F2 scan skip, shared purity predicate | done, 2026-11-16 | cycle 2420 [`21d3527`](https://github.com/mickeyyaya/evolve-loop/commit/21d35270c) (`scanshadow_purity_test.go`, `regressiontia.Pure`) | none |
| F1 train delivery at shadow | done, 2026-11-17 | [#1485](https://github.com/mickeyyaya/evolve-loop/pull/1485) [`2752dfd`](https://github.com/mickeyyaya/evolve-loop/commit/2752dfd0f) (`TestPromotionReachableByGoodBehavior`) | none |
| F3 main-red stop for step keys | not started: the `main-red-stop/v2` schema is only a rejected value in `mainstop/record_test.go:70`. | none | none (draft: shadow-contract-f3-main-red-step-keys) |
| F7 spend limits | not started: no `TestSpendLimitWouldStopShippedCycles`. | none | shadow-contract-f7-spend-limit-retune |

Nine components are on main (K2, K3, K4a, F6, F5, F5b, F4, F2, F1). K1 is partial. K4b and K4c are built in the change of 2026-11-27 and wait for a merge and for the operator migration. K5 and F7 wait in open inbox items. F3 is unfinished and has no open inbox item.

The chain of evidence (K2) is sealed in the ledger, but no stage flips on a verified record until K5 exists. The status of ADR-0167 stays "Proposed" and looks stale: some of its fixes are on main.

## Addendum 2026-11-29: the five handoff stage keys (K4a follow-up)

This addendum designs the inbox item `handoff-pair-stages-emit-their-shadow-signals`. It does not change the text above.

This addendum is the one design of this item. The addendum of the same date in `docs/plans/shadow-contract-k2-k4-2026-11.md` took a different design (one code `HANDOFF_CHECK_SHADOW`). This addendum supersedes it. The ids F-A, D-A, A and H in the two files are separate: cite them with the file name. K4a recorded five `no-signal` rows and raised the ceiling of the baseline from 82 to 87. The item asks for an emitter at each decision site, and for a ceiling of 82.

### A1. Request

The item says: "Each of the five handoff-pair stage keys emits a shadow signal with its would-fields at the site that makes the decision." Its fix text names `go/internal/gateregistry/testdata/stage_violations.json`. That file does not exist on `origin/main` (ade3651). The rows now live in `go/internal/gateregistry/stage_contract_ratchet.json`: the ceiling is at line 3 and the five rows are at lines 1429 to 1447. Section 6 of the shadow-stage-contract spec still names the old file (`docs/architecture/shadow-stage-contract.md:259`). The builder must correct that line.

### A2. Facts

| Id | Fact | Source |
|---|---|---|
| F-A1 | Five pairs are valid policy keys. `StageKeys()` adds one `handoff.<pair>.stage` key for each pair. | `go/internal/policy/handoff.go:15-21`, `go/internal/policy/stage_keys.go:59-61` |
| F-A2 | The five seeds have a key and nothing else. The scan cache gate is the only outside seed with a signal, a site and fields. | `go/internal/gateregistry/seed_stage_keys.go:8-20` |
| F-A3 | `build-audit` has one decision site. `walkLedgers` reads the stage, and at enforce it turns the findings into a FAIL. At shadow it only returns. | `go/internal/phases/audit/chain_ledgers.go:46-65` |
| F-A4 | `triage-tdd` and `tdd-build` have one decision site: `HandoffReviewer.Review`. It copies the stage into the check (line 75), then approves at shadow (line 82) or rejects at enforce (lines 84-87). The cycle wires it with `pol.HandoffConfig()`. | `go/internal/core/handoff_reviewer.go:64-88`, `go/cmd/evolve/cmd_cycle.go:662` |
| F-A5 | `Review` returns at once for a phase that ends no pair. Only tdd and build end a pair. | `go/internal/core/handoff_reviewer.go:43-46,70-73` |
| F-A6 | `scout-triage` has a request builder with no non-test caller, and an evidence kind `disposition` that no resolver reads. The CLI refuses `--pair scout-triage` as "a pair without a request". The spec says that the pair has no request block. | `go/internal/handoff/request/request.go:43-53`, `go/cmd/evolve/cmd_handoff.go:33,115`, `go/cmd/evolve/cmd_handoff_test.go:411`, `docs/architecture/phase-handoff-contract.md:178` |
| F-A7 | `intent-scout` has no pair constant, no request builder and no check. The name exists only in `knownHandoffPairs` and in the spec table. | `go/internal/policy/handoff.go:17`, `docs/architecture/phase-handoff-contract.md:96` |
| F-A8 | The conformance test asks four things of a signal row. The code is registered. The field list is not empty. The emit site is a non-test function that its directory calls. The function holds a string literal for each field. | `go/internal/gateregistry/stage_conformance_test.go:96-103,140-168` |
| F-A9 | An unknown pair in `policy.json` fails at load with a message that lists the known pairs. The runtime policy has no `handoff` block. | `go/internal/policy/handoff.go:53-56`; `grep -c handoff` on the runtime `policy.json` found none |
| F-A10 | Only two keys call `recordStage` today (the retry ladder and the held proposals). Signal-only seeds, such as `resume.identity.stage`, emit a signal and do not write an evidence record. | `go/internal/core/retry_ladder.go:274`, `go/internal/phases/ship/held_proposal_gate.go:110`, `go/internal/core/stage_evidence.go:68` |
| F-A11 | Claimed in flight: the item lists `seed_stages.go`, `stage_conformance_test.go` and `stage_contract_ratchet.json`. This build edits `seed_stage_keys.go` and the ratchet. It must start from a tree that has those PRs. | triage of this item, 2026-11-29 |

*Implication of F-A3, F-A4:* three of the five keys have a real decision site now. The item is buildable for those three with no new design.
*Implication of F-A6, F-A7:* two keys have no site to emit from. An emitter there sits in code that decides nothing. The conformance test passes, and the evidence is false.

### A3. Candidate designs

| Criterion | A. Build a site for all five | B. Emit at the three real sites, retire two keys | C. Emit at the three sites, keep the two keys with a stub emitter |
|---|---|---|---|
| Rows removed from the baseline (target 5) | 5 | 5 (3 by emitter, 2 by deletion) | 5 |
| Evidence is true (an emitter sits where a decision is made) | yes | yes | no: two emitters report a decision that nobody makes |
| Size | L: a resolver for `disposition`, a request builder and a check for `intent-scout`, a reviewer for the triage phase, persona text | M | S |
| Risk to a running cycle | medium: new rejections at enforce | low | low |
| Fail loudly on a misuse | a new pair works | an operator who sets a retired pair gets a load error (F-A9) | an operator sets `enforce` on a pair that does nothing, and gets no error |
| Needs the operator | no | no | no |
| Reversible | yes | yes: add the key back with its emitter | yes |

Sources for the practice that we compare against. Each source is a practitioner post, not a standard.

- Gatekeeper advises an explicit `dryrun` action. It advises a review of the audit log before `deny`. A missing field defaults to `deny` ([OneUptime, 2026-07-25](https://oneuptime.com/blog/post/2026-07-25-gatekeeper-enforcement-actions/markdown), found by search on 2026-11-29). *Implication:* a stage that is set but inert is the opposite of this advice. This points away from C.
- Shadow designs promote on a sample size and a match rate. The team states both before the launch ([Dark Launch System Low-Level Design, techinterview.org](https://www.techinterview.org/post/3233468857/lld-dark-launch/), retrieved 2026-11-29). *Implication:* evidence from a site that never decides has no match rate. This points away from C.
- An LLM-agent runtime paper reports that a shadow run exposed a false positive. Enforce repeats it each day ([arXiv 2610.05981](https://arxiv.org/pdf/2610.05981), retrieved 2026-11-29). *Implication:* the value of a shadow signal is in the real decisions. This supports B.

**Decision D-A1: design B.** Because: F-A3 and F-A4 give three real sites. F-A6 and F-A7 show that two keys have none. Design C breaks rule S1 of the shadow-stage contract. S1 asks for the signal "from the one place that decides" (`docs/architecture/shadow-stage-contract.md:130`).

Rejected: A, because it builds a feature (a triage reviewer and an intent check) to satisfy a counter. The plan `phase-handoff-contract-2026-10` already owns that feature (H12 and open question 2). Rejected: C, because it hides the gap.

**What changes this decision:** a request, a resolver and a check for `scout-triage` or `intent-scout` land on main. That change adds the key back with its emitter in the same PR.

**Consequence.** The two retired pairs leave `knownHandoffPairs`. Policy load rejects them with the known-pair message. The spec table keeps both rows, marked "no stage key until its check exists". This is a scope cut and not a one-way door, so no ADR is needed. The addendum cites ADR-0141, which names the five pairs.

### A4. Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D-A2 | The three emitters share no signal code. Each of `HANDOFF_BUILD_AUDIT_SHADOW`, `HANDOFF_TRIAGE_TDD_SHADOW` and `HANDOFF_TDD_BUILD_SHADOW` has its own code. | Each seed and each ratchet entry holds one `signal` for one key (`seed_stage_keys.go:10-16`). One code for each key keeps the key-to-code map one to one. A shared code needs a `pair` field, and every reader of the signal must then filter on it. | One code `HANDOFF_CHECK_SHADOW` with a `pair` field (the superseded addendum in `shadow-contract-k2-k4-2026-11.md`): a reader that forgets the filter mixes two pairs. |
| D-A3 | The code of the two reviewer pairs is emitted by one function, `emitHandoffShadow`, in a new file `go/internal/core/handoff_shadow.go`. It picks the code from the pair. The seed of each key names this function. | One site decides for both pairs (F-A4). A second function repeats the first. | One function for each pair: duplicate logic. |
| D-A4 | Forecast fields for the reviewer pairs: `stage`, `pair`, `outcome`, `would_reject`, `would_block`, `unmet`, `blocked`. `would_reject` is true when the check outcome is not `pass`. `would_block` is true when the outcome is `blocked`. | These are the facts that `Review` uses at enforce (`handoff_reviewer.go:84-87,96-111`). | A bare `outcome` field: the scorer cannot count a false stop without a forecast field (`docs/architecture/shadow-stage-contract.md:14-15`). |
| D-A5 | Forecast fields for `build-audit`: `stage`, `findings`, `would_fail`. `would_fail` is true when `ledgerFindings` is not empty. The emitter runs in `walkLedgers` before the early return, so it runs at shadow and at enforce. | The early return at `chain_ledgers.go:56-58` is the shadow branch. The emitter must run before it. | An emit only at shadow: enforce loses its record. |
| D-A6 | The emitters send a signal only. They do not call `recordStage`. A named follow-up item adds the evidence record for these three keys. | F-A10: signal-only seeds are the norm. `ReviewInput` has no recorder port, so a record needs a wider change that K5 owns. The ceiling of 82 does not need it. | A recorder port in this change: it widens the scope and touches `core/stage_evidence.go`, a guarded surface (`go/internal/guards/integrity_surface.go:272`). |

### A5. Components

| Id | Component | Red test first | Acceptance |
|---|---|---|---|
| H13a | `handoff_shadow.go` in `go/internal/core`: register the two codes, add `emitHandoffShadow(in ReviewInput, pair string, check handoff.Check)`. `Review` calls it after `in.recordHandoff` (line 76) for each reviewed pair, at both stages. | `TestHandoffReviewer_AtShadowACheckThatFailsEmitsWouldReject` (shadow, outcome `unmet`, expects one event with `would_reject=true`); `TestHandoffReviewer_AtShadowAPassingCheckEmitsWouldRejectFalse`; `TestHandoffReviewer_ARejectedAtEnforceStillEmits`; `TestHandoffReviewer_APhaseThatEndsNoPairEmitsNothing` (the phase returns at line 72) | The events carry each field of D-A4 as a literal. The emit stays inside `Review` and the verdict does not change. |
| H13b | `chain_ledgers.go`: register `HANDOFF_BUILD_AUDIT_SHADOW` in the audit package and add `emitLedgerShadow` through `a.req`-side `shadowEmitter` (`go/internal/phases/audit/shadow_signals.go:7`). `walkLedgers` calls it before the stage branch. | `TestChainLedgers_AtShadowTheEmitterReportsWouldFail` (findings non-empty, stage shadow); `TestChainLedgers_NoFindingsEmitsWouldFailFalse`; the existing `TestChainLedgers_AtShadowTheVerdictDoesNotChange` must stay green | The event has the fields of D-A5. A nil emitter does not panic. |
| H13c | `seed_stage_keys.go`: fill `signal`, `site` and `fields` for the three keys. `closure` names `internal/handoff` and `internal/auditchain` for the keys that read them. | `TestEverySignalCodeHasNonTestEmitter`, `TestShadowSignalCarriesWouldFields` already exist. Run both first and see the five rows still present (red on `TestViolationBaselineOnlyShrinks` after you add the emitters and before you edit the ratchet) | Each emit site function is called from its directory (`calledInDir`) and uses its `Ref`. |
| H13d | Retire `intent-scout` and `scout-triage`: remove them from `knownHandoffPairs`, from the two seed lines, and from the tests that list five pairs (`go/internal/policy/handoff_test.go:15,76,107,187-198`). | `TestHandoffPolicy_ARetiredPairIsRejectedAtLoad` (expects the known-pair error for `intent-scout` and `scout-triage`); `TestStageKeysListsOnlyPairsWithADecisionSite` (the list holds three `handoff.*` keys) | Policy load names the retired pair and the three known pairs in its error. |
| H13e | The protected ratchet `stage_contract_ratchet.json`. In `violations`: remove the five `handoff.*.stage` rows (rule `no-signal`; lines 1429 to 1447 on `origin/main`). In `entries`: remove the two entries of `handoff.intent-scout.stage` and `handoff.scout-triage.stage` (lines 998 and 1015). In the three kept entries, set `rules` to the seven rules of the `gates.scan_cache_gate` entry (line 947). Set `signal`, `fields` and `emit_sites` to the seed values. Set `baseline_ceiling` to 82. | `TestViolationBaselineOnlyShrinks` and `TestRegistryRatchet` (red before the edit, green after). `TestRegistryRatchet` also checks that the entries count equals `len(StageEntries())` (`go/internal/gateregistry/stage_contract_ratchet_test.go:59-61`). | `baseline_ceiling` is 82. The `violations` count is 82. The `entries` count equals `len(StageEntries())`. No new row. |
| H13f | Docs: correct `docs/architecture/shadow-stage-contract.md:259` (file name and ceiling), mark the two pairs in `docs/architecture/phase-handoff-contract.md:92,96`, and add the three codes to `docs/architecture/signal-codes.md`. | `evolve docs ste-lint --strict --changed refs/remotes/origin/main --added`; the signal-code doc check of the repository | 0 findings. |

Order: H13a, H13b and H13d can run in parallel (three disjoint files). H13c follows H13a and H13b. H13e follows H13c and H13d. H13f goes last.

### A6. Verification

| Claim | Static check | Authentic check |
|---|---|---|
| The five rows are gone and the ceiling is 82 | `TestViolationBaselineOnlyShrinks` | `jq '.baseline_ceiling, (.violations|length)'` on the ratchet prints `82` and `82` |
| Each emitter fires at the real decision | the three red tests of H13a and H13b | Mutant: delete the call in `Review`. `TestHandoffReviewer_AtShadowACheckThatFailsEmitsWouldReject` must fail. Mutant: move the call after the early return in `walkLedgers`. The shadow test must fail. |
| A retired pair fails loudly | `TestHandoffPolicy_ARetiredPairIsRejectedAtLoad` | `evolve policy check` on a file with `"handoff":{"intent-scout":{}}` exits non-zero |
| The verdict did not change | `TestChainLedgers_AtShadowTheVerdictDoesNotChange` and `TestHandoffReviewer_AtShadowACycleWritesTheCheckAndKeepsItsVerdict` | Both stay green with no edit to their text |

### A7. Risks and limits

- The in-flight PRs touch the ratchet and `seed_stages.go` (F-A11). Rebase first. If the ceiling moved, count again: the target is "the rows of the five handoff keys are gone", and the number follows.
- The signal gives the scorer a count, not an evidence record (D-A6). K5 cannot flip these keys on a verified record until the follow-up item adds `recordStage`. This addendum does not claim that K5 can flip them.
- The shadow value of `would_reject` for `triage-tdd` has a judge layer (H10) that this design ignores. The judge result is a later field.
- **Q-A1**, open question for the operator: may the build retire two pair names, or must the pairs stay in the policy for a later check? The recommendation is to retire. No inbox item is needed, because the change is reversible.

### A8. Inbox follow-ups

1. `handoff-pair-stages-record-stage-evidence`: a recorder port in `ReviewInput` and the audit request, then `recordStage` for the three keys (D-A6).
2. The build item for H13a to H13f, with the id of this inbox item in its source.
