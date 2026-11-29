# Plan: the harness mints completion from a per-criterion report, and partial is an honest outcome

- **Status:** design, 2026-11-29. Nothing is built. Inbox item: `harness-minted-completion` (proposal R5, filed 2026-09-02).
- **Related:** [deliverable-verification-2026-11.md](deliverable-verification-2026-11.md) (V5 checks claims against host records), [build-blocker-exit-2026-10.md](build-blocker-exit-2026-10.md) (R3, built), [inbox-review-2026-09-30.md](../reports/inbox-review-2026-09-30.md) (the triage that marked this item design-first).
- **Type:** plan. No ADR: every step adds to an existing seam and a policy stage turns each step off. See D9.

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

The item states the problem in these words: "Closes-Inbox is asserted by the builder in prose; the harness verifies it only at audit and offers no rewarded 'partial' path, so guessing 'done' dominates." The fix it asks for: "Schema-enforced completion report per criterion; deterministic checker re-runs the cited commands/tests on the committed tree; Closes-Inbox emitted by the checker; `partial` routes to carryover with the unmet criteria listed and no failure_count bump; a false `met` (checker disagrees) is an automatic FAIL with tier escalation."

**Terms.**

| Term | Meaning |
|---|---|
| criterion | One entry of the `acceptance[]` list of an inbox item. The Task Contract block gives each one a number. |
| completion report | A section of `build-report.md` with one row for each criterion: a status and the evidence. |
| checker | Go code that re-runs the evidence of each row on the committed tree. It uses no LLM. |
| mint | The checker, not the builder, writes the list of item ids that ship consumes. |
| partial | The build meets some criteria and says so. The checker confirms the met rows. |
| false met | A row that says `met` while the checker finds the evidence false. |

**Worked example.** An item has five criteria. The builder meets one and writes `Closes-Inbox: <id>` for the item. Today ship reads the line and consumes the item (F1, F2). The four other criteria have no record.

With this design the builder writes one `met` row and four `unmet` rows. The checker confirms row 1. Ship lands the diff. The item stays open as a carryover item that lists the four criteria. The failure count does not grow.

## 2. Facts

### 2.1 Local evidence

All lines are on `origin/main` at `ade365123`.

| Id | Fact | Source |
|---|---|---|
| F1 | Ship reads the `Closes-Inbox` ids from the build report prose and merges them into the set that it consumes. The merge happens on two paths. | `go/internal/phases/ship/postship.go:145`, `:317`, `:350` |
| F2 | The parser accepts only a line-anchored marker, outside a fence. It checks the form of the line, not the truth of the claim. | `go/internal/closesinbox/closesinbox.go`, `go/internal/inboxmover/closesmarker.go:5` |
| F3 | The persona tells the builder "Never mark a PARTIAL landing" and "Omit the line and say so in the Handoff Summary instead". Prose in the summary reaches no code. The remainder has no record. | `agents/evolve-builder-reference.md:437-440` |
| F4 | The Task Contract block already projects the verbatim acceptance of the bound items into tdd, build and audit. R4 is built. | `go/internal/core/task_contract.go:42-80`, `go/internal/phases/build/build.go:54-56` |
| F5 | Triage can defer a criterion with a reason in `## deferred_acceptance`. The eval then gives the criterion the `deferred` disposition. This is a triage act, not a builder act. | `go/internal/triagedecision/deferred_acceptance.go:12`, `go/internal/core/task_contract.go:56`, `go/internal/evalgate/acceptancerows.go:41` |
| F6 | The build handoff floor is a list of named deterministic checks. A check returns failure strings. The mandatory floor holds one check today. R3 (blocker exit) is built on this loop. | `go/internal/core/build_handoff_floor.go:32-51`, [build-blocker-exit-2026-10.md](build-blocker-exit-2026-10.md) status line |
| F7 | A FAIL outcome releases the item and bumps `failure_count`. A passed outcome promotes the committed ids. | `go/internal/inboxmover/outcome.go:50-58`, `go/internal/inboxmover/lifecycle/item.go:163-165` |
| F8 | The build tier rises when the scoped item `failure_count` reaches `BuildDeepEscalateAtFailures`. The ladder can also raise it by failure class. | `go/internal/core/retry_tier_escalation.go:40-52`, `:54-65`, `:67-82` |
| F9 | Failure learning mints a carryover todo through one append seam. | `go/internal/core/carryover_lifecycle.go:29`, `go/internal/core/failurelearning/record.go:41` |
| F10 | No per-criterion completion schema or `partial` status exists in `deliverable/`, `phases/build/` or `inboxmover/`. The triage of 2026-09-30 found the same. | `git grep -n -i "partial" origin/main -- go/internal/phases/build go/internal/inboxmover` returns no completion status; [inbox-review-2026-09-30.md:260](../reports/inbox-review-2026-09-30.md) |
| F11 | `go/acs/cycle1604` holds four predicates about the upstream digest. It holds no over-claim fixture. The cycle-1604 fixture that the item names does not exist. A builder must create it. | `go/acs/cycle1604/predicates_test.go:14` |

*Implication of F1 to F3:* the only path from builder to consumption is a prose line. The harness checks its form only. The persona forbids the honest partial case, so the builder has no valid way to report it.

*Implication of F4 and F6:* the two siblings that the item names are done. R4 gives the numbered criteria. R3 gives the correction loop and the floor seam. This item has no open dependency.

*Implication of F7 and F8:* a false `met` needs no new escalation code. A floor failure that ends in FAIL already bumps the count, and the count already raises the tier.

### 2.2 Outside practice (WebSearch, 2026-11-29)

| Id | Practice | Source |
|---|---|---|
| P1 | Binary grading (1 for right, 0 for blank) rewards a guess over an abstention. The fix is to change the scoring so that uncertainty is not penalized. Paper dated 2025-09-04. | [Kalai et al., "Why Language Models Hallucinate"](https://arxiv.org/abs/2509.04664) |
| P2 | A long-running coding harness keeps a feature list in JSON, all entries `passes: false` at the start. The agent flips a field only after it tests the feature, and cannot edit the requirements. Read through secondary summaries, because the search did not return the original text. | [Anthropic, "Effective harnesses for long-running agents"](https://anthropic.com/engineering/effective-harnesses-for-long-running-agents); [summary](https://ericfode.github.io/agent-harness-wiki/raw/articles/anthropic-effective-harnesses) |
| P3 | The item cites "Confident-and-Wrong" (arXiv 2603.25764: 100% submit, 44% resolve). This session did not re-check that source. | item `summary` field only |

*Implication of P1:* today a `Closes-Inbox` line scores the same as an honest partial report, or better. The design must make the honest report the cheaper path: no failure bump, and the met slice ships.

*Implication of P2:* the status field is data that code reads, and code flips the final state. The checker plays that role here.

## 3. Goals and non-goals

| Id | Goal | Measure |
|---|---|---|
| G1 | No `Closes-Inbox` consumption of an item with an unverified criterion. | Count of items consumed with a criterion row that the checker did not confirm: 0. |
| G2 | A partial build ships its met slice and re-queues the rest with no failure bump. | The 1604-style fixture yields `partial`, and `failure_count` stays equal. |
| G3 | A false `met` is a FAIL, and the existing ladder raises the tier. | A fixture with a false row ends in FAIL and bumps the count once. |

Non-goals:

- The design does not judge if a criterion is well chosen. Triage owns that (F5).
- The checker does not read prose. It runs a command or a test, or it checks that a path exists.
- The design does not flip any gate to enforce. That is an operator step (D9).

## 4. Candidate designs

- **A. Persona only.** Change the builder text so that it reports partial in the Handoff Summary and marks fewer items. No code.
- **B. Schema report, checker, minted marker.** The builder writes a per-criterion report. A Go checker re-runs the evidence. The checker writes the ids that ship consumes. Partial and false-met paths use the existing carryover and failure seams.
- **C. Audit-only.** Leave the marker as it is. Make the auditor grade each criterion and send `Closes-Inbox` to FAIL when it is wrong.

Scores run from 1 (poor) to 5 (best).

| Criterion | A. Persona only | B. Checker mints | C. Audit-only |
|---|---|---|---|
| Stops an over-claim before ship (G1) | 1: nothing enforces it (F3) | 5: no consumption without a confirmed row | 3: the audit sees it, and the marker stays prose (F1) |
| Gives partial a path (G2) | 2: prose only, no record | 5: a carryover item lists the rest | 2: the audit has FAIL or PASS only |
| Risk of a false block on good work | 4 | 3: a weak evidence cite fails a good row | 3 |
| Reuse of seams that exist (F4, F6, F7, F8, F9) | 5 | 4: one new package, five seams reused | 3: it loads the auditor |
| Fit with the rules of the repository (static check in code, shadow first) | 2: an LLM rule with no code | 5 | 3: a model judges, not code |
| **Total (of 25)** | **14** | **22** | **14** |

**Why B wins.** A repeats the state that failed: the persona already forbids a partial mark (F3), and the over-claims happened anyway. C keeps the claim in prose and pays an LLM to read it. B moves the decision to code and uses the seams of F4 to F9. B costs one new package and a persona change.

**What B takes from the others.** From A, the persona change that tells the builder to report partial. From C, the audit stays a second line: it still grades the diff.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Build candidate B. | Section 4 | A and C. |
| D2 | The report is a `## Completion Report` section with one JSON block. Each row has `criterion` (the number), `status` (`met`, `unmet`), `evidence` (a list of items) and `note`. | F4, P2 | A markdown table: a parser reads it less safely. |
| D3 | An evidence item has one of three kinds. `test` names a test and its package. `command` gives an argv from an allow-list. `path` gives a file and lines. The checker runs or reads each one. | F6 | Free prose evidence: no static check. |
| D4 | The checker runs on the committed tree of the lane, inside the build handoff floor, as a new named check. It adds failure strings in the form of F6. | F6 | A check at ship: too late for the correction loop. |
| D5 | A row is `confirmed` when every evidence item passes. A test row passes only when the named test exists and passes. A `met` row with no evidence is `false met`. | P1, F11 | Trust a row with no evidence. |
| D6 | The checker writes `completion-verdict.json` in the cycle directory. It lists confirmed ids (every row confirmed), partial ids and false rows. Ship reads this file for `Closes-Inbox`. The prose line is ignored once the stage is `enforce`. | F1, F2 | Keep both sources: a conflict needs a tie rule. |
| D7 | Partial: ship lands the diff. The id is not consumed. The checker output feeds one carryover todo through the append seam. The todo names the item id and lists the unmet criteria. The outcome path charges no failure. | F7, F9 | Release as a failure (G2 fails). Split the item file (a protected inbox write). |
| D8 | A false `met` row is a floor failure. The cycle ends FAIL after the correction rounds. The existing count and ladder escalate the tier. The failure carries a coded class so the ladder can read it. | F6, F8 | New escalation code: it copies F8. |
| D9 | Stage key `completion_gate`, `shadow` first. Shadow writes the verdict and a diff against the prose marker, and changes no outcome. The flip to `enforce` is an operator step after a verified shadow record. | Standing rule on shadow evidence | Enforce at once: no measure of the false-block rate exists. |
| D10 | An item with no `acceptance[]` keeps today's path. The checker has nothing to verify. | F4 | Fail such an item: it changes old items for no gain. |
| D11 | The persona drops "Never mark a PARTIAL landing". It tells the builder to write the report and to mark unmet rows. | F3, P1 | Keep the ban: the report is then the only honest path and the ban hides it. |

*Consequence of D6:* a builder that forgets the report ships its diff and consumes nothing. The item stays open. This is the safe direction. The cost is a re-pick of the item.

*What changes our mind:* if the shadow record shows many true rows that fail the checker for a weak cite, widen the evidence kinds first.

## 6. Components

| Id | Component | Red test first | Acceptance | Lane or owner |
|---|---|---|---|---|
| H1 | **Schema and parser.** New package `go/internal/completion`. Type `Report` and `Parse(buildReport []byte)`. It rejects a duplicate or missing criterion number and an unknown status. | `TestParse_RejectsDuplicateCriterion`, `TestParse_RejectsUnknownStatus`, `TestParse_FencedBlockOnly` | Each test fails before the code and passes after. 100% cover on the package. | Lane |
| H2 | **Checker.** `Check(ctx, Report, Contract, Runner)` returns a `Verdict`. A `Runner` seam runs a test or a command. The `path` kind reads the file. | `TestCheck_MetWithoutEvidenceIsFalseMet`, `TestCheck_TestNameThatDoesNotExistFails`, `TestCheck_CommandOutsideAllowListRefused`, `TestCheck_PathBeyondEndOfFileFails` | A fixture with one confirmed row, one false row and one unmet row yields three distinct states. | Lane |
| H3 | **Floor check and verdict file.** Register a named check in the mandatory floor next to `explanationFloorCheckName`. Write `completion-verdict.json`. Stage key `completion_gate`, shadow first. | `TestFloor_FalseMetRowReturnsFailure`, `TestFloor_ShadowWritesVerdictAndNoFailure` | In shadow the floor returns no failure and the file exists. In enforce a false row fails the floor. | Console (protected `core`) |
| H4 | **Minted marker at ship.** `postship.go` reads `completion-verdict.json` for ids when the stage is `enforce`. In shadow it logs the diff against the prose ids. | `TestShip_UnconfirmedCriterionNeverProducesClosesInbox`, `TestShip_ShadowLogsMarkerDiff` | Acceptance 1 of the item holds. | Console (protected `ship`) |
| H5 | **Partial path.** A partial verdict appends one carryover todo and tells `ApplyCycleOutcome` to release the item without a failure bump. | `TestPartial_ShipsMetSliceAndQueuesRemainder`, `TestPartial_DoesNotBumpFailureCount` | Acceptance 2 of the item holds. The todo text lists each unmet criterion number. | Console |
| H6 | **False-met failure class.** The floor failure from H3 carries a coded class. The ladder maps it to a raise. | `TestFalseMet_FailBumpsCountOnce`, `TestFalseMet_RaisesBuildTierAtThreshold` | The build tier rises through `buildFloor` at the threshold. No new escalation function. | Console |
| H7 | **Persona.** Edit `agents/evolve-builder-reference.md:426-445` and `agents/evolve-builder.md:99`: describe the report, drop the partial ban, keep the line-anchor text for old items. | A persona drift test that names the `## Completion Report` heading in both files | Both files name the section. | Console (protected agents) |
| H8 | **Fixture.** `go/internal/completion/testdata/one-fifth-met`: an item with five criteria, one met. The fixture is new (F11). It is modeled on the item text, not copied from cycle 1604 artifacts. | `TestFixtureOneFifthMetIsPartialNotFail` | Acceptance 3 of the item holds. | Lane |

## 7. Order

1. H1, H2, H8: pure code and data, no protected file. A lane builds them.
2. H3 in shadow, then H4 in shadow. They give the evidence for the flip.
3. H7: the persona change, after H3 exists, so that a builder has a report to write.
4. H5 and H6: they act only at `enforce`, so they follow the shadow record.
5. Flip `completion_gate` to `enforce` after a verified shadow record (operator).

## 8. Verification

| Goal | Static check | Authentic check |
|---|---|---|
| G1 | H4 test names exist and run. | Mutant: make ship read the prose line again. `TestShip_UnconfirmedCriterionNeverProducesClosesInbox` must fail. |
| G2 | H5 tests. | Mutant: call the failure bump on partial. `TestPartial_DoesNotBumpFailureCount` must fail. |
| G3 | H6 tests. | Mutant: drop the coded class. `TestFalseMet_RaisesBuildTierAtThreshold` must fail. |

Release floor for the build: `go vet ./...`, `-race`, `apicover -enforce`, and 100% cover on new code (the item acceptance 4).

## 9. Risks

| Risk | Control |
|---|---|
| The checker runs a command that harms the tree. | D3 allows only listed argv, and the `Runner` seam runs in the lane worktree with the lane sandbox. |
| A good row fails for a weak cite. | Shadow first (D9) and the "what changes our mind" line. |
| The builder reports `unmet` for every row to dodge the check. | A partial with zero `met` rows ships nothing and lands no diff. The audit still grades the cycle. |
| The report and the diff drift. | The checker runs on the committed tree, not on a claim. |

## 10. Open questions

1. Does `applyPassedOutcome` bump the count for an id that is not in the committed set? Read `go/internal/inboxmover/outcome.go:72` onward before H5. If it does, H5 needs a flag on `CycleOutcome`.
2. Which failure class name does the ladder read? The builder of H6 must check `worstScopedClass` (`go/internal/core/retry_tier_escalation.go:55`) and use an existing class if one fits.
3. Operator: does the audit need a rule for a half-done diff?
