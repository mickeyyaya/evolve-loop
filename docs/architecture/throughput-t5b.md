# Throughput T5b: the Linux-portable packages run on a Linux host that an evolve verb reaches over ssh

> - **Plan:** `docs/plans/pipeline-throughput-10x-2026-11.md`, sections 4, 5 (D6, D10), 6.1, 6.2 (T5b), 7, 8 and 10 (Q2). The plan is in PR #1967 and is not yet on `main`.
> - **Research:** `docs/research/pipeline-throughput-10x-2026-11.md` (PR #1967), findings F1.7, F5.3, P3.3, P3.4, P5.3 and P5.4, and requirement R12.
> - **Inbox item:** `throughput-t5b-linux-runners`, in the console queue. The console keeps it in the file `console-queue/10x-items/throughput-t5b-linux-runners.json` of its session scratchpad (sha256 `9508125d51f2fd155b950c53ac8513fdc4704ded0623c59f99c1e321ec155b6a`, read 2026-12-01). §9 quotes its rows.
> - **ADR:** ADR-0177 `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md` (worktree `cl-local-first-s1b`, proposed, not yet on `main`).
> - **Local-first design:** the spec `docs/architecture/local-first-integration.md` and the plan `docs/plans/local-first-integration-2026-12.md` of ADR-0177. Below, "LF spec" and "LF plan" name them.
> - **New ADR:** none for slices S1 to S3, because they only read records. Before S4, a new ADR amends ADR-0177 decisions 9 and 10 and LF plan D13. It names the Linux host as a local tier that is not GitHub, and it keeps the rule that GitHub receives only official releases. Slice S4 also adds a stage key under the shadow rules of [ADR-0167](adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md).
>
> Sibling specs, not yet on `main`:
>
> - `docs/architecture/throughput-t0.md` (worktree `cl-10x-t0-measurement`): the burn per ship.
> - `docs/architecture/throughput-t3b.md` (worktree `cl-10x-t3b-same-tree-reuse`): the verdict store.
> - `docs/architecture/throughput-t3d.md` (worktree `cl-10x-t3d-darwin-margin`): the darwin set and the shards.
> - `docs/architecture/throughput-t5a.md` (worktree `cl-10x-t5a-continuous-admission`): X(N).
>
> **Status:** proposed, revision 2 (2026-12-01). Revision 2 answers the round-1 review. The share verb reads the real artifact of 422 lines (L5, LR4). The seat figure reads each timestamp with its own offset (L16, §6.4). This file has no code. Each new type, field, verb, signal code and policy key below is a design name.
>
> **Terms used throughout:**
>
> - **Darwin set:** the packages in `go/.darwin-set`. Their code or tests differ on macOS. A generator writes the file, and a check fails when it is stale (L3).
> - **Portable package:** a package that the route decider sends to Linux. §5.2 gives the rules.
> - **Route:** the host class of one package in one floor: `mac` or `linux`.
> - **Linux host:** one Linux machine that the operator rents or owns. An evolve verb reaches it over ssh. It is not a GitHub runner.
> - **Executor:** the code that sends a tree to the Linux host, runs the tests there and returns the records.
> - **Pair:** the Mac verdict and the Linux verdict of one package on one tree, with one test command.
> - **Agreement:** a pair whose two package verdicts are equal.
> - **Escape:** a portable package that is green on Linux and red on the Mac on the same tree.
> - **Off, shadow, enforce:** the values of the new stage key `runners.linux.stage` (slice S4). At `shadow` the Mac runs each package and decides. The Linux host runs the portable packages beside it and only records.
> - **Spend figure:** the cost per ship and per month of the Linux host, and the seats of each LLM family. The operator approves it before any spend (Q2). §6 of this spec is its one home.
> - **Tier:** one `make` recipe of the floor, such as `test-integration` or `test-e2e`. A rusage stream can hold the lines of more than one tier.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Options, scored](#4-options-scored)
5. [The design](#5-the-design)
6. [The spend figure for the operator](#6-the-spend-figure-for-the-operator)
7. [Shadow measurement and the enforce bar](#7-shadow-measurement-and-the-enforce-bar)
8. [Rollback](#8-rollback)
9. [Red-first acceptance tests](#9-red-first-acceptance-tests)
10. [Build slices](#10-build-slices)
11. [Requirements on the sibling components](#11-requirements-on-the-sibling-components)
12. [Guards](#12-guards)
13. [Limits](#13-limits)
14. [Departures from the plan and the item](#14-departures-from-the-plan-and-the-item)
15. [Open questions](#15-open-questions)

## 1. Request

The operator answered the console on 2026-12-01: "Yes, follow your recommendation". The console brief of that answer records operator decision Q2 of 2026-12-01: yes to width beyond 5 slots and to Linux runners, "applied narrowly: design now; NO spend until the operator confirms a concrete figure". The figure must give the cost per ship and per month, and the seat and quota plan per LLM family, from measured or cited numbers.

The plan states the gap of T5b: "The Mac cannot carry the test load at 6 ships per hour: about 29 cores are needed against 14" (plan §6.2, T5b). Plan D10 sets the order: "Width grows one slot at a time while the USL curve rises. Linux runners and a seat plan come before slot 6."

ADR-0177 holds. GitHub main moves only at an official release (its decisions 2 and 13). So GitHub-hosted runners and remote GitHub CI cannot run between releases, and the evidence of T5b is local.

## 2. Goals

| Goal | Measure | Before | Target |
|---|---|---|---|
| G1 | The Linux-portable share, from code | measured by hand once (L5) | one verb prints it for any rusage stream, over each tier in the stream (S1) |
| G2 | The spend figure for Q2 | not produced | one verb prints it from measured records (S3), and §6 gives the current figure |
| G3 | Verdict agreement of each portable package | 0 pairs (L10) | at least `min_pairs` pairs and 0 disagreements before the package leaves the Mac (§7) |
| G4 | Host cores for test runs at 6 ships per hour | 28.8 needed against 14 (L2) | at most 12 tokens on the Mac (T1), the rest on the Linux host (§6.3) |
| G5 | Darwin-set packages on the Mac | all | all, at each stage (AT2, AT25) |
| G6 | Spend before the operator answers Q2 | 0 | 0: no slice before S4 connects a host (LR17) |
| G7 | Steps of a rollback | not applicable | one policy value, and the next floor runs each package on the Mac |

G5, G6 and G7 are safety goals. They hold from the first slice that wires them. G4 is the gain, and it shows only at enforce.

## 3. The problem, with measured evidence

Each finding has a source. "Synthesis" marks our inference. The ids L1 to L16 do not clash with the ids of the research (F, P) or of the sibling specs (M, B, F, D).

**L1** The host is an Apple M4 Pro with 14 cores (10 performance, 4 efficiency) and 68,719,476,736 bytes of memory (`sysctl -n hw.ncpu hw.perflevel0.physicalcpu hw.perflevel1.physicalcpu hw.memsize machdep.cpu.brand_string`, 2026-12-01). At 2026-12-01T03:03:47Z, `sysctl -n vm.loadavg` printed `{ 71.53 67.28 55.60 }`. In wave 194 the 15-minute load average reached 37.73 (research F1.7).
*Implication:* the host has no free core today. A Linux VM on this host adds no core.

**L2** The synthesized report sizes the demand: "After the first four steps, test time falls to about 0.84 hours per ship. At 6 ships an hour that is about 5 concurrent runs. With 4 cores per run and a utilization target of 0.7, that needs about 7 run slots, or 29 cores, against 14" (`.evolve/evidence/throughput/report.md:146` in worktree `cl-throughput-10x`).
*Implication:* the demand is 0.84 × 4 = 3.36 core-hours of test runs per ship, and 3.36 / 0.7 = 4.8 cores for each ship per hour. At 12 tokens (T1) the Mac alone carries 12 / 4.8 = 2.5 ships per hour. Synthesis. The 0.84 is an estimate, not a measure.

**L3** `go/.darwin-set:6-26` lists 21 packages. `ciparity.DarwinPackages` writes them (`go/internal/ciparity/darwin_set.go:37-64`). A package joins the set when one of these holds:

- its file list differs between `GOOS=darwin` and `GOOS=linux` (`darwinSensitive`, `:74-93`);
- a non-test file names `sandbox-exec` (`:119`);
- a file has a positive `darwin` build constraint (`namesDarwin`, `:128-136`);
- a file reads `runtime.GOOS`, except in a comparison with a literal that is neither `darwin` nor `linux` (`branchesOnDarwin`, `:152-183`).

`SyncDarwinSet` checks or writes the file (`:220-244`). The verb is `evolve ci darwin-set <generate|check>` (`go/cmd/evolve/cmd_derived_sync.go:16`, `:35-40`; `go/internal/cli/landcmd/cmd_ci.go:127-128`).
*Implication:* the set comes from the code, and a stale file fails a check. The scan finds a code branch on darwin. It cannot find a test that fails on one host for a host reason, such as a tool version, a path or the timing. Only a pair finds that (L10).

**L4** `go list -tags integration ./...` in this worktree printed 414 packages on 2026-12-01. Two are under `acs/`, and the integration recipe drops them (`go/Makefile:149`). Of the other 412, 409 have test files. All 21 darwin-set packages have test files. One more package, `internal/phases/ship/shiptest`, is a cover split of `internal/phases/ship` (`go/.cover-split`), and `coversplit.Plan` runs it beside its target (`go/internal/coversplit/coversplit.go:78-99`).
*Implication:* with the split rule of LR3, 22 tested packages route to the Mac and 387 of 409 route to Linux: 94.6% by count.

**L5** The Linux job "build + test (Go 1.23, ubuntu, every package and every gate)" of run 46452474337 ran at commit `8c239d5e60f2`, the base of this worktree. Its host line gives 4 CPUs and 16,463,388,672 bytes. Its artifact `coverage-ubuntu-latest-go1.23` holds `test-rusage.ndjson`. The console keeps a copy in its session scratchpad: `t3d-artifact/linux/test-rusage.ndjson`, 88,696 bytes, 422 lines, sha256 `f11cdfc7fceb644bd4a0353a3209b8d72192fde0acba0c5a40d878068bcf33d4` (`wc -l` and `shasum -a 256`, 2026-12-01).

Two steps of the job write to that one file:

- The integration step sets `TESTRUSAGE_OUT` to `go/test-rusage.ndjson` (`.github/workflows/go.yml:47`) and runs `make test-integration` (`:52`). It writes lines 1 to 409.
- The e2e step sets the same `TESTRUSAGE_OUT` (`:91`) and runs `make test-e2e` (`:92`). It appends lines 410 to 422.

The rusage line has no tier field (`go/cmd/testrusage/main.go:43-55`). Only the order of the two steps puts the integration lines first. A `jq` read of the copy, with the routes of §5.2, gives these sums of user plus system CPU (2026-12-01):

| Lines | Route | Packages | Runs (lines) | CPU (s) | CPU share | Wall sum (s) |
|---|---|--:|--:|--:|--:|--:|
| 1 to 422, both tiers | `mac`: the darwin set and its split | 22 | 26 | 1041.99 | 35.4% | 887.58 |
| 1 to 422, both tiers | `linux`: the portable packages | 388 | 396 | 1905.46 | 64.6% | 1776.43 |
| 1 to 422, both tiers | Total | 410 | 422 | 2947.45 | | 2664.01 |
| 1 to 409, integration | `mac` | 22 | 22 | 848.50 | 30.8% | 720.03 |
| 1 to 409, integration | `linux` | 387 | 387 | 1902.86 | 69.2% | 1773.80 |
| 1 to 409, integration | Total | 409 | 409 | 2751.36 | | 2493.83 |

No line has the note `rusage: unavailable`, and each darwin-set directory has a run. The largest `mac` binaries are `cmd/evolve` (354.97 s), `internal/bridge` (185.43 s), `internal/phases/ship` (158.87 s) and `internal/core` (132.11 s). The largest `linux` binaries are `internal/contractmutants` (339.23 s), `internal/ciparity` (250.37 s), `internal/phases/audit` (163.81 s) and `internal/testaudit` (132.02 s).

The 13 e2e lines hold 196.08 CPU-s, and 98.7% of it is in the darwin set. Their largest line is a second run of `cmd/evolve` (193.48 CPU-s). The e2e step adds one package, `test/e2e`.
*Implication:* the Linux share is 0.646 of the CPU of both tiers and 0.692 of the CPU of the integration tier alone. A share for Q2 must name the tiers of its stream. The e2e tier stays on the Mac, and the Linux part of both tiers is still 1902.86 / 2947.45 = 0.646.

**L6** The macOS job of the same run (try 2) ran only the 22 `mac` binaries. They used 3402.78 CPU-s on a runner with 3 CPUs, against 848.50 CPU-s on the Linux runner: 4.01 times. T3d F8 reports the cause for `cmd/evolve`: its system time on macOS is 12.4 times the Linux value.
*Implication:* the share of L5 is a Linux share. On this host the share is not measured. A boundary run with `TEST_RUSAGE=1` measures it with no spend (§10, S2).

**L7** Each of the 22 shared binaries passed on both jobs. The Linux stream has 411 package `pass` events, 1 `skip` and 0 `fail`. The macOS stream has 22 `pass`. The macOS job runs only the darwin set (`go.yml:151-153`, `:179-187`).
*Implication:* no record holds a Mac verdict of a portable package. Agreement starts at 0 pairs.

**L8** A full Linux run of the portable set costs 1902.86 CPU-s, or 0.529 core-hours (L5). The portable part of the demand of L2 is 3.36 × 0.646 = 2.17 to 3.36 × 0.692 = 2.33 core-hours per ship (synthesis).
*Implication:* the demand of L2 equals about 4.1 to 4.4 full portable runs per ship. The plan says that each landed change "is verified at least four times on nearly the same tree" (plan §6.2, T3b). The two figures agree. Synthesis.

**L9** ADR-0177 rules out GitHub CI between releases:

- GitHub main moves only at an official release (decision 2).
- Each GitHub CI job maps to a local tier, "except the Go tests on Linux" (decision 9).
- "A test that fails only on Linux shows at the release PR" (decision 10).
- The record rejects "a self-hosted runner on the host", because it competes for the 14 cores and keeps PRs and pushes (its "Rejected" list).

LF plan D13 says: "No local tier runs a Go test on Linux". Its Q4 lists Linux runners as option (c), under 10x Q2. The LF spec says that T5b runners "are also a control for the Linux gap" (`local-first-integration.md:367`).
*Implication:* the Linux host is a machine that an evolve verb reaches directly, and its records are local evidence. T5b also closes the Linux gap of ADR-0177 for each portable package.

**L10** The release PR runs the ubuntu job over each package with `TEST_JSON: test-integration.json` (`go.yml:43-52`). At `local`, the `release` profile of the local floor runs the same tree on darwin (ADR-0177 decision 8).
*Implication:* each release gives one Mac verdict and one Linux verdict of each portable package, with no new spend. That is the first source of pairs.

**L11** The test host of CI has these properties:

- The ubuntu job sets `TESTHOST_REQUIRED_TOOLS: tmux,git` (`go.yml:48`).
- `go/go.mod:3` names `go 1.23`.
- The test environment is the 12 names of `ciparity.CIEnvAllowlist` (`go/internal/ciparity/cienv.go:5-8`), and `CIEnv` keeps only those names (`:10-24`).
- Some tests read files outside `go/`. For example, `go/internal/ciparity/macos_weekly_test.go:32` reads a file under `.github/workflows`.

*Implication:* the Linux host needs `git`, `tmux` and the Go toolchain of `go.mod`. It needs the whole tracked tree, not only `go/`.

**L12** The tracked tree of this worktree is 20,549 files and 152.9 MB. `go/` is 10,250 files and 91.5 MB (`git ls-files` with `stat`, 2026-12-01). The hub store `.repo.git` is 2.2 GB (`du -sh`).
*Implication:* a first sync moves the hub history once. Each later sync moves only new objects and the diff of the worktree.

**L13** On this host, `docker` is installed, but the daemon did not answer on 2026-12-01 ("Cannot connect to the Docker daemon"). `colima`, `limactl`, `orb`, `tart`, `podman`, `multipass`, `vfkit` and `utmctl` are absent (`command -v`, 2026-12-01). `ssh` and `rsync` are in `/usr/bin`. LF plan F2.14 reports the same Docker state.
*Implication:* a Linux VM on this host needs a new tool, and it adds no core (L1).

**L14** No package of the module runs a command over ssh. `evolve code find ssh` (2026-12-01) found only a credential test of the bridge and test helpers. `evolve code find GOCACHEPROG` found no result.
*Implication:* the executor is new code. No part of it exists to reuse.

**L15** These parts exist and S1 reuses them:

- `covchanged.ParsePackageSet` parses a package set file into a set of directories (`go/internal/covchanged/packageset.go:12-29`).
- `coversplit.Parse`, `coversplit.Load` and `coversplit.Split{Package, Target}` read `go/.cover-split` (`coversplit.go:16-20`, `:28`, `:54`). `coversplit.Merge` joins cover profiles (`:124`).
- `citelemetry` decodes rusage lines through the unexported `rusageRecord` and `decodeLines` (`go/internal/citelemetry/packages.go:38-49`, `go/internal/citelemetry/parse.go:75`). The line shape is `Record` of `go/cmd/testrusage/main.go:43-55`, in a `main` package. `go/cmd/testlatency/cpujudge.go:20-24` holds a third copy.
- `ciSubverbRunner` registers the `evolve ci` sub-verbs `watch`, `telemetry` and `darwin-set` (`go/internal/cli/landcmd/cmd_ci.go:119-131`).

*Implication:* S1 needs one exported rusage decoder. The three copies of the line shape are a cleanup for T0, which adds the package `rusage` (T0 D10).

**L16** Two record sets give the facts below. The quota readings are `runtime/.evolve/usage-history.ndjson`, 2,009 lines. The lane calls are `runtime/.evolve/runs/cycle-*/llm-calls.ndjson`, 3,586 lines in 290 cycle directories. Each `observed_at` is read with its own offset: 1,785 lines end in `+08:00` and 224 lines end in `Z`, which is UTC. A call is in an interval when its `ts` is in the closed interval, and model-minutes are the sum of `duration_ms` / 60,000. Each value comes from `jq` over the two files (2026-12-01).

- Read as UTC, the 60 Claude "all models" readings from 2026-11-21 to 2026-11-30 only rise in each weekly window (11, 29 and 20 readings). A read that takes each `Z` stamp as `+08:00` time makes 5 falls. An example is 13% then 5% in the window that ends 2026-12-06T13:00Z. Round 1 of this spec made that error.
- At 2026-11-30T13:27:12Z the Claude window "all models" stood at 27%, with a reset at 2026-12-06T13:00Z.
- In the lane calls, the `claude` family has one CLI: `claude-tmux` has 3,219 calls, `agy-tmux` 275 and `agy-claude-tmux` 92. All 3,219 `claude-tmux` calls have `seat_login: "isolated"`. No reading names its account or its plan tier.
- Wave 194 (cycles 2687 to 2721) has 414 `claude-tmux` calls with 1,748.81 model-minutes, from 2026-11-28T15:07Z to 2026-11-29T22:10Z. These are the `claude` values of T0 §5.5.

The intervals of the Claude window:

| Interval (UTC) | Why this interval | Window rise | `claude-tmux` calls | Model-minutes | Per percent | Sonnet share of the minutes |
|---|---|--:|--:|--:|--:|--:|
| 2026-11-23T13:02:49Z to 2026-11-29T10:07:01Z | the first and the last reading of the window that ended 2026-11-29T13:00Z | 8% to 78% | 1,069 | 2,878.33 | 41.12 | 0.752 |
| 2026-11-28T15:06:34Z to 2026-11-29T10:07:01Z | the last reading before the first call of wave 194, to the last reading of the window | 55% to 78% | 354 | 1,073.48 | 46.67 | 0.749 |
| 2026-11-29T13:49:09Z to 2026-11-30T13:27:12Z | the first and the latest reading of the window that ends 2026-12-06T13:00Z | 2% to 27% | 272 | 1,825.77 | 73.03 | 0.902 |

The `agy` windows:

- The `agy` weekly window "GEMINI MODELS" rose from 46.63% at 2026-11-28T01:18:55Z to 100% at 2026-11-29T00:57:20Z. It stayed at 100% at each later reading to 2026-11-30T13:14:01Z. In that rise, `agy-tmux` made 49 calls, all measured, with 835.52 model-minutes: 15.66 per percent.
- The series of that window also falls between some readings, for example 47.67% at 2026-11-27T15:39:35Z, then 46.63%. It gives no `resets_at`. So the window is not a fixed week, and the value per percent is not citable.
- The `agy` window "CLAUDE AND GPT MODELS" stood at 100% at each reading from 2026-11-28T12:22:11Z to 2026-11-30T13:14:01Z.

T0 gives the burn per ship of wave 194 (T0 spec §5.5):

- `claude`: 109.30 model-minutes and 1,373,595.6 fresh tokens per ship, citable.
- `agy`: 24.98 model-minutes per ship, not citable, because only 25 of 30 calls were measured.

*Implication:* one percent of the Claude window held 41.1 to 73.0 lane model-minutes. The value depends on the mix of models: the later window has more Sonnet minutes (0.902 against 0.752). It also depends on use of the same account outside the lanes, such as the console, which the records do not show. The join of a reading to the lanes is by time only, so 4,112 to 7,303 lane model-minutes for each seat window is an estimate. The Gemini window of `agy` ran out about 10 hours into wave 194. Synthesis.

## 4. Options, scored

The component note asks for at least four runner hosts. Each option runs the portable packages.

| Option | What it does |
|---|---|
| O1. A Linux host over ssh | An evolve verb sends the tree to one Linux machine that the operator rents or owns. It runs the portable packages there and brings back the records. |
| O2. A Linux VM on this Mac | The same executor, but the host is a Linux guest of the Apple Virtualization framework on this Mac. |
| O3. A remote build-execution service | A service that implements the Remote Execution API, such as BuildBuddy, runs each test action. |
| O4. GitHub-hosted runners | The ubuntu job of `go.yml` runs the portable packages for each landing. |

Each score is from 1 (bad) to 5 (good). The scores are our judgment, and the reasons are below the table.

| Criterion | O1 | O2 | O3 | O4 |
|---|---|---|---|---|
| C1 Adds cores to the test pool (G4) | 5 | 1 | 5 | 5 |
| C2 Evidence before spend | 4 | 5 | 2 | 2 |
| C3 Fit with ADR-0177 | 5 | 5 | 4 | 1 |
| C4 Verdict fidelity: the same `go test` command, flags and tree | 5 | 5 | 2 | 5 |
| C5 Size of change and reuse of built parts | 3 | 3 | 1 | 4 |
| C6 Reversibility | 5 | 5 | 3 | 4 |
| C7 Operating risk: secrets, reach, cost leak | 3 | 4 | 2 | 4 |
| **Total** | **30** | **28** | **19** | **25** |

C1 is the purpose of T5b, and C3 is a decided ADR. So an option with a score of 1 on C1 or on C3 cannot win, whatever its total.

**Why each score.**

- **O1.** Cores are what the operator buys (C1). Slices S1 to S3 and the release pairs of L10 need no spend, but the shadow of S4 needs the host (C2). The host is not GitHub, and its records are local (C3). The command is the canonical command of T3b D12, on Linux (C4). The executor is new (L14), and a copy of the tree sits on a networked host, so C5 and C7 are 3.
- **O2.** It adds no core: `hw.ncpu` is 14 (L1), and a guest shares the same cores. It fails C1. Its use is a Linux verdict at no cost. But it adds load to a host at a load average of 71.53 (L1), and it needs a tool that is not installed (L13).
- **O3.** The go command has no client of the Remote Execution API. The research lists "The go command has no REAPI remote execution" (`.evolve/evidence/throughput/capacity_queueing.md:67` in worktree `cl-throughput-10x`). A move to Bazel is design C of the plan, which scored 14 of 35 (plan §4). A test action in a sandbox also loses the files outside `go/` that tests read (L11). BuildBuddy lists "Up to 80 cores" for Personal and "Up to 800" for Team, with other prices by quote ([BuildBuddy pricing](https://www.buildbuddy.io/pricing), read 2026-12-01).
- **O4.** ADR-0177 moves GitHub main only at a release and rejects remote CI on each landing (L9). It fails C3. Its one use is the ubuntu job of the release PR, which T5b reads as free pairs (L10, LR7).

**Why O1 wins.** It is the only option that adds cores and fits ADR-0177. It runs the same command on the same tree, so a pair compares like with like. O2 and O4 keep a role. O4 gives the release pairs. O2 stays a fallback source of pairs if the operator answers Q2 with no spend.

**What changes our mind.**

- The Mac share of S2 can show that the darwin set holds more than half of the host test CPU. Then a second Mac that runs every package beats a Linux host, and we return to the operator with that option.
- If the pairs show disagreements in many packages, the scan of L3 misses host differences. The stage then stays at `shadow`, and we extend the scan.
- If X(N) of T5a stops its rise before slot 6, the host has no use, and T5b stops after S3.
- If the burn per ship after T4 shows that quota binds before cores, the seats come first and the host waits (§6.4).

## 5. The design

### 5.1 Overview

At each floor, the route decider gives each package a route. At `shadow`, the Mac runs each package as today and decides. At the same time, the executor runs the `linux` packages of the same tree on the Linux host. It writes one pair record for each package. At `enforce`, a package with enough agreeing pairs runs only on Linux. The floor joins the two verdicts, the two `-json` streams and the two cover profiles.

```mermaid
flowchart TD
  F["floor: the packages of its tier"] --> R{"runnerroute.Classify (S1)"}
  R -->|"darwin_set, split_of_mac, pinned (S4)"| M["Mac: go test, T1 tokens"]
  R -->|"portable"| P{"stage (S4)"}
  P -->|off| M
  P -->|shadow| B["Mac runs it and decides"]
  B --> M
  P -->|shadow| X["executor: Linux host over ssh"]
  X --> PR[("pair record: Mac verdict, Linux verdict")]
  P -->|"enforce, proven (S5)"| X2["executor: Linux host only"]
  P -->|"enforce, unproven (S5)"| M
  X2 -->|"infra failure"| M
  X2 --> J["join: verdict AND, streams, coversplit.Merge"]
  M --> J
```

### 5.2 The route decider

The decider is a set of pure functions in the new leaf package `go/internal/runnerroute`. The package imports only the standard library (AT5). The shapes are design names.

```go
package runnerroute

type Route string // "mac", "linux"

type Rule string // "darwin_set", "split_of_mac", "portable"; "pinned" from S4; "unproven" from S5

type Sets struct {
    Darwin map[string]bool   // directories from go/.darwin-set
    Splits map[string]string // split directory -> target directory, from go/.cover-split
}

type Decision struct {
    Package string
    Route   Route
    Rule    Rule
}

func Classify(pkg string, s Sets) Decision

type Usage struct {
    CPUSeconds, WallSeconds float64
    Unavailable             bool // the line has the note "rusage: unavailable"
}

type Share struct {
    Packages    map[Route]int     `json:"packages"`
    Runs        map[Route]int     `json:"runs"`
    CPU         map[Route]float64 `json:"cpu_s"`
    Wall        map[Route]float64 `json:"wall_s"`
    Unavailable map[Route]int     `json:"unavailable"`
    Absent      []string          `json:"absent"` // darwin-set directories with no run in the stream
}

func Summarize(decisions []Decision, runs map[string][]Usage, s Sets) Share
```

S4 adds the field `Pinned map[string]bool` to `Sets`, from `runners.linux.pin_mac`. S1 has no producer of a pin, so S1 does not add the field or rule 3.

**The rules.** `Classify` checks them in this order, and the first rule that matches decides:

| Order | Rule | Condition | Route |
|---|---|---|---|
| 1 | `darwin_set` | the directory is in the darwin set | `mac` |
| 2 | `split_of_mac` | the directory is a split, and its target routes to `mac` by any rule. `Classify` decides the target first. | `mac` |
| 3 | `pinned` (S4) | the directory is in the pin list | `mac` |
| 4 | `unproven` (S5) | the package has fewer than `min_pairs` agreeing pairs | `mac` |
| 5 | `portable` | each other case | `linux` |

**The directory names.** Each directory is module-relative with no `./` prefix:

- `ParsePackageSet` cleans the prefix off each line of the darwin set (`go/internal/covchanged/packageset.go:19`).
- `coversplit.Parse` keeps the prefix in `Split.Package` and `Split.Target` (`go/internal/coversplit/coversplit.go:44`), and `isPackageDir` requires it (`:49`). The verb strips `./` from both before it fills `Sets.Splits`.
- The `package` field of a rusage line is module-relative with no prefix (`packageName`, `go/cmd/testrusage/main.go:139`).

**Rule 4.** It needs the pair records, so S5 adds it in a second function `Admit(pkg string, s Sets, pairs map[string]int, minPairs int) Decision`. For a split, `Admit` applies rule 4 to the target. So a split and its target always get one route (LR3, AT25). `Classify` stays the static route, and the share verb of S1 prints the static share.

### 5.3 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| LR1 | The route of a package has one home: `runnerroute.Classify`, with the rules of §5.2. Each runner of a floor asks it. | ADR-0167 rule S5: one predicate for one rule. T5a CA3 uses the same pattern. | The rule inside each runner: two copies drift. A hand list of Linux packages: it goes stale, and the darwin set is checked (L3). |
| LR2 | The darwin set stays the generated `go/.darwin-set`. T5b reads it with `covchanged.ParsePackageSet`. T5b does not change the scan. | L3, L15 | A second scan in `runnerroute`: two homes for one rule. |
| LR3 | A cover split routes with its target. `internal/phases/ship/shiptest` stays on the Mac while `internal/phases/ship` is in the darwin set. | `coversplit.Plan` runs a split beside its target, and the profiles merge (L4, L15). `cover-changed-darwin` reads the macOS profile of the darwin set (`go/Makefile:277-278`). | Route a split by its own files: the changed functions of a darwin package then get their coverage from two hosts. A red then needs two logs. |
| LR4 | S1 adds the verb `evolve ci runner-share --rusage <file> [--darwin-set <file>] [--cover-split <file>] [--json] [--project-root <dir>]`. **The line rule:** the verb reads one rusage stream, and each line is one run of its package. It never merges two lines: a package with two lines is one package and two runs, and its CPU and wall are sums. The share then covers each tier in the stream, and the usage line says so. For each route, the verb prints the packages, the runs, the CPU, the wall, the unavailable lines (LR5) and the shares. It prints each darwin-set directory with no run under `absent`, and the set files default to `go/.darwin-set` and `go/.cover-split` under the project root. | Plan Q2 status asks for "the Linux-portable share". A number for an operator decision must come from a command (L5 was a hand `jq`). The line has no tier field, so no rule can split a stream by tier (L5). Two lines of one package are two real runs: the e2e line of `cmd/evolve` holds 193.48 CPU-s. | A one-time `jq`: it is not repeatable, and the console rules ban scratch scripts. A field in `evolve ci telemetry`: that verb needs a jobs file of a GitHub run, and a local run has none. Merge the lines of one package: it drops the CPU of a real second run. `--rusage <tier>=<file>`, one stream for each tier: no producer writes one file for each tier today (L5). When a single-tier file exists, one run of the verb on that file gives the share of that tier. |
| LR5 | The rusage line has one decoder: `citelemetry` exports `PackageRusage` (the current `rusageRecord`, with a new field `Note`) and `DecodeRusage(data []byte) ([]PackageRusage, error)`. A line with no `package` is an error that names the line. `withPackages` of `citelemetry` (`go/internal/citelemetry/packages.go:251-256`) changes from `decodeLines[rusageRecord]` to `DecodeRusage`. | L15: one decoder exists and is unexported. `testrusage` writes `note: "rusage: unavailable"` with zero CPU when it has no usage data (`go/cmd/testrusage/main.go:25`, `:124`). Without the field, such a line reads as 0 CPU-s with no warning. `packageName` never gives an empty name (`main.go:139-149`), so `evolve ci telemetry` keeps its result. | A fourth copy of the line shape in `runnerroute` or `landcmd`. A second decoder path for `telemetry`: two decoders of one line drift. |
| LR6 | A pair is one package, one git tree id, one test command and two hosts. Its verdict on each host is `pass`, `fail` or `skip`, from the package event of `go test -json`. A package `fail` with no test event, or a host failure, makes the pair `incomplete`, and it counts neither for nor against. | Item row A5. T0 D20 gives each failed gate a cause, so a timeout or a start failure does not read as a red of the change. | A pair keyed by the commit: the floor of a lane runs on an uncommitted tree. A pair keyed by the package only: a later tree can change the verdict. |
| LR7 | S2 adds `evolve ci runner-agree --linux <test-json> --mac <test-json> [--json]`. It pairs two `go test -json` streams of one tree and prints each pair by route. At each release, its inputs are the ubuntu stream of the release PR and the stream of the local `release` profile. | L10: one free pair for each package at each release. | A Linux VM on this host for pairs: it adds load at a load average of 71.53 (L1), and no VM tool is installed (L13). |
| LR8 | The Linux host is one machine that the operator chooses. The policy holds only its ssh host alias, `runners.linux.host`. The verb runs `ssh -o BatchMode=yes <alias> ...` and never reads a key file. The ssh configuration of the operator holds the key. | L9, L14. "Reach each outside service through a CLI" (AGENTS.md digest). | GitHub-hosted runners: ADR-0177 decisions 2 and 13. A self-hosted GitHub runner: ADR-0177 rejects it. A Remote Execution API service: O3. |
| LR9 | The executor sends a snapshot of the worktree, not a branch: the files of `git ls-files -c` and of `git ls-files -o --exclude-standard`. An untracked file on the deny list (`.env*`, `*.pem`, `*.key`, `id_*`, `*credential*`) is a host failure of step 1, and nothing is sent. The executor builds the tree of the list in a temporary index (`GIT_INDEX_FILE`, `git add --pathspec-from-file`, `git write-tree`). It wraps that tree in a commit object with `git commit-tree`, which moves no ref. It sends the objects that the remote mirror lacks as a `git bundle` over ssh, and the host checks out the commit in a scratch worktree. The host computes the tree id again, and a different id is a host failure. | L11, L12. The pair needs proof of the tree (LR6). A tracked file is already in the hub history. An untracked file can be a stray secret, and the host is a third-party machine. | A `git push` to the host: a push is the act that the ship guard watches. `rsync` of the files: it gives no tree id to compare. `git diff` alone: it misses untracked new files. `git add -A`: it sends each untracked file that no ignore rule matches, with no check of its name. |
| LR10 | The host runs the command of the Mac floor of the same tier, for example the canonical command of T3b D12 (`go test -race -count=1 -timeout 20m -tags integration -coverprofile <file>` and `-json`). It uses the toolchain of `go.mod`. The host builds the environment itself: `env -i`, each name of `ciparity.CIEnvAllowlist` with its host value, `TEST_RUSAGE=1` and `GOMAXPROCS=k` (LR12). No value of the Mac environment goes to the host. It returns the stream, the profile and one rusage line for each binary. The host must have `git` and `tmux`. | L11. The allowlist holds `PATH`, `HOME`, `GOROOT` and `GOCACHE` (`go/internal/ciparity/cienv.go:5-8`), and the Mac values of these names are wrong on the host. ssh does not send the local environment by default. | A Linux command with other flags: a pair then compares two tests. The full process environment: it can carry a secret to another machine. `ciparity.CIEnv` of the Mac environment: it sends the Mac paths. |
| LR11 | The host keeps one persistent `GOCACHE` on its own disk. The host stops between waves and keeps its disk (Q2.1), so the cache stays warm. `-count=1` stays, and the test-result cache decides nothing (T3b D1). The executor sets no `GOCACHEPROG`, and the figure buys no remote cache store. | T3d F13: a cold `go test -c -race -cover` of `cmd/evolve` took 89.74 s, and a warm one 4.92 s. Research P3.3: the Go cache is not safe to share across machines. Darwin and Linux keys differ, so a cache that the Mac and the host share gives no reuse. `go/go.mod:3` names `go 1.23`. Go 1.24 made `GOCACHEPROG` a standard setting: "This was previously behind a GOEXPERIMENT" ([Go 1.24 release notes](https://go.dev/doc/go1.24), read 2026-12-01). Neither `GOCACHEPROG` nor `GOEXPERIMENT` is in `CIEnvAllowlist`. | `GOCACHEPROG` with a remote store: under Go 1.23 it needs `GOEXPERIMENT=cacheprog`, two names outside the allowlist, and a stop-and-start host does not need it. A new VM for each wave: it needs that remote store. A cache shared with the Mac: no hit across GOOS. |
| LR12 | The host has its own pool of CPU tokens of T1, sized to its cores. Each host run takes k tokens and runs with `GOMAXPROCS=k` and `-p k`. | Plan D8. The report: "two or three uncoordinated floors oversubscribe the machine several times over" (`report.md:109`). | One pool for the Mac and the host: a Mac token then waits for a Linux core. |
| LR13 | S4 adds the stage key `runners.linux.stage`, default `off`. S4 accepts `off` and `shadow`, and S5 adds `enforce`. `shadow` and `enforce` need a value in `runners.linux.host`. §5.5 gives the other keys. The key gets a seed row in `gateregistry`, with the closure `internal/runnerroute`. | Plan D12: each mode is a value in `.evolve/policy.json`, and no feature flag. ADR-0167 decision 3: the enforce branch exists before the value. | A flag or an environment value: the hard rules ban both. `enforce` in S4: a value with no enforce branch. |
| LR14 | At `shadow`, the Mac runs each package and decides, as today. The executor runs the `linux` packages of the same floor at the same time. The floor never waits for the host. A pair that arrives after the floor ends still joins the record. The plan defines shadow as "a mode in which a new rule runs, records its result and changes nothing" (plan, terms). Rule S1 of the shadow-stage contract asks for one signal with `would_*` fields for each decision, which `HOST_REMOTE_PAIR` gives (§5.6). | A floor that waits for the host: a slow host then makes each floor slower. |
| LR15 | At `enforce`, a package with rule `portable` and at least `min_pairs` agreeing pairs, and no disagreement, runs only on the host. The floor verdict is green only when both hosts are green. The floor joins the streams with a field `Host` on each remote event, and joins the profiles with `coversplit.Merge`. | Item row A5. T3d F19: `encoding/json` ignores an unknown key, so the readers of the stream keep their result. | A move of all portable packages at once: a package with no pair then has no evidence. |
| LR16 | A host failure never skips a package. The Mac runs the package in the same floor, and the executor writes one `HOST_REMOTE_FALLBACK` (WARN). A red on the host with test events is a red verdict, not a host failure. | Hard rule: never hide a failure. | A retry on the host only: the floor then waits on an unreachable host. |
| LR17 | No slice before S4 connects a host or runs a remote command. The policy refuses `shadow` and `enforce` with no host value. So only an operator edit of `runners.linux.host` can start a spend. | Operator decision Q2 of 2026-12-01. | A default host: the code then spends on its own. |
| LR18 | At each stage, the `boundary` profile of the local floor keeps one full `-count=1` run of each package on the Mac. At `enforce`, one portable package in `sample_every` also runs on the Mac, chosen by the digest of the package and the tree id. | Plan D6. The operator runs `evolve` on darwin, so the Mac verdict is the backstop. T3b D18 uses the same sample rule. | No sample: an escape at enforce stays hidden until the boundary. |
| LR19 | An escape pins its package. The console adds the package to `runners.linux.pin_mac` with the evidence. Nothing writes a pin on its own. Two escapes in one wave are a rollback trigger (§8). | T3b D23: "Nothing writes an override on its own". | An automatic pin: the code then changes the policy. |
| LR20 | S3 adds `evolve wave spend --wave <n> --host-price <usd-per-hour> --host-cores <n> [--json]`. It prints the spend figure of §6 from records. The figure has the share, the remote cores for each X, the cost per ship and per month, and the seats of each family. It prints `null` with a reason for each input that is not citable. | G2. Q2 status asks for "the burn per ship of T0, the curve X(N) of T5a and the Linux-portable share". | The figure in this spec only: it goes stale when T4 changes the burn. A policy key for the price: a price is an input of one decision, not an operator setting. |
| LR21 | T5b changes no workflow file. The workflows run only at a release PR (ADR-0177 decisions 2 and 13). | L9 | The workflow changes that the item lists: they serve GitHub CI on each landing, which ADR-0177 ends. |
| LR22 | T5b does not change `go/internal/fleetbudget`. The seats per window of §6.4 are the input that T5c gives to `fleetbudget.Config.CapacityCycles` (`go/internal/fleetbudget/fleetbudget.go:20-25`, `:73-76`). §6 is the one home of the runner and seat spend figure. T5c cites §6 for each cost and each seat count, and it keeps only the inputs of its own slot-ramp decision. | `Plan` sizes the lanes from the tightest healthy family and skips an exhausted one (`fleetbudget.go:42-71`, `:112-125`). The size of a lane belongs to the ramp, which is T5c. Operator decision Q2 of 2026-12-01: design now, and spend only after the operator confirms a figure. One figure needs one home. | A second lane planner in T5b: two homes for one size. A copy of a price or a seat count in T5c: two copies drift. |

### 5.4 The executor steps

The executor of S4 runs these steps for each floor that has `linux` packages. Each step has a fixed argument list, and no step builds a shell string from data.

| Step | Where | What fails | Result of a failure |
|---|---|---|---|
| 1. Snapshot | Mac | an untracked file on the deny list, or `git add --pathspec-from-file` or `git write-tree` in the temporary index (LR9) | host failure; the Mac runs each package (LR16) |
| 2. Bundle | Mac, then ssh | the bundle or the ssh session | host failure |
| 3. Checkout and tree proof | host | the checkout, or a tree id that differs (LR9) | host failure |
| 4. Tokens | host | the wait for the host pool of T1 passes the deadline of the tier | host failure |
| 5. Test run | host | the `go test` exit, with test events | a red verdict (LR16) |
| 6. Return | ssh, then Mac | the stream, the profile or the rusage lines are missing | host failure |
| 7. Pair | Mac | none: a pure join | one record for each package |
| 8. Clean | host | the scratch worktree stays | a WARN; the next run uses a new scratch directory |

A cancel of the floor closes the ssh session. The host command runs in its own process group, and the executor stops only the process group that it started. The executor never signals a process by a pattern.

### 5.5 Policy keys

| Key | Values | Slice |
|---|---|---|
| `runners.linux.stage` | `off`, `shadow`; `enforce` from S5 | S4 |
| `runners.linux.host` | an ssh host alias, or empty | S4 |
| `runners.linux.pin_mac` | a list of `{package, reason}` | S4 |
| `runners.linux.min_pairs` | an integer, default 3; a value below 1 reads as 3 | S5 |
| `runners.linux.sample_every` | an integer, default 10; a value below 1 reads as 10 | S5 |

The plan adds no feature flag and no environment control value (plan D12). The price of a host is a parameter of `evolve wave spend`, not a key (LR20).

### 5.6 Signals and records

| Code or record | When | Fields |
|---|---|---|
| `HOST_REMOTE_PAIR` (new, S4) | one for each `linux` package of a floor at `shadow` or `enforce` | `package`, `tree`, `command_key`, `mac`, `linux`, `pair` (`agree`, `disagree`, `incomplete`), `stage`, `applied`, `would_route` |
| `HOST_REMOTE_FALLBACK` (new, S4) | a host failure (LR16) | `step`, `error`, `packages` |
| `HOST_REMOTE_ESCAPE` (new, S5) | a portable package green on Linux and red on the Mac (LR18) | `package`, `tree`, `source` (`sample` or `boundary`) |

From S4, each pair record is also evidence in the chain of its scope, with the decision version of its seed row (ADR-0167 E1, E4). S4 regenerates `docs/architecture/signal-codes.md`.

### 5.7 Failure modes

| Failure | What the floor does | Record |
|---|---|---|
| The host is unreachable | The Mac runs each package (LR16). | `HOST_REMOTE_FALLBACK` |
| The tree id on the host differs | The same | `HOST_REMOTE_FALLBACK` with step 3 |
| A test is red on Linux and green on the Mac, at `shadow` | The Mac verdict decides. The pair is `disagree`, and the console files an item: it is a Linux red that ADR-0177 shows only at a release. | `HOST_REMOTE_PAIR` |
| A test is green on Linux and red on the Mac, at `enforce` | The sample or the boundary run finds it. The floor is red, and the console pins the package (LR19). | `HOST_REMOTE_ESCAPE` |
| The host disk fills | Step 5 or step 8 fails. The Mac runs each package. | `HOST_REMOTE_FALLBACK` |
| The operator removes `runners.linux.host` | The policy refuses `shadow` and `enforce` with no host (LR13), so the operator sets the stage first. | none |

### 5.8 Files

The column "Protected" names the fragment of `ProtectedSurfaceManifest` (`go/internal/guards/integrity_surface.go`) that matches the file. A search of the manifest for `darwin_set`, `landcmd`, `citelemetry`, `covchanged`, `coversplit`, `runnerroute`, `remoterun`, `evolve-commands`, `docs/reference`, `docs/architecture/packages` and `testdata` gave no match (2026-12-01). The search for `apicover` matched only readers of `go/.apicover-enforce` (`integrity_surface.go:110`, `:137`), not the file.

| File | Change | Slice | Protected |
|---|---|---|---|
| `go/internal/runnerroute/` (new) | `Classify`, `Summarize`, the import guard | S1 | no |
| `go/internal/citelemetry/packages.go` | `PackageRusage` with `Note`, `DecodeRusage`, and `withPackages` on `DecodeRusage` (LR5) | S1 | no |
| `go/internal/cli/landcmd/cmd_ci.go` | one usage line and one case in `ciSubverbRunner` (`:22-27`, `:119-131`) | S1, S2 | no |
| `go/internal/cli/landcmd/cmd_ci_runner_share.go` (new) and its test | the verb of LR4, and the golden test AT7 | S1 | no |
| `go/internal/cli/landcmd/testdata/runner-share/` (new) | the three golden files of §10, which the console puts there | S1 | no |
| `go/.apicover-enforce` | one line, `./internal/runnerroute` | S1 | no |
| `docs/architecture/packages/internal-runnerroute.md` (new), `internal-citelemetry.md`, `internal-cli-landcmd.md` | the package notes | S1 | no |
| `docs/architecture/packages/README.md` | one index row for `internal/runnerroute`, beside the rows of `covchanged` and `coversplit` (`:53-54`) | S1 | no |
| `docs/reference/evolve-commands.md` | one line in the usage block of `evolve ci` (`:655-661`) | S1, S2 | no |
| `go/internal/cli/landcmd/cmd_ci_runner_agree.go` (new) | the verb of LR7 | S2 | no |
| `go/cmd/evolve/cmd_wave_spend.go` (new), `go/cmd/evolve/cmd_wave.go:91` | the verb of LR20 | S3 | no |
| `go/internal/remoterun/` (new) | the executor of §5.4 | S4 | no |
| `go/internal/policy/`, `go/internal/policy/stage_keys.go` | the keys of §5.5 | S4 | yes: `/go/internal/policy/stage_keys` |
| `go/internal/gateregistry/seed_stages.go`, its conformance test and its ratchet | the seed row | S4 | yes: `/go/internal/gateregistry/` |
| the tier runner of the LF spec | the split of S5 | S5 | to check in the design of S5 |

## 6. The spend figure for the operator

This section gives the figure that Q2 needs, with each input and its source. It is the one home of the runner and seat spend figure that the operator confirms. Operator decision Q2 of 2026-12-01 says: design now, and spend only after a confirmed figure. Each other spec cites this section for a cost, a price or a seat count, and keeps no copy (LR22). The verb of S3 prints the same figure from records (LR20), so the operator can ask for it again after T4 changes the burn.

### 6.1 The method

| Symbol | Meaning | Value | Source |
|---|---|---|---|
| r × k | test core-hours per ship after T1 to T4, in Mac cores | 0.84 h × 4 cores = 3.36 | L2, an estimate of the report |
| u | target use of a core | 0.7 | L2 |
| p | the Linux share of the test CPU, on the Linux runner of run 46452474337 | 0.646 over both tiers; 0.692 over the integration tier alone | L5. The report does not say which tiers its 0.84 h holds, so the figure uses both values. |
| s | Linux core-hours for one Mac core-hour of portable work | 1, an assumption | Not measured. No source here gives the speed of an M4 Pro core against a Graviton4 core. The darwin set used 4.01 times the CPU on the macOS runner (L6), but that is another host and another set. |
| X | ships per hour | 2.57 at slot 6; 4.3 central; 6.0 target | plan §3; X(N) = N × 0.9 / 2.1 at the central W and U, synthesis |
| m_f | model-minutes per ship of family f | `claude` 109.30 | L16 (T0 §5.5) |
| c_f | model-minutes of family f in one full weekly window of one seat | `claude` 4,112 to 7,303 | L16. An estimate: the join of a reading to the lanes is by time only. |
| H | loop hours in one week | 168 | assumption: the loop runs each hour |

m_f and c_f count the same calls. The `claude` family of T0 is the 414 `claude-tmux` calls of wave 194, and `claude-tmux` is the only `claude` CLI of the lanes (L16). So the round-1 finding that m_f counts more CLIs than c_f does not hold, and this revision changes neither value for it.

The formulas, each a synthesis:

- Linux cores at X: X × r × k × p × s / u = 3.10 × X to 3.32 × X.
- Mac cores at X: X × r × k × (1 − p) / u = 1.48 × X to 1.70 × X. At 12 tokens the Mac then carries 7.1 to 8.1 ships per hour, against 2.5 with no Linux host (L2).
- Seats of family f at X: X × H × m_f / c_f, rounded up.

S2 measures p on this host with one boundary run (L6). The first wave at `shadow` measures s, because §7 compares the host time with the Mac time of the same packages. Their values replace p and s here. Until then, the size of the host is provisional.

### 6.2 Prices of the runner hosts

Each price was read on 2026-12-01. The column "Citable" says if a figure of §6.3 or §6.4 can use the price.

| Host | Size | Price | Source | Citable |
|---|---|---|---|---|
| AWS EC2 `c8g.4xlarge` (Graviton4), Linux, on demand, `us-east-1` | 16 vCPU, 32 GiB | $0.63808 per hour; $0.63808 × 730 = $465.80 per month | The AWS price file that the EC2 on-demand price page loads: `https://b0.p.awsstatic.com/pricing/2.0/meteredUnitMaps/ec2/USD/current/ec2-ondemand-without-sec-sel/US%20East%20(N.%20Virginia)/Linux/index.json`, key `c8g 4xlarge US East N. Virginia Linux`. Its `hawkFilePublicationDate` is 2026-12-01T00:46:33Z (`curl --compressed` and `jq`, 2026-12-01). | yes |
| The same, its cores | 1 vCPU = 1 physical core | | "Graviton processors can execute only one hardware thread, or vCPU, per physical core" ([AWS Graviton performance runbook](https://aws.github.io/graviton/perfrunbook/system-load-and-compute-headroom.html)) | yes |
| AWS EBS `gp3` disk | 100 GB (assumption) | $0.08 per GB-month, so $8.00 per month | [AWS EBS pricing](https://aws.amazon.com/ebs/pricing), example for `us-east-1` | yes |
| The same `c8g.4xlarge` with a 1-year reservation, or spot | | $0.42 and $0.26 per hour | [Vantage](https://instances.vantage.sh/aws/ec2/c8g.4xlarge) and [Holori](https://calculator.holori.com/aws/ec2/c8g.4xlarge), pages of third parties with no date | no |
| Hetzner Cloud `CCX43` | 16 dedicated vCPU, 64 GB | €275.99 per month | a web search summary; a direct fetch of the Hetzner price page returned HTTP 404 | no |
| GitHub-hosted Linux arm64 | 8 cores | $0.014 per minute, $0.105 per core-hour | [GitHub Docs, runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing), no date on the page | only as a comparison |
| A Linux VM on this Mac | 0 added cores | $0 | L1, L13 | yes |
| BuildBuddy remote execution | up to 80 or 800 Linux cores | by quote | [BuildBuddy pricing](https://www.buildbuddy.io/pricing) | no |

The round-1 review asked for the EC2 price through `aws pricing get-products`. The `aws` CLI is not on this host (`command -v aws` printed nothing, 2026-12-01). The public AWS price file above gives the same on-demand price and its publication date with no account. No figure uses a price that is not citable.

### 6.3 Cost per ship and per month of the Linux host

The table uses one `c8g.4xlarge` with 16 cores and a 100 GB `gp3` disk, on demand. The host stops between waves, and its disk keeps `GOCACHE` (LR11). It carries X up to 16 / 3.32 = 4.8 to 16 / 3.10 = 5.2 ships per hour. That is about slot 11 to 12 at the central W. Each value is a synthesis of §6.1 and §6.2, at s = 1.

| X (ships per hour) | Linux cores needed (p = 0.646 to 0.692) | Cost per ship, host billed by the hour ($0.63808 / X) | Cost per ship, host and disk all month ($473.80 / (X × 730)) |
|---|--:|--:|--:|
| 2.57 (slot 6) | 8.0 to 8.5 | $0.25 | $0.25 |
| 4.3 (central) | 13.3 to 14.3 | $0.15 | $0.15 |
| 4.8 (the limit of 16 cores at p = 0.692) | 14.9 to 15.9 | $0.13 | $0.14 |
| 6.0 (target) | 18.6 to 19.9 | needs a second host | needs a second host |

**The runner figure.** One 16-core Linux host costs $0.63808 for each hour of run and $8.00 per month for its disk, with no remote cache store (LR11). On for all 730 hours of a month, it costs at most $465.80 + $8.00 = $473.80. It costs $0.13 to $0.25 per ship from slot 6 to slot 11. The target of 6.0 ships per hour needs about 19 to 20 cores, so a second host doubles the monthly cost. GitHub-hosted arm64 runners cost $0.33 to $0.35 per ship (3.10 to 3.32 core-hours × $0.105), but ADR-0177 rules them out between releases.

The number of cores is provisional until S2 measures p on this host and the first `shadow` wave measures s (§6.1). A value of s above 1 adds cores, and a value below 1 removes cores. The cost per hour does not change with p or s.

### 6.4 Seats and quota of each LLM family

**Claude.** One full weekly window of one seat held 4,112 to 7,303 lane model-minutes (L16, an estimate). At 109.30 model-minutes per ship, one seat window carries 37.6 to 66.8 ships. The table gives the total seats for the lane work. Each value is a synthesis. The low capacity gives the high seat count.

| X | Ships per week (X × 168) | Seats at the burn of wave 194 (109.30 min per ship) | Seats at the burn after T4 (34.26 min per ship, an assumption) |
|---|--:|--:|--:|
| 2.57 (slot 6) | 432 | 7 to 12 | 3 to 4 |
| 4.3 (central) | 722 | 11 to 20 | 4 to 7 |

The column "after T4" divides the burn by 6.7 / 2.1 = 3.19, the planned fall of W (plan §3). It assumes that model time falls with lane time, because 72.9% of lane time is rounds after the first (research F1.3). T0 must measure it after T4.

**The seats to buy.** The table gives the total. The seats in use today are S0. The 3,219 `claude-tmux` lane calls have one `seat_login` value, `isolated` (L16), and the records do not show how many accounts it covers. So the operator gives S0, and the seats to buy at each X are the table value minus S0.

**The cost of each tier.** Each price and each usage factor comes from one live source: [Claude pricing](https://claude.com/pricing), `https://claude.com/pricing`, HTTP 200 to `curl -sSL`, read 2026-12-01T04:19:13Z.

- A Max seat costs $100 per month. It gives "5x Pro usage every 5 hours and every week".
- An Ultra seat costs $200 per month. It gives "10x Pro usage every week" and "No 5-hour limit" for verified accounts.
- The Help Center article `11049744` on the cost of the Max plan returned HTTP 404 on the same date. No figure uses it.

No reading names the tier of the measured window. Both tiers cost $20 per month for 1x Pro of weekly usage: $100 / 5 = $200 / 10 (synthesis). So the cost of weekly capacity does not change with the tier. The tiers differ only in the 5-hour window. A Max seat has one, and an Ultra seat does not (the last limit below).

The seat counts hold only when the seats to buy have the tier of the measured seat. So the row is the tier of the measured seat. To buy the other tier, start from the unrounded seat need of §6.1. Divide it by 2 for Ultra, or multiply it by 2 for Max, and then round up. The rounding changes the cost per month by at most $100 (synthesis). At X = 4.3 there are 4.3 × 730 = 3,139 ships per month:

| Tier of the measured seat and of the seats to buy | Total seats after T4, X = 4.3 | Per month | Per ship | Total seats at the burn of wave 194, X = 4.3 | Per month |
|---|--:|--:|--:|--:|--:|
| Ultra, $200: 10x Pro every week, no 5-hour limit | 4 to 7 | $800 to $1,400 | $0.25 to $0.45 | 11 to 20 | $2,200 to $4,000 |
| Max, $100: 5x Pro every 5 hours and every week | 4 to 7 | $400 to $700 | $0.13 to $0.22 | 11 to 20 | $1,100 to $2,000 |

**agy.** An estimate, not citable:

- The Gemini window of `agy` rose 53.37 points while `agy-tmux` used 835.52 model-minutes. That is 15.66 per percent, or about 1,566 model-minutes for each seat window (L16).
- At 24.98 model-minutes per ship, one seat window carries about 63 ships.
- Neither input is citable. The window falls between readings and has no reset time, and T0 measured only 25 of 30 `agy` calls of wave 194.
- The Gemini window reached 100% at 2026-11-29T00:57:20Z, about 10 hours into wave 194.
- The Antigravity plan prices come from a web search summary of [Antigravity plan changes](https://www.antigravity.google/blog/changes-to-antigravity-plans) (2026-12-01). They are not citable, and no figure uses them.

*Implication:* each slot above 5 runs on `claude` until T0 measures the capacity of `agy` (synthesis).

**Limits of the seat figure.**

- The usage reading and the lanes are joined by time only. No reading names its account or its tier. If the console shares the account, the capacity per seat is higher than the estimate, and the seat count is an upper bound. S3 joins each reading to the seat login and the tier of each seat before the figure is citable (Q-b).
- The value per percent changes with the mix of models: 41.12 at a Sonnet share of 0.752 and 73.03 at 0.902 (L16). A burn per ship with another mix needs the capacity at that mix.
- The figure models only the weekly window. The records hold 317 readings of a 5-hour window for `agy` and none for `claude`. A shorter window can bind before the weekly window. S3 reads each window kind that the records hold.

### 6.5 The rows for the operator

| Row | What the operator approves | Figure today | Who produces it again |
|---|---|---|---|
| Q2.1 | One Linux host for slots 6 to 11 | One `c8g.4xlarge` in `us-east-1`, on demand, stopped between waves; its 100 GB `gp3` disk and `GOCACHE` stay. $0.63808 per hour of run plus $8.00 per month for the disk, at most $473.80 per month. No remote cache store. The size is provisional until S2 and the first `shadow` wave (§6.3). | `evolve wave spend` (S3) |
| Q2.2 | A second host for X above 4.8 to 5.2 | the same again | the same, when X(N) of T5c reaches 4.8 |
| Q2.3 | Claude seats for the lane work at the X of each slot | An estimate, joined by time only, not citable. Total seats after T4: 3 to 4 at slot 6 and 4 to 7 at X = 4.3. At the burn of wave 194: 7 to 20. The operator gives the tier and S0. The cost of each tier is in §6.4. | the same, after S3 joins each reading to its seat login and tier, with T0 `base.burn` after T4 |
| Q2.4 | `agy` seats | none until its capacity is measured | T0 open item on `usage_status` |
| Q2.5 | Where the tree goes | the host holds a copy of each tracked file and of each untracked file that passes the deny list (LR9) | operator choice of vendor and region |

No row is approved by this spec. S1 to S3 run with no spend, and S4 waits for Q2.1, Q2.5 and the ADR of the header.

## 7. Shadow measurement and the enforce bar

**What the shadow records.** Before S4, each release adds one pair for each portable package (LR7). From S4, each floor at `shadow` adds one `HOST_REMOTE_PAIR` for each `linux` package. The reader of S4 prints, for each wave:

| Measure | Definition |
|---|---|
| Pairs | the count of pairs by package and by result: `agree`, `disagree`, `incomplete` |
| Proven packages | the packages with at least `min_pairs` agreeing pairs and no disagreement, at the current decision version |
| Movable CPU | the sum of the Mac CPU of the proven packages, from the rusage lines of the floor |
| Host failures | the count of `HOST_REMOTE_FALLBACK` by step |
| Host time | the wall time from step 1 to step 6, p50 and p90, against the wall time of the Mac run of the same packages |

**The enforce bar.** The flip of `runners.linux.stage` to `enforce` needs each of these:

1. **Q2.** The operator approved rows Q2.1 and Q2.5.
2. **The build.** The ADR of the header that amends ADR-0177 decisions 9 and 10 is accepted. Slices S4 and S5 are built, and their tests pass.
3. **The sample.** Two full waves ran at `shadow`, the same bar as T5a (T5a spec §6).
4. **The agreement.** Each package that moves has at least `min_pairs` agreeing pairs and 0 disagreements. A package with a disagreement stays on the Mac through the pin list (item row A5).
5. **The host.** Host failures are at most 1 in 20 floors. The p90 host time is below the p90 Mac time of the same packages.
6. **The chain.** `evolve stage verify runners.linux.stage` returns `ready` on an intact chain (shadow-stage contract §6.1).

**After the flip.** The T0 floor reading gives the Mac CPU per floor, and the target is a fall of at least the movable CPU. The T1 reading gives the p90 floor time, and it must not rise.

## 8. Rollback

1. Set `runners.linux.stage` to `shadow` in `.evolve/policy.json`. No loop stop is needed.
2. The next floor routes each package to the Mac. A floor in progress keeps its split until it ends.
3. To stop the pairs too, set `off`. To stop all remote contact, also remove `runners.linux.host`.

A rollback moves no main and changes no record. The pin list stays.

**Triggers.** Roll back when one of these shows at `enforce`:

- two escapes in one wave (LR19);
- host failures above 1 in 20 floors for one wave;
- a p90 floor time above the value before the flip, for one wave.

## 9. Red-first acceptance tests

The inbox item `throughput-t5b-linux-runners` (created 2026-11-30T15:48:21Z) is in the console queue, in the file that the header names. Its acceptance rows, quoted in short:

| Row | Quote |
|---|---|
| A1 | "This item waits on operator decision Q2 … No step adds runner spend before that answer." |
| A2 | "The red test of the plan (section 6.1) proves that a package outside go/.darwin-set runs on a Linux runner with the same verdict as its Mac run." |
| A3 | "A test proves that each package in go/.darwin-set stays on the Mac (P5.4)." |
| A4 | "A test proves that the Linux run restores its cache from a remote cache through GOCACHEPROG (P3.4)." |
| A5 | "Before enforce, a reading gives the share of Linux-portable packages and the verdict agreement between the Linux run and the Mac run of each package." |
| A6 | "Rollback routes the packages back to the Mac. Changed functions at 100% coverage." |

The kind column has three values:

- `behavior`: the test is red because a behavior is missing;
- `pin`: the test passes today and guards a behavior that exists;
- `guard`: the test checks a structure.

| Id | Test (behavior) | Package | Kind | Red today because | Rows | Slice |
|---|---|---|---|---|---|---|
| AT1 | `Classify("internal/ciparity", s)` gives `linux` with rule `portable`, and `Classify("cmd/evolve", s)` gives `mac` with rule `darwin_set`, where `s.Darwin` holds `cmd/evolve`. | `runnerroute` | behavior | No decider exists. | A2, A3 | S1 |
| AT2 | For each directory of a set file with `./` prefixes, comments and blank lines, `Classify` gives `mac` and `darwin_set`. The test file parses the set through `covchanged.ParsePackageSet`. | `runnerroute` | behavior | No decider exists. | A3 | S1 |
| AT3 | `internal/phases/ship/shiptest` with target `internal/phases/ship` in the darwin set gives `mac` and `split_of_mac`. A split whose target is portable gives `linux`. From S4, a split whose target is pinned gives `mac` and `split_of_mac`. | `runnerroute` | behavior | No decider exists. | A3 | S1, S4 |
| AT4 | A directory in the darwin set and in the pin list gives rule `darwin_set`. A pinned portable directory gives `mac` and `pinned`. | `runnerroute` | behavior | No rule `pinned` exists. | A3 | S4 |
| AT5 | The non-test files of `runnerroute` import only the standard library. | `runnerroute` | guard | The package does not exist. | A2 | S1 |
| AT6 | `Summarize` over six lines: two `mac` packages, and `linux` packages A and B with two lines each. One line of B has `Unavailable`. It counts 2 packages, 4 runs and 1 unavailable line for `linux`. It sums user plus system CPU and the wall of both lines of A. A darwin-set directory with no run is in `Absent`. | `runnerroute` | behavior | No summary exists. | A5 | S1 |
| AT7 | The golden test reads only the three files of `testdata/runner-share/` (§10) and runs the verb with `--json`. All 422 lines give 22 `mac` packages, 26 runs and 1041.99 CPU-s. They give 388 `linux` packages, 396 runs and 1905.46 CPU-s, a `linux` CPU share of 0.646, no unavailable line and an empty `absent`. A stream of the first 409 lines, the integration step, gives 22 and 387 packages, 848.50 and 1902.86 CPU-s, and a share of 0.692. | `landcmd` | behavior | No verb exists. | A5 | S1 |
| AT8 | `DecodeRusage` decodes the line shape of `cmd/testrusage`, with `note`. A malformed line and a line with no `package` each give an error that names the line number. | `citelemetry` | behavior | The decoder is unexported, and the record has no `Note`. | A5 | S1 |
| AT9 | `evolve ci runner-share --rusage F --darwin-set D --cover-split C --json` over fixtures prints the JSON of LR4 and exits 0. The fixture cover split has the line `./internal/phases/ship/shiptest ./internal/phases/ship`, and `shiptest` gives `mac` with rule `split_of_mac`. A line with `note: "rusage: unavailable"` shows under `unavailable`. No `--rusage`, or an extra operand, exits 10 (`exitUsage`) and prints `ciUsage`. An unreadable file exits 2 (`exitIO`) and names its path. The text output names each route. | `landcmd` | behavior | No verb exists. | A5 | S1 |
| AT10 | `evolve ci runner-agree` over two fixture streams. Package A passes on both sides: `agree`. B passes and fails: `disagree`. C is on one side only: `unpaired`. D has a package `fail` with no test event: `incomplete`. | `landcmd` | behavior | No verb exists. | A2, A5 | S2 |
| AT11 | `evolve wave spend` reads fixtures of T0 `base.burn`, a usage series and a share. It prints the cores, the cost per ship and per month, and the seats of §6. A family with `citable=false` prints `null` and the reason. A family whose window never rises prints `capacity unknown`. | `cmd/evolve` | behavior | No verb exists. | A1 | S3 |
| AT12 | The capacity reader takes model-minutes between two readings of one window over the rise. It parses each `observed_at` with its own offset (`time.RFC3339`). A fixture mixes `Z` and `+08:00` readings: 59% at `2026-11-29T00:55:09Z` comes before 61% at `2026-11-29T09:28:39+08:00`, and the interval is 33.5 minutes long. The reader refuses an interval whose readings fall, and names it. | `cmd/evolve` | behavior | No reader exists. | A1 | S3 |
| AT13 | The policy refuses `runners.linux.stage: shadow` with no host. It accepts it with a host. It refuses `enforce` with the message "built in slice S5". With no key the stage is `off`. | `policy` | behavior | The strict decode refuses the unknown key. | A1 | S4 |
| AT14 | At `shadow`, a floor with a fake executor: the Mac runs each package and decides. The fake host runs the `linux` packages and blocks. The floor ends first, and the pairs join the record later. | `remoterun` | behavior | No executor exists. | A2, A5 | S4 |
| AT15 | A fake host that returns another tree id gives `HOST_REMOTE_FALLBACK` with step 3 and no pair. | `remoterun` | behavior | No executor exists. | A2 | S4 |
| AT16 | The command line of the host starts with `env -i`. Its environment has only the names of `CIEnvAllowlist` with the values of the fake host, `TEST_RUSAGE=1` and `GOMAXPROCS=k`. A Mac environment with a secret name and a Mac `PATH` gives neither to the host. | `remoterun` | behavior | No executor exists. | A4 | S4 |
| AT17 | Two fake runs of one tree on one host use the same `GOCACHE` directory of the host. The command sets no `GOCACHEPROG` and no `GOEXPERIMENT`. | `remoterun` | behavior | No executor exists. | A4 | S4 |
| AT18 | The plan red test, at `enforce`. A portable package with `min_pairs` agreeing pairs runs only on the fake host. The floor verdict equals its Linux verdict, and the Mac runs the darwin set only. | `remoterun` and the tier runner | behavior | No enforce branch exists. | A2 | S5 |
| AT19 | At `enforce`, a portable package with fewer than `min_pairs` pairs gives `mac` and rule `unproven`. | `runnerroute` | behavior | No rule 4 exists. | A5 | S5 |
| AT20 | At `enforce`, an unreachable fake host: the Mac runs each `linux` package in the same floor, and one `HOST_REMOTE_FALLBACK` is written. | `remoterun` | behavior | No enforce branch exists. | A2 | S5 |
| AT21 | The joined profile equals `coversplit.Merge` of the two profiles, and `cover changed` reads it. | the tier runner | behavior | No join exists. | A6 | S5 |
| AT22 | A sampled portable package that is red on the Mac gives `HOST_REMOTE_ESCAPE` and a red floor. | `remoterun` | behavior | No sample exists. | A5 | S5 |
| AT23 | The stage goes from `enforce` to `shadow`. The next floor runs each package on the Mac. | the tier runner | behavior | No stage exists. | A6 | S5 |
| AT24 | At each stage, the `boundary` profile runs each package on the Mac. | the tier runner | pin | The boundary runs on the Mac today. | A6 | S5 |
| AT25 | For each stage and each pin list, no directory of the darwin set routes to `linux`, through `Classify` and `Admit`. A split whose portable target has fewer than `min_pairs` pairs gives `mac`, the same route as its target. | `runnerroute` | behavior | No `Admit` exists. | A3 | S5 |
| AT26 | The snapshot of a fake worktree holds each tracked file and an untracked new file, and no ignored file. An untracked file named `.env` stops step 1: one `HOST_REMOTE_FALLBACK` with step 1 names the file, and no bundle is sent. | `remoterun` | behavior | No executor exists. | none; LR9 | S4 |

Each test must kill its mutation:

| Mutation | Test |
|---|---|
| `portable` before `darwin_set` | AT1, AT2, AT25 |
| A split routed by its own files | AT3 |
| A split that follows only rule 1 of its target | AT3 (S4), AT25 |
| `pinned` before `darwin_set` | AT4 |
| A run counted as a package | AT6 |
| The second line of one package dropped by a merge | AT6, AT7 |
| User CPU only, with no system CPU | AT6, AT7 |
| An unavailable line counted with no warning | AT6, AT9 |
| A line with no package passes | AT8 |
| `./` kept on a split directory | AT9 |
| The wrong exit code for a usage error or a read error | AT9 |
| A failed package with no test event counted as `disagree` | AT10 |
| A falling interval counted as capacity | AT12 |
| The offset of a timestamp dropped | AT12 |
| `shadow` with no host | AT13 |
| A floor that waits for the host at `shadow` | AT14 |
| A pair with no tree proof | AT15 |
| The full process environment, or a Mac value, on the host | AT16 |
| A new `GOCACHE` for each run | AT17 |
| An untracked secret-like file in the snapshot | AT26 |
| A move with no pairs | AT19 |
| A skip on a host failure | AT20 |
| A boundary run that follows the stage | AT24 |

Each changed function is at 100% coverage under the step `cover-changed` (row A6).

## 10. Build slices

| Slice | Content | Tests | Needs | Spend | Route |
|---|---|---|---|---|---|
| **S1** | The route decider, the rusage decoder, `evolve ci runner-share` | AT1 to AT3, AT5 to AT9 | the three golden files in the S1 worktree | none | a lane can build it: it touches no protected file |
| S2 | `evolve ci runner-agree`; the Mac share from one boundary run with `TEST_RUSAGE=1` | AT10 | S1; R-LF.1 for the streams | none | a lane can build it |
| S3 | `evolve wave spend`, with the capacity reader | AT11, AT12 | S1; T0 slice S5 (R-T0.1); T5a slice S2 (R-T5a.1) | none | a lane can build it |
| S4 | The keys at `off` and `shadow`, the rule `pinned`, the executor, the pair records and their scorer | AT3 (pinned case), AT4, AT13 to AT17, AT26 | S1; operator approval of Q2.1 and Q2.5; the accepted ADR of the header | the host | console build (`stage_keys`, `gateregistry`) |
| S5 | `enforce`: rule `unproven`, the split in the tier runner, the join, the sample and the fallback | AT18 to AT25 | S4 at `shadow` for two waves; R-T1.1; R-LF.2 | the host | console build |

**The first build slice (S1).** It gives the Linux-portable share that Q2 asks for, from code, and it reads files only. Its JSON output is a one-run reading of the packages that can move to Linux. It is not a shadow record of ADR-0167, because it writes no chained evidence. It reads any stream with one rusage line for each binary, and its share covers each tier in the stream (LR4). Examples are the ubuntu artifact of a release and a run on this host with `TEST_RUSAGE=1`.

- **The golden files.** Before the console routes S1, it puts three files in `go/internal/cli/landcmd/testdata/runner-share/` of the S1 worktree. A lane sandbox cannot reach the session scratchpad, and S1 must not contact GitHub. The sha256 of each file:

  | File | Content | Source | sha256 |
  |---|---|---|---|
  | `run-46452474337-linux-rusage.ndjson` | all 422 lines of the artifact (L5) | the console copy of L5 | `f11cdfc7fceb644bd4a0353a3209b8d72192fde0acba0c5a40d878068bcf33d4` |
  | `darwin-set-8c239d5e60f2` | `go/.darwin-set` at commit `8c239d5e60f2`, 26 lines | `git show 8c239d5e60f2:go/.darwin-set` | `c4a1030566cd84ce12a4b767a74df4c7f57507ad4d75a33025e1906fb0f56df4` |
  | `cover-split-8c239d5e60f2` | `go/.cover-split` at commit `8c239d5e60f2` | `git show 8c239d5e60f2:go/.cover-split` | `5ed90eddd3a3ad45409fdfcbb46a70e24ee346850fec7ed0c8519e9fe9239db3` |

  AT7 and the check after the build read only these files, not the live set files. A later change of `go/.darwin-set` then does not change the golden values.

- **Files:**
  - the new package `go/internal/runnerroute`: `Route`, `Rule`, `Sets`, `Decision`, `Classify`, `Usage`, `Share` and `Summarize`, with the import guard;
  - the new package note `docs/architecture/packages/internal-runnerroute.md`, and its row in `docs/architecture/packages/README.md`;
  - `go/internal/citelemetry/packages.go`: `rusageRecord` becomes the exported `PackageRusage` with `Note`, `DecodeRusage` wraps `decodeLines`, and `withPackages` calls `DecodeRusage` (LR5);
  - `go/internal/cli/landcmd/cmd_ci.go`: one usage line in `ciUsage` (`:22-27`) and one case in `ciSubverbRunner` (`:119-131`);
  - `go/internal/cli/landcmd/cmd_ci_runner_share.go` (new) and its test, with the golden test AT7 over the three files;
  - `go/.apicover-enforce`: the line `./internal/runnerroute`;
  - the package notes `internal-citelemetry.md` and `internal-cli-landcmd.md`;
  - `docs/reference/evolve-commands.md`: one line in the usage block of `evolve ci` (`:655-661`).
- **Red tests first:** AT1, AT6 and AT9. Today no decider, no summary and no verb exist.
- **Other tests:** AT2, AT3, AT5, AT7 and AT8.
- **What S1 does not do:** it adds no policy key, no pin, no signal, no host, no ssh call and no network call. It changes no floor, no gate and no route of a test run. It does not read the real tree in a test, so the repo-contract pack needs no new entry.
- **Protected surface:** none (§5.8). So S1 needs no operator approval of a protected change.
- **Check after the build:** run the verb on the golden directory `<dir>`:
  `evolve ci runner-share --rusage <dir>/run-46452474337-linux-rusage.ndjson --darwin-set <dir>/darwin-set-8c239d5e60f2 --cover-split <dir>/cover-split-8c239d5e60f2 --json`.
  It must print the values of AT7 for all 422 lines. These are 388 `linux` and 22 `mac` packages, 396 and 26 runs, and 1905.46 and 1041.99 CPU-s, with a share of 0.646.

## 11. Requirements on the sibling components

| Id | Component | Requirement | State |
|---|---|---|---|
| R-T0.1 | T0 | `base.burn` gives the model-minutes per ship of each family (T0 slice S5). It is an input of `evolve wave spend`. | Planned in the T0 spec |
| R-T0.2 | T0 | The `agy` burn is citable. T0 lists the cause of `usage_status=unavailable` as an open item. | Open |
| R-T0.3 | T0 | The three copies of the rusage line shape move to the package `rusage` of T0 D10 (L15). | Open, a cleanup |
| R-T1.1 | T1 | A second token pool for the Linux host (LR12). | Open |
| R-T3b.1 | T3b | The key of the verdict store holds `GOOS` and `GOARCH`, so a Linux verdict never admits a reuse on the Mac. | Open: check at S4 |
| R-T3d.1 | T3d | `cmd/evolve` stays in the darwin set, so its shards run on the Mac. | Information |
| R-T5a.1 | T5a | X(N) for N = 1 to 5 (T5a slice S2). It is an input of `evolve wave spend`. | Planned in the T5a spec |
| R-T5c.1 | T5c | T5c sets `fleetbudget.Config.CapacityCycles` from the seats per window of §6.4, and opens slot 6 only after the answer of Q2 (LR22). | Open |
| R-T5c.2 | T5c | T5c cites §6 of this spec for each runner cost, price and seat count, and keeps no copy of them. It keeps only the inputs of its own slot-ramp decision (LR22). | Open |
| R-T5c.3 | T5c | T5c asks T5b for a reader of the stage and of the runner count (its R-T5b.1). The stage is `runners.linux.stage` (§5.5, S4). The runner count is the count of hosts that the operator approves in Q2.1 and Q2.2. In S4, `runners.linux.host` holds one host. | Given by T5b |
| R-LF.1 | Local-first | The `release` profile keeps the `-json` stream of its run, and one `boundary` run keeps a `TEST_RUSAGE=1` stream (S2). | Open |
| R-LF.2 | Local-first | The tier runner of the local floor is the first site of the split of S5. | Open |

## 12. Guards

| Rule | Guard | State |
|---|---|---|
| Each darwin-set package stays on the Mac | AT1, AT2, AT25 | New, S1 and S5 |
| A split goes with its target | AT3 | New, S1 |
| The route has one home | AT5, LR1 | New, S1 |
| The share comes from code | AT7, AT9 | New, S1 |
| No spend before an operator edit | AT13, LR17 | New, S4 |
| Shadow changes no verdict and no floor time | AT14 | New, S4 |
| A pair has a proven tree | AT15 | New, S4 |
| No secret leaves the Mac in the environment | AT16 | New, S4 |
| No untracked secret-like file leaves the Mac in the snapshot | AT26 | New, S4 |
| A host failure never skips a package | AT20 | New, S5 |
| A package moves only with its own agreement | AT19 | New, S5 |
| The Mac backstop stays at each boundary | AT24 | New, S5 |
| The darwin set file is current | `evolve ci darwin-set check` (L3) | Exists |
| Changed functions are at 100% | `cover-changed` | Exists |

## 13. Limits

- The share of L5 is a Linux share on a GitHub runner with 4 CPUs. It is 0.646 over both tiers and 0.692 over the integration tier. The share on this host is not measured until S2 (L6).
- The speed of a Linux core against a Mac core (s of §6.1) is not measured until the first `shadow` wave.
- The demand of L2 is an estimate of the report, not a measure. T0 and T1 measure the CPU of each floor.
- The seat figure rests on a join by time, not by account or tier, and on the weekly window only (§6.4).
- T5b does not move the darwin set. `cmd/evolve`, `internal/bridge`, `internal/core` and `internal/phases/ship` stay on the Mac, and T3d shortens `cmd/evolve`.
- The e2e tier stays on the Mac, because 98.7% of its CPU is in the darwin set (L5).
- A pair proves agreement on the trees of the sample only. It does not prove that a portable package can never fail on darwin. The boundary run and the sample are the backstop (LR18).
- The host holds a copy of the tree. The vendor and the region are an operator choice (Q2.5).
- A network fault moves the load back to the Mac (LR16).
- No test can prove a price. §6.2 gives a date for each price, and marks each price that a figure cannot use.

## 14. Departures from the plan and the item

| Plan or item text | This design | Reason |
|---|---|---|
| Item A4: "the Linux run restores its cache from a remote cache through GOCACHEPROG" | A persistent `GOCACHE` on the disk of a host that stops between waves. No `GOCACHEPROG` (LR11, AT17). | T3b D1 keeps `-count=1`, so only the build cache helps. A cache shared with the Mac gives no hit across GOOS. Under the Go 1.23 of `go.mod`, `GOCACHEPROG` needs `GOEXPERIMENT=cacheprog`, and neither name is in the allowlist (LR11). |
| ADR-0177 decisions 9 and 10, LF plan D13: no local tier runs a Go test on Linux | From S4, the Linux host runs the portable packages for the local floor | A new ADR amends the three before S4 (header). The host is not GitHub, so GitHub still receives only official releases. |
| Item files `.github/workflows/ci.yml`, `.github/workflows/required.yml` | No change (LR21) | ADR-0177 decisions 2 and 13 |
| Item files `go/internal/fleetbudget/` | No change in T5b. T5c feeds the seat figure into `CapacityCycles` (LR22). | The figure sizes the ramp, which is T5c. |
| Plan §6.2: "each package outside the darwin set runs on a Linux runner" | Only a proven package moves. A split of a darwin package stays on the Mac (LR3, LR15). | Item A5, and the coverage of the darwin set |
| Plan P5.3 figure: about $0.70 per ship at 0.84 runner-hours | $0.13 to $0.25 per ship on a host billed by the hour (§6.3) | The plan figure bills 0.84 hours of an 8-core runner at $0.84 per hour for each ship. §6.3 bills 4 cores for each run, only the portable share, at a use of 0.7, on a host at $0.63808 per hour. |

## 15. Open questions

**Q-a. The host vendor and the region.** The operator chooses the vendor and the region of the one Linux host, and accepts a copy of the tree there (Q2.5). *Recommendation:* the line of row Q2.1: one host on demand, billed by the hour, stopped between waves, with its disk and `GOCACHE` kept. The loop hours of a month are not known (Q-d). An hourly host costs no more per ship than a host on all month (§6.3).

**Q-b. The account and the tier of each seat.** No usage reading names its account or its plan tier, and each lane call names only the seat login `isolated` (L16). So the join of a reading to the lanes is by time only, and the seat tier that sets the cost is not known (§6.4). *Recommendation:* the operator gives the tier and S0 now. S3 joins each reading to the seat login of the lane calls before the seat figure is citable.

**Q-c. The capacity of `agy`.** The Gemini window of `agy` ran out about 10 hours into wave 194. Its estimate of about 1,566 model-minutes for each seat window is not citable (L16, §6.4). *Recommendation:* run slots above 5 on `claude` until T0 measures `agy`.

**Q-d. The loop hours of a week.** §6.4 assumes 168. *Recommendation:* the operator gives the hours, and `evolve wave spend` takes them as a parameter.
