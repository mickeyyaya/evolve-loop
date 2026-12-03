# Plan: the build floor shows a structure-guard failure while the builder can still fix it, and the failure text names the failed test

- **Status:** proposed, 2026-11-29. Nothing is built.
- **Incident:** [cycle 2583, parallel guard after the last correction](../incidents/2026-11-21-cycle-2583-parallel-guard-after-last-correction.md). **Inbox item:** `floor-runs-structure-guards-first-and-keeps-failure-detail`.
- **Decision:** no ADR. The change adds one static check and extends one text filter. Both are easy to reverse and neither changes a gate guarantee.
- **Related plans:** [cost-aware repair](cost-aware-repair-2026-10.md) (component 8 in its section 6, `builder-selfcheck-before-close`, `docs/plans/cost-aware-repair-2026-10.md:134`), [gate, ship and retry waste](gate-ship-retry-waste-2026-11.md).
- **Specs that change:** the package note [internal-core](../architecture/packages/internal-core.md).

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Outside practice](#4-outside-practice)
5. [Candidate designs](#5-candidate-designs)
6. [Decisions](#6-decisions)
7. [Components](#7-components)
8. [Order](#8-order)
9. [Verification](#9-verification)
10. [Risks](#10-risks)
11. [Open questions](#11-open-questions)

Terms used throughout:

- **Floor:** the build handoff floor, `core.BuildHandoffFloor` (`go/internal/core/build_handoff_floor.go:19`). It is a list of deterministic checks on the tree of the builder.
- **Static tier and test tier:** the `Run` function and the `Tests` function of each `BuildFloorCheck` (`go/internal/core/build_handoff_floor.go:13-17`).
- **Structure guard:** a fast test that reads source files and fails on a rule of the tree, not on a behavior. Example: `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` (`go/cmd/evolve/parallel_default_test.go:13`).
- **Self-check:** the floor run that gives findings to the builder before its session closes (`builderSelfCheck.beforeClose`, `go/internal/core/builder_selfcheck.go:80`).
- **Receipt:** the file `builder-selfcheck-receipt.json`. It binds a tree digest to a `green` flag (`go/internal/core/builder_selfcheck_receipt.go:14-19`).

## 1. Request

The console, 2026-11-21, in the inbox item: "Cycles 2583 and 2508 (and 2466) failed at build with TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial after 1 correction. The guard runs alone in about 13 s, but the floor runs it only inside the 5 to 11 minute ./cmd/evolve suite." The item cost two cycles of about 4 hours each and ends with "Design first."

Three defects come from the item:

1. A static finding hides the test tier, so a cheap guard failure is not shown.
2. The failure text drops the line that names the failed test.
3. No signal tells the console that a self-check was skipped, cut off or never finished.

## 2. Facts

Each fact is read on `origin/main` at `ade3651`.

**F2.1** `BuildHandoffFloor.Failures` returns the static findings and skips the test tier when any static finding exists (`go/internal/core/build_handoff_floor.go:40-43`).
*Implication:* a builder with one STE finding or one protected-path finding never sees a test failure in the self-check. The final floor shows the failure later.

**F2.2** The production floor puts only quick checks in `Run` and puts the package suites in `Tests` (`go/cmd/evolve/cmd_cycle_config.go:45-61`). The mandatory floor has one check, the explanation check (`go/internal/core/build_handoff_floor.go:32-34`).
*Implication:* a new fast check has two possible homes: the production `Run`, or the mandatory floor.

**F2.3** `goTestFailureLines` keeps a line only when it starts with `--- FAIL: ` or is a `FAIL <pkg>` line (`go/internal/core/build_floor_retake.go:172-182`). `floorFailureDiagnostic` cuts output of more than 400 bytes to the kept lines, then `…`, then the last bytes (`go/internal/core/build_floor_reviewer.go:193-211`).
*Implication:* the line that names the failed test follows `--- FAIL:`. It is neither kept nor in the last bytes, so a correction cannot act on it. The guard writes it at `go/internal/paralleltest/paralleltest.go:139`: `<test> (<file>): does not call t.Parallel and is not listed as serial`.

**F2.4** Seven packages have a `parallel_default_test.go` file with a guard function:

| Package | Guard function | Line |
|---|---|---|
| `go/cmd/evolve` | `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:13` |
| `go/internal/bridge` | `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:398` |
| `go/internal/ciparity` | `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:373` |
| `go/internal/phases/audit` | `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:373` |
| `go/internal/core` | `TestEveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:9` |
| `go/internal/phases/ship` | `TestEveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:84` |
| `go/internal/phases/ship/shiptest` | `TestEveryTopLevelTestIsParallelOrListedSerial` | `parallel_default_test.go:11` |

A file with the same name exists in `go/acs/cycle1937`. It has the build tag `acs` and holds no guard function, so it is out of scope.

*Implication:* the item names the prefix `^TestParallelDefault_`. That prefix matches four of the seven guards. The other three use a different name. A fixed prefix misses `core`, `ship` and `shiptest`, and the floor changes `core` and `ship` most.

**F2.5** Each guard calls `paralleltest.Violations` with a `Config` that the test file of its own package builds (`go/cmd/evolve/parallel_default_test.go:9-19`). The serial list lives in a `_test.go` file.
*Implication:* the floor cannot call the check in process. The floor can only run the test through `go test -run`.

**F2.6** The self-check can end in four ways with no signal:

- `builderSelfCheckBeforeClose` returns nil when the stage is not `enforce` or the floor is empty (`go/internal/core/builder_selfcheck.go:59-65`).
- `beforeClose` returns nothing when the floor finds nothing or the context has ended (`go/internal/core/builder_selfcheck.go:86-88`).
- The bridge prints a WARN, with no signal, when the check passes its deadline (`go/internal/bridge/driver_tmux_wait_beforeclose.go:73-75`). The deadline is one wait interval (`go/internal/bridge/driver_tmux_wait_beforeclose.go:28`).
- The builder can close with no receipt. The incident counts 26 of 45 `builder-selfcheck-findings.json` files with receipt `absent`.

*Implication:* the signal `BUILD_SELFCHECK_FINDINGS` (`go/internal/core/builder_selfcheck.go:16`) only fires when findings exist. A silent skip looks the same as a clean tree.

**F2.7** The correction budget is 1 (`.evolve/policy.json:223`, `contract_correction_retries`). The final floor runs after the last correction (`go/internal/core/cyclerun_correction.go:21`).
*Implication:* a failure that the floor shows first at the final run ends the cycle. The fix must move the failure earlier, not only make it readable.

**F2.8** In `cmd/evolve` the guard runs alone in about 13 seconds wall time on a warm cache. Its test time is 0.89 seconds (incident, run on 2026-11-21). The time for the other six packages is not measured.
*Implication:* the cost claim holds for `cmd/evolve` only. Component C5 measures the rest.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1. A structure-guard failure shows in the self-check and the first floor run, even with a static finding | red test through `BuildHandoffFloor.Failures` | the test names the violating test, and 0 full-suite runs happen |
| G2. A failure text keeps the line that names the failed test | red test on `floorFailureDiagnostic` | the line is present with 20 KB of later noise |
| G3. A skipped, cut-off or receipt-less self-check leaves a signal | red tests, one for each case | one signal for each case |

Non-goals:

- This plan does not change the correction budget of 1.
- This plan does not run the full suite earlier. The suite stays in the test tier.
- This plan does not add a guard to a package that has none.
- This plan does not change why 26 builders end with no receipt. It makes the count visible (Q2).

## 4. Outside practice

Synthesis from a few searches on 2026-11-29. The sources are GitHub issues and CI guides, not standards.

**P4.1** A fixed output cap can keep the passing `ok` lines and drop the `--- FAIL` block. The proposed fixes keep the lines around `--- FAIL`, `panic:` and `FAIL\t` ([UberMorgott/quality-gate issue 128](https://github.com/UberMorgott/quality-gate/issues/128), read 2026-11-29).
*Implication:* the cap is not the defect. The choice of lines to keep is. This agrees with F2.3.

**P4.2** A tail of a log often misses the assertion, because a test runner prints the assertion first and the summary last. A failure-anchored extract of 1.2 to 4.2 KB found the failure on 4 of 4 red jobs ([ASabale/agent-toolkit issue 361](https://github.com/ASabale/agent-toolkit/issues/361), read 2026-11-29).
*Implication:* anchor the extract on the `--- FAIL:` line, and keep a bounded number of lines after it. This is decision D2.

**P4.3** A fail-fast pipeline puts cheap static checks before slow tests. A lint failure then ends the run in seconds ([Rex Bytes, Jenkins CI/CD 5/11, 2026-02-21](https://rexbytes.com/2026/02/21/jenkins-ci-cd-5-11-fast-fail-lint/)). GitLab runs only the tests of the changed files in an early stage ([GitLab fail-fast testing](https://docs.gitlab.com/ci/testing/fail_fast_testing/), read 2026-11-29).
*Implication:* a guard that is cheap and scoped to the changed packages belongs in the early tier. This is decision D1.

**P4.4** A two-tier split needs an explicit rule for tier membership. Then a slow test cannot enter the fast tier by accident ([Hugo-Grellier/ballast issue 164](https://github.com/Hugo-Grellier/ballast/issues/164), read 2026-11-29).
*Implication:* the floor needs a rule for which tests are guards. A name convention, checked by a test, gives that rule (D3).

## 5. Candidate designs

### A. A fixed registry in Go

A map in `core` from package path to guard regex. The floor runs `go test -count=1 -run <regex> <pkg>` for each changed package in the map.

### B. Discovery by file name, one guard prefix

For each changed package, the floor looks for `parallel_default_test.go` in the package directory. If it exists, the floor runs `go test -count=1 -run '^TestParallelDefault_' <pkg>`. A guard test enforces that the file holds a function with that prefix. The three outlier guards (F2.4) get the prefix.

### C. An in-process call to `paralleltest.Violations`

The floor parses the changed packages and calls the library directly. No `go test` runs.

### D. Run the test tier even when a static finding exists

Delete the early return in `Failures` (F2.1). Every self-check then runs the full suites.

### Scores

Scores run from 1 (poor) to 5 (good).

| Criterion | A registry | B discovery | C in process | D no skip |
|---|---|---|---|---|
| Time to a guard failure (G1) | 5 | 5 | 5 | 1 |
| Works when a new guarded package appears | 2 | 5 | 3 | 5 |
| Needs no change to a protected or claimed file | 4 | 4 | 4 | 4 |
| Reads the real per-package serial list (F2.5) | 5 | 5 | 1 | 5 |
| Build size | 3 | 4 | 1 | 5 |
| Self-check stays under its deadline (F2.6, estimate until C5) | 4 | 4 | 5 | 1 |
| Total | 23 | 27 | 19 | 21 |

The deadline row is an estimate. A guard run compiles a test binary (13 seconds in `cmd/evolve`, F2.8) and the deadline is one wait interval. A and B get 4, not 5. C5 measures the real time, and the change rule in section 6 applies if the time is too long.

Why B wins:

- A fails when someone adds an eighth guard and forgets the map. B finds the file with no map. The map of A must also follow the three outlier guard names of F2.4.
- C cannot read the serial list, because the list is in a `_test.go` file of each package (F2.5). C needs a move of every list into non-test code. That is a large refactor for a small gain.
- D shows every failure but costs 5 to 11 minutes for each self-check. The incident names that cost as the reason that builders skip the self-check. D makes the 26 absent receipts worse.

What B does not do: it covers one family of guards. A second family needs one more row in a table (D4).

## 6. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Run the guards in the static tier, as one check in the mandatory floor. | F2.1, F2.2, P4.3 | The production `Run`: it needs a change in `cmd/evolve`, and a non-production floor misses the check. The test tier: a static finding skips it. |
| D2 | `goTestFailureLines` keeps up to 10 indented lines after each `--- FAIL:` line. `floorFailureDiagnostic` keeps them before the tail, inside a head budget of 1600 bytes. The tail budget stays 400 bytes. | F2.3, P4.1, P4.2 | Raise the one cap to 2000: it keeps noise as well as detail. Keep the lines of the whole output: 20 KB goes into the correction text. |
| D3 | Name the guard by convention: a file `parallel_default_test.go` that holds a function with the prefix `TestParallelDefault_`. Rename the three outlier guards. A test enforces the convention. | F2.4, P4.4 | A registry: it drifts (design A). Match both names in the regex: it hides the inconsistency and the next author repeats it. |
| D4 | Keep the guard families in one small table of `{file, run prefix}` rows in the new file. The table has one row today. | F2.4 | A plugin interface: no second family exists. |
| D5 | Emit the three signal cases with the existing code `BUILD_SELFCHECK_FINDINGS` and three new `decision` values. | F2.6 | A new code for each case: three codes for one record shape. Reuse keeps the existing consumers. |
| D6 | The guard run uses the existing runner seam style: a package variable that a test replaces. | F2.8, the `buildSelfCheckRunner` pattern (`go/internal/core/phase_bindings_selfcheck.go:28`) | A new interface: the package variable is the local idiom. |

Consequences. Good: a guard failure shows in the first self-check, with the full violation text. Bad: each changed guarded package costs one extra `go test` compile and run, about 13 seconds in `cmd/evolve`. The change in D2 makes some existing failure texts up to 1600 bytes longer.

What changes our mind: C5 measures more than 60 seconds for a guard run in one package. Then the floor runs the guards of that package in the test tier before the suite, not in the static tier.

## 7. Components

Each red test goes through the real entry point. Each component covers its changed functions at 100%.

| Id | Component | Files | Red test first |
|---|---|---|---|
| C1 | `goTestFailureLines` keeps up to 10 indented detail lines after each `--- FAIL:` line. `floorFailureDiagnostic` keeps them in a head budget of 1600 bytes, before the tail. | `go/internal/core/build_floor_retake.go`, `go/internal/core/build_floor_reviewer.go` | In `build_floor_retake_test.go`: output has a `--- FAIL:` line, the line `does not call t.Parallel and is not listed as serial` and 20 KB of later noise. The diagnostic holds the line and its length is at most 2000 bytes plus the ellipsis. |
| C2 | `structureGuardFailures`: for each changed package that has `parallel_default_test.go`, run the guard prefix through `structureGuardRunner` and return the output as a finding, through `floorFailureDiagnostic`. | new `go/internal/core/build_floor_guards.go` | Through `BuildHandoffFloor.Failures`: a fixture worktree adds a top-level test without `t.Parallel()` in a package with the guard, and a second check returns a static finding. The result names the test. A stub of `buildSelfCheckRunner` records 0 calls. |
| C3 | Add C2 to `MandatoryBuildHandoffFloor` as a second check with its own name. | `go/internal/core/build_handoff_floor.go` | New test `TestMandatoryBuildHandoffFloor_NamesTheGuardCheckAfterTheExplanationCheck` lists both names in order. Update `TestOrchestrator_BuildHandoffFloorNames_ListsEveryFloorCheckTheReviewerRuns` (`go/internal/core/build_handoff_floor_test.go:100`) so that its last assertion expects the new name. |
| C4 | Rename the guards of `core`, `ship` and `shiptest` to the prefix. Add a test that each `parallel_default_test.go` under `go/` that has a guard holds a function with the prefix. The file in `go/acs/cycle1937` has no guard and is out of scope. | `go/internal/core/parallel_default_test.go`, `go/internal/phases/ship/parallel_default_test.go`, `go/internal/phases/ship/shiptest/parallel_default_test.go`, new test in `go/internal/paralleltest/` | The convention test fails on a fixture tree with a `parallel_default_test.go` that has no prefixed function. |
| C5 | Measure the guard run time in each of the seven packages. Write the numbers in the pull request. | none | The measure is the output. Any value above 60 seconds triggers the change in section 6. |
| C6 | Signal for the self-check that ended with no result. Add three `decision` values to `BUILD_SELFCHECK_FINDINGS`. See the table below. | `go/internal/core/builder_selfcheck.go` | One red test for each decision, through `builderSelfCheck.beforeClose` and `recordShadowSelfCheck`. |

The three decisions of C6 and where each one is emitted:

| Decision | Emit point | Condition |
|---|---|---|
| `skipped_no_floor` | `builderSelfCheckBeforeClose` (`go/internal/core/builder_selfcheck.go:58`) | The next phase is build, the stage is `enforce` and the floor is empty. A misconfigured wire looks like a pass today. |
| `cut_off_by_deadline` | `builderSelfCheck.beforeClose` (`go/internal/core/builder_selfcheck.go:86`) | `ctx.Err()` is not nil after the floor returns. The bridge cancels the context at its deadline, so this runs in the goroutine that the bridge abandons (`go/internal/bridge/driver_tmux_wait_beforeclose.go:66-75`). |
| `missed_at_gate` | the gate path next to `recordShadowSelfCheck` (`go/internal/core/cyclerun_correction.go:21`) | The review gate rejects a build with a floor rejection, the stage is `enforce` and the receipt is not green. |

The third row answers "ends with no receipt": the receipt state is a field of the record, so `absent`, `stale` and `red` are each visible. A clean tree with no receipt stays silent, because it is not a failure. The incident count of 26 absent receipts needs this split: only a miss with a floor rejection is a loss.

Edge: `record` overwrites `builder-selfcheck-findings.json` on each call (`go/internal/core/builder_selfcheck.go:101`). The signal stream keeps every record. C6 does not change the file.

Existing test to update: `TestBuilderSelfCheck_NoFindingsOrAnExpiredContextDeliversNothing` (`go/internal/core/builder_selfcheck_test.go:188`). It must still show that nothing is delivered. It also asserts the new signal for the expired context.

## 8. Order

1. C1. It has no dependency, and it makes every later failure readable. It touches `build_floor_reviewer.go`.
2. C4, then C2 and C3. C4 first, so the convention holds before the check relies on it.
3. C5. It runs after C2, on the built check, and it can change D1.
4. C6. It is independent of C1 to C4 and can run in parallel with them in a second lane. It touches `builder_selfcheck.go` only.

Before step 1, check that `go/internal/core/build_floor_reviewer.go` is free of an in-flight claim. The triage of the inbox item found it in the claimed-paths list of an in-flight lane (a runtime file, not in the repository). If the claim still holds, build C2 to C4 and C6 first, and C1 after the claim ends. C1 has the smallest value without C2, so the split costs little.

## 9. Verification

| Check | Command or test | Pass |
|---|---|---|
| Red first | each red test above, on `origin/main` | fails before the change |
| Floor | `evolve phase verify build` on the builder worktree | 0 findings |
| Coverage | `evolve cover changed` | 100% of the changed functions |
| Docs | `evolve docs ste-lint --strict --changed refs/remotes/origin/main --added` | 0 findings |
| After release | the next 20 build cycles: count `BUILD_FLOOR_RETAKE_RED` with `TestParallelDefault_` in the reason | 0 after the first correction |

Mutant check. Remove the call of `structureGuardFailures` from the mandatory floor. The C2 test must fail. Change the cap of detail lines to 0. The C1 test must fail.

## 10. Risks

| Risk | Control |
|---|---|
| A guard run in `core` takes minutes because of the compile of its test binary (F2.8). | C5 measures it. The change rule in section 6 moves that package to the test tier. |
| The guard run fails for a reason that is not a rule violation, such as a compile error in a test file. | The finding shows the compile output through C1. This is also a correct failure, because the suite fails the same way. |
| The longer failure text from D2 pushes a correction prompt over a size limit. | The head budget is 1600 bytes and the tail is 400 bytes. The test asserts the sum. |
| The guard files are on a protected surface. | The triage marks the item as not protected. The builder checks `evolve acs protectedsurface` before it renames a guard. |
| A signal for a skip raises false alarms in a deliberate shadow stage. | `skipped_no_floor` fires only in `enforce`, and `missed_at_gate` fires only with a floor rejection. |

## 11. Open questions

- **Q1.** The guard in the final floor ran under `-tags integration` (the key text of the incident). Do the seven guard files carry a build tag? The first run in C5 must show that the untagged run finds the same violations.
- **Q2.** Why do 26 of 45 builders end with an absent receipt, and why does no self-check signal follow the correction of cycle 2583? The incident marks both as unverified. C6 gives the data. It does not give the cause.
- **Q3.** Is a second family of guards worth a table row, for example the size or the comment guard? No evidence shows a failure of that kind yet.
