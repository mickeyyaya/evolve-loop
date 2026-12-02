# Slice S4: the state of the local main comes from the local floor (design addendum, 2026-12)

> Spec of record: [local-first-integration](local-first-integration.md), section 6. Plan: [local-first-integration-2026-12](../plans/local-first-integration-2026-12.md), slice S4 in section 6.1. Decision record: [ADR-0177](adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md), decisions 11 and 12.
>
> Earlier slices: S1 is commit `4c7b5fe4b0`. S1b is commit `2269acae41` on the branch `cl/local-first-s1b`. It adds `evolve integration rerun`, `LocalCI.RerunRecord` and `keepOutput`, with the incident `docs/incidents/2026-12-01-the-first-local-batch-refused-on-a-flaky-base.md`. S1b is not yet on the integration main. Each `path:line` of this file is a line of `2269acae41`. Slice S3a of the S3 spec (`docs/architecture/local-first-s3.md` in the worktree `cl-local-first-s3`) lands before S4a (section 10).
>
> **Status:** proposed, 2026-12-01, round 3. Slices S4a, S4b (D18, D34, T9, T23), S4c (D21 to D23, T12 to T14) and S4d (D24 to D26, T15) are built. S4b, S4c and S4d are built on 2026-12-02. The other slices are not built. Section 14 gives the result of each finding of the round-1 review. Section 15 gives the result of the round-2 findings that round 3 fixes.
>
> **Ids:** the ids F, D, I and T are local to this file. This file cites the ids of the plan as "plan D14" and the sections of the spec as "spec section 6". It cites the ids of the S3 spec as "S3-D6".
>
> **Terms used throughout:**
> - **Integration main:** `refs/heads/main` of the hub store `.repo.git` (plan D1).
> - **Head:** the commit at the integration main now.
> - **Plane:** the worktree that holds the integration main, `runtime` on this hub (`hubRootOf`, `go/cmd/evolve/cmd_integration_local.go:32-44`). The loop, the ship and the batch read the stop of the plane.
> - **Verdict record:** `.evolve/local-ci/<sha>.json`, the result of one run of the local floor on one commit.
> - **The one pack:** the six tiers of `integration.L2Pack` (`go/internal/integration/l2pack.go:29-38`). `LocalCI` runs them. This slice adds no tier and no second pack.
> - **Package key:** a red test as `{package, test}`, as `baseattr.ParseGoTest` gives it.
> - **Floor key:** a key with the package `local-floor` and the name of a red tier as the test. Only a green verdict record of the head releases it.
> - **CI key:** a key with the package `origin-main-ci` (`go/internal/core/main_ci_red.go:16`). Only the GitHub poll and the main-state step release it.
> - **Unprovable key:** a CI key or a floor key. No test run can turn it green.
> - **Main-state step:** the one function that opens or releases the stop from a verdict record (D9).

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [Problem and evidence](#3-problem-and-evidence)
4. [A worked example](#4-a-worked-example)
5. [Options](#5-options)
6. [Design](#6-design)
7. [Safety invariants](#7-safety-invariants)
8. [Changes to the spec of record](#8-changes-to-the-spec-of-record)
9. [Red-first acceptance tests](#9-red-first-acceptance-tests)
10. [Build slices](#10-build-slices)
11. [Risks](#11-risks)
12. [Open questions](#12-open-questions)
13. [Limits](#13-limits)
14. [Round-1 review](#14-round-1-review)
15. [Round-2 review](#15-round-2-review)

## 1. Request

The operator ruled on 2026-11-30: "Only when official release". The plan turns that rule into six slices. Its row for this slice is "Main state from the local floor: `evolve integration verify`, the stop, A6, `ci classify`". The plan names the slice test `TestMainVerifyRedOpensStopWithPackageKeys`.

The plan puts S4 before S3, with this reason: "The main state at `local` must exist before lanes run, because each lane ship reads the stop." On 2026-12-01, the console set a finer order: S3a, then S4a, then S3b (section 10).

This file designs the slice. It gives the evidence, four scored options, the chosen design as numbered decisions, the safety invariants, the red-first tests and the build slices.

## 2. Goals

The goals come in this order. If two goals conflict, the earlier goal wins.

| Goal | Measure | Target |
|---|---|---|
| G1. The stop reads the integration main at `local` | the source of each key that opens or leaves at `local` | a verdict record of the head; 0 keys from GitHub |
| G2. No GitHub call on the path of the main state | `gh` and `origin` calls of `verify`, `rerun`, the step, the poll and A6 at `local` | 0, counted by the `gh` fake and the PATH shims (section 9) |
| G3. A red main stops the pipeline at once | the time from a red record of the head to the stop | 0: the writer of the record opens the stop |
| G4. A green main releases the stop | the time from a green record of the head to the release | the run of the keys of the stop, and no other run |
| G5. A lane can prove a fix | the share of red tests of a record that become package keys | each `--- FAIL` line in the captured output |

## 3. Problem and evidence

Each fact names its file, its line or its command. The commands ran on 2026-12-01.

**F3.1** The stop takes keys only from GitHub. The loop poll reads `git ls-remote origin refs/heads/main` (`go/cmd/evolve/main_ci_poll.go:46-59`) and `gh api .../check-runs` (`go/cmd/evolve/cmd_loop_wavesync.go:33-62`). It opens one key with the package `origin-main-ci` for each failed job (`main_ci_red.go:30-39`). The CI source of a lane ship is `landcmd.MainCIFetcher` (`go/internal/cli/landcmd/cmd_ci.go:160-166`), wired at `go/cmd/evolve/cmd_cycle.go:603`. It reads GitHub.
*Implication:* at `local`, no reader of the main state reads the integration main.

**F3.2** The live state on the hub, read at 03:52Z. `runtime/.evolve/policy.json` sets `integration.main_source` to `local`. `runtime/.evolve/main-red-stop.json` holds two `origin-main-ci` keys at `main_sha` `408b3ad5`, opened at 2026-11-30T22:22:16+08:00. `git merge-base --is-ancestor` shows that `408b3ad5` is an ancestor of the head `7e3fd9f188`.
*Implication:* the stop names a GitHub run, and the integration main has moved past it.

**F3.3** Only the GitHub poll releases a CI key. `closeOnGreen` releases `core.StopCIKeys` when the GitHub run of `origin/main` is green (`main_ci_poll.go:95-110`). A batch runs the keys of the stop through `core.CIKeysStayRed`, which never turns a CI key green (`go/cmd/evolve/cmd_integration_stop.go:78`, `main_ci_red.go:73-83`).
*Implication:* at `local`, a CI key stays until GitHub main moves, and GitHub main moves only at a release.

**F3.4** The head is `7e3fd9f188` (`git rev-parse refs/heads/main` in `.repo.git`). Its record, `runtime/.evolve/local-ci/7e3fd9f188f7cc3805b456b7c7c9a599fda30fd2.json`, is green in six tiers. A rerun wrote it at 03:06:36Z and kept the `repo-contract` tier of 19.19 s from the red record. Before that rerun, the record was red at the tier `cover-changed`, and its stored output named no package (S1b incident, line 43). The record type holds tier names only (`go/internal/integration/localci.go:32-40`), and `LocalCI.run` stops at the first red tier (`localci.go:151-154`).
*Implication:* a red record names no package and no test today, and the green head still has a stop of two CI keys.

**F3.5** The stored output of the red tier ended with a bare `FAIL` and `make: *** [test-integration] Error 1` (S1b incident, line 43). S1b adds `keepOutput`, which keeps the failure lines first inside the limit of 4096 bytes (`go/internal/integration/tieroutput.go:45-64`). The command captures the last 64 KiB of output (`go/cmd/evolve/cmd_integration_l2.go:28`). `baseattr.ParseGoTest` turns each `--- FAIL:` line and each `FAIL<tab><package>` line into a key (`go/internal/baseattr/parse.go:15-35`).
*Implication:* the keys must come from the captured output, before the cut for storage.

**F3.6** A red record of main opens no stop. At `local`, the train uses `LocalCI` as `MainCI` with no stop wrapper (`go/cmd/evolve/cmd_integration_local.go:95-106`). `checkMain` returns a `MainRefusal` (`go/internal/integration/mainci.go:35-51`). The stop gate wraps only the ports `CI` and `Main` (`go/cmd/evolve/cmd_integration_batch.go:63-69`).
*Implication:* a red base stops the batch, but the stop, the fix item and the inbox rank do not see it.

**F3.7** Check-in step A6 reads GitHub. The wave wires `mainCIFrom(statusMainCI)` (`go/cmd/evolve/cmd_wave.go:86`). `statusMainCI` calls `ciwatch.LatestRequiredRunOnBranch` (`go/cmd/evolve/cmd_status.go:229-237`), which runs `gh run list --workflow required.yml --branch main` (`go/internal/ciwatch/ghfetcher.go:36-43`). The step maps a status and a conclusion to OK, FIX-LOCAL or BRAKE (`go/internal/wavehealth/step_ci.go:5-29`).
*Implication:* at `local`, A6 reads the release mirror and not the integration main.

**F3.8** `evolve ci classify` gets its facts through the port `ciwatch.ClassifySource`, which has four methods (`go/internal/ciwatch/classify.go:83-88`). The verb and the ship CI source both use `NewGHClassifySource` (`cmd_ci.go:95`, `cmd_ci.go:165`). The rules and the labels are in one table (`classify.go:24-28`, `classify.go:55-63`).
*Implication:* one local adapter of this port can serve the ship and the verb, and the rules keep one home.

**F3.9** `go list` shows the import direction. `core` imports `integration`. `integration` imports none of `core`, `baseattr` and `ciwatch`. `landcmd` imports `core`, `ciwatch`, `mergewindow` and `policy`.
*Implication:* the stop must open in `core` or in the command layer, not in `integration`. The adapter of F3.8 fits in `landcmd`.

**F3.10** The inheritance of plan D16 is not built: a search for "inherit" in `go/internal/integration` and `go/cmd/evolve` finds no such code. `LocalCI.Watch` runs the pack when a record is absent (`localci.go:79-93`). The Go home of the CI router is `mergewindow.Parse` and `Rule.Classify` (`go/internal/mergewindow/mergewindow.go:134`, `:351`). `Classify` skips each `.github/` path (`mergewindow.go:359`). The router sends such a path to the Go and landing suites (`.github/workflows/required.yml:85`).
*Implication:* the inheritance needs a query of the suite selection with no skip.

**F3.11** The stage `gates.main_red_stop` defaults to `shadow` (`go/internal/policy/routing_gates.go:138`). The runtime policy has no `gates` key.
*Implication:* a stop at `local` refuses no landing until the operator sets `enforce`. The batch still refuses a red base (F3.6).

**F3.12** The one pack runs `make test-integration` in two tiers, `cover-changed` and `cover-strict` (`l2pack.go:32-33`). The six tiers of the green record of `7e3fd9f188` took 2019.31 s in total. `cover-changed` took 1048.50 s, and `cover-strict` took 914.63 s (F3.4).
*Implication:* one green run of the pack takes about 34 minutes on this host. `verify` must reuse a sound record.

**F3.13** Each caller of `IsCIKey` reaches it through a helper. `closeOnGreen` releases `StopCIKeys` (`main_ci_poll.go:107`). `fixItemOf` tests `StopCIOnly` (`go/internal/core/main_red_stop_open.go:65`). The ship stop gate tests `StopCIOnly` (`go/internal/phases/ship/main_red_stop.go:56`, `:71`, `:132`), and the ship and the batch use `CIKeysStayRed` (`main_red_stop.go:98`, `cmd_integration_stop.go:78`).
*Implication:* `IsCIKey` decides which keys a green GitHub main releases. A floor key in that set leaves the stop on a GitHub signal while the local head is red.

**F3.14** `ParseGoTest` sets `Unnamed` only in three cases (`parse.go:15-35`). They are a panic line, a `FAIL<tab><package>` line with no `--- FAIL` before it, and a `--- FAIL` line with no package line after it. A red `vet`, `build` or `gofmt` tier prints none of these lines, so it gives no key and `Unnamed` false. A stop with no key does not hold (`go/internal/mainstop/mainstop.go:58-60`). The opener still files a fix item for it (`main_red_stop_open.go:48-59`).
*Implication:* the keys of a red record cannot depend on `Unnamed` alone.

**F3.15** The merger watches the floor of the tip (`go/internal/integration/batchpr.go:220`), then fast-forwards (`batchpr.go:232`). `stopMain.FastForward` calls `Admit` before the move (`go/internal/integration/stopgate.go:36-49`). `StopHold.Admit` runs the keys of the stop through `CIKeysStayRed` (`go/internal/selfheal/main_red_hold.go:44-57`, `cmd_integration_stop.go:78`). `Stop.Admit` gives `AdmitFix` only when one key of the stop is green (`mainstop.go:87-98`).
*Implication:* under `enforce`, a stop of unprovable keys refuses each batch, also a batch with `--main-red-fix`.

**F3.16** `evolve integration rerun` reads the head and the policy at the plane, and the record at `--project-root` (`go/cmd/evolve/cmd_integration_rerun.go:39-46`, `:64`, `:70`). The opener writes the stop at the root that it gets (`main_red_stop_open.go:46-51`).
*Implication:* a run from a worktree that is not the plane reads one record directory and writes another stop than the loop reads.

**F3.17** On `2269acae41`, only `evolve wave next` refuses a lane at `local` (`go/cmd/evolve/cmd_wave_next.go:227-236`). The cycle wiring builds the ship phase with no main source (`cmd_cycle.go:603`), because `ship.Config` has no such field (`go/internal/phases/ship/ship.go:25-39`). `refusesLaneAtLocalSource` reads an empty source as not `local` (`go/internal/phases/ship/gitops.go:38-43`), so `validate` passes the lane (`go/internal/phases/ship/native.go:194`). The lane then reaches `push origin` (`go/internal/phases/ship/landing/push.go:95-97`). `evolve boundary run` starts `evolve loop` with no check of the source (`go/cmd/evolve/cmd_boundary.go:248-267`).
*Implication:* at `local`, a lane of `evolve loop` can push GitHub main today.

**F3.18** In `(*Phase).Run`, `validate` runs in `resumeFirst` (`ship.go:148`, `native.go:159-163`), before the stop check (`ship.go:158`). The S3 spec counts five doors of the ship with no source (S3-E2), and each door reaches `validate` (S3 spec, section 5.9).
*Implication:* a refusal in `validate` keeps each lane away from the stop check and from the push.

## 4. A worked example

**Today, 2026-12-01 at 03:52Z.**

1. The runtime policy sets `integration.main_source` to `local` (F3.2).
2. The stop holds two `origin-main-ci` keys at `408b3ad5` (F3.2).
3. The head `7e3fd9f188` has a green record, written by the S1b rerun at 03:06:36Z (F3.4).
4. Nothing joins items 2 and 3. No code at `local` releases the two keys (F3.3). The red record of the head before the rerun opened no stop (F3.6).
5. A6 reads `gh run list` for GitHub main (F3.7).

**After slice S4a (section 10).**

1. `evolve integration verify --project-root runtime` reads the green record of `7e3fd9f188`. The record names the six tiers of the pack, so `verify` runs no tier (D15).
2. The step takes the step lock and reads the source, the head and the record on disk again (D9).
3. The step releases the two CI keys, and `released_by` names `7e3fd9f188` (D11). The fix item `fix-main-red-408b3ad5` is consumed.
4. The loop poll is off at `local`, so a red `origin/main` does not open the keys again (D19).

**A later red head.** Let the head `H` have a red record at `cover-changed`, with `--- FAIL: TestX` in package `P`.

1. The step adds `local-floor.cover-changed` and `P.TestX` to the stop (D6).
2. A lane or a batch can prove `P.TestX` green (I5). The floor key stays until a green record of the head (D11).
3. If the red is a flake, `evolve integration rerun` writes a green record and calls the step (D17). The step releases the floor key, and `P.TestX` after a green run of it at the head (D11, D12).

## 5. Options

The design question: how does the state of the integration main reach the stop, A6, the ship and `ci classify`?

| Option | Summary |
|---|---|
| A. Tier keys only | `verify` opens one floor key for each red tier, as the poll opens one CI key for each failed job. The record does not change. |
| B. Keys in the record, opened by the writer | The record holds the package keys of the red tier. Each writer of a record of the head calls one step that opens or releases the stop. One adapter of `ciwatch.ClassifySource` serves the ship and `ci classify`. A6 reads the record. The poll is off at `local`. |
| C. The ship judges the record | Only the adapter of B is built. The judge of the ship opens the stop when a lane ships (`go/internal/phases/ship/main_red_ci.go:47-97`). |
| D. A local poll | `mainCIPoll` gets local ports: the head in place of `ls-remote`, and the record in place of `gh api`. It opens and releases on its timer. |

Each criterion has a score from 1 (bad) to 5 (good):

- **Fit:** the option meets plan D14 and D15 and the four S4 tests of plan section 8.1.
- **Safety:** the option fails closed, never lands on a red main and calls no GitHub.
- **Precision:** a lane or a batch can prove a key green, and a flake is visible.
- **Reuse:** the option uses the one pack, the one stop and the one classify engine.
- **Cost:** a small change scores high.

| Option | Fit | Safety | Precision | Reuse | Cost | Score |
|---|---|---|---|---|---|---|
| A | 2 | 4 | 1 | 5 | 5 | 17 |
| B | 5 | 5 | 4 | 4 | 3 | 21 |
| C | 2 | 2 | 5 | 5 | 4 | 18 |
| D | 3 | 3 | 2 | 4 | 4 | 16 |

The reasons for each score:

- **A.** Fit is 2: a floor key is not a package key, so `TestMainVerifyRedOpensStopWithPackageKeys` cannot pass. Precision is 1: no lane can prove a floor key, so only a green floor releases it. A green run of the pack took 2019.31 s (F3.12).
- **B.** Cost is 3: a record field, three `core` predicates, a `core` opener, one step, one verb, one adapter and three wirings. Precision is 4: a lane proves a package key, but the floor key of the tier still needs a green floor (D6).
- **C.** Fit is 2: no stop opens before a lane ships. From S3a until S3f, each door of the ship refuses a lane at `local` before any git command (S3-D6, S3-D12, S3-D24). Safety is 2: the judge opens no stop for a key that it cannot prove (`main_red_ci.go:87-92`). A red `vet` tier then opens nothing. Precision is 5: the judge runs each key at main before it opens the stop (`main_red_ci.go:99-104`).
- **D.** Safety is 3: a red head waits up to `gates.main_ci_poll_minutes` (default 10, `routing_gates.go:231`) for its stop, and only while a loop runs. Precision is 2: `OpenMainCIRedStop` takes job names, not package keys (`main_ci_red.go:30-39`).

**Why B wins.** B is the only option with a 5 for fit and a 5 for safety. Each writer of a record of the head opens the stop in the same call, so no window and no timer exist. B also takes the adapter of C: in S3, a lane ship reads the record through it.

## 6. Design

### The flow

```mermaid
flowchart TD
    V["evolve integration verify"] --> R["verdict record of a commit"]
    U["evolve integration rerun"] --> R
    B["local batch: base check, then the landed tip"] --> R
    R --> S["main-state step: take the step lock, read the source, the head and the record on disk"]
    S --> Q{"the source is local"}
    Q -- "no, or unreadable" --> E["step error: exit 2, no change to the stop"]
    Q -- "yes" --> H{"the commit is the head"}
    H -- "no" --> N["no change to the stop"]
    H -- "yes, red" --> O["open the stop: the floor key of the red tier and each package key"]
    O --> F["file the fix item; emit GATE_REPO_MAIN_FLOOR_RED when the stop opens"]
    H -- "yes, green" --> G["release each CI key and each floor key"]
    G --> K["run the package keys at the head, release each green key"]
    P["GitHub poll of the loop"] --> PS{"the main source"}
    PS -- "github" --> PC["open CI keys on red, release CI keys only on green"]
    PS -- "local" --> PN["no poll"]
    PS -- "unreadable or invalid" --> PW["WARN line, no change to the stop"]
    R --> A["A6 and evolve status read the record of the head"]
    R --> L["ship CI source and ci classify read it through localRuns"]
```

### The verdict record

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | When a tier is red, `LocalCI.run` parses the captured output with `baseattr.ParseGoTest` before `keepOutput` cuts it. `run` clears `Keys` together with `Red` at its start. | F3.4, F3.5. `RerunRecord` passes the old record into `run` (`localci.go:111-114`), and `run` clears only `Schema`, `Profile`, `Verdict` and `Red` (`localci.go:143`). | A parse of the stored 4096 bytes: the cut loses lines. A parse in each reader: one rule in many homes. Keys kept on a rerun: a green record then holds the keys of the old red. |
| D2 | The record gets one field, `keys`: the package keys that `ParseGoTest` finds in the output of the red tier. | F3.4 | A field `unnamed`: the floor key of D6 is always in the stop, so no decision reads it. A second file for each run: two files for one result. |
| D3 | The schema stays `evolve.local-ci/1`. A record with no `keys` field has no package keys, so its stop holds only the floor key of its red tier (D6). | The field is additive. The red S1 record of `7e3fd9f188` had no `keys` (F3.4). | A schema `evolve.local-ci/2`: `Read` then refuses each S1 record (`localci.go:129-140`). |

### The stop

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D4 | `core` adds the key package `local-floor` as `FloorPackage`, and `IsFloorKey`. `IsCIKey` and `StopCIKeys` do not change. They stay the set of `origin-main-ci` keys, which the GitHub poll can release. | F3.3, F3.13 | `IsCIKey` true for both packages (round 1): `closeOnGreen` then releases a floor key on a green GitHub main (`main_ci_poll.go:107`). A new branch in each caller: five call sites (F3.13). |
| D31 | `core` adds `IsUnprovableKey`, `StopUnprovableKeys` and `StopUnprovableOnly`. `CIKeysStayRed` becomes `UnprovableKeysStayRed`: no key run gets an unprovable key, and each stays red. `admitsCIFixLane` and `heldCIFixItem` use `StopUnprovableOnly`. | F3.13. A floor key names no Go package, so a key run cannot test it. | `StopCIOnly` true for floor keys: the refusal of `main_red_stop.go:132` and the fix item then name `origin/main` for a floor stop. |
| D5 | The new `core.OpenMainFloorRedStop(projectRoot, rec)` opens the stop from a red record through the opener of today. The step gives it the plane (D33). | F3.9. The opener of today files the fix item (`main_red_stop_open.go:45-60`). | An opener in `integration`: `core` imports `integration`, so the reverse import makes a cycle. |
| D6 | The keys of a red record are the floor key of its red tier and each package key of the record. | F3.4, F3.5, F3.14. A package key adds precision. The floor key keeps the proof of the whole tier. | Package keys only: a red `vet` tier then opens no stop (F3.14). A floor key only for a record with no key: it can miss a red. A tier red at a test and at a coverage limit then releases when the test is green. |
| D7 | When the stop holds a floor key, its fix item names the local floor and `evolve integration rerun`. `fixItemOf` tests for a floor key before `StopCIOnly`. | `fixItemOf` names `origin/main` for each stop that holds CI keys only (`main_red_stop_open.go:62-71`). | A test for floor keys only: a stop of CI keys and a floor key then gets the `origin/main` text. |
| D8 | The open emits the new code `GATE_REPO_MAIN_FLOOR_RED` only when no stop held before. Its fields are `main`, `keys`, `fix_item` and `fix_item_error`. `docs/architecture/signal-codes.md` is generated again in the same change. | `main_ci_red.go:21-23` registers the GitHub code, and `main_ci_poll.go:84-93` emits it only on an open. `go/internal/repocontract/datafiles.go:158` runs the check of the generated file. | `GATE_REPO_MAIN_CI_RED`: its text names `origin/main`. |

`inboxfile.Mint` skips an id that is already in the inbox (`go/internal/inboxfile/inboxfile.go:63-66`). So the live item `fix-main-red-408b3ad5` keeps its GitHub text when a floor key joins its stop. The exit of S4a consumes that item.

### The main-state step

The step is one function in `go/cmd/evolve`. Each writer of a verdict record calls it after the write.

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D9 | The step takes the commit of the record that its writer wrote. It holds the step lock, `.evolve/main-state.lock`, through `flock.WithPathLock`. Under the lock it reads `integration.main_source`, the head and the record of the head on disk. It acts only on that state. | I4. `verify`, `rerun` and the batch can write records of one commit at the same time, and a flake gives them different verdicts. | The copy of the caller: a late green step then releases the stop while the record on disk is red. The stop flock: the key run of D12 then holds it for minutes, and the opener takes it again (`go/internal/mainstop/record.go:39-58`). |
| D10 | On a red record of the head, the step opens the stop (D5, D6). | plan D14 | none |
| D11 | On a green record of the head, the step releases each unprovable key (`StopUnprovableKeys`). `released_by` names the head. | F3.2, F3.3; spec section 6 | Keep the CI keys until a release: the stop then holds for the full gap between releases. |
| D12 | On a green record of the head, the step runs the package keys at the head. It releases each green key in the same call as D11. | I5. `StopHold.Admit` runs keys in the same way (`main_red_hold.go:44-57`). | Release each package key on a green floor: the pack runs no `acs/` test (`go/Makefile:137`), so that proof is not complete. |
| D13 | The run of D12 uses `integrationEnv.KeyRun` through `core.UnprovableKeysStayRed`, as the batch does. A run error releases no package key. | I2; `cmd_integration_stop.go:72-82` | A release on a run error: a key then leaves with no proof. |
| D32 | Each step error makes its writer exit 2, also when the verdict is green. A source that is not `local` is a step error. A commit that is not the head changes nothing. | I2. The errors are the policy, git, the stop write, the fix item and the consume. | A WARN line only: a green verify then exits 0 while the stop holds. |

### The writers

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D14 | `evolve integration verify [--tip SHA] [--project-root P]` runs the one pack on the tip through `LocalCI.Watch`, then calls the step. | plan section 6.1; spec section 6 | A `--profile` flag: only one pack exists. The tier table of plan D11 adds profiles. |
| D15 | The default tip is the head. `LocalCI.Watch` reuses a sound record only when it matches the pack. A green record names the tiers of the pack in order, and a red record names a prefix of them. Any other record reads as absent, and the pack runs. | F3.12. Plan D11 changes the tiers, and a record of an older pack must not release the stop. | A run on each call: about 34 minutes for each green head (F3.12). A reuse of each sound record: a green record of an older pack then counts. |
| D16 | `verify` exits 0 on green, and 1 on red or at `github`. It exits 2 on a git, IO, policy or step error, or a root that is not the plane. It exits 10 on usage. | The exit codes of `rerun` in S1b; D32; D33 | none |
| D17 | `evolve integration rerun` calls the step after its run, and after it reads a green record with no run. A step error makes it exit 2. | The S1b incident: a flake held main red. | A release only through `verify`: the operator then runs two verbs for one flake. |
| D33 | `verify`, `rerun` and the step use the plane for the records, the stop, the inbox and the policy. When `--project-root` is not the plane, the verb exits 2 before a tier runs. Its message names `--project-root <plane>`. | F3.16 | The stop at `--project-root`: a `verify` from `console` then runs the pack again and opens a stop that no loop reads. |
| D18 | At `local`, the batch calls the step after `MainCI.Watch` of the base and after the fast-forward. | F3.6 | A stop from the verbs only: a red base of a batch then files no fix item. |
| D34 | At `local`, the key run of the batch `StopHold` proves each unprovable key green when the record of the batch tip is green. With no sound record of the tip, each unprovable key stays red. | F3.15. The floor of the tip runs before `Admit`, and the tip becomes the head at the fast-forward. | Unprovable keys red until the step: under `enforce`, a real red head then never moves, and only a flaky rerun releases it. |

At `github`, `verify` and `rerun` refuse. They name GitHub CI, as `rerun` does in S1b.

### The readers

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D19 | `newLoopMainCIPoll` reads the main source with `mainSourceOf(projectRoot)`, the hub reader of each other reader (`go/cmd/evolve/cmd_integration_local.go:24-30`). It does not read the policy of the loop root (`main_ci_poll.go:38-44`). At `local`, `newLoopMainCIPoll` returns nil, so the tick calls no `git ls-remote` and no `gh`. | `tick` returns at once on a nil poll (`main_ci_poll.go:62`); plan D14. A unit worktree holds a tracked policy with no key, and an absent file or an empty key reads as `github` (`go/internal/policy/core.go:111-115`, `go/internal/policy/integration_main_source.go:19-22`). From S3a, `mainSourceOf` calls `mainsource.Resolve` (S3-D1). | A poll of the local head: the writers already call the step (option D). A poll on at `local` until S4b: while the GitHub run of `origin/main` is red, each tick opens the released CI keys again (F3.3). The policy of the loop root: a loop with `--project-root <unit>` then reads `github` and polls GitHub on a hub at `local`. |
| D20 | If `mainSourceOf(projectRoot)` returns an error, the poll reads no GitHub state and changes no stop. An unreadable policy and an invalid value give such an error, and from S3a so does a detached plane (S3-D3). The head port of the poll returns that error, so each tick takes the path of an unknown state (`main_ci_poll.go:68-72`). | I2. An unknown source is an unknown state, as a git or `gh` error is today. | The poll stays on (round 1): a green GitHub main then releases keys at a source that can be `local`. The poll opens and never releases: it opens GitHub keys at a source that can be `local`, against G1. |
| D21 | One adapter in `landcmd`, `localRuns`, implements `ciwatch.ClassifySource` from verdict records and the hub git. | F3.8, F3.9 | A second classify engine: two homes of the rules of `classify.go:55-63`. |
| D22 | At `local`, the ship CI source is `localRuns.LatestRunOn`. `cmd_cycle.go:603` selects the source by `integration.main_source`. The judge runs its keys through `core.UnprovableKeysStayRed`, so it holds a floor row with no run. | F3.1; the plan order. With no hold, a lane goes on at a red record of main when no stop holds (`main_red_ci.go:84-91`). | The GitHub source at `local`: a local commit has no GitHub run (`main_red_ci.go:62-68`). An open in the ship CI source: a reader then writes, and the judge still returns no stop. |
| D23 | At `local`, `evolve ci classify sha:H` uses `localRuns`. The targets `run:N` and `pr:N` and a bare run id still read GitHub. | The fix path of a red release PR (spec section 7) | Each target local: the release PR has no verdict record. |
| D24 | At `local`, `statusMainCI` reads the record of the head. A6 and `evolve status` read it with no other change. | F3.7: `mainCIFrom(statusMainCI)` feeds A6. | A second reader in `wavehealth`: two homes of the main state. |
| D25 | A6 keeps its result values. A head with no record gives FIX-LOCAL and the action `evolve integration verify`. | plan D15 | none |
| D26 | A6 at `local` has no row for a live run. | `LocalCI` writes a record only when the run ends (`localci.go:156-157`). | A marker file for a live run: a killed run leaves it behind. |

`localRuns` maps a verdict record to a `ciwatch.RunStatus` in this way:

| Field or method | At `local` |
|---|---|
| `Status`, `Conclusion` | `completed`, and `success` or `failure` from the verdict |
| `RunID` | `FinishedAt` of the record in Unix seconds. It is not 0, so `ClassifyTarget` finds a run (`classify.go:134-135`). |
| `RunURL`, `HeadSHA`, `CreatedAt` | the path of the record, its commit, and `FinishedAt` |
| `FailingTests` | one row for each package key, with the red tier in `Jobs`. One row for the floor key: the package `local-floor`, and the tier as `Test` and as `Step`. |
| `Resolve(sha:H)` | `BaseSHA` is the first parent of H. `Files` comes from `git diff --name-only` of the parent and H. |
| `LatestRunOn(sha)` | the record of `sha`; with no record, a `RunStatus` with no run |
| `MainRunsBefore(t, n)` | the records of up to `n` first-parent ancestors of the head that finished before `t` |
| `RerunFailed` | `LocalCI.RerunRecord` on the target through the one pack, with `Attempt` one higher |

The four labels and the rules do not change. A floor row has a package and a test, so the ship judge takes it as a key (`main_red_ci.go:43-45`). `UnprovableKeysStayRed` keeps it red with no run, and the judge holds it (D22).

### The inheritance of plan D16

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D27 | A commit with one parent inherits the sound record of the parent when the router selects no Go and no landing suite. | plan D16; F3.10 | A local list of safe paths: a second home of the router. |
| D28 | `mergewindow.Rule` gets one method that reports the suite selection of a list of paths, with no `.github/` skip. | F3.10 | `Rule.Classify`: it skips `.github/` paths (`mergewindow.go:359`). |
| D29 | The inherited record names the parent in `inherited_from`, and copies the verdict, the keys and the tiers of the parent. | `sound` needs one tier or more (`localci.go:139`). | A walk of the parents at each read: each reader then needs the walk. |
| D30 | A merge commit, an empty diff or an unreadable `required.yml` inherits nothing, and the pack runs. | I2; `required.yml:67` routes an empty diff to each suite. | none |

## 7. Safety invariants

| Id | Invariant | How the design holds it | Test |
|---|---|---|---|
| I1 | No push between releases | S4 adds no `git push` and no `gh` write. From S3a, a lane class at `local` refuses with `ErrLanesNeedSliceS3` in `validate` on each door of the ship (F3.17, S3-D6, S3-D12). `evolve cycle run` and `evolve loop` refuse at `local` before any phase (S3-D24). At `local`, the path of the main state calls no `gh` and no `origin`. The `gh` reads that stay are `ci classify run:N` and `pr:N`, for the release PR. | T1, T9, T11, T12, T15, T26; S3-T2, S3-T21, S3-T22, S3-T23 |
| I2 | Fail closed on a policy or git error | An unreadable policy or an invalid `integration.main_source` makes `verify` and `rerun` exit 2, with no change to the stop. A git error and each step error have the same result (D32). A `KeyRun` error releases no package key. The poll changes no stop (D20). | T7, T8, T11, T25 |
| I3 | Never land on a red main | The batch at `local` refuses a red base (`mainci.go:35-51`), and from S4b it also opens the stop. `--main-red-fix` lands one unit, and the stop judges it (`main_red_hold.go:44-57`). From S4c, a lane ship holds a floor row (D22). | T9, T12 |
| I4 | A stop opens only from the head | The step acts only on the record of the head on disk, under the step lock (D9). | T6, T22 |
| I5 | A key leaves the stop only with proof at the head | A package key needs a green run at the head (D12). An unprovable key needs a green record of the head (D11), or of the batch tip that becomes the head (D34). | T4, T5, T23 |
| I6 | No GitHub state releases a local key | `IsCIKey` stays `origin-main-ci` (D4). The poll releases only `StopCIKeys`, and it is off at `local` (D19, D20). A floor key leaves only through D11 or D34. | T11, T19, T20, T27 |

The batch reads the head with `LocalMain.Head`, as the step does. So a git error that stops the step also stops each landing.

## 8. Changes to the spec of record

The build slices change spec section 6 in these ways.

| Spec section 6 today | S4 design | Reason |
|---|---|---|
| `verify` takes `--profile P`, and the default is `boundary`. | No `--profile`. `verify` runs the one pack, with the profile `batch` (D14). | One pack exists. Plan D11 adds the profiles. |
| The verdict record "lists the red packages and tests". | D1 to D3 build it. | The S1 record names tiers only (F3.4). |
| The keys of the stop "are the red packages and tests of the record". | The keys are the floor key of the red tier and each package key (D6). | A red `vet` tier names no package (F3.14). |
| "The boundary steps run it when the head has no record." | Not in S4. | `evolve wave next` refuses at `local` until S3 (plan D23). |
| "The release code of today" releases the stop. | D11 to D13 and D34 name the release. | Only the GitHub poll releases a CI key today (F3.3). |
| A6 has the row "a run that is live". | No such row (D26). | No file marks a live run. |
| `ci classify`: "green on the rerun gives `flake-evidence`, red on the base record gives `pre-existing`, else `real`". | The rules of `classify.go:55-63` decide. `localRuns` gives only the facts (D21). | One home of the rules. The default label is `unknown`, and `real` needs a touched package. |
| The loop CI gate (`cmd_loop_wavesync.go:33-35`) and `evolve sync-main` read the record. | Not in S4. | Both belong to the wave-boundary sync, readers 8 and 15 of spec section 3, in slice S3. |

## 9. Red-first acceptance tests

Each test must fail on `2269acae41` and pass after its build slice. Each test that runs a verb uses a temp hub with no `origin` remote, the policy `local` and a fake pack. The `gh` port is a fake that counts its calls. T1, T7, T10 and T11 also put a `gh` shim and a `git` shim on PATH, so they do not run in parallel. The `gh` shim fails each call. The `git` shim fails `push`, `fetch` and `ls-remote`, and passes each other call to git.

| Id | Test | Slice | It proves | Red on `2269acae41` because |
|---|---|---|---|---|
| T1 | `TestMainVerifyRedOpensStopWithPackageKeys` | S4a | The fake red tier prints `--- FAIL: TestX` and `FAIL<tab>p`. `verify` exits 1, and the stop holds `p.TestX` and the floor key at the head. The fix item is in the inbox. The `gh` fake has 0 calls, and no shim fails. | `verify` is absent, and the record has no keys (`localci.go:32-40`). |
| T2 | `TestLocalCIRecordKeepsKeysThatTheStoredOutputCuts` | S4a | The red tier prints `--- FAIL: TestNNN (0.00s)` for NNN from 100 to 299, and `FAIL<tab>p`. These 200 lines are 26 bytes each, 5200 bytes in total. `rec.Keys` holds the 200 keys, and the stored output misses some of them. | The record has no `keys` field. |
| T3 | `TestMainVerifyRedVetTierOpensStopWithFloorKey` | S4a | A red `vet` tier with no test line opens `local-floor.vet`. A lane proof does not release it. `core.IsCIKey` is false and `core.IsUnprovableKey` is true for it. | `local-floor` is absent. |
| T4 | `TestMainVerifyGreenHeadReleasesOriginCIKeys` | S4a | A stop with two `origin-main-ci` keys and a green record of the head: the stop is released, and `released_by` names the head. The fix item is consumed. | No code at `local` releases a CI key (F3.3). |
| T5 | `TestMainVerifyGreenHeadReleasesOnlyKeysGreenAtHead` | S4a | The stop holds `p.A` and `p.B`, and the fake `KeyRun` reports `p.B` red. `p.A` is released, and `p.B` stays. | The step is absent. |
| T6 | `TestMainVerifyOfANonHeadTipLeavesTheStop` | S4a | A red record of a side tip writes the record and leaves the stop as it was. | `verify` is absent. |
| T7 | `TestMainVerifyRefusesAtGitHubAndOnAnUnreadablePolicyAndAwayFromThePlane` | S4a | At `github`, the exit is 1. With a broken policy, the exit is 2. With a `--project-root` that is not the plane, the exit is 2 and no tier runs. In each case, the stop file stays byte equal. | `verify` is absent. |
| T8 | `TestMainStateStepReleasesNoPackageKeyOnAKeyRunError` | S4a | A `KeyRun` error releases the CI and floor keys and keeps each package key. | The step is absent. |
| T9 | TestLocalBatchRedBaseOpensTheStop | S4b | A red base record opens the stop, the batch exits 1, and the `gh` fake has 0 calls. | `MainCI` at `local` has no stop wrapper (F3.6). |
| T10 | `TestIntegrationRerunGreenReleasesTheStop` | S4a | A green rerun of the head releases the floor key that its red record opened. The green record has no `keys`. | `rerun` calls no step in S1b, and `run` clears no keys. |
| T11 | `TestMainCIPollIsOffAtLocalSource` | S4a | At `local`, `newLoopMainCIPoll` gives nil, and the signal loop runs no `ls-remote origin` and no `gh`. With an invalid `main_source`, the tick calls no shim, the stop stays byte equal, and the WARN line of an unknown state is written. | `main_ci_poll.go:49` runs `ls-remote` at each source. |
| T12 | TestShipMainRedSourceReadsTheVerdictRecordAtLocal | S4c | At `local`, a lane ship reads the record of `main` and calls no `gh`. A red record at `vet` with no stop opens `local-floor.vet` at the ship. | `cmd_cycle.go:603` wires the GitHub source. |
| T13 | TestCIClassifyShaAtLocalReadsVerdictRecords | S4c | A key red in the parent record gives `pre-existing`. A green `--rerun` of an untouched key gives `flake-evidence`. The `gh` fake has 0 calls. | `cmd_ci.go:95` builds the GitHub source. |
| T14 | TestCIClassifyPRTargetAtLocalStillReadsGitHub | S4c | `pr:N` at `local` calls `gh`, for the release PR. | This test pins D23 against a change that sends each target to `localRuns`. |
| T15 | TestCheckinA6ReadsLocalVerdictAtLocalSource | S4d | A6 reads green, red and absent records, and the `gh` fake has 0 calls. Absent gives FIX-LOCAL with `evolve integration verify`. | `ghfetcher.go:41` runs `gh run list`. |
| T16 | TestDocsOnlyCommitInheritsParentGoVerdict | S4e | A commit with only `docs/research/` paths gets the record of its parent with `inherited_from`. A commit under `knowledge-base/` runs the pack. | Plan D16 is not built (F3.10). |
| T17 | TestRuleSuiteSelectionCountsGitHubPaths | S4e | A `.github/` path selects the Go suite, as `required.yml:85` does. | `Rule.Classify` skips such a path (`mergewindow.go:359`). |
| T18 | TestMergeCommitInheritsNoVerdict | S4e | A commit with two parents runs the pack. | Plan D16 is not built. |
| T19 | `TestMainCIPollGreenReleasesNoFloorKey` | S4a | A stop of `origin-main-ci.X` and `local-floor.vet`, and a green poll: the poll releases only `X`. The stop still holds, and the fix item stays in the inbox. | It does not build, because `core.FloorPackage` is absent. It fails on the round-1 D4, where `IsCIKey` is true for `local-floor`. |
| T20 | `TestUnprovableKeysStayRedRunsNoFloorKey` | S4a | The keys `p.A`, `local-floor.vet` and `origin-main-ci.X` go into the wrapper. The run gets only `p.A`, and the result holds the two other keys. | `CIKeysStayRed` gives `local-floor.vet` to the run (`main_ci_red.go:75`). |
| T21 | `TestMainVerifyOfAnS1RecordWithNoKeysOpensTheFloorKey` | S4a | A red record in the S1 shape (no `keys`, `red: ["cover-changed"]`, two tiers) opens `local-floor.cover-changed`, and no tier runs. | `verify` is absent. |
| T22 | `TestMainStateStepActsOnTheRecordOnDisk` | S4a | The record on disk is red, and the copy of the caller is green. No key is released, and the stop gets the floor key. | The step is absent. |
| T23 | TestLocalBatchUnderEnforceAdmitsAFixFromTheGreenTipRecord | S4b | A stop of `local-floor.vet` under `enforce`, and a `--main-red-fix` batch with a green tip record: `Admit` gives `AdmitFix`, and `released_by` names the tip. With no record of the tip, the batch is refused. | `CIKeysStayRed` keeps each unprovable key red (`main_ci_red.go:73-83`). |
| T24 | `TestLocalCIWatchRunsThePackWhenTheRecordNamesOtherTiers` | S4a | A green record with five of the six tiers is not reused, and `Watch` runs the pack. | `Watch` reuses each sound record (`localci.go:83-92`). |
| T25 | `TestMainVerifyExitsTwoOnAStepErrorWithAGreenRecord` | S4a | A green record and a stop that cannot be written: `verify` exits 2. | `verify` is absent. |
| T26 | TestLaneThatCarriesTheFloorFixItemAtLocalRefusesWithNoPush | S4a | A temp hub with the plane policy `local` and a bare `origin`. The stop holds `local-floor.vet`, and the triage decision of the lane carries its fix item (`main_red_stop.go:55-61`). The test builds the phase as the cycle wiring does, with `ship.New(ship.Config{...})` and no source, and it runs a `cycle` ship. The run refuses with `ErrLanesNeedSliceS3`. The refs of `origin` and `refs/heads/main` of the plane stay, and the spy runner of the ship records no `commit`, `push` or `fetch`. A second case writes the stop as the release of D11 leaves it, with `released_by` set, and the lane still refuses. | It does not build, because `core.FloorPackage` is absent. With no S3a, the phase has no source, `validate` passes the lane, and the lane reaches the stop check and the push (F3.17, F3.18). |
| T27 | The new row `loop poll` of `TestEveryMainSourceReaderRunFromAUnitWorktreeTakesTheLocalSourceOfTheHub` | S4a | From a unit worktree with a `github` policy, the policy `{}` or no policy, under a hub at `local`, `newLoopMainCIPoll` of the unit gives nil. The other rows of the S1 test stay (`go/cmd/evolve/cmd_mainsource_readers_test.go:32-75`). | `newLoopMainCIPoll` reads the policy of the unit (`main_ci_poll.go:38-44`), and it always returns a poll. |

T1, T11, T15 and T16 carry the names of plan section 8.1. T14 passes before its slice, because `ci classify` reads GitHub for each target today. It stays as a pin test, and it is not a red-first test. T19 is red on `2269acae41` only because it does not build. Its real target is the round-1 D4, and it pins I6.

T26 is the guard of the order of section 10, and it fails on each base where the push door of F3.17 is open. It needs `core.FloorPackage` of S4a and the resolve of S3a in `validate` (S3-D6). It does not copy S3-T2, which checks each door of the S3 spec, section 5.9. T26 checks the door of the cycle wiring under a floor stop, with the wider `admitsCIFixLane` of D31 and after the release of D11. T27 adds one row to an S1 test, so that row is its only red part on `2269acae41`.

## 10. Build slices

Each slice is one unit: one branch and one record for the local landing. S4a starts from the commit that lands S3a, and S3a starts from S1b (`2269acae41`).

| Slice | Content | Decisions | Tests |
|---|---|---|---|
| S4a | The keys of the record, the floor key, its predicates and the opener in `core`. The step, `verify`, the step in `rerun`, and the poll off at `local`. | D1 to D17, D19, D20, D32, D33 | T1 to T8, T10, T11, T19 to T22, T24, T25, T27 |
| S4b (built, 2026-12-02) | The step in the batch, and the proof of unprovable keys from the tip record | D18, D34 | T9, T23 |
| S4c (built, 2026-12-02) | `localRuns`, the ship CI source and `ci classify` at `local` | D21 to D23 | T12 to T14 |
| S4d (built, 2026-12-02) | `statusMainCI` and A6 at `local` | D24 to D26 | T15 |
| S4e | The inheritance of plan D16 | D27 to D30 | T16 to T18 |

**The protected edit.** S4a carries D31 and T26. The operator approved the edit of `go/internal/phases/ship/main_red_stop.go` on 2026-12-02 (items 5 and 6 below). The ship and the batch call `UnprovableKeysStayRed`, and `CIKeysStayRed` is removed, so each key run leaves a floor key red.

**The S4c edit.** The operator approved the edit of `go/internal/phases/ship/main_red_ci.go` on 2026-12-02. `mainCI.reproduced` now runs its keys through `core.UnprovableKeysStayRed`, so the judge holds a floor row and runs no test for it (D22). `go/internal/guards/integrity_surface.go` is not changed.

**The order.** The console decided this order on 2026-12-01: S3a, then S4a, then S3b, the lane landing (S3 spec, section 9). S3a builds the resolver, the source in each door, the censuses and the refusal of a cycle, and it lands no lane. S4a needs S3a, because S4a widens `admitsCIFixLane` to floor stops (D31) and releases the live stop of F3.2. Before S3a, both let a lane at `local` pass the stop and push (F3.17). With S3a in the base, `validate` refuses the lane before the stop check (F3.18, S3-D6, S3-D12), and T26 pins it.

S4a carries the slice test, and it turns the poll off at `local`. S4b follows, because the batch is the main writer of records at `local`. S3f needs S4a to S4d. A lane ship reads the stop and the CI source (S4a to S4c). The check-in A6 before `wave next` reads the record of the head (S4d, R-S4.6 of [local-first-s3](local-first-s3.md)). S4e does not block S3.

### The first slice in detail

S4a changes these files and no others:

1. `go/internal/integration/localci.go`: `Keys`, its parse and clear in `run`, and the pack match in `Watch` (D1 to D3, D15).
2. `go/internal/core/main_floor_red.go` (new): `FloorPackage`, `IsFloorKey`, `OpenMainFloorRedStop`, its incident and the code `GATE_REPO_MAIN_FLOOR_RED` (D4 to D6, D8).
3. `go/internal/core/main_ci_red.go`: `IsUnprovableKey`, `StopUnprovableKeys`, `StopUnprovableOnly` and `UnprovableKeysStayRed`. `IsCIKey` does not change (D4, D31).
4. `go/internal/core/main_red_stop_open.go`: the text of the fix item for floor keys (D7).
5. `go/internal/phases/ship/main_red_stop.go`: `StopUnprovableOnly` at lines 56 and 71, and the new name at line 98 (D31).
6. `go/cmd/evolve/cmd_integration_stop.go`: the new name at line 78 (D31).
7. `go/cmd/evolve/cmd_integration_mainstate.go` (new): the step (D9 to D13, D32).
8. `go/cmd/evolve/cmd_integration_verify.go` (new) and `cmd_integration.go`: the verb and its usage (D14 to D16, D33).
9. `go/cmd/evolve/cmd_integration_rerun.go`: the call of the step and the check of the plane (D17, D33).
10. `go/cmd/evolve/main_ci_poll.go`: `newLoopMainCIPoll` reads `mainSourceOf(projectRoot)`, and it returns nil at `local` (D19, D20).
11. The tests of S4a, in the test file of each changed file. T26 is a test of `go/internal/phases/ship`. T27 is a row of `go/cmd/evolve/cmd_mainsource_readers_test.go`.
12. The documents: spec section 6, `docs/reference/evolve-commands.md`, and the package notes of `cmd-evolve`, `internal-core`, `internal-integration` and `internal-phases-ship`.
13. `docs/architecture/signal-codes.md`, generated with `evolve signals codes generate` (D8).

`docs/reference/evolve-commands.md` is hand-written (its line 3), so no generator runs for the new verb. `integration` gets one new import, `baseattr`. `go list` shows that the internal imports of `baseattr` are only `gitexec`, `lanebudget` and `sysexec`, so no cycle forms.

**Exit of S4a on the hub.** Run `evolve integration verify --project-root runtime`. It reads the green record of `7e3fd9f188` and runs no tier. The step releases the stop of `408b3ad5`, `released_by` names `7e3fd9f188`, and `fix-main-red-408b3ad5` is consumed. If the head has moved and has no record, `verify` runs the pack first (about 34 minutes, F3.12).

## 11. Risks

| Risk | Control |
|---|---|
| A flake opens a stop and files a fix item. | A green `evolve integration rerun` releases the stop and consumes the item (D11, D12, D17). |
| The 64 KiB capture drops an early `FAIL` line. | The record then has no package key for that test. The floor key holds until a green floor (D6). |
| A green run of the pack costs 2019.31 s (F3.12). | `verify` reuses a sound record that matches the pack (D15). A green landing writes the record of its tip, so the new head needs no second run. The double run of `make test-integration` belongs to the tier table of plan D11. |
| The run of the keys in D12 competes with the lanes for CPU. | The run covers only the keys of the stop, as the batch run does today. |
| A floor key leaves the stop on a GitHub signal. | `IsCIKey` stays `origin-main-ci` (D4). The poll releases only `StopCIKeys`, and it is off at `local` (D19, D20). T19 and T11 pin it. |
| Two writers of one commit race. | The step reads the record on disk again under the step lock (D9, T22). |
| Under `enforce`, unprovable keys refuse each batch. | The batch proves them from the green record of its tip (D34, T23). Q2 waits for S4b. |
| A wider `admitsCIFixLane` lets a lane pass a floor stop. | The lane must carry the fix item, as for a stop of CI keys (`main_red_stop.go:55-61`). No lane can prove an unprovable key, so this is the one path for a lane fix. At `local`, no lane reaches the stop check before S3f: from S3a, `validate` refuses a lane class before the stop check (F3.18, S3-D6, S3-D12). T26 pins it. |

## 12. Open questions

**Q1. Must `verify` rerun a red tier one time before it opens the stop?** S1b rejected an automatic rerun of a red base in the batch, because it hides the flake (S1b incident, approach 2). Recommendation: no. The operator sees the flake and runs `evolve integration rerun`.

**Q2. When does the operator set `gates.main_red_stop` to `enforce` at `local`?** The default is `shadow` (F3.11). Recommendation: keep `shadow` until S3 and S4b (D34) are built, then follow the shadow rule of T2b (plan D22).

## 13. Limits

- S4 runs no `boundary` profile and no `release` profile. It runs the one pack only.
- A red test whose `FAIL` line is older than the last 64 KiB of output gives no package key. The floor key holds for it.
- A floor key holds until a green record of the head, also when a lane proves each package key green.
- The stop does not record the source of a key. So a green floor releases a package key only after a run of the key at the head.
- The verdict record is a JSON file that each process of the plane can write, as in S1. The design trusts it as it trusts the stop file.
- A test can prove that the path of the main state calls no GitHub. It cannot prove that the one pack finds each red that GitHub CI finds. The release PR checks that (spec section 7).
- No tier runs a Go test on Linux (plan D13).

## 14. Round-1 review

The round-1 review gave 1 HIGH, 9 MEDIUM and 4 LOW findings. This file fixes each of them. Two fixes take another form than the review proposed, and the table gives the reason.

| Finding | Result | Where |
|---|---|---|
| HIGH: `IsCIKey` true for `local-floor` lets a green GitHub main release a floor key. | Fixed. The two key sets stay apart, and the poll is off at `local` in S4a. | D4, D31, D19, D20, I6, T19, T20, T11 |
| MEDIUM: D11 releases the CI keys in S4a, but the poll stays on until S4b. | Fixed. D19, D20 and T11 move to S4a. | section 10 |
| MEDIUM: "unnamed" has no definition in code. | Fixed. Each red record adds the floor key of its red tier, and the record stores no `unnamed`. | D2, D3, D6, T21 |
| MEDIUM: a rerun keeps the stale keys. | Fixed. `run` clears `Keys` with `Red`. | D1, T10 |
| MEDIUM: `signal-codes.md` is not in the file list. | Fixed. `docs/reference/evolve-commands.md` has no generator. | D8, section 10 |
| MEDIUM: T2 passes without D1. | Fixed. The failure lines alone exceed 4096 bytes. | T2 |
| MEDIUM: the step acts on the copy of the caller. | Fixed in another form: a step lock, not the stop flock. D9 gives the reason. | D9, T22 |
| MEDIUM: under `enforce`, a stop of unprovable keys refuses each batch. | Fixed in S4b. | D34, T23, Q2 |
| MEDIUM: D20 keeps the poll on when the policy is unreadable. | Fixed. The poll uses its path of an unknown state and adds no new code. | D20, T11 |
| MEDIUM: the ship judge leaves a floor row out. | Fixed in another form: the judge holds a floor row, and the ship CI source writes nothing. D22 gives the reason. | D22, T12 |
| LOW: the root of the stop. | Fixed. | D33, T7, section 10 |
| LOW: D7 and D8 gaps, and the exit on a step error. | Fixed. The live fix item keeps its text (section 6). | D7, D8, D32, T25 |
| LOW: a reused record has no pack identity. | Fixed. The integrity of the JSON file is a limit (section 13). | D15, T24 |
| LOW: the harness cannot see each `git` call, and some lines are S1 lines. | Fixed. | section 9, header |

## 15. Round-2 review

The round-2 review gave 1 CRITICAL, 1 HIGH, 2 MEDIUM and 2 LOW findings. Round 3 fixes the CRITICAL and the HIGH finding only. The two MEDIUM and the two LOW findings are not yet fixed.

| Finding | Result | Where |
|---|---|---|
| CRITICAL: the cycle construction of the ship has no main source, so a lane at `local` can push GitHub main. The wider `admitsCIFixLane` and the release of the live stop make this worse. | Fixed by order, not by a copy of S3a. S4a lands after S3a, which resolves the source in `validate` on each door and refuses the cycle start at `local` (S3-D6, S3-D12, S3-D24). S3a proves it with S3-T2, S3-T21, S3-T22 and S3-T23. T26 fails while the push door is open. | header, F3.17, F3.18, option C, I1, T26, section 10, section 11 |
| HIGH: the poll reads the policy of the loop root, so a unit worktree reads an empty key as `github`. | Fixed. The poll reads `mainSourceOf(projectRoot)`, and an error of that reader takes the path of D20. The readers table test gets the row `loop poll`. | D19, D20, I6, T27, section 10 |
