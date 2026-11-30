# The test system: one run, many judges, one home for each helper

> [ADR-0131](adr/0131-one-test-run-feeds-every-coverage-gate.md) (Accepted, 2026-10-12) · plan: [test-system-efficiency-2026-10.md](../plans/test-system-efficiency-2026-10.md) · research: [test-system-efficiency-2026-10.md](../research/test-system-efficiency-2026-10.md) (F1.1 to F5.5, R1 to R13).
> This file is the spec of record for the design of the test system. It covers the design of one test case, the flow of a test run, isolation, the helper kits, scale and the lanes that write tests.
> [go/docs/testing.md](../../go/docs/testing.md) stays the how-to: the build tags, the Make targets and the CI shape. [test-refactoring-design-2026-09-14.md](test-refactoring-design-2026-09-14.md) stays the protocol for a refactor that removes or merges tests.
>
> **Terms used throughout:**
> - **Run:** one `go test` process over a set of packages.
> - **Instrumented run:** the one run that writes the coverage profile, `make test-integration`.
> - **Judge:** a gate that reads the output of a run and gives a verdict. A judge does not run tests.
> - **Floor:** the targets that a lane runs before it opens a pull request.
> - **Pole:** a package whose wall time sets the end of a run.
> - **Kit:** a package that only tests import. It holds the shared helpers of one domain.
> - **Seam:** a point where a test replaces a dependency of production code.
> - **Serial test:** a test that changes process state, so it cannot run in parallel.

## Table of contents

1. [Goals](#1-goals)
2. [The layers](#2-the-layers)
3. [The design of one test case](#3-the-design-of-one-test-case)
4. [The run: measure once, judge many times](#4-the-run-measure-once-judge-many-times)
5. [Isolation](#5-isolation)
6. [Helpers: one home for each helper](#6-helpers-one-home-for-each-helper)
7. [Wall time and scale](#7-wall-time-and-scale)
8. [The lanes that write tests](#8-the-lanes-that-write-tests)
9. [Guards](#9-guards)
10. [Limits](#10-limits)

## 1. Goals

| Goal | Measure | Target |
|---|---|---|
| Effect | A test fails when its behavior breaks. | Each changed function at 100%, and each function has a killed mutant. |
| Efficiency | The time from a change to a verdict. | The local floor runs each test one time. |
| Scale | The growth of the wall time with the growth of the suite. | Each package stays inside its wall budget (§7). |
| No duplication | Extra copies of equal helper bodies. | The count goes down only (§6.4). |

The goals have an order. Effect comes first. A faster suite that misses a defect is a failure.

## 2. The layers

The suite has two axes. [go/docs/testing.md](../../go/docs/testing.md) defines them.

- **The cost axis** is a build tag: default, `integration`, `e2e` and `acs`. The tag selects what a run compiles.
- **The granularity axis** is a convention: unit, functional, component, integration and e2e. It tells what a test exercises.

This design keeps both axes. It adds no tag and moves no test.

## 3. The design of one test case

### 3.1 Intent first

A test states one behavior in its name, `Test<Unit>_<Behavior>`. The assertion checks that behavior. If the behavior breaks, the test fails. A test that still passes after the behavior breaks is a defect (AGENTS.md rule 9).

### 3.2 The case set

For each function under test, the author considers each class below. The author writes each case that applies.

| Class | Cases |
|---|---|
| Edge values | empty, nil and zero inputs; one element; the boundary and one step on each side of it; unicode and long text where code parses text |
| Error paths | each returned error; each failing dependency through a seam; a cancelled context; a deadline |
| Table | one table for the cases of one behavior, with a name for each row |
| Real process | a real `git`, `tmux` or subprocess, with the `integration` tag, through `internal/gittest` or `internal/tmuxtest` |
| Fuzz | a native fuzz target for each parser or decoder, with a seed corpus |
| Property | an invariant over many inputs, for example idempotence, order or a round trip |
| Regression | a test named for the incident or the cycle that found the defect |
| Concurrency | `fixtures.StressN` with an invariant that holds after the storm, under `-race` |

A test that only checks "no error" for a function that returns data is not a test of the data. Assert the data.

### 3.3 Proof of effect

1. Write the test first, and see it fail.
2. Make the change, and see the test pass.
3. Change one condition, comparison or return in the function with `go test -overlay`. See the test fail.
4. Record each mutant and the test that kills it in the lane report.

### 3.4 Arrange, act, assert

A test has three parts in this order: arrange, act, assert. A blank line separates the parts. A test has no comments ([ADR-0111](adr/0111-code-carries-no-comments.md)). The names of the test, the table rows and the helpers tell the intent.

## 4. The run: measure once, judge many times

### 4.1 Issue

The local floor ran the same tests three times: `test`, `test-integration` and `apicover-enforce`. `cover-strict` then ran 51 packages one at a time. These repeats used 55% of the floor time (research F2.5).

### 4.2 Gap

Each coverage gate measured its own numbers with its own run. No gate read the numbers of another run. No run proved that it passed.

### 4.3 Solution

```mermaid
flowchart LR
  L[lint: vet and gofmt] --> I[test-integration: race, integration tag]
  I -->|all tests pass| P[(coverage.txt)]
  I -->|a test fails| X[no coverage.txt: every judge refuses]
  P --> J1[cover-changed]
  P --> J2[cover-strict]
  P --> J3[apicover-check]
  P --> J4[function warnings]
  E[test-e2e] --> V{floor verdict}
  A[test-acs-durable] --> V
  J1 --> V
  J2 --> V
  J3 --> V
```

1. **One instrumented run.** `make test-integration` is the only run that writes coverage for the runtime packages.
2. **A profile only from a green run.** Each `go test` of the run writes its own profile. When each `go test` exits 0, the run joins the profiles into `coverage.partial.txt` and renames that file to `coverage.txt`. At its start, the run deletes the old `coverage.txt`.
3. **Judges only read.** `cover-changed`, `cover-strict`, `apicover-check` and the function warnings read `coverage.txt`. A judge with no profile refuses.
4. **A fresh profile.** A judge refuses a profile that is older than a changed source file. `covchanged` already does this check (`freshReader`).
5. **One parser.** Each Go judge parses the profile through `covchanged.ParseProfile`.
6. **Same numbers.** The per-package percent from the profile equals the percent of `go test -cover` for that package (research F2.6). A test pins this equality on a sample package.

### 4.4 The local floor

The floor has the same order as CI, and [go/docs/testing.md](../../go/docs/testing.md) lists the same targets. Run one target at a time. `test-integration` writes `coverage.txt` only when every test passes. The three coverage gates read that one profile and refuse a missing or stale profile.

| Order | Target | Runs tests |
|---|---|---|
| 1 | `lint` | no (it compiles the default build) |
| 2 | `test-integration` | yes, the one instrumented run |
| 3 | `test-e2e` | yes, a different tag set |
| 4 | `test-acs-durable` | yes, a different tag set |
| 5 | `cover-changed` | no |
| 6 | `cover-strict` | no |
| 7 | `apicover-check` | no |

A docs-only change has a smaller floor (plan D22). It has no make target. Run `evolve docs ste-lint --strict --changed refs/remotes/origin/main --added`, the relative link check, one `code-review-simplify` pass and the commit gate. CI applies the same rule to a docs-only pull request. It runs the `ste-lint` job and no test.

A mixed pull request also runs the `ste-lint` job, together with the suites of its code paths. A push to `main` runs every suite.

| Change | Local floor | CI on a pull request | CI on a push to `main` |
|---|---|---|---|
| Docs only (every path in the docs scope) | the lint on the added text, the link check, the review pass, the commit gate | `ste-lint` | the full selection |
| Docs and code | the full floor | `ste-lint` and the suites of the code paths | the full selection |
| Code only | the full floor | the suites of the code paths | the full selection |

`make test` is not in the floor. It stays as the fast loop of a developer. `lint` still compiles the default build, so a fast test that uses a tagged symbol still fails the floor.

### 4.5 Floor parity

The build handoff floor of a cycle and the integration tier of the audit use the same rules for a test run. Before this change, one red at the floor ended the cycle, and the floor report did not name the test.

**F4.5.1** Cycle 2151 ended on one red of `internal/bridge` at the build floor. The report had no test name. Six reruns of the same tree passed (operator request, 2026-11-04).
*Implication:* one red under a live loop is not yet evidence of a defect. The audit tier retakes a red run once (the "Retake on red" rule in [internal-phases-audit-ciparitygate.md](packages/internal-phases-audit-ciparitygate.md)), but the floor did not.

**F4.5.2** The floor diagnostic kept only the last 400 bytes of the `go test` output (`go/internal/core/build_floor_reviewer.go`, `floorFailureDiagnostic`, before this change). `go test` writes the `--- FAIL:` line before the later output of other tests, so a long tail pushed the name out.

*Implication:* the bound must keep the names first and the tail second.

**F4.5.3** Cycle 2146 went from 5 floor findings to 1, and cycle 2149 from failing tests to 1. Each ended after 1 correction (`go/internal/core/cyclerun_correction.go`, `go/internal/core/resume.go`, before this change). A resumed rejection also got no retrospective, and its digest had no class.

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D4.5.1 | The floor and the audit tier call one scope function, `ciparity.TierScope`. One function, `floorTestPackages`, gives the packages of the unit run and the apicover coverage run. The changed-function check keeps changed `.go` packages only, because a data file has no statements; all go through `ciparity.TierScope`. The floor does not run the tests of an env-exclusive package under a live loop. CI is the backstop, as at the audit tier. The unit run also drops `/acs/` packages, because the acs-durable gate of the audit runs them. | F4.5.1 | A second copy of the scope in `internal/core`: two homes for one rule drift apart. `internal/core` does not import `internal/phases/audit/ciparitygate`. Thus the function moved down to `internal/ciparity`, which both packages import. |
| D4.5.2 | A red floor run retakes only its failed package once, under the lock of the audit retake (`ciparity.TierLockPath`). A green retake lets the build go on and emits `BUILD_FLOOR_RETAKE_GREEN`. A red retake fails the floor and emits `BUILD_FLOOR_RETAKE_RED`. | F4.5.1 | No retake: the cycle-2151 failure stays. Two or more retakes: a real defect costs more wall time, and the audit uses one. |
| D4.5.3 | The diagnostic keeps each `--- FAIL:` line and each `FAIL <package>` line first, then the tail of the output, in the same 400-byte bound. | F4.5.2 | A larger bound: a long tail still pushes the name out. |
| D4.5.4 | A floor rejection after a correction can hold fewer findings than the one before, or the same number of other findings. Then the build gets one further correction, up to `retry.floor_convergence_rounds` (default 1, maximum 3, 0 turns it off), and emits `BUILD_FLOOR_CONVERGING`. More findings, or the same findings again, end the cycle as before. Findings are the same when `normalizeReasonForFingerprint` gives the same text, so other durations do not change a finding. Only the Build phase gets a round, and both loops ask the retry ladder first. A resumed rejection ends the cycle as a cycle-level failure and runs the failure learning. | F4.5.3 | A fixed larger correction budget: a build that does not converge costs more. A bound in code or in the environment: the operator cannot tune it in policy.json. |

The retake applies to the three test runs of the floor. These are the plain unit run, the run of each added tag-gated package and the coverage run. The coverage run is `scopedCoverProfile`. The apicover naming check and the cover-changed check use it. Its retake starts after the first pass releases the verification lock. Thus a lane does not hold that lock while it waits for the integration-tier lock.

The coverage run retakes its whole package set, because the coverage profile must hold each package.

Each signal names the package or the package set in `fields.pkg`. It names the failed top-level tests in `fields.tests`. `evolve ci classify` also keys a failure on its package and its top-level test name. The floor also writes the same line to its stderr.

The journey test is `go/cmd/evolve/build_floor_retake_journey_test.go`. It drives `evolve selfcheck build` and the host floor on a real module whose test fails once.

Limits: a test that fails on each run still fails the floor, as it must. A lock wait past `ciparity.TierLockWait` runs the retake unserialized, with a WARN.

## 5. Isolation

### 5.1 The hermetic rule

A test reads only the state that it makes. The rule covers these sources:

| Source | Rule | Where it is |
|---|---|---|
| Environment | A test that builds a bridge engine pins `Deps.LookupEnv`. | [hermetic-driver-tests.md](../conventions/hermetic-driver-tests.md) |
| Repository | A test makes its own repository with `internal/gittest`. It never reads the live repository or `.evolve/runs/`. | [go/docs/testing.md](../../go/docs/testing.md) |
| Host home | A test never reads the home directory of the host. A test that builds a real engine sets the Claude config root to a temporary directory. | This document, research F3.4 |
| Clock | A test uses an injected clock or `fixtures.FixedClock`. | `go/test/fixtures` |
| Network | A test uses no network. | `internal/testhost` for host tools |

The host home rule comes from a test that read 10 GB of host transcripts in 479 s (research F3.4). CI has an empty home, so CI did not see it.

### 5.2 Parallel by default

A hermetic test calls `t.Parallel`. A serial test is one of these:

- a test that calls `t.Setenv` or `t.Chdir` (Go refuses `t.Parallel` there);
- a test that changes a package variable;
- a test that holds a host resource, for example a fixed port or a shared tmux server.

A serial test stays short. A slow serial test is a defect of the design. Move its slow part to a parallel test, or replace its process state with a seam.

### 5.3 The order of seams

| Rank | Seam | Test stays parallel |
|---|---|---|
| 1 | A field of the dependency struct that the function already takes | yes |
| 2 | A parameter of the function | yes |
| 3 | A package variable, bound to the exact original value | no |

Use rank 3 only when the function has no dependency struct and a new parameter changes many callers. Never delete a guard to reach 100%. A seam reaches it.

### 5.4 Output to `os.Stderr`

A test never swaps `os.Stderr`. The swap is process state, so the test must run serial.

Code that writes to `os.Stderr` takes its writer from a dependency. The default is `os.Stderr`, with the same text. A nil writer means the default. A test injects a buffer and stays parallel.

| Where the writer lives | Example in `internal/core` |
|---|---|
| A field of the orchestrator, set with `WithStderr` | `Orchestrator.errOut` |
| A field of the input struct | `ReviewInput.Stderr` |
| A field of the dependency struct that the function already takes | `leakRecovery.warn` |
| A parameter named `warn` of type `io.Writer` | `ensureCoveringTests` |

The guard in `parallel_default_test.go` rejects a parallel test that calls a helper that changes process state. `captureStderr` is such a helper.

This state is partial and interim:

- T16 moved only the writers that freed a test. About 187 other `os.Stderr` writes stay in the non-test files of `internal/core`.
- The `warn` parameter and the `*To` wrappers (for example `dispatchSignalsTo`) are interim. The target is one writer that the orchestrator owns and each cycle uses. Inbox item `core-one-diagnostics-writer` records the target and the steps.

### 5.5 A private GOCACHE and HOME for each test run

Wave 194: `TestDiskFloorOneHome_*` read the host go build cache (58 to 67 GB) and failed under load. The gates of cycles 2707, 2717 and 2720 stopped (`docs/plans/incident-retrospective-2026-11.md`, F2.20). The class is host state read by a test. A seeded large GOCACHE on the host must not change one test result.

The chosen design has two parts in `internal/testhost`:

- `IsolateHostState` runs first in `TestMain`. It points `GOCACHE` and `HOME` at a new temporary directory. It pins `GOMODCACHE` and `GOENV` to the host values, so `go` finds its modules and its config offline. It returns a restore function.
- `RequirePrivateHostState(t)` fails a test when `GOCACHE` or `HOME` is not the private path. The message names the test and each leaked path. A `TestHostStateGuard_` test in `cmd/evolve` and in `internal/cli/gccmd` calls it, so a package that loses its `TestMain` isolation turns red.

| Approach | Reads the host cache | Cost of one run | Catches a lost isolation | Score |
|---|---|---|---|---|
| A. Guard test only, no isolation | yes, the guard fails after the leak | none | yes | 4 / 10 |
| B. Private GOCACHE and HOME per test run, with a guard (chosen) | no | one cold `go build` for each test run that builds a binary | yes | 9 / 10 |
| C. Private GOCACHE and HOME per test, with `t.Setenv` | no | a cold build for each test; the test cannot be parallel | partly | 3 / 10 |
| D. A copy of the host cache for each run | no | a copy of 58 to 67 GB | no | 1 / 10 |

Why B wins: C makes each test serial (section 5.2), and D copies the host state that the incident was about. A does not remove the read, so a seeded cache still changes the run time.

Measured build time of B, on 2026-11-30 (MacBook, 10 cores): a cold `go build ./cmd/evolve` with an empty GOCACHE takes 11.5 s. The same build with a warm host cache takes 0.5 s. One full `go test -count=1 ./cmd/evolve` run takes 383 s with B. The floor, the same run on the base commit with the host cache, takes 337 s. B adds about 46 s to the slowest package of the floor. The two runs shared the host with other work, so the difference includes noise.

## 6. Helpers: one home for each helper

### 6.1 The kits

| Kit | Domain |
|---|---|
| `go/test/fixtures` | doubles of the `core` ports, the workspace builder, clocks, assertions, `StressN` |
| `internal/gittest` | git repositories, clones, bare remotes, git config without maintenance, and `FromTemplate` (one build for each test binary, one independent copy for each test) |
| `internal/tmuxtest` | real tmux servers and sessions |
| `internal/gotooltest` | the CPU limit of a nested `go` run (`Env`, `LimitProcess`) and one `go build` for each test binary (`Cache`) |
| `internal/fakeclitest` | the fake CLI binaries for the drivers |
| `internal/routingtest`, `internal/cliroute/cliroutetest` | routing tables and their fixtures |
| `internal/kerneltest` | the transition kernel fixture |
| `internal/testhost` | the decision to skip or fail when a host tool is absent |
| `pkg/acsassert` | the helpers of ACS predicates |

#### Repository templates

Many tests build the same starting repository. `gittest.FromTemplate(t, name, build)` builds it one time for each test binary. Each test gets its own copy.

1. `build` makes the commits, branches and tags on a `gittest.Fixture` work tree. It returns an error. A failure of `build` fails every caller.
2. The copy uses `os.CopyFS`. It starts no `git` process. On a repository of eight commits it took 15 to 25 ms. `git clone --local --shared` took 70 to 80 ms. `cp -cRp` took 40 to 50 ms. A build with `git` took 450 ms.
3. A copy shares nothing with the template. A commit, checkout or reset in a copy never reaches another copy.
4. A template holds regular files and directories only. It holds no linked worktree and no absolute path, because a copy lives at another path.
5. A test that needs a unique history keeps its own build.
6. A test binary calls `gittest.RemoveTemplates()` from `TestMain`, after `m.Run`. A binary that does not call it leaves its template in the temporary directory. The next binary removes the templates of processes that have exited.

#### Host credentials

A test calls `gittest.IsolateHostCredentials()` to clear the host git and GitHub credentials.

### 6.2 Where a new helper goes

1. Use the standard library first: `os.WriteFile`, `slices.Equal`, `slices.Contains`, `strings.Contains`, `strconv.Itoa`, `maps.Equal`.
2. Use a kit function when one exists. Read the kit before you write a helper.
3. A helper that one test file uses stays in that file.
4. When a second package needs the same helper, move it to the kit of its domain.
5. A helper with no kit domain goes to `go/test/fixtures`.

### 6.3 Names in a shared package

Many lanes add files to one package at the same time. A new top-level name in a test file is specific to the file, for example `campaignAbs`, not `absRoot`. Two equal names in one package break the build after both merges, and each pull request is green alone (research F4.6).

### 6.4 The duplicate ratchet

1. A scanner normalizes the body of each non-test function in each runtime test file.
2. It counts the extra copies of equal bodies.
3. `go/.test-dup-baseline` holds the count.
4. A structure test fails when the count is above the baseline.
5. A change that lowers the count must lower the baseline in the same commit.

The ratchet scans the runtime test files. Old cycle directories under `acs/` are history. The ratchet scans an `acs/` directory only when it is newer than the baseline date. It also scans a directory with a change that no commit holds yet.

The ratchet catches a copy in the predicate directory of a cycle at the TDD handoff, not at ship. No phase after TDD can change `go/acs/cycle<N>/`. The TDD handoff floor names each group of equal bodies with a site there. It sends the handoff back to TDD ([incident 2026-11-09](../incidents/2026-11-09-duplicate-ratchet-misses-staged-predicates.md)).

The TDD handoff floor and `evolve phase verify tdd` also run the test-audit check over `go/acs/cycle<N>/`. They call `core.TddTestAuditFailures`. It audits the packages that the Build floor audits, with the same rules and configuration. A finding names the rule and the test. It goes back to TDD ([incident 2026-11-22](../incidents/2026-11-22-the-tdd-floor-did-not-run-the-test-audit-ratchet.md)).

### 6.5 Predicate helpers

Each cycle wrote its own copy of the same predicate helpers: 597 copies (research F4.2). `pkg/acsassert` gets these helpers:

- the module directory, and its `testing.T` form `GoModuleDir`, which fails the test when no `go.mod` exists;
- a `go test` run with its JSON result, and a check that tests ran;
- the ID of a child process that has exited, `ExitedPID`;
- the tail of an output;
- the coverage of one function;
- a walk of the module.

`go/acs/README.md` §Predicate kit lists the helpers. The persona text of the phases that write predicates links to that list. A structure test fails when the list omits an exported function of the kit.

A test-audit finding in `go/acs/cycle<N>/` can first appear at the Build floor. Build may not edit that directory, so the finding goes back to TDD at once ([incident 2026-11-22](../incidents/2026-11-22-build-floor-finding-in-a-tdd-file-had-no-route-to-tdd.md)).

The TDD handoff floor names the replacement of each copy. A test helper of another package cannot be imported. If the copy wraps `acsassert.ModuleDir`, the floor says to call `acsassert.GoModuleDir`. If the body of the copy equals the body of a kit function, the floor says to call that function (for example `acsassert.ExitedPID`).

If the copy wraps only a `testing.T` function, the floor says to inline it or to call that function. Otherwise the floor says to write the statements in the test function and define no helper function. A renamed helper is still a copy. `acsassert.TestingForms` maps a kit function to its `testing.T` form. The floor reads it from the source of the package.

## 7. Wall time and scale

### 7.1 The model

`go test` runs packages at the same time. The wall time of a run is close to the build time plus the time of the poles (research F3.2). Thus the work on wall time goes to the poles. A pole holds most of its time in few tests (research F3.3).

### 7.2 The budget

| Item | Value |
|---|---|
| Wall budget of one package under `-race` | 180 s on CI |
| Warning | a package over its budget, in the latency report of each CI run |
| Hard limit | the `go test` timeout of the recipe, set to 20 minutes (plan T4) |

Status: in force. `make test-integration` passes `-timeout 20m` (the Make variable `TEST_TIMEOUT` overrides it). CI sets `TEST_JSON`, so the same run writes its `go test -json` stream. `testlatency --budget 180s` renders the packages over the budget at the top of the job summary. The step is advisory and never fails the job.

`--fail-over-budget` makes the command exit 1 for a later enforce step. On the loaded dev host, `cmd/evolve` (210 s to 230 s) is the one package over the budget.

The timeout is a stop for a hung run. The budget is the alarm for growth. On 2026-10-12, `internal/core` passed the 10-minute default timeout under local load (research F3.7).

### 7.3 The order of remedies for a pole

1. Make the test hermetic. A test that reads host state is slow in a way that grows (research F3.4).
2. Fix the production cost when the test shows one (research F3.5).
3. Add `t.Parallel` to independent slow tests (research F3.8).
4. Build a shared binary one time for each package, with `sync.Once` or in `TestMain`.
5. Replace a real wait with an injected clock or an event.
6. Move a slow black-box test set to a sibling package directory. It then runs as its own test binary, at the same time as the original package. List the sibling in `go/.cover-split` (§7.6).

Do not raise the budget to make a pole pass. A raise needs a record in the plan with the reason.

### 7.4 Fake time

`testing/synctest` removes real waits from tests that use timers. The module baseline is Go 1.23, and CI has a Go 1.23 lane. Thus this design does not use `synctest` yet. When the baseline reaches Go 1.25, it replaces remedy 5.

### 7.5 Change-scoped iteration

A lane can run the tests of the packages that its change touches and of their importers, through `changedpkgs.ImporterClosure`. This gives fast feedback inside a lane. It never replaces the floor. The full floor runs before each pull request, and CI runs the full suite.

### 7.6 Split test packages

Go counts the coverage of a package only in the test binary of that package. A test set that moves to a sibling package (remedy 6) therefore no longer counts for the package that it tests. On 2026-10-28, the move of the landing tests of `internal/phases/ship` cut its coverage from 99.0% to 94.1%.

The fix is a run with `-coverpkg` for the sibling, and one joined profile:

1. `go/.cover-split` lists each split: `./<split package> ./<package it tests>`. [internal-coversplit.md](packages/internal-coversplit.md) has the format.
2. `make test-integration` passes its packages to `cmd/coversplit`. The command prints one line for each `go test`. The first line is the main run. Each other line is the run of one split whose tested package is in the set.
3. The recipe starts each split run in the background, then runs the main run. Each run writes its own profile, its own `-json` stream and its own exit status.
4. The recipe appends the `-json` stream of each split run to `TEST_JSON`. When each run exits 0, `coversplit -merge` joins the profiles into `coverage.txt`. The ratchet and `ci classify` read each package of the stream as before.
5. The build floor of a lane uses the same plan (`scopedCoverProfile` in `internal/core`). Thus the floor, CI and `evolve cover changed` see the same coverage.

`TestEverySplitTestPackageHasItsCoverEntry` walks the module. It fails when a package tests an ancestor that it does not build on, and `go/.cover-split` does not list it. It also fails on a list line that names no split. The macOS job selects packages from `go/.darwin-set`. A split runs there when its tested package is in the set.

## 8. The lanes that write tests

### 8.1 Roles

| Role | Model | Work |
|---|---|---|
| Console | Opus | the design, the batches, the briefs, the reviews, the commit gate and the merge |
| Test lane | Sonnet | the test cases, the seams, the mutants and the floor |
| Small mechanical lane | Haiku | a rename, a move to a kit, a removal of comments |
| Simplifier | Haiku | the first review pass |
| Reviewers | Opus at medium effort | the Go review and the design review |

### 8.2 The brief of a test lane

A brief names the batch, the worktree and the scratch directory. It requires the case set (§3.2), the proof (§3.3) and the floor (§4.4). It also has these rules:

- new tests go in new files that end in `_backfill_<lane>_test.go`, or in the file of the behavior;
- each new top-level name is specific to its file (§6.3);
- production code changes only to add a seam (§5.3);
- the lane stages its work and does not commit;
- the lane keeps a progress file, so a restart on another model can continue.

### 8.3 The merge train

The console merges the pull requests of a batch one at a time. After each merge, it rebases the next branch and builds the package. A duplicate name then fails before the merge, not on `main`.

## 9. Guards

| Rule | Guard | State |
|---|---|---|
| A changed function is at 100% | `make cover-changed`, CI step | in force |
| A package keeps its floor | `make cover-strict`, CI step | in force; it becomes a judge (§4.3) |
| An export is named and executed | `make apicover-check`, CI step | in force |
| A judge needs a green run | the rename of `coverage.partial.txt` | plan T2 |
| A split test package keeps the coverage of its package | `TestEverySplitTestPackageHasItsCoverEntry` (§7.6) | in force |
| No new raw `git init` fixture | `internal/rawgitratchet` | in force |
| A test refuses error-text matching and sleep sync | `TestTreeRatchet` of `internal/testaudit`, run by the commit gate and the ship pack (`TreeReadingTests()`) | in force |
| A test pins the environment of a driver | `TestRunTmuxREPL_ArtifactDebounceHermeticUnderAmbientFleetEnv` | in force |
| No new duplicate helper | the duplicate ratchet (§6.4) | plan T5 |
| A package stays inside its budget | the latency report (§7.2) | plan T4 |
| Each mutex has a stress test | `TestEveryMutexHasStressTest` | in force |
| Code has no comments | the commit gate | in force |

## 10. Limits

- The budget is a CI number. A loaded host is slower. The local floor reports, and CI decides.
- The duplicate ratchet sees only equal bodies after normalization. Two helpers with the same intent and a different body pass it. The review still checks for them.
- A judge can only be as true as the instrumented run. The S1 meta-tests of 2026-09-14 still prove that a failed test fails the gate.
- Change-scoped iteration can miss a test that reads a file and not a Go import. The full floor covers this case.
