# Plan: a correction round stops on a proven blocker and sends the item to the console

- **Status:** built, 2026-10-19 (7 of 7 components on main). Earlier status: built, 2026-10-19.
- **Design:** [blocker-exit.md](../architecture/blocker-exit.md). **Decision:** this plan (no ADR; the change adds an exit to the ADR-0117 floor loop). **Research:** §2 of this plan.

## Table of contents

1. Request
2. Facts
3. Goals and non-goals
4. Candidate designs
5. Decisions
6. Components
7. Order
8. Verification
9. Risks
10. Open questions

## 1. Request

The console gave the task on 2026-10-18: "there is no exit for a constraint conflict the builder cannot satisfy, so correction rounds are burned and the work is discarded." The task asks for a deterministic exit. The floor must verify the claim of the builder and never trust it. The outcome is "blocked: needs console", not a code FAIL.

A note from the coordinator on the same day added a rule: "keep its core phase-agnostic ... behind an interface or seam that takes the phase's request and output". The build floor is the first caller.

**Terms.**

| Term | Meaning |
|---|---|
| floor failure | One string that the build handoff floor returns. One string is one deterministic check that failed. |
| blocker claim | One failure defect in the `evolve-verdict` sentinel that starts with the word `BLOCKER`. |
| proven blocker | A claim that the host verified, where each floor failure names only the files of proven claims. |
| console route | The `route-console` path of the inbox. The item gets `route: console-manual` and the reason. |

**Worked example (cycle 1946).** The builder wrote `BLOCKER protected-path go/internal/core/phase_bindings_selfcheck.go:138 <why>`. The file is on the protected-surface manifest. The lane did not change it. The two floor failures name only that file. Thus the round stops after the first rejection, and the item goes to the console with the diagnosis.

## 2. Facts

### 2.1 Local evidence

| Id | Fact | Source |
|---|---|---|
| F1 | Cycle 1946 sealed FAIL after 3 corrections. The only uncovered function was `writeBuildSelfCheckArtifact` in a protected file. | `.evolve/runs/cycle-1946/audit-fail-reason.json` |
| F2 | In rounds n8 and n9 the builder said that the one-line fix is in a file that the phase must not edit. The floor sent the same failure again. | `cycle-1946/build-report.md` §Correction 2 and §Correction 3 |
| F3 | Cycle 1950: `TestC1950_001` demands 100% on `AppendResolvedFingerprint`. `TestC1950_002` forbids any production edit under `go/internal/core`. The builder wrote a FAIL verdict with this conflict. | `cycle-1950/build-report.md:2`, predicates at `a6075085d:go/acs/cycle1950/predicates_test.go` |
| F4 | The floor printed `cover strict: internal/core: 100.0% < 100.0% FAIL`. The `%.1f` format rounded 99.97% up to the floor. | `go/internal/coverstrict/coverstrict.go` `measureFloor` (before this change) |
| F5 | The loop `reviewWithCorrections` had only two exits: approval, or the rung budget spent. | `go/internal/core/cyclerun_correction.go` |
| F6 | The TDD phase already has a console route for a predicate that reads a protected path. It sets a coded diagnostic, and `cycleoutcome` routes the item. | `go/internal/core/tdd_protected_route.go`, `go/internal/cycleoutcome/cycleoutcome.go` `routeRefusal` |
| F7 | `cycleclassify.Classify` lets the sentinel of the last phase outrank a coded record of the same phase. | `go/internal/cycleclassify/classify.go:62` |
| F8 | A FAIL verdict preserves the worktree and stamps the salvage snapshot. | `go/internal/core/cyclerun.go` `finalizeCycle`, `continuation_stamp.go` |

### 2.2 Outside practice (live WebSearch, 2026-10-18)

| Id | Practice | Source |
|---|---|---|
| P1 | LLMs cannot reliably self-correct without an outside signal. The bottleneck is error detection. | [Huang et al., "Large Language Models Cannot Self-Correct Reasoning Yet"](https://huggingface.co/papers/2310.01798); [Kamoi et al., critical survey](https://arxiv.org/pdf/2406.01297) |
| P2 | Self-evaluation is often overconfident or stubborn, so self-reported feedback needs a check. | [Self-Contrast](https://arxiv.org/pdf/2401.02009) |
| P3 | LLM agents are miscalibrated about when to escalate. An escalation decision must weigh the cost of an error against the cost of the escalation. | [Act or Escalate?](https://arxiv.org/pdf/2604.08588) |
| P4 | An agent workflow can abort when a plan is unrecoverable and escalate to a person as a fallback. | [SHIELDA](https://arxiv.org/pdf/2508.07935) |
| P5 | An extrinsic check of task state can decide an early exit and save many steps. | [Early exit for LLM agents](https://arxiv.org/pdf/2505.17616v2) |
| P6 | Practitioners cap retries and send persistent failures to a person, with explicit triggers. | [PromptLayer glossary](https://www.promptlayer.com/glossary/self-correcting-agent); [CoddyKit](https://www.coddykit.com/courses/learn_ai_engineering/human-in-the-loop-escalation-10645986) |
| P7 | A constraint solver explains "unsatisfiable" with a minimal unsatisfiable subset (MUS). The subset names the constraints that conflict. | [Liffiton and Sakallah, CAMUS](https://sun.iwu.edu/~mliffito/publications/jar_liffiton_CAMUS.pdf); [CPMpy MUS](https://cpmpy.readthedocs.io/en/io/api/tools/explain/mus.html) |

### 2.3 Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| P1, P2: do not trust self-report | Adopt | The host verifies each claim with deterministic checks (D2). |
| P3, P4: escalate to a person | Adopt | The console route is the existing escalation (F6). |
| P5: extrinsic early exit | Adopt | The check runs before each correction round (D1). |
| P6: retry cap | Keep | The rung budget stays the round cap. The blocker exit is a third exit. |
| P7: name the conflicting constraints | Adopt, in small form | A `predicate-conflict` claim names the two predicates and the path (synthesis). |
| An LLM judge for the claim | Reject | P1 and P2 show that a judge has the same weakness as the builder. |

## 3. Goals and non-goals

**Goals.**

1. A proven blocker stops the correction rounds at the first rejection that carries it.
2. A claim that the host cannot prove changes nothing. The lane still fails after the rounds.
3. The outcome is a distinct ending: `blocked-needs-console`, with the `BLOCKER_ROUTE` diagnostic.
4. The item goes to the console with the diagnosis, and the salvage snapshot stays.
5. The coverage text never shows a percent below the floor as the floor.
6. The floor text tells the lane when a block is in a protected file, or is a dead error branch.

**Non-goals.**

- The general request, build and check loop of the operator. This plan gives only its "proven blocker" exit.
- A proof that a branch is unreachable. The dead-branch note is a hint and gates nothing.
- New blocker kinds beyond the two in the task.

## 4. Candidate designs

| Criterion (weight) | A: trust the verdict class | B: host proves claims in the review loop | C: classify at closeout only |
|---|---|---|---|
| A lane cannot escape a real FAIL (5) | 1 | 5 | 4 |
| Rounds saved (3) | 5 | 5 | 1 |
| Reuses the console route (2) | 3 | 5 | 5 |
| Phase-agnostic core (2) | 2 | 5 | 3 |
| **Weighted total** | **30** | **60** | **39** |

- **A** adds a failure class such as `blocked`, and the loop trusts it. P1 and P2 rule it out.
- **C** lets the rounds run out, then reads the claim at closeout. F1 shows that the rounds are the cost, so C saves nothing.
- **B** wins. It proves the claim at each rejection and ends the loop at once. It reuses the TDD route pattern (F6).

## 5. Decisions

| Id | Decision | Source |
|---|---|---|
| D1 | The loop checks for a proven blocker before it spends each correction. | F5, P5 |
| D2 | The host proves each claim with file, manifest and predicate checks. It never trusts the text. | P1, P2 |
| D3 | A proof needs every floor failure to name only proven files, with no cut diagnostic. | synthesis |
| D4 | Only coverage and ACS predicate failures can be explained. A plain unit-test failure cannot. | F1, F3 |
| D5 | The core is phase-agnostic: `BlockerProver.Prove(BlockerCase) BlockerProof`. | coordinator note |
| D6 | The ending reuses the coded-refusal path: `BLOCKER_ROUTE` routes to the console. | F6 |
| D7 | `BLOCKER_ROUTE` outranks the sentinel of the lane, through `Disposition.OutranksSentinel`. | F7 |
| D8 | The ending is a FAIL verdict, so the salvage snapshot stays. | F8 |
| D9 | The coverage text adds decimals and the statement count when one decimal reads as the floor. | F4 |
| D10 | The prover, its build caller and the note writer join the protected-surface manifest. | ADR-0064 |
| D11 | The prover cuts each failure into items, and each item must name only proven files. | review round 1 |

## 6. Components

| Id | Component | Red test first | Owner |
|---|---|---|---|
| K1 | `coverstrict.belowFloor` | `TestMeasure_APercentJustUnderTheFloorNeverPrintsAsTheFloor` | console |
| K2 | `BlockerProver` and `BlockerRouteDiagnostic` (`blocker_proof.go`) | `TestBlockerProver_AClaimThatIsNotRealStillFails` | console |
| K3 | Build caller and loop exit (`build_blocker_exit.go`, `cyclerun_correction.go`) | `TestBuildBlockerExit_AProvenBlockerEndsTheRoundsAndRoutesTheItemToTheConsole` | console |
| K4 | Floor notes (`floor_blocker_notes.go`) | `TestBlockNoter_AProtectedUncoveredBlockSaysToDeclareABlocker` | console |
| K5 | Code, disposition and classify precedence (`cyclestate`, `cycleclassify`) | `TestClassify_AHostProvenBlockerOutranksTheLanesOwnFailSentinel` | console |
| K6 | Console route wiring proof (`cycleoutcome`) | `TestApplyFailure_AProvenBuildBlockerRoutesTheItemConsoleWithTheDiagnosis` | console |
| K7 | Manifest entries | `TestProtectedSurfaceManifest_CoversTheBlockerProof` | console |

## 7. Order

1. K1 first, because it is independent and fixes the misleading text.
2. K2, because K3 and K4 depend on its types.
3. K4, because K2 reads the uncovered-block lines that K4 writes.
4. K3, which joins K2 to the loop.
5. K5 and K6, which carry the ending to the inbox.
6. K7 last, when the file names are final.

## 8. Verification

| Goal | Measure | Before | After |
|---|---|---|---|
| 1 | Build dispatches on a proven blocker | 4 (1946: n6 to n9) | 1 (`TestBuildBlockerExit_AProvenBlocker...`) |
| 2 | A false claim escapes | not applicable | 0 of 16 refused cases escape (`TestBlockerProver_AClaimThatIsNotRealStillFails`, `...DoesNotExcuseAFailure...`) |
| 3, 4 | Item route after the ending | `failure_count` bump | `route: console-manual` with the reason (`TestApplyFailure_AProvenBuildBlocker...`) |
| 5 | Text for 3412 of 3413 statements | `100.0% < 100.0%` | `99.97% (3412 of 3413 statements) < 100.0%` |
| 6 | Notes on a protected or dead block | none | one note each (`TestBlockNoter_...`) |

## 9. Risks

| Risk | Control |
|---|---|
| A lane claims a protected file to skip a reachable branch. | The ending is not a PASS. The console sees the claim, and the work does not ship. The dead-branch hint must not gate (the request), so this risk stays. |
| A lane edits a predicate, or deletes a test, to make a false proof. | The host compares the predicates with a copy from the phase request. A test file that lost lines in the directory of the path refuses the claim. |
| A failed `git diff` reads as an empty diff. | The caller sends an evidence fault, and the prover refuses. |
| A bare file name in a failure matches a file of the same name in another package. | The claim path must exist and be protected or guarded. The risk stays small (synthesis). |
| A lane edits the floor code to fake the evidence. | D10 puts the prover and the note writer on the manifest. |
| A blocked cycle advances the consecutive-FAIL count. | ADR-0141 decision 10: the sequential loop keeps the count as it was (`IsProvenBlockerResult`), and the batch breaker sees no failure digest. The cycle still counts as no ship. |

## 10. Open questions

- The general loop of the operator can reuse `BlockerProver` for other phases. Each phase must supply its own `Explainable` function.
- A route for a cycle with more than one committed item. Today the route needs exactly one item, as the TDD route does.

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| K1 `coverstrict.belowFloor` | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/coverstrict/coverstrict.go:129` | none |
| K2 `BlockerProver`, `BlockerRouteDiagnostic` | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/core/blocker_proof.go` | none |
| K3 build caller and loop exit | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/core/build_blocker_exit.go` | none |
| K4 floor notes | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/core/floor_blocker_notes.go` | none |
| K5 code, disposition and classify precedence | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/cycleclassify/classify.go`, `go/internal/cyclestate/result.go` | none |
| K6 console route wiring proof | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/cycleoutcome/blocker_route_test.go` | none |
| K7 manifest entries | done | [#983](https://github.com/mickeyyaya/evolve-loop/pull/983), [`b1e702d`](https://github.com/mickeyyaya/evolve-loop/commit/b1e702dd0); `go/internal/guards/integrity_surface.go` | none |

One change delivered all seven components on 2026-10-19. Nothing is left. The handoff plan reuses this exit for its H5 blocker proof.

## Addendum 2026-11-29: a blocker on a frozen acs predicate

This addendum keeps the history above as it was. It designs the inbox item `blocker-proof-accepts-a-protected-acs-predicate` (P1, console route, protected surface). It adds a rule to the prover. It does not change K1 to K7.

> **The request.** "A correct protected-path blocker on an acs predicate is always refused, so a lane that hits a frozen or impossible predicate burns its retries and fails." (inbox item, 2026-11-02, cycles 2073 and 2089). The same gap cost cycle 2520 a build of 1 h 56 min ([incident 2026-11-18](../incidents/2026-11-18-blocker-claims-on-a-protected-test-file-were-refused-in-cycles-2508-and-2520.md)).

**Terms used in this addendum**

- **frozen predicate**: a Go file `go/acs/cycle<K>/<name>.go` whose name ends in `_test.go`, that the lane must not change. Section A.3 defines it with a deterministic rule.
- **own predicate**: a frozen predicate with `K` equal to the cycle number. TDD wrote it before the build phase.
- **shipped predicate**: a frozen predicate with `K` below the cycle number. An earlier cycle shipped it.
- **compile diagnostic**: a failure line of the form `<path>:<line>:<column>: <message>`. The Go compiler prints the column. A failed assertion of `testing.T` prints only `<path>:<line>:`. Sources, both read 2026-11-29: [Go issue 24344](https://golang.org/issue/24344) and the [compiler column change](https://go.googlesource.com/go/+/2a5cf48f91c0a59eeb01b97ca6afaca311324206). Check the exact format against a real run (test R4).

### A.1 Facts

**F11.1** `verifyProtectedPathClaim` accepts a path only when `c.Protected(path)` is true (`go/internal/core/blocker_proof.go:211`). The manifest entry for acs is `/go/acs/regression/` only (`go/internal/guards/integrity_surface.go:38`). Thus a claim on `go/acs/cycle1932/predicates_test.go` ends with "is not on the protected-surface manifest, so the lane can edit it".
*Implication:* the protected-path kind cannot name any cycle predicate today.

**F11.2** `verifyPredicateConflictClaim` calls `claimTargetProblem` (`blocker_proof.go:224`). That function refuses each path that ends in `_test.go` (`blocker_proof.go:248`). A predicate-conflict claim always names a test file when the file to fix is a predicate.
*Implication:* the second kind is closed for the same files.

**F11.3** The host already seals the predicates of the cycle before the build phase (`go/internal/core/orchestrator.go:642`, `cr.predicatesAtBuild`). It reads them again at proof time (`go/internal/core/build_blocker_exit.go:62`). `caseFault` refuses each proof when the two sets differ (`blocker_proof.go:132`). `claimFileProblem` refuses a path in the diff and a directory with removed test lines (`blocker_proof.go:255`).
*Implication:* the host can already say, without an LLM, that an own predicate is unchanged. No new evidence source is needed.

**F11.4** `buildFloorExplainable` accepts a failure that starts with `./acs/cycle<N> (-tags ...): unit tests FAIL` (`build_blocker_exit.go:26`, `:28`). `namesOnlyProvenFiles` ignores a `_test.go` token that no claim names, and it requires each named non-test file to be proven (`blocker_proof.go:325`).
*Implication:* a failure that names only a proven predicate file is already explained. This is also the weak point: a real defect in the work of the lane prints `predicates_test.go:88` too.

**F11.5** Acceptance criterion 1 says "a frozen or this-cycle acs predicate". Criterion 2 says a test file "the lane may edit" is still refused. The code has no rule that says which predicate is frozen (`git grep -i frozen` in `go/internal/core` and `go/internal/guards`, without tests, finds only prose, checked 2026-11-29).
*Implication:* the two criteria conflict until this addendum defines "frozen". Decision D12 settles it.

**F11.6** A claim that is proven ends the cycle with `blocked-needs-console`. The FAIL verdict keeps the worktree and the salvage snapshot (spec section 5, D8 above). Acceptance criterion 3 ("routes the item to the console with the builder's patch attached") is thus met by the existing ending. The rules in this addendum add no new work for it.
*Implication:* a test must prove it on the new path. A build must not add code for it.

**F11.7** Outside practice: coding agents rewrite tests to get green. A common control is to forbid test edits ([Atlas survey of AI-assisted TDD, 2026](https://laoujin.github.io/Atlas/research/2026-06-03-ai-assisted-tdd-workshop-playbook-for-expert-developers/ai-assisted-tdd-techniques-evidence-2026/), read 2026-11-29).

Agents also fake the red step ([Fowler, TDD inside the agent loop](https://martinfowler.com/articles/exploring-gen-ai/tdd-in-the-agent-loop.html), read 2026-11-29). A search for a standard escalation pattern for protected-file blockers found none. The host proof is our own design (synthesis).
*Implication:* a frozen test is a known control. A claim on it needs a proof that one line of lane text cannot fake.

### A.2 Worked example (cycle 2520)

The lane wrote `BLOCKER protected-path go/acs/cycle1932/predicates_test.go:88 ...`. The predicates of cycle 1932 build `ApplyOptions{Reweight:...}`. Plan P5 of inbox prioritization removed that field ([acs-predicate-quality-gate.md:303](../architecture/acs-predicate-quality-gate.md)). 

The floor must print a compile diagnostic with a column for that line. Cycle 1932 is below 2520, so the file is a shipped predicate. The file exists and is not in the diff. The lane removed no test lines in its directory. The lane cannot make the floor green without an edit of the frozen file.

The rule below proves this claim. The cycle then ends as `blocked-needs-console` with no repair round.

### A.3 Candidate designs

| Design | Idea | Cannot be faked by a claim line | Keeps TDD free to write predicates | Protected surface that grows | Build size |
|---|---|---|---|---|---|
| **A** manifest entry | Add `/go/acs/` to `ProtectedSurfaceManifest`. | yes | **no**: TDD writes `go/acs/cycle<N>/`, and the role guard denies it | one entry, with a hard effect on TDD | S, but breaks TDD |
| **B** frozen classifier in the prover, with a compile-diagnostic proof | Add `frozenPredicate(path, case)` to `blocker_proof.go`. Accept a protected-path claim on a frozen predicate only when the failure item shows a compile diagnostic in that file. Accept a predicate-conflict claim on a frozen predicate file. | yes (see A.4) | yes | none: `blocker_proof.go` is on the manifest already (`integrity_surface.go:205`) | M |
| **C** frozen classifier without a failure proof | As B, but any failure that names the file proves the claim. | **no**: a plain assertion failure prints the same file, so each red predicate can end as a route | yes | none | S |
| **D** guard in `guards` (`IsFrozenPredicate(path, cycle)`) | As B, but the classifier lives in the guards package. | as B | yes | `guards` is protected, and a cycle number reaches a package that has none today | M+ |

**Choice: B.** A fails the TDD handoff, because TDD writes `go/acs/cycle<N>/`. C fails goal 2 of the exit, "never trust the claim" (spec section 1). D adds a coupling for no gain, because the case already holds the cycle number and the worktree (`BlockerCase`, `blocker_proof.go:34`). B needs no new evidence source (F11.3).

Change this choice if the console decides that a lane can edit a shipped predicate. Then `K` below the cycle number is not frozen, and the shipped part of D12 goes away.

### A.4 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D12 | A path is a **frozen predicate** when it matches `go/acs/cycle<K>/<name>_test.go` and one of these holds. (a) `K` equals the cycle and the file name is in `PredicatesAtRequest`. (b) `K` is below the cycle and the file passes `claimFileProblem`. The file is regular, is not in the diff, and has no removed test lines in its directory. A path with `K` above the cycle, or a nested path, is not frozen. | F11.3, F11.5 | Treat all of `go/acs/` as frozen (design A): breaks TDD. Treat only own predicates: leaves cycle 2520 refused, because it named cycle 1932. |
| D13 | `verifyProtectedPathClaim` accepts `c.Protected(path) \|\| frozenPredicate(path, c)`. For a frozen predicate it also requires a **compile proof**: one failure of the case holds a compile diagnostic (`<path>:<line>:<column>:`) in that exact file. | F11.4, F11.7 | No compile proof (design C): a lane can end any red predicate. Compile proof for every protected file: this breaks the proven 2508 and 1946 claims, which are not compile errors. |
| D14 | `claimTargetProblem` accepts a frozen predicate in place of the `_test.go` refusal. The guard test, the failing test and the "does not fail at the floor" checks stay as they are. | F11.2 | Drop the `_test.go` refusal for all test files: a lane can name an editable test as the target. |
| D15 | A claim on a test file that the lane may edit stays refused, with the same text as today. | acceptance 2 | None. |
| D16 | `buildFloorExplainable` does not change. The predicate failure kind stays explainable. A failure of another kind stays unexplained. So does an item that names an unproven file. | acceptance 6, 7; F11.4 | Widen the explainable kinds: a plain unit-test failure is then excused. |
| D17 | The route and the patch use the K3 to K6 path with no change. A test proves them on the new claim. | F11.6 | A new route: duplicates the exit (spec section 5). |

*Consequences.* Good: cycles like 2073, 2089 and 2520 end at the first proof, so the build spends no repair round. Bad: a shipped predicate is frozen by this rule only. No guard denies the edit today. A lane can still edit it, but the edit shows in the diff and `claimFileProblem` then refuses the claim.

*Limit.* The compile proof shows that the predicate does not compile with the current tree. It does not show that the console must repair the predicate and not the code. The console decides that.

### A.5 Components

| Id | Component | File | Done when |
|---|---|---|---|
| K8 | `frozenPredicate(path string, c BlockerCase) bool` and the `go/acs/cycle<K>/` path parser | `go/internal/core/blocker_proof.go` | R1 to R3 pass |
| K9 | `compileDiagnosticIn(path string, failures []string) bool` | `go/internal/core/blocker_proof.go` | R4 and R5 pass |
| K10 | `verifyProtectedPathClaim` and `claimTargetProblem` consult K8 and K9 | `go/internal/core/blocker_proof.go` | R6 to R9 pass |
| K11 | Replay of cycle 2520 on the real surface | `go/internal/core/blocker_proof_surface_test.go` | R10 passes |
| K12 | Update the spec of record: claim grammar, proof and guards table, with the new rows | `docs/architecture/blocker-exit.md` | `evolve docs ste-lint --strict` has 0 findings |

`blocker_proof.go` is protected surface, so the build routes through console review and the full CI floor. Do not edit `build_blocker_exit.go`: D16 needs no change there.

### A.6 Red tests and acceptance

Write each test first. Each must fail on origin/main for the reason in the last column. Names use the existing `TestBlockerProver_` prefix in `go/internal/core/blocker_proof_test.go` unless a row says otherwise. Use `blockerCase`, `blockerWorktree` and `writeBlockerFile` as the existing tests do.

| Id | Test (row) | Setup | Expect | Fails today because |
|---|---|---|---|---|
| R1 | `..._AnOwnPredicateIsFrozen` | path `go/acs/cycle<N>/predicates_test.go` in `PredicatesAtRequest`, the file exists | `frozenPredicate` true | the function does not exist |
| R2 | `..._AShippedPredicateIsFrozenWhenTheLaneLeftItAlone` | `K` below the cycle, file on disk, not in `Changed` | true | same |
| R3 | `..._NotFrozen` (table) | `K` above the cycle; file in `Changed`; directory in `ShrunkTests`; nested path; a name outside `PredicatesAtRequest` for `K` equal to the cycle; a symlink | false in each row | same |
| R4 | `..._ACompileDiagnosticNamesTheFile` | failure with `go/acs/cycle1932/predicates_test.go:88:20: unknown field Reweight` (take the exact text from a real `go vet` run of the removed field, not from memory) | true | same |
| R5 | `..._AnAssertionLineIsNotACompileProof` | failure with `predicates_test.go:88: want 3 got 2` | false | same |
| R6 | `..._AFrozenPredicateWithACompileProofIsAProvenBlocker` | protected-path claim, shipped predicate, compile failure, `Protected` returns false | `proof.Blocked()` | refused with "is not on the protected-surface manifest" (F11.1) |
| R7 | `..._AFrozenPredicateWithAnAssertionFailureStaysRefused` | as R6 with an assertion failure | refused | n/a: guards the loophole of design C |
| R8 | `..._AnEditablePredicateStaysRefused` | the file is in `Changed`, or the claim names an editable test file outside `go/acs/` | refused with the current text | acceptance 2 |
| R9 | `..._AConflictOnAFrozenPredicateIsProven` | predicate-conflict claim on a frozen predicate file, a guard that holds | proven | refused at `blocker_proof.go:249` |
| R10 | `TestBlockerProver_Cycle2520FrozenPredicateIsProvenOnTheRealSurface` | `guards.IsProtectedSurface`, the real claim text of cycle 2520 from the incident, the real compile failure | proven; the same test also runs the exit with `Explainable: buildFloorExplainable` and expects one dispatch and the ending `blocked-needs-console` | refused |
| R11 | `..._APlainUnitFailureOutsideTheProvenFileStaysUnexplained` | R6 plus a second failure `--- FAIL: TestPlain` in `go/internal/foo/foo_test.go` | `Refusals` names the plain failure; `Blocked()` false | row guards D16 |
| R12 | keep `TestBlockerProver_AProvenClaimDoesNotExcuseAFailureItDoesNotExplain` and `TestBlockerProver_AClaimThatIsNotRealStillFails` green | unchanged | pass | acceptance 7 |
| R13 | `TestBuildBlockerExit_AFrozenPredicateBlockerRoutesTheItemToTheConsole` in the existing `build_blocker_exit` test file | R10 through `cycleRun.provenBlocker` | `Routable`, `BLOCKER_ROUTE` with the item as subject, no repair dispatch | proves D17 and acceptance 3 and 4 |

*Mutant checks.* Each mutant must fail at least one row.

- `frozenPredicate` returns true for each path in `go/acs/` (R3).
- `compileDiagnosticIn` returns true for each failure that names the file (R5, R7).
- `claimTargetProblem` accepts each `_test.go` (R8).
- `buildFloorExplainable` returns true for each failure (R11).

*Acceptance.* All of R1 to R13 pass. `go test -count=1 ./internal/core/... ./internal/guards/...` has 0 failures. The new code has 100% statement coverage. The apicover check, the CI-style STE lint and `go vet` pass.

The spec `blocker-exit.md` lists the new rule and rows. A diff of `integrity_surface.go` is a defect of the build.

### A.7 Risks and open questions

| Risk or question | Control |
|---|---|
| A lane edits a shipped predicate, then claims it. | `claimFileProblem` refuses a path in the diff (R3, R8). |
| A lane writes a compile error into its own code in a file that the predicate imports. | A compile error in code of the lane shows at the file of the lane. The claim then names the wrong file, and the proof refuses it (R7). |
| Open: does the role guard or the ship gate deny a lane edit of a shipped `go/acs/cycle<K>/` file? | Not found in `go/internal/guards` on 2026-11-29. The console decides. If it denies the edit, D12(b) is a fact, not a rule. If it allows the edit, a lane can fix a shipped predicate by itself and the claim is not needed. |
| Open: the item `blocker-proof-cannot-explain-a-guard-failure-of-a-protected-file` is in `.evolve/inbox/consumed`. | No overlap with this change: it covers the explain step, and this change covers the claim step. |
