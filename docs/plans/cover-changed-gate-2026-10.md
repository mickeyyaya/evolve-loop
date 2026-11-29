# Plan: `evolve cover changed`, a gate that refuses a changed function below 100%

- **Status:** built, 2026-10-18 (the verb on main 2026-10-12; the loop floor enforces since 2026-10-18; the commit-gate lane of D2 is not built).
  - Earlier status: built, 2026-10-11, in lane `cl-cover-changed` (branch `fix/cover-changed-gate`). Fix round 1 (2026-10-12) applied the review decisions. CI enforces the gate. The loop build floor runs it at stage `shadow`.
- **Package notes:** [internal-covchanged.md](../architecture/packages/internal-covchanged.md).
- **Operator text:** [runtime-reference.md](../operations/runtime-reference.md) and [go/docs/testing.md](../../go/docs/testing.md).
- **Amended by:** section 10 (2026-11-29). It re-opens M4 of section 8 with measured evidence from [build-floor-host-time-2026-11](../research/build-floor-host-time-2026-11.md).

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Verification](#7-verification)
8. [Shadow to enforce in the loop floor](#8-shadow-to-enforce-in-the-loop-floor)
9. [Open questions](#9-open-questions)
10. [M4 re-opened (2026-11-29) with measured evidence](#10-m4-re-opened-2026-11-29-with-measured-evidence)

## 1. Request

The operator wrote this on 2026-10-11: "Could you also review the changes made in the past 14 days are 100% test coverage. Hence in each tests, we also consider different edge cases and considering a variety of possible ways to test."

## 2. Facts

The console audit measured the changes of the last 14 days. Its data is in the lane scratchpad (`cov14/`).

1. In the last 14 days, 4,320 functions changed. Of these, 3,304 are at 100%, 974 are partial and 42 have no profile.
2. The 100% rule for changed functions started on 2026-10-08. After that date, 1,351 functions changed, and 192 of them are below 100%. They have 583 statements that no test runs.
3. Attribution of the 192 gaps: #814 61, #808 35, #807 31, the loop cycles 31, the comment batches 12.
4. All 35 functions with no profile after the rule are in files that the profile cannot measure. They are GOOS files (`_linux.go`, `_other.go`) and `testdata` fixtures.
5. **Root cause.** No gate checks "100% on every changed function":
   - `make cover-strict` checks only the package floors in `go/.cover-strict`.
   - A lane reports coverage only for the functions that the lane names.
   - The commit gate and the loop build floor do not measure coverage per function.
6. The loop build floor does not run `cover-strict`. It runs the unit tests of each changed package and a scoped coverage run for the packages in `go/.apicover-enforce` (`go/internal/core/build_floor_reviewer.go`).

## 3. Goals and non-goals

Goals:

- One check finds each function that a change touches and refuses it when it is below 100% statement coverage.
- The same engine runs from the command line, from `make`, from CI and from the loop build floor.
- CI enforces it on each pull request and each push.

Non-goals:

- The verb does not run tests. It reads a coverage profile that a test run made.
- The check does not measure branch coverage or mutation score. Mutation checks stay a review step.
- The check does not fix the 192 gaps. A lane that touches one of those functions backfills it.

## 4. Candidate designs

| Design | How it works | Result |
|---|---|---|
| A. Raise the package floors | Put every changed package in `go/.cover-strict` at 100. | Rejected. A package floor hides a gap in one function behind the average. Packages with old debt block every lane that touches them. |
| B. Join `go tool cover -func` | Join the function list of `go tool cover -func` with the changed functions by name. | Rejected. Names are not unique across files and build tags. The output has no statement counts, and it cannot tell "no profile" from "zero statements". |
| C. Changed lines only (diff-cover) | Refuse each changed line that no test runs. | Rejected. The operator asked for the whole changed function at 100%. A test that runs only the changed line does not prove the function. |
| D. A pure core with ports and four wiring points | Port the console prototype into `internal/covchanged`. The diff, the files and the profile come through ports. | **Selected.** It measures by profile block, so a function with a profile is exact. The same `Check` serves the verb, `make`, CI and the floor. |

## 5. Decisions

- **D1. No allowance file (fix round 1).** The first build had `go/.cover-changed-allow`, a ratchet that listed the 192 old gaps. The review removed it for two reasons. The allowance waived the 100% rule for the lanes that touched those functions, and a lane that deleted the file got past the ratchet. Now a lane that touches a function with a gap must test it to 100%.
- **D2. The commit gate (fix round 1).** The console rejected the freshness proof of the first plan (a tree hash beside `coverage.txt`). The selected way: the Go lane of the commit gate (`go/internal/commitgate/lanes.go`) adds `-coverprofile` to its `go test`. Then it calls `Workspace.Check` with base `HEAD` and the tags of that run. It is not in this round, for two reasons:
  - each scripted-runner test of the Go lane must then write a profile and answer five more git calls;
  - that `go test` has no `integration` tag, so a function that only an integration test covers is refused.

  CI is the backstop until that lane lands.
- **D3. CI is the enforcement point.** `.github/workflows/go.yml` runs `make cover-changed` right after `make test-integration`, with no `if:`. The base is the pull-request base or the commit that the push replaced, and `HEAD~1` when neither is a commit. The step runs on Ubuntu and on macOS, so each system measures its own GOOS files.
- **D4. Changed code lines.** A changed function has an added line that holds a Go token. The check reads the tokens of the new file with `go/scanner`. Thus a blank line, a line comment and a line inside a block comment do not count, also when the comment starts above the hunk.
- **D5. Removed code (fix round 1).** A hunk that removes code marks the function that held it. The parser records the new-side line where the removal starts. A function holds that point when the point is from its first line up to the line before its last line. A hunk that removes only comments, or a removal right after the closing line of a function, marks nothing.
- **D6. Moves and new files.** The diff turns rename detection off, so a moved file or function counts as changed. Untracked `.go` files count as wholly added. The diff starts at the merge base of the base and `HEAD`, so a base that moved on adds nothing.
- **D7. The function of a block.** A profile block counts in the function that holds the start of the block. Duplicate blocks merge by their key, and a block is hit when one entry hits it.
- **D8. Exempt files.** `_test.go`, files under `testdata` or `vendor`, and files that the build constraints exclude are exempt and listed. The constraints use `go/build` with the host GOOS and GOARCH and `Options.Tags`. The verb and the floor give `covchanged.DefaultTags` (`integration`, the tag of `make test-integration`). Generated files are not exempt (fix round 1): no file under `go/` has the header, and the exemption only invited gaming.
- **D9. No profile is a refusal.** A changed function with no profile block is refused and shown as "no profile". A function with zero statements and a block is at 100%.
- **D10. A stale profile is an error (fix round 1).** When a changed file is newer than the profile, the check stops with exit 2 and tells the operator to run `make -C go test-integration` again.
- **D11. Exit codes.** 0 when clean, 1 when refused, 2 for an IO error and 10 for a usage error, the same as `evolve pr merge`.
- **D12. The profile of the floor.** `make apicover-enforce` writes `coverage.apicover.txt` and passes it to `apicover-check` through `COVER_PROFILE` (default `coverage.txt`, so CI does not change). Thus `coverage.txt` stays the integration profile that `cover-changed` reads.
- **D13. The loop build floor.** `coverChangedFailures` (`go/internal/core/cover_changed_floor.go`) runs `scopedCoverProfile` with `-tags integration` over the changed packages, then `Check` against the cycle base. The policy key `cover_changed.stage` selects `off`, `shadow` (the compiled default, it warns) or `enforce` (it rejects the handoff). A test failure in that run refuses at `enforce` and warns at `shadow`. A plumbing fault only warns.

## 6. Components

| Component | Where |
|---|---|
| The diff parser `ParseDiff` (fuzzed) | `go/internal/covchanged/diff.go` |
| The profile parser `ParseProfileLine` (fuzzed) and `ParseProfile` | `go/internal/covchanged/profile.go` |
| The measurement `Measure` | `go/internal/covchanged/measure.go` |
| The verdict `Judge` and `Verdict` | `go/internal/covchanged/verdict.go` |
| The git and file adapter `Workspace.Check` | `go/internal/covchanged/workspace.go` |
| The verb `evolve cover changed` | `go/cmd/evolve/cmd_cover.go` |
| The floor target `make cover-changed` | `go/Makefile` (`COVER_CHANGED_BASE`, default `origin/main`) |
| The CI step | `.github/workflows/go.yml` |
| The loop build floor and the policy key `cover_changed` | `go/internal/core/cover_changed_floor.go`, `go/internal/policy/budgets_recovery.go` |

The local floor is now 8 targets: `lint`, `test`, `test-integration`, `test-e2e`, `test-acs-durable`, `apicover-enforce`, `cover-strict` and `cover-changed`. Run `cover-changed` after `test-integration`, because it reads the `coverage.txt` of that run.

## 7. Verification

- Table tests cover these cases:
  - a comment-only change, a block comment that starts above the hunk and an empty diff;
  - removed code, a removed comment and a function removed after another one;
  - a rename and a function moved to another file;
  - a GOOS file, `testdata` and a generated file;
  - duplicate blocks and the receiver forms;
  - a function with zero statements and a function with no profile.
- A real git fixture (`internal/gittest`) commits a module, changes one function, and gives a profile. The check refuses only that function, also when the base moved on. An untracked file is refused too.
- `FuzzParseDiff` and `FuzzParseProfileLine` have seed corpora.
- A Makefile test proves that `apicover-enforce` does not touch `coverage.txt`. A workflow test proves the CI step position and its base.

## 8. Shadow to enforce in the loop floor

**Decided on 2026-10-27.** The operator approved the move of `cover_changed.stage` to `enforce`. The console makes the policy change in a separate PR. The conditions below were the first plan for the move.

Move `cover_changed.stage` to `enforce` only when all of these are true:

- **M4 is fixed.** Today the floor runs the tests of the changed packages twice: the selfcheck run and the coverage run of this check. One run with `-tags integration -coverprofile` must feed the selfcheck, the apicover naming check and `Check`.
- **The shadow warnings are true.** Over 3 waves, each `cover-changed (shadow)` warning names a function that CI also refuses.
- **The cost is known.** The added floor time over those waves is recorded.

Section 10 re-opens M4 on 2026-11-29, with measured evidence and a design.

## 9. Open questions

- **Q1. The commit-gate lane (D2).** It is the next item.
- **Q2. A gap that a lane did not make.** A lane that touches an old function with a gap must backfill it. Watch the number of CI refusals of this kind in the first week.

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| Diff parser `ParseDiff` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| Profile parser | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| `Measure` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| `Judge` and `Verdict` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| `Workspace.Check` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb); base-red fix, item `cover-changed-subtracts-base-red`, [#1580](https://github.com/mickeyyaya/evolve-loop/pull/1580) | none |
| Verb `evolve cover changed` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| `make cover-changed` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| CI step in `go.yml` | done | [`300c7cf`](https://github.com/mickeyyaya/evolve-loop/commit/300c7cfeb) | none |
| Loop build floor and `cover_changed` policy key | done; stage default is `enforce` (`go/internal/policy/budgets_recovery.go:233`) | [`f66e987`](https://github.com/mickeyyaya/evolve-loop/commit/f66e987a6), item `cycle-ship-enforces-cover-changed` | none (item consumed) |
| Commit-gate Go lane (D2, Q1) | not started; no `covchanged` use in `go/internal/commitgate` | none | none |
| Section 8 condition M4: one test run feeds floor checks | re-opened (console, 2026-11-29) with measured evidence: [build-floor-host-time-2026-11](../research/build-floor-host-time-2026-11.md) F1.3, F1.4, F1.7 and F1.15. The design is section 10. Earlier status: dropped (operator, 2026-11-22) | none | none filed. Earlier note: no evidence of the condition and no failure cited. Old status: unverified; no evidence found |

The verb, the make target, the CI step and the loop floor are on main. The floor stage is now `enforce`, as the operator decided on 2026-10-27. The commit-gate lane (D2, Q1) is not built and has no open inbox item. A follow-up draft exists: `commit-gate-go-lane-runs-cover-changed`. The operator dropped the M4 condition of section 8 on 2026-11-22. The console re-opened it on 2026-11-29 with measured evidence (section 10).

## 10. M4 re-opened (2026-11-29) with measured evidence

- **Status:** proposed, 2026-11-29. This section adds to section 8 and to the delivery status. It does not change the text above it.
- **Research:** [build-floor-host-time-2026-11](../research/build-floor-host-time-2026-11.md). The ids F1.n, P2.1 and R0 to R5 below are the ids of that note.
- **Related:** [architecture-quality-review-2026-11](../research/architecture-quality-review-2026-11.md), section 4. This section files no inbox item.

### 10.1 Request

The audit of cycle 2705 ended its third repair round with this prescription: "Queue a separate item that cuts build-phase gate time (verify and test runs after each build call) at its source, or review max_gate_share against the measured floor cost" (runtime state: `.evolve/runs/cycle-2705/audit-report.md:101`). The item `latency-wave-breach-from-wave-173` asks that `evolve wave latency --check` reports the newest wave ok or left out. The operator dropped M4 on 2026-11-22, because no evidence of the condition existed. This section gives that evidence and a design.

### 10.2 Facts

| Fact | Research id |
|---|---|
| In a green floor pass, each changed package that is not env-exclusive runs twice. It runs in the cover run, and in the plain run or the naming run. | F1.15 |
| No Go file has `//go:build !integration`. For a package in both runs, the cover run holds each test of the plain run. | F1.16 |
| CI runs no untagged suite of `go/`. Its test step of record is `make test-integration`. | F1.23 |
| The apicover check of CI reads the profile of an integration run. The naming run of the floor makes a profile with no tags. | F1.17 |
| The naming run takes a second turn at the verify lock. 146 of 181 build gates took two turns. | F1.3, F1.18 |
| The test runs between the two lock turns hold 51.6% of the build gate time. | F1.3 |
| Between the turns, the median gate of a cycle that changes `cmd/evolve` takes 14m31s. The other gates take 2m14s. | F1.4 |
| A red `./cmd/evolve` runs four times in one floor pass. | F1.7 |
| On a plumbing fault of the cover run, the plain loop runs twice. | F1.19 |
| The verdict store refuses a tagged run. | F1.22 |
| The floor files are on the protected surface, so the console builds each floor cut. | F1.24 |

### 10.3 Goals and non-goals

Goals:

1. In a green floor pass, each changed package has one `go test` run.
2. A green floor pass takes one turn at the verify lock.
3. Each guarantee in the table of section 10.5 stays, and a test pins it.

Non-goals:

- The ceiling of 25% on the gate share. M4 alone does not reach it (section 10.8).
- The wait bound of the verify lock and its fail-open path.
- The retake rule, and the four runs of a red package (R3).
- A reuse of verdicts across rounds (R4, D6 and W5 of [wave-latency-2026-10](wave-latency-2026-10.md)).
- The ship gates and CI.

### 10.4 Candidate designs

Score each criterion from 1 (poor) to 3 (good).

| Criterion | (a) The cover run feeds the self-check | (b) A memo for one floor pass, keyed by tree, package and tags | (c) Both runs, in parallel | (d) The verdict store of W5 |
|---|---|---|---|---|
| Host work removed in a green pass | 3 | 1 | 1 | 1 |
| Gate wall time | 3 | 1 | 2 | 1 |
| The guarantees stay | 3 | 3 | 2 | 2 |
| Load on a shared host | 3 | 3 | 1 | 3 |
| Size of the change, and one home | 2 | 1 | 2 | 1 |
| Testable with no real host | 3 | 2 | 2 | 2 |
| Total | 17 | 11 | 10 | 10 |

- **(a)** The cover run reports the set of packages that it ran green. The self-check skips the plain run of each package of that set. A package that the cover run did not run keeps its plain run. The naming check reads the profile of the same run. The cost: `coverChangedFailures` must return the set and the profile, and must not delete the profile (`go/internal/core/cover_changed_floor.go:81-83`).
- **(b)** A memo stores each test result under a key of tree digest, package and tags. The cover run and the plain run have different tags, so their keys never match. The memo saves time only with one more rule: a green run under the cover tags proves the untagged key. That rule is design (a), plus a store and a tree digest that cannot change within one pass.
- **(c)** The floor starts the plain runs while the cover run runs. The work stays the same, and the CPU demand of the floor doubles. The cover run holds the host share less the shares of the other lanes (D1 of [verify-lock-holder-budget-2026-11](verify-lock-holder-budget-2026-11.md)). So a parallel plain run takes CPU from the other lanes. Two lanes and an ACS run on one host once turned a 43 second suite into false REDs ([stall plan](wave-stall-detection-and-verification-capacity-2026-11.md), section 5).
- **(d)** The floor writes its verdicts to `internal/testverdict`, and the self-check reads them. The store refuses a tagged run (F1.22), so it cannot carry the result of the cover run. Its floor half is not built. It suits the reuse across rounds (R4), not the repeated run in one pass.

**Why (a) wins.** It scores 17, and the next design scores 11. It is the only design that removes host work in a green pass, and it needs no store and no key. It also makes the naming check read the profile that CI reads (F1.17).

**What changes the decision.** At `shadow` (D-M4.8), a covered package can be red in the plain run and green in the cover run. Then the plain run stays for that class of package, and the cause becomes a term of the rule of D-M4.4.

### 10.5 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D-M4.1 | A green cover run marks each package of its set as covered. A green retake of a red cover run counts as green. | F1.15, F1.16 | A read of each package in a red run. A split run stops at its first red part (`go/internal/core/build_floor_reviewer.go:416-418`). So a red run does not prove the other parts. |
| D-M4.2 | The self-check skips the plain run of a covered package. Each other package keeps its plain run. | F1.14 | A skip of each package of the cover set: a red run and a package outside the set then lose their only proof. |
| D-M4.3 | For a covered enforced package, the naming check reads `go tool cover -func` of the cover profile. An enforced package that is not covered keeps its naming run and its lock turn. | F1.17, F1.18 | Keep the naming run: it costs a second test run and a second queue turn in 146 gates. |
| D-M4.4 | A package counts as covered only when its files with no tags are a subset of its files under the cover tags. `go/build` decides, as `buildsUnderCoverTags` does (`cover_changed_floor.go:229-238`). | F1.16, F1.23 | Trust the fact of today: a new `!integration` file then drops its tests from the floor, and CI does not run them either. |
| D-M4.5 | `SuiteBuildFloorChecks` owns the cover profile until the naming check has read it. | `cover_changed_floor.go:81-83` deletes it today. | A second copy of the profile: two homes for one file. |
| D-M4.6 | A red cover run keeps its report, its stage rule and its retake. In this version, each package of a red set keeps its plain run and its retake. | F1.7; D13 | Drop the plain runs of a red set now: the builder reads the self-check lines and `build-selfcheck.json`, and R3 owns the red case. |
| D-M4.7 | On a plumbing fault of the cover run, the plain loop runs once, and its result feeds the self-check. | F1.19 | Keep two runs: one tree, one argv and one result. |
| D-M4.8 | The cut has a stage key (proposed `cover_changed.single_run`), at `shadow` first, under [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md). At `shadow` both runs stay, and each covered package records its two verdicts. | F1.16 is a fact of today, not a proof for each package. | No stage, as D7 of the verify-lock-holder-budget plan chose: that change had no second verdict to compare, and this change has one. |
| D-M4.9 | Before the cut, the floor emits one timed signal for each `go test` run (R0, proposed code `BUILD_FLOOR_STEP_TIMED`). | F1.1 | A judgment on gate medians alone: the split of the steps then stays derived. |

The guarantees that must stay:

| Guarantee | Source today | Test |
|---|---|---|
| A test failure never drops. A red package still fails the floor at `enforce`, and the floor still names its failed tests. | `build_floor_reviewer.go:154-157`; `cover_changed_floor.go:84-87` | M4-C5 |
| The retake stays. A red run still gets one serialized retake, and a red of a new test still fails. | `go/internal/core/build_floor_retake.go:78-97` | M4-C5 |
| A red cover run still reports at its stage, and its packages keep their plain runs. | `cover_changed_floor.go:84-87,201-210` | M4-C5 |
| The data-file packages still run plain, because the cover run does not hold them. | `go/internal/core/phase_bindings_selfcheck.go:167-185` | M4-C5 |
| The env-exclusive packages still run once: in the cover run under their own tag, with no plain run. | `cover_changed_floor.go:25-31`; `build_floor_retake.go:28-32` | M4-C5 |
| A stage of `off`, or a package outside the cover set, keeps the plain run. | `cover_changed_floor.go:70-73,212-227` | M4-C5 |

### 10.6 Components

| Id | Component | Red test first | Acceptance | Owner |
|---|---|---|---|---|
| M4-C0 | The timed signal of D-M4.9: step, packages, tags and wall time for each `go test` run of the floor. | `TestFloorPass_EmitsOneTimedSignalForEachGoTestRun` (proposed). A fake runner and an injected center count one signal for each run. | One wave of signals gives the time of the cover run and of the plain run of `./cmd/evolve`. | console |
| M4-C1 | `coverChangedFailures` returns the failures, the covered set and the profile path. | `TestCoverChangedFailures_ReturnsTheCoveredSetOfAGreenRun` (proposed). A green fake `coverChangedProfiler` gives the set. A red run, a plumbing fault and the stage `off` give an empty set. | The set equals the packages of a green run, and it is empty in each other case. | console |
| M4-C2 | The subset rule of D-M4.4. | `TestCoveredPackage_ANotIntegrationFileKeepsThePlainRun` (proposed). A fixture package with a `//go:build !integration` test file is not covered. | A fixture with only tagged extra files is covered. A fixture with a `!integration` file is not. | console |
| M4-C3 | `changedPackageFloorChecks` skips the plain run and the naming run of a covered package. The naming check reads the cover profile. | The regression test `TestSuiteBuildFloorChecks_RunsEachChangedPackageOnceInAGreenPass` (proposed). It counts the `go test` runs of each package in one floor pass through the seams `coverPass` and `buildSelfCheckRunner`, and it fails at 2. It is red on `main` today. | One run for each changed package in a green pass. A fixture with an unnamed export still fails the naming check. | console |
| M4-C4 | One lock turn in a green pass. | `TestSuiteBuildFloorChecks_TakesOneLockTurnInAGreenPass` (proposed). An injected center counts the `HOST_VERIFY_LOCK_WAIT` signals with `source=build-floor`, and 2 fails. | One signal for each green pass that changes an enforced package. | console |
| M4-C5 | The tests of the guarantees in section 10.5. | None: each test is a pin of today. It must pass before the change and after it. | One test covers each case: a red cover run, a red plain run and a red new test. Other tests cover a data-file package, an env-exclusive package, the stage `off` and a plumbing fault. | console |
| M4-C6 | The stage key of D-M4.8 and its record at `shadow`. | The conformance tests of the stage registry that ADR-0167 asks for. | `evolve stage verify` on the key returns `ready`, and the record holds no covered package with two different verdicts. | console; the operator moves the stage |

The seams exist on `main`: `coverPass` (`build_floor_reviewer.go:399`), `buildSelfCheckRunner` (`phase_bindings_selfcheck.go:28`) and `coverChangedProfiler` (`cover_changed_floor.go:23`).

### 10.7 Order

1. M4-C0 and M4-C5 first. They measure the floor and pin the guarantees before the change.
2. M4-C1 and M4-C2 next. They give the covered set and its rule.
3. M4-C3 and M4-C4, behind the stage key of M4-C6 at `shadow`.
4. The move to `enforce`, after a verified record. The operator moves the stage.

### 10.8 Verification and the expected time saved

| Measure | Before: waves 187 to 194 | Expected at `enforce` | How it is measured |
|---|---|---|---|
| `go test` runs of a package in a green floor pass | 2 (F1.15) | 1 | the test of M4-C3; the signals of M4-C0 |
| Floor lock turns in a green pass that changes an enforced package | 2 (F1.18) | 1 | the test of M4-C4; the `HOST_VERIFY_LOCK_WAIT` signals of each gate |
| Median time between the lock turns, in gates that change `cmd/evolve` | 14m31s (F1.4) | about 4 to 6 minutes lower (estimated) | the signals of M4-C0 |
| Build gate time in 8 waves | 3420 minutes (F1.3) | 440 to 950 minutes lower, 13-28% (estimated, R1 and R2) | `evolve wave latency` |
| Gate share | 46.5% in wave 192 on `main`; 40.9% in wave 194 on the round-3 replay (F1.11) | 2 to 4 points lower (estimated) | `evolve wave latency --wave N` |

**The cut alone does not reach the ceiling of 25%.** M4 lowers the gate share to about 43-45% for wave 192 on `main`, and to about 37-39% for wave 194 on the round-3 measure. The first attribution of the console estimated about 30-33% for R1 to R3 together. The measured span does not give that figure back. R1 to R3 together give about 36-38% on the round-3 measure (research, section 4).

**The lock wait stays an open gap.** It is 26% of the build gate time (F1.3), and the verify lock fails open after 15 minutes (`go/internal/verifylock/verifylock.go:26,36-44`). The gate share leaves the lock wait out (`go/internal/lanetime/check.go:139`), so the gap is lane time, not a part of the breach. M4 removes the second lock turn of 146 gates, and nobody measured the effect on the queue. The [verify-lock-holder-budget plan](verify-lock-holder-budget-2026-11.md) built the holder share, and its section 3 names the wait bound a non-goal. The [stall plan](wave-stall-detection-and-verification-capacity-2026-11.md) owns the lock wait as an input of the window (its D3), and no plan changes the bound of 15 minutes.

Two other parts keep the share above 25%. On `main`, the host time of ship is 27.9% of the span, and the host time of audit is 9.4% (F1.12).

### 10.9 Risks

| Risk | Control |
|---|---|
| A test is red with no tags and green under the cover tags. | D-M4.4 keeps the plain run when a file has no tagged counterpart. The record of D-M4.8 counts each disagreement. |
| The setup differs under the tag: `proctree` has a tagged `TestMain` (F1.16). | CI runs the same tagged setup (F1.23). The record of D-M4.8 shows a disagreement of this package. |
| The naming check on a tagged profile passes an export that an untagged profile fails. | CI reads the tagged profile (F1.17), so the floor then predicts CI. M4-C3 keeps a fixture with an unnamed export red. |
| The stage `cover_changed.stage` moves to `off`, so no covered set exists. | Each package keeps its plain run and its naming run (D-M4.2, D-M4.3). M4-C5 tests the stage `off`. |
| The profile is deleted before the naming check reads it. | D-M4.5 gives the profile one owner, and M4-C3 runs the naming check on the cover profile. |
| D6 of wave-latency-2026-10 plans to store an untagged floor verdict, and M4 removes that run for a covered package. | The floor half of D6 is not built (F1.22). Q4 asks the build of D6 to decide if a green tagged run proves an untagged key. |
| A lane edits the floor. | The floor files are on the protected surface (F1.24), so the console builds M4. |

### 10.10 Open questions

- **Q3. The red case.** Can a red cover run prove the packages of its parts that printed `ok`? D-M4.1 says no in this version, and R3 owns the red case.
- **Q4. The verdict store.** Can a green tagged run of the floor feed the untagged key of D6 of wave-latency-2026-10?
- **Q5. The measure of the ceiling.** The round-3 code of cycle 2705 leaves the rebase wait of ship out of the gate share. Does that code land, and which measure does the ceiling of 25% judge?
