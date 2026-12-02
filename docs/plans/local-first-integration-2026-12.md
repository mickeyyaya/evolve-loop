# Plan: land and verify each change on a local main, and push to GitHub only at an official release

- **Status:** proposed, 2026-12-01. The operator decided the direction on 2026-11-30. This plan proposes the design.
- **Decision:** [ADR-0177](../architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md). **Design:** [local-first-integration](../architecture/local-first-integration.md). **Research:** no separate dossier. Section 2 holds the evidence, and each fact names its command or its file.
- **Earlier work:** [wave-integration-2026-10](wave-integration-2026-10.md) (the train engine), [wave-operations](../operations/wave-operations.md) (the batch rules) and the 10x throughput plan `docs/plans/pipeline-throughput-10x-2026-11.md` (PR #1967, not yet on `main`).

**Terms used throughout:**

- **Integration main:** the ref that holds the landed and verified state. At `local`, it is `refs/heads/main` of the hub store `.repo.git`.
- **GitHub main:** `refs/heads/main` on `github.com/mickeyyaya/evolve-loop`. At `local`, it moves only at an official release.
- **Main source:** the policy key `integration.main_source`. The value `github` keeps the path of today. The value `local` selects the local adapters.
- **Local landing:** the train at `local`. It composes, verifies on the local floor, then fast-forwards the integration main.
- **Local floor:** the one table of local commands that replaces GitHub CI for a landing.
- **Verdict record:** the result of one local floor run on one commit, in `.evolve/local-ci/<sha>.json`.
- **Release PR:** the one GitHub PR that carries a release candidate through GitHub CI.

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Verification](#8-verification)
9. [Risks](#9-risks)
10. [Open questions](#10-open-questions)

## 1. Request

The operator asked on 2026-11-30: "Why do we keep sync on the GitHub remote branches? We should only include them when it's official release, otherwise do it locally first, verify locally then push to github". The operator then added: "Only when official release".

This plan turns that decision into a design that a builder can test. It scores four designs, picks one, and gives the decisions, the slices, the red tests and the open questions.

## 2. Facts

Each fact names its command or its file. The commands ran on 2026-11-30 between 17:40Z and 18:00Z (UTC). The host clock is UTC+8, so the local date was 2026-12-01.

**F2.1** Main CI run 46452474337 on `8c239d5e60` started at 15:37:34Z. The macOS job was cancelled twice with no steps after about 15 minutes: try 1 from 15:38:14Z to 15:53:18Z, try 3 from 17:13:34Z to 17:28:36Z. Try 2 failed on the step "package wall ratchet (hard fail on speed-adjusted CPU and the go test timeout)", from 16:31:34Z to 17:02:08Z. Try 4 was still in progress at 17:40:18Z. Source: `gh run view 46452474337 --attempt N --json jobs`.
*Implication:* the queue of one GitHub runner set the time of the landing path for more than two hours.

**F2.2** The two ubuntu build and test jobs passed in try 1. The Go 1.23 job took 15:38:18Z to 15:59:14Z, and the Go 1.27 job took 15:38:17Z to 16:05:11Z.
*Implication:* each GitHub verify of `main` costs 21 to 31 minutes of runner time when a runner is free.

**F2.3** `gh pr list --state open` gave 85 open PRs, and 83 of them have a `cl/` branch. The directory `.evolve/waves/integration-console/` of `runtime` holds 83 records, for PR #1883 to PR #1973. All 86 commits of the 83 records are in the hub store (`git cat-file -e`, 0 absent). For each of the 83 records, `refs/evolve/pr/<N>` equals the last commit of the record.
*Implication:* every queued unit can land with no fetch from GitHub.

**F2.4** `required.yml` ran 109 times on `pull_request` from 2026-11-28T00:05:20Z to 2026-11-30T16:51:11Z: 83 green and 26 red. It ran 49 times on a push to `main` since 2026-11-28: 27 green, 20 red, 1 cancelled and 1 in progress. Source: `gh run list --workflow required.yml --event <event> --created '>=2026-11-28'`.
*Implication:* each console unit pays one full GitHub CI run before the train. The train then pays one more run for the batch PR.

**F2.5** `.evolve/main-red-stop.json` of `runtime` holds two keys with the package `origin-main-ci`: the macOS job and `CI required`. Its `main_sha` is `408b3ad5`, and it opened at 2026-11-30T22:22:16+08:00. The loop poll reads `git ls-remote origin refs/heads/main` (`go/cmd/evolve/main_ci_poll.go:46-49`) and opens the stop (`main_ci_poll.go:85`, `CIPackage = "origin-main-ci"` at `go/internal/core/main_ci_red.go:16`).
*Implication:* a runner outage on GitHub can stop the local pipeline.

**F2.6** Every landing ends at GitHub:
- A lane pushes `origin <commit>:refs/heads/<branch>` (`go/internal/phases/ship/landing/push.go:95-100`), and logs "pushed to origin/%s" (`landing_intent.go:247`).
- The train reads `git ls-remote origin refs/heads/main` (`go/internal/integration/gitmain.go:14`) and lands with `git push origin <tip>:refs/heads/main` (`gitmain.go:29`).
- The train opens a batch PR (`ghci.go:115`, `ghci.go:133`) and waits with `gh run watch` (`ghci.go:221`).
- A console unit opens its own PR with `gh pr create --base main` (`go/cmd/evolve/cmd_ship_pr.go:96`), as step B6 of [the SOP](../operations/console-checkin-sop.md) says.

*Implication:* the GitHub round trip is in the critical path of each landing.

**F2.7** To the code, "main" means `origin/main`. `gitexec.RemoteMain` is `Remote + "/" + MainBranch` (`go/internal/gitexec/backup.go:12-14`). A lane worktree starts at `origin/<branch>` after a fetch (`go/internal/core/worktree.go:94-98`). The train fetches `+refs/heads/main:refs/evolve/main` (`go/internal/integration/train.go:243`). No policy key names the remote or the main ref.
*Implication:* a local main needs one named source that each reader asks.

**F2.8** The hub already has a local main that differs: `refs/heads/main` of `.repo.git`, checked out in `runtime`. `git rev-list --left-right --count main...origin/main` gave `18 1`. Each of the 18 local commits is a "dossier: cycle-N closeout" commit. The newest one, `7e3fd9f188`, adds two files under `knowledge-base/cycles/`.
*Implication:* the integration main can be this ref. A landing must move it through the worktree that holds it, as the lane path does with `merge --ff-only` (`go/internal/phases/ship/landing/integrate.go:35`).

**F2.9** The train talks to GitHub through ports. `CI` has `Open`, `Watch` and `Rerun`, and `Main` has `Head` and `FastForward` (`go/internal/integration/batchpr.go:25-34`). `PRHost` is at `train.go:23-30`, and `MainCI` is at `mainci.go:17-19`. Only the two fetches of `Train.sync` and `Train.fetchPRHead` go around the ports (`train.go:243`, `train.go:257`).
*Implication:* local adapters can replace GitHub with no change to the order, the ejection and the split.

**F2.10** The local batch test exists, but it does not run for console PRs. `BatchTest.Check` returns at once below `enforce` (`go/internal/integration/batchtest.go:79-81`), and the console train sets `Stage: policy.FleetIntegrationShadow` (`go/cmd/evolve/cmd_integration_batch.go:65`). The layer runs the pack after each prefix (`batchtest.go:175-201`). The pack runs `make test-integration` twice (`go/internal/integration/l2pack.go:31-36`).
*Implication:* today, GitHub CI is the only verify of a console batch. A pack after each of 83 prefixes is too slow.

**F2.11** The split halves a red batch down to one PR (`batchpr.go:238-249`), and `MaxMoves = 3` (`batchpr.go:16`). `HalveCap` and `GrowCap` (`go/internal/integration/cap.go:10`, `cap.go:20`) have no caller outside the tests (`grep` of the `go` tree).
*Implication:* the local landing can keep the split and the move limit as they are.

**F2.12** `evolve release` ships with `--class release` and pushes the branch with `push origin <branch>` (`push.go:99`). It creates the GitHub release with `gh release create <tag>` and no target (`go/internal/phases/ship/gitops.go:397`). Its own note says that it does not wait for GitHub CI (`go/internal/releasepipeline/release_run.go:261`). The CI gates are in the publish skill (`skills/publish/SKILL.md:48-54`) and in `release.yml`, which tests the tag (`.github/workflows/release.yml:26-36`).
*Implication:* the release already has GitHub CI gates, and the local-first design moves no gate away from it.

**F2.13** GitHub main has no required check and no required review, and `enforce_admins=false` holds ([wave-operations](../operations/wave-operations.md), "The protection of main"). Step 2 adds one required check, after I9.
*Implication:* a fast-forward push of `main` needs no PR today. The design uses a release PR anyway, for the reason of D17.

**F2.14** The host tools: `go version` gave `go1.27.2 darwin/arm64`. The module cache holds `toolchain@v0.0.1-go1.23.12.darwin-arm64`. `golangci-lint` and `goreleaser` are on the path. The `docker` CLI is present, but the daemon did not answer. `sysctl -n hw.ncpu` gave 14.
*Implication:* each GitHub CI job has a local equal on this host, except a Go test run on Linux.

**F2.15** `evolve floor run` has nine tiers (`go/cmd/evolve/cmd_floor.go:47-57`). It lacks `cover-changed`, `test-notmux`, Go 1.27, `vulncheck`, `golangci-lint`, the STE and inbox lints, the landing module and the ratchet of `go.yml:71-75`.
*Implication:* the local floor needs more tiers, and it needs one home.

**F2.16** The 10x plan (PR #1967) makes T2b "batch-and-promote through the integration stage". A batch of four verified changes moves main once. The operator decided its Q1 on 2026-11-30: shadow first, enforce on a verified green shadow record. The boundary-only rule holds for lane landings until T2b enforces.
*Implication:* the local landing is the promote step of T2b. The shadow rule of Q1 still applies to lane landings.

**F2.17** `df -P` puts `.repo.git` and `backups/` on the same volume, `/dev/disk3s5`.
*Implication:* between releases, landed work has no copy on another disk.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1. No GitHub write between releases | `git push` and `gh` write calls on the landing path at `local` | 0, proved by a test with a fake runner that records each call |
| G2. No runner queue in a landing | time from the batch start to the fast-forward | the local floor time T only, recorded for each batch |
| G3. Parity with GitHub CI | GitHub CI jobs with a local command | each job, except the Go tests on Linux |
| G4. The queue lands | the 83 records of F2.3 | each record lands or is ejected with a brief |
| G5. A gate before GitHub main moves | GitHub CI on the exact release tip | green before each move of GitHub main |

Non-goals:

- The review rules of a record do not change.
- The shadow rule of T2b for lane landings does not change (F2.16).
- This plan spends no money on runners. The 10x plan holds that question (its Q2).
- `release.yml` does not change.

## 4. Candidate designs

| Design | Summary |
|---|---|
| A. Local integration ref and local adapters | The integration main is `refs/heads/main` of `.repo.git`. The train gets local adapters for its ports. One policy key selects the source of main for each reader. |
| B. A local bare repository as `origin` | A new bare repository takes the name `origin`, and the GitHub remote gets the name `github`. The lane code stays. The `gh` calls still need new adapters. |
| C. Keep GitHub and drop CI on PRs | Each unit lands on the local floor, then the train pushes GitHub main. GitHub CI runs on each push of main only. |
| D. Keep GitHub and add a runner on the host | A self-hosted macOS runner on the host removes the queue of the macOS job. PRs and pushes stay. |

Each criterion has a score from 1 (bad) to 5 (good):

- **Fit:** the design meets the operator decision "Only when official release".
- **Speed:** the design removes the runner queue and the remote round trip from a landing.
- **Cost:** a small change scores high.
- **Clarity:** the code and the policy state the source of main, and a test can fake it.
- **Risk:** a low chance of two diverged mains, hidden host state or a lost copy scores high.

| Design | Fit | Speed | Cost | Clarity | Risk | Score |
|---|---|---|---|---|---|---|
| A | 5 | 5 | 3 | 5 | 3 | 21 |
| B | 5 | 5 | 3 | 1 | 2 | 16 |
| C | 1 | 3 | 4 | 4 | 4 | 16 |
| D | 1 | 3 | 4 | 4 | 2 | 14 |

The reasons for each score:

- **A.** Cost is 3: 16 readers of `origin/main` move to one resolver (F2.7; the spec lists them in section 3). Risk is 3: the unreleased work has one disk (F2.17), and Linux tests run only at the release.
- **B.** Clarity is 1: the name `origin` changes its meaning by host configuration, outside the repository. The layout guide says that `origin` is GitHub (`docs/operations/workspace-layout.md:10`). Risk is 2: two stores can diverge. The `gh` calls (F2.6) still need new adapters, so B saves only the change to the lane code.
- **C.** Fit is 1: each landing still pushes GitHub main, and the macOS queue stays on the path of `main` (F2.1).
- **D.** Fit is 1 for the same reason. Risk is 2: the runner competes with the lanes for 14 cores, and it runs PR code from GitHub on the host.

**Why A wins.** A is the only design with a 5 for fit and a 5 for clarity. B has the same speed, but it hides the state of main in the host configuration. C and D keep the GitHub round trip that the operator ruled out.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | The integration main is `refs/heads/main` of `.repo.git`. | F2.8 | A new ref `refs/evolve/integration-main`: no worktree holds it, so each reader and the plane need one more sync step. |
| D2 | One resolver gives the main ref to each reader. At `github`, it fetches and gives `refs/remotes/origin/main`. At `local`, it gives `refs/heads/main` and fetches nothing. | F2.7 | A key for each reader: one setting in many homes. |
| D3 | The policy key `integration.main_source` holds `github` or `local`. The default stays `github` until the operator sets `local`. | Hard rules: an operator setting lives in `policy.json`, and no feature flag | A flag on each verb: each reader must agree, so the value has one home. |
| D4 | At `local`, `evolve integration batch` builds the train with local adapters for `Main`, `CI`, `MainCI` and `PRHost`. | F2.9 | A new verb with its own engine: it copies the order, the ejection and the split. |
| D5 | `LocalMain.FastForward` moves main only when the head equals the batch base. It runs `git merge --ff-only` in the worktree that holds main. | F2.8, `batchpr.go:228-236` | `git update-ref` while `runtime` holds main: the ref moves, and the files of the plane stay old. |
| D6 | `LocalCI` runs the local floor on a detached checkout of the tip and writes a verdict record. | `l2Checkout` (`go/cmd/evolve/cmd_integration_l2.go:91-110`) | A run in the plane: it changes files under a live loop. |
| D7 | At `local`, the pack runs once on the batch tip. The train has no prefix layer, and the pack ends with the tier `acs-durable` ([local-first-s1c](../architecture/local-first-s1c.md), D1, D2 and D21). | F2.10; incident [the local batch tested each record as a layer](../incidents/2026-12-01-the-local-batch-tested-each-record-as-a-layer.md) | The pack after each prefix: 83 full suites for the queue. The affected tests of each record: 67 layers took more than 2 h 52 min. |
| D8 | The local landing keeps the order, the ejection, the split, the one flake rerun and `MaxMoves = 3`. | F2.11 | A new order: the review history of the train is the evidence for these rules. |
| D9 | At `local`, the train has no head CI port. The pack tests the composed tip of the batch once, so the composed tree is the tree that is tested. | `checkHeadCI` returns at once when `HeadCI` is nil (`train.go:114-117`) | A local run of each PR head alone: the composed tree is the tree that lands. A prefix layer for each record: it tests the same packages again for each record. |
| D10 | At `local`, `PRHost` reads the record set. `Close` marks the record `landed_local` with the main SHA and keeps the GitHub PR open. | F2.3 | A close at once: GitHub then shows closed PRs whose commits are not on GitHub main. |
| D11 | The local floor is one tier table with the profiles `batch`, `boundary` and `release`. `evolve floor run --profile` and `LocalCI` read it. | F2.15, the rule of one home | A second list in the integration package: `l2pack.go` already copies part of the floor. |
| D12 | The `batch` profile runs the steps of the gated Go 1.23 job on darwin, and `GOOS=linux go vet ./...`. Go 1.27 tests and `vulncheck` run in `boundary` and `release`. | F2.2, F2.14 | Both Go versions in each batch: it doubles the floor on a shared host of 14 cores. |
| D13 | No local tier runs a Go test on Linux. A test that fails only on Linux shows at the release PR. | F2.14 | A Linux container tier: the Docker daemon is not live, and the operator decides (Q4). Linux runners: spend, 10x Q2. |
| D14 | At `local`, a red verdict record of the integration main opens the main-red stop, with package and test keys. The GitHub poll does not run. | F2.5 | Keys with the package `origin-main-ci`: a GitHub runner outage then stops the local pipeline. |
| D15 | At `local`, check-in step A6 reads the verdict record of the head of the integration main. A head with no record gives FIX-LOCAL, with the action `evolve integration verify`. | `go/internal/wavehealth/step_ci.go:9-29` keeps its result values | A read of GitHub main: it is the release mirror at `local`. |
| D16 | A commit inherits the Go verdict of its parent only when the CI router selects no Go suite and no landing suite for its paths. | The router of `required.yml:74-86` is the one home of the path classes | A local list of safe paths: a second home of the router. |
| D17 | A release goes through one release PR. The local main tip goes to the branch `release/v<x.y.z>`, and the train waits for `required.yml`. | F2.12, F2.13; the train adapters exist (`ghci.go:115`, `ghci.go:133`, `ghci.go:221`) | A direct push of main first: a red release then leaves GitHub main red. A `workflow_dispatch` run: it selects no docs suite (`required.yml:45`). |
| D18 | On a green release PR, GitHub main fast-forwards to the tested tip. Then the tag goes up, and `gh release create --verify-tag` runs. | `gitops.go:397` names no target; `gh release create --help` gives the default branch as the target | A release before the tag: GitHub tags the tip of the default branch. |
| D19 | A red release PR adds no tag and does not move GitHub main. A flake gets one rerun. A real red gets a fix item and a local fix. | F2.12; the publish skill says "fix forward" | A rollback of local main: the landed work stays verified on darwin. |
| D20 | After the release fast-forward, the GitHub settle closes each open PR whose commits are on GitHub main. | `go/internal/integration/settle.go:76-86` closes a landed PR with `alreadyLanded` | A close by hand: 83 PRs. |
| D21 | An inbox item lands through the local landing as a unit. The router selects only the inbox tiers, and no PR opens. | The CI router (`required.yml:74-93`) and [ADR-0148](../architecture/adr/0148-docs-inbox-and-ci-changes-merge-in-a-window-and-code-merges-at-a-boundary-that-the-console-can-call-early.md) | An inbox PR: a GitHub write between releases. |
| D22 | The console landing goes to `local` at once. Lane landings follow T2b: shadow first, then enforce on a verified green shadow record. | F2.1, F2.5, F2.16; [ADR-0159](../architecture/adr/0159-the-loop-keeps-its-integration-train-and-takes-six-practices-from-the-2026-harness-projects.md) decision 12 | A shadow for the console landing: it needs the GitHub CI runs that this design removes. |
| D23 | Until lanes support `local` (slice S3), `evolve wave next` refuses to start at `local`. | F2.6: a lane pushes GitHub main | Lanes on GitHub main beside a local main: two mains diverge. |
| D24 | At `local`, code landings stay at a boundary until T2b enforces. Window units follow ADR-0148. | F2.16 | A landing in a wave before T2b: the next lane meets a moved main. |
| D25 | The operator chooses the offsite copy of unreleased work (Q1). | F2.17 | A choice by the console: it can write to GitHub between releases. |
| D26 | In S3, the closeout commits of the loop (the kind `dossier_closeout`, `go/internal/core/bookkeeping.go:14`) land through the local landing as a bookkeeping unit. | F2.8; the router sends `knowledge-base/cycles/` to the Go suite (`required.yml:85`); [ADR-0147](../architecture/adr/0147-the-wave-orchestrator-owns-integration-and-decides-when-the-wave-reaches-main.md) decision 9 | Direct commits on the integration main: each one leaves the head with no verdict record, so the next batch verifies the base first. |

**The reason to enforce D22 at once.** A shadow of the console landing needs a GitHub verdict for each local verdict. That verdict is the cost that the operator ruled out (F2.1, F2.4). The release PR still runs the full GitHub CI on each change before the change is public. So GitHub still checks each local verdict, at the release. The console train went live before lane `enforce` for the same reason: it replaced a manual procedure (ADR-0159, decision 12).

We revisit D22 if a release PR is red for a cause that the local floor covers. A Linux-only cause does not count (D13). We revisit D12 if a boundary run finds a red that only Go 1.27 shows. We revisit D13 if two releases are red for a Linux-only cause.

## 6. Components

### 6.1 The slices

| Id | Slice | Red test first | Owner |
|---|---|---|---|
| S1 | Land the queue locally: the key, the local adapters, the pack once per batch, the loop refusal and the bootstrap | `TestIntegrationBatchLocalJourney` | console |
| S2 | Console units without GitHub: worktree base, the inbox unit, the SOP | `TestDevWorktreeBasesOnIntegrationMainAtLocal` | console |
| S3 | Lanes on the local main: the resolver in each reader, a lane landing with no push, the closeout unit (D26), the T2b shadow at `local` | `TestLaneStartRefIsIntegrationMainAtLocal` | console, then T2b |
| S4 | Main state from the local floor: `evolve integration verify`, the stop, A6, `ci classify` | `TestMainVerifyRedOpensStopWithPackageKeys` | console |
| S5 | The release push: the release PR, the tag, the settle | `TestReleaseAtLocalOpensOneReleasePRAndWaitsForCI` | console |
| S6 | Retire the GitHub landing: `ship --pr`, the PR verbs for units, the docs | `TestShipPRRefusedAtLocalSource` | console |

**The bootstrap moved from S2 to S1 (2026-12-01).** The first plan put the ship with no push and the record by branch in S2. But S1 must land itself, and S1 is the slice that makes a local landing possible. At `github`, `evolve ship --class manual` pushes the branch. Also at `github`, `evolve integration record-pr` needs the PR that the push opened.

So S1 cannot reach main without a push to GitHub, and that push is the write that S1 removes. For that reason, the two rows moved to S1. They are the smallest change that lets a console unit reach the local landing with no GitHub write:

- `evolve ship --class manual` at `local` commits on its branch and pushes nothing (`TestShipManualAtLocalSourceCommitsWithoutPush`).
- `evolve integration record --branch B (--reviewed | --class NAME)` writes a record that has a branch and no PR number, and it refuses a merge commit (`TestRecordBranchWritesBranchKeyedRecord`). The local batch accepts such a record beside the PR-keyed records.

S2 keeps the worktree base, the inbox unit and the SOP.

Test names in this plan that no slice has built yet are planned. The tests of S1 exist since 2026-12-01. They are the eight S1 rows of section 8.1 and the two bootstrap rows.

### 6.2 The first slice in detail

S1 is the smallest local landing that lands the 83 records of F2.3. It changes the train, the loop start and the two bootstrap verbs (steps 13 and 14). It changes nothing else.

Built on 2026-12-01: the resolver is `mainSourceOf` in `go/cmd/evolve/cmd_integration_local.go`. The accessor is `Policy.IntegrationMainSource`. The adapters are `LocalMain`, `LocalCI`, `LocalPeek` and `RecordHost` in `go/internal/integration`. A record with no PR number gets the reference `BranchRef(branch)`, a stable negative number. So the order, the ejection and the split need no change.

1. Add the key `integration.main_source` to the policy loader, with the values `github` and `local` (D3).
2. Add the resolver of D2. In S1, only the train and the loop start read it.
3. Add `LocalMain`: `Head` reads `refs/heads/main`. `FastForward` checks the base and runs `merge --ff-only` in the worktree that holds main (D5).
4. Add `LocalCI`: `Open` writes the tip to `refs/evolve/batch/<branch>` and pushes nothing (D6).
5. `LocalCI.Watch` runs the `batch` profile in a detached checkout and writes the verdict record.
6. `LocalCI.Rerun` runs the red tiers once more (D8).
7. Use `LocalCI` as `MainCI`: it reads the verdict record of the base, with the inheritance of D16.
8. Add `RecordHost` for `PRHost` (D10). `Ready` lists the records, and `Comment` writes the brief beside the record.
9. `RecordHost.Close` marks the record `landed_local`. `State` reads the record, and `OpenBatches` is empty.
10. At `local`, `Train.sync` and `Train.fetchPRHead` fetch nothing. A record whose commit is absent is refused.
11. At `local`, the pack runs once on the batch tip (D7).
12. At `local`, `evolve wave next` refuses with a reason that names S3 (D23).
13. At `local`, `evolve ship --class manual` commits on its branch and pushes nothing (the bootstrap).
14. Add `evolve integration record --branch B (--reviewed | --class NAME)`. It writes a record that has the branch and no PR number, and it refuses a merge commit. `Ready`, `Close` and `Comment` of `RecordHost` take such a record beside the PR-keyed records (the bootstrap).

**How S1 runs for the queue.** At a boundary, with no loop live, the console sets `integration.main_source: local`. It runs `evolve integration batch --dry-run`, then `evolve integration batch`. If the base, the head of `refs/heads/main`, has no verdict record, the real run first runs the `batch` profile on it. Today the real run waits for the GitHub run of the base in the same way (integration plan D38). The dry run prints `pending`, and a red base refuses the batch with exit code 1.

**Exit of S1.** Each of the 83 records is `landed_local` or ejected with a brief. GitHub received no write, and each of the 83 PRs is still open.

## 7. Order

1. **S1.** It lands the queue, and it lands itself through the bootstrap. It needs no other slice.
2. **S2.** New console units then stop the use of GitHub for the worktree base, the inbox unit and the SOP. It needs the resolver of S1.
3. **S4.** The main state at `local` must exist before lanes run, because each lane ship reads the stop.
4. **S3.** Lanes land on the local main, and the refusal of D23 ends. It needs S4.
5. **S5.** The release push. It needs only S1, so it can run beside S2 to S4.
6. **S6.** The removal of the GitHub landing. It comes last, after S3 and S5 are in use.

## 8. Verification

### 8.1 Red-first acceptance tests

Each test must fail on the code of 2026-11-30 and pass after its slice.

| Slice | Planned test | It proves | Red today because |
|---|---|---|---|
| S1 | `TestTrainAtLocalSourceFetchesNothingFromOrigin` | a fake git runner that records each call sees no `fetch`, `ls-remote` or `push` with `origin`, and no `gh` call | `train.go:243` fetches from `origin` |
| S1 | `TestLocalMainFastForwardRefusesMovedBase` | a head that differs from the base leaves `refs/heads/main` as it was | `LocalMain` is absent |
| S1 | `TestLocalMainFastForwardMovesCheckedOutWorktree` | in a temp hub, the ref and the files of the worktree that holds main move together, and `git status --porcelain` is empty | `LocalMain` is absent |
| S1 | `TestLocalLandingRunsPackOncePerBatch` | a batch of three records runs each tier of the pack fake once on the tip | `batchtest.go:195` runs the pack after each prefix |
| S1 | `TestLocalCIRedBatchSplitsAndLandsCleanHalf` | four records, one red on the floor: three land, one is ejected with a brief, and no `gh` call | `LocalCI` is absent |
| S1 | `TestRecordHostCloseMarksLandedLocal` | `Close` writes `landed_local` and the main SHA, and calls no `gh` | `RecordHost` is absent |
| S1 | `TestWaveNextRefusesLocalSourceBeforeLaneSupport` (slice S3f lifts this refusal and replaces the test with `TestWaveNextAtLocalLaunchNeedsAGreenStrongHeadRecord`) | at `local`, `evolve wave next` exits non-zero, and the text names S3 | the key is absent |
| S1 | `TestIntegrationBatchLocalJourney` | a temp hub, two records, policy `local`: the batch exits 0, main gets two composed commits with `Source-PR`, and the `gh` fake has 0 calls | the key is absent |
| S1 | `TestShipManualAtLocalSourceCommitsWithoutPush` | `evolve ship --class manual` on a branch commits and pushes nothing | `gitops.go` pushes the branch (`push.go:99`) |
| S1 | `TestRecordBranchWritesBranchKeyedRecord` | `evolve integration record --branch B --reviewed` writes a record with no PR number, and refuses a merge commit | the verb is absent |
| S1c-1 | `TestTrainForChoosesThePortsOfTheMainSource` | at `local`, the train has no batch test and its pack ends with `acs-durable`; at `github`, the layer pack has six steps | `localPorts` sets the stage `enforce` |
| S1c-1 | `TestIntegrationBatchLocalTestsTheTipOnce` | three Go records land, and no `go test ./internal/<pkg>/...` command runs; each pack command runs once on the tip | the layer runs a package command for each affected package |
| S1c-1 | `TestLocalLandingRunsPackOncePerBatch` | no prefix layer sits in the rig, and the pack runs once (see the S1 row) | the rig had a layer that production does not have |
| S1c-1 | `TestIntegrationBatchLocalRunsTheDurableACSTier` | a red `acs-durable` on the tip ejects the record, and its brief names the batch and the tip | no local command has `-tags acs` |
| S1c-1 | `TestLocalCIWatchRunsTheTiersThatTheRecordLacks` | a green record of two tiers gets only the missing tier; another order runs the whole pack | `Watch` answers green from each sound record |
| S1c-1 | `TestTrainAtLocalSourceRefusesABaseThatIsRedOnATierItsRecordLacks` | the base is red on the tier that its record lacks: a `MainRefusal`, no ejection, main unmoved | the record passes the base |
| S1c-1 | `TestLocalCIRedBatchSplitsAndLandsCleanHalf` | the brief of the ejected record names its batch number and tip | the brief names neither |
| S2 | `TestDevWorktreeBasesOnIntegrationMainAtLocal` | a dev worktree starts at `refs/heads/main` | `cmd_worktree_dev.go:20` uses `plane.OriginMainRef` |
| S2 | `TestInboxOnlyUnitSelectsInboxTiersOnly` | a unit with only `.evolve/inbox/` paths runs only the inbox tiers | the router is not in the local floor |
| S3 | `TestLaneStartRefIsIntegrationMainAtLocal` | a lane worktree starts at `refs/heads/main` with no fetch | `worktree.go:95` fetches from `origin` |
| S3 | `TestLaneShipAtLocalFastForwardsPlaneWithoutPush` | a lane landing moves the plane by `merge --ff-only` and pushes nothing | `push.go:97` pushes to `origin` |
| S3 | `TestMovedMainAtLocalRebasesWithoutFetch` | a moved main makes a rebase onto `refs/heads/main` with no fetch | `push.go:233` and `mainsync.go:40` fetch |
| S3 | `TestCloseoutCommitLandsAsBookkeepingUnit` | at `local`, a cycle closeout reaches the integration main through the local landing, and the new head has a verdict record | the 18 closeout commits of F2.8 are on main with no verdict record |
| S4 | `TestMainVerifyRedOpensStopWithPackageKeys` | a red verdict record of main opens the stop with package and test keys | the stop reads GitHub CI keys |
| S4 | `TestCheckinA6ReadsLocalVerdictAtLocalSource` | A6 reads the verdict record, and the `gh` fake has 0 calls | `go/internal/ciwatch/ghfetcher.go:41` calls `gh run list` |
| S4 | `TestMainCIPollIsOffAtLocalSource` | the signal loop runs no `ls-remote origin` at `local` | `main_ci_poll.go:49` runs it |
| S4 | `TestDocsOnlyCommitInheritsParentGoVerdict` | a commit with only `docs/research/` paths reads the Go verdict of its parent, and a commit under `knowledge-base/` does not | D16 is absent |
| S5 | `TestReleaseAtLocalOpensOneReleasePRAndWaitsForCI` | the release opens one PR with the local tip and fast-forwards GitHub main only after green | the release pushes at once (`push.go:99`) |
| S5 | `TestRedReleaseCreatesNoTagAndKeepsGitHubMain` | a red verdict gives no tag push and no move of GitHub main | the release has no CI wait (`release_run.go:261`) |
| S5 | `TestReleaseTagPushedBeforeGhReleaseWithVerifyTag` | the tag push comes before `gh release create --verify-tag` | `gitops.go:397` has no tag push |
| S5 | `TestReleaseSettleClosesLandedPRs` | after the release, each PR whose commits are on GitHub main closes | the settle runs only inside a GitHub batch |
| S6 | `TestShipPRRefusedAtLocalSource` | `ship --pr` at `local` refuses with a reason | `cmd_ship_pr.go` runs at each source |

### 8.2 Before and after

| Measure | Before (2026-11-30) | After |
|---|---|---|
| Time from a green unit to main | more than 2 h on run 46452474337 (F2.1) | T of the `batch` profile, recorded in each verdict record |
| GitHub CI runs for each unit | one PR run plus a share of a batch run; 109 PR runs in 2.7 days (F2.4) | 0 between releases; one release PR run for each release |
| GitHub writes between releases | a branch push and a PR for each unit, and a main push for each batch | 0 (G1) |
| Red runs on GitHub main | 20 of 49 runs since 2026-11-28 (F2.4) | GitHub main moves only to a tip that is green on its release PR |

T is not measured yet. S1 records it for each batch, as the 10x plan asks (its T0).

## 9. Risks

| Risk | Control |
|---|---|
| Unreleased work has one copy on one disk (F2.17). | The operator chooses an offsite copy (Q1) and a release cadence (Q2). |
| A test that fails only on Linux shows late. | The release PR runs the ubuntu jobs. Each such red gets an issue record. D13 has a condition to revisit. |
| The local floor differs from GitHub CI. | The parity table of the spec. Each release PR compares the two verdicts on one tree (D22). |
| The plane holds a tracked change that blocks the fast-forward. | The landing exits with an error and moves nothing. The `sync-main` rule for tracked changes applies. |
| The floor competes with lanes for the CPU. | Code landings run at a boundary (D24). The CPU tokens of the 10x plan (its T1) apply. |
| Two mains diverge before S3. | The refusal of D23. |
| A tool or a document still reads `origin/main`. | The resolver is the one home (D2). S6 changes the documents and the SOP. |

## 10. Open questions

**Q1. The offsite copy of unreleased work.** The operator decides.

- O1: accept the risk, and release often (Q2).
- O2: push one backup branch, for example `backup/integration-main`, after each landing. No workflow starts on such a push: `required.yml` starts on a push to `main` and `go-rewrite-phase-1` only, and `release.yml` starts on `v*` tags only.
- O3: write a `git bundle` of the hub refs to an offsite folder after each landing. The operator names the folder.
- O4: a backup of the host disk. This plan did not check for one.
- Recommendation: O2. It restores with one fetch and starts no CI. It needs an explicit approval, because it writes to GitHub between releases.

**Q2. The release cadence.** A long gap between releases makes Q1 and D13 worse. Recommendation: one release on each day that landed a code change.

**Q3. Lanes between S1 and S3.** Option (a): keep `local`, and keep the loop stopped until S3 (D23). Option (b): release after S1, set `github` again, and run lanes on GitHub until S3. Recommendation: (a). Option (b) brings back the GitHub cost for each console unit, and it switches the source two times.

**Q4. The Linux gap.** Option (a): accept it, and Linux reds show at the release (D13). Option (b): a local Linux container tier at each boundary, which needs a live Docker daemon. Option (c): Linux runners (10x Q2). Recommendation: (a) now, with the condition of D13 to revisit.
