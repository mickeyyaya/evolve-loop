# Plan: Each pipeline blocker gets a design check, six test rows and a signal that states its cause

- **Status:** partly built, 2026-11-21 (7 of 19 components done, 1 in review, 4 partial, 7 not started). Earlier status: proposed, 2026-11-05. The operator asked for a complete test plan on 2026-11-04. The console chose the six rows. This plan waits for the operator.
- **Design:** [signal-accuracy](../architecture/signal-accuracy.md). **Decision:** [ADR-0161](../architecture/adr/0161-a-pipeline-blocker-fix-meets-six-test-rows-and-a-signal-states-its-cause-and-next-step.md). **Research:** [pipeline-blockers-2026-11](../research/pipeline-blockers-2026-11.md). **Incident:** [2026-11-05 wave 155](../incidents/2026-11-05-wave-155-false-signals-and-the-logout.md).
- **Related:** [wave operations](../operations/wave-operations.md), [operating policy](../operations/operating-policy.md), [convergence policy](../architecture/convergence-policy.md).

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

## 1. Request

The operator, 2026-11-04 and 2026-11-05:

- "For any issue blocking the pipeline needs to be addressed immediately with complete test plan building around the issue to avoid the regression."
- "The signal needs to be accurate without any mistake, showing clear guidances for agent to debug"
- "For those tasks been blocked over 3 times, we need to escalate it to redesign the solution from architecture perspective with ultrathink"
- "Do the design and architecture review first before build the code"
- "Also follow strictly on TDD"
- "Why do we have bash script?" and "Could we just build the debug cli in evolve loop for your use and cover with tests?"
- "Make sure we have research, design, plan, adr, ...etc docs written in strict format described under docs/"

## 2. Facts

| Fact | Research id |
|---|---|
| Wave 155 landed two ships (`c9a7ef419`, `09bb331d4`), and `evolve wave status` prints "0 of 11 cycles shipped". | F1.1 |
| The halt starts above the batch floor, so a resumed ship is not counted. | F1.2 |
| A test name in a failure text gave the class `infra-error` to a gate block. | F1.10 |
| A routine filter wrote `ISOLATION_I2_VIOLATION` 1,511 times, 53 for each launch. | F1.11 |
| The claude CLI was logged out, and the signal said quota. The pipeline has no class for a logout. | F1.12 |
| The console train cannot land a normally reviewed PR. | F1.13 |
| Seven fixes got 38 findings (11 CRITICAL, 27 HIGH) from the architecture reviewer. | F1.14 |
| 12 of the 38 findings are false or missing causes and next steps in a signal. | F1.15, F1.16 |
| 9 of the 38 findings are two readers of one fact, or a fix wired to one of several entries. | F1.17 |
| The policy has the fix sequence and the convergence ladder. It has no design check and no signal rule. | F1.18, F1.19 |
| The console used scratch commands because verbs are missing. | F1.20 |
| Outside practice agrees: state the cause only when known, and branch on a typed code. | P2.1, P2.5 |

## 3. Goals and non-goals

**Goals**

| Goal | Measure |
|---|---|
| G1. No pipeline blocker is fixed without its six rows | Share of blocker fixes with a table of six rows, each row met or reasoned: 100% |
| G2. A signal of a blocker fix states cause, evidence and next step | Findings of group 1 of F1.15 in the first review: from 12 of 38 to 0 |
| G3. A task with more than three blocks gets a redesign | Tasks past three blocks with no redesign: 0 |
| G4. A routine event does not fill the log | `ISOLATION_I2_VIOLATION` lines for each launch: from 53 to 0 at WARN |
| G5. The wave count agrees with the ledger | Ships in `evolve wave status` against the ledger for a replay of wave 155: equal |
| G6. A logout reads as a logout | The signal for a logged-out run names the logout and the `/login` step |
| G7. The console writes no scratch script | Scratch scripts in a console session: 0. Each missing step is a verb with a test. |

**Non-goals**

- This plan adds no rule beside the convergence ladder. The redesign is a rung of that ladder (Q1).
- This plan does not audit each other signal code. The inbox item `signal-catalog-accuracy-audit` owns that check.
- This plan does not build a general outage detector (research §3).
- This plan does not rewrite past waves. Past waves keep their old numbers.

## 4. Candidate designs

| Design | Summary |
|---|---|
| A. Patch until green | Keep the six rows. Patch each fix until the review passes. Add no step. |
| B. Design first, typed signals, redesign past three blocks | A design check before TDD. A signal contract. A fourth block starts a redesign. Missing steps become verbs. |
| C. One redesign of the whole signal layer | Stop all fixes. Redesign the signal layer, the resume path and the ship check once. |
| D. Mechanical gates only | Add gates: a mutation run, a wiring scan and a message lint. Add no design step. |

Each criterion scores 1 (poor) to 5 (good). "Stops a repeat block" counts twice, because it is the cost that wave 155 showed.

| Criterion | A | B | C | D |
|---|---:|---:|---:|---:|
| Stops a repeat block (×2) | 1 (2) | 4 (8) | 4 (8) | 3 (6) |
| Follows the rules of the operator | 1 | 5 | 3 | 2 |
| Keeps the work already built | 5 | 5 | 1 | 4 |
| Cost to adopt | 5 | 3 | 1 | 2 |
| A machine can check it | 1 | 4 | 2 | 5 |
| Risk of a new regression | 3 | 4 | 1 | 3 |
| **Total (of 35)** | **17** | **29** | **16** | **22** |

Basis of the scores:
- **Repeat block:** A has the history of F1.14 as its evidence. B and C remove the cause of the blocks, which are late design faults (F1.15). D catches test faults but not a wrong design.
- **Rules of the operator:** B has all seven rules. C skips the order "design, then build" for the fixes that wait. D has no design step and no escalation.
- **Built work:** C drops seven staged fixes. D keeps them and adds gates.
- **Cost:** B adds a short step and two verbs. D adds a mutation run, which ADR-0159 rejected for a whole module because of hours of run time (F8.8 of [harness-practices](../research/harness-practices-2026-11.md)).
- **Machine check:** D is the best here, and B takes the part of D that is cheap (the equality test of a signal).

**B wins.** The criterion that decided is "stops a repeat block". B and C tie on it. B wins on the rules of the operator, on the built work and on cost. What B takes from D: the equality test of a whole message (R5). What B takes from C: a redesign, but only for the fix that a point past three blocks reaches.

## 5. Decisions

| Id | Decision | Research id |
|---|---|---|
| D1 | A design check comes before the TDD step. The author writes a design card of six fields, and an architecture review reads the card. | F1.14, F1.15, F1.19 |
| D2 | A blocker fix meets six rows. The wiring row has one test for each entry. The journey row uses a shape that production writes. | F1.15, F1.17, R4 |
| D3 | A signal has six parts: operation, item, cause or "unknown", evidence handle, impact and next step. | F1.16, P2.1, P2.2 |
| D4 | The writer of a failure sets its class from a host fact. No class comes from words in text. | F1.10, P2.5 |
| D5 | Each fact has one reader: one count, one parser, one rule for the tree. | F1.2, F1.7, F1.17 |
| D6 | A task with more than three blocks stops its fix rounds, and gets a redesign at the top tier from the architecture side. | F1.14, F1.18 |
| D7 | A logout is its own cause. An unknown cause is stated as unknown and never defaults to quota. | F1.12, P2.1, P2.4 |
| D8 | The test of a signal reads the whole text with equality. | F1.16, R5 |
| D9 | The console writes no scratch script. A step that the console does by hand twice becomes a tested verb. | F1.20, R8 |

## 6. Components

The route follows the rule of [ADR-0074](../architecture/adr/0074-typed-signal-contracts-routing-authority.md): an item that touches a protected surface is `console-manual`. Each item has an inbox entry with the same id as its component or as its blocker. The owner `console-manual` means that the console builds it.

| Id | Component | Red test first | Owner |
|---|---|---|---|
| B1 | `bb69b6092` on PR #1283, merged in batch seven (`5df3fdf77`): a paused scope of a console-routed item does not resume | `TestProductionPoolPlanFn_APausedScopeOfAConsoleRoutedItemLeadsNoLane` is red without the fix. The fix is committed. | console-manual (done) |
| B2 | The triage gate accepts the answer that the pipeline prescribes | A lane pinned on an item that gets routed before triage ends as planned no-work, not FAIL. | console-manual |
| B3 | The resume path proves a blocker, from each Build entry | A resumed build with a declared blocker on a protected path routes to the console with no more corrections. This includes a resume from an earlier phase. | console-manual |
| B4 | The ship check reads the lane tree against the audited base | A protected file written through a shell cannot ship, in the unstaged, staged and committed forms. | console-manual |
| B5 | One count of ships for the status and for the halt | A run that resumes a cycle and ships it reports one ship in the status, in the wave facts and in the halt. | console-manual |
| B6 | A phase cell runs `evolve` of the host | A cell started through the real launch path runs `evolve phase verify` at each stage, and the version matches the host. | console-manual |
| B7 | `sync-main` accepts a quarantine move | `sync-main` passes with a real quarantine move and refuses any other deleted tracked file. | cycle 2153, then the console checks |
| B8 | The class comes from the writer, and one parser reads `go test -json` | The real text of cycle 2157 gives `gate-block`. Real output with a nested fixture lists only real failures. | console-manual |
| B9 | One INFO signal for each launch, and a true WARN for a lost pipeline value | A launch with ten extra launcher variables emits one signal that names all ten. | console-manual |
| B10 | A logout is reported as a logout | A journey test with the real logged-out output reports the logout with the `/login` step. A real quota wall still reports quota. | console-manual |
| B11 | The console train accepts a PR that passed the commit gate | A PR committed through the commit gate reaches `record-pr` through the real verbs. An unreviewed commit is refused, and the text names the commit. | console-manual, design first |
| R1 | The host holds one block count for each subject. It crosses rounds, rebuilds, cycles and resumes | A journey test through a real resume keeps the count. A seat cannot write the count. | console-manual, design first |
| R2 | `convergence.Decide` takes the count and returns `ActionRedesign` past three, then `ActionToOperator` after one redesign. The field `Decision.Redesign` keeps its meaning | A subject at four blocks returns `ActionRedesign`, and at three it does not. A second count at four returns `ActionToOperator`. | console-manual, design first |
| R3 | Audit repair, the code-review loop and `evolve convergence decide` act on `redesign` | Each entry has a wiring test. At `shadow` the flow does not change, and the signal fires. | console-manual, design first |
| R4 | The failure events feed the count, and an item at the task ceiling routes to the console | Each halt keeps its ceiling, and its filed item carries the count and the rung. An item at the ceiling is not quarantined. A quota wall and a logout add nothing. | console-manual, design first |
| R5 | A subject on the redesign rung leaves the lane queue and routes to the console with a digest of its findings | A journey test shows that no lane claims the subject, and that a passed card returns it. Depends on trust root PR 2. | console-manual, design first |
| R6 | The text of `CONVERGENCE_REDESIGN` and `CONVERGENCE_TO_OPERATOR` has all six signal parts | An equality test reads each whole text (P2). | console-manual |
| P2 | An equality helper for the text of a signal | A message with a missing cause fails the helper. A message with all six parts passes. | console-manual |
| P3 | The debug verbs `signals count` and `agent show` (names are proposals). `evolve debug cycle N` of ADR-0162 answers for one cycle | Each verb prints the facts of F1.20 from a fixture, and each has a golden test of its output. | console-manual |

### The six rows

| Row | What it proves |
|---|---|
| Red proof | The journey test fails without the fix, for the reason that the incident shows. |
| Journey | A test goes through the real entry point, with the shapes that production writes. |
| Preservation | A test proves that the behaviour next to the fix stays the same. |
| Wiring | A test fails when a production caller loses the fix. One test for each entry. |
| Mutation | Each changed line has a test that a reverted line fails. |
| Signal | A test reads the whole text with equality. The text states the cause, names the evidence and gives a next step that works. |

A row that does not apply states why.

### The design card

The author writes the card before the first test. The architecture review reads it before the build.

| Field | Content |
|---|---|
| Cause | The chain from the first cause to the symptom, with evidence. |
| Home | The one place that owns the fact (a count, a class, a tree, a parser). |
| Entries | Each reader and each caller of the fact. Examples: fresh and resume, each stage, each driver family. |
| Signal | The exact text of each new signal, with its six parts. |
| Rows | The test of each of the six rows, or the reason that a row does not apply. |
| Limits | What the fix does not do, and what a test cannot prove. |
| Options | At least three options, each scored, with the research that supports the choice. |

### The starting point of each design check

The seven staged fixes have review findings. The design check starts from them. This list is an input to the card. It is not a decision.

| Blocker | Where the design changes (source: the review report of 2026-11-04 and 05) |
|---|---|
| B2 | The routed card has its own message with the true cause `route:console-only`. The empty-pin branch returns its diagnostics. The rejection text states the cause that the host knows. A wiring test goes through the real triage runner. |
| B3 | The seal of the predicate base happens at each Build entry of the resume loop. A missing and a corrupt snapshot get their own causes. The no-route text gives a step that works for a lane pin. |
| B4 | The ship message states the tree, the base and the path. The restore and console route comes from one source shared with the floor. The sibling check reads the same tree. The `unstaged` test form is unstaged. |
| B5 | A wave is a time window. The tally counts the cycles above `seen` and each cycle with a resume event since the last boundary, by current outcome. The halt and the status share one ship rule. The halt evidence names only the cycles of the run. |
| B6 | One function sends the host directory to the pane at each stage. A wiring test covers each driver family. The journey runs `evolve phase verify`. |
| B8 | Each host writer sets a class field. One leaf package reads `go test -json` for the floor and for the ship. A parallel test that did nothing wrong is not a failure. The text for omitted failures gives a next step. |
| B9 | `selfheal` excludes `source=pipeline`, or the incident gets a true summary. A table test covers each exclusion. The WARN for a withheld marker gives no step that opens a gate. The catalog text agrees with the code. |

## 7. Order

1. **B11, design first.** Until the train accepts a reviewed PR, each console fix needs a manual landing. The design check and the review come before any test.
2. **R1 to R6, P2 and the design cards of B2, B3, B5 and B8.** R5 depends on trust root PR 2. These four fixes have two blocks each, so two more blocks trigger D6. The cards use the list in section 6.
3. **B10.** A logout near 01:00 was followed by a stop reason of `quota-pause` at 56 percent usage. The link to each cycle is not proven (Q4). The design check is short, and the fix needs a captured real output (Q2).
4. **The cards of B4, B6 and B9, then the builds of B2 to B9.** Each build runs in parallel on its own branch from `origin/main`.
5. **P3.** The first verb is `signals count`, because the audit of wave 155 needed it.
6. **B7.** Cycle 2153 holds it. The console checks the rows when it lands.
7. **One batch.** Each merge waits for the next boundary, with the coverage gates run before CI.

The reason for the order: a landing path (B11) comes first. A rule change (R1 to R6, P2) comes before the fixes that use it. The fix with the largest cost (B10) comes before the fixes that cost minutes.

## 8. Verification

| Goal | Before (2026-11-05) | After | How |
|---|---|---|---|
| G1 | 7 fixes, 6 rows met in none of the first reviews (F1.14) | 100% of fixes with a card and a table of rows | The card of each fix |
| G2 | 12 of 38 findings in group 1 (F1.15) | 0 in the first review of each fix | The review report |
| G3 | 4 fixes with 2 blocks | 0 tasks past three blocks with no redesign | The block count of each task |
| G4 | 53 WARN lines for each launch | 1 INFO line for each launch | `evolve signals tail --code ISOLATION_I2_VIOLATION` on one launch |
| G5 | 0 of 11 for wave 155 (F1.1) | The status of a replay equals the ledger count | The B5 journey test |
| G6 | `quota-pause` for a logout | The signal names the logout and `/login` | The B10 journey test |
| G7 | Scratch commands in the audit of wave 155 | None in the next audit | The debug verbs and their tests |

Each component has 100% coverage on each changed function, a red-first test and the loop-equivalent review. The documents of this set pass `evolve docs ste-lint --strict` and the docs-review skill.

**What a test cannot prove.** A test of a message proves its text. It does not prove that the cause is true in a case that the fixture does not model. The journey test with real output covers the first such case (B10).

## 9. Risks

| Risk | Control |
|---|---|
| The design check slows an urgent fix | The card has six fields. The check reviews the card, not the code. A fix that blocks the pipeline starts the check at once. |
| Authors write "does not apply" for a row to skip it | A review seat reads each reason. A reason without a fact fails the card. |
| A redesign repeats the same fault | The redesign output is a new card. The same architecture review reads it. More than three blocks on the new design escalate it again. |
| The equality test makes a message hard to edit | A message has one home, and its test lives beside it. A change to the text changes one test. |
| A verb for the console grows into a second control surface | Each verb is class A (read-only). A verb that writes needs its own plan and ADR. |
| An unknown cause hides a real quota wall | "Unknown" names the evidence it has, and a quota probe that shows the wall keeps the class `quota`. |

## 10. Open questions

| Id | Question | Our proposal |
|---|---|---|
| Q1 | The operator said "blocked over 3 times". ADR-0126 stops a loop at round 3. How do the two meet? | Closed. The operator ruled on 2026-11-06: "once we failed to 4th review, it should trigger the redesign". [ADR-0126](../architecture/adr/0126-every-iterative-loop-converges-or-escalates.md) decisions 12 to 17 hold the path. |
| Q2 | What does a logged-out claude pane print? | Capture one real output as a fixture before B10 is built. It is not in the files that were read. |
| Q3 | Why did the 6 protected files of 2026-09-14 and 15 ship (F1.8)? | Check the 4 commits before B4 is closed. |
| Q4 | Which code wrote `quota-pause` for the logout (F1.12)? | Trace it in the design check of B10. |
| Q5 | What proves that a PR was reviewed (B11)? | A record per commit that the gate wrote, joined over the commits of the PR. This is the proposal of the inbox item, and the design check decides. |
| Q6 | Which ADR number? | The console chose 0161, because the trust root set takes 0160. |

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| B1 paused scope of a console-routed item | done | [`bb69b60`](https://github.com/mickeyyaya/evolve-loop/commit/bb69b6092) (2026-11-04); merged in [#1300](https://github.com/mickeyyaya/evolve-loop/pull/1300), [`5df3fdf`](https://github.com/mickeyyaya/evolve-loop/commit/5df3fdf77) | none |
| B2 triage gate accepts the prescribed answer | done | [`0cbfd3f`](https://github.com/mickeyyaya/evolve-loop/commit/0cbfd3f5f) (2026-11-06) | none |
| B3 resume path proves a blocker | done | [`b75347e`](https://github.com/mickeyyaya/evolve-loop/commit/b75347edb) (2026-11-05); follow-up [#1570](https://github.com/mickeyyaya/evolve-loop/pull/1570), [`4391efa`](https://github.com/mickeyyaya/evolve-loop/commit/4391efa00) | none |
| B4 ship check reads the lane tree against the audited base | dropped (operator, 2026-11-22) | [#1611](https://github.com/mickeyyaya/evolve-loop/pull/1611), [#1615](https://github.com/mickeyyaya/evolve-loop/pull/1615) | none: the shell-write proof is on main (`go/internal/bridge/protected_write_test.go`), #1611 and #1615 fix the ship backstop, and no failure is cited. Old status: partial; the related ship-backstop fixes landed, and the three-form test of the plan is unverified |
| B5 one count of ships | done | [`7b6a283`](https://github.com/mickeyyaya/evolve-loop/commit/7b6a28302) (2026-11-05) | none |
| B6 phase cell runs the host `evolve` | in review (the build is not yet a PR) | none | none |
| B7 `sync-main` accepts a quarantine move | done | cycle 2449, [`8fd4bfb`](https://github.com/mickeyyaya/evolve-loop/commit/8fd4bfba2); also [#1593](https://github.com/mickeyyaya/evolve-loop/pull/1593) ([`ab7c945`](https://github.com/mickeyyaya/evolve-loop/commit/ab7c9450e)) | none |
| B8 class from the writer, one `go test -json` parser | partial: unverified. A `gate-block` class exists in loop tests, and no single parser was confirmed | none found | none (draft `pipeline-blockers-b8-class-from-the-writer-check`) |
| B9 one INFO signal for each launch | partial: the item `isolation-i2-refusal-is-not-a-violation` was consumed in [#1605](https://github.com/mickeyyaya/evolve-loop/pull/1605); the code and the WARN rules are unverified | [#1605](https://github.com/mickeyyaya/evolve-loop/pull/1605) | 2026-11-20T10-06-23Z-signal-severity-and-noise-cleanup |
| B10 a logout reads as a logout | done | [#1317](https://github.com/mickeyyaya/evolve-loop/pull/1317), [`234b34e`](https://github.com/mickeyyaya/evolve-loop/commit/234b34ec2); `go/cmd/evolve/cmd_cycle_login_journey_test.go` | none |
| B11 the train accepts a reviewed PR | done | [`2607b6e`](https://github.com/mickeyyaya/evolve-loop/commit/2607b6e9d) (2026-11-05); follow-up [#1567](https://github.com/mickeyyaya/evolve-loop/pull/1567), [`86e8d77`](https://github.com/mickeyyaya/evolve-loop/commit/86e8d7730) | none |
| R1 one block count per subject | not started: no such count found | none | none (draft `pipeline-blockers-r1-one-block-count`) |
| R2 `convergence.Decide` returns `ActionRedesign` | not started: `Decision.Redesign` is a list of text lines (`go/internal/convergence/convergence.go:137`); no action constant | none | none (draft `pipeline-blockers-r2-decide-returns-redesign`) |
| R3 audit repair, code review and `convergence decide` act on `redesign` | not started | none | none (draft `pipeline-blockers-r3-entries-act-on-redesign`) |
| R4 failure events feed the count; an item at the ceiling routes to the console | not started | none | none (draft `pipeline-blockers-r4-failure-events-feed-the-count`) |
| R5 a redesign subject leaves the lane queue | not started | none | none (draft `pipeline-blockers-r5-redesign-subject-leaves-the-lane-queue`) |
| R6 six-part text of the convergence signals | not started: no `CONVERGENCE_REDESIGN` code in the Go code | none | none (draft `pipeline-blockers-r6-convergence-signal-text`) |
| P2 equality helper for signal text | not started: no helper found | none | none (draft `pipeline-blockers-p2-signal-text-equality-helper`) |
| P3 debug verbs | partial: tracked by [debug-cli-2026-11.md](debug-cli-2026-11.md) (ADR-0162); the verbs `signals count` and `agent show` are not on main | see that plan | see that plan |

The B fixes are mostly built. The R group (the redesign rung of the convergence ladder) and P2 are not built, and none has an open inbox item. Eight drafts are ready: R1 to R6, P2 and a B8 check. ADR-0161 reads Proposed, so its status line looks stale. This review did not change it. The operator ruling of 2026-11-06 (Q1) is on record, but the code does not show it yet.

## Addendum 2026-11-29: design of R4 (failure events feed the count)

This section adds to the plan. It does not change the text above. It is the design card of component R4 (ADR-0161 decision 1), so a builder can build R4 next. The facts come from `origin/main` at `ade365123`.

- **Request.** The inbox item `pipeline-blockers-r4-failure-events-feed-the-count` says: "Failed cycles do not raise the block count. A lane can claim an item that already failed past the ceiling. That is a wasted cycle." It has three acceptance lines: "An item at the ceiling is not quarantined", "A quota wall and a logout add nothing to the count", "No lane claims the subject; a passed card returns it".
- **Rules that already exist.** [ADR-0126](../architecture/adr/0126-every-iterative-loop-converges-or-escalates.md) decisions 13 to 16 and [convergence policy §3.3](../architecture/convergence-policy.md#33-one-escalation-path-the-redesign-rung) fix the count, the event table and the ceiling rule. They stay Proposed, and the operator has not ruled on them. This addendum adds no rule. It chooses how the code carries them.

### A1. Cause

| Id | Fact | Source |
|---|---|---|
| F-R4.1 | `convergence.Decide` escalates to `ActionRedesign` when `Input.Blocks` is above 3. A second count gives `ActionToOperator`. | `go/internal/convergence/decide.go:47`, `go/internal/convergence/decide.go:58` |
| F-R4.2 | The only reader of the count is the verb `evolve convergence decide`. It reads `BlockCounts[subject]` from `state.json`. | `go/cmd/evolve/cmd_convergence.go:121`, `go/internal/cyclestate/state.go:15` |
| F-R4.3 | No code writes `BlockCounts`. The type exists, and the writer of R1 does not. So `Blocks` is always 0 for a real subject. | `go/internal/cyclestate/state.go:18` (no non-test code writes it. The reader is `go/cmd/evolve/cmd_convergence.go:121`. The tests `go/acs/cycle2621/predicates_test.go:181,288` and `go/internal/cyclestate/state_test.go:21` use it, and R4.0 keeps them green) |
| F-R4.4 | A failed cycle runs `ApplyFailure`. It never touches `state.json`. | `go/internal/cycleoutcome/cycleoutcome.go:58`, `go/cmd/evolve/cmd_cycle.go:353` |
| F-R4.5 | The only count that failed cycles raise is the item field `failure_count`. `parkAtCeiling` raises it. It skips a system-level failure, so a host fault has no fingerprint count. | `go/internal/inboxmover/lifecycle/release.go:98`, `go/internal/inboxmover/lifecycle/item.go:167` |
| F-R4.6 | At the ceiling the item goes to `quarantine/` unless `OnCeiling` is `console`. The compiled default is `quarantine`. | `go/internal/inboxmover/lifecycle/release.go:118`, `go/internal/inboxmover/lifecycle/release.go:121`, `go/internal/policy/policy_failure.go:76` |
| F-R4.7 | A quarantined item leaves the lane queue and has no console route and no count. The console finds it only by a scan. | `go/internal/inboxmover/lifecycle/quarantine.go:12` |
| F-R4.8 | A console route (`route: console-manual`) is the one fact that keeps lanes away from an item. `RouteLaneRequest` reverses it, and `admitToLanes` refuses when a console derivation still holds. | `go/internal/inboxbatch/consoleroute.go:26`, `go/internal/inboxmover/lifecycle/route.go:35`, `go/internal/inboxmover/lifecycle/route.go:128` |
| F-R4.9 | The item keeps a capped digest of its findings in `last_failure_findings`. | `go/internal/inboxbatch/fieldowner.go:57`, `go/internal/inboxmover/lifecycle/release.go:101` |
| F-R4.10 | A cycle state records each family end of a quota or login wall in `quota_wall`. `Wall.HasLogin` and `Wall.HasQuota` read it through typed patterns, not through text. | `go/internal/cyclestate/state.go:94`, `go/internal/core/wall.go:89`, `go/internal/core/wall.go:93` |
| F-R4.11 | A halt files its item in one function. It does not carry a count or a rung. | `go/cmd/evolve/cmd_loop_blockerbreaker.go:87` (`haltPipelineBlocker`) |
| F-R4.12 | The bump of `failure_count` skips a cycle that it already charged. A resume of one cycle adds once. | `go/internal/inboxmover/lifecycle/item.go:173` |

*Implication.* The chain from cause to symptom has four links. Nothing writes the count (F-R4.3), so `Decide` never sees a block (F-R4.1). A task then fails again and again on the item counter alone (F-R4.5). At the ceiling the item is parked where the console does not look (F-R4.7). A failure with no task leaves no count.

### A2. Terms

- **Subject.** The key of a count: a task id, a failure fingerprint, or a halt code (ADR-0126 decision 13).
- **Block.** One counted event on a subject. At most one block for each subject and cycle.
- **Ceiling.** `TaskRetryCeiling`, now 2. It limits the attempts of one item. It is not the redesign limit of 3 blocks.
- **Digest.** The text that the console reads first: the count, the rung, the class, the fingerprint and the findings.

### A3. Approaches

| Approach | Summary |
|---|---|
| A. Flip the default only | Set `on_task_retry_ceiling` to `console`. Keep `failure_count` as the one count. Write nothing to `state.json`. |
| B. One host writer, called from `ApplyFailure` | A pure table maps a failed cycle to subjects. One writer adds the blocks to `state.json` with an idempotency key. The item `failure_count` becomes a copy of the task count. The ceiling reads that count. |
| C. A ledger of events, and counts as a fold | Each event appends one line to a ledger. A reader folds the ledger into counts. `state.json` holds no count. |
| D. Derive from `FailedRecord` | Count the existing `FailedRecord` entries of `state.json` by subject. Add no writer. |

Each criterion scores 1 (poor) to 5 (good). "One count for one fact" counts twice, because ADR-0161 decision 7 ("each fact has one reader") names two readers of one fact as the cause of 9 of 38 findings (F1.17).

| Criterion | A | B | C | D |
|---|---:|---:|---:|---:|
| One count for one fact (x2) | 1 (2) | 4 (8) | 5 (10) | 2 (4) |
| Counts a failure with no task | 1 | 5 | 5 | 2 |
| Safe on resume and on a double call | 3 | 4 | 5 | 2 |
| Feeds `Decide` with no new reader | 1 | 5 | 2 | 1 |
| Cost to build | 5 | 3 | 1 | 3 |
| A machine can check each row | 3 | 5 | 4 | 2 |
| **Total (of 35)** | **15** | **30** | **27** | **14** |

Basis of the scores:
- **A** meets only the first acceptance line. A quota wall adds nothing already, because `parkAtCeiling` skips a system-level failure (F-R4.5). A fingerprint still has no count, so the redesign never starts for a host fault.
- **B** writes the counter that `Decide` already reads (F-R4.2), through `UpdateState`, which holds a file lock (`go/internal/adapters/storage/updatestate.go:18`).
- **C** is the safest log, but it adds a second reader. `cmd_convergence.go` and the halt filer must then fold the ledger, so it costs a rewrite of the reader of F-R4.2.
- **D** fails because the `FailedRecord` entries (json `failed_at`) expire and have no subject key (`go/internal/cyclestate/state.go:33`).

**B wins.** The criterion that decided is "one count for one fact". C scores higher on it, but it fails "feeds `Decide` with no new reader" and costs the most. B takes one idea from C: the idempotency key. B takes one idea from A: the ceiling policy value `console`.

### A4. Outside practice

| Source | What it says | Use here |
|---|---|---|
| Kubernetes, [Pod failure policy](https://kubernetes.io/docs/tasks/job/pod-failure-policy) (read 2026-11-29) | A rule with action `Ignore` for a disruption does not count the failure toward `backoffLimit`. A failure that comes from the node and not from the workload is not charged to the workload. | A quota wall and a logout come from the host seat, not from the task. They add nothing (D-R4.3). The rule reads a typed condition, not text. |
| Amazon SQS, [dead-letter queues](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/sqs-dead-letter-queues.html) (read 2026-11-29) | A message that is received `maxReceiveCount` times moves to a dead-letter queue. A redrive moves it back to the source queue. The AWS docs warn that a view in the console counts as a receive. | An item at the ceiling moves out of the work queue to an owner queue (the console route), and a verb moves it back. Only the pipeline writes the count, so a read never adds a block (D-R4.2). |
| Temporal, [retry policies](https://docs.temporal.io/encyclopedia/retry-policies) (read 2026-11-29) | A policy lists error types as non-retryable, and a maximum number of attempts. Temporal recommends the non-retryable mark only when a retry is certain to fail. | The table of A5 is a list of non-counting classes beside a limit. It marks a class as non-counting only for a quota wall and a logout, where a retry cannot help the task. |

*Synthesis.* All three sources split a failure by its cause before they count it, and all three move a spent item to an owner. That agrees with ADR-0126 decision 16. None of them has a redesign rung, so that part comes from the operator ruling of 2026-11-06 (Q1).

### A5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D-R4.1 | One writer, `blockcount.Add(subject, cycle)`, owns `BlockCounts`. It is idempotent for a subject and a cycle. It stores the last cycle for each subject. | F-R4.3, F-R4.12, ADR-0126 decision 13 | A second writer in `inboxmover`: it repeats the "two readers" fault. |
| D-R4.2 | `ApplyFailure` is the one caller that adds failure events. It runs once for each failed cycle, before the item moves. | F-R4.4, F-R4.5 | The halt filer as a caller: a halt is not an event (ADR-0126 decision 16). |
| D-R4.3 | A pure function maps a classified failure to subjects with the table below. It reads host facts (`cycle-state.json` `quota_wall`, the classification and its marker), never message text. | F-R4.10, ADR-0161 decision 6, source K8s | A match on the failure text: it gave a wrong class in F1.10. |
| D-R4.4 | The item field `failure_count` becomes a copy of the task count. The writer sets it from the count that it just wrote, and stamps `last_failure_cycle` with the cycle. The host write goes first, because `ApplyFailure` runs before the item moves (D-R4.2). Then `parkAtCeiling` (`release.go:97`) calls `bumpWith`, which skips a cycle that is already charged (`item.go:173`). Thus it does not count the copy twice. If the host write fails, the item counter stands alone for that cycle and a signal names the cycle. | F-R4.5, ADR-0161 decision 7 | Two independent counts: they drift after a redesign restart. |
| D-R4.5 | At the ceiling the item routes to the console with a digest. The quarantine stays only as a loud fallback when the route write fails. | F-R4.6, F-R4.7, F-R4.8, ADR-0126 decision 14 | A quarantine as the main path: no owner reads it. A silent release: a lane claims the item again. |
| D-R4.6 | Each halt keeps its ceiling. The item that `haltPipelineBlocker` files gains the count and the rung of its subject. A zero-ship halt has no fingerprint. `haltPipelineBlocker` adds one block to the halt code through `blockcount.Add`, so the count of the halt item has one writer (ADR-0126 decision 16). | F-R4.11, plan R4 | A new halt rule: the breakers keep their ceilings (decision 16). |
| D-R4.7 | The ceiling change rides `workflow.convergence.stage`. At `shadow` the item still quarantines, and a signal names what `enforce` does. At `enforce` the item routes. | ADR-0126 decision 11: the rollout goes through `workflow.convergence.stage`, first `shadow`, then `enforce` | A direct flip of the compiled default: no evidence yet that the route works. |

**The event table (D-R4.3).** It is the table of [convergence policy §3.3](../architecture/convergence-policy.md#33-one-escalation-path-the-redesign-rung), made exact for the code.

| Classified failure | Subjects that get one block |
|---|---|
| `quota_wall` has a login end or a quota end | none |
| Class `integrity-breach` | none (goes to the operator at once) |
| A phase refusal that routes to the console | none (the console owns it) |
| Task-level class (`spec`, `capability`, `ship-gate-config`) with a task and a fingerprint | the task and the fingerprint |
| Task-level class, no fingerprint | the task |
| Infra class (host fault) with a fingerprint | the fingerprint only |
| Any other class, a task, no fingerprint | the task, and the signal says "unknown" |
| Any other class, no task | the fingerprint, else none |

### A6. Components

The order is the order of build. Each component has a red test first. R4 needs R1 (the one block count). If R1 is not on `main`, build R1 first. The plan already lists R1 as a dependency of this item.

| Id | Component | Red test first | Acceptance |
|---|---|---|---|
| R4.0 | Read `blockcount.Add` from R1. If R1 gave no writer, R4.0 is the writer: `Add(subject, cycle)` through `UpdateState`, with `lastCycle` in `BlockCount`. | `TestAdd_TheSameSubjectAndCycleAddsOnce` and `TestAdd_ATwoProcessRaceKeepsBothSubjects` fail with no writer. | Two calls for one subject and cycle give one block. Two subjects written by two processes both stay. |
| R4.1 | `BlockSubjects(cls, wall, task, fingerprint)` in `go/internal/cycleoutcome`. A pure function that returns the subjects of the table. | `TestBlockSubjects_EachRowOfTheTable` has one case for each row. `TestBlockSubjects_AQuotaWallAndALogoutAddNothing` uses a real `quota_wall` fixture for each. A hostile text that says "quota" in a task failure still counts. | Acceptance line 2. Each row of the table has a case. A mutant that drops the wall check fails a test. |
| R4.2 | `ApplyFailure` calls R4.0 for each subject of R4.1, before `inboxmover.ApplyCycleOutcome`. The caller passes the writer as `FailureInputs.Blocks`, in the style of `WithLedger`. A write error emits a signal and the item still moves. | `TestApplyFailure_AFailedTaskCycleRaisesTheBlockCountOnTheTaskAndTheFingerprint`. `TestApplyFailure_AResumeOfTheSameCycleAddsOnce`. `TestApplyFailure_AStateWriteErrorSignalsAndStillReleasesTheItem`. | The count of `state.json` reads 1 after one failed cycle, and `evolve convergence decide` reads the same value. A wiring test shows that `applyResultFailureOutcome` in `cmd_cycle.go` passes the writer. |
| R4.3 | The item `failure_count` is set from the task count, and `last_failure_cycle` holds the cycle. The ceiling test reads the same count. | `TestParkAtCeiling_ReadsTheHostCountNotTheItemCounter`. `TestFailureCount_AfterARestartTheItemCopyIsZero`. `TestParkAtCeiling_ACopiedCountIsNotBumpedTwiceInOneCycle`. | One reader of the task count. A test fails if the item counter and the host count differ after a failure. |
| R4.4 | Ceiling route. `parkAtCeiling` routes the item to the console with the digest when the stage is `enforce`. The route text has the six parts of decision D3 in section 5 of this plan. Its parts: operation, item, cause or "unknown", evidence (the cycle and `audit-fail-reason.json`), impact and next step. At `shadow` the item quarantines, and `CONVERGENCE_CEILING_SHADOW` names the `enforce` route. A failed route write quarantines the item with a signal. | `TestParkAtCeiling_EnforceRoutesToTheConsoleAndDoesNotQuarantine` replaces the three quarantine tests that today assert the old result (`cycleoutcome_test.go:63`, `failure_record_test.go:67`, `refusal_route_test.go:119`). `TestParkAtCeiling_TheRouteTextHasSixParts` reads the whole text with equality, and `TestParkAtCeiling_ARouteWriteErrorQuarantinesLoudly` covers the fallback. | Acceptance line 1 holds only at the stage `enforce`. At the default stage `shadow` the item still quarantines (D-R4.7). The operator flips the stage after a green shadow record, and has not ruled on it yet (ADR-0126, paragraph "Console proposals"). A mutant that restores the quarantine fails the first test. |
| R4.5 | Lane journey. An item that the ceiling routed is not claimed by a lane, and a route to `lane` returns it. | `TestJourney_AnItemAtTheCeilingIsNotClaimedByAnyLane` goes through `PartitionConsole` and the real claim with an item that production wrote. `TestJourney_RouteLaneReturnsTheItemToTheLanes`. | Acceptance line 3, first half, and the return path. The proof that a design card passed is R5. This component does not build it. |
| R4.6 | A halt item carries the count and the rung of its subject. `haltPipelineBlocker` reads the count of the fingerprint, and the filed item names it. | `TestHaltPipelineBlocker_TheFiledItemCarriesTheCountAndTheRung`. `TestHaltPipelineBlocker_TheCeilingStillHalts` (preservation). | The halt keeps its ceiling, and its item has the count. |

**Rows of the six-row check (ADR-0161 decision 2).**

| Row | Test |
|---|---|
| Red proof | R4.2 and R4.4: the first test of each fails on `main` for the reason of F-R4.3 and F-R4.6. |
| Journey | R4.5 runs through the real triage and claim path with the item shape that `RouteConsoleRequest` writes. |
| Preservation | `TestApplyFailureSystemLevelDoesNotQuarantine` (`cycleoutcome_test.go:88`) stays green. A halt still halts at its ceiling. |
| Wiring | One test for each entry that calls `ApplyFailure`: the cycle-run path (`cmd_cycle.go:316`) and the post-cycle path (`cmd_cycle.go:343`). |
| Mutation | R4.1 and R4.4 name the mutants above. |
| Signal | R4.4 reads each whole text with equality. P2 (the helper) can replace the plain comparison when it lands. |

### A7. Limits

- This design does not decide that a design card passed. R5 owns that proof, and it depends on trust root PR 2.
- A write error of `state.json` loses one block for one cycle. The signal names the cycle, so the console can add it. A test cannot prove that the file lock holds across hosts.
- The shadow stage proves the count and the digest. It does not prove that the console acts on a routed item. The ceiling flip needs a green shadow record first.
- The count of a subject is not reset by a delivered item. ADR-0126 decision 15 restarts it at the redesign only.

### A8. Open questions

| Id | Question | Our proposal |
|---|---|---|
| Q-R4.1 | Does the stage `shadow` also hold the count writer, or only the route? | The writer runs at both stages, because the count is data, not an action. Only the route follows the stage. |
| Q-R4.2 | Which marker of the classification names a logout in a failed cycle? Today `retryladder.Class` has `quota` and no logout class (`go/internal/retryladder/classify.go:13`). | R4.1 reads `quota_wall` through `Wall.HasLogin`. Confirm that a logged-out seat writes that field before R4.1 is built. |
| Q-R4.3 | Is the item `failure_count` still needed for the retry plan (`PlanRound`)? | Yes. R4.3 keeps the field and changes only its writer. |

### A9. Status

| Component | Status |
|---|---|
| R4 failure events feed the count; an item at the ceiling routes to the console | Designed 2026-11-29, not built. Components R4.0 to R4.6 are ready for a builder, after R1. Acceptance line 1 holds only at `enforce`; the default stage `shadow` still quarantines until the operator flips it. The names `blockcount.Add`, `BlockSubjects`, `FailureInputs.Blocks` and `CONVERGENCE_CEILING_SHADOW` are proposed and do not exist yet. |
