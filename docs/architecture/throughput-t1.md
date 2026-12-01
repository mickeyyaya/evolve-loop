# Throughput T1: a FIFO pool of CPU tokens bounds each host test run

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T1 (sections 5, 6.1, 6.2, 7 and 8). The plan is on the branch `cl/pipeline-throughput-10x-rb1` and is not on `main` on 2026-12-01. ADR: none, because the plan asks for an ADR only for T2b.
>
> First half of T1: the verify-lock FIFO slice. Its design is section 12 of [the wave-stall plan](../plans/wave-stall-detection-and-verification-capacity-2026-11.md), decisions D10 to D25. That section and its code are staged, not committed, in the worktree `dev/cl-verifylock-fifo-rb1` (branch `cl/verify-lock-fifo-blocker-rb1`). This spec designs the second half only, on top of that slice.
>
> Local substrate: ADR-0177 at `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`, on the branch `cl/local-first-integration`. Its slice S1 (`LocalCI` and the verdict record) is on that branch. Its slice S1b (the rerun verb) is staged in `dev/cl-local-first-s1b`. Sibling specs, not on `main` on 2026-12-01: T0 at `docs/architecture/throughput-t0.md`, T2b at `docs/architecture/throughput-t2b.md`, T3b at `docs/architecture/throughput-t3b.md` and T4a at `docs/architecture/throughput-t4a.md`.
>
> Package notes: [internal-verifylock](packages/internal-verifylock.md) and [internal-lanebudget](packages/internal-lanebudget.md). The rules of each stage key are in [the shadow-stage contract](shadow-stage-contract.md). This file does not repeat them.
>
> **Status:** proposed, 2026-12-01. Revision 2, after review round 1 (section 13). **Item:** `throughput-t1-cpu-token-semaphore`.

**Terms used throughout:**

- **Token:** one unit of the CPU budget of the host (plan, terms). A run with k tokens gets `GOMAXPROCS=k`. A direct `go test` argv also gets `-p k` and `-parallel k` (D5).
- **Pool:** the tokens of the host, `gates.cpu_token_pool`. The default is 12 on this host (D1).
- **Request:** one ask for k tokens by one floor run, with a source name.
- **Grant:** the moment when a request gets its k tokens. A grant ends at the release.
- **Take:** one try for up to k free slots with no wait, at `shadow` (D16).
- **Cap:** a run at k tokens with no ask and no wait. Slice 1 gives a cap to the console floors (D24).
- **Floor budget:** the k of a run, in the context of its call chain (D25).
- **Source:** the name of a floor consumer, for example `build-floor` or `local-floor`. Section 5.5 lists each source.
- **Lane run:** a floor run with a fleet width, so `lanebudget.Current()` is above 0.
- **Console run:** a floor run with no fleet width. Only a lane process gets a width (`go/internal/fleet/fleet.go:105`, `go/internal/fleet/pool.go:370`). So the local floor, the console suite and the integration driver of the loop process make console runs. `evolve acs suite` on the console makes one too.
- **Floor run:** one host test run of a floor, an audit tier, a scan, the console suite or the local floor.
- **Local floor:** the host test runs that verify a landing. They are the L2 pack of ADR-0177 (`go/internal/integration/l2pack.go:29-38`), the compose gate and the package tests. They are also the ACS predicates and the base-red attribution (F8, F9). The local floor is not the build floor.
- **FIFO slice:** the staged verify-lock change of `dev/cl-verifylock-fifo-rb1`. Its decisions keep their ids, with the prefix "FIFO", for example FIFO D16.
- **Lock:** the one exclusive host verification lock of the FIFO slice, `evolve-verify.lock`, with its ticket queue.
- **Lane share and holder share:** `lanebudget.Current()` and `lanebudget.Holder()` (`go/internal/lanebudget/lanebudget.go:67-77`).
- **Slot file:** one file for each token, in the folder `evolve-verify.tokens` beside the lock file (D7).
- **Stage:** the value of `gates.cpu_token_gate`: `off`, `shadow` or `enforce` (D15).

Ids F<n>, D<n>, AT<n> and S<n> belong to this file. An id of the plan, the FIFO slice or a sibling spec has its source name before it.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Shadow and the enforce bar](#6-shadow-and-the-enforce-bar)
7. [Rollback](#7-rollback)
8. [Acceptance tests, red first](#8-acceptance-tests-red-first)
9. [Build slices](#9-build-slices)
10. [Relations to the sibling components](#10-relations-to-the-sibling-components)
11. [Limits](#11-limits)
12. [Open questions](#12-open-questions)
13. [Review round 1 and its dispositions](#13-review-round-1-and-its-dispositions)

## 1. Request

The operator approved the 10x plan on 2026-11-30. The plan states T1 in one line: "Two floors that ask for more tokens than the pool holds run in FIFO order, and none runs unserialized" (plan, section 6.1). The acceptance of section 6.2 adds: "a FIFO counting semaphore of about 12 of the 14 cores. Each floor runs with `GOMAXPROCS=k` and `-p k`. No run bypasses the semaphore on a timeout. Exclusive resources keep a per-resource lock."

The inbox item gives five acceptance lines. Section 12 maps each line to its test. The item also names the fresh evidence of 2026-12-01: the local floor ran "about 42 test binaries at one time, the host load reached 100, and the base went red on a flake that a rerun cleared".

The FIFO slice is the first half of T1 (FIFO plan, section 12.4). It gives FIFO order and no unserialized run after a wait, for one exclusive slot. This spec designs the second half: the counting pool, the k of each run and the consumers that ask it.

The task names four consumers: the lane build floor, the audit tier, "the console suite (acssuite)" and the local floor. The code has two suites. `acssuite` runs the ACS suite of the audit phase and of `evolve acs suite`. `evolve wave suite` runs the full console suite. This spec covers both, as the sources `acs-suite` and `wave-suite` (section 5.5).

Revision 2 answers review round 1: 9 findings, 2 of them HIGH. The console accepted the fix of the first HIGH finding, so slice 1 is a cap only. The local floor joins the queue at slice 2, as a take with no wait. Section 13 gives the disposition of each finding.

## 2. Goals

| Goal | Measure | Target |
|---|---|---|
| G1. The sum of the floor runs stays inside the pool | the sum of the k of the granted runs, at each grant, at `enforce` | at most the pool, at each grant |
| G2. FIFO order, and no run starts unserialized after a wait | the grant order against the ticket order; the outcome `unserialized` of `HOST_VERIFY_LOCK_WAIT` with a wait | grant order equals ticket order; 0 such outcomes |
| G3. Each floor consumer asks the pool | a floor `go test` with no take of `HOST_CPU_TOKENS` in its cycle (an escape, 6.2) | 0 escapes in each shadow wave |
| G4. The floor time does not rise | the p90 floor time of a wave, as T0 D24 defines it | at enforce, at most the larger p90 of the two shadow waves (6.3) |
| G5. A console floor stops running at the full host | the `tokens` of each tier of the local verdict record, and the `tokens` of `HOST_VERIFY_LOCK_HELD` of `wave-suite` (D28) | equal to the console k of D3, from slice 1 |

G5 comes first in time, because the evidence of 2026-12-01 is a console floor (F10). G2 already holds for one slot after the FIFO slice. T1 keeps it for k slots.

## 3. The problem, with measured evidence

### 3.1 The host and its load

**F1** On 2026-12-01, `sysctl -n hw.ncpu` printed 14. `hw.perflevel0.physicalcpu` printed 10 and `hw.perflevel1.physicalcpu` printed 4, so 4 of the 14 cores are efficiency cores. `hw.memsize` printed 68719476736 (64 GiB).
*Implication:* the pool counts 14 logical CPUs. The 4 efficiency cores are slower, and a token does not know which core it gets (section 11).

**F2** In wave 194 the 15-minute load average reached 37.73 on 14 cores at 5 slots (plan F1.7). The orchestrator waited 8.57 h at the host lock, and the build panes waited at least 7.25 h more. The 15-minute bound let a run go unserialized (plan F5.1).
*Implication:* the host was over its CPUs, and the bound of the old lock added load at the worst time.

**F3** In wave 195, 94 waits at the lock added up to 4.47 h. 87 waits got the lock, 51 of them at 0 s. The p90 was 429 s, and 7 waits ended unserialized at 900 s (FIFO F12.4, F12.5). The mean wait is 171 s (4.47 h over 94).
*Implication:* one exclusive slot already makes a queue with a p90 of about 7 minutes. More consumers in the same one slot make it longer.

**F4** At 01:56:11Z on 2026-12-01, `top -l 2 -n 0 -s 5` gave 16.76% user and 11.31% sys, so about 3.9 of 14 cores were busy. In the same sample, the 1-minute load average was 14.26. At 01:56:03Z, `ps` gave 8.2% CPU for the `claude` processes and 183.7% for `mds_stores` (Spotlight).
*Implication:* a load average is not a count of busy cores, so the pool must count tokens and not read the load. One sample does not size the agent headroom. It shows that a process outside the pipeline can take almost 2 cores.

### 3.2 The consumers of today and their budgets

**F5** The lane share is a static split, `max(1, host CPUs / width)` (`lanebudget.go:49-54`). The holder share is `max(share, CPUs - (width - 1) × share)` (`lanebudget.go:69-75`). At width 5, the lane share is 2 and the holder share is 6.
*Implication:* the split assumes that each lane runs one `go test` at a time and that the console runs none.

**F6** The package note states: "The share sets `-p`, `-parallel` and `GOMAXPROCS` to the same number. So it caps each flag. It is not a count of busy CPUs" (`docs/architecture/packages/internal-lanebudget.md:28`). It also states that `-p` and `-parallel` multiply, and that only `GOMAXPROCS` bounds the compiler and the CPU in a test binary (`:35`).
*Implication:* a token is a cap on three values, not a measured core. The shadow must measure the cores that one token uses (section 6.1).

**F7** A console run has no fleet width, so `Current()` gives 0 (`lanebudget.go:56-67`). `ArgsFor` and `EnvFor` with 0 change nothing (`lanebudget.go:88-92`, `:115-118`). The pin `TestShareFor_AHolderOnTheConsoleStaysUnbudgeted` keeps the holder share at 0 on the console (`lanebudget_test.go:391-396`).
*Implication:* each console floor runs at the full host: 14 programs at one time, and 14 threads in each test binary (F21).

**F8** The consumers of today, with the lock that each takes and the share that each uses:

| Consumer | Code | Lock today | Share today |
|---|---|---|---|
| Build floor, first cover pass | `firstCoverPass`, `go/internal/core/build_floor_reviewer.go:328-353` (FIFO slice) | the lock (FIFO) | holder share (`:336`) |
| Build floor retake and base-red rerun | `retakeFloorOutcome`, `go/internal/core/build_floor_retake.go:79-104`; `go/internal/core/base_red_floor.go:73` | `integration-tier.lock`, 5 minutes, then unserialized (`build_floor_retake.go:116-132`) | lane share |
| Build floor pack | `RepoContractJudge`, `go/internal/core/repo_contract_floor.go:57-81` | none, with a 120 s cut (`:17`, `:69`) | lane share (`go/internal/phases/ship/repocontract.go:174`, `:251`) |
| Build floor self-check | `go/internal/core/phase_bindings_selfcheck.go:92-114` | none | lane share |
| Audit tier, first try | `IntegrationTier`, `go/internal/phases/audit/ciparitygate/tier.go:45-72` | none | lane share, or 4 on the console (`tier.go:18-25`) |
| Audit tier, retake | `retake`, `tier.go:97-127` | `integration-tier.lock`, 5 minutes, then unserialized (`tierlock.go:10-30`; `go/internal/ciparity/tierscope.go:13`) | lane share |
| ACS suite | `acquireSuiteLock`, `go/internal/acssuite/acssuite.go:172-184` (FIFO slice) | the lock (FIFO) | holder share |
| Composed-tree gate | `composedGateRun.gate`, `go/cmd/evolve/cmd_composition_wiring.go:134-145` | none | lane share through `make` |
| Console suite | `runWaveSuite`, `go/cmd/evolve/cmd_wave_suite.go:44-51` (FIFO slice) | the suite slot and the lock (FIFO D22) | none on the console (`lanebudget.Args`, F7) |
| Local floor: pack, compose gate, package tests | `sysL2Command`, `go/cmd/evolve/cmd_integration_l2.go:27-34` | none | none on the console (`lanebudget.Env`, F7) |
| Local floor: ACS predicates | `l2Predicates`, `cmd_integration_l2.go:142-151`, to `acsrunner.RunIn`, `go/internal/acsrunner/runner.go:215-216` | none | none on the console (`lanebudget.Env` and `lanebudget.Args`, F7) |
| Local floor: base-red attribution | `KeyRun`, `go/cmd/evolve/cmd_integration.go:85`, to `attributedKeyRun`, `go/cmd/evolve/cmd_integration_stop.go:27-31`, to `baseattr.GoTestRunner`, `go/internal/baseattr/runner.go:15-17` | none | none on the console (`lanebudget.Runner`, F7) |

*Implication:* each consumer sizes itself alone, and no count covers the sum. Two retakes take a second lock with a bypass of the same kind as plan F5.1, after 5 minutes. Three paths of the local floor start `go test` at the full host, and only one of them goes through `sysL2Command`.

### 3.3 The local floor of 2026-12-01

**F9** `sysL2Command` is the `Run` of each integration env (`go/cmd/evolve/cmd_integration.go:82`). Its environment is `ciparity.CIEnv`, which keeps an allowlist with no `GOMAXPROCS` (`go/internal/ciparity/cienv.go:5-8`). It runs the six steps of the L2 pack (`l2pack.go:29-38`), the compose gate (`cmd_integration_l2.go:62-89`) and the package tests of the prefix layer (`cmd_integration_l2.go:127-140`). `LocalCI` builds its pack from the same `Run` (`cmd_integration_local.go:62-69`, local-first S1), and the rerun verb of S1b calls `env.localCI` (`cmd_integration_rerun.go:70`). The integration driver of the loop process builds its gate from `env.Run` too (`go/cmd/evolve/cmd_loop_driver.go:154`). Two pack steps run `make test-integration`.

Two more `go test` paths of a landing do not use `sysL2Command`: the ACS predicates and the base-red attribution of the stop gate (F8). Each one reads the lane share of the process, which is 0 on the console.

`make test-integration` passes `-p` only when `TEST_PARALLEL` is set (`go/Makefile:125`, `:133`, `:135`), and it runs with `-race`. It starts a run for each line of `go/.cover-split` in the background, beside the main run (`Makefile:156-161`). The file has one line today.
*Implication:* on the console, the local floor runs `go test -race -p 14` with no `GOMAXPROCS`, plus one run beside it. A test binary that starts its own `go` command gets the same default. A cap on `sysL2Command` alone leaves two paths at the full host.

**F10** The verdict record `runtime/.evolve/local-ci/7e3fd9f188f7cc3805b456b7c7c9a599fda30fd2.json` has the profile `batch` and the verdict `red`. Its red tier is `cover-changed`, after 1267.8 s. The tier `repo-contract` was green in 19.2 s, and the record finished at 2026-12-01T01:27:09Z.
*Implication:* one console floor can take the host for about 21 minutes, and a red under that load can be a flake.

The incident record `docs/incidents/2026-12-01-the-first-local-batch-refused-on-a-flaky-base.md` is staged in `dev/cl-local-first-s1b`. It states a host load of "about 66 to 100" during that floor, and "about 42 test binaries at one time" (`:58`, `:66`). It names T1 as the bound of the floor parallelism (`:103`). Slice S1b adds a rerun verb. Its four new Go files name no `lanebudget`, `GOMAXPROCS`, `TEST_PARALLEL` or `verifylock` (a text search of `dev/cl-local-first-s1b` on 2026-12-01). This spec does not prove how the floor reached 42 binaries, and F9 gives two paths that can do it.

### 3.4 What the FIFO slice fixes and what it leaves

**F11** The FIFO slice gives each waiter a ticket, and only the queue head tries the lock (`verifylock.go:211-234` in the FIFO slice). A wait has no bound, and the end of the context of the caller returns `ErrAbandoned` with no run (`:28`). `Claim`, `Standing` and `Grant` carry the caller and the queue state (`:30-51`). The build floor, the ACS suite and the console suite ask it (F8).
*Implication:* the order and the "never unserialized after a wait" rule exist for one slot. The pool keeps both, and changes only what a grant is.

**F12** The host-pressure decider lowers the lane cap when the mean score passes 1 (`go/internal/hostpressure/decide.go:49-73`; `go/internal/policy/fleet_adaptive.go:49-59`). The score is the load per core over 1.5. It holds a raise of the cap when the lock wait passes 600 s (`decide.go:67-72`; `fleet_adaptive.go:59`). The lock wait is the sum of `wait_ms` of `HOST_VERIFY_LOCK_WAIT` (`go/cmd/evolve/cmd_loop_hostpressure.go:208-214`).
*Implication:* admission acts on lanes, minutes later, and reads the load (F4), so it cannot stop one console floor. The pool keeps the wait signal for this reader (D19).

**F13** `man 2 fcntl` on this host says that POSIX record locks of a process "are removed when any file descriptor for that file is closed by that process". It recommends `flock(2)` for its "much more rational last close semantics". The kernel frees a `flock` lock at the last close and at the exit of the process (FIFO F12.9). A pipe jobserver loses a token when the holder dies from SIGKILL ([Gentoo blog on jobserver clients](https://blogs.gentoo.org/mgorny/?p=2734); I read the search summary only).
*Implication:* one `flock` slot file for each token gives a pool that heals itself when a holder dies.

**F14** "A strict FIFO semaphore can let a large request at the head block small requests. A rule that lets later arrivals take free slots uses the resource more, but it can starve a large request" (FIFO plan P3.4, synthesis there).
*Implication:* a pool with requests of different sizes must choose between head-of-line waits and starvation. Section 5.3 chooses.

### 3.5 What review round 1 found in revision 1

**F15** Revision 1 put each local-floor command into the one FIFO slot. The lane `build-floor` (`build_floor_reviewer.go:331-336`) and `acs-suite` (`acssuite.go:172-183`) use that slot. A batch makes one command for each affected package test, and two when the first is red (`go/internal/integration/batchtest.go:181-182`, `:233`, `:240`). It also makes up to 2 gate steps for each layer and 6 pack steps. At the mean wait of F3, 171 s, a batch with 20 packages joins the queue 28 times, so about 80 minutes.

In the other direction, each lane cover pass waits behind a whole `make test-integration` step, 1267.8 s in F10. A wait over 600 s also holds the raises of the fleet cap (F12).
*Implication:* the one slot costs more than the cap gains, until the pool exists. Slice 1 must cap and not ask (D24).

**F16** `(*Center).Emit` on a nil center returns at once (`go/internal/signalcenter/center.go:107-110`), and the FIFO slice builds the `wave-suite` Observer with no center (`cmd_wave_suite.go:44`). The root center writes an event with cycle 0 and a kind of the legacy list to `<evolve dir>/signals.ndjson` (`go/cmd/evolve/cmd_cycle.go:453-468`; `go/internal/signalcenter/event.go:243`). The lock events have the kind `KindLoopWarning` (`observer.go:84`, FIFO slice), and that kind is on the list (`cmd_cycle.go:498`). The integration and the wave role centers exist (`cmd_integration_stop.go:33-37`; `go/cmd/evolve/cmd_wave_next.go:113`).
*Implication:* with no center, no wait, long-wait or held event of a console run exists. With a role center, each console event goes to `.evolve/signals.ndjson` of the project root, and a test can read it back.

**F17** GitHub CI runs on the release PR (ADR-0177, decision 13), and the GitHub runners have 2 to 4 CPUs (`internal-lanebudget.md:55`). A refused value makes `policy.LoadOrDefaults` fail closed for every key, not only the refused one (`go/internal/policy/core.go:126-141`). The validate hook is `Policy.validate` (`go/internal/policy/patch.go:20`, `:26-58`). `lanebudget` reads the CPU count through the variable `hostCPUs` (`lanebudget.go:24`), which a test can replace.
*Implication:* a check against the CPU count at parse time makes one policy valid on one host and refused on another. A test that needs 14 CPUs fails on a runner with 2.

**F18** The batch verb passes `context.Background()` to the train (`go/cmd/evolve/cmd_integration_batch.go:225` on `main`, `:230` on the branch of S1). FIFO section 12.3.3 states that a holder hung outside `go test` has "no mechanical bound". The move limit of the train is a count of moves of main, `MaxMoves = 3` (`go/internal/integration/batchpr.go:16`), not a time.
*Implication:* a local floor that waits in the queue at `enforce` waits for ever behind a hung holder. The deadline of that wait must come from the policy (D26).

**F19** The protected list is `go/internal/guards/integrity_surface.go`. Five files that the later slices edit are on it: `acssuite/` (`:39`), `core/build_floor_reviewer.go` (`:109`), `bridge/sandbox_paths.go` (`:229`), `policy/stage_keys` (`:274`) and `stageevidence/` (`:271`). `baseattr/` is protected too (`:283`), and so is `cmd/evolve/cmd_integration_batch.go` (`:66`). The FIFO slice grants a linked-worktree pane only the lock file and its queue folder (`sandbox_paths.go:78-79`, FIFO slice).
*Implication:* each protected edit needs the operator, as FIFO questions 7 and 11 did. Slice 1 must avoid them, and slice 2 must name each one (section 9.2).

**F20** The loop process starts the integration driver in its own goroutine (`cmd_loop_driver.go:93`; `go/internal/integration/run.go:18-21`). Four goroutines of one process that ask one lock file run one at a time (`TestAcquire_SerializesAcrossHolders`, `go/internal/verifylock/verifylock_test.go:13-40`).
*Implication:* a nested ask is a property of one call chain, not of one process. A check for each process refuses a valid ask of another goroutine.

**F21** `go help build` says of `-p`: "The default is GOMAXPROCS, normally the number of CPUs available". `go help testflag` says: "By default, -parallel is set to the value of GOMAXPROCS". The composed-tree gates give `GOMAXPROCS` alone to `make`, and the package note gives this as the reason (`internal-lanebudget.md:55`).
*Implication:* `GOMAXPROCS=k` sets `-p k` and `-parallel k` for each `go test` under `make`. `TEST_PARALLEL=k` adds nothing.

## 4. Candidate designs

| Design | What it is |
|---|---|
| A. A token pool in `verifylock` | N slot files under `flock`, beside the FIFO queue. The queue head takes k slots in one pass. Each run uses `GOMAXPROCS=k`, and a direct `go test` also gets `-p k` and `-parallel k`. |
| B. One slot for each floor | Each consumer of F8 asks the one FIFO lock. The holder runs at the whole pool. |
| C. A broker process | One daemon on the host grants tokens over a Unix socket. A closed socket frees the tokens of its client. |
| D. A pipe jobserver | A named pipe holds N bytes. A run reads k bytes and writes them back at its end. |
| E. Static caps and no count | Each console run gets a fixed share, as each lane run does today. No queue. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are my judgment from the facts named in each line. They are not measured.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| Bounds the sum of the floor runs (G1; F5, F7) | 5 | 5 | 5 | 4 | 2 |
| FIFO order and no starvation (G2; F14) | 4 | 5 | 5 | 1 | 3 |
| A dead holder frees its tokens (F13) | 5 | 5 | 4 | 1 | 5 |
| Throughput at width 5 (F3, F15) | 5 | 1 | 5 | 4 | 4 |
| Reuse of the FIFO slice, and size of the build (F11) | 4 | 5 | 1 | 2 | 4 |
| A person can see who holds what (FIFO D17, D18) | 4 | 4 | 5 | 1 | 2 |
| No bypass and no feature flag | 5 | 5 | 3 | 3 | 3 |
| **Total** | **32** | **30** | **28** | **16** | **23** |

**Why each score.**

- **Bound.** A, B and C count each grant. D counts too, but a lost byte shrinks the pool for good, which errs on the safe side. E caps each run, and N runs at a cap still sum to N caps.
- **Order.** B and C give a strict order. A gives a strict order with head-of-line waits (D8). D has no order: each reader of the pipe races. E has no queue, so no run waits and none is bounded.
- **A dead holder.** A and B use `flock`, which the kernel frees (F13). C frees on a closed socket, but a dead daemon stops every floor. D loses tokens (F13).
- **Throughput.** B puts every consumer of F8 into one slot. With fewer consumers, that slot had a p90 wait of 429 s (F3). F15 gives the cost for the local floor alone. A and C run several floors at once inside the pool.
- **Reuse.** A keeps the queue, the tickets, the holder record and the signals of the FIFO slice. C is a new long-lived process, with its own supervision.
- **Visibility.** C knows each holder in one place. A writes the holder record into each slot file (D13). D holds anonymous bytes.
- **No bypass.** If the daemon of C is down, the floor either waits for ever or runs with no bound. D has the same choice when the pipe breaks. A keeps the FIFO D16 path for an unusable folder.

**Why A wins.** A bounds the sum and keeps several floors in flight, and B and C each lose one of these two properties at a cost. A is also the line that FIFO plan section 12.4 set: "T1 replaces the one lock slot with a pool of token slots". The one lock of the FIFO slice stays the rollback (section 7).

**Why slice 1 uses E first.** E alone loses on the bound, but its cap needs no queue. So slice 1 gives the console floors the cap of E (D24), and the pool of A comes at slice 2. This order removes the full-host console floor of F10 at once and adds no wait (F15).

**What changes our mind.**

- The shadow shows that no take finds fewer than k free tokens in two waves. Then the pool adds no bound that admission lacks, and we keep the stage at `shadow`.
- The keep rule of 6.3 fails. Then the one lock decides again through the stage `shadow`, and we measure the hold times of each source again.
- The cores that one token uses (6.1) are far above 1. Then the pool must count measured cores, not flags (Q2).

## 5. The design

### 5.1 The flow

```mermaid
flowchart TD
  R["Floor run of a source"] --> K["k: lane share or console share, at most the pool; read at each run"]
  K --> S{"Stage"}
  S -->|off| L["A source that asks the FIFO lock today asks it; the local floor asks nothing"]
  S -->|shadow| L2["As off"]
  L2 --> T1["Take up to k free slots, no wait; record would_wait"]
  S -->|enforce| Q["Ticket in the FIFO queue"]
  Q --> H{"Queue head and k slots free?"}
  H -->|no| W["Sleep 250 ms; context or local deadline ended? stop, no run"]
  W --> H
  H -->|yes| G["Lock k slot files; write the holder record"]
  L --> RUN["Run: GOMAXPROCS=k; a direct go test also gets -p k and -parallel k"]
  T1 --> RUN
  G --> RUN
  RUN --> REL["Release: unlock the slots; HOST_CPU_TOKENS release"]
```

A console run uses its k at each stage (D21). A lane run uses its k only at `enforce`, and the share of the FIFO slice before (D20).

### 5.2 Decisions: the pool and the request

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | The pool holds `gates.cpu_token_pool` tokens. The parse refuses a value below 1, on any host. At use, a value above the CPU count becomes the CPU count, with one WARN line. With no value, the pool is `max(1, CPUs - 2)`: 12 on this host. | F1, F17; plan, section 6.2: "about 12 of the 14 cores" | A parse check against the CPU count: one policy then parses on one host and fails on another. The refusal also fails every key closed (F17). The whole CPU count: no room for the agents, the console and Spotlight (F4). A gate on the load: load is not busy cores (F4). |
| D2 | A lane run asks the lane share, `lanebudget.Current()`. | F5; the requirement of T4a on T1 | A table of k for each source now: no measure gives that k yet (T0). |
| D3 | A console run asks half the pool, rounded down, and at least 1: 6 of 12. The key `gates.cpu_token_console` sets the share directly (section 7). | F7, F10 | The whole pool: one local floor then blocks each lane floor for its run, 1267.8 s on 2026-12-01. The lane share: a console run has no width. |
| D4 | A request asks at least 1 token. A request above the pool asks the whole pool. | synthesis | A wait for more tokens than the pool holds: it never ends. |
| D5 | A run with k tokens gets `GOMAXPROCS=k` in its environment. A direct `go test` argv also gets `-p k` and `-parallel k` through `lanebudget.ArgsFor`. A `make` target gets `GOMAXPROCS=k` only. | F6, F21 | `-p` alone: each test binary then uses 14 threads. `TEST_PARALLEL=k`, or a new `MakeArgsFor`: the go command already takes its default `-p` and `-parallel` from `GOMAXPROCS` (F21), and the composed-tree gates use `GOMAXPROCS` alone. |
| D24 | Slice 1 is a cap only. Each command of the local floor and the console suite runs at the console k, read from the policy at each run. Slice 1 adds no ask, no ticket and no Observer for the local floor. It changes no lane run. | F10, F15; the console decision on review finding 1 (section 13) | The local floor in the one FIFO slot: about 80 minutes of queue for a batch of 20 packages. The lane floors then also wait behind a 1267.8 s step (F15). One ask for each landing layer: the landing still waits behind each lane floor in one slot, before the pool exists. |
| D25 | The k of a run rides the context of its call chain, through `lanebudget.WithProcs`. Each entry point of the local floor reads the policy and sets k at the start of its run. The local-floor command refuses to start a process when the context holds no k. `lanebudget.Runner` and `acsrunner.RunIn` take k from the context, and the lane share when it holds none. | F8, F9, F20 | A k read once when the env is built: the loop driver builds one env for each actor (`cmd_loop_driver.go:145-154`). So a new pool waits for the next actor. A k parameter on `integration.Command`: each fake of the port changes. Also the path through `baseattr`, a protected surface (F19), does not take it. A fallback to the lane share in the local-floor command: a new entry point that forgets k then runs at the full host. Nothing shows it. |

**Why the console asks half the pool.** At width 5, the five lane shares need 10 tokens. A console run at 6 then waits for at most 4 tokens to free, and the lanes keep the rest. The macOS job of CI runs the darwin set at `-p 3` (`Makefile:129`), and the GitHub runners have 2 to 4 CPUs (`internal-lanebudget.md:55`). So 6 tokens give the local floor more CPUs than CI had. The cost of the local floor at 6 is not measured (Q3).

**Why a direct `go test` keeps `-p k` and `-parallel k`.** Under `GOMAXPROCS=k`, both flags equal their go defaults (F21), so they change no run. They make k visible in the argv, and item acceptance line 2 asks a test to read the argv. `ArgsFor` is also the one function that each lane `go test` uses today, so slice 1 adds no new pattern.

**The entry points of D25.** Each one reads the policy when its run starts, so a new pool applies at the next run:

| Entry point | Where k goes |
|---|---|
| Each pack step of `L2Pack` | the context of its command, and `integration.TestOutcome.Tokens` for the tier record (D28) |
| Each call of `l2Gate` | the context of its `go build` and `go vet` commands |
| Each call of `l2PackageTest` | the context of its `go test` command |
| Each call of `l2Predicates` | the context of `acsrunner.RunIn` |
| Each call of the `KeyRun` of the stop gate | the context of `baseattr`, which runs `go test` through `lanebudget.Runner` |
| Each run of `runWaveSuite` | `ArgsFor` and `EnvFor` of its `go test`, and `Observer.Tokens` |

The integrationEnv and the waveEnv get a port for the CPU count. Production passes `runtime.NumCPU`, and a test passes 14 or 2 (F17). `baseattr` does not change, because `lanebudget.Runner` reads the context that `baseattr` passes down.

### 5.3 Decisions: the grant

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D6 | The pool lives in `verifylock`, beside the FIFO queue. It keeps the tickets, the liveness rule and the signals of FIFO D11 to D21. | F11; FIFO plan, section 12.4 | A new package: two queues for one host. |
| D7 | A token is one slot file in `evolve-verify.tokens`, beside the lock file. A holder locks each of its k slot files with `flock`. | F13 | A pipe jobserver: a SIGKILL loses tokens. Record locks on one file: any close drops them. A counter file: FIFO D14. |
| D8 | Only the queue head takes slots. It takes k free slots in one pass, or none, and then sleeps 250 ms. | F14; FIFO D11 | Backfill: a large request starves. A partial reserve: the head and a waiter with no ticket (FIFO D25) can deadlock. |
| D9 | A wait at the pool has no bound of its own. The end of the context of the caller ends a wait, and the run does not start. The local floor gives its wait a context with a deadline (D26). | FIFO D10, D15; plan D8 | A bound with a bypass: plan F5.1. |
| D10 | An unusable slot folder takes the FIFO D16 path: the WARN line, the abnormal event and a run at k. | FIFO D16, D25, question 10 | A red floor: a sandbox fault then stops every lane. |
| D11 | A grant marks the context of its call chain. An ask whose context holds a grant returns `ErrNested` at once, and the run does not start. An ask from another call chain of the same process waits in the queue as any ask does. | F20 | A check for each process: the integration driver of the loop process runs in its own goroutine, so its ask gets a false `ErrNested` (F20). A nested wait: the call chain waits for itself. |
| D12 | A per-resource lock comes first, and the tokens come last. A token holder takes no other lock. | F8 | Tokens first: a holder that waits on `integration-tier.lock` keeps CPU that no run uses. |
| D13 | Each slot file holds the holder record of FIFO D17, with k and the source. | FIFO D17, D18 | No record: a person cannot name a hung holder. |
| D14 | A change of the pool takes effect at the next ask. A holder above the new pool keeps its slot until it releases. | synthesis | A live resize: two processes then count two pools. |
| D26 | At `enforce`, the wait of each local-floor ask ends at `gates.cpu_token_local_wait_minutes`, 60 by default. At that deadline, the outcome is `abandoned`, and no process starts. The pack step then reports a host failure, and the batch writes no verdict record. | F18; D9 | No deadline: a hung lane holder stops each local landing with no limit (F18). The move limit of the train: it is a count, not a time (F18). A run after the deadline: the unserialized run of plan F5.1. |

**The steps of the queue head at `enforce`.**

1. Read the pool from the policy at the ask, and compute k (D1 to D4).
2. Write a ticket that carries k, as FIFO D13 writes a ticket.
3. Wait until your ticket is the first live ticket (FIFO D11, D12).
4. Try `flock` with `LOCK_NB` on each slot file, in index order.
5. If you hold k slots, stop the pass. Write the holder record into each slot.
6. If you hold fewer than k slots, unlock them all and sleep 250 ms.
7. Go to step 3 until you hold k slots or your context ends.
8. When you hold k slots, remove your ticket, mark the context (D11), set k in it (D25) and run.
9. At the end of the run, unlock and close the k slot files.

**A waiter with no ticket** (FIFO D25) reads the queue folder before each pass. It runs steps 4 to 6 only when the folder holds no live ticket. Otherwise it sleeps 250 ms and reads again. So it never takes slots before a head, and it never keeps a part of k (F14). If it cannot read the queue folder, the folder is unusable, and D10 applies.

**Why 60 minutes for D26.** 60 minutes is about 2.8 times the 1267.8 s tier of F10, and 8.4 times the p90 wait of F3 (429 s). So a normal queue ends well before it, and a hung holder ends at it. This value is a judgment, not a measure (Q8). The long-wait WARN of FIFO D19 prints to the console before the deadline, and it names the holder from the slot records (D13).

### 5.4 Decisions: the stage, the signals and the run share

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D15 | `gates.cpu_token_gate` is a stage key with `off`, `shadow` and `enforce`. The default is `off`, the lock of the FIFO slice. | plan D12; shadow-stage contract, S1 to S5 | A feature flag. A mode word outside the typed stage list (`go/internal/policy/stage_keys.go:17`). |
| D16 | At `shadow`, the lock decides for the sources that ask it. Each floor run also takes up to k free slots with no wait, and records the result. The local floor takes too, and it asks no lock. | contract S1; F15 | A shadow that only computes: it cannot see the real demand of the runs that take no lock. A local floor in the lock at `shadow`: the cost of F15. |
| D17 | One function takes the slots at `shadow` and at `enforce`. At `enforce`, a take that finds fewer than k free slots waits. At `shadow`, it records and goes on. | contract S2 | Two take functions: shadow then proves a function that enforce does not run. |
| D18 | `HOST_CPU_TOKENS` records each take and each release: source, k, slots taken, pool, free slots, `would_wait`, `deficit`, stage and `held_ms`. Its kind is `KindLoopWarning`, as for the lock events, so a console event with cycle 0 reaches `.evolve/signals.ndjson` (F16). | contract S1; F16 | Fields on the lock signals only: a run that takes no lock emits no lock signal. |
| D19 | The lock signals keep their codes. They get the field `tokens`, the k of the request. At `enforce` they describe the token grant, with the new field `stage`. | F12; T0 D24; T3b, section 6.2, condition 3 | New codes for the wait: each reader of `HOST_VERIFY_LOCK_WAIT` then needs a second name. |
| D20 | At `off` and `shadow`, a lane run keeps the share of the FIFO slice. At `enforce`, each run uses its k. | contract S2 | A share change in shadow: shadow then changes the run. |
| D21 | A console run uses its k at each stage. | F7, F10 | A console run with no budget: the load of F10. |
| D22 | Exclusive resources keep their own lock: the suite slot, the ship window, the inbox lock, the gc lease and `integration-tier.lock`. | plan, section 6.2; `go/internal/lanebudget/suiteslot.go:23-40` | Tokens in place of these locks: a token bounds CPU, not one-at-a-time access to a file or a ref. |
| D23 | Each floor consumer asks through one helper of `verifylock`. The helper takes the grant, marks the context (D11), sets k in it (D25) and calls the run. A static guard finds each floor `go test` that does not use the helper. | T0 AT20 uses the same pattern | A list of call sites in a document: a new caller escapes it. |
| D27 | Each Observer that a slice builds has a real signal center. `local-floor`, `local-floor-predicates` and `base-attr` use the integration role center (`cmd_integration_stop.go:33-37`). `wave-suite` uses the wave role center (`cmd_wave_next.go:113`). A test reads each event back from `.evolve/signals.ndjson`. | F16 | A nil center: no event exists (F16). A new sink for console events: the root center already writes them to the project stream. |
| D28 | The measure of slice 1 is local. Each tier of the local verdict record keeps `tokens`, the k of its run, beside `seconds`. The `HOST_VERIFY_LOCK_HELD` event of `wave-suite` keeps `tokens` and `held_ms`. | F10, F16 | A wait event of `local-floor`: slice 1 has no ask, so it has no wait event. The tier `seconds` alone: it does not show k. |

`deficit` is k less the slots taken. At `shadow`, a run with a deficit above 0 runs anyway, because no take waits. So `would_wait` is "this run starts over the pool". `held_ms` comes with the release event.

**The names of the signal fields at each stage.**

| Stage | `HOST_VERIFY_LOCK_WAIT`, `_LONG_WAIT`, `_HELD` | `HOST_CPU_TOKENS` |
|---|---|---|
| `off` | as the FIFO slice. `tokens` comes on the events of `wave-suite` from slice 1. It comes on the events of each other source that asks the lock from slice 2. | none |
| `shadow` | as `off`, plus `stage` | a take and a release for each floor run, the local floor included |
| `enforce` | one set for each grant of k tokens, the local floor included | a take and a release for each grant; `would_wait` is false, and `wait_ms` is the queue time |

**The file of each console event.** A console run has no cycle, so the abnormal event of FIFO D16 (`EmitVerifySingleFlightUnavailable`, `go/internal/dispatchevents/events.go:173-182`) has no cycle stream to go to. For a console run, the `HOST_VERIFY_LOCK_WAIT` event with the outcome `unserialized` is that record. It goes to `.evolve/signals.ndjson` of the project root (D27), beside the WARN line on the console (`cmd_wave_suite.go:46`, FIFO slice).

### 5.5 The consumers

| Source | Consumer (F8) | Run | Cap at k from slice | Take at `shadow` from slice | Wait at `enforce` from slice |
|---|---|---|---|---|---|
| `local-floor` | each command of `sysL2Command`: the pack steps, the compose gate and the package tests | console | 1 | 2 | 4 |
| `local-floor-predicates` | `l2Predicates`, through `acsrunner.RunIn` | console | 1 | 2 | 4 |
| `base-attr` | the `KeyRun` of the stop gate, through `baseattr.GoTestRunner` | console | 1 | 2 | 4 |
| `wave-suite` | `runWaveSuite` | console | 1 | 2 | 4 |
| `build-floor` | the first cover pass | lane | 4 (D20) | 2 | 4 |
| `acs-suite` | `acquireSuiteLock` | lane in the audit phase; console for `evolve acs suite` | lane 4 (D20); console 2 | 2 | 4 |
| `build-floor-retake` | the floor retake and the base-red rerun, after `integration-tier.lock` | lane | 4 | 3 | 4 |
| `build-floor-pack` | the floor pack | lane | 4 | 3 (T4a slice 3) | 4 |
| `build-floor-selfcheck` | the unit and tagged self-check runs | lane | 4 | 3 | 4 |
| `audit-tier` | the first try, and the retake after `integration-tier.lock` | lane | 4 | 3 | 4 |
| `composed-gate` | `composedGateRun.gate` | lane | 4 | 3 | 4 |
| `ship-scan` | the repo-contract scan of ship | lane | 4 | 3 | 4 |

A lane run asks the lane share (D2), and a console run asks the console share (D3). So the width of the process sets k, not the source name. The console run of `acs-suite` gets its cap at slice 2, because `acssuite` is a protected surface (F19), and slice 1 edits no protected file.

`local-floor` takes once for each command, not once for each pack. A pack step is one process. So at `enforce` the local floor frees its tokens between two steps, and a lane floor can run in the gap. The compose gate of T2b runs through the same command (F9), so it takes too.

A batch with P affected packages makes P to 2P package tests, up to 2 gate steps for each layer and 6 pack steps (F15). At `shadow` each one costs only a take (`take_ms_p99`, 6.1). At `enforce` each one can wait, and condition 5 of 6.3 bounds that wait.

The tier retakes keep `integration-tier.lock` and its bypass of 5 minutes (F8). After that lock, or after its bypass, a retake asks the pool (D12). So at `enforce`, a retake past the tier bound still runs inside the pool. Q1 asks if the tier lock can go.

### 5.6 Failure modes

| Case | What happens | Source of the rule |
|---|---|---|
| A holder dies | The kernel frees its slots. The head gets them at its next pass, 250 ms or less later. | F13; FIFO F12.9 |
| A holder hangs outside `go test` | The queue waits. The long-wait WARN of FIFO D19 names the holder from the slot records. A local-floor wait ends at its deadline. | FIFO D19; D13; D26 |
| The context of a waiter ends | The waiter removes its ticket. The run does not start. The signal outcome is `abandoned`. | D9; FIFO D15 |
| The local deadline passes at `enforce` | As above, with the outcome `abandoned`. The batch reports a host failure and writes no verdict record. The next batch runs the floor again. No process runs unserialized. | D26 |
| A local-floor command gets no k | It starts no process and returns a host failure. | D25 |
| The slot folder cannot be used | The FIFO D16 path: the WARN line, the abnormal event and a run at k. | D10 |
| A nested ask in one call chain | `ErrNested` at once. The run does not start, and the caller reports a plumbing error. | D11 |
| An ask from another goroutine of the same process | It waits in the queue, as an ask of another process does. | D11; F20 |
| The pool shrinks during a wave | A holder above the new pool keeps its slot until it releases. The next ask counts the new pool. | D14 |
| The stage changes while runs hold grants | For one run time, holders of the lock and holders of tokens do not see each other. | Section 7 |
| The policy is unreadable | The policy loader refuses, and the defaults apply, as for each key. The pool is then the default of D1. | `go/internal/policy/core.go:126-141` |
| The pool is above the CPU count of this host | The pool is the CPU count, and one WARN line prints. | D1 |

### 5.7 A worked example

Width 5, pool 12, stage `enforce`. The lane share is 2 (`Procs(14, 5)`), and the console share is 6.

| Time | Event | k | Free after | Queue after |
|---|---|---|---|---|
| t0 | Lane 1 cover pass gets its grant | 2 | 10 | empty |
| t1 | The local floor `make test-integration` gets its grant | 6 | 4 | empty |
| t2 | Lane 2 audit tier gets its grant | 2 | 2 | empty |
| t3 | Lane 3 cover pass gets its grant | 2 | 0 | empty |
| t4 | Lane 4 floor retake asks | 2 | 0 | lane 4 |
| t5 | Lane 5 floor pack asks | 2 | 0 | lane 4, lane 5 |
| t6 | Lane 1 releases, and lane 4 gets its grant | 2 | 0 | lane 5 |

At t1, the local floor runs `make test-integration` with `GOMAXPROCS=6`, so each `go test` under it runs at `-p 6` and `-parallel 6` (F21). Lane 5 starts when the next 2 slots free.

Now take the same moment at `off`, after slice 1. Lane 1 holds the lock at the holder share of 6, and lane 3 waits in the queue. The local floor runs at 6 with no ask. Lanes 2, 4 and 5 run at 2. The values add up to 18 against 14 cores. Before slice 1, the local floor ran at `-p 14` with no `GOMAXPROCS`, and the sum was 26 (synthesis from F5 to F9).

## 6. Shadow and the enforce bar

### 6.1 What the shadow records

At `shadow`, each floor run of section 5.5 takes up to k free slots and emits the take and the release of D18. T0 owns the frame of `evolve wave latency`, and its slice 1 accepts a measure that a later component adds (T0 D15 to D17). T1 adds `base.cpu_tokens` with these fields:

| Field | Meaning |
|---|---|
| `takes`, `n_by_source` | the take events of the wave, and the count of each source |
| `would_wait_share` | the share of takes with `would_wait` true |
| `deficit_p50`, `deficit_p90`, `deficit_max` | the deficit of the takes with `would_wait` true |
| `demand_peak` | the largest sum of the k of the runs in flight, from the take and release times |
| `held_ms_p90_by_source` | the hold time of each source |
| `cores_per_token_p90` | CPU-seconds of the run (T0 `HOST_TEST_RUSAGE`) over `held_ms` × k |
| `escapes` | floor `go test` processes with no take (6.2) |
| `open_holds` | takes with no release, of a process that is dead at the end of the wave |
| `take_ms_p99` | the time of one take, the cost that the shadow adds to a run |

The measure reads the take events of the cycle run dirs for the lane sources. It reads `.evolve/signals.ndjson` for the console sources, because their events have cycle 0 (D27).

The plan says "Enforce when p90 floor time does not rise in shadow" (plan, section 5). At `shadow` no take waits, so floor time can rise only through the cost of a take. This spec reads the rule in two parts. The shadow records the cost (`take_ms_p99`), and the keep rule of 6.3 compares the floor time at `enforce` with the shadow waves.

### 6.2 The bar for the flip

The bar needs these merges first: T0 slice S3 (the floor CPU and T0 D24), and T1 slices 1 to 4. The stage is `shadow` at the decision version of slice 4. A full wave is a wave whose first cycle ran at that version.

Two consecutive full waves must each meet all of these conditions:

1. Coverage 1.0: each floor `go test` of T0 `HOST_TEST_RUSAGE` pairs with a take of its source and cycle.
2. `escapes` is 0. A rusage line whose source and step have no T1 source counts as an escape.
3. `open_holds` is 0, and no slot file of the pool stays locked after the wave.
4. No wait ends with the outcome `unserialized`, and step A4 of `evolve wave checkin` reads OK.
5. `evolve stage verify gates.cpu_token_gate` returns `ready` on an intact chain.

The promotion numbers of the stage entry:

| Field | Value | Reason |
|---|---|---|
| `MaxEscapes` | 0 | G3 |
| `MaxFalseStops` | 0 | The pool stops no cycle. It delays a run. |
| `MinDecisions` | 200 | Wave 194 had 108 cover passes (T0, section 6.1), so two waves give about 216 takes of `build-floor` alone. |
| `WindowCycles` | 70 | Two times the 35 cycles of wave 194 (T3b, section 6.3) |

**Why two waves.** The task asks for two full waves of verified green shadow. The plan says that one wave is not enough, because waves 194 and 193 differ by 45.95 h of parks (plan, section 8). Two waves also give the noise band that the keep rule uses.

**The flip.** The stage change is a gate-configuration change, so the operator approves it. The console asks after the two waves, with their `base.cpu_tokens` values. The flip runs at a boundary with `evolve stage flip gates.cpu_token_gate` (shadow-stage contract, section 6.1). That verb does not exist yet: `go/cmd/evolve/cmd_stage.go:23-29` has only `verify`, `report` and `migrate`. Until it exists, the stage stays at `shadow`, and no slice edits `policy.json` to `enforce` by hand.

The flip of T4a comes after the shadow window of T1, and T4a slice 1 does not merge inside that window (T4a, section 6).

### 6.3 The keep rule after the flip

The first full wave at `enforce` must meet all of these conditions:

1. The p90 floor time of T0 D24 is at most the larger p90 of the two shadow waves.
2. No wait ends with the outcome `unserialized`, and step A4 reads OK.
3. The green floor retakes (`emitFloorRetakeGreen`, `build_floor_retake.go:96`) are at most the larger count of the shadow waves.
4. The p90 of the 15-minute load per core (T0 `load`) is at most the larger value of the shadow waves.
5. The p90 `wait_ms` of `local-floor` is at most 429 s, the p90 lock wait of wave 195 (F3).

Condition 3 counts the reds that a retake clears. A lower load must not raise them, and a rise is a sign of a starved run. Condition 5 keeps the landing from a queue that is worse than the old one slot gave a lane. If one condition fails, the console sets the stage back to `shadow` at the next boundary (section 7).

The larger p90 of two waves is the bound, not their mean. The two shadow waves give the spread of normal waves, and a strict bound on one number turns noise into a revert. This choice is a judgment. Q6 asks the operator to confirm it. The bound of condition 5 is a judgment too, and Q8 covers it.

### 6.4 Local evidence only

ADR-0177 moves each verify to the host, and GitHub CI runs only on the release PR (its decisions 2 and 13). So T1 reads no GitHub CI run.

- The takes, the waits, the holds and the escapes come from the signals in the local run dirs and in `.evolve/signals.ndjson`, through `evolve wave latency`.
- The `tokens` and `seconds` of each local floor tier come from the verdict records in `.evolve/local-ci/` (D28).
- The decision records and the verdict of `evolve stage verify` come from the local ledger.
- The floor time and the load come from T0, which reads only local records (T0, section 6).

## 7. Rollback

Set `gates.cpu_token_gate` to `shadow` or to `off` at a boundary. Both give back the one lock of the FIFO slice as the decider, and the holder share of each lane run. `shadow` keeps the ledger of takes, and `off` removes it. The item states the rollback as "the mode in .evolve/policy.json returns to the single verify lock". Both values meet it.

The cap of slice 1 has no stage, because a console run uses its k at each stage (D21). The rollback of the cap is the policy key `gates.cpu_token_console`. Its one home is [control-flags.md](control-flags.md). No revert of a landing unit is necessary.

No state migrates. The slot files stay, and the path at `off` does not read them. Old run dirs keep `HOST_CPU_TOKENS`, and a reader without the code skips it. A verdict record from before slice 1 has no `tokens`, and a reader takes that as "no cap".

A stage change while runs hold grants lets lock holders and token holders run beside each other, until the runs end (5.6). So change the stage only at a boundary, when the wave has stopped. T5a removes that quiet point later (Q7). To revert a slice, revert its landing unit through the local landing (ADR-0177, decisions 4 and 7).

## 8. Acceptance tests, red first

| Id | Test (behavior) | Red on the current tree because | Package | Slice |
|---|---|---|---|---|
| AT1 | The test sets pool 12, 14 CPUs and no fleet width. Each of the six pack steps of a local batch starts its process with `GOMAXPROCS=6`. The argv of `repo-contract` also holds `-p 6 -parallel 6`. The `make` steps get no `TEST_PARALLEL`. | `sysL2Command` adds nothing on the console (`cmd_integration_l2.go:29`, F7). | `cmd/evolve`, `integration` | 1 |
| AT2 | In the same batch, the compose gate steps and each affected package test start with `GOMAXPROCS=6`, and the package test argv holds `-p 6 -parallel 6`. The gate of the loop driver does the same. | As AT1. | `cmd/evolve` | 1 |
| AT3 | The ACS predicates of the batch run `go test -json` with `-p 6 -parallel 6` and `GOMAXPROCS=6`, through the seam `execCommand` (`runner.go:157`). A call with no k in its context keeps the lane share. | `RunIn` reads only the lane share (`runner.go:216`). | `acsrunner`, `cmd/evolve` | 1 |
| AT4 | The base-red attribution of the stop gate starts `go test` with `GOMAXPROCS=6`, through a fake runner behind `lanebudget.Runner`. A call with no k in its context keeps the lane share. | `Runner` reads only the lane share (`lanebudget.go:125-132`). | `lanebudget`, `cmd/evolve` | 1 |
| AT5 | A local-floor command with no k in its context starts no process and returns a host failure. | `sysL2Command` runs with any context. | `cmd/evolve` | 1 |
| AT6 | The parse refuses a pool of 0 and of -1, and it takes 64 on each host. With 14 CPUs injected: no value gives 12, and 64 gives 14 with one WARN line. The console shares are 6 and 7. With 2 CPUs injected: no value gives 1, and the console share is 1. | The key does not exist. | `policy`, `lanebudget` | 1 |
| AT7 | The loop driver builds one enforce actor. The pool changes from 12 to 8 between two gate calls. The first gate runs at `GOMAXPROCS=6` and the second at 4. | No run reads the pool. | `cmd/evolve` | 1 |
| AT8 | Each tier of a local verdict record keeps `tokens` 6. A rerun keeps the `tokens` of each kept tier and stamps the new tier. | `TierResult` has no `tokens` (`localci.go:25-30`, local-first S1). | `integration` | 1 |
| AT9 | `evolve wave suite` with a live wave, pool 12 and 14 CPUs injected runs `go test` with `-p 6 -parallel 6` and `GOMAXPROCS=6`. The test reads `HOST_VERIFY_LOCK_HELD` with `source` `wave-suite`, `tokens` 6 and `held_ms` back from `.evolve/signals.ndjson`. | `lanebudget.Args` adds nothing on the console, and the Observer has no center (`cmd_wave_suite.go:44`, `:51`, FIFO slice). | `cmd/evolve` | 1 |
| AT10 | A lane Observer with no `Tokens` emits the fields of the FIFO slice. A lane cover pass that holds the lock runs at the holder share. | Not red: a guard that slice 1 changes no lane run. | `verifylock`, `core` | 1 |
| AT11 | Pool 12: two requests of 8 run one after the other, and two requests of 4 run at once. | No pool exists. | `verifylock` | 2 |
| AT12 | A holder has 8 of 12. The head asks 8, and a later waiter asks 2. The later waiter does not start before the head. | No pool exists. | `verifylock` | 2 |
| AT13 | A child process holds 4 slots, and the test kills that child by its pid. A waiter of 12 gets its grant within 1 s. | No slot files exist. | `verifylock` | 2 |
| AT14 | The take function waits, with a long-wait mark of 100 ms. It gives one WARN that names the holder pid, and no run until the release. | No pool exists. | `verifylock` | 2 |
| AT15 | A call chain that holds a grant asks again, and the ask returns `ErrNested` at once. A second goroutine of the same process, with its own context, waits and gets its grant after the release. | No such check exists: a nested ask waits for ever. | `verifylock` | 2 |
| AT16 | A waiter with no ticket takes no slot while a live ticket exists. It takes its k slots when the queue is empty. | No pool exists. | `verifylock` | 2 |
| AT17 | At `shadow`, two runs of 8 with no lock start at once. The second take records `would_wait` true and `deficit` 4. | `HOST_CPU_TOKENS` does not exist. | `verifylock` | 2 |
| AT18 | A static test finds one take function, and the `shadow` and `enforce` paths both call it. | No take function exists. | `verifylock` | 2 |
| AT19 | At `shadow`, a local batch emits a take and a release of `HOST_CPU_TOKENS` for each command, with `source` `local-floor` and `tokens` 6. The test reads them back from `.evolve/signals.ndjson`. No command waits, and no ticket of `local-floor` enters the queue folder. | The local floor has no Observer and no take. | `cmd/evolve` | 2 |
| AT20 | The sandbox of a linked-worktree pane lets the pane lock a slot file in `evolve-verify.tokens`. | The grant holds only the lock file and its queue folder (`sandbox_paths.go:78-79`, FIFO slice). | `bridge` | 2 |
| AT21 | `gates.cpu_token_gate` is in the typed list of stage keys, and `evolve stage verify gates.cpu_token_gate` reads it. | The list holds only `gates.scan_cache_gate` (`stage_keys.go:17`). | `policy` | 2 |
| AT22 | At `enforce`, a floor retake asks after `integration-tier.lock`, and no `go test` starts before the grant. | The retake asks no pool (`build_floor_retake.go:79-104`). | `core` | 3 |
| AT23 | At `enforce`, both runs of the audit tier ask, and the argv carries `-p` equal to k. | The first try takes no lock (`tier.go:60-62`). | `ciparitygate` | 3 |
| AT24 | The floor pack asks `lanebudget.Current()` tokens with the source `build-floor-pack`. | The pack asks no pool (T4a AT14). | `core` | 3 |
| AT25 | A static guard finds each `go test` of the floor, the audit and the scan behind the helper of D23. | No helper exists. | `guards` | 3 |
| AT26 | `base.cpu_tokens` gives `escapes` 1 for a rusage line with no take, and 0 when the take exists. A console take in `.evolve/signals.ndjson` counts. | The measure does not exist. | `lanetime` | 3 |
| AT27 | At `enforce`, a lane cover pass at width 5 runs at k = 2, not at the holder share of 6. | The run always takes the holder share in the lock (`build_floor_reviewer.go:336`, FIFO slice). | `core` | 4 |
| AT28 | A spy behind the `StageActor` port acts when the stage is `enforce`. | No enforce path exists. | `cmd/evolve` | 4 |
| AT29 | The stage goes back to `off`. The one lock decides, and the holder share returns. | Not red: a guard for the rollback. | `core` | 4 |
| AT30 | At `enforce`, a child process holds each slot, and the test seam sets the local deadline to 100 ms. A local-floor command starts no process. It returns a host failure with the outcome `abandoned` within 1 s, and its WARN line names the holder pid. The batch writes no verdict record. | No deadline exists. | `cmd/evolve` | 4 |

**Mutation probes.**

1. Let a later waiter take free slots before the head: AT12 fails.
2. Put back a wait bound that starts the run: AT14 and AT30 fail.
3. Replace the slot files with a counter file: AT13 fails.
4. Remove `GOMAXPROCS` from the local-floor environment: AT1 fails.
5. Remove the k from the context of the compose gate: AT2 fails, because the command refuses (D25).
6. Let the local-floor command fall back to the lane share: AT5 fails.
7. Read the pool once when the env is built: AT7 fails.
8. Let the shadow path call its own take function: AT18 fails.
9. Check the nesting for each process: AT15 fails.
10. Let a waiter with no ticket take slots while a ticket is live: AT16 fails.
11. Give the wave-suite Observer a nil center: AT9 fails.

**The pins.** `TestShareFor_AHolderOnTheConsoleStaysUnbudgeted` (`lanebudget_test.go:391-396`) stays. Slice 1 does not change `ShareFor`. The local floor and the console suite never call it: they use `EnvFor` and `ArgsFor` with the console k. The note of `internal-lanebudget` changes, because its line 7 says that a console run changes nothing. No pin is deleted to make a floor green.

**Host-independent tests.** AT1, AT2, AT6, AT7, AT9 and AT19 inject the CPU count through the port of D25, not the CPUs of the runner (F17). So they pass on a GitHub runner with 2 CPUs.

## 9. Build slices

| Slice | Content | Tests | Needs |
|---|---|---|---|
| 1 | The cap: D1, D3 to D5, D21, D24, D25 and D28. Each command of the local floor and the console suite runs at the console k, read at each run. The field `tokens` of D19 on the events of `wave-suite`, and the wave role center for its Observer (D27). No ask, no take. | AT1 to AT10 | the FIFO slice; local-first S1 |
| 2 | The pool in `verifylock`, the stage key and `HOST_CPU_TOKENS`: D6 to D19 and the helper of D23. The sources that ask the lock take at `shadow`. The local floor takes at `shadow` with no wait, through an Observer with the integration role center (D27). The protected edits of 9.2. | AT11 to AT21 | slice 1; the operator approvals of 9.2 |
| 3 | The other sources of 5.5 take, the static guard of D23, and `base.cpu_tokens` in the frame of T0 | AT22 to AT26 | slice 2; T0 S1 and S3; the operator approvals of 9.2 |
| 4 | The enforce path, with the run share at `enforce` (D20) and the local deadline (D26). The stage entry with its scorer and its promotion numbers (6.2). | AT27 to AT30 | slice 3; the operator approvals of 9.2 |
| Shadow waves | Two full waves at `shadow` (6.2) | the conditions of 6.2 | slice 4 |
| The flip | `enforce` at a boundary, then the keep rule (6.3) | the conditions of 6.3 | the shadow waves; the operator |

Each slice lands through the landing path in force. At `local`, that is the local landing of ADR-0177, and no slice pushes to GitHub.

### 9.1 The first slice

**Slice 1: the console floors run at the console k.** It is a cap only (D24). It is small enough for one PR. The build has two parts: slice 1a is the local floor, and slice 1b is the wave suite.

**What it changes.** Each process of the local floor starts with `GOMAXPROCS=k`, and each direct `go test` argv also gets `-p k -parallel k`. The local floor here is the six pack steps, the compose gate and the package tests, through `sysL2Command`. It is also the ACS predicates through `acsrunner.RunIn`, and the base-red attribution through `baseattr.GoTestRunner`. `LocalCI` and the rerun verb of S1b build their pack from `L2Pack`, so they get the cap too. The console suite gets the same k, half the pool (D3), read from the policy at each run (D25).

**Where it changes.** Only console processes change: the batch verb, the rerun verb, the integration driver of the loop process (`cmd_loop_driver.go:154`) and the wave suite. A lane process sets no k, so each lane run keeps its share (AT10).

**What it does not change.** Slice 1 adds no ask, no ticket, no queue membership and no Observer for the local floor. The stage key does not exist yet. No lock user changes, so the never-unserialized guarantee of the FIFO slice stays as it is.

**The measure (D28).** After slice 1 lands, read `.evolve/local-ci/<commit>.json` of each local batch. Each tier shows `tokens` and `seconds`. Slice 1 adds no wait, so `seconds` is the run time of the tier. Q3 compares the `seconds` of `cover-changed` and `cover-strict` with the 1267.8 s of F10. For the wave suite, read `HOST_VERIFY_LOCK_HELD` with `source` `wave-suite` in `.evolve/signals.ndjson`.

The compose gate, the package tests, the predicates and the base-red attribution leave no record of k in slice 1. AT1 to AT5 prove their cap, and the takes of slice 2 record each one.

**A correction of revision 1.** Revision 1 said that slice 1 "changes behavior only on the console", and it put the local floor into the one FIFO slot. The lane build floor and the lane ACS suite use that slot, so the claim was false (F15). Revision 2 removes the ask.

**Dependency.** Slice 1 builds on two slices that are not on `main`. The FIFO slice gives `verifylock.Observer.Acquire` and the wave-suite Observer (`cmd_wave_suite.go:44`). The `Observer` of `origin/main` has `AcquireWithin` and no `Acquire` (`go/internal/verifylock/observer.go:14-21`). Local-first S1 gives `LocalCI` and its verdict record (`localci.go`, branch `cl/local-first-integration`). So both land first, and slice 1 starts from the main that holds them.

The rerun verb of S1b calls `env.localCI` (`cmd_integration_rerun.go:70`), so it gets the cap with no edit of its own.

The files (none is on the protected list of `integrity_surface.go` on `origin/main` 8c239d5e60):

- `go/internal/policy/routing_gates.go` and its test: the field `CPUTokenPool *int` with the key `cpu_token_pool` in `GatesPolicy`. It is a pointer, as `FloorRetakeBudget` is (`routing_gates.go:80`), so an explicit 0 reaches the check. The field `CPUTokenPool int` in `GatesConfig`, where 0 means the default of D1.
- `go/internal/policy/patch.go` and its test: `Policy.validate` refuses a pool below 1 (`patch.go:26-58`).
- `go/internal/lanebudget/lanebudget.go` and its test: `Pool(configured, cpus int, warn io.Writer) int` (D1), `ConsoleShare(pool, console, cpus int) int` (D3, D4, and the rollback key of section 7), `WithProcs`, `ProcsOf` and `ProcsFor` (D25). `Runner` takes k from `ProcsFor`.
- `go/internal/acsrunner/runner.go` and its test: `RunIn` takes k from `ProcsFor` (`runner.go:216`).
- `go/internal/integration/l2pack.go`, `batchtest.go`, `localci.go` and their tests: `L2Pack` takes the token function, each step sets k in its context, and `integration.TestOutcome` and `TierResult` get `Tokens` (D28).
- `go/internal/verifylock/observer.go` and its test: the field `Tokens` of `Observer`, and the field `tokens` of the three lock events when `Tokens` is above 0 (AT10).
- `go/internal/signalcenter/registry.go`: the field `tokens` in the descriptions of the three lock codes, which generate `docs/architecture/signal-codes.md`.
- `go/cmd/evolve/cmd_integration.go`, `cmd_integration_l2.go`, `cmd_integration_local.go`, `cmd_integration_stop.go`, `cmd_loop_driver.go` and their tests: the CPU port and the token function. Also the k of each entry point of D25, and the refusal of `sysL2Command` with no k (AT1 to AT8).
- `go/cmd/evolve/cmd_wave_suite.go` and its test: k at each run, `ArgsFor(k)` and `EnvFor(k)` in place of `lanebudget.Args`, and `Observer{Source: "wave-suite", Tokens: k, Signals: <wave role center>}` (AT9).
- `docs/architecture/packages/internal-lanebudget.md`, `internal-verifylock.md`, `internal-acsrunner.md`, `internal-integration.md`, `internal-policy.md`, `docs/architecture/control-flags.md` for the key, and the generated list of signal codes.

`cmd_integration_batch.go` stays out of slice 1, because it is protected (F19). The k comes from the entry points of D25, not from the batch verb. The FIFO slice changes the protected list, so the builder checks it again on the new main.

Slice 1 bounds the run of F10 at 6 tokens. It does not close item acceptance 3, "The local integration floor (L2Pack) asks the same semaphore". Slice 2 closes it at `shadow` (AT19), and slice 4 at `enforce` (AT30).

### 9.2 The protected edits of the later slices

Each row needs an operator approval before its slice merges, as FIFO questions 7 and 11 did (F19).

| Slice | File | Class (`integrity_surface.go`) | The edit | Why the slice needs it |
|---|---|---|---|---|
| 2 | `go/internal/bridge/sandbox_paths.go` | SandboxGuarantee (`:229`) | Grant the slot folder `evolve-verify.tokens` to a linked-worktree pane, beside the lock file and its queue folder (`:78-79`, FIFO slice). | With no grant, each lane take fails and takes the D10 path, so at `enforce` each lane runs outside the pool. AT20 tests it. |
| 2 | `go/internal/policy/stage_keys.go` | GateGuarantee (`:274`) | Add `gates.cpu_token_gate` to `gateStageKeys` (`:17`). | A stage key outside the typed list is a mode word (D15). AT21 tests it. |
| 2 | `go/internal/acssuite/acssuite.go` | AuditVerdictGuarantee (`:39`) | The take of `acs-suite` at `shadow`, and the console cap of `evolve acs suite`. | The suite is a source of 5.5. |
| 2 | `go/internal/core/build_floor_reviewer.go` | GateGuarantee (`:109`) | The take of `build-floor` at `shadow`. | The cover pass is a source of 5.5. |
| 3 | `go/internal/core/base_red_floor.go`, `repo_contract_floor.go`, `phase_bindings_selfcheck.go`; `go/internal/phases/audit/ciparitygate/`; `go/internal/phases/ship/repocontract.go`; `go/internal/guards/` | GateGuarantee and GuardGuarantee (`:285`, `:286`, `:204`, `:137`, `:293`, `:41`) | The takes of the lane sources of slice 3, and the static guard of D23. | Each one is a source of 5.5, and the guard is D23. |
| 4 | `go/internal/stageevidence/` | GateGuarantee (`:271`) | The stage entry with its scorer and its promotion numbers (6.2). | The flip bar needs a scorer. |

The flip verb is outside T1. It is a change of `go/cmd/evolve/cmd_stage` (`:275`), and the shadow-stage contract owns it (6.2).

## 10. Relations to the sibling components

| Component | What T1 gives it | What T1 needs from it |
|---|---|---|
| FIFO slice | The pool keeps its queue, tickets, liveness rule, holder record and signals (D6). | It must land before slice 1 (9.1). |
| T0 | The take signals as a measure, `base.cpu_tokens` (6.1). | S1 (the frame), S3 (the floor CPU and D24), and `load`. The bar of 6.2 needs them. |
| T2b | Each local verify and the compose gate run at the console k from slice 1. They take at `shadow` from slice 2, and from slice 4 each one waits for its tokens at `enforce`. This is T2b R-T1.1. | None. |
| T3b | `enforce` with FIFO tokens and no bypass. T3b S3 needs it. After T3b S3, T1 reads the floor CPU again to check the pool. | The source `audit-tier` on its rusage lines (T3b D29). |
| T4a | A request of k = `lanebudget.Current()` with the source `build-floor-pack` (slice 3). | The flip of T4a comes after the shadow window of T1. T4a slice 1 does not merge inside that window. |
| ADR-0177, local-first S1 and S1b | `LocalCI` and the rerun verb of S1b build their pack from `L2Pack`. So they get the cap from slice 1, and the take from slice 2. Each tier of the verdict record keeps `tokens` (D28). | S1 must land before slice 1 (9.1). |

## 11. Limits

- A token caps three values, not busy cores (F6). k test binaries at `GOMAXPROCS=k` can use up to k × k threads. The shadow measures `cores_per_token_p90`, and Q2 holds the decision.
- The split run of `make test-integration` runs beside its main run (F9). With one line in `go/.cover-split`, the local floor runs one more test binary than its `-p`.
- A `go test` that a person starts by hand on the console asks no token. Only the runs of section 5.5 ask (Q4).
- Memory is not a token. T0 reports the peak RSS of each floor, and the host has 64 GiB (F1).
- The 4 efficiency cores are slower, and a token can land on one (F1). A test cannot show this effect.
- The agents, tmux and Spotlight run outside the pool. The headroom of 2 cores is the estimate of the plan, and one sample does not size it (F4).
- At `shadow`, a lane run records the k of `enforce` but runs at the share of the FIFO slice (D20). So `would_wait` is a forecast with the hold times of today, not of `enforce`.
- A shadow of two waves shows that each consumer asks, in that sample. It does not prove that the floor time holds at `enforce`. The keep rule of 6.3 measures that.
- In slice 1, only the pack tiers record their k (D28). The compose gate, the package tests, the predicates and the base-red attribution record it from slice 2.
- The wave-suite Observer runs only while a wave is live (`cmd_wave_suite.go:32-50`, FIFO slice). A console suite with no live wave runs at k, but it emits no lock event.
- The derived regen of a landing runs `go run` of the `evolve` binary (`go/internal/core/ship_recovery.go:552-562`). It is a build, not a floor test run, and it stays outside the cap.
- A call chain that starts a new context below a grant hides the mark of D11. Its ask then waits behind its own caller. A local-floor wait ends at its deadline (D26), but a lane wait does not. The guard of D23 checks that each helper call gets the context of its caller.

## 12. Open questions

| Id | Question | Recommendation |
|---|---|---|
| Q1 | Can `integration-tier.lock` and its bypass of 5 minutes go after the flip? At `enforce`, a retake past the bypass still runs inside the pool. | Keep the lock until one wave at `enforce` passes 6.3. Then file an item to retire it. |
| Q2 | If `cores_per_token_p90` is far above 1, does the pool count measured cores in place of flags? | Decide after the shadow waves, with the values of 6.1. |
| Q3 | What does the local floor cost at 6 tokens, against the 1267.8 s of F10? | After slice 1, read the `seconds` of `cover-changed` and `cover-strict` at `tokens` 6 in `.evolve/local-ci/` (D28). Slice 1 has no wait, so `seconds` is the run time. The operator can raise the pool if the landing slows. |
| Q4 | Does the console need an `evolve` verb that runs a hand `go test` inside the pool? | Not in T1. Record the hand runs that the console starts during a wave first. |
| Q5 | The item names an incident record. Who writes it? | Answered on 2026-12-01: the record is staged in `dev/cl-local-first-s1b`, and F10 cites it. |
| Q6 | Is the larger p90 of two shadow waves the right bound for the keep rule? | Yes, as section 6.3 argues. The operator confirms it at the flip. |
| Q7 | T5a removes the quiet boundary. How does the stage change then? | Before T5a enforces, the stage change waits until no slot and no lock is held. |
| Q8 | Are 60 minutes for the local deadline (D26) and 429 s for condition 5 of 6.3 the right values? | Keep them until the shadow waves give the `deficit` and `held_ms` of `local-floor`. Then set the deadline from the p99 hold time of the lane sources. |
| Q9 | Does the operator approve the protected edits of 9.2? | Yes. Ask at the build of each slice, with the row of 9.2, as FIFO questions 7 and 11 did. |

**Item acceptance and its tests.**

| Acceptance line of the item | Test |
|---|---|
| 1. Two floors that ask more tokens than the pool holds run in FIFO order, and none runs unserialized | AT11, AT12, AT14, AT30 |
| 2. Each floor runs with `GOMAXPROCS=k` and `-p k`; a test reads the environment and the argv | AT1, AT2, AT3, AT4, AT9, AT23, AT27 |
| 3. The local integration floor asks the same semaphore | AT19, AT30; the cap of AT1 to AT5 comes first |
| 4. Shadow records the grant order, the wait and the granted k; enforce when p90 floor time does not rise | AT17, AT19, AT26; sections 6.2 and 6.3 |
| 5. Rollback: the mode returns to the single verify lock | AT29; section 7 |

## 13. Review round 1 and its dispositions

The critic review of revision 1 gave the verdict FAIL, with 9 findings. This revision accepts each finding. Two fixes differ from the text of the critic, and the reason of each is in the table.

| # | Severity | Finding, in short | Disposition | Where |
|---|---|---|---|---|
| 1 | HIGH | Slice 1 puts the local floor into the one lock slot, and its claim of "console only" is false. | Accepted. The console decision of 2026-12-01: slice 1 is a cap only. The take moves to slice 2, and the wait to slice 4 inside the pool. The claim is corrected. | F15, D24, D16, 9.1 |
| 2 | HIGH | The new Observers have no signal center, so the measure of slice 1 does not exist. | Accepted, with a change. Slice 1 has no Observer for the local floor, so its measure is the `tokens` and `seconds` of each tier of the verdict record. The wave-suite Observer gets the wave role center. The local-floor Observer of slice 2 gets the integration role center. Each test reads the event back. | F16, D27, D28, AT8, AT9, AT19 |
| 3 | MEDIUM | The pool check and default depend on the host. | Accepted. The parse checks only pool >= 1. Use clamps to the CPU count with a WARN. The default is `max(1, CPUs - 2)`. The tests inject the CPU count. | F17, D1, AT6 |
| 4 | MEDIUM | The ACS predicates and the base-red attribution escape slice 1. | Accepted. Both get the cap in slice 1 through the context of D25, with no edit of `baseattr`. Each one is a source of 5.5. | F8, D25, AT3, AT4 |
| 5 | MEDIUM | The local floor can wait for ever behind a hung holder. | Accepted, with a change. The deadline is on the ask of the local floor, not on the batch verb. The batch verb is protected (F19), and the gate of the loop driver asks too. AT30 tests the ask that each entry point makes. | F18, D26, AT30 |
| 6 | MEDIUM | Slice 2 has no sandbox grant for the slot folder. | Accepted. | 9.2, AT20 |
| 7 | MEDIUM | Slice 2 edits the protected `stage_keys.go` with no named approval. | Accepted. Section 9.2 also names four more protected edits of slices 2 to 4. | 9.2, AT21 |
| 8 | MEDIUM | `ErrNested` for each process is false, and a waiter with no ticket can starve the head. | Accepted. | F20, D11, 5.3, AT15, AT16 |
| 9 | LOW | `MakeArgsFor` and `TEST_PARALLEL` rest on a wrong reason; two files are missing from the list; the pool is read once for each actor. | Accepted. `GOMAXPROCS` alone goes to `make`. A direct `go test` keeps `-p k -parallel k`, for the reason in 5.2. `registry.go` and `patch.go` are on the list. Each entry point reads the pool at each run. | F21, D5, D25, 9.1, AT7 |
