# Throughput T3d: the test shards of `cmd/evolve` (architecture spec)

> **Status:** proposed, 2026-12-01. Revision 2 re-scopes T3d under ADR-0177 and answers the critic review of revision 1. Revision 3 answers the second review (section 15).
>
> **Plan:** `docs/plans/pipeline-throughput-10x-2026-11.md`, sections 5, 6.1, 6.2 (T3d), 7 and 8. The plan is in PR #1967 and is not yet on main. Section 13 lists where this spec departs from it.
>
> **Research:** `docs/research/pipeline-throughput-10x-2026-11.md`, finding F3.6 and requirement R6 (also in PR #1967). Earlier evidence: [CI wall variance (research, 2026-11)](../research/ci-wall-variance-2026-11.md) and [CI telemetry and the critical path](ci-telemetry-and-critical-path.md).
>
> **Related design:** ADR-0177, "The pipeline lands and verifies locally, and GitHub receives only official releases". Its spec is `docs/architecture/local-first-integration.md`, and its plan is `docs/plans/local-first-integration-2026-12.md` (the "local-first plan"). All three are proposed on the branch `cl/local-first-integration` and are not yet on main. The T0 spec `docs/architecture/throughput-t0.md` is on the branch `cl/10x-t0-measurement`.
>
> **Decision record:** none yet. This spec changes no timeout and no margin value. D12 and D15 change gate rules, so they wait on the operator (Q4).
>
> **Inbox item:** `throughput-t3d-hub-package-split`. The item is routed to the console, because slice 1 changes the protected path `go/internal/repocontract/datafiles.go` (`go/internal/guards/integrity_surface.go:288`).

**Terms used throughout:**

- **Shard:** one `go test` run of one package. It runs a declared part of the tests of that package.
- **Selector:** the `-run` and `-skip` regular expressions of one shard.
- **Label:** a package and the name of one of its shards, for example `cmd/evolve` shard `a-j`. Each event of the test stream carries it in the fields `Package` and `Shard`.
- **Chain:** the shards of one package, run one after another in one lane.
- **Fan:** the shards of one package, run at the same time.
- **Lane:** one of the test binaries that `go test -p N` runs at the same time.
- **Margin:** the `go test -timeout` value that a test binary ran under, minus the wall time of that binary.
- **Slot time:** the elapsed time of a test. A parallel test counts only the time in which it holds a `-parallel` slot.
- **Local floor:** the test runs on this host that verify a change. They are the lane tiers of each cycle and the floor of each landing and boundary.
- **Release job:** the macOS job of the release PR. Under ADR-0177, GitHub CI runs it only for an official release.
- **Step limit:** the `timeout-minutes` value of the CI step that runs the tests.

## Table of contents

1. [Request](#1-request)
2. [Evidence](#2-evidence)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Failure modes](#6-failure-modes)
7. [Shadow and enforce](#7-shadow-and-enforce)
8. [Rollback](#8-rollback)
9. [Acceptance tests](#9-acceptance-tests)
10. [The first build slice](#10-the-first-build-slice)
11. [Limits](#11-limits)
12. [What changes our mind](#12-what-changes-our-mind)
13. [Departures from the plan](#13-departures-from-the-plan)
14. [Open questions](#14-open-questions)
15. [Review dispositions](#15-review-dispositions)

## 1. Request

On 2026-12-01 the operator asked: "Did we full speed working on 10x latency improvement". The console note for T3d said that the component blocked main. Main CI run 46452474337 failed its macOS job on one check only, the package wall ratchet. The ratchet printed this line at 2026-11-30T17:01:51Z:

```text
cmd/evolve leaves 310.02s of margin to the go test timeout of 1800.00s, under the 600.00s that
min_timeout_margin holds for darwin; slowest tests: TestKBRecallFlip_TextOutputNamesTheDecision
(240.83s), TestKBRecallFlip_ReportsTheRecordedMarginAndAMarginConsistentDecision (235.86s),
TestAmpCycleRetireRejectsBadInputWithoutChangingState (169.15s)
```

On 2026-11-30 the operator also ruled on GitHub CI: "Only when official release" (ADR-0177, Context). GitHub CI now runs only for an official release. The everyday verify is the local floor on this host (ADR-0177, decisions 4 and 8). Revision 2 re-scopes T3d under that rule.

This spec answers three questions:

- How do the tests of `cmd/evolve` split into shards that run faster and cache apart on the local floor of this host (plan component T3d)?
- How does the release job keep its 600 s margin, with no change to a timeout or a margin?
- Which local measurement decides go or no-go for the host slices?

## 2. Evidence

**Sources.**

- **The CI run.** The macOS job of run 46452474337, try 2, ran from 16:31:34 to 17:02:08 UTC on 2026-11-30, at commit `8c239d5e60f2`. Its log, its job steps and its artifact `coverage-macos-latest-go1.23` were read with `gh` on 2026-12-01, before the re-scope. The artifact holds `test-integration.json`, `test-rusage.ndjson` and `runner-samples.ndjson`.
- **The Linux figures.** They come from the job "build + test (Go 1.23, ubuntu, every package and every gate)" of the same run. `evolve ci telemetry` joined the macOS records.
- **The host logs.** They are in the run directories `.evolve/runs/cycle-<n>/` of the plane `runtime`. Each `integration-tier.log` holds the tries of the audit integration tier. Each `ship-repocontract-scan.log` holds the runs of the ship repo-contract gate.
- **The local measurements.** They ran on the console host on 2026-12-01. The host has 14 CPUs and Go `go1.27.2 darwin/arm64`.

Revision 2 used no `gh` call. Each new number comes from the host logs, from the repository at `8c239d5e60`, or from the files of the earlier read. Revision 3 also used no `gh` call. It read the saved copies of the artifact and of the job steps of try 2 with `jq`.

### 2.1 Findings on the CI run

**F1** `cmd/evolve` ran 1489.98 s in the test stream, and the `ok` line says 1489.951 s. The macOS timeout is 1800 s (`DARWIN_TEST_TIMEOUT := 30m`, `go/Makefile:128`). The margin floor is 600 s (`"darwin": "10m"`, `go/.test-latency.json:1412-1413`).

*Implication:* each test binary of `cmd/evolve` on the macOS job must run at most 1200 s. The release job must remove at least 290 s from each binary.

**F2** `evolve ci telemetry` gives this critical path: the job took 1834 s, the test step 1642 s, `cmd/evolve` 1489.98 s, its serial tests 591.5 s. The other large packages ran shorter: `internal/core` 894.85 s, `internal/bridge` 736.27 s, `internal/phases/ship` 509.52 s.

*Implication:* `cmd/evolve` is the slowest package of the macOS job. The next package, `internal/core`, has a margin of 905.15 s.

**F3** The runner has 3 CPUs and 7,516,192,768 bytes of memory (the host line of `runner-samples.ndjson`). The mean CPU busy share was 99.4% over the 594 samples of the serial phase. It was 99.7% over the 896 samples of the parallel phase. Swap stayed at 0. Three large packages ran beside `cmd/evolve`: bridge from 16:37:08 to 16:49:25, core from 16:38:27 to 16:53:23, ship from 16:51:31 to 17:00:00.

*Implication:* the runner has no free CPU. More test binaries at the same time on this runner only move CPU from one package to another.

**F4** The package has 4,271 top-level tests: 4,268 pass and 3 skip. Of these tests, 3,080 call `t.Parallel` (72.1%) and 1,191 do not. The package also runs 1,959 subtests, and 406 of them call `t.Parallel`. The sum of the top-level elapsed times is 3182.08 s.

*Implication:* the tests of many verbs share one binary, and they share its timeout.

**F5** The binary ran in two phases. The serial phase ran from 16:36:45.12 to 16:46:39.24, 594.1 s, and its tests sum to 591.42 s. The parallel phase ran from 16:46:39 to 17:01:35, 896 s, with 2590.66 s of slot time. Thus 2.89 of the 3 slots were busy on average. The model `wall = Σserial + Σparallel / 2.89` gives 1487.8 s against the measured 1489.98 s.

*Implication:* the serial phase is 39.9% of the wall, from 27.9% of the tests. No `-p` or `-parallel` value shortens it. Only binaries that run at the same time can split it.

**F6** The slow tail has many members. The table counts the 4,268 tests that pass.

| Elapsed of one top-level test | Tests |
|---|--:|
| 100 s or more | 6 |
| 30 s to 100 s | 10 |
| 10 s to 30 s | 30 |
| 1 s to 10 s | 347 |
| less than 1 s | 3,875 |

The six slowest tests hold 1050.99 s, 40.6% of the parallel slot time. They read the real module or the real repository, or they build the `evolve` binary:

| Test | macOS CI (s) | Linux CI (s) | What it does |
|---|--:|--:|---|
| `TestKBRecallFlip_TextOutputNamesTheDecision` | 240.83 | 41.52 | builds the knowledge graph of the repository and scores recall (`go/cmd/evolve/cycle_kb_graph_test.go:168`) |
| `TestKBRecallFlip_ReportsTheRecordedMarginAndAMarginConsistentDecision` | 235.86 | 41.71 | the same work, with JSON output (`cycle_kb_graph_test.go:140`) |
| `TestAmpCycleRetireRejectsBadInputWithoutChangingState` | 169.15 | 89.56 | runs `go build ./cmd/evolve`, then runs the binary six times (`go/cmd/evolve/cmd_cycle_retire_amp_test.go:18`) |
| `TestInboxWriters_EveryAutofiledItemCarriesAKnownClass` | 150.91 | 21.67 | scans the write sites of the `go/` module (`go/cmd/evolve/inbox_writers_contract_test.go:64`) |
| `TestLegacyAdvisorDispatch_MatchesTheGolden` | 146.14 | 22.75 | replays a golden matrix of routing variants (`go/cmd/evolve/cmd_router_dispatch_golden_test.go:34`) |
| `TestRatchet_CheckPassesOnTheRealModuleAndRejectsOtherVerbs` | 108.10 | 25.66 | runs `ratchet check` over the real module (`go/cmd/evolve/cmd_ratchet_test.go:33`) |

*Implication:* no single test fix restores 290 s. The slowest test holds 240.83 s of slot time, which is about 83 s of wall.

**F7** The race detector takes most of the CPU of the slow tests. The table gives local CPU seconds (user plus system) of one run of each test. The cover build uses `-covermode=atomic`, as CI does under `-race`.

| Test | Race and cover (s) | Cover only (s) | Race share |
|---|--:|--:|--:|
| `TestKBRecallFlip_TextOutputNamesTheDecision` | 14.19 | 2.12 | 85.1% |
| `TestKBRecallFlip_ReportsTheRecordedMarginAndAMarginConsistentDecision` | 14.13 | 2.12 | 85.0% |
| `TestInboxWriters_EveryAutofiledItemCarriesAKnownClass` | 7.51 | 1.22 | 83.8% |
| `TestLegacyAdvisorDispatch_MatchesTheGolden` | 11.22 | 1.81 | 83.9% |
| `TestRatchet_CheckPassesOnTheRealModuleAndRejectsOtherVerbs` | 10.31 | 1.75 | 83.0% |
| `TestProductionRouter_ReplaysTheLegacyGolden` (serial) | 20.36 | 2.45 | 88.0% |
| Sum of the six | 77.72 | 11.47 | 85.2% |

`TestAmpCycleRetireRejectsBadInputWithoutChangingState` used 49.24 s with race and cover, and 50.62 s with neither. Its cost is the `go build` child, and the race detector does not change it. The console note says that the slowest test takes about 1 s locally. The cover-only run of that test took 2.34 s of wall, and the race and cover run took 20.26 s.

*Method:* `go test -c -tags integration [-race] -covermode=atomic -coverpkg=./cmd/evolve -o <scratch> ./cmd/evolve`, then `/usr/bin/time -l <binary> -test.run '^<name>$' -test.count=1` in `go/cmd/evolve`. The load average of the host was 17.93 to 58.99 during the runs, so the CPU figures are more stable than the wall figures.

*Implication:* a test-only fix keeps the race share. A removal of `-race` from some tests changes a gate, and only the operator can approve it (Q1).

**F8** macOS spends half of the CPU of `cmd/evolve` in the kernel. On macOS the package used 643.17 s user and 635.51 s system, with 3,102,662 involuntary context switches and a peak of 1719.75 MB. On Linux (4 CPUs) the same package ran 375.05 s, with 303.74 s user and 51.23 s system. The system time on macOS is 12.4 times the Linux value. The summed test elapsed is 3182.08 s on macOS and 731.83 s on Linux. The variance research found the same pattern (its F4.7).

*Implication:* process starts, file I/O and the race detector make each test about 4.35 times slower on the macOS job.

**F9** The package grows. The 2026-10 runs had 3,238 tests, and `cmd/evolve` ran 484 s to 781 s on the 3-core host (variance research, F4.1). Batch PR #1948 ran it in 961.282 s (research F3.6). This run has 4,271 tests and 1489.98 s. The macOS job also gets one of two host classes, and the wall of `cmd/evolve` swings 2.54 times by class (variance research, F4.5).

*Implication:* the margin falls each time tests land. The fix must grow by data, and the ratchet must keep a watch on each binary.

**F10** The latency tool keys each result by package:

- `testlatency` keeps the last package-level result as the wall (`go/cmd/testlatency/report.go:99-104`). Two runs of one package in one stream collide, and the ratchet sees one run only.
- The CPU judge adds the rusage records of one package (`go/cmd/testlatency/cpujudge.go:43`).
- The margin check reads each package of the report (`go/cmd/testlatency/ratchet.go:68-82`). The timeout check does the same (`ratchet.go:98-106`).
- `tighten` lowers a p90 only for a package that has a record (`ratchet.go:132-141`). The record of `cmd/evolve` is p90 178.07 (`go/.test-latency.json:23-26`).
- `testrusage` names each record by its working directory (`go/cmd/testrusage/main.go:119-121`).

*Implication:* a shard needs its own key in the test stream. Without it, a split fails open: the ratchet checks one shard and ignores the other.

**F11** The repository already splits a package for coverage. `go/.cover-split` line 8 splits `./internal/phases/ship/shiptest` from `./internal/phases/ship`. `coversplit.Plan` takes the split package out of the main run (`go/internal/coversplit/coversplit.go:78-99`). The Makefile runs each extra plan line in the background (`go/Makefile:157-161`), and the merge joins the profiles (`coversplit.go:124-148`).

The build floor reads the same plan and runs the runs in sequence (`go/internal/core/build_floor_reviewer.go:339-347` and `:411-433`). A split package imports the package that it tests. `cmd/evolve` is `package main`, and no other package can import it.

*Implication:* `.cover-split` cannot carry `cmd/evolve`. A shard of `cmd/evolve` must be a run of the same package with a selector. The planner, the background run and the merge can carry such a run.

**F12** The local Go 1.27.2 source gives the test cache rules (`src/cmd/go/internal/test/test.go`; `go help test`):

- `-run`, `-skip`, `-timeout` and `-coverprofile` are cacheable flags (`test.go:1852-1868`).
- A cached result skips the link step (`test.go:1571-1580`).
- With `-exec`, `go test` passes no `-test.testlogfile` (`test.go:1592-1594`). `saveOutput` then finds no `testlog.txt` and stores no result (`test.go:2168-2185`). T0 measured this on this host (its F9).
- `TEST_RUSAGE=1` adds `-exec bin/testrusage` (`go/Makefile:131-132`).
- `-count=1` turns the cache off. The integration recipe (`go/Makefile:135`), the build floor (`build_floor_reviewer.go:296`), the audit tier (`go/internal/phases/audit/ciparitygate/tier.go:29`) and the ship gate (`go/internal/phases/ship/repocontract.go:170`) use it.
- Only files inside the module count as test inputs. A test binary that runs directly has no cache.

*Implication:* a shard caches only as a `go test` run with no `-exec` and no `-count=1`. While each runner uses `-count=1`, `TEST_RUSAGE` costs no cache, so a host measure keeps it. The cache goal waits on T3b.

**F13** A cold local `go test -c -race -cover` of `cmd/evolve` took 89.74 s of wall and 60.14 s of user CPU. The same command again took 4.92 s, and `go test -x` printed no `compile` step.

*Implication:* a second shard reuses the compile of the first through the build cache.

### 2.2 Findings on this host

**F14** The lane tiers of this host run `cmd/evolve` for 7 to 17 minutes. Each run gets the lane share of `-p` and `-parallel` (`go/internal/lanebudget/lanebudget.go:86-96`). The tier logs show 1 or 2 slots.

| Host run | Command in the log | `cmd/evolve` wall (s) | Result |
|---|---|--:|---|
| Audit integration tier, cycle 2586, 2026-11-21 | `go test -race -count=1 -p 1 -parallel 1 -tags integration`, with the 10 m default timeout | 600.675, 600.817, 600.660, 600.706 | four timeouts: "panic: test timed out after 10m0s" |
| The same cycle, `-p 2 -parallel 2` | the same command | 600.704 and 509.737 | one timeout and one pass |
| Audit integration tier, cycle 2730, 2026-11-30 | `go test -race -count=1 -timeout 20m -p 2 -parallel 2 -tags integration` | 864.588 and 995.338 | one red test and one pass |
| Ship importer backstop, cycles 2675, 2710, 2729 and 2730, 2026-11-28 to 2026-11-30 | `go test -json -count=1 -timeout 20m`, no `-race` (`repocontract.go:167-175`) | 420.888 to 755.011, in 8 runs | 7 pass and 1 red |

Each tier command also names one or two other package patterns. In each log file, `cmd/evolve` has the longest wall. The next longest is `internal/ciparity`, at 102.017 s in the tier log of cycle 2730. In the scan logs, it is `internal/cli/gccmd`, at 515.749 s in cycle 2710.

*Implication:* `cmd/evolve` sets the time of each lane tier that selects it. In cycle 2730 its two tries held the audit tier for 1859.926 s. The pass left 204.662 s to its 20 m timeout.

**F15** Five runners start `cmd/evolve` on this host. Two plan sources feed them.

| Runner | Flags of the `go test` run | Plan source | Deadline over the binary |
|---|---|---|---|
| Build floor (`build_floor_reviewer.go:295-299`) | `-count=1 -timeout 20m -coverprofile`, the lane share, no `-race` | `coversplit.Plan` (`:339-347`) | none |
| Audit integration tier (`tier.go:27-30`) | `-race -count=1 -timeout 20m -p k -parallel k -tags integration` | `ciparity.TierScope` (`tier.go:74-95`) | 21 m: the timeout plus `tierAttemptMargin` (`ciparitygate.go:69-81`) |
| Ship importer backstop (`repocontract.go:167-175`) | `-json -count=1 -timeout 20m`, the lane share | the import closure of the change | not read for this spec |
| `evolve floor run`, tier `integration` (`go/cmd/evolve/cmd_floor.go:50`) | `make test-integration`: `-race -count=1 -timeout 20m`, cover, the Go default `-p` (`go/Makefile:124-135`) | the `coversplit` command | none |
| The landing floor at `local` (ADR-0177, decision 8) | `make build test-integration` and the ratchet of `go.yml:71-75` (local-first section 5) | the `coversplit` command | not built |

*Implication:* the shard planner must serve `coversplit` and the tier scope. On the audit tier, a shard that starts after another shard ends can outlive the 21 m deadline (F18).

**F16** The landing floor at `local` runs the package wall ratchet of CI with no change (ADR-0177, which cites ADR-0144; local-first section 5). The ratchet takes `min_timeout_margin` by `runtime.GOOS` (`go/cmd/testlatency/ratchet.go:68-77`, `:247`), and this host is darwin. The ratchet of `go.yml:71-75` passes no `-test-timeout`, so it takes the default `20m` (`go/cmd/testlatency/main.go:117`). That value equals the timeout of `make test-integration` (`go/Makefile:124`). But row 2 of local-first section 5 says that the local ratchet "takes the `-test-timeout` of `go.yml:212`", which is 30 m.

*Implication:* on this host, each test binary of `make test-integration` must run at most 600 s. If the local ratchet takes 30 m for a 20 m run, it reports 600 s more margin than the binary has (D14, Q5).

**F17** Under ADR-0177, GitHub main moves only at an official release, through one release PR and its GitHub CI (decisions 2 and 13). A red release adds no tag, and its fix lands locally first (decision 15). The release job runs `make test-integration-darwin` and the ratchet with the 30 m timeout (`.github/workflows/go.yml:179-213`). The macOS job of run 46452474337 had four tries at `8c239d5e60`:

- Tries 1 and 3 were cancelled with no steps after about 15 minutes (local-first plan, F2.1).
- Try 2 failed the ratchet at 1489.98 s (F1).
- Try 4 was in progress at 17:40:18Z (local-first plan, F2.1). The critic review of revision 1 reports that it passed, with `cmd/evolve` at 1101.165 s. Revision 2 did not read that log again.

*Implication:* the fault is intermittent by host class (F9). A release job on the slow class fails, and one on the fast class can pass. A shadow of the release job needs a GitHub run for each local verdict, and ADR-0177 rejects that cost (its "Rejected" list).

**F18** The test step of the macOS job has `timeout-minutes: 45` (`go.yml:180`). `TestDarwinCIStep_OutlastsTheTestTimeout` requires a step limit above `DARWIN_TEST_TIMEOUT`, "so that a timeout names the slow test" (`go/internal/ciparity/darwin_budget_test.go:87-104`). In try 2 the step started at 16:34:21Z. `cmd/evolve` started at 16:36:44.618Z, 144 s later (the job steps of try 2 and the stream). The first event of the stream by `Time` is the start of the split run of `shiptest`, at 16:35:18.150Z, 57.15 s after the step start. The first line of the stream file is the start of `cmd/evolve`, because the recipe appends each split stream after the main run (`go/Makefile:168-172`).

*Implication:* a binary that starts s seconds into the step names its hung test only if s + 1800 < 2700, that is, s < 900. A single run starts near 144 s. In a chain, the last shard starts after the earlier shards end, so its start can pass 900 s. The stream does not hold the step start, so a check of this bound needs the step start as an input.

**F19** The test stream has readers outside `testlatency`:

- `evolve ci classify` reads `test-integration.json` from each `coverage-*` artifact, the macOS artifact too (`go/internal/ciwatch/classify_testjson.go:20-63`). `touchedFact` maps `Package` to a directory (`go/internal/ciwatch/classify.go:310-338`).
- A failure in a touched package is `real`. A failure in an untouched package that passes on rerun is `flake-evidence` (`classify.go:55-63`).
- `evolve ci telemetry` keeps one run for each `Package`, and the last package result sets its wall (`go/internal/citelemetry/packages.go:104-123`). It joins the rusage records by the package suffix (`packages.go:171-196`).
- At `local`, the verdict record lists the red packages and tests, and the main-red stop takes its keys from that list (local-first section 6).
- `encoding/json` ignores an object key that has no struct field (`go doc encoding/json.Unmarshal`).

*Implication:* a label inside `Package` changes the path that `classify`, `telemetry` and the verdict record read. A separate `Shard` field leaves these readers unchanged, except the merge of two runs in `telemetry`.

**F20** A split run writes its stream to `coverage.run.<n>.out` (`go/Makefile:160`). The recipe copies that file into `TEST_JSON` only after `wait` (`go/Makefile:168-172`), and it deletes the file at its end (`:185`). The upload step of the darwin job names six files and no `coverage.run` file (`go.yml:224-230`). `go test -json` writes each event at once, also for more than one package (the local Go 1.27.2 source, `src/cmd/go/internal/test/test.go:1486`).

*Implication:* if the step limit stops the recipe, the events of a background run stay only in its `.out` file. The artifact of today does not hold that file.

### 2.3 Worked example: the failed run as two shards

A selector such as `^(Test|Fuzz|Example)(A|B|C|D|E|F|G|H|I|J|K)` splits the test names at the letter after the prefix. The table applies two selectors, `a-k` and `a-j`, to the per-test times of try 2. It predicts each wall with the model of F5. The shard `a-j` is `a-k` without the 9 tests of the letter K. These 9 tests are all parallel, and they hold 476.69 s of slot time (revision 3, `jq` over the saved stream).

| Run | Top-level tests | Σ serial (s) | Σ parallel slot time (s) | Wall (s) | Margin (s) |
|---|--:|--:|--:|--:|--:|
| Single run, measured | 4,271 | 591.42 | 2590.66 | 1489.98 | 310.02 |
| Shard `a-k`, predicted | 1,545 | 195.90 | 1467.11 | 703.6 | 1096.4 |
| Shard `rest` after `a-k`, predicted | 2,726 | 395.52 | 1123.55 | 784.3 | 1015.7 |
| Shard `a-j`, predicted | 1,536 | 195.90 | 990.42 | 538.6 | 1261.4 |
| Shard `rest` after `a-j`, predicted | 2,735 | 395.52 | 1600.24 | 949.2 | 850.8 |

In each shard, the longest parallel test is shorter than the predicted parallel phase. These tests take 240.83 s and 146.14 s for `a-k`, and 169.15 s and 240.83 s for `a-j`. The model therefore holds. The chain runs the two shards one after another in the lane that `cmd/evolve` holds today. The CPU share of that lane therefore stays as measured.

*The step bound:* the chain starts shard `rest` after the first shard. A hang in `rest` meets its own timeout first only if `rest` starts before 900 s into the step (F18). With the numbers of try 2, `rest` starts near 144 + 703.6 + 5 = 852.6 s after `a-k`, and near 144 + 538.6 + 5 = 687.6 s after `a-j`. The bound thus leaves 47.4 s after `a-k` and 212.4 s after `a-j`.

*The choice of the boundary:* the first shard can run up to about 751 s, and `rest` up to 1200 s (F1). Let both shards run slower than the model by one fraction. Then `a-k` keeps both bounds only up to 6.7% (47.4 / 703.6), and `a-j` keeps both up to 26.4% ((1200 − 949.2) / 949.2). The test count grew 32% from the runs of 2026-10 (3,238 to 4,271, F9), so slice 1 takes `a-j`.

*Limits of the prediction:* the model does not count the second link and the second `TestMain` (about 5 s locally, F13). It also does not count the process-wide caches that each shard builds again, for example the module walk of `loadModuleSourceFiles` (`go/cmd/evolve/module_scan_loader_test.go:99`). The contention also changes over time. The local acceptance reports the wall difference between the sharded run and the single run (section 10).

No host record of the per-test times exists yet, so this spec gives no host prediction. Slice 2a measures the host walls (D16).

## 3. Goals and non-goals

| Id | Goal | Measure | Target |
|---|---|---|---|
| G1 | The local floor runs `cmd/evolve` faster on this host (T3d, R6) | the longest label wall of the fan, against the single-run wall of `cmd/evolve` in the same `TEST_SHARD_SHADOW` record | 0.65 or less, in each record of two full waves |
| G2 | Each test binary on this host keeps its margin | the margin of each label against the timeout of its own recipe (D14) | 600 s or more |
| G3 | The release job keeps its darwin margin | the release ratchet: the margin of each label, and the two chain checks (D15) | 600 s or more for each, with the host class recorded |
| G4 | No timeout or margin value changes | `TEST_TIMEOUT`, `DARWIN_TEST_TIMEOUT` and `DARWIN_PARALLELISM` (`go/Makefile:124-129`), `addedtests.PackageTimeout`, `tierAttemptMargin`, the limits of `go.yml:154` and `:180`, the file `go/.test-latency.json`, and the constants of `ratchet.go` and `cpujudge.go` | no change |
| G5 | Each test runs once | the sum of the top-level test counts of the labels | equal to the count of `go test -list '.*' -tags integration ./cmd/evolve` at the same tree on the same OS, less the `Benchmark` names |
| G6 | The coverage of `cmd/evolve` stays | the statement coverage of `go/cmd/evolve` in the merged profile, read as `covchanged.ParseProfile` reads it: duplicate blocks merge with OR, as `coverstrict.measureFloor` counts them | the single-run value minus 0.1 points or more, and a green `cover-changed` or `cover-changed-darwin` |
| G7 | The shards cache apart on this host | `GODEBUG=gocachetest=1` on a re-run of an unchanged shard, with no `-count=1` and no `TEST_RUSAGE` | a cache hit, after T3b |
| G8 | One local measure decides go or no-go | `.base.package_walls` of `evolve wave latency --json`, with `n`, `coverage` and `citable` | the rule of D17 |

The target of G1 is a judgment. The runner model of section 2.3 predicts 784.3 / 1489.98 = 0.53 for the longer shard of `a-k`, and 949.2 / 1489.98 = 0.64 for that of `a-j`. Slice 1 takes `a-j` for the release chain, so the fan of slice 2 can need its own boundary (section 12).

**Non-goals.**

- This spec does not lower the CPU of the tests. Section 14 lists the test fixes as open items.
- It does not remove `-race` from any test (F7, Q1).
- It does not move macOS tests to Linux. That is plan component T5b, and it waits on plan question Q2.
- It does not split `package main` into packages now. That is design C, the path for a later step (section 12).
- It does not change which GitHub CI runs. ADR-0177 decides that.
- It does not shard the ship importer backstop (Q6).

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. Declared `go test` shards | A data file declares selectors. Each shard is a `go test -run -skip` run of the package. Shards share one compile through the build cache. The caller runs them as a chain or as a fan. |
| B. Direct binary shards | `go test -c` builds the binary once. Each shard runs the binary through `go tool test2json -p <label>`. |
| C. Package split | The verb families move out of `package main` into `internal/cli/<family>` packages, each with its own tests. |
| D. Test diet | The slowest tests get cheaper, for example one knowledge-graph build for both `TestKBRecallFlip_*` tests. |
| E. macOS subset | The macOS job runs only the tests of `cmd/evolve` that differ on macOS. Linux runs the rest. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reasons follow the table.

| Criterion | A | B | C | D | E |
|---|--:|--:|--:|--:|--:|
| Keeps the release margin now, with no timeout or margin change (G3, G4) | 5 | 4 | 2 | 2 | 5 |
| Keeps every gate: race, coverage, `cover-changed-darwin` | 5 | 4 | 5 | 4 | 1 |
| Lowers the host floor wall when CPU tokens are free (G1) | 4 | 4 | 5 | 2 | 1 |
| Shard results cache apart on this host (G7) | 3 | 1 | 5 | 1 | 1 |
| Size of the first PR | 4 | 3 | 1 | 3 | 3 |
| No new test interference | 4 | 4 | 3 | 5 | 5 |
| Reversible through data | 5 | 3 | 1 | 2 | 4 |
| **Total** | **30** | **23** | **22** | **19** | **20** |

**Why each score.**

- **A.** Each shard has its own timeout, so each margin grows (section 2.3). On this host, a fan splits the serial phase, which no `-p` value can split (F5). Interference scores 4: two binaries of one package at the same time can collide in its directory, so the host fan starts in shadow. The cache scores 3: all shards share one binary, so an edit of `cmd/evolve` misses every shard (F12). One data line reverses it.
- **B.** It restores the margin and gives each label for free. It has no test cache (F12), so it fails G7. Its fan has the same interference risk as the fan of A. It also copies the binary invocation of `go test`, for example `-test.paniconexit0` and the coverage flags.
- **C.** It is the only design with edit-level reuse: an edit of one verb misses one package. The package has 1,045 Go files, 286 of code and 759 of tests, so the move is many PRs. It cannot fix the next release.
- **D.** F6 shows a long tail. Even a free top six gives about 1490 − 1051 / 2.89 = 1126 s of wall, a margin of 674 s, with no room for growth (F9). Each change also touches the intent of a test.
- **E.** It removes most of the macOS cost of the release job. But `cmd/evolve` is in `go/.darwin-set` (line 6), and `cover-changed-darwin` reads the coverage of the macOS run (`go/Makefile:277-278`, `go.yml:189-198`). A changed function of `cmd/evolve` then has no macOS coverage, and the gate fails. It changes a gate and does nothing on this host.

**Why A wins.** A is the only design that keeps the release margin now and also speeds and caches the host floor. It reuses the planner, the background run and the merge of F11. B fails the cache goal. C, D and E are slower, change a gate, or do nothing on this host. D stays useful as separate fixes, and C stays the long-term path (section 12).

**Rejected variants of A.**

| Variant | Why it is rejected |
|---|---|
| Shard lines in `go/.cover-split` | The file means "a test package split from the package it tests", and `coversplit.Unlisted` pins that meaning (`go/internal/coversplit/detect.go:41-58`). One file must hold one kind of line. |
| A fan on the release job | The runner is saturated (F3). A fan takes CPU from `internal/core`, whose margin is 905.15 s (F2). |
| A chain on the audit tier | A chain gives no speed, and the second shard can outlive the 21 m deadline of the tier (F15, F18). The other host runners have no such deadline (Q8). |
| A label inside `Package` | `classify` then maps a failure to a directory that no change touches. A failure that passes on rerun then gets `flake-evidence`, not `real` (F19). |
| A label from the order of runs (`#2`) | A new shard shifts every later label, and a reader cannot map a label to a selector. |
| Shards by serial and parallel tests | The selector must list about 1,191 names, and each new test edits it. |

## 5. The design

### 5.1 Overview

The planner reads the shard file beside the cover-split file. It takes a sharded package out of the main run and adds one run for each shard. The caller chooses the run order. The release job runs a chain in one lane, because its runner is saturated (F3). Each host runner runs a fan, because each host deadline is near the binary timeout (F15, F18). The latency tool keys each result by its label, and the ratchet checks each label.

```mermaid
flowchart LR
  S["go/.test-shards"] --> P["coversplit -shards"]
  C["go/.cover-split"] --> P
  P --> M["main run: the other packages"]
  P --> O{"run order of the caller"}
  O -- "release job, slice 1" --> H["chain: shard a-j, then shard rest"]
  O -- "host runners, slices 2 and 3" --> F["fan: one go test -c, then the shards together"]
  H --> T["testlatency -shard NAME adds the Shard field"]
  F --> T
  M --> J["test-integration.json"]
  T --> J
  J --> R["ratchet: the margin of each label, the chain check"]
  J --> W["HOST_PACKAGE_WALLS, slice 2a"]
  M --> V["coverage merge"]
  H --> V
  F --> V
```

### 5.2 The shard file

`go/.test-shards` is new data. Each line is `./<package> <shard> <regex>`. The planner adds an implicit last shard, `rest`, for each listed package.

```text
# testshards: the go test runs of one package, split by test name.
# One `./<package> <shard> <regex>` per line, in order. Shard k runs the
# tests that match its regex and no earlier regex of the package. The
# implicit last shard `rest` runs every other test of the package.
./cmd/evolve a-j ^(Test|Fuzz|Example)(A|B|C|D|E|F|G|H|I|J)
```

### 5.3 Decisions

| Id | Decision | Because | Test |
|---|---|---|---|
| D1 | `go/.test-shards` declares the shards of a package, one line for each shard, in order. The planner adds the shard `rest` last. | F11 | `TestParseShards_ReadsADeclaredShardAndAddsTheRestShard` |
| D2 | A regex starts with `^`. It holds only letters, digits and the characters `_ ^ $ \| ( )`, and it compiles. A name matches `[a-z0-9-]+`, is unique in its package and is not `rest`. A bad line stops the plan with exit 1 and names the line. | The recipe splits a plan line into words, and the shell expands `* ? [` (`go/Makefile:160`). | `TestParseShards_RefusesABadLineAndNamesIt` |
| D3 | Shard k runs `-run=R_k`. For k > 1 it also runs `-skip=R_1\|…\|R_(k-1)`. The shard `rest` runs `-skip=R_1\|…\|R_n`. The first match wins, so each test runs in exactly one shard. | G5 | `TestPlanWithShards_TheSelectorsPartitionTheTestNames` |
| D4 | `coversplit.PlanWithShards(pkgs, splits, shards)` takes a sharded package out of the main run. It adds one run for each shard, in file order. If no other package stays, the plan has no main run. `coversplit.Plan(pkgs, splits)` calls it with no shards, so its output does not change. | F11. The build floor calls `Plan` (`build_floor_reviewer.go:347`). `Plan` omits an empty main run (`coversplit.go:92-94`). | `TestPlan_WithoutShardsPrintsTheSamePlanAsBefore`, `TestPlanWithShards_OnlyTheShardedPackageGivesNoMainRun` |
| D5 | `coversplit -shards FILE` prints each shard run as `shard=<name> <selectors> <package>`. A named file that does not exist stops the plan with exit 1 and names the file. Without the parameter it prints the plan of today. The recipe finds a shard run by the prefix `shard=`, not by its line number. | A scope is a CLI parameter, not an environment value. The recipe takes line 1 as the main run today (`go/Makefile:157-159`). | `TestMain_TheShardsParameterPrintsALabelledLineForEachShard`, `TestMain_AShardFileThatDoesNotExistStopsThePlan` |
| D6 | `testlatency -shard NAME` copies a test stream and adds `"Shard":"NAME"` to each JSON event. `Package` stays the import path. Each other line passes unchanged. | F10, F19 | `TestShard_AddsTheShardFieldAndKeepsThePackage` |
| D7 | `testlatency` keys each result by package and shard. It exits 2 when one stream holds two package results for one label, and it names the label. | F10: today the last result wins with no message. | `TestParse_TwoResultsForOneLabelFailAndNameIt` |
| D8 | The ratchet fails a label that has no top-level test result, and it names the label. This applies only to a package result with a non-empty `Shard` field. An unsharded package with no test result passes, as today. | A selector that matches no test passes with "no tests to run". The streams of `TestC2723_002_TheThresholdIsDataDrivenAndExactAtTheBoundary` hold only a package result (`go/acs/cycle2723/predicates_test.go:100-117`). | `TestRatchet_AShardWithNoTestFailsAndNamesIt`, `TestRatchet_AnUnshardedPackageWithNoTestEventsStillPasses` |
| D9 | A chain runs the shards one after another in one background job, beside the main run. Each shard writes its own profile, stream and status. Every shard runs, and a red shard fails the recipe. The stream of plan line n goes to `coverage.run.<n>.out` while the shard runs. The upload step of the darwin job adds `go/coverage.run.plan` and `go/coverage.run.*.out`. | F3, F13. F20: else a step that the limit stops leaves no event of the shard in the artifact. | `TestMakeTestIntegration_AShardedPackageRunsAsAChainAndKeepsItsCoverage`, `TestMakeTestIntegration_AStoppedChainLeavesTheRunEventOfTheHungTest`, `TestDarwinUpload_KeepsTheShardStreamsOfAStoppedStep` |
| D10 | When `TEST_PARALLEL` is N, each `go test` run of the recipe gets one `-p` value: N minus the lanes of the shards, at least 1. This applies to the main run, the split runs and the shard runs. A chain takes one lane. A fan takes one lane for each shard. Make computes the value when it expands the recipe, from the lines of the `TEST_SHARDS` file. An empty shard file keeps `-p` N. | F3: the lane count sets the CPU share of each package. `TestC2563_001_TheDarwinSetPassesTheSameParallelismOnA3CoreAnd5CoreHost` and `TestC2563_002_TheCIInvocationOfTheDarwinSetKeepsTheFixedParallelism` read `make -n` and require one literal positive `-p` in each `go test` run (`go/acs/cycle2563/predicates_test.go:97-126`). A value that the shell computes at run time prints as a variable. | `TestMakeTestIntegration_TheChainTakesOneLaneOfTestParallel`, and the pins `TestC2563_001_TheDarwinSetPassesTheSameParallelismOnA3CoreAnd5CoreHost`, `TestC2563_002_TheCIInvocationOfTheDarwinSetKeepsTheFixedParallelism`, `TestMakeIntegrationDarwin_FixesParallelismWithoutChangingTheFullSuite` |
| D11 | The Makefile declares `TEST_SHARDS :=` at file scope, not with `?=`. Only a target or a make command-line variable sets it. In slice 1, only `test-integration-darwin` sets `TEST_SHARDS = .test-shards`. The recipe runs the chain only. It has no variable for the run order. Slice 2 adds the run-order seam, and its policy key resolves that seam. | The project reads no control value from the environment. `TEST_TIMEOUT ?=` reads the environment (`go/Makefile:124`), and this variable must not. A run-order variable with one legal value is a mode knob without a force, and slice 2 then holds two homes of one choice. The lane count of D10 has a second reader of the shard file (the `sed` line in the Makefile). `TestMakeTestIntegration_TheLaneCountMatchesThePackagesOfTheRealShardFile` compares it with `coversplit.LoadShards` for the real `go/.test-shards`. | `TestMakeTestIntegration_NoShardFileRunsThePackageOnce` |
| D12 | The margin and timeout checks apply to each label, not to each package. The p90 watch and `tighten` use the sum of the label walls of a package. The CPU judge keeps the sum under the package. | F10. This changes the unit of `min_timeout_margin` from the package to the test binary (Q4). | `TestRatchet_EachShardMeetsTheMarginOnItsOwn`, `TestRatchet_ThePackageWatchSumsTheLabelWalls`, `TestTighten_LowersTheRecordByThePackageSum` |
| D13 | A rebalance changes only `go/.test-shards`. While the release job runs a chain, a rebalance only moves the letter boundary. The first shard is the shorter one, and its predicted wall must stay under 751 s. A third shard on the release job needs a fan or design C. | F9, F18, section 2.3 | covered by D1 to D3 and D15 |
| D14 | The ratchet takes the `-test-timeout` of the recipe that wrote the stream. The release job takes `print-test-timeout-darwin` (`go.yml:212`). A host run of `make test-integration` takes 20 m. | F16: the margin of a binary is against its own timeout. | TestLocalFloor_TheRatchetTakesTheTimeoutOfItsRecipe, with the build of ADR-0177 (Q5) |
| D15 | The release ratchet gets `-step-limit` from the new target `print-test-step-limit-darwin`, and `-step-start` from the test step (section 5.6). For each sharded package, it fails in two cases and names the package. First, the step limit minus the sum of the label walls is under `min_timeout_margin`. Second, the start of one label after the step start, plus the test timeout, is not under the step limit. Both parameters are optional for a stream with no `Shard` field. The home of the 45 m is `go.yml:180`, and the target is a pinned copy. | F18: the chain runs inside one step, and a hang names its test only when its own timeout comes first. The step start is measured, not declared. In try 2 the first event came 57.15 s after the step start, and the compile sets that gap. `TestC2723_003_TheMacOSCIStepFailsTheJobWhenTheCommittedThresholdIsBroken` runs the ratchet line of `go.yml` in a directory with no Makefile (`go/acs/cycle2723/predicates_test.go:419-437`). This adds a gate rule (Q4). | `TestRatchet_AChainOverTheStepBudgetFailsAndNamesThePackage`, `TestRatchet_AShardThatStartsTooLateForItsTimeoutFails`, `TestRatchet_AShardedStreamWithoutTheStepParametersExitsTwo`, `TestRatchet_AnUnshardedStreamTakesEmptyStepParameters`, `TestDarwinRatchetStep_PassesTheStepLimitAndTheStepStart`, `TestMakePrintTestStepLimitDarwin_MatchesTheDarwinStep` |
| D16 | Slice 2a: the integration tier of the local floor runs `make test-integration` with `TEST_JSON` and `TEST_RUSAGE`. It then emits one `HOST_PACKAGE_WALLS` signal. `evolve wave latency --json` gives the signals as `.base.package_walls`, with `n`, `coverage` and `citable`. Slice 2a needs the `base` reader of T0 D15. | T0 gives no duration for each package, and its Q5 gives the measure to T3d. The ratchet refuses a run with no `-rusage` (`go/cmd/testlatency/ratchet.go:221-222`). F12: while each runner uses `-count=1`, `-exec` costs no cache. T0 D15 to D17. | TestFloorRun_TheIntegrationTierEmitsTheHostPackageWalls, TestWaveLatency_PackageWallsCarryNCoverageAndCitable |
| D17 | The go/no-go of slices 2 and 3 reads the citable records of two consecutive full waves. Section 7 gives the rule. | plan T3d: "If `cmd/evolve` is not the slowest package, drop this component". | TestWaveLatency_PackageWallsCarryNCoverageAndCitable |
| D18 | Slice 2: the policy key `test_shards.local_floor` (`off`, `shadow`, `enforce`; default `off`) selects the host floor behavior. A fan first runs one `go test -c` with the same flags, then starts the shards together. | Plan D12: each mode is a value in `.evolve/policy.json`. F13, F15, F18 | slice 2 tests (section 9) |
| D19 | Slice 3: the policy key `test_shards.lane_tiers` (same values) selects the shards of the build floor and the audit tier. Both run a fan. | F14, F15. The cache goal G7 waits on T3b. | slice 3 tests (section 9) |

### 5.4 Where `cmd/evolve` runs, and the slice that shards it

| Runner | Slice | Run order | Why |
|---|---|---|---|
| The release job (`make test-integration-darwin`) | 1 | chain | The runner is saturated, and a chain keeps the CPU share of today (F3). |
| `evolve floor run`, tier `integration`, and the landing floor at `local` | 2 | fan | The host has 14 CPUs, and T1 gives the floor its tokens. |
| The build floor | 3 | fan | It reads the same planner (`coversplit.Plan`). |
| The audit integration tier | 3 | fan | Its 21 m deadline cannot hold a chain (F15, F18). |
| The ship importer backstop | none | single run | It plans by the import closure, not by `coversplit` (Q6). |
| The Linux release job and the macOS weekly run | none | single run | Section 11 gives the margin of each. |

### 5.5 The label and its readers

| Reader | What it reads | Change | Test |
|---|---|---|---|
| `testlatency` report and ratchet (`report.go`, `ratchet.go`) | `Package`, `Test`, `Elapsed` | keys by package and shard (D7, D8, D12, D15) | section 9 |
| `testlatency -render` | `Output` | none | none |
| `testrusage` and the CPU judge (`go/cmd/testrusage/main.go:119-121`, `cpujudge.go:43`) | the working directory | none: the two records of one package add up | `TestRatchet_TheCPUJudgeSumsTheRecordsOfAShardedPackage` |
| `evolve ci classify` (`classify_testjson.go:20-63`, `classify.go:310-338`) | `Action`, `Package`, `Test` | none: it ignores `Shard` (F19) | `TestReadTestJSONFailures_AShardedStreamKeepsThePackageAndTheTest`, `TestClassify_AShardFailureInATouchedPackageIsReal` |
| `evolve ci telemetry` (`packages.go:104-123`) | `Package`, `Test`, `Action`, `Elapsed`, `Time` | keys each run by package and shard, and prints the label. The rusage of a label is `unknown`. | `TestCollectPackages_KeepsEachShardOfAPackageApart` |
| The verdict record and the main-red stop at `local` (local-first section 6) | the red packages and tests | none: `Package` stays the import path | built with ADR-0177 |
| `HOST_PACKAGE_WALLS` (D16) | each package result | adds the label walls of a package, as D12 does | slice 2a tests |
| `TEST_SHARD_SHADOW` (D18) | each label result | new reader | slice 2 tests |

### 5.6 The margin of each test binary

The margin gate has two parts, and a shard must keep both:

- **The margin of a binary.** Each binary keeps 600 s between its wall and the timeout that it ran under. D12 checks each label. D14 gives the ratchet the timeout of the recipe that wrote the stream.
- **The deadline over a binary.** The step limit or the tier deadline must outlast the timeout of each binary from its start. Then a hang meets the `go test` timeout, and the output names the test (F18).

| Runner | Timeout of a binary | Deadline | A hung shard meets its own timeout when |
|---|---|---|---|
| The release job, chain | 30 m | the step limit of 45 m; the first binary starts near 144 s | the shard starts before about 900 s into the step, as D15 checks |
| The host runners, fan | 20 m | 21 m on the audit tier; none on the other runners | as for a single run today, because each shard starts right after the one compile |

The chain is the one case with a gap. This spec closes it in three ways:

- D15 fails a chain whose label walls leave less than 600 s to the step limit.
- D15 also fails a label that starts too late for its own timeout to come before the step limit. It measures the start of each label against the step start that the step records. So the bound cannot lapse with no failure.
- If the step limit stops a hung shard, the artifact holds `coverage.run.plan` and the `.out` file of each shard (D9, F20). The `.out` file holds the `run` event of the hung test with no result, and its plan line names the shard. The upload step has `if: always()` (`go.yml:220-221`).

**The inputs of the start check.** The darwin test step writes its start time to `$RUNNER_TEMP/darwin-test-step-start` before `make`. The ratchet reads it through `-step-start`. The start of a label is the `Time` of its first event. An empty step parameter passes for a stream with no `Shard` field, and else the ratchet exits 2. `TestMakePrintTestStepLimitDarwin_MatchesTheDarwinStep` keeps the target equal to `go.yml:180`.

D13 puts the shorter shard first and stops a third shard on the release job. With `a-j` first, the start check leaves 212.4 s in the model of section 2.3.

A static `ciparity` bound on the worst chain cannot hold. Under the ratchet, each label can run up to 1200 s. The worst case is thus 144 + 1200 + 1800 = 3144 s, over the 2700 s step limit. This spec therefore checks the measured start of each label. It adds no static test of the bound.

### 5.7 Data, files and signals

| Item | Slice | What it holds |
|---|---|---|
| `go/.test-shards` | 1 | the declared shards (section 5.2) |
| `coverage.run.<n>.out`, `.txt`, `.status` | 1 | the stream, the profile and the exit status of each shard run, as for a split run today (`go/Makefile:160`). The darwin upload adds `coverage.run.plan` and each `.out` file (D9). |
| `$RUNNER_TEMP/darwin-test-step-start` | 1 | the start time of the darwin test step, in UTC, for `-step-start` (D15). `required.yml:62` writes to `$RUNNER_TEMP` in the same way. |
| `test-integration.json` | 1 | the main stream, then each shard stream with its `Shard` field |
| `test-rusage.ndjson` | 1 | one record for each shard binary, each named `cmd/evolve` (F10) |
| `print-test-step-limit-darwin` | 1 | the step limit of the release job, `45m` |
| `HOST_PACKAGE_WALLS` signal | 2a | one record for each host integration run: the wall and the end time of each package, the timeout and the total wall |
| `.base.package_walls` | 2a | the summary of the `HOST_PACKAGE_WALLS` records in `evolve wave latency --json`, with `n`, `coverage` and `citable` |
| `TEST_SHARD_SHADOW` signal | 2 | one record for each boundary. It holds the labels, the test count and wall of each label, the single-run wall, the verdicts, the partition and the coverage. |
| `test_shards.local_floor`, `test_shards.lane_tiers` | 2, 3 | the policy keys of D18 and D19 |

## 6. Failure modes

| Fault | What happens | Guard |
|---|---|---|
| A bad shard line | The plan stops before any test, with exit 1 and the line number. | D2, as for a bad split list today |
| A shard file that does not exist | The plan stops with exit 1 and names the file. | D5 |
| A regex that matches no test | The label has no test result, and the ratchet fails it. | D8 |
| Two results for one label | `testlatency` exits 2 and names the label. | D7 |
| A red shard | The other shards still run. The recipe fails and keeps no profile. | D9 |
| A hung shard in a host fan | Its own `-timeout` stops it, as for a single run today, and the output names the test. | D18, D19, F18 |
| A hung shard in the release chain | If the shard started before about 900 s into the step, its timeout names the test. Else the step limit stops it, and the `.out` file of the shard in the artifact names the test by its `run` event. | D9, D13, D15, section 5.6 |
| A chain near the step limit | The ratchet fails the package when the step limit minus the chain wall is under 600 s. It also fails a label that starts too late for its timeout. | D15 |
| A step limit or step start that does not reach the ratchet | The ratchet exits 2 for a stream that holds a `Shard` field. A stream with no shard passes as today. | D15 |
| A ratchet with the timeout of another recipe | It reports a false margin. | D14, Q5 |
| A shard that leaves a file in `go/` | The treewalk check fails the recipe. | `go/Makefile:204` |
| Two shards that write one package directory at the same time | A chain cannot do this. A fan can, so the host fan starts in shadow and counts the reds that only the fan gives. | D18 |
| A Go version that refuses `-skip` | `go test` stops on the flag, and the recipe fails. | The local acceptance runs the Go 1.23 toolchain of the release job. |
| A label near the floor | The advisory margin table shows the label, and the ratchet fails it under 600 s. | D12, D13 |

## 7. Shadow and enforce

**Slice 1 enforces at once on the release job.** The default bar is two full waves of verified green shadow. A shadow of the release job needs GitHub runs, and ADR-0177 rejects that cost (F17). The fault is intermittent: try 2 failed at 1489.98 s, and the review reports a pass at 1101.165 s in try 4. These facts make the enforce safe:

- The selectors partition the tests by construction (D3), and a test pins the partition.
- The chain keeps the lanes and the CPU share of today (D10, F3).
- The coverage merge is the path that `./internal/phases/ship` uses today (F11).
- The ratchet checks each label and each chain, and the duplicate guard closes the fail-open path (D7, D12, D15).
- No timeout or margin value changes (G4).
- Slice 1 changes no host runner. Only the release job and a host run of `make test-integration-darwin` read the shard file.

**The local acceptance of slice 1.** The builder runs `make test-integration-darwin` on this host with the Go 1.23 toolchain, then the release ratchet (section 10). On the same tree, it also runs the baseline `make test-integration-darwin TEST_SHARDS=`, which runs `cmd/evolve` once (D11). The runs must show these results:

1. Both labels of `cmd/evolve` have a result and a margin of 600 s or more.
2. The label test counts add up to the count of G5.
3. The coverage of `cmd/evolve` meets G6 against the baseline run, and `cover-changed-darwin` is green.
4. Both checks of D15 pass.
5. The sharded run and the baseline give the same verdict, and no test is red only in the sharded run.

This host is faster than the runner, so this run proves the recipe and the gates. It does not prove the margin on the runner.

**The release proof.** At the next release PR, the reader checks the four results on the release job. The reader also checks that `internal/core` keeps 600 s of margin, and records the host class from the host line of `runner-samples.ndjson`. A pass on the fast class proves the recipe only. The margin on the slow class rests on the model of section 2.3, which uses the slow try 2.

If the release job fails a result, the release adds no tag (ADR-0177, decision 15). The console then rebalances or rolls back (D13, section 8).

**Slice 2a (the host measure) is shadow by nature.** It changes no verdict. A record is citable as T0 D17 defines it. The coverage of the wave is 1.0, and each stream holds a result for each planned package.

**The go/no-go of slices 2 and 3 (D17).** The rule reads the citable records of two consecutive full waves:

- **Go** when `cmd/evolve` is the slowest package in at least two thirds of the records.
- **Go** when one record puts the margin of `cmd/evolve` under 600 s against the 20 m timeout.
- **No-go** in each other case. The console then withdraws slices 2 and 3 (plan section 6.2), and slice 1 stays for the release job.

The lane-tier logs of F14 point to go, but they are scoped runs with 2 slots. The rule cites only the records of slice 2a.

**Slice 2 (the host fan) uses the default bar.** It waits on the go of D17 and on T1, which gives the floor its CPU tokens. In `shadow`, the integration tier keeps its single run.

The boundary run also runs `cmd/evolve` alone twice, one run after the other: once as a single run and once as a fan. Both runs take the same `-p`, `-parallel` and T1 token grant. `TEST_SHARD_SHADOW` holds the load average of each run. A record is citable only when its two load averages differ by 25% or less (a judgment, as the target of G1).

The bar is two full waves of records with these results:

- The fan and the single run give the same verdict.
- No test is red only in the fan.
- The test counts of the labels add up to the count of G5.
- The coverage of `cmd/evolve` meets G6.
- The longest label wall is at most 0.65 of the single-run wall of the same record (G1).

The bar drops the item "each label wall lies within 20% of its prediction" of revision 1. The model needs the busy-slot factor of F5, and no host record gives it.

In `enforce`, the integration tier runs the fan.

**Slice 3 (the lane tiers) uses the default bar.** It waits on slice 2 in `enforce`. The build floor and the audit tier record the fan beside the single run for two full waves, with the bar of slice 2. After T3b drops `-count=1`, an unchanged shard is a cache hit (G7).

## 8. Rollback

| Slice | Rollback | Proof |
|---|---|---|
| 1 | Remove the `TEST_SHARDS` line of the darwin target, or remove the line of `cmd/evolve` from `go/.test-shards`. The plan then has no shard run, and the package runs once. | `TestMakeTestIntegration_NoShardFileRunsThePackageOnce`, `TestPlan_WithoutShardsPrintsTheSamePlanAsBefore` |
| 2a | Revert the PR. No verdict depends on `HOST_PACKAGE_WALLS`. | The reader then gives `n = 0` and `null` (T0 D16). |
| 2 | Set `test_shards.local_floor` to `off`. | a slice 2 test: `off` gives the tier command of today |
| 3 | Set `test_shards.lane_tiers` to `off`. | a slice 3 test: `off` gives the floor and tier arguments of today |

## 9. Acceptance tests

**Red-first tests of slice 1.** Each test fails on `origin/main` before the build, for the reason in the last column.

| Test | File | Behavior | Why it is red today |
|---|---|---|---|
| `TestParseShards_ReadsADeclaredShardAndAddsTheRestShard` | `go/internal/coversplit/shards_test.go` | one line gives the shards `a-j` and `rest` | no shard parser |
| `TestParseShards_RefusesABadLineAndNamesIt` | same | a table of bad lines: a glob character, a space, no `^`, a slash, a bad regex, a twice-used name, the name `rest` | no shard parser |
| `TestPlanWithShards_TheSelectorsPartitionTheTestNames` | same | each name of a list, with `Test`, `Fuzz` and `Example` names, matches exactly one shard under the Go match rules | no planner |
| `TestPlanWithShards_OnlyTheShardedPackageGivesNoMainRun` | same | a selection of only `./cmd/evolve` gives two shard runs and no main run | no planner |
| `TestTestShards_EveryDeclaredShardSelectsATestOfItsPackage` | same | each line of the real `go/.test-shards` matches at least one test function in the source of its package | no shard file |
| `TestMain_TheShardsParameterPrintsALabelledLineForEachShard` | `go/internal/coversplit/main_test.go` | `-shards FILE` prints `shard=a-j …` and `shard=rest …` | no parameter |
| `TestMain_AShardFileThatDoesNotExistStopsThePlan` | same | exit 1, and the error names the file | no parameter |
| `TestShard_AddsTheShardFieldAndKeepsThePackage` | `go/cmd/testlatency/shard_test.go` | each event gets `"Shard":"a-j"`; `Package` and a text line stay as they are | no `-shard` mode |
| `TestParse_TwoResultsForOneLabelFailAndNameIt` | `go/cmd/testlatency/report_test.go` | two package results with one `Shard` give exit 2 and the label | the last result wins (`report.go:99-104`) |
| `TestRatchet_EachShardMeetsTheMarginOnItsOwn` | `go/cmd/testlatency/ratchet_test.go` | the stream holds `rest` at 1250 s first, then `a-j` at 700 s; the ratchet fails only `rest` | the last result wins, so the ratchet sees 700 s and passes |
| `TestRatchet_AShardWithNoTestFailsAndNamesIt` | same | a label with a `Shard` field, a package result and no test result fails | no check: the package passes |
| `TestRatchet_ThePackageWatchSumsTheLabelWalls` | same | labels at 150 s and 150 s against p90 178.07 give a p90 warning | the last result wins: 150 s gives no warning |
| `TestTighten_LowersTheRecordByThePackageSum` | same | labels at 100 s and 100 s keep p90 178.07 | the last result wins: `tighten` writes 100 |
| `TestRatchet_AChainOverTheStepBudgetFailsAndNamesThePackage` | same | labels at 1000 s and 1150 s with `-step-limit 45m` and a step start fail `cmd/evolve`: 550 s is under 600 s | no `-step-limit` parameter |
| `TestRatchet_AShardThatStartsTooLateForItsTimeoutFails` | same | the step limit is 45m and the timeout 30m. Label `a-j` starts 144 s and label `rest` 950 s after the step start. The ratchet fails `cmd/evolve`, because 950 + 1800 is not under 2700. With `rest` at 850 s, it passes. | no `-step-start` parameter |
| `TestRatchet_AShardedStreamWithoutTheStepParametersExitsTwo` | same | a stream with a `Shard` field and an empty `-step-limit` or `-step-start` gives exit 2 | no such parameters |
| `TestRatchet_AnUnshardedStreamTakesEmptyStepParameters` | same | a stream with no `Shard` field passes with `-step-limit ""` and `-step-start ""` | the flags are not defined, so the ratchet exits 2 |
| `TestCollectPackages_KeepsEachShardOfAPackageApart` | `go/internal/citelemetry/packages_test.go` | two labels give two runs, each with its own wall and tests | the last result sets the wall (`packages.go:116`) |
| `TestMakePrintTestStepLimitDarwin_MatchesTheDarwinStep` | `go/internal/ciparity/darwin_budget_test.go` | the target prints the `timeout-minutes` of the darwin step of `go.yml` | no target |
| `TestDarwinRatchetStep_PassesTheStepLimitAndTheStepStart` | `go/internal/ciparity/workflows_test.go` | the darwin test step writes its start to `$RUNNER_TEMP` before `make`. The darwin ratchet passes `-step-limit "$(make -s print-test-step-limit-darwin)"` and `-step-start` from that file. | no such parameters |
| `TestDarwinUpload_KeepsTheShardStreamsOfAStoppedStep` | same | the upload step of the darwin job has `if: always()` and lists `go/coverage.run.plan` and `go/coverage.run.*.out` | the upload lists neither |
| `TestMakeTestIntegration_AShardedPackageRunsAsAChainAndKeepsItsCoverage` | `go/internal/ciparity/makefile_testshards_integration_test.go` | a fixture package with one test that starts with `Alpha` and one that starts with `Zulu`. The stream has both labels with one test each. The second shard starts after the first ends. `coverage.txt` covers the code of both tests. | no shard support in the recipe |
| `TestMakeTestIntegration_ARedShardFailsTheRunAfterEveryShardRan` | same | a red first shard: the second shard still runs, and the run fails and leaves no profile | no shard support |
| `TestMakeTestIntegration_TheChainTakesOneLaneOfTestParallel` | same | `probe-go` logs the arguments of each run. With `TEST_PARALLEL=3`, the main run and each shard run get `-p 2`, and `make -n` prints the literal `-p 2`. | no lane rule |
| `TestMakeTestIntegration_AStoppedChainLeavesTheRunEventOfTheHungTest` | same | the fixture test of shard `rest` blocks. When its `run` event reaches `coverage.run.<n>.out`, the test kills the `make` process group with `SIGKILL`. The file still holds the `run` event with no result, and line n of `coverage.run.plan` starts with `shard=rest`. | no shard run |
| `TestMakeTestIntegration_ABadShardFileStopsTheRunBeforeAnyTest` | same | the run stops before any `go test` | no shard support |
| `TestMakeTestIntegration_AShardFileThatDoesNotExistStopsTheRun` | same | the run stops before any `go test` and names the file | no shard support |
| `TestMakeTestIntegration_OnlyTheShardedPackageSelectedRunsTheChainAlone` | same | `INTEGRATION_SET` names only the fixture package; the chain runs, and no main run starts | no shard support |

**Pins of slice 1.** Each pin passes today, and it must stay green after the build. A pin proves that the build keeps a behavior. It does not prove a new behavior.

| Test | File | Behavior that must stay |
|---|---|---|
| `TestPlan_WithoutShardsPrintsTheSamePlanAsBefore` | `go/internal/coversplit/coversplit_test.go` | the plan of today, byte for byte (the rollback proof) |
| `TestMakeTestIntegration_NoShardFileRunsThePackageOnce` | `go/internal/ciparity/makefile_testshards_integration_test.go` | without `TEST_SHARDS`, the package runs once with no `Shard` field (the rollback proof) |
| `TestMakeTestIntegration_TheEnvironmentCannotSetTheShardFile` | same | `TEST_SHARDS` in the environment starts no shard run (D11) |
| `TestReadTestJSONFailures_AShardedStreamKeepsThePackageAndTheTest` | `go/internal/ciwatch/classify_testjson_test.go` | a failed test of a shard gives the import path and the test name |
| `TestClassify_AShardFailureInATouchedPackageIsReal` | `go/internal/ciwatch/classify_test.go` | a failed test of a sharded stream goes through `readTestJSONFailures`, `touchedFact` and `classify`. A changed file under `go/cmd/evolve` gives `real`. |
| `TestRatchet_TheCPUJudgeSumsTheRecordsOfAShardedPackage` | `go/cmd/testlatency/cpujudge_test.go` | two rusage records named `cmd/evolve` add up |
| `TestRatchet_AnUnshardedPackageWithNoTestEventsStillPasses` | `go/cmd/testlatency/ratchet_test.go` | a package result with no `Shard` field and no test event passes (D8) |
| `TestMakeIntegrationDarwin_FixesParallelismWithoutChangingTheFullSuite` | `go/internal/ciparity/darwin_budget_test.go` | with the empty fixture shard file, the darwin target keeps `-p 3` (D10) |
| `TestC2563_001_TheDarwinSetPassesTheSameParallelismOnA3CoreAnd5CoreHost` | `go/acs/cycle2563/predicates_test.go` | each `go test` run of `make -n test-integration-darwin` has one literal positive `-p` (D10) |
| `TestC2563_002_TheCIInvocationOfTheDarwinSetKeepsTheFixedParallelism` | same | the same, with `TEST_JSON` and `TEST_RUSAGE` (D10) |
| `TestC2563_004_TheDarwinRecipeKeepsRaceTimeoutAndIntegrationTier` | same | each `go test` run of the darwin recipe, the shard runs too, keeps `-race`, `-timeout` and the integration tag |
| `TestC2723_002_TheThresholdIsDataDrivenAndExactAtTheBoundary` | `go/acs/cycle2723/predicates_test.go` | a stream that holds only a package result passes at the threshold (D8) |
| `TestC2723_003_TheMacOSCIStepFailsTheJobWhenTheCommittedThresholdIsBroken` | same | the ratchet line of `go.yml` runs with empty step parameters and keeps its verdicts (D15) |

The Makefile tests use the fixture harness of `go/internal/ciparity/makefile_integration_test.go:354-405`, as the cover-split tests do.

**Slice 2a tests.** TestFloorRun_TheIntegrationTierEmitsTheHostPackageWalls (the tier runs with `TEST_JSON` and `TEST_RUSAGE`); TestWaveLatency_PackageWallsCarryNCoverageAndCitable; TestHostPackageWalls_AddsTheLabelWallsOfAPackage.

**Slice 2 tests.** TestFloorRun_LocalFloorShardsOffKeepsTheTierCommand; TestMakeTestIntegration_AFanPrimesOneCompileThenStartsTheShardsTogether (`go test -x` shows one compile); TestMakeTestIntegration_TheFanTakesOneLaneForEachShard; TestBoundaryRun_ShardShadowWritesOneRecordWithTheLabelsAndThePartition.

**Slice 3 tests.** TestBuildFloor_LaneTierShardsOffKeepsTheFloorArguments; TestBuildFloor_LaneTierShardsEnforceRunsTheFan; TestIntegrationTier_LaneTierShardsEnforceRunsTheFanInsideTheDeadline; TestShardRerun_AnUnchangedShardIsACacheHit (needs T3b). The last test runs with no `TEST_RUSAGE`. It changes a module file that only one shard reads, and it expects a hit for the other shard.

## 10. The first build slice

One console unit from `refs/heads/main` of the hub store. It has no code dependency: each runner uses `-count=1`, so slice 1 does not need T3b. D12 and D15 need the operator answer of Q4 before the landing.

**The landing route.** Slice 1 lands at `refs/heads/main` of the hub store through the local landing of ADR-0177 (decisions 2 and 18). It opens no PR and pushes nothing to GitHub. It reaches GitHub only in the next release PR, and its first effect on the runner is that release job. If the local landing (local-first plan, S1) is not built, slice 1 waits for it.

**The protected surface.** `go/internal/repocontract/datafiles.go` is a `GateGuarantee` path (`go/internal/guards/integrity_surface.go:288`), and `.github/workflows/go.yml` is a boundary path. So the console builds slice 1, and the build runs the protected-surface and gate-classifier floors. The `datafiles.go` change only adds rows. `TestByNameTests_StaysUnderTheCap` keeps the by-name count under `byNameTestCap` (775, `go/internal/repocontract/datafiles_guard_test.go:11`, `:66`).

| File | Change |
|---|---|
| `go/.test-shards` | new: the header and the line of section 5.2 |
| `go/internal/coversplit/shards.go` | new: `Shard`, `ParseShards`, `LoadShards`, `PlanWithShards` (D1 to D4) |
| `go/internal/coversplit/coversplit.go` | `Run` gets a shard name and selectors; `Plan` calls `PlanWithShards` with no shards |
| `go/internal/coversplit/main.go` | the `-shards FILE` parameter and the `shard=` line (D5) |
| `go/cmd/testlatency/shard.go`, `main.go` | the `-shard NAME` mode (D6), and the `-step-limit` and `-step-start` parameters (D15) |
| `go/cmd/testlatency/report.go` | the key of package and shard, the `Time` of the first event of each label, and the duplicate guard (D7, D15) |
| `go/cmd/testlatency/ratchet.go` | the empty-label guard, the label checks, the package sum and the two chain checks (D8, D12, D15) |
| `go/internal/citelemetry/packages.go` | the key of package and shard (F19) |
| `go/Makefile` | `TEST_SHARDS`, the darwin assignment, the chain, the lane rule at make time and `print-test-step-limit-darwin` (D9 to D11, D15) |
| `.github/workflows/go.yml` | the darwin test step (`go.yml:186-188`) first writes its start to `$RUNNER_TEMP/darwin-test-step-start`. The release ratchet (`go.yml:212`) gets `-step-limit "$(make -s print-test-step-limit-darwin)"` and `-step-start` from that file. The upload (`go.yml:224-230`) adds `go/coverage.run.plan` and `go/coverage.run.*.out`. No limit changes. |
| `go/internal/repocontract/datafiles.go` | a `go/.test-shards` row that selects `TestTestShards_EveryDeclaredShardSelectsATestOfItsPackage` and `TestPlanWithShards_TheSelectorsPartitionTheTestNames`; the new Makefile tests in the `go/Makefile` row (`datafiles.go:325`) |
| `go/internal/ciparity/makefile_integration_test.go` | the fixture root gets an empty `.test-shards`, so the darwin target of each fixture finds its file |
| `go/internal/ciwatch/` tests | the two pins of section 9; no code change |
| `go/internal/ciparity/workflows_test.go` | the two wiring tests of section 9 |
| `docs/architecture/packages/internal-coversplit.md`, `cmd-coversplit.md`, `cmd-testlatency.md`, `internal-citelemetry.md` | the new parameters, the new mode, the new key and a link to this spec |

The tests are the 28 red-first tests and the 13 pins of section 9. The builder runs these checks from `go/`:

```text
gofmt -l .
go vet ./internal/coversplit/ ./cmd/coversplit/ ./cmd/testlatency/ ./internal/citelemetry/ ./internal/ciwatch/ ./internal/ciparity/ ./internal/repocontract/
go test -race -count=1 ./internal/coversplit/ ./cmd/coversplit/ ./cmd/testlatency/ ./internal/citelemetry/ ./internal/ciwatch/ ./internal/repocontract/ ./internal/ciparity/
go test -race -count=1 -tags integration ./internal/ciparity/
go test -count=1 -tags acs ./acs/cycle2215/ ./acs/cycle2563/ ./acs/cycle2723/
```

The `acs` packages take `-tags acs`, the build line of each `predicates_test.go`. Then the builder runs the local acceptance of section 7 on this host:

```text
date -u +%Y-%m-%dT%H:%M:%SZ > <scratch>/step-start
GOTOOLCHAIN=go1.23.12 make test-integration-darwin TEST_JSON=<scratch>/test-integration.json TEST_RUSAGE=1 TESTRUSAGE_OUT=<scratch>/test-rusage.ndjson
cp coverage.txt <scratch>/coverage-sharded.txt
go run ./cmd/testlatency -ratchet .test-latency.json -rusage <scratch>/test-rusage.ndjson -test-timeout "$(make -s print-test-timeout-darwin)" -step-limit "$(make -s print-test-step-limit-darwin)" -step-start "$(cat <scratch>/step-start)" < <scratch>/test-integration.json
GOTOOLCHAIN=go1.23.12 make test-integration-darwin TEST_SHARDS= TEST_JSON=<scratch>/test-integration-single.json
cp coverage.txt <scratch>/coverage-single.txt
go test -list '.*' -tags integration ./cmd/evolve
GOTOOLCHAIN=go1.23.12 make cover-changed-darwin COVER_CHANGED_BASE=<base>
```

The host holds the toolchain `go1.23.12` (local-first plan, F2.14). The builder reads the margin lines and the two chain lines of the ratchet. It compares the two streams and the two profiles for items 2, 3 and 5 of section 7. It also reports the wall of each label against the single-run wall. A CPU judge line is not part of this acceptance, because the CPU baselines come from the runner.

## 11. Limits

- The chain does not shorten the release job. The test step stays near 1642 s, plus one link and one `TestMain`. The step limit is 45 minutes (`.github/workflows/go.yml:180`).
- In the release chain, a shard that starts after about 900 s into the step meets the step limit before its own timeout. D15 fails such a release, also with no hang. The check leaves no time for the text of the timeout panic itself (section 5.6).
- Make counts the packages of the shard file, not of the selection. A shard file that names a package outside the selection lowers `-p` with no gain (D10).
- The split runs also get the lower `-p` of D10. `-p` sets the number of build commands and test binaries that run at once (`go help build`), so a run of one package loses build concurrency only.
- All shards share one test binary. An edit of any file in the binary misses the cache of every shard (F12). A shard cache helps only on a re-run and on a change to a non-Go file that only some tests read. Edit-level reuse needs design C.
- The prediction of section 2.3 is a model fitted on one run. The host class alone swings the wall 2.54 times (F9).
- No host record of the per-test times exists yet, so this spec predicts no host wall. Slice 2a measures it.
- The letter boundary has no meaning. It balances the time of today, and D13 moves it.
- The race share of F7 comes from six tests on a loaded host, not from the whole package.
- `evolve ci telemetry` cannot join a label to a rusage record, because `testrusage` names each record by directory (F10). The report shows the rusage of each label as `unknown`.
- A test cannot prove that a shard reads no state that another shard writes. The chain removes the overlap. The host fan starts in shadow for this reason.
- The macOS weekly run keeps one run of `cmd/evolve`, with the 20 m default timeout (`.github/workflows/macos-weekly.yml:42`). At the wall of try 2, 1489.98 s, it passes that timeout by 289.98 s. Slice 1 does not shard it, because ADR-0177 maps the weekly run to the `batch` profile of the local floor (Q7).
- The Linux release job keeps one run. Its margin is 824.95 s against 20 minutes (`go/Makefile:124`), and `min_timeout_margin` holds no Linux floor (`go/.test-latency.json:1412-1413`).
- The ship importer backstop keeps one run of `cmd/evolve`, up to 755.011 s in F14 (Q6).

## 12. What changes our mind

- If a release label has under 600 s of margin or starts too late (D15), the console moves the letter boundary (D13). If no boundary fits both shards, the console starts a fan on the release job or design C.
- If the operator denies Q4, slice 1 does not land, because D12 and D15 close its fail-open path. The release job then keeps one run of `cmd/evolve`. T3d keeps the release margin through the test fixes of Q3, and the release reader records the host class.
- If the fan of slice 2 needs another boundary than the release chain, slice 2 gives the host fan its own shard file. One boundary cannot suit a fan and a chain at once (section 2.3, G1).
- If `internal/core` falls under 600 s of margin on the release job, the lane rule (D10) is wrong, and the console revisits it.
- If the records of slice 2a give no-go (D17), the console drops slices 2 and 3 (plan section 6.2).
- If the fan shadow shows a red that only the fan gives, the console finds the shared state first. If the fix is not local to one test, the host keeps the single run.
- If the T3b data shows that the shards of `cmd/evolve` hit the cache less often than other packages, the console starts design C. It moves one verb family at a time, first the family of the slowest tests.
- If the package needs more than four shards to keep the floor, the console starts design C.

## 13. Departures from the plan

The console amends T3d of the plan to match this table, as a local commit on the plan branch. That commit opens no PR and pushes nothing to GitHub (ADR-0177, decision 2). Revisions 2 and 3 change only this spec.

| Plan text (sections 6.1 and 6.2, T3d) | This spec | Reason |
|---|---|---|
| "Needs: T3b" | Slices 1, 2a and 2 need no T3b. Only the cache goal G7 of slice 3 needs it. | Each runner uses `-count=1` (F12), so no slice before G7 reads the cache. |
| Files: `go/.cover-split` | a new file, `go/.test-shards` | `coversplit.Unlisted` pins the meaning of `.cover-split` (`detect.go:41-58`). |
| "compile once with `go test -c`, then run `-run` shards" | Each shard is a `go test` run. A host fan primes one `go test -c` first (D18). | A binary that runs directly has no test cache (F12, design B). |
| "The host-side duration of `cmd/evolve` is measured first (T0)." | T3d measures it in slice 2a (D16, D17). | T0 gives no duration for each package (T0 section 11 and its Q5). |
| The goal is the host cache. | Slice 1 also keeps the release darwin margin. | Under ADR-0177 the release job is the only macOS run, and it fails on the slow class (F17). |
| `min_timeout_margin` checks each package. | It checks each test binary (D12). | A package with two binaries has two timeouts (F10). This changes a gate rule (Q4). |

## 14. Open questions

- **Q1 (operator).** Can tests that scan the module or replay a golden, and that start no goroutine of the code under test, run without `-race`? The race detector is 83.0% to 88.0% of their CPU (F7). This is a gate change, so this spec does not decide it.
- **Q2 (operator).** Can the release job pin the larger runner class? The variance research shows a 2.54 times swing by class (F9). Under ADR-0177 this runner serves only the release job, so this is a spend decision, as in plan question Q2. Deferred: on 2026-11-30 the operator approved no new spend now, and plan Q2 returns with the burn data of T0 (plan section 10). No slice of this spec depends on Q2.
- **Q3 (console).** Can the slow tests of F6 do less work and keep their proof? Two candidates are one knowledge-graph build for both `TestKBRecallFlip_*` tests, and one shared binary for `TestAmpCycleRetireRejectsBadInputWithoutChangingState`. Each candidate needs its own inbox item and its own review of the test intent.
- **Q4 (operator).** D12 moves the unit of `min_timeout_margin` from the package to the test binary. D15 adds the two chain checks and the step start to the release ratchet. Both change gate rules and no value. Does the operator approve them before slice 1 lands?
- **Q5 (owner of the local-first design).** Row 2 of local-first section 5 gives the local ratchet the 30 m timeout of `go.yml:212`. The host recipe applies 20 m (F16). Can the tier table pass the timeout of its own recipe (D14)?
- **Q6 (console).** The ship importer backstop ran `cmd/evolve` for up to 755.011 s (F14). It plans by the import closure, not by `coversplit`. Does a later item give it the shard planner?
- **Q7 (operator).** ADR-0177 maps the macOS weekly run to the local `batch` profile. Does the weekly workflow stay? If it stays, does it get `TEST_SHARDS`?
- **Q8 (console).** The landing floor and `evolve floor run` have no deadline over the binary (F15). Do they run the chain of slice 1 as an interim fix, until the fan of slice 2 enforces? The trigger is a record of slice 2a, or the first local landing, that shows `cmd/evolve` under 600 s of margin. The audit tier keeps the single run (section 4).

## 15. Review dispositions

The critic review of revision 1 gave FAIL, with 3 HIGH, 7 MEDIUM and 5 LOW findings. Revision 2 fixes each finding. Two fixes are partial, and the table gives the reason with its evidence.

| Finding | Severity | Disposition |
|---|---|---|
| The chain keeps the margin gate in letter only. | HIGH | Fixed: F18, section 5.6, D13, D15 and the two hang rows of section 6. Partly rejected: no static `ciparity` bound on the worst chain, because 144 + 1200 + 1800 = 3144 s is over 2700 s (section 5.6). |
| The label leaks into `ci classify` and `ci telemetry`. | HIGH | Fixed: `Package` stays the import path, and a `Shard` field carries the shard (D6, F19, section 5.5). |
| The go/no-go has no source. | HIGH | Fixed: T3d owns the host measure (D16), section 7 gives the rule (D17), and the bar drops the 20% model item. |
| Two red-first tests pass today. | MEDIUM | Fixed: section 9 splits the red-first tests from the pins. The margin test puts the label over the margin first. |
| The enforce premise is out of date. | MEDIUM | Fixed: F17 and section 7. Partly rejected: the release proof cannot require a run on the slow class, because ADR-0177 allows no extra GitHub run. The reader records the class instead. |
| Some gate claims and measures are wrong. | MEDIUM | Fixed: design E cites `cover-changed-darwin`, G5 uses `go test -list`, and G6 reads the merged profile of `go/cmd/evolve`. |
| A shard file that does not exist has no rule. | MEDIUM | Fixed: D5, two red-first tests, the fixture change and the wider checks of section 10. The `acs` packages take `-tags acs`, not `-tags integration`. |
| The recipe takes the main run by its line number. | MEDIUM | Fixed: D4, D5 and two red-first tests. |
| F12 leaves out the `-exec` rule. | MEDIUM | Fixed: F12, D16 and G7. |
| The spec departs from the plan with no record. | MEDIUM | Fixed: section 13, Q4, and D12, in which the p90 watch adds the label walls. |
| The table of F6 sums to 4,268. | LOW | Fixed: F6 counts the tests that pass. |
| The declaration of `TEST_SHARDS` is not given. | LOW | Fixed: D11. |
| The macOS weekly run is not covered. | LOW | Fixed: section 11 and Q7. |
| The repo-contract registry is not updated. | LOW | Fixed: section 10. |
| Design A scores 5 on interference. | LOW | Fixed: A scores 4 (section 4). |

The second review of revision 2 gave FAIL, with 2 HIGH, 9 MEDIUM and 5 LOW findings. Revision 3 fixes both HIGH findings. It fixes a MEDIUM or LOW finding only when a short change fixes it, and the table names each finding that stays open.

| Finding | Severity | Disposition |
|---|---|---|
| A hung chain shard leaves no event in the artifact, and D15 does not check the start bound. | HIGH | Fixed: F20 and D9 put `coverage.run.plan` and each shard stream in the upload. D15 checks the start of each label against the measured step start. Slice 1 takes `a-j`, which gives the start bound 212.4 s in the model (section 2.3). The step start is measured, not a declared allowance (F18). |
| D10 breaks `TestC2563_001_TheDarwinSetPassesTheSameParallelismOnA3CoreAnd5CoreHost` and `TestC2563_002_TheCIInvocationOfTheDarwinSetKeepsTheFixedParallelism`. | HIGH | Fixed: make computes one literal `-p` from the shard file for each `go test` run of the recipe (D10). The two predicates and the darwin parallelism test are pins (section 9). |
| An empty `-step-limit` turns `TestC2723_003_TheMacOSCIStepFailsTheJobWhenTheCommittedThresholdIsBroken` red. | MEDIUM | Fixed: D15 makes both step parameters optional for a stream with no shard, with a red-first wiring test and two pins. |
| The scope of D8 is unclear. | MEDIUM | Fixed: D8 applies only to a result with a `Shard` field, with a pin. |
| D16 and D17 are not measurable. | MEDIUM | Partly fixed: D16 keeps `TEST_RUSAGE` and needs the `base` reader of T0 D15. Open: the producer of each wave, its marker and the minimum `n`. Slice 2a must name them before its build. |
| The G1 shadow ratio is biased. | MEDIUM | Fixed: the shadow runs the single run and the fan alone, one after the other, and records the load average of each (section 7). |
| Slice 1 has no local shadow of the recipe. | MEDIUM | Partly fixed: the local acceptance runs the baseline `TEST_SHARDS=` on the same tree, and G6 reads that baseline. Open: the second boundary of the local shadow. |
| The interim host margin is not covered. | MEDIUM | Partly fixed: the rejection of a chain now names only the audit tier (section 4). Open: the interim rule, as Q8. |
| The landing route of slice 1 is unclear. | MEDIUM | Fixed: section 10 gives the local landing, and section 13 gives a local commit for the plan. |
| Slice 1 edits a protected path. | MEDIUM | Fixed: the header and section 10 give the console route and the floors. |
| The builder checks skip recipe tests. | MEDIUM | Fixed: section 10 runs `./internal/ciparity/` with and without the integration tag, with no `-run` filter. |
| The question labels clash with the plan. | LOW | Partly fixed: Q2 is deferred under the plan Q2 decision. Open: the rename to `T3d-Q1` to `T3d-Q8`. |
| A denied Q4 has no path. | LOW | Fixed: section 12. |
| The prediction leaves out the caches of each shard. | LOW | Fixed: section 2.3 and the wall report of section 10. |
| The `touchedFact` pin cannot see a shard. | LOW | Fixed: an end-to-end `classify` pin replaces it (section 9). |
| The step limit has a second copy. | LOW | Fixed: D15 names `go.yml:180` as the home and the target as a pinned copy. |
