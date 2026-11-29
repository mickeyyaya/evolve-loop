# Build-floor host time: where the build gate time goes, and the cuts that remove it (research, 2026-11)

> The plan that uses this research: [cover-changed-gate-2026-10, section 10](../plans/cover-changed-gate-2026-10.md#10-m4-re-opened-2026-11-29-with-measured-evidence), where M4 is re-opened. The wider review: [architecture-quality-review-2026-11](architecture-quality-review-2026-11.md), finding F4.2 and the gaps of its section 4. This note has no ADR and no spec of its own. M4 is a condition of a plan on `main`, and the package notes of [internal-core](../architecture/packages/internal-core.md) describe the floor.
>
> The request: the inbox item `latency-wave-breach-from-wave-173` (runtime state: `.evolve/inbox/2026-11-28T14-58-22Z-latency-wave-breach-from-wave-173.json`). The audit that named the cause: cycle 2705, finding H1 (runtime state: `.evolve/runs/cycle-2705/audit-report.md:40`).

Date: 2026-11-29. Method: the console read the run artifacts of cycles 2606 to 2710 (waves 187 to 194) in the runtime checkout. It joined the build calls, the lock-wait signals and the retake signals into three raw files. It counted each number again with `jq` and `awk`, and it read the code at `origin/main` commit `905d4babf`. The raw files stay in the console scratchpad, outside git, so this note holds their tables.

**Evidence labels.** *Measured* is a count or a time that a command read from a run artifact. *Derived* is a number that a stated rule computes from measured timestamps. *Estimated* is a number that rests on an assumption, and the text names the assumption. *Runtime state* is a file of the runtime checkout that git does not hold. *Synthesis* is our own inference.

**Terms used throughout:**

- **Gate:** the host time after one build LLM call, up to the next call or the end of the build phase.
- **Floor pass:** one run of the build handoff floor on one tree. Stage A holds the static checks, and Stage B holds the test runs.
- **Cover run:** the `go test -tags integration -coverprofile` run of the changed packages for the cover-changed check.
- **Plain run:** the `go test` run of one changed package, with no tags, for the self-check.
- **Naming run:** the second coverage run, for the apicover naming check of the enforced packages.
- **Lock turn:** one acquire of the host verify lock by the floor.
- **Retake:** the second run of a red test run, under the integration-tier lock.
- **Gate share:** the host time less the lock wait, over the phase span time of a wave.

## Table of contents

1. [Local evidence](#1-local-evidence)
2. [Outside practice](#2-outside-practice)
3. [Adopt or reject](#3-adopt-or-reject)
4. [Refinements to adopt: the ranked cuts](#4-refinements-to-adopt-the-ranked-cuts)

## 1. Local evidence

### 1.1 The method and its limit

**F1.1** No run artifact records the time of one floor step. `signals.ndjson` holds the lock waits (`HOST_VERIFY_LOCK_WAIT`, with `wait_ms`) and the retake codes, but no step time.
*Implication:* the split of a gate into its steps is derived. Each number below carries its label.

**F1.2** A gate follows the rule of `gatesAfter` (`go/internal/lanetime/phases.go:53-63`). The console cut each gate at the start and the end of each lock wait. The gates match the latency check: wave 192 has 14 build gates with a median of 19m45s, as `evolve wave latency --wave 192` prints.
*Implication:* the derived split rests on the same gates as the check that alarms.

### 1.2 The parts of a build gate

**F1.3** The window holds 181 build gates in 80 cycles, with a total of 3420m33s and a median of 19m04s (measured, `gates.json`). 146 gates took two lock turns, 13 took one, and 22 took none. The 124 gates after the first call of a build dispatch hold 2354 minutes. The 57 later gates, after a repair or a new round, hold 1066 minutes (measured).

| Part of a gate | Gates | Total | Median | Share | Label |
|---|---|---|---|---|---|
| Lock wait of the floor (`build-floor`) | 159 | 898m52s | not computed | 26.3% | measured |
| Stage A before the first lock turn | 159 | 40m25s | 0m11s | 1.2% | derived |
| Between lock turn 1 and lock turn 2: the cover run, the plain runs and their retakes | 146 | 1766m10s | 12m57s | 51.6% | derived |
| After lock turn 2: the naming run, `go tool cover`, `apicover.Run` and the repo-contract pack | 146 | 452m00s | 2m10s | 13.2% | derived |
| Gates with one lock turn, outside the wait and Stage A | 13 | 235m27s | not computed | 6.9% | derived |
| Gates with no floor test run: a red Stage A, or no Go change | 22 | 27m36s | 1m11s | 0.8% | measured |
| All build gates | 181 | 3420m33s | 19m04s | 100% | measured |

The part between the lock turns also holds the `Check` and `cover-strict` reads and the tagged runs of added tests. The repo-contract pack has a cap of 120 s (`go/internal/core/repo_contract_floor.go:17,69`).
*Implication:* the test runs between the two lock turns hold half of the build gate time. The lock wait holds a quarter.

### 1.3 One package holds most of the test time

**F1.4** 39 of the 80 cycles change a file in `go/cmd/evolve/` (the `scope-delta.json` of each cycle). Their gates hold 1892 of the 2522 minutes of gate time outside the lock wait, a share of 75% (derived).

| Gates with two lock turns | Gates | Gate median | Lock-wait median | Median between the turns | Total between the turns |
|---|---|---|---|---|---|
| The cycle changed `go/cmd/evolve/*.go` | 84 | 22m39s | 2m22s | 14m31s | 1406m |
| The cycle did not change it | 62 | 17m46s | 4m23s | 2m14s | 360m |

*Implication:* `cmd/evolve` adds about 12m17s to the median time between the lock turns (derived). That time holds two test runs of the package: the cover run and the plain run.

**F1.5** In the build panes of the window, 83 runs of `./cmd/evolve` print a time (measured, `grep` over 185 final-pane files). 64 red runs have a mean of 389 s, 19 green runs have a mean of 58 s, and the maximum is 562 s. 42 files under `go/cmd/evolve/` carry the `integration` tag (`git grep`, 2026-11-29).
*Implication:* a full run of the package takes about 4 to 6 minutes on the loaded host (estimated). The basis is the mean of 314 s over all 83 runs. The short green runs are most likely `-run` subsets (synthesis).

### 1.4 The retakes

**F1.6** The window has 62 `BUILD_FLOOR_RETAKE_RED`, 0 `BUILD_FLOOR_RETAKE_GREEN`, 1 `BUILD_FLOOR_FLAKY_NEW_TEST` and 8 `BUILD_FLOOR_CONVERGING` signals (measured, `retake.tsv`). 32 of the 62 reds name `./cmd/evolve`, and 24 name an `acs/cycleNNNN` package.
*Implication:* in 8 waves, no retake turned a first red green. Each retake added time and changed no verdict.

**F1.7** 13 of the 32 reds of `./cmd/evolve` have a label with more than one package. Only the cover run uses such a label, because it joins its package list (`go/internal/core/build_floor_reviewer.go:322`). Each of the 11 cycles with such a red also has a red retake of `./cmd/evolve` alone, 13 against 13 (measured).
*Implication:* a red `./cmd/evolve` runs four times in one floor pass: the cover run, its retake, the plain run and its retake (derived).

**F1.8** The retake lock is `integration-tier.lock`, with a wait bound of 5 minutes (`go/internal/ciparity/tierscope.go:12-19`). The floor takes it with `flock.LockWithin` and emits no wait signal (`go/internal/core/build_floor_retake.go:109-125`).
*Implication:* the wait at the retake lock is not measured.

### 1.5 The lock wait by wave

**F1.9** The table counts the `HOST_VERIFY_LOCK_WAIT` signals of each source (measured, `events.tsv`). A wait that reaches its bound ends, and the run goes on unserialized (`go/internal/verifylock/verifylock.go:26,36-44`).

| Wave | Floor waits | Floor wait total | Floor timeouts | Audit waits (`acs-suite`) | Audit wait total |
|---|---|---|---|---|---|
| 187 | 4 | 0m00s | 0 | 1 | 0m00s |
| 188 | 70 | 237m18s | 3 | 24 | 71m43s |
| 189 | 57 | 181m41s | 3 | 24 | 60m25s |
| 190 | 14 | 0m00s | 0 | 2 | 0m00s |
| 191 | 10 | 0m00s | 0 | 5 | 0m00s |
| 192 | 28 | 33m41s | 0 | 8 | 7m12s |
| 193 | 68 | 243m26s | 4 | 37 | 127m12s |
| 194 | 59 | 213m26s | 6 | 24 | 80m59s |
| All | 310 | 909m34s | 16 (240 min) | 125 | 347m32s (5 timeouts) |

*Implication:* the waits grow with the live lanes, and a timeout adds 15 minutes to a run that then goes unserialized. A wait depends on the hold times of the other lanes, so a shorter hold shortens the queue (synthesis).

### 1.6 The gate share of the waves

**F1.10** `lanetime.Check` computes the gate share as the host time less the lock wait, over the phase span time (`go/internal/lanetime/check.go:137-142`). The host time of a phase is its span time less its model time (`go/internal/lanetime/phases.go:116-119`). The breach line prints the lock-wait share on its own (`check.go:141`).
*Implication:* a cut of the lock wait does not lower the gate share. It lowers the lane time.

**F1.11** The table gives the gate share of each wave on two measures (measured). The first column is the code on `main`: `evolve wave latency --wave N --json`, read-only, 2026-11-29. The second column is the read-only replay of the cycle 2705 audit with the round-3 code of that cycle (runtime state: `.evolve/runs/cycle-2705/audit-report.md:17-24`). The round-3 code also leaves the rebase wait of ship out of the share, and it is not on `main`.

| Wave | Cycles | Gate share, `main` | Lock-wait share, `main` | Gate share, round-3 replay | Host phase, round-3 replay |
|---|---|---|---|---|---|
| 187 | 2 | 41.5% | 0% | not replayed | not replayed |
| 188 | 20 | 48.7% | 9.4% | 37.6% | build |
| 189 | 20 | 67.8% | 7.5% | 39.3% | ship |
| 190 | 4 | 39.9% | 0% | 40.0% | build |
| 191 | 3 | 40.6% | 0% | 40.7% | build |
| 192 | 5 | 46.5% | 4.5% | 41.9% | build |
| 193 | 20 | 59.8% | 9.9% | left out (main CI red halt) | none |
| 194 | 23 | 49.4% | 11.4% | 40.9% (closed at the audit time) | build |

The item quotes the `main` value of wave 192: "host gate share 46.5% (lock wait 4.5%), above the ceiling of 25.0%". The ceiling is the policy key `wave_latency.max_gate_share`, with a default of 0.25 (`go/internal/policy/wave_latency.go:16-22`).
*Implication:* "about 40%" is the round-3 measure. On `main`, the waves breach by more.

**F1.12** Over the window on `main`, the phase span is 14741 minutes and the gate share is 55.1% (measured, `evolve wave latency --cycles 2606-2710 --json`). Host time less lock wait is 27.9% of the span in ship, 17.5% in build and 9.4% in audit. The lock wait is 8.6% of the span.
*Implication:* on `main`, ship alone is above the ceiling of 25%. With no build host time at all, the share is still about 49% (derived: 5552 of 11253 minutes).

### 1.7 What the code does

**F1.13** `BuildHandoffFloor.Failures` runs Stage A, and it runs Stage B only when Stage A is green (`go/internal/core/build_handoff_floor.go:40-51`). In production, Stage A is `productionStaticFloorChecks`, with golangci-lint on the changed packages (`go/cmd/evolve/cmd_cycle_config.go:45-52`). Stage B is `SuiteBuildFloorChecks`, then the repo-contract pack (`cmd_cycle_config.go:54-57`).
*Implication:* each test run of the floor is in Stage B. Stage A, lint included, holds 1.2% of the gate time (F1.3).

**F1.14** `SuiteBuildFloorChecks` runs `coverChangedFailures`, then `changedPackageFloorChecks` (`go/internal/core/build_floor_reviewer.go:49-54`). The table gives the package set, the tags and the lock of each `go test` run of one floor pass.

| Run | Packages | Tags | Lock and CPU share | Source |
|---|---|---|---|---|
| Cover run | The changed Go packages. An env-exclusive package stays, with its own tag. `/acs/` and `testdata` packages, and packages with no file under the tags, are left out. | `integration`, plus the env-exclusive tag | verify lock, holder share | `cover_changed_floor.go:25-31,212-227`; `covchanged/workspace.go:16`; `ciparity/tierscope.go:21-37` |
| Plain run | The self-check set: the changed Go packages and the data-file packages, less the env-exclusive and `/acs/` packages and the packages with no Go file. The enforced packages go to the naming run instead. | none | no lock, lane share | `build_floor_retake.go:28-32,63-65`; `phase_bindings_selfcheck.go:92-94,167-185`; `build_floor_reviewer.go:131-150,213-249` |
| Naming run | The packages of the self-check set that `.apicover-enforce` lists | none | verify lock, holder share | `build_floor_reviewer.go:138-152,251-285,301-304`; `floor_lists_base.go:64-70` |
| Tagged run of an added test | The packages of a test file that the cycle added under a tag | the tags of the file | no lock, lane share | `build_floor_reviewer.go:174-191` |

The file paths of the last column are under `go/internal/core/` unless the cell names a package.
*Implication:* each run covers the changed packages only. The cover run and the plain run hold almost the same packages.

**F1.15** In a green floor pass, each changed package that is not env-exclusive runs twice. A plain package runs in the cover run and again in `runBuildSelfCheck` (`build_floor_reviewer.go:148-150`). An enforced package runs in the cover run and again in the naming run. The floor says so in its message: "coverage run doubles as their selfcheck" (`build_floor_reviewer.go:266`).
*Implication:* this is the condition that M4 names ([cover-changed-gate-2026-10](../plans/cover-changed-gate-2026-10.md#8-shadow-to-enforce-in-the-loop-floor), section 8).

**F1.16** No Go file under `go/` has a `//go:build !integration` line, and 277 files carry the `integration` tag (`git grep -P`, 2026-11-29). So for a package in both runs, the cover run holds each test of the plain run. One tagged file declares a `TestMain`: `go/internal/proctree/list_integration_test.go:19`.
*Implication:* the plain run adds no test to the cover run. It differs only in setup: the tagged `TestMain` of `proctree`, the coverage counters and the CPU share (synthesis).

**F1.17** The naming run makes a profile with no tags (`build_floor_reviewer.go:302`). CI makes its apicover profile with `-tags integration` (`go/Makefile:294`). `apicover-check` reads the profile of the integration run (`go/Makefile:297`; `.github/workflows/go.yml:52,130`).
*Implication:* a naming check on the profile of the cover run matches CI better than the naming run of today.

**F1.18** The cover run and the naming run both call `firstCoverPass`. It is the only floor acquire with `Source: "build-floor"`, and it gives the holder the host share (`build_floor_reviewer.go:329-338`).
*Implication:* the naming run costs a second queue turn as well as a second test run.

**F1.19** On a plumbing fault of the cover run, `coverChangedFailures` runs the plain loop through `unitRunFailures` (`go/internal/core/cover_changed_floor.go:88-90,97-107`). `changedPackageFloorChecks` then runs the same loop again.
*Implication:* on this path, each package runs plain twice.

**F1.20** Each floor argv has `-count=1` (`phase_bindings_selfcheck.go:93,97`; `build_floor_reviewer.go:296`). `TestFloorGoTestRunners_BuildTheirArgvFromTheBudgetedBuilders` pins that each floor runner builds its argv with the budgeted builder (`go/internal/guards/gotest_budget_test.go:64-74`). All floor runs share one budget of 20 minutes, and the lock hold and the lock wait are separate budgets (`docs/architecture/packages/internal-core.md:264-275`).
*Implication:* the Go test cache never serves a floor run. A reuse must come from the floor itself.

**F1.21** The self-check receipt binds a tree digest (`go/internal/core/builder_selfcheck_receipt.go:39-57`). Only `beforeClose` skips the floor on a green receipt (`go/internal/core/builder_selfcheck.go:80-84`). The gate `Review` runs the whole floor each time (`build_handoff_floor.go:69-74`).
*Implication:* the receipt is a file, not a host run. A gate that trusts it trusts a claim over a measure (synthesis).

**F1.22** `go/internal/core` has no `testverdict` import (`git grep`, 2026-11-29). The verdict store runs at shadow in ship only (`go/internal/phases/ship/scanshadow.go`; [wave-latency-2026-10](../plans/wave-latency-2026-10.md), W5, line 151). Its design says that "a tagged run is never cacheable" (wave-latency-2026-10, D6, line 80).
*Implication:* the store cannot carry the result of the cover run to the self-check, because the cover run is tagged.

**F1.23** No CI workflow runs the untagged suite of `go/`. The test step of record is `make test-integration` (`.github/workflows/go.yml:52`; `.github/workflows/macos-weekly.yml:42`). The only untagged `go test` of `go/` in CI runs the tests that read docs, as `evolve ci docs-tests` selects them (`.github/workflows/required.yml:255-257`).
*Implication:* the plain run of the floor predicts no CI job, except those doc tests. The cover run is the run that CI repeats.

**F1.24** The floor files are on the protected surface: `build_floor_reviewer.go` and `cover_changed_floor.go` (`go/internal/guards/integrity_surface.go:109,114`).
*Implication:* a lane cannot make a floor cut. The console owns each cut.

### 1.8 The owner plans

| Plan | Part | State | Source |
|---|---|---|---|
| [cover-changed-gate-2026-10](../plans/cover-changed-gate-2026-10.md) | M4: one run feeds the self-check, the naming check and `Check` | dropped by the operator on 2026-11-22; re-opened in its section 10 | section 8 and the delivery status |
| [wave-latency-2026-10](../plans/wave-latency-2026-10.md) | D6 and W5: the floor writes its verdicts to `internal/testverdict` | built at shadow in ship only (F1.22) | lines 80 and 151 |
| [gate-ship-retry-waste-2026-11](../plans/gate-ship-retry-waste-2026-11.md) | S6, the two-stage floor; open question 2, the build cache against `-count=1` | S6 done on 2026-11-17; the question is open | lines 164 and 153 |
| [ci-wall-time-2026-10](../plans/ci-wall-time-2026-10.md) | C4, the serial chain of `cmd/evolve` | done | line 510 |
| [latency-gates-2026-10](../plans/latency-gates-2026-10.md) | T6, the check that alarms | done | line 150 |
| [verify-lock-holder-budget-2026-11](../plans/verify-lock-holder-budget-2026-11.md) | the CPU share of the lock holder | built (dossier F3.5); the wait bound is a non-goal | its section 3 |
| [wave-stall-detection-and-verification-capacity-2026-11](../plans/wave-stall-detection-and-verification-capacity-2026-11.md) | D3, the lock wait as an input of the window; D6, a capacity check | proposed | lines 107 and 110 |

## 2. Outside practice

The question is one repeated run inside a local floor, so the survey has one source.

**P2.1** The Go documentation gives three rules of the test cache ([cmd/go, Test packages](https://pkg.go.dev/cmd/go#hdr-Test_packages), acc. 2026-11-29):

- "In package list mode only, go test caches successful package test results to avoid unnecessary repeated running of tests."
- "Tests that open files within the package's module or that consult environment variables only match future runs in which the files and environment variables are unchanged."
- "The idiomatic way to disable test caching explicitly is to use -count=1."

*Implication:* the house rule of `-count=1` exists because tests read files outside the module `go/` (F1.20). The Go cache cannot help the floor, so the reuse must be one run that feeds each check (synthesis).

## 3. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| One test run of each package feeds each check of a floor pass | adopt (M4) | F1.15, F1.16, F1.17 |
| A timed signal for each floor step | adopt, first | No artifact times a step (F1.1). |
| The Go test cache for floor runs | reject | The floor forces `-count=1` (F1.20, P2.1). |
| The verdict store for the result of the cover run | reject for M4 | The store refuses a tagged run (F1.22). |
| A retake of the failed tests only | defer, as R3 | 0 of 62 retakes turned green (F1.6). |
| A gate that trusts a green receipt | reject | The receipt is a claim, not a host run (F1.21). |

## 4. Refinements to adopt: the ranked cuts

The base is 3420 minutes of build gate time in 8 waves (F1.3). Each time saved is an estimate for the same window. The floor files are on the protected surface, so the console owns each cut (F1.24).

| Rank | Cut | Time saved in the window (estimated) | Risk to the guarantees | Code | Owner |
|---|---|---|---|---|---|
| R0 | A timed signal for each floor step: step, packages and wall time (proposed code `BUILD_FLOOR_STEP_TIMED`) | none; it turns the derived split of F1.1 into a measure | none | `build_floor_reviewer.go`, `cover_changed_floor.go`, `go/internal/signalcenter` | console |
| R1 | No plain run for a package that a green cover run holds (M4, part 1) | 280 to 500 min (8-15%): 71 to 84 gates of `cmd/evolve` at 4 to 6 min (F1.4, F1.5, F1.7) | low: the cover run holds each plain test (F1.16) | `build_floor_reviewer.go:127-158`; `cover_changed_floor.go:69-95` | console, [M4](../plans/cover-changed-gate-2026-10.md#10-m4-re-opened-2026-11-29-with-measured-evidence) |
| R2 | The naming check reads the profile of the cover run, with no naming run and no second lock turn (M4, part 2) | 160 to 450 min (5-13%), and one queue turn less in 146 gates (F1.3, F1.18) | low to moderate: the profile is the one that CI reads (F1.17) | `build_floor_reviewer.go:251-285,301-319` | console, M4 |
| R3 | A retake of the failed tests only, and one full confirm run when the subset is green | 130 to 260 min (4-8%): 32 retakes of `cmd/evolve` at 4 to 8 min (F1.6) | low to moderate: a test that fails only in the full order passes a subset; the confirm run closes that gap | `build_floor_retake.go:67-107`; `build_floor_reviewer.go:376-387` | console |
| R4 | A reuse of a green untagged verdict across the rounds of one build phase, through `internal/testverdict` | 320 to 530 min (9-15%): 30-50% of the 1066 min of the later gates (F1.3) | medium: the key must cover the files that tests read through `..` | `go/internal/testverdict`, `go/internal/core` | [wave-latency-2026-10](../plans/wave-latency-2026-10.md), D6 and W5 |
| R5 | Not recommended: the gate skips the floor on a green receipt | at most 340 min | high (F1.21) | `build_handoff_floor.go:69-74` | none |

The method of the estimates:

- R1 takes 4 to 6 minutes for one plain run of `./cmd/evolve` (F1.5). A red cover run keeps its plain run, so up to 13 of the 84 gates save nothing (F1.7).
- R2 can save at most the whole part after lock turn 2, 452 minutes. The repo-contract pack stays, and at its cap of 120 s it takes up to 292 minutes, so the low end is 160 minutes.
- R3, R4 and R5 come from the first attribution of the console. Nobody measured them again.

### The effect on the gate share

The rule of the projection: a cut of S minutes removes S from the host time and from the span (F1.10). The table applies the share of S in the span of the window to each row (derived from estimates).

| Measure | Before (measured) | After M4: R1 and R2, 440 to 950 min | After R1 to R3, 570 to 1210 min |
|---|---|---|---|
| `main`, the window (F1.12) | 55.1% | 52-54% | 51-53% |
| `main`, wave 192 (F1.11) | 46.5% | 43-45% | 42-44% |
| Round-3 replay, wave 194 (F1.11) | 40.9% | 37-39% | 36-38% |

No build-floor cut reaches the ceiling of 25%. The first attribution of the console gave 30-33% for R1 to R3. That figure does not come back from the measured span, so this note does not use it.

### The gaps that stay open

| Gap | Facts | Owner |
|---|---|---|
| The lock wait | It is 26.3% of the build gate time (F1.3) and 8.6% of the span (F1.12). It is outside the gate share (F1.10), so it adds lane time and not the breach. 16 floor waits reached the bound of 15 minutes, 240 minutes in all, and each run then went on unserialized (F1.9). M4 halves the floor lock turns in 146 gates, and nobody measured the effect on the queue. | The [verify-lock-holder-budget plan](../plans/verify-lock-holder-budget-2026-11.md) built the CPU share of the holder, and its section 3 names the wait bound a non-goal. The [stall plan](../plans/wave-stall-detection-and-verification-capacity-2026-11.md) owns the lock wait as an input of the window (D3) and a capacity check (D6). No plan changes the bound of 15 minutes that fails open. |
| The host time of ship | On `main`, ship alone holds 27.9% of the span (F1.12). The round-3 code of cycle 2705 leaves the rebase wait out, and that code is not on `main`. | none on `main`. Cycle 2705 built the rebase change, and its audit failed on H1. |
| The host time of audit | It is 9.4% of the span. The 125 audit lock waits took 347m32s (F1.9). | none |
| A red floor pass | The first version of M4 keeps the four runs of a red package (F1.7). | R3 |
