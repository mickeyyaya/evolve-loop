# Plan: tests and gates that keep the latency fixes in place

- **Status:** partly built, 2026-11-18 (6 of 7 components on main; T5 is not started). Earlier status: proposed, 2026-10-20. Each component of §6 has an inbox item since 2026-10-27.
- **Research:** [latency-gates-2026-10](../research/latency-gates-2026-10.md). **Decision:** [ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md).
- **Related:** [wave-latency-2026-10](wave-latency-2026-10.md), [ci-wall-time-2026-10](ci-wall-time-2026-10.md).

## Table of contents

- [1. The problem](#1-the-problem)
- [2. Candidate designs](#2-candidate-designs)
- [3. The test plan for each fix](#3-the-test-plan-for-each-fix)
- [4. The measured gates](#4-the-measured-gates)
- [5. Decisions](#5-decisions)
- [6. Components and order](#6-components-and-order)
- [7. Limits](#7-limits)

## 1. The problem

Seven fixes cut the CI wall time from a median of 80 minutes to 22.4 minutes and raise the width of a wave (research §2). Nothing stops a later change from undoing one of them. A wall-time check on a CI runner cannot block a merge, because the runner noise is too large (G4). The plan needs a check that does not flake and still catches the regression.

## 2. Candidate designs

Each criterion scores 1 (poor) to 5 (good).

| Design | Catches a regression | Never flakes | Cost to run | Total |
|---|---|---|---|---|
| A. A wall-time budget on each CI run, as a hard fail | 3 | 1 | 5 | 9 |
| B. Behavior invariants and a seeded simulation as hard gates; measured trends as soft gates | 5 | 5 | 4 | **14** |
| C. Trends only: change-point detection on main, no hard gate | 3 | 5 | 4 | 12 |
| D. Dedicated quiet runners for exact wall-time benchmarks | 4 | 3 | 1 | 8 |

B wins. A fails on runner noise (G4). C finds a regression only after it lands, while B blocks the regressions that a test can prove. D needs hardware that the project does not have. [ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md) records the choice.

## 3. The test plan for each fix

Each hard gate tests behavior or counts work. A hard gate never reads the wall clock (G7, G8).

| Fix | Hard gate (blocks the merge) | What it proves |
|---|---|---|
| #988 CI concurrency | A test parses `required.yml` and `go.yml` and evaluates the concurrency expression for `pull_request`, `push` and `workflow_dispatch`. A PR run gets a group for its PR number and `cancel-in-progress: true`. A push gets the group of its ref and `false`. A dispatch gets a group for its run. An inbox-only diff takes the light route. | a stale PR run is cancelled, and a running main run is never cancelled |
| #990 the identity carry | `make test` fails on any path that a test leaves in the tree (the tree-walk check). A test proves that a byte-identical rebase with green gates keeps its audit | a rebase does not start a new audit |
| #991 pool resupply | The wave simulation of §3.1: no slot is idle while an admissible todo waits, after each event | the pool takes work that arrives after the start |
| W1 admission | A property test over seeded random lane sets. Two running lanes never share an edited package. At `enforce`, a core lane does not hold a candidate with no shared edit. At `shadow`, the admitted set equals the old rule. | the width gain, and the safety rule |
| W5 verdict store | Count the packages that the ship runs: 0 at `enforce` for an unchanged key, all at `shadow`; a FAIL is never reused | the ship does not test again what the floor tested |
| W4 build order | Fixture tests of the chain: headroom moves a family to the tail, and a shorter lane time to a PASS goes first | the faster family leads while it has quota |
| C2 macOS scope | The drift guard: a darwin-tagged file in a package outside the set fails the test | the macOS job stays small |

### 3.1 The wave simulation

The simulation drives the real `fleet.RunPool` and the real admission with no clock (F3.4, G8):

- The test seeds a generator. The generator gives each todo a lane time from the distribution of waves 130 to 133, and some todos arrive after the start.
- A fake `LaunchFn` ends each lane when the test sends on its channel. The test sends in the order of the virtual lane times, so the event order is the clock. No goroutine sleeps.
- Arrivals reach the pool through `Resupply`. The pool calls it when a lane exits, not on a kick.
- The test checks the invariants after each settle terminal event (`PoolLaunched`, `PoolBackfilled` and `PoolIdle`). It does not check at `PoolExited`, because `settle` emits `PoolExited` before the fill and the resupply (`go/internal/fleet/pool.go:132-138`).
  - No slot is idle while an admissible todo waits. A todo is admissible when its files are disjoint from the claimed set. `Prepare` always succeeds in the simulation.
  - The live count never passes the target.
- The bound on the virtual length of the wave (Cmax) is the bound of Graham for greedy list scheduling: Cmax ≤ Σp/m + (1 − 1/m)·pmax. Here p is a lane time and m is the target.
  - The bound holds for a pool that never idles, has no holds, and has all work at time 0.
  - The test asserts the bound only on seeds with no file conflicts and with `Window` nil. For arrivals, it adds the latest arrival time: Cmax ≤ r_max + Σp/m + pmax.
  - On seeds with conflicts, the test asserts the invariants and Cmax ≤ Σp.
- A failure prints the seed, so the run replays exactly.

The test runs 200 seeds in less than 2 seconds. Go 1.23 has no synctest, so the event order replaces the clock (F3.5).

## 4. The measured gates

These gates watch a trend and file an item. They never block a merge (G4, G12).

| Measure | Source | Breach rule |
|---|---|---|
| CI run time for each job and OS | the jobs API (research method) | see §4.1 |
| CI queue time for each job | `started_at` minus `created_at` | p90 over 7 days above 2 minutes |
| Package wall time in CI | `test-integration.json` (C0), read by `cmd/testlatency` | a package above min(2 × its class ceiling, `TEST_TIMEOUT`), or above its recorded ratchet (§4.2) |
| Wave width and gate share | `evolve wave latency` (W0) at each boundary | see §4.3 |

### 4.1 The rule for CI times

- One point for each main run of each job and OS. Superseded and cancelled runs are left out.
- The tested window is the last 10 main runs, the minimum of G3. The baseline is the 30 good main runs before the window, at most 28 days old. The baseline never includes a tested run (G6).
- The gate turns on when the baseline has 10 points and the window has 10 runs.
- A breach needs two facts together (G5):
  - the median of the window is more than 15% above the baseline median;
  - the increase is more than 60 seconds for the ubuntu job and more than 90 seconds for the macOS job.
- A one-sided exact Mann-Whitney U test with a tie correction of the window against the baseline must give p < 0.01. The smallest exact p is about 1.2e-9 for 10 runs against 30, and 5.4e-6 for the 10-against-10 minimum, so the level is reachable. The sample size is fixed, and there is no rerun (G3).
- Two breaches in a row mean two disjoint windows. A rolling window shares runs, so it cannot give two independent breaches. The two windows file one inbox item for that measure. The item closes when the series recovers.

### 4.2 The duration ratchet for test packages

- Each package has a size class like Bazel's (G10): small 60 s, medium 300 s, large 600 s.
- The Makefile sets `TEST_TIMEOUT ?= 20m` for each package (`go/Makefile:116`). The project uses 600 s for the large class, not the 900 s of Bazel (G10). Twice the ceiling is 1200 s, which equals `TEST_TIMEOUT`. A ceiling of 900 s can never trigger.
- `go/.test-latency.json` records the class and the p90 of each package, in the pattern of `sizeratchet` (F3.2).
- CI fails only when a package runs more than min(2 × the class ceiling, `TEST_TIMEOUT`). That headroom is too large for runner noise to reach.
- T4 reuses `addedtests.PackageWallBudget` and the flags `--fail-over-budget` and `--package-budget` (F3.1). It adds only the class and the ratchet file.
- A package above its recorded p90 by 50% and by more than 30 seconds gets a warning in the job summary.
- `testlatency tighten` lowers a recorded value once a week from main. Only a reviewed diff raises one.

### 4.3 The wave gate

- `evolve wave latency --check` (pending W0, PR #997) runs at each boundary and reads the bounds from policy.
- T6 adds the gate share and a flag for a brake or a quota pause to `wavemeasure.Facts` (F3.3).
- A wave breaches when the ready supply stays at or above the target and the average live lanes is below 3.2 of 4. It also breaches when the host gate share is above 25%.
- A wave is left out when one of these sources shows a pause or a brake:
  - the signal `ORCHESTRATOR_QUOTA_PAUSED` (`go/internal/core/signal_cycle.go:14`);
  - the `stop_reason` of the loop (`go/cmd/evolve/cmd_loop_outcome.go:27`);
  - the operator brake (`go/cmd/evolve/cmd_loop_stop.go`).
- Two breaching waves in a row emit `LATENCY_BUDGET_EXCEEDED` (WARN) and file one item.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Every fix gets a hard gate that tests behavior or counts work, never the wall clock. | G4, G7, G8 | A wall-time hard gate: G4. |
| D2 | A seeded wave simulation over the real pool and admission is a hard gate. | G8, G9, F3.4 | A live-wave check only: it finds the regression after it lands. |
| D3 | CI times, package times and wave measures are soft gates with a relative and an absolute threshold and two breaches in a row. | G1, G5, G12 | One threshold: G5. One slow run: G12. |
| D4 | The package gate fails CI only above min(2 × the class ceiling, `TEST_TIMEOUT`), and warns below that. The large class is 600 s. | G10, F3.1 | A tight per-package budget: runner noise fails it. |
| D5 | Every soft breach files one item for each measure, and the item closes on recovery. | G12 | An alert in a log only: no one acts on it. |

## 6. Components and order

| # | Component | Home | Route | Inbox item |
|---|---|---|---|---|
| T1 | The workflow tests of #988 | `go/internal/repocontract` or a new `ciworkflow` test | lane | `latency-gates-t1-ci-concurrency-tests` |
| T2 | The wave simulation of §3.1 | `go/internal/fleet`, `go/internal/orchestrator` tests | lane | `latency-gates-t2-wave-simulation` |
| T3 | The W1 property test, the W5 count test, the W4 fixtures | with each PR's package | the PR owner | `latency-gates-t3-wave-fix-proofs` |
| T4 | The duration ratchet: `go/.test-latency.json`, the class and `tighten` on the existing flags, and the CI step | `go/cmd/testlatency`, `.github/workflows/go.yml` | console | `latency-gates-t4-duration-ratchet` |
| T5 | `evolve ci latency check`: the CI trend gate of §4.1, run at each boundary, files items | `go/cmd/evolve`, a new `internal/citrend` | lane | `latency-gates-t5-ci-trend-gate` |
| T6 | `evolve wave latency --check` and `LATENCY_BUDGET_EXCEEDED` (§4.3), after W0 | `go/internal/wavemeasure`, `go/internal/lanetime`, `go/cmd/evolve` | console | `latency-gates-t6-wave-latency-check` |
| T7 | The boundary runs T5 and T6 | `evolve wave next` steps | console | `latency-gates-t7-boundary-runs-checks` |

T1, T2 and T3 come first, because they protect the fixes that are already live. T5 and T6 both change `go/cmd/evolve`, so T6 starts after T5 merges.

The plan audit of 2026-10-27 filed one inbox item for each component, and each item is `lane`. T4, T6 and T7 touch no gate file, so admission decides. The test of T1 extends `go/internal/ciparity`, which holds the workflow tests now. The W1 property test of T3 is on `main` (`go/internal/admission/optimistic_test.go`). The T3 item checks the W5 and W4 proofs.

## 7. Limits

- A soft gate finds a regression only after it lands on main. The hard gates cover only what a test can prove.
- The simulation uses the distribution of four waves. A new kind of work can change the distribution, so the bound can need a new baseline.
- The CI rule needs 10 baseline points and 10 tested runs before it turns on.

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| T1 workflow tests of #988 | done | cycle commit [`c9a7ef4`](https://github.com/mickeyyaya/evolve-loop/commit/c9a7ef419e00a8428c534b2644969bc454d13669) | none (consumed) |
| T2 wave simulation | done | cycle commit [`129ccc7`](https://github.com/mickeyyaya/evolve-loop/commit/129ccc740eee0f8231146869d2915c705208e64b); `go/internal/fleet/pool_simulation_test.go` | none (consumed) |
| T3 W1, W5, W4 proofs | done | cycle commit [`0276608`](https://github.com/mickeyyaya/evolve-loop/commit/02766082270aaf5e98ac01231b04691a27bfa54f) | none (consumed) |
| T4 duration ratchet | done | cycle commit [`083a556`](https://github.com/mickeyyaya/evolve-loop/commit/083a5565ebb8e307d0191d9a1b0a3b6d895398d4); `go/.test-latency.json` | none (consumed) |
| T5 `evolve ci latency check` | not started | No `go/internal/citrend`, and `evolve ci` has no `latency` verb | none: draft `latency-gates-t5-ci-trend-gate` |
| T6 `evolve wave latency --check` | done | cycle commit [`47a3702`](https://github.com/mickeyyaya/evolve-loop/commit/47a370296fdd76708ea85514bae717ac0432ac44); `go/cmd/evolve/cmd_wave_latency_check.go` | none (consumed) |
| T7 boundary runs T5 and T6 | partial | cycle commit [`c33a0ee`](https://github.com/mickeyyaya/evolve-loop/commit/c33a0ee552aebe2ec3dfe72f4307ae363b00a4ee); `go/cmd/evolve/cmd_boundary.go:237-238`. The T5 step calls a verb that does not exist | `boundary-step-ci-latency-check-calls-a-missing-verb` |

T5 is the one missing part. The boundary step for it is advisory, so it prints a WARN and the boundary goes on. T5 has no open inbox item, and its item is not in the consumed folder. A draft is written. It is unverified here if the T4 ratchet runs in CI.

## Addendum 2026-11-29: the host gate share breach after the scope fix

Item `latency-wave-breach-from-wave-161-ac-1-console` has one acceptance line: `evolve wave latency --check` reports the newest wave ok or left out. This addendum settles what that line means as a build task. It does not change the text above.

### Findings

**F8.1** The serial-scope cause is fixed. `runScopes` starts one goroutine for each predicate scope, bounded by `l.slots` (`go/internal/acssuite/golane.go:101-112`). The test `go/internal/acssuite/acssuite_scope_concurrency_test.go` landed in commit `6a3ef65ca` on 2026-11-21. The wave 158 and 159 console items ask for this change, so they are already built.
*Implication:* a golane change cannot meet AC 1 again.

**F8.2** The breach continued after the fix. Command `evolve wave latency --check` on 2026-11-29 reports waves 186 to 192 in breach with a host gate share of 57.9%, 41.5%, 48.7%, 67.8%, 40.0%, 40.7% and 46.5%. The ceiling is 25% (`go/internal/policy/wave_latency.go:16-22`).
*Implication:* the host time has more than one source.

**F8.3** The gate share is every non-model second, not only gates. `Host` is phase time minus model time (`go/internal/lanetime/phases.go:117-118`). `Check` divides host minus lock wait by the lane span (`go/internal/lanetime/check.go:138-140`). The ship phase has no model call, so all of its time counts as host.

Measured with `evolve wave latency --wave 184` on 2026-11-29: ship 4h14m of 26h34m (16%), build host 6h04m (23%), audit host 3h35m (13%). Wave 183: ship 14h31m (25%).
*Implication:* ship alone uses most of the 25% ceiling in some waves. No gate speed-up can bring those waves under it.

**F8.4** The audit gate stays long. The audit gate median is 10m22s in wave 184 and 13m11s in wave 187. The build gate median is 12m12s in wave 184 and 6m36s in wave 187. The build floor checks run from `DefaultBuildFloorChecks` (`go/internal/core/build_floor_reviewer.go:28-33`).

**F8.5** The family is an ignored alert. Eight breach items sit in the inbox (`git ls-tree origin/main .evolve/inbox`), and the plan `wave-stall-detection-and-verification-capacity-2026-11.md` already holds the one-alert design as component C6 (line 126). `.evolve/policy.json` has no `wave_latency` key, so the defaults apply.

**F8.6** Outside practice agrees. Datadog advises to rank CI jobs by exclusive time on the critical path. A cut below a parallel job gains nothing ([Datadog CI guide](https://docs.datadoghq.com/continuous_integration/guides/identify_highest_impact_jobs_with_critical_path/), read 2026-11-29). GitLab warns that a local optimization can move the bottleneck ([GitLab pipeline efficiency](https://docs.gitlab.com/ci/pipelines/pipeline_efficiency/), read 2026-11-29).
*Implication:* name the largest source in each breach before you cut one gate.

### Candidate designs

Each criterion scores 1 (poor) to 5 (good).

| Design | Gain | Risk | Change | Total |
|---|---|---|---|---|
| H1. Change `golane.go` again, as the item says | 1 | 4 | 4 | 9 |
| H2. Raise `wave_latency.max_gate_share` in policy | 2 | 1 | 5 | 8 |
| H3. Split the metric: report ship host time and gate host time apart, and name the largest source in each breach | 4 | 4 | 4 | **12** |
| H4. H3, then cut the largest measured source (audit suite and build floor) one at a time | 5 | 3 | 2 | 10 |

H1 is rejected by F8.1 and F8.2. H2 loosens a gate to pass the check, and a policy bound change needs the operator. H4 is the end state, but it needs the split of H3 to pick its target. H3 is chosen as the first step.

It changes the report only, so its risk is low, and it gives H4 a measured target. H2 stays an operator decision after H3 data. The ceiling counts ship time as host time, and the operator decides if that is the intended meaning.

### Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D6 | AC 1 is not a build acceptance test. It is a post-wave check, run after the next closed wave. | F8.2 | A test on live data: no test can prove it. |
| D7 | Supersede this item, and the wave 158 and 159 console items, with the components below. | F8.1 | Build golane again: it is built. |
| D8 | The one-alert part is component C6 of the stall plan. Do not build it here. | F8.5 | A second alert design. |
| D9 | The 25% ceiling is not changed in a build. | F8.3 | H2. |

### Components

| Id | Change | Home | Red tests | Acceptance |
|---|---|---|---|---|
| L1 | `Check` returns the host time of each phase and its share. A breach reason names the largest phase. | `go/internal/lanetime/check.go`, `go/internal/lanetime/phases.go` | `TestCheck_BreachReasonNamesTheLargestHostPhase`, `TestCheck_ShipHostTimeIsReportedApartFromGates` | A fixture of wave 184 gives a reason that names build, with ship at 16%. The ok and left-out verdicts do not change. |
| L2 | `evolve wave latency --check` prints the split. | `go/cmd/evolve/cmd_wave_latency_check.go` | `TestWaveLatencyCheck_PrintsTheHostSplit` | The output has one line for each phase and the existing exit codes stay. |
| L3 | A report of the longest audit gate, by predicate scope, written to the run directory. | `go/internal/acssuite` | `TestRunGoTest_RecordsTheWallTimeOfEachScope` | The record lists each scope with its seconds, in scope-list order. |
| L4 | After one wave of L1 to L3 data, file one item for the largest source. | inbox | none | The item cites the measured split. |

L1 and L2 change no protected path, so a lane can build them. L3 touches `go/internal/acssuite`, and `golane.go` is protected, so the console owns it. `build_floor_reviewer.go` is claimed by in-flight work (claimed list line 174 on 2026-11-29). Do not touch it before that claim ends.

### Proof after the build

Run `evolve wave latency --check` after the next closed wave. The split must name a source. A drop below 25% is the aim of L4, not of L1 to L3. Write the numbers into this table at the next boundary.

### Limits

- The data comes from one host and waves 183 to 192. A quiet wave can differ.
- This design does not reduce the gate share by itself.
