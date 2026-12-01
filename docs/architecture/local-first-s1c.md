# Local-first S1c: a local batch tests its composed tip once, and a red finds its record by bisection

> [ADR-0177](adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md) · plan: [local-first-integration-2026-12](../plans/local-first-integration-2026-12.md) · the local landing: [local-first-integration](local-first-integration.md) · research: section 3 of this file.
>
> This file is the spec of record for the test of a local batch, the bisection of a red and its budget. The local landing, the local floor and the verdict record stay in [local-first-integration](local-first-integration.md). The engine of the train stays in [integration-driver](integration-driver.md).
>
> **Status:** proposed, 2026-12-01, changed after review rounds 1 and 2. Slice S1c-1 is built in the unit of `378204b3ec`; S1c-2 and S1c-3 are not built. Each code fact is at `2269acae41`, the commit of S1 and S1b, unless the text names another commit.
>
> **Terms used throughout:**
> - **Record:** one recorded console unit of the local queue, keyed by a PR number or by a branch (LF plan, slice S1).
> - **Prefix `P_k`:** the composed commit after the first k records of a batch, on the batch branch. `P_0` is the base.
> - **Prefix layer:** the test of today for each prefix. `BatchTest.Check` runs one layer for each record.
> - **Pack:** the list of tiers that `LocalCI` runs on a commit, in order. Each tier is one pack step.
> - **Verify:** one run of the `batch` profile of the local floor on one commit, through `LocalCI`. It writes one verdict record.
> - **Red tier:** the tier that made a verify red (`VerdictRecord.Red`). A run stops at its first red tier.
> - **Probe:** one run of the red tier alone, or of the red tests alone, on one prefix. A probe writes no verdict record.
> - **Culprit:** the first record whose prefix is red when the prefix before it is green.
> - **Bisection:** the search for the culprit with probes.
> - **Hold:** the end of a batch run that leaves the undecided records ready, with no landing and no ejection.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with evidence](#3-the-problem-with-evidence)
4. [Options, scored](#4-options-scored)
5. [The design](#5-the-design)
6. [The cost model](#6-the-cost-model)
7. [Safety invariants](#7-safety-invariants)
8. [Red-first acceptance tests](#8-red-first-acceptance-tests)
9. [Build slices](#9-build-slices)
10. [Relations to the sibling designs](#10-relations-to-the-sibling-designs)
11. [Guards](#11-guards)
12. [Limits](#12-limits)
13. [Open questions](#13-open-questions)

## 1. Request

On 2026-12-01 at 06:14:26Z, the console stopped local batch 2 and wrote the next step in its decision log: "S1c design = test the composed tip once (union affected, one go test -p k) + pack once, bisect on red (T2b shape)".

The console queue item `local-batch-runs-affected-package-tests-serially` holds the same need. Its title is "Local batch: the affected-package tests run one go test per package, one after another, so a 67-record batch takes more than 90 minutes at load 4 on a 14-core host".

The goal of S1c: a local batch of N records costs about one verify, not N. S1c keeps four rules of the local landing:

- Each ejection names one record and writes its brief.
- Each failure fails closed.
- No red tip lands.
- No step pushes.

## 2. Goals

The goals come in this order. If two goals conflict, the earlier goal wins.

| Goal | Measure | Target |
|---|---|---|
| G1. Safety | landings of a tip with no green verify; calls to `origin` or `gh` | 0; 0 |
| G2. A green batch costs one verify | verdict records that a green batch writes | 1, and 1 more when the base has no record that covers the pack (D22) |
| G3. A red names its record | ejections after a red verify that name one record with the evidence of its prefix | each one |
| G4. A red costs a bounded time | bisections in one batch run | at most `MaxBisections = 2` |
| G5. A queue of the size of batch 2 lands in time | wall time of a green batch of 67 records | about one verify, 34.6 min at the tier times of F3.7 and F3.15, against 2 h 52 min before the stop (F3.1) |

## 3. The problem, with evidence

Each fact names its file, its command or its record. The code facts are at `2269acae41`.

### 3.1 What batch 2 did

**F3.1** Local batch 2 started at 03:20:37Z on 2026-12-01, with a binary built from `2269acae41` (the item; the decision log at 03:20:00Z). The dry run of `evolve integration batch --dry-run` at 03:19Z ordered 83 records, ejected 16 on conflicts and kept 67.

After 90 minutes the batch was still in the affected-package step. The process tree showed one `go test -count=1 ./internal/<pkg>/...` at a time, and the load averages were 3.93, 8.36 and 10.41 (the item). The console stopped the batch at 2 h 52 min, and main stayed at `7e3fd9f` (the decision log at 06:14:26Z). Layer 1, the S1b record alone, took about 2.5 h (the same row).
*Implication:* the prefix layer took the time, not the floor.

The incident record [the local batch tested each record as a layer](../incidents/2026-12-01-the-local-batch-tested-each-record-as-a-layer.md) holds the evidence of F3.1 and of batch 3 (Q5).

**F3.2** At `local`, `localPorts` builds the batch test with no pack and with the stage `enforce` (`go/cmd/evolve/cmd_integration_local.go:99-101`). So `batcher.compose` calls `testBatch` after each compose (`go/internal/integration/train.go:426-429`). `BatchTest.Check` then runs one layer for each record (`go/internal/integration/batchtest.go:91-95`).

**F3.3** A layer takes the paths from the batch base to the new prefix, not from the prefix before it (`batchtest.go:149-155`). So layer k tests the importer closure of the first k records. The layer runs one `go test` for each pattern, one after another, and it runs a red pattern once more (`batchtest.go:181-187`, `:240`). The cache of green results keys on the tip and the package (`go/cmd/evolve/cmd_integration_l2.go:158-168`). Each layer has a new tip, so no layer reuses a green result.
*Implication:* the cost of today is about N layers, and each layer tests at least the set of layer 1.

**F3.4** Each package test makes its own detached worktree of the tip (`cmd_integration_l2.go:127-133`, `:101`). The tree of `2269acae41` has 20579 tracked files (`git ls-files | wc -l`). The command is `go test -count=1 <pattern>` (`go/internal/integration/l2pack.go:40-42`). A console run has no fleet width, so `lanebudget` adds no `-p` (`go/internal/lanebudget/lanebudget.go:56-67`, `:88-92`).

**F3.5** The S1b record changes 69 paths in 5 directories of Go files (`git diff --name-only 8c239d5e60^ 2269acae41`). On the import graph of `2269acae41` (`go list -e ./...`, 414 packages), the importer closure of these directories has 171 patterns over 187 packages. Nested patterns test 17 of these packages two times. These counts are a synthesis of the rule of `ImporterClosureChecked` (`go/internal/changedpkgs/importerclosure.go:27-74`). So layer 1 ran about 171 commands, about 53 s each (synthesis: 2.5 h over 171).

**F3.6** Two of the six pack steps run `make test-integration` (`l2pack.go:32-33`). That target tests each package of `./...` with `-race` and `-tags integration`, but it drops each import path that holds `/acs/` (`go/Makefile:135`, `:143`, `:148-149`). No Go file of the module has a `!integration`, `!race` or `!acs` build constraint (F3.14). The prefix layer runs with no `-race` and no tag (F3.4).
*Implication:* the pack tests each non-ACS package of each layer again, with more checks. Only the layer tests the one ACS package that has a test file with no tag, and D21 adds a tier for it (F3.14).

**F3.7** The verdict record of the base `7e3fd9f` is green, with the profile `batch` (`runtime/.evolve/local-ci/7e3fd9f188f7cc3805b456b7c7c9a599fda30fd2.json`). Its six tiers are the six steps of the pack (`l2pack.go:29-38`). They took these times: `repo-contract` 19.2 s, `cover-changed` 1048.5 s, `cover-strict` 914.6 s, `build` 9.4 s, `vet` 23.8 s and `gofmt` 3.7 s. The sum of the recorded seconds is 2019.3 s, or 33.7 min. `repo-contract` comes from the first run and the other tiers from the rerun of S1b, so the sum is an estimate of one run. A run stops at its first red tier, and a rerun starts again at the red tier (`go/internal/integration/localci.go:151-154`, `:111-114`).

**F3.8** On a red verify, `Merger.test` runs the CI once more (`go/internal/integration/batchpr.go:209-216`). A second red splits the batch in halves, and each half composes and verifies again (`batchpr.go:238-249`, `:102`, `:115`). For one culprit in N records, that is up to `1 + 2·ceil(log2 N)` verifies (synthesis, from a trace of `batchpr.go`). The T2b spec counts 8 runs for a batch of 4 with the culprit last (T2b spec, B8).

### 3.2 What a package key can name

**F3.9** A script over the commits of the records and the output of `go list` gave these counts on 2026-12-01. Of the 66 PR records of batch 2, 25 change no path under `go/`, and 11 change `go/cmd/evolve/`. A red package names a suspect when the package or one of its dependencies is under a directory that the record changes. On the graph of F3.5, a red in `cmd/evolve` names 38 of the 66 records. A red in `internal/integration` names 22, and a red in `internal/policy` names 13.
*Implication:* a package key alone leaves 13 to 38 suspects, but a search over the prefixes names one record.

**F3.10** `editedPackages` keeps only the paths under `go/` (`batchtest.go:287-295`; `go/internal/changedpkgs/pathpattern.go:9-19`). So the layer of a record with no Go path tests no package. A Go test that reads `docs/` can turn red from a docs record, and only the pack sees that red.

### 3.3 What limits the design

**F3.11** The console train reads only console records (`train.go:231-247`, `FindConsoleRecord` at `:235`; `go/internal/integration/recordhost.go:36-45`). A console record adds no cycle, so the layer runs no predicates for it (`batchtest.go:130-133`).
*Implication:* at `local`, the removal of the layer removes no run of the predicates.

**F3.12** The protected list holds `train.go` (`go/internal/guards/integrity_surface.go:68`), `cmd_integration_batch.go` (`:66`) and `stopgate.go` (`:145`). It does not hold `batchpr.go`, `batchtest.go`, `l2pack.go`, `localci.go`, `cmd_integration_local.go` or `go/Makefile`. The train builds its `Merger` at `train.go:305`. The stop gate wraps the CI port in a struct that embeds the interface (`go/internal/integration/stopgate.go:18-21`). So a new method of `LocalCI` does not reach the `Merger`.
*Implication:* a new port of the `Merger` needs an operator approval for `train.go` and `cmd_integration_batch.go`.

**F3.13** T1 slice 1a is staged on `2269acae41` in `dev/cl-10x-t1a-local-floor-cap`. In `cmd_integration_local.go`, it changes lines 63, 68, 97 and 151, and it wraps each pack step with the console k. At line 97, it passes `warn` to `localCI`. Its `sysL2Command` refuses a command whose context holds no k (`errL2NoProcs`).

A candidate S1c-1 file changes line 68 to `LocalPack` (D21), deletes lines 99 to 101 and removes `L2` from line 104. `git merge-file` of that file with the staged T1a file gave exit 1 and one conflict, at line 68. The merged line is `Pack: e.consoleProcs(projectRoot, warn).pack(integration.LocalPack(l2Checkout(repo, evolveDir), e.Run)),`. The other edits merge with no conflict.

### 3.4 What the layer tests and the pack does not

**F3.14** Each class of Go file and package at `2269acae41`, with the tier that runs it:

| Class | Count | The layer runs it | The tier that runs it after S1c-1 |
|---|---|---|---|
| Packages outside `/acs/` with a test file and no tag | 408 | yes, in the closure of a record | `cover-changed` and `cover-strict` (`make test-integration`) |
| Command packages (`package main`) | 13; 11 of them have a test file | yes | the same two tiers; `build` compiles each |
| Packages with no test file | 5: `acs/cycle1158`, `cmd/apicover`, `examples/secure-orchestrator`, `test/e2e`, `test/integration` | it runs `go test`, which finds no test file | `build` and `vet` compile them |
| ACS packages with a test file and no tag | 1: `acs/regression/gatepins`, the one test-only package. Its file `matcher_test.go` has five tests (lines 185, 211, 233, 254 and 291). | yes | none at `2269acae41`; `acs-durable` after D21 |
| ACS files with the tag `acs` | 56 under `acs/regression`, 1031 under `acs/cycle*`, 2 under `acs/redteam` | no: with no tag, `go list ./...` does not list these packages | `acs-durable` for `acs/regression` (new); none for the others, as before (F3.11) |
| Files with the tag `integration` | 278 | no | `cover-changed` and `cover-strict` |
| Files whose constraint holds with no tag and under `-race -tags integration` | 73: 67 with OS terms only and 6 with `!notmux` | yes, on darwin | the same tiers, on the same host |
| Files with only the tags `e2e`, `notmux`, `spike` or `evolve_test_phases` | 22 | no | none, as before. The floor has `e2e` (`cmd_floor.go:51`). |
| Files with the tag `acs` outside `go/acs/` | 2: `internal/repocontract/golden_parity_acs_test.go` and a testdata file | no | none, as before |
| Generated Go files | 0 with a `Code generated` header. The 2 `//go:generate` lines are in test files. | not applicable | not applicable |
| `go.mod`, `go.sum` and `vendor/` | the layer maps them to `./...` (`go/internal/changedpkgs/pathpattern.go:15-16`) | yes, the whole module | the tiers of the rows above |
| Paths under `testdata/` | the layer maps them to the package above `testdata` (`pathpattern.go:18-27`) | yes | the tier of that package |
| Paths outside `go/`, for example the module `landing/` | not counted | no (`pathpattern.go:11-13`) | none, as before (section 12) |
| Non-Go files at the module root: `go/Makefile`, `go/.cover-split`, `go/.cover-strict` and `go/.darwin-set` | the layer maps each one to a pattern that it also gives to `go test` (`pathpattern.go:15-27`). The old layer ran `./...` with the binary argv, and not the recipe of the tip. | yes, as `./...` | `cover-changed` and `cover-strict`. They run `make` in `go/` of the tip, so the recipe of the tip decides what they test (section 12, trust model). |

The package counts come from `go list -e` in this worktree at `2269acae41`: 414 packages with no tag, 414 with `-tags integration`, and 44 with `-tags acs ./acs/regression/...`. The file counts come from `git grep '^//go:build'` over the Go files outside `go/vendor/`. No file has a `!integration`, `!race` or `!acs` constraint.
*Implication:* only one class loses its test when the layer goes: the tag-free tests under `go/acs/regression/`. D21 adds its tier. The layer never ran the classes that the pack also skips, so S1c adds no gap there.

**F3.15** The console ran the command of `acs-durable`, `go test -count=1 -tags acs ./acs/regression/...`, one time on main `378204b3ec`. All 44 packages printed `ok`, and no package printed `FAIL` (the console record `bootstrap/acs-durable-main.txt`, 44 lines). The package times in that file sum to 78.5 s. The file holds no wall time, and `go test` runs packages in parallel, so the wall time is at most 78.5 s. The first verify that writes the tier gives the exact value (`localci.go:150`). Two earlier runs gave an estimate before this measure:

- On 2026-10-12, with four lanes on the host, `make test-acs-durable` took 0.4 min and `make test-integration` took 7.4 min (`docs/research/test-system-efficiency-2026-10.md:52-54`).
- The CI job `acs-durable` took 76 s in all, with its checkout and its setup (`docs/research/ci-wall-time-2026-10.md:364`).

The run of `make test-integration` in the tier `cover-changed` of the base took 1048.5 s (F3.7). That is 2.36 times the 444 s of 2026-10-12. So the estimate for `acs-durable` was 0.4 min × 2.36 = 57 s.

The estimate for `V` was about 2019.3 s + 57 s = 2076 s, or 34.6 min. The measure of 78.5 s is 21.5 s above the estimate. `V` with it is at most 2097.8 s, or 35.0 min, which is 1.0 % more. Section 6 keeps the 57 s and the 34.6 min. The first verify of S1c-1 writes the exact seconds of the tier (`localci.go:150`).

**F3.16** `LocalCI.Read` accepts a sound record with a tier, and it does not compare the tier names with the pack (`localci.go:117-140`). `Watch` answers from each record that `Read` accepts (`localci.go:83-92`). `run` starts at the step whose index is the count of tiers in the record (`localci.go:144`).
*Implication:* after a seventh step joins the pack, `Watch` passes `7e3fd9f` on its record of six tiers and never runs the new tier on it. `holdBase` reads the base the same way (`batchpr.go:153-162`, `train.go:316-322`). A base that is red on the new tier then makes each subset red, and the halves eject each record.

**F3.17** When the halves reach one red record, `Merger.split` ejects it with the bare `ErrCIRed` (`batchpr.go:238-242`). `Train.eject` makes it an ejection of the cause `CauseCI` (`train.go:384-390`). `Brief` then writes "Reason: integration: the CI of the batch is red" (`train.go:487-497`, `batchpr.go:18`). The brief names no batch, no tip and no tier, but the brief of a layer names the red packages and their output (`batchtest.go:157-159`).
*Implication:* at S1c-1, each test red at `local` comes through `split`. With no change, the author cannot see why the record went back.

## 4. Options, scored

| Option | What it does |
|---|---|
| A. One verify, then a bisection | No prefix layer at `local`. One verify of the tip. On a confirmed red, probes of the red tier over the prefixes find the culprit. The records before and after it land through their own verifies. A budget bounds the bisections. |
| A0. One verify, then the halves | As A, but a red splits in halves as today (F3.8). |
| A1. The union run of the request | As A, and one `go test -p k` of the union of the affected packages before the pack. Package keys on the import graph name the suspects. |
| B. A layer for the change of one record | Each layer tests the closure of its own record only, in one command. Then the pack runs once. |
| C. A cap on the batch size | The layers of today, with at most 4 records in a batch. |
| E. One command for each layer | The layers of today, each in one `go test -p k` command (the first fix that the item names). |

Each score is from 1 (bad) to 5 (good). The scores are our judgment, and the reasons follow the table.

| Criterion | A | A0 | A1 | B | C | E |
|---|---|---|---|---|---|---|
| K1 Cost of a green batch of 67 records | 5 | 5 | 4 | 2 | 1 | 2 |
| K2 Cost of one red | 4 | 2 | 4 | 4 | 3 | 4 |
| K3 The ejection names one record with evidence | 5 | 4 | 4 | 3 | 4 | 4 |
| K4 Fail closed, and no red tip lands | 5 | 5 | 5 | 4 | 5 | 4 |
| K5 Size of the first slice | 4 | 5 | 2 | 3 | 5 | 4 |
| K6 Fit with T2b and T1 | 5 | 4 | 3 | 2 | 3 | 2 |
| **Total** | **28** | **25** | **22** | **18** | **21** | **20** |

The reasons:

- **A.** A green batch costs one verify (F3.6, F3.7). One red in 67 records costs 1.2 h to 5.8 h (section 6). Its first slice is A0, and the bisection needs two protected edits (F3.12), so K5 is 4.
- **A0.** It is the first slice of A. One red in 67 records costs up to 15 verifies, 4.1 h to 8.8 h (section 6).
- **A1.** `make test-integration` already tests each package of the union, with more checks (F3.6). So the union run adds time and no test. Package keys leave 13 to 38 suspects (F3.9). The union run also adds a command path that the T1 cap must cover (F3.13).
- **B.** 42 records change a Go path (F3.9: 41 PR records and S1b), so B runs 42 layers. S1b alone has 171 patterns (F3.5). The layer does not see a red from a record with no Go path (F3.10). T2b runs the full profile with no test selection (T2b spec, BP6).
- **C.** 67 records make 17 batches. A green queue then costs 17 verifies, about 9.8 h, before any layer (synthesis from F3.7 and F3.15).
- **E.** Each layer still tests the closure of all the records before it (F3.3). So 67 commands each run 171 patterns or more. That costs less than today, but it is still about N runs.

**Why A wins.** A is the only option that costs one verify on green and names one record on red. A0 is its first slice, so the queue gets the gain on green before the protected edits.

**What changes our mind.** Two of the first four local batches stop at the budget. Then we cap a batch at 16 records (option C as a limit), or we raise the budget (Q4).

## 5. The design

### 5.1 The flow

```mermaid
flowchart TD
    R["records, in the order of OrderDeliverables"] --> K["check the base: its verdict record, or the tiers that the record lacks (D22)"]
    K -- "red" --> M0["stop with a main refusal, eject nothing"]
    K -- "green" --> C["compose each record onto the base with merge-tree"]
    C -- "conflict" --> E1["eject the record and write its brief"]
    C --> V["one verify of the tip: the batch profile"]
    V -- "green" --> F["fast-forward main to the tip"]
    V -- "red" --> RR["run the red tier once more"]
    RR -- "green" --> F
    RR -- "red" --> BG{"bisections of this run below MaxBisections"}
    BG -- "no" --> H["hold the undecided records, exit refused"]
    BG -- "yes" --> B["bisect the prefixes with probes of the red tier"]
    B -- "culprit is record 1 and the base probe is red" --> M["stop with a main refusal, eject nothing"]
    B -- "culprit found" --> P["verify the records before it: compose and one verify"]
    P -- "green" --> EJ["land them, then eject the culprit with the probe evidence"]
    P -- "red two times: the culprit stays undecided" --> BG
    EJ --> S["verify the records after it: compose onto the new main and one verify"]
```

### 5.2 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | At `local`, the console train runs no prefix layer: `localPorts` gives the train no batch test. | F3.2, F3.3, F3.6; with D21, each class of F3.14 that the layer runs has a tier | One command for each layer (E): still N runs of a set that grows (F3.3). A layer for the change of one record (B): 42 runs, and it does not see a record with no Go path (F3.10). |
| D2 | At `local`, the test of a batch is one verify of its tip, through `LocalCI.Watch`. | F3.6, F3.7; T2b spec, BP6 | A run of the union of the affected packages before the pack (A1): the pack tests each such package with more checks (F3.6). |
| D3 | A green verify lands the batch with one fast-forward, as today. | `batchpr.go:227-236`; LF plan D8 | None. |
| D4 | A red verify keeps one more run from its red tier. A green second run lands the batch, as today. | `batchpr.go:209-216`; `localci.go:111-114`; LF plan D8 | A streak of three reds (T2b spec, BP10): T2b slice S7 brings it to the console landing (T2b spec, BP19). |
| D5 | After a confirmed red at `local`, a bisection over the prefixes on the same base finds the culprit. | F3.8, F3.9 | The halves (A0): up to 15 verifies for one red in 67 records (section 6). Suspects by package key: 13 to 38 of 66 records (F3.9). |
| D6 | The bisector reads each prefix on the batch branch: the last commit whose message the record owns. | `go/internal/integration/compose.go:238-241` chains the commits of a console record; `OwnsMessage` (`go/internal/integration/deliverable.go:386-394`) | A new composition of each prefix: it makes new commits, and it changes `composeAll` in `train.go`, a protected file (F3.12). |
| D7 | A probe runs only the red tier on a prefix. A red probe runs once more, and two reds make it red. | F3.7; LF plan D8 | A full verify for each probe, as T2b BP6 does: about 2076 s against 19.2 s to 1048.5 s for one tier (F3.7, F3.15). No second run: one flake then ejects an innocent record. |
| D8 | A probe writes no verdict record and moves no ref. Only a verify writes `.evolve/local-ci/<sha>.json`. | Invariant I2 | A record for a probe: `sound` does not check the profile (`localci.go:135-140`). So `LocalCI.Watch` then reads a probe of one tier as the verdict of the commit (`localci.go:83-92`). |
| D9 | The culprit is the first record whose prefix is red. The base counts as green by its verdict record. | `MainCI` refuses a base with no green record (LF spec, section 4) | The last record of a red half, as today: it needs a verify of each half. |
| D10 | The `Merger` ejects the culprit only after the verify of the records before it is green (D11). Its brief names the tier, the green prefix and the red prefix. | The request keeps a brief for each red. A red that comes and goes can make a probe green before the real culprit (section 12). | An ejection with no prefix evidence: the author cannot see why the record went back. An ejection right after the probes: one green probe of an intermittent red then ejects the next red record, which can be green. |
| D11 | Then the records before the culprit compose and verify. If that verify is green, they land and the culprit is ejected. The records after it then compose onto the new main and verify. If that verify stays red after its second run (D4), the culprit stays undecided. The red set takes the next bisection or the hold (D13). Then the culprit and the records after it verify as one set. | T2b spec, BP14: only a green verify promotes | One verify of all the records except the culprit: it saves one verify. But a batch with more culprits than the budget then lands nothing. |
| D12 | When the culprit is the first record, the bisector probes the base once. A red base stops the batch with no ejection. | Invariant I4 | No probe of the base: a broken host or an old base record then ejects the first record of each bisection. |
| D13 | A batch run makes at most `MaxBisections = 2` bisections. The next confirmed red holds the undecided records. | Section 6 | No budget: a batch with many culprits runs for a day. A budget of time: it depends on the host load, so no test can pin it. |
| D14 | A hold returns one `Refusal` for each undecided record, so the verb exits with `exitRefused`. | `refusalExit` maps a `Refusal` (`go/cmd/evolve/cmd_integration_batch.go:311-318`); F3.12 | A new error type: `refusalExit` is in a protected file. |
| D15 | If the bisector cannot run, the `Merger` splits in halves, as today. | Invariant I6 | An error that stops the batch: the halves are safe, because each half lands only on its own green verify. |
| D16 | Only `localPorts` sets the bisector. At `github`, the `Merger` keeps the halves. | F3.12 | The bisection at `github` too: ADR-0177 retires the GitHub landing in slice S6, so a change there buys no time. |
| D17 | Each probe emits a `Step` of the new kind `probe`. The default line of `stepLine` prints it. | `cmd_integration_batch.go:225` prints each unknown kind | A new line in `stepLine`: an edit of a protected file for one log line (F3.12). |
| D18 | (S1c-3) When the red output names its packages and tests, and no red is unnamed, a probe runs only those tests. S1c-3 keys the probes of the two tiers that run `make test-integration`, `cover-changed` and `cover-strict`. Each other tier takes less time than one keyed probe (section 6), so it keeps the probe of the whole tier. | F3.7: one tier takes up to 1048.5 s; `baseattr.ParseGoTest` (`go/internal/baseattr/parse.go:15-36`) | Package keys as the list of suspects (A1): F3.9. |
| D19 | (S1c-3) The keyed probe runs a new target of the Makefile: `make test-integration-probe PROBE_RUN=<tests> PROBE_PKGS=<packages>`. Its recipe is `$(INTEGRATION_TEST) -run '$(PROBE_RUN)' $(PROBE_PKGS)`. So the probe gets `-race`, `-count=1`, `-timeout $(TEST_TIMEOUT)` and `-tags integration` from the one home of the suite flags. It runs through the `Command` of the pack, so it also gets the environment of `ciparity.CIEnv`. | `go/Makefile:124`, `:135`; `go/cmd/evolve/cmd_integration_l2.go:27-29` | `PackageTestArgv` (`l2pack.go:40-42`): it has no `-race`, no tag and no suite timeout. So a red of the suite can be green in the probe. A copy of the flags in Go: a second home of the suite flags. `make test-integration INTEGRATION_SET=<file>`: it runs each test of the package, not only the red tests. The `-coverprofile` and `-coverpkg` runs of the suite: a coverage floor has no named test, so it takes the whole tier (D18). |
| D20 | Each probe runs through the `Command` of the local floor, so the T1 cap applies to it. | T1 spec, D25; F3.13 | A probe command outside the local floor: T1a refuses it, because its context holds no k (F3.13). |
| D21 | (S1c-1) At `local`, the pack of `LocalCI` is the pack of the GitHub layer and one more tier at its end, `acs-durable`. That tier runs `go test -count=1 -tags acs ./acs/regression/...` in `<checkout>/go`. A new function `integration.LocalPack` builds it, and `integrationEnv.localCI` calls it. `l2Specs` and `L2Pack` do not change. The argv of the tier has one home, `integration.ACSDurableArgv`, and the floor tier table at `cmd_floor.go:52` reads it too. A static pin fails when an untagged test file under `go/acs/` sits outside `go/acs/regression/` (`TestEveryUntaggedACSTestIsInTheDurableTier`). | F3.6, F3.14, F3.15; the floor tier at `go/cmd/evolve/cmd_floor.go:52`; the CI job at `.github/workflows/ci.yml:56-69`; the LF spec maps that job to `batch` (`local-first-integration.md:192`) | The tier in `l2Specs`: it also changes the pack of the GitHub layer, which runs after each prefix (F3.2). `make test-acs-durable` (`go/Makefile:238-239`): the same command through one more process. The planned tier table of LF D11 becomes the one home of the floor and the pack. |
| D22 | (S1c-1) `LocalCI.Read` gives a verdict only for a record that matches the pack. Its tier names must start the pack in order, and it must be red or have a tier for each step. `Read` returns the record with one `Coverage` value: `Absent`, `Partial` or `Covers`. For `Partial`, it returns the tiers whose names match from the start, and `Watch` runs each step after them. `LocalPeek` answers `ErrRunPending`, so a dry run prints `CI pending` for such a base. `evolve integration rerun` switches on `Coverage` and names the batch verb (`cmd_integration_rerun.go:75-78`). | F3.16 | A new schema that refuses each old record: the base then runs all seven tiers again. That takes about 2076 s, not about 57 s for one tier (F3.15). The check in `Watch` only: three other readers use `Read` too. They are `RerunRecord`, `LocalPeek` and `evolve integration rerun` (`localci.go:104`, `:180`; `cmd_integration_rerun.go:71`). A hash of each tier command in the record: it also sees a changed command with the same name. But it changes the format of the record (section 12). |
| D23 | (S1c-1) A red of one record names its batch and the tip. `Merger.split` takes the PR, and it ejects one record with `fmt.Errorf("%w: batch %d, tip %s", ErrCIRed, pr.Number, pr.Tip)`. At `local`, the tip names the verdict record `.evolve/local-ci/<tip>.json`, which holds the red tier and its output. | F3.17; the rule "each ejection writes its brief" (section 1) | The red tier in the brief: the `Merger` has no port that reads the verdict record. S1c-2 adds the evidence of the probes (D10). The words "see the verdict record of that tip" in the error: the `Merger` also serves `github`, where no verdict record exists. |

The rule stays the same for the order, the conflict ejection, `MaxMoves = 3` and the base hold of `splitRed` (`batchpr.go:145-162`).

The planned name of S1c-1 is the function `LocalPack` in `l2pack.go`. The planned names of S1c-2 are a `Merger` field `Culprit`, the constant `MaxBisections` in `batchpr.go`, and the type `LocalBisect` in a new file `go/internal/integration/localbisect.go`. The planned name of S1c-3 is the Makefile target `test-integration-probe`. None of them exists at `2269acae41`.

**What changes our mind.**

- We revisit D7 if, in more than one batch, the verify of D11 finds a red that the tier probe missed. A probe then runs the full profile.
- We revisit D13 as Q4 states.
- We revisit D1 if a test appears that the old layer runs and the pack skips, for example under a new build constraint. F3.14 found one class at `2269acae41`, the tag-free tests under `go/acs/regression/`, and D21 adds its tier.

### 5.3 A worked example

Batch 2 again, at S1c. The base `7e3fd9f` has a green record of six tiers (F3.7), and the pack has seven (D21).

1. The check of the base runs only the missing tier `acs-durable` on `7e3fd9f`, about 57 s (D22, F3.15). It is green in this example.
2. The batch composes the 67 records onto `7e3fd9f`. The 16 conflicts of the dry run go back first, as today.
3. Today, layer 1 alone ran about 171 `go test` commands in about 2.5 h (F3.1, F3.5). At S1c, no layer runs.
4. One verify runs the seven tiers on the tip `P_67`. At the tier times of F3.7 and F3.15, that takes about 34.6 min.
5. If the tip is green, main fast-forwards to `P_67`, and the 67 records get `landed_local`.

Now suppose that PR #1961, at position 59 of 67, turns the tier `repo-contract` red. This case is an example, not a measured red.

6. The verify stops at `repo-contract` after about 19.2 s (F3.7). Its second run is red too.
7. The bisection probes `repo-contract` on `P_34`, `P_51`, `P_59`, `P_55`, `P_57` and `P_58`, with the midpoint `ceil((lo + hi) / 2)`. `P_59` is red two times, and the other prefixes are green.
8. Records 1 to 58 compose again onto `7e3fd9f`. One verify of their tip is green, and main fast-forwards.
9. The `Merger` ejects PR #1961 (D10). Its brief names `P_58` green and `P_59` red two times on `repo-contract`.
10. Records 60 to 67 compose onto the new main. One verify of their tip is green, and main fast-forwards again.

The red path costs 2 verifies and 9 runs of `repo-contract`, 172.8 s in all, against 1 verify for the green batch (synthesis).

## 6. The cost model

The symbols use the times of F3.7, measured on 2026-12-01, and the estimate of F3.15:

- `V`: one green verify. It is 2019.3 s for the six tiers of F3.7, and about 2076 s with `acs-durable` (D21). The tables use 2076 s.
- `V_k`: a red verify that stops at tier k, the sum of the tiers up to k. It is 19.2 s for `repo-contract`, 1067.7 s for `cover-changed`, 2015.6 s for `vet` and about 2076 s for `acs-durable`.
- `t_k`: one run of tier k alone. A confirmed second run of a red verify costs `t_k` (F3.7). For `acs-durable`, it is about 57 s.
- `L`: `ceil(log2 N)`. For N = 67, L = 7.

The formulas are a synthesis from `batchpr.go` and section 5:

| Design | Green batch | One culprit |
|---|---|---|
| Today | N layers and `V`; layer 1 took about 2.5 h | the layer ejects it, with no more cost |
| S1c-1 (the halves) | `V` | `(1 + L)·V_k + L·V + (1 + L)·t_k` |
| S1c-2 (the bisection) | `V` | `V_k + t_k + (L to 2L)·t_k + 2·V` |
| S1c-3 (keyed probes) | `V` | `V_k + t_k + (L to 2L)·p + 2·V`, where `p` is one run of the red tests |

The values for N = 67 are estimates at the host load of 2026-12-01, with no CPU cap:

| Design | Green batch | One red in `repo-contract` | One red in `cover-changed` | One red in `vet` | One red in `acs-durable` |
|---|---|---|---|---|---|
| Today | about 7.0 days: 67 × 2.5 h, a low bound by F3.3 | the same | the same | the same | not run at `2269acae41` |
| S1c-1 | 34.6 min | 4.1 h | 8.7 h | 8.6 h | 8.8 h |
| S1c-2 | 34.6 min | 1.2 h | 3.8 h to 5.8 h | 1.8 h | 1.9 h to 2.0 h |
| S1c-3 | 34.6 min | 1.2 h | 2.5 h to 3.2 h | 1.8 h | 1.9 h to 2.0 h |

For S1c-3, `p` = 370.364 s. That is one measured run of all the tests of `cmd/evolve` on 2026-12-01 (the console record `cmd-evolve-full.txt`). A run of only the red tests of that package takes that time or less. The tiers `repo-contract`, `vet` and `acs-durable` take less than `p`, so they keep the probe of the whole tier (D18).

The halves of S1c-1 land each green half at once, so a stop keeps the landed work. The bisection of S1c-2 lands the records before and after the culprit (D11).

**The base.** When the record of the base lacks a tier of the pack, the first check of the base runs that tier (D22). For `7e3fd9f`, that is `acs-durable`, about 57 s, one time.

**More culprits with the bisection.** A batch run with c culprits, where c is at most `MaxBisections`, makes at most `1 + 2c` verifies and c bisections (synthesis from D11 and D13). So one batch run makes at most 5 verifies: at most 3 red, each with its second run, and at most 3 green. The two shapes of 5 verifies are 3 red with 2 green, and 2 red with 3 green. The costlier shape depends on the tier, and each range comes from the L to 2L probes of each of the 2 bisections (estimate):

| Red tier | Costlier shape | Worst batch run |
|---|---|---|
| `repo-contract` | 2 red, 3 green | 1.8 h to 1.9 h |
| `cover-changed` | 3 red, 2 green | 7.0 h to 11.1 h |
| `vet` | 2 red, 3 green | 3.0 h |
| `acs-durable` | 3 red, 2 green | 3.2 h to 3.4 h |

**More culprits with the halves.** At S1c-1, c culprits cost up to about `c·(1 + 2L)` verifies (synthesis from F3.8). For c = 2 and N = 67, that is up to 30 verifies. When the reds are in `acs-durable`, it is about 17.6 h (estimate: two times the S1c-1 row).

**A stale base.** `holdBase` reads only the verdict record of the base (F3.16). Suppose the base turns red on the host after its record was written: a test reads the clock, or a tool changes. Then `holdBase` passes, each subset is red, and the halves verify 2N − 1 tips and eject each record.

For N = 67, that is 133 red verifies, each with its second run. With the red in `cover-changed`, they take about 78 h (133 × (1067.7 s + 1048.5 s)). A batch of 16 records makes 31 red verifies, about 18.2 h. S1c-2 closes this case with the probe of the base (D12), and until then a fresh record of the base limits it (Q1).

**The T1 cap.** T1a changes `V`. It caps each local-floor command at k = 6, half of the pool of 12 on 14 CPUs (T1 spec, D1 and D3). Each verdict record then keeps the k and the seconds of each tier (T1 spec, D28), so a later revision of this table reads them.

## 7. Safety invariants

| Id | Invariant | Where it holds | Test |
|---|---|---|---|
| I1 | The integration main moves only by `Merger.fastForward`, after a green verify of that exact tip. | `batchpr.go:199-236`; each set of D11 lands through `Merger.land` | AT4 |
| I2 | A probe writes no verdict record and moves no ref. | D8 | AT4 |
| I3 | An ejection after a red verify names one record. Its brief holds a green prefix and two red runs of the next prefix, and the verify of the records before it is green. | D9, D10, D11 | AT4, AT5, AT17 |
| I4 | A red base ejects no record. | D12 | AT6 |
| I5 | The landing makes no call to `origin` and no `gh` call. | LF plan G1 | AT2, AT4 |
| I6 | Each failure fails closed. A host failure of a probe stops the batch and moves nothing more. A bisector that cannot run falls back to the halves. A spent budget holds. | D13, D14, D15 | AT7, AT8 |
| I7 | A held record is not `landed_local`, and it gets no brief. | D14 | AT7 |
| I8 | At `github`, the train keeps the halves. | D16 | AT9 |
| I9 | At `local`, a verdict record passes a commit only when it covers each tier of the current pack. | D22 | AT14, AT15 |
| I10 | The local pack runs each class of test that the prefix layer ran. | D21; F3.14 | AT13 |

## 8. Red-first acceptance tests

Each test must fail on `2269acae41` and pass after its slice. A row marked "guard" is green today and pins a rule that the slice must keep. A "changed pin" is an existing test whose assertion the slice changes.

| Slice | Test | It proves | Red today because |
|---|---|---|---|
| S1c-1 | AT1 `TestTrainForChoosesThePortsOfTheMainSource` (`cmd/evolve`, `cmd_integration_local_test.go:327`), a changed pin | `local`: `L2` has the zero stage, so `batcher.compose` calls no `Check`, and the pack of `localCI` ends with `acs-durable`. `github`: `L2` keeps its pack of six steps, with no `acs-durable`. | `cmd_integration_local.go:101` sets the stage `enforce`, which line 333 pins today, and the pack of `localCI` has six steps |
| S1c-1 | AT2 `TestIntegrationBatchLocalTestsTheTipOnce` (`cmd/evolve`) | the fixture repo has a module at `go/go.mod` with the packages `go/internal/a`, `b` and `c`. Three records each add a Go file to one of them. `batch` exits 0 and lands three. `Run` sees no argv that ends with `./internal/a/...`, `./internal/b/...` or `./internal/c/...`, and each pack command once on the tip. The `Run` fake reads the tip with `git -C <dir> rev-parse HEAD` when it is called. The `gh` fake has 0 calls. | `AffectedSet` lists the fixture module (`importerclosure.go:44-54`), and the layer then runs `go test -count=1 ./internal/a/...` through `Run` (`cmd_integration_l2.go:127-140`) |
| S1c-1 | AT3 `TestLocalLandingRunsPackOncePerBatch` (`integration`), guard and a changed pin | the rig builds the local train with no batch test, as `localPorts` does: three records land, and the floor runs once | green today too. The pin drops its count of `Affected` calls (`local_train_test.go:63-74`). With no batch test in the rig, those seams have no caller, so that count tests the rig and not production. AT1 and AT2 prove that production runs no layer. |
| S1c-1 | AT13 `TestIntegrationBatchLocalRunsTheDurableACSTier` (`cmd/evolve`) | a record adds a test file with no build tag under `go/acs/regression/x/`. The `Run` fake exits 1 for `go test -count=1 -tags acs ./acs/regression/...` on a checkout that holds that file. The record is not `landed_local`, its brief names the batch tip, and main does not move. | no local command has `-tags acs` (`l2pack.go:29-38`), so `Run` never sees that argv |
| S1c-1 | AT14 `TestLocalCIWatchRunsTheTiersThatTheRecordLacks` (`integration`) | the pack is `build`, `vet` and `acs`, and a green record of `build` and `vet` is on disk. `Watch` runs only `acs`, and a red `acs` makes the verdict and the record red. A record of `vet` and `build`, in that order, runs the whole pack. `LocalPeek` answers `ErrRunPending` for the record of two tiers. | `Watch` answers green from each sound record (F3.16) |
| S1c-1 | AT15 `TestTrainAtLocalSourceRefusesABaseThatIsRedOnATierItsRecordLacks` (`integration`) | the record of the base lacks the last tier of the rig pack, and that tier is red on each commit. The batch stops with a `MainRefusal`, ejects nothing, and main does not move. | the record passes the base (F3.16), so the halves eject each record |
| S1c-1 | AT16 `TestLocalCIRedBatchSplitsAndLandsCleanHalf` (`integration`, `local_train_test.go:77`), a changed pin | the brief of record 3 names its batch number and the tip of that batch | the brief names no batch and no tip (F3.17) |
| S1c-2 | AT4 TestLocalRedBatchBisectsAndLandsAroundTheCulprit (`integration`) | 8 records, and the floor is red when the tip holds the file of record 6. Records 1 to 5 and 7 to 8 land, and record 6 goes back with a brief that names both prefixes. `.evolve/local-ci/` gets 3 new records and none for a probed prefix. No call reaches `origin`. | the halves verify 7 tips, so 7 records (a trace of `batchpr.go:238-249`) |
| S1c-2 | AT5 TestARedProbeRunsOnceMoreAndAGreenSecondRunIsGreen (`integration`) | a probe that is red one time and then green counts as green, and the culprit is the next red prefix | no probe exists |
| S1c-2 | AT6 TestABisectionAtTheFirstRecordProbesTheBase (`integration`) | the floor is red on each commit, and the record of the base is green. The batch stops with a `MainRefusal`, ejects nothing, and main does not move. | the halves eject each record |
| S1c-2 | AT7 TestTheBisectionBudgetHoldsTheUndecidedRecords (`integration`) | 6 records, and records 2, 4 and 6 are red. Records 1 and 3 land, 2 and 4 go back, and 5 and 6 get a `Refusal` each and no brief. | the halves eject 2, 4 and 6 and land 1, 3 and 5 |
| S1c-2 | AT8 TestABisectorThatCannotRunSplitsInHalves (`integration`), guard | a red verdict record whose red tier is not a pack step: the halves run as today | guard of D15 |
| S1c-2 | AT9 TestOnlyTheLocalPortsSetTheBisector (`cmd/evolve`) | the train of `local` has the bisector, and the train of `github` has none | no bisector exists |
| S1c-2 | AT17 TestAnIntermittentCulpritEjectsNoGreenRecord (`integration`) | 8 records. Each verify and each probe of a commit that holds the file of record 6 is red, except the second probe of `P_6`. The first bisection then names record 7. The verify of records 1 to 6 is red, so record 7 stays undecided (D11). Records 1 to 5, 7 and 8 land, and only record 6 goes back. | no probe exists |
| S1c-3 | AT10 TestAKeyedProbeRunsOnlyTheRedTestsWithTheSuiteFlags (`integration`) | a red output with `--- FAIL: TestX` and `FAIL` for `<module>/internal/a` gives the probe argv `make test-integration-probe PROBE_RUN=^(TestX)$ PROBE_PKGS=./internal/a`, through the `Command` of the pack. `make -n` of that target in `go/` prints `-race`, `-count=1`, `-timeout 20m` and `-tags integration`. No pack step runs on a prefix. | the probe of S1c-2 runs the whole tier, and the target does not exist |
| S1c-3 | AT11 TestAnUnnamedRedProbesWithTheWholeTier (`integration`), guard | a `panic:` line in the red output gives a probe of the whole tier | guard of D18 |
| S1c-3 | AT12 TestAKeyedProbeRunsAtTheConsoleShare (`cmd/evolve`) | the keyed probe gets `-p k`, `-parallel k` and `GOMAXPROCS=k` | T1a refuses a command with no k (F3.13) |

The names of the tests of S1c-2 and S1c-3 carry no code marks until their slice builds them. The gate `TestDocsOfRecord_EveryNamedTestExists` fails on a marked name that no test declares.

AT2 records each unit with `--reviewed`, through the review helper of the journey (`trainJourney.reviewChange`, `go/cmd/evolve/cmd_integration_chain_test.go:39`). The class `docs-review` refuses a Go path (`docsOnlyData`, `cmd_integration_batch.go:447-449`).

The rig of AT3 to AT8, AT15 and AT17 builds the local train as `localPorts` does, as the rig of S1 does (`go/internal/integration/localrig_test.go:53-79`). AT1 and AT9 prove that `localPorts` sets the same ports. AT15 needs a red switch for the last tier of the rig pack, which today is always green (`localrig_test.go:61`).

**The acceptance of the item.**

| Acceptance of the item | The answer of S1c | Test |
|---|---|---|
| "A test with N affected packages proves the step starts one go test command (or at most ceil(N/k) commands) and not N commands." | The step is gone. A batch runs no package command outside the floor. | AT2 |
| "A test proves a red package in the joint run ejects only the records that touch it, as the per-package run does today." | A red ejects only the first record whose prefix is red, with the evidence of the probes. | AT4 |
| "The batch run log records the affected-package step time and the package count, and the next local batch of comparable size finishes that step in less than half of the 2026-12-01 time." | The step is gone. Each verdict record keeps the seconds of each tier (`localci.go:150`). | G5, read after the first batch of S1c-1 |

## 9. Build slices

| Slice | Decisions | Files | Tests | Protected edits | Needs |
|---|---|---|---|---|---|
| S1c-1 | D1 to D3, D21 to D23 | `cmd_integration_local.go`, `l2pack.go` (`LocalPack`), `localci.go` (`Read`, `Watch`) and `batchpr.go` (`split`). Three test files of `integration` and one of `cmd/evolve`. The LF plan, the LF spec and two package notes. | AT1 to AT3, AT13 to AT16 | none | `2269acae41` only, with no T1a; the incident record of batch 2, written through issue-record (Q5) |
| S1c-2 | D4 to D17 | `batchpr.go`: the field `Culprit`, `MaxBisections` and the hold. The new `localbisect.go`, and `cmd_integration_local.go`. The wiring: a `Train` field and the `Merger` at `train.go:305`, and the `Train` at `cmd_integration_batch.go:64-77`. | AT4 to AT9, AT17 | `train.go`, `cmd_integration_batch.go` | S1c-1, and an operator approval of the two protected edits |
| S1c-3 | D18 to D20 | `localbisect.go`; `l2pack.go` (the argv of the probe, beside `PackageTestArgv`); `go/Makefile` (the target `test-integration-probe`); `cmd_integration_local.go` | AT10 to AT12 | none | S1c-2; T1a, when it has landed |

### 9.1 The first slice

**S1c-1: the local train tests its composed tip once.** It is one PR on `2269acae41`.

What it changes:

1. In `go/cmd/evolve/cmd_integration_local.go`, `localPorts` builds no batch test. Delete lines 99 to 101 and the field `L2` at line 104. Keep the parameter `warn` of `localPorts`: T1a passes it to `localCI` at line 97 (F3.13).
2. With no batch test, `batcher.compose` returns after `composeAll` (`train.go:426-428`). `LocalCI.Watch` then runs the pack once on the tip, as S1 does today.
3. In `go/internal/integration/l2pack.go`, add `LocalPack`: the steps of `l2Specs` and then the step `acs-durable` (D21). At `cmd_integration_local.go:68`, `localCI` calls it. `l2Specs` and `L2Pack` stay as they are.
4. In `go/internal/integration/localci.go`, `Read` checks the tier names of the record against the pack, and `Watch` runs the missing tiers (D22).
5. In `go/internal/integration/batchpr.go`, `split` takes the PR, and the ejection of one red record names the batch and its tip (D23).
6. Change the pin `TestTrainForChoosesThePortsOfTheMainSource` (`cmd_integration_local_test.go:333-335`) into AT1. Add AT2, AT13, AT14 and AT15. Change the pins of AT3 and AT16 and the rig (`localrig_test.go:64-66`), in step with the change of plan D7.
7. In the LF plan, remove the prefix layer from D7 and D9. In section 8.1, change the row of `TestLocalLandingRunsPackOncePerBatch` (`docs/plans/local-first-integration-2026-12.md:250`), which still names "the affected tests for each record". Add AT1 to AT3 and AT13 to AT16.
8. In the LF spec, remove the prefix layer from section 2, steps 4 and 5, and from section 4. In section 6, add the tier `acs-durable` and the rule of D22.
9. Change the package notes that describe the layer and the pack at `local`: `docs/architecture/packages/internal-integration.md:300-310` and `docs/architecture/packages/cmd-evolve.md:1050-1054`. The note at `cmd-evolve.md:1052` names the pin of AT1.

What it keeps: `batchtest.go`, `train.go`, `l2Specs`, the GitHub source and the halves. No protected file changes (F3.12).

**T1a in its base.** S1c-1 does not need T1a. S1c-1 removes the package commands, and T1a caps each command that stays. The candidate S1c-1 file has one conflict with the staged T1a file, at line 68, and F3.13 gives the merged line. T1a also changes `internal-integration.md` and `cmd-evolve.md`. So the second of the two to land runs `git merge-tree` against the first before its batch.

**How it lands.** The batch that lands S1c-1 runs a binary built from the S1c-1 commit, as batch 2 ran the binary of S1b (F3.1). With the old binary, that batch runs a prefix layer for S1c-1 itself.

**Its effect.** A green batch of 67 records then costs one verify, about 34.6 min (section 6). A red costs the halves of today, up to 8.8 h for one red in 67 records, until S1c-2 lands (Q1).

## 10. Relations to the sibling designs

| Design | What S1c changes in it | What S1c needs from it |
|---|---|---|
| LF plan | D7 and D9 lose the prefix layer at `local` (S1c-1). D8 keeps the second run and `MaxMoves`. At `local`, the bisection takes the place of the halves (S1c-2). | None. |
| LF spec | Section 2, steps 4 and 5, and section 4 (S1c-1). Section 6: the tier `acs-durable` and the check of the tier names (D21, D22), which make its row of the job `acs-durable` true (`local-first-integration.md:192`). The bisection and the hold join section 4 (S1c-2). | `LocalCI` and the verdict record (LF spec, section 6). |
| T2b spec (`docs/architecture/throughput-t2b.md` on the branch `cl/10x-t2b-batch-promote`) | None. S1c changes the console landing, which T2b BP19 keeps until T2b slice S7. S7 replaces the port of D5 with the T2b decider. | BP6: a verify runs the full profile. BP14: only a green verify promotes. S1c offers the tier probe of D7 to `batch_bisect` as a cheaper probe, and T2b decides. |
| T1 spec (`docs/architecture/throughput-t1.md` on the branch `cl/10x-t1-cpu-tokens`) | None. The second of S1c-1 and T1a to land takes the merged line 68 of F3.13. | Slice 1 caps each command at k, the probes too (D20) and the tier `acs-durable` (D21). Slice 2 counts each probe as a take of the source `local-floor`. D28 gives the k and the seconds of each tier. |
| Item `local-batch-runs-affected-package-tests-serially` | S1c closes it (section 8). | Its dependency on T1 stays for S1c-3 only. |

## 11. Guards

| Rule | Guard | State |
|---|---|---|
| A local batch runs no package command outside the floor | AT2 | built (S1c-1) |
| The local pack runs each class of test that the layer ran | AT13; the table of F3.14 | built (S1c-1) |
| A verdict record passes a commit only when it covers the current pack | AT14, AT15 | built (S1c-1) |
| Each untagged ACS test is in the durable tier | `TestEveryUntaggedACSTestIsInTheDurableTier` | built (S1c-1) |
| An intermittent red ejects no green record | AT17 | planned (S1c-2) |
| Main moves only after a green verify of the exact tip | `batchpr.go:227-236`; `TestLocalMainFastForwardRefusesMovedBase` (`go/internal/integration/localmain_test.go:150`) | exists |
| A probe writes no verdict record | AT4 | planned (S1c-2) |
| A red base ejects no record | AT6 | planned (S1c-2) |
| The budget holds and ejects nothing | AT7 | planned (S1c-2) |
| The GitHub train keeps the halves | `TestMergerSplitsAfterASecondRedAndEjectsTheCulprit` (`go/internal/integration/batchpr_test.go:159`) and AT9 | the first exists; AT9 is planned (S1c-2) |

## 12. Limits

- S1c verifies the tip of each landing, not each inner commit of a batch. The GitHub train of today does the same, with one CI run for each batch PR.
- The bisection expects one change from green to red along the prefixes. If a red comes and goes, a probe can pass the prefix before the real culprit, and the bisection then names a later record. D10 ejects that record only after the verify of the records before it is green. So an innocent record goes back only when a probe and a full verify both miss the red (AT17).
- D22 compares tier names, not commands. A tier that keeps its name and changes its command keeps its old records.
- No pack step runs the module `landing/`, the files with the tag `acs` outside `go/acs/regression/`, or the files with the tags `e2e` and `notmux` (F3.14). The layer ran none of them, so S1c removes no test there. The LF spec maps the landing job to `batch` (`local-first-integration.md:193`), so that gap belongs to the tier table of LF D11.
- A probe of `cover-changed` runs the whole suite, 1048.5 s (F3.7). S1c-3 makes a probe of a named test cheaper. It does not help a red with no named test, for example a coverage floor or a panic.
- The counts of F3.5 and F3.9 come from the import graph of `2269acae41`. The composed tip of batch 2 differs from it by the commits of the batch.
- The cost model uses the tier times of one verify of the base, with no CPU cap. T1a and the host load change them.
- **Trust model of the tip recipe.** The tiers `cover-changed` and `cover-strict` run `make` in `go/` of the tip. So a record that edits `go/Makefile`, `go/.cover-split`, `go/.cover-strict` or `go/.darwin-set` changes the recipe that tests the tip. The pack trusts that recipe, but the old layer did not (F3.14). None of these four files is on the protected list (F3.12). S1c-1 does not edit that list, and Q6 asks the operator to decide.
- S1c leaves each ejected record on the ready list. A second run of the batch then tests a known culprit again (Q2).
- No local tier runs a Go test on Linux (LF plan D13).
- A test can prove that a probe writes no verdict record. It cannot prove that the red tier of a probe catches each red of the full profile. The verifies of D11 catch the rest.

## 13. Open questions

**Q1. The queue before S1c-2.** S1c-2 needs an operator approval (F3.12).

- (a) One batch of all the records with S1c-1. A green costs 34.6 min. One red costs up to 8.8 h, and two reds up to about 17.6 h. A stale base costs about 78 h and ejects each record (section 6).
- (b) Batches of 16 records, by explicit references (`evolve integration batch [PR...]`). A green queue costs 5 verifies, about 2.9 h. One red costs up to 5.3 h in its batch (estimate, by the formula of section 6 with L = 4). A stale base costs about 18.2 h and ejects the 16 records of one batch. `batchVerb` reads each operand as a PR number (`cmd_integration_batch.go:140-147`). So a branch record lands in a batch with no operand, which takes each ready record (Q2).
- (c) Wait for S1c-2.
- Recommendation: (b), until S1c-2 lands. Before the first batch of S1c-1, the console gets a fresh record of the base. It moves the record of the base to `.evolve/local-ci/archive/`, and the batch then runs the whole pack on the base (`V`, 34.6 min). No verb replaces a green record today: `evolve integration rerun` prints `no tier ran` for it (`cmd_integration_rerun.go:77-79`). The halves land each green half at once, so the operator can stop a long red run and keep the landed work.

**Q2. Ejected records on the ready list.** `RecordHost.Ready` lists each record that is not `landed_local` (`recordhost.go:36-45`). So a second run of a batch tests each known culprit again. One option: a red ejection marks the record, and `Ready` skips it until the record is written again (`WriteRecord` replaces a record, `deliverable.go:246-248`). Recommendation: a slice S1c-4 after S1c-2, with the approval of the operator, because it changes which records a batch takes.

**Q3. Two runs of the suite in one verify.** Two pack steps each run `make test-integration` (`l2pack.go:32-33`), for 1048.5 s and 914.6 s (F3.7). One run that writes `coverage.txt` once for both checks makes `V` shorter, by up to about 900 s (estimate). It changes the tier names of the verdict record, and D22 then runs the new tiers on the next base. Recommendation: a separate item, outside S1c.

**Q4. The value of `MaxBisections`.** The value 2 is a judgment from section 6. Recommendation: read the verdict records and the holds of the first four local batches, then keep or change the value.

**Q5. The incident record of batch 2.** Answered in the unit of S1c-1: [the incident record](../incidents/2026-12-01-the-local-batch-tested-each-record-as-a-layer.md) holds the evidence of F3.1, and F3.1 cites it.

**Q6. Protect the recipe files of the tip?** The pack trusts `go/Makefile`, `go/.cover-split`, `go/.cover-strict` and `go/.darwin-set` of the tip (section 12, trust model). The question is for the operator, because the protected list is a gate-config edit.

- (a) Leave the four files unprotected. A review of each record is then the one control.
- (b) Add the four files to the protected list (`go/internal/guards/integrity_surface.go`). A lane or a console build then needs an operator approval to change them.
- Recommendation: (b), as its own small unit after S1c-1. A record can lower a coverage floor or a test set alone, and that weakens the pack. S1c-1 does not make this edit.
