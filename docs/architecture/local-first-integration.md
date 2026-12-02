# Local-first integration: the pipeline lands on a local main, and GitHub receives only official releases

> [ADR-0177](adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md) · plan: [local-first-integration-2026-12](../plans/local-first-integration-2026-12.md) · research: the facts of plan section 2 (F2.1 to F2.17).
> This file is the spec of record for the integration main, the local landing, the local floor, the release push and the open PRs. The plan holds the options, the decisions (D1 to D26), the slices and the tests. The engine of the train is in [integration-driver](integration-driver.md) and [ADR-0147](adr/0147-the-wave-orchestrator-owns-integration-and-decides-when-the-wave-reaches-main.md).
>
> **Status:** proposed, 2026-12-01. Slices S1, S1b and S3a ([local-first-s3](local-first-s3.md)) are built. The other slices are not.
>
>
> **Terms used throughout:**
> - **Integration main:** the ref that holds the landed and verified state. At `local`, it is `refs/heads/main` of the hub store `.repo.git`.
> - **GitHub main:** `refs/heads/main` on GitHub. At `local`, it moves only at an official release.
> - **Main source:** the policy key `integration.main_source`, with the values `github` and `local`.
> - **Plane:** the worktree that holds the integration main. Today it is `runtime`.
> - **Local landing:** the train at `local`: compose, verify on the local floor, fast-forward the integration main.
> - **Local floor:** the one tier table that replaces GitHub CI. It has the profiles `batch`, `boundary` and `release`.
> - **Verdict record:** the result of one local floor run on one commit, in `.evolve/local-ci/<sha>.json`.
> - **Release PR:** the one GitHub PR that carries a release candidate through GitHub CI.

## Table of contents

1. [Goals](#1-goals)
2. [A worked example](#2-a-worked-example)
3. [The integration main](#3-the-integration-main)
4. [The local landing](#4-the-local-landing)
5. [The local floor](#5-the-local-floor)
6. [The main state on the local main](#6-the-main-state-on-the-local-main)
7. [The release push](#7-the-release-push)
8. [The inbox publish](#8-the-inbox-publish)
9. [The open PRs](#9-the-open-prs)
10. [The offsite copy](#10-the-offsite-copy)
11. [T2b on the local landing](#11-t2b-on-the-local-landing)
12. [Guards](#12-guards)
13. [Limits](#13-limits)

## 1. Goals

The goals come in this order. If two goals conflict, the earlier goal wins.

| Goal | Measure | Target |
|---|---|---|
| G1. No GitHub write between releases | `git push` and `gh` write calls on the landing path at `local` | 0 |
| G5. A gate before GitHub main moves | GitHub CI on the exact release tip | green before each move of GitHub main |
| G4. The queue lands | the 83 records of plan F2.3 | each record lands or is ejected with a brief |
| G2. No runner queue in a landing | time from the batch start to the fast-forward | the local floor time T only |
| G3. Parity with GitHub CI | GitHub CI jobs with a local command | each job, except the Go tests on Linux |

## 2. A worked example

PR #1961 shows the path of one console unit. Its record is `.evolve/waves/integration-console/deliverable-pr-1961.json` in `runtime`.

**Today.**

1. The console committed `c774079d02` on the branch `cl/swarm-pool-11-rb2`, with the base `1457e30792`. The commit message is "fix: point the bin wrappers and two docs at live evolve verbs".
2. `evolve ship --class manual --pr` pushed the branch and opened PR #1961 (SOP step B6).
3. GitHub CI ran on the PR: run 46381063820, at 2026-11-30T08:21:59Z. The macOS job failed in its step "test the darwin set (go/.darwin-set; race + cover, incl. integration tier)".
4. `evolve integration record-pr --pr 1961 --reviewed` wrote the record (SOP step B7).
5. The record waits. A batch needs a complete green run on GitHub main, and run 46452474337 was not green at 17:40:18Z on 2026-11-30.
6. At the batch, the head check ejects a record whose PR run is red (`go/internal/integration/train.go:130-131`). So the unit needs a new push and a new GitHub run.

**At `local`.**

1. `evolve integration batch` reads the record. The commit `c774079d02` is in the hub store, so nothing is fetched.
2. The batch composes the commit onto `refs/heads/main` with `git merge-tree`. On 2026-11-30 at 17:40Z, `refs/heads/main` was `7e3fd9f188`.
3. The composed commit has the message "evolve-pr 1961: integrate" and the line `Source-PR: #1961`, as on `main` today (`8c239d5e60 evolve-pr 1952: integrate`).
4. The batch runs no test for each record. The commit adds `go/internal/repocontract/bin_wrappers_test.go`. The tier `repo-contract` runs that package on darwin, the OS of the job in step 3.
5. After the last record, the `batch` profile runs one time on the batch tip. Its seven tiers are the six steps of the GitHub layer pack and the tier `acs-durable`.
6. If the tip is green and the head of main is still the base, the plane runs `git merge --ff-only <tip>`.
7. The record gets `landed_local` and the new main SHA. PR #1961 stays open.
8. At the next release, GitHub main gets the composed commit. The settle then closes PR #1961 with the comment for a landed PR.

## 3. The integration main

### Issue

The code reads `origin/main` as "main". `gitexec.RemoteMain` is `Remote + "/" + MainBranch` (`go/internal/gitexec/backup.go:12-14`). Each landing ends with a push to GitHub or a wait on GitHub CI (plan F2.6). A queue of GitHub runners thus sets the speed of each landing (plan F2.1).

### Gap

No policy key names the remote or the main ref (plan F2.7). Each reader has its own constant or fetch. A change of the meaning of "main" therefore needs one home that each reader asks.

### Solution

**Where it lives.** The integration main is `refs/heads/main` of the hub store `/Users/danleemh/ai/claude/evolve-loop/.repo.git`. The plane `runtime` holds it checked out today. The store already holds 18 commits on this ref that GitHub main does not have (plan F2.8). GitHub main is the release mirror.

**One resolver.** The resolver reads `integration.main_source` from `.evolve/policy.json` (D2, D3):

| Source | Main ref | Fetch | Land |
|---|---|---|---|
| `github` | `refs/remotes/origin/main` | `git fetch origin main` before each read | push to GitHub main |
| `local` | `refs/heads/main` | none | `merge --ff-only` in the plane |

**How work bases on it.** At `local`, a lane worktree starts at `refs/heads/main`. A console worktree starts at `refs/heads/main` too, through `evolve worktree dev` or SOP step B1. No worktree other than the plane can hold `main` checked out, because git refuses a second checkout of one branch.

**The readers.** These 16 readers of `origin/main` move to the resolver. The slice column names the slice of the plan.

| # | Reader | File | Today | At `local` | Slice |
|---|---|---|---|---|---|
| 1 | Train sync | `go/internal/integration/train.go:243`, `:257` | fetch main and PR heads from `origin` | no fetch | S1 |
| 2 | Train main | `go/internal/integration/gitmain.go:14`, `:29` | `ls-remote origin`, `push origin` | `LocalMain` | S1 |
| 3 | Dev worktree | `go/cmd/evolve/cmd_worktree_dev.go:20` | `plane.OriginMainRef` | `refs/heads/main` | S2 |
| 4 | Push-only | `go/internal/phases/ship/pushonly.go:137-139` | `rev-list HEAD ^origin/<branch>` | refuses: no push target | S2 |
| 5 | Lane worktree start | `go/internal/core/worktree.go:94-98` | fetch, then `origin/<branch>` | `refs/heads/main` | S3 |
| 6 | Lane landing | `go/internal/phases/ship/landing/push.go:95-100` | `push origin <commit>:refs/heads/main` | no push | S3 |
| 7 | Push repair | `push.go:233-236` | fetch, then `origin/<branch>` | read `refs/heads/main` | S3 |
| 8 | Main sync | `go/internal/mainsync/mainsync.go:40`, `:63` | fetch, then `merge --ff-only origin/main` | nothing to sync | S3 |
| 9 | Landed check | `go/internal/core/landed_main.go:14-19` | `origin/<default>` | `main` | S3 |
| 10 | Held base | `go/cmd/evolve/cmd_loop_driver.go:23`, `:185` | fetch into `refs/evolve/integration-main` | copy `refs/heads/main` | S3 |
| 11 | Lane batcher | `go/internal/integration/lanebatcher.go:45` | fetch main from `origin` | no fetch | S3 |
| 12 | Boot refresh | `go/cmd/evolve/cmd_loop_boot_refresh.go:92-95` | ancestor check on `origin/main` | ancestor check on `main` | S3 |
| 13 | Inbox curate | `go/internal/inboxmover/curate.go:50` | `origin/main^{commit}` | `main^{commit}` | S3 |
| 14 | Boundary ratchet | `go/cmd/evolve/cmd_boundary_ratchet.go:59` | fetch, then a worktree at `origin/main` | a worktree at `main` | S3 |
| 15 | Sync-main | `go/cmd/evolve/cmd_syncmain.go:162` | `merge --no-edit origin/<branch>` | no merge; the stamp commits stay | S3 |
| 16 | Main CI poll | `go/cmd/evolve/main_ci_poll.go:46-49` | `ls-remote origin refs/heads/main` | off | S4 |

## 4. The local landing

### Issue

A console batch runs one GitHub CI run for each batch PR, after one run for each unit PR (plan F2.4). The local batch test exists, but it runs only at `enforce`, and the console train fixes the stage at `shadow` (plan F2.10).

### Gap

The train cannot land without GitHub, because its adapters for `Main`, `CI`, `MainCI` and `PRHost` call `git` against `origin` and call `gh` (plan F2.6, F2.9). Two fetches of `Train.sync` go around the ports.

### Solution

The train keeps its engine. At `local`, `evolve integration batch` builds it with local adapters (D4).

| Port | GitHub adapter today | Local adapter | What it does at `local` |
|---|---|---|---|
| `Main` | `GitMain` | `LocalMain` | `Head` reads `refs/heads/main`. `FastForward` runs `merge --ff-only` in the plane. The check that the head equals the base lives in `batchpr.go`, and not in the adapter. |
| `Sync` | `FetchSync` | `LocalSync` | `Sync` copies `refs/heads/main` to `refs/evolve/main` and fetches nothing. `Unheld` refuses a record whose head the hub does not hold. `Base` names `main`. |
| `CI` | `GhCI` | `LocalCI` | `Open` writes the tip to `refs/evolve/batch/<branch>`. `Watch` runs the `batch` profile in a detached checkout. `Rerun` runs the red tiers once more. |
| `MainCI` | `GhCI` | `LocalCI` | It reads the verdict record of the base. With no record, `Watch` runs the `batch` profile on the base. With a record that lacks a tier, it runs the missing tiers. |
| `PRHost` | `GhHost` | `RecordHost` | `Ready` lists the records. `Close` marks a record `landed_local`. `Comment` writes the brief beside the record. |
| `HeadCI` | `PeekCI` | none | `checkHeadCI` returns at once when `HeadCI` is nil (`train.go:114-117`). |

The flow of one batch:

```mermaid
flowchart TD
    R["records of .evolve/waves/integration-console"] --> O["order: OrderDeliverables"]
    O --> B{"verdict record of the base"}
    B -- "none" --> V["run the batch profile on the base"]
    V --> B
    B -- "red" --> X["refuse the batch, exit 1"]
    B -- "green" --> C["compose the next record with merge-tree"]
    C -- "conflict" --> E["eject the record and write its brief"]
    C --> N{"more records"}
    E --> N
    N -- "yes" --> C
    N -- "no" --> F["batch profile one time on the tip"]
    F -- "red twice" --> S["split in halves and land each half"]
    F -- "green" --> H{"head of main equals the base"}
    H -- "no, fewer than 3 moves" --> C
    H -- "yes" --> M["merge --ff-only in the plane"]
    M --> L["mark each record landed_local"]
```

**The rules that stay (D8).** The order is `OrderDeliverables`. A conflict ejects a record with a brief. A red verdict gets one rerun, then a split in halves down to one record (`batchpr.go:238-249`). After `MaxMoves = 3` moves of main, the batch stops (`batchpr.go:16`). `--main-red-fix` keeps its meaning: one named unit lands on a red main, and the stop judges it.

**What changes (D7, D9).** The pack runs one time on the batch tip, and no layer runs after a prefix. At `github`, the layer runs the pack after each prefix (`batchtest.go:195`), and that stays. At `local`, `localPorts` builds no batch test, so a batch of N records costs one verify. The tier `acs-durable` ends the local pack, so the tag-free tests under `go/acs/regression/` keep a tier. The design and its evidence: [local-first-s1c](local-first-s1c.md), D1 to D3 and D21 to D23.

**A red names its batch and its tip.** When the halves reach one red record, the brief says `batch <number>, tip <sha>`. At `local`, the file `.evolve/local-ci/<tip>.json` then holds the red tier and its output.

**The writers of main.** The fast-forward checks that the head equals the base (`batchpr.go:228-236`). It then runs `git merge --ff-only`, the command that the lane path runs today (`go/internal/phases/ship/landing/integrate.go:35`). At `local`, the fast-forward also runs inside the ship window, the lease in which a lane ship verifies and lands (`go/internal/phases/ship/native.go:279-284`). So a lane and a landing never move main at the same time. If a tracked file of the plane blocks the merge, the landing exits with an error and moves nothing.

## 5. The local floor

### Issue

GitHub CI is the only verify of a console batch (plan F2.10). Its macOS job waited in a queue for 15 minutes and was cancelled, two times in one run (plan F2.1).

### Gap

`evolve floor run` has nine tiers (`go/cmd/evolve/cmd_floor.go:47-57`). It lacks nine CI steps (plan F2.15). The L2 pack of the train is a second, shorter list (`go/internal/integration/l2pack.go:31-36`).

### Solution

One tier table holds the local floor (D11). Each tier names its command, its profiles and the path classes that select it. The path classes come from the CI router of `.github/workflows/required.yml:74-93`, as `evolve pr window` reads them. `evolve floor run --profile <p>` and `LocalCI` read the same table.

**The map of each CI job.** The job names are the names in the run of plan F2.1.

| CI job | File | Runner, Go | Local command | Profile | Local equal |
|---|---|---|---|---|---|
| build + test (Go 1.23, ubuntu, every package and every gate) | `go.yml:15` | ubuntu, 1.23 | `make build test-integration`, `make cover-changed COVER_CHANGED_BASE=<base>`, `make test-notmux`, the ratchet of `go.yml:71-75`, `make test-e2e apicover-check cover-strict`, all with the Go 1.23 toolchain | `batch` | the commands, on darwin; Linux: gap |
| build + test (Go 1.23, macOS, the darwin package set) | `go.yml:151` | macOS, 1.23 | the row above runs every package on darwin, which holds the 21 packages of `go/.darwin-set`; the ratchet takes the `-test-timeout` of `go.yml:212` | `batch` | yes |
| build + test (Go 1.27, ubuntu, every package, no gates) | `go.yml:234` | ubuntu, 1.27 | `make build test-integration` with Go 1.27 | `boundary`, `release` | on darwin; Linux: gap |
| vet + gofmt (Go 1.23) | `go.yml:277` | ubuntu, 1.23 | `go vet ./...`, `GOOS=darwin go vet ./...`, `GOOS=linux go vet ./...`, `gofmt -d -s .` | `batch` | yes |
| vet (Go 1.27) | `go.yml:304` | ubuntu, 1.27 | `go vet ./...` with Go 1.27 | `batch` | yes |
| govulncheck (Go) | `go.yml:320` | ubuntu, 1.27 | `make vulncheck` | `boundary`, `release` | yes, with access to the vulnerability database |
| golangci-lint | `required.yml:107` | ubuntu | `golangci-lint run`, at the version of `go/.golangci-version` (2.14.0; the host has 2.14.0) | `batch` | yes |
| plugin and durable ACS / validate | `ci.yml` | ubuntu, 1.23 | `evolve install --ci`, `evolve guidance check` | `batch` | yes |
| plugin and durable ACS / acs-durable | `ci.yml` | ubuntu, 1.23 | `go test -count=1 -tags acs ./acs/regression/...` | `batch` | yes |
| landing / test landing module | `landing-validation.yml` | ubuntu, 1.27 | in `landing/`: `go test -race -count=1 ./...`, `go vet ./...`, `go run ./cmd/build` | `batch`, for `landing/` paths | yes |
| inbox lint | `required.yml:129` | ubuntu | `evolve inbox lint`, `go test -count=1 ./internal/phasecoherence/` | `batch`, for inbox paths | yes |
| STE lint | `required.yml:157` | ubuntu | `evolve docs index check`, `evolve guidance check`, `evolve yaml check`, `evolve docs ste-lint --strict --changed <base> --added` | `batch`, for docs paths | yes |
| inbox trailer check | `required.yml:189` | ubuntu | `evolve inbox trailer-check --range <base>..<tip>` | `batch` | yes |
| doc-reading Go tests | `required.yml:212` | ubuntu | `evolve ci docs-tests`, then `go test -run` for each selected package | `batch`, for docs-only units | yes |
| full suite of the tag, goreleaser, verify | `release.yml` | ubuntu, macOS | stays on GitHub | the release gate | not local |
| full suite, weekly | `macos-weekly.yml` | macOS, 1.23 | the `batch` profile on each landing holds it | `batch` | yes |

The `boundary` profile is the `batch` profile plus the Go 1.27 tests and `make vulncheck`. The `release` profile is the `boundary` profile on the release commit. Two Go versions in each batch double the floor on a shared host of 14 cores (D12).

**The gap.** The two ubuntu build and test jobs run the Go tests on Linux. The host is darwin/arm64 (`go version` gave `go1.27.2 darwin/arm64`). No local tier runs a Go test on Linux. `GOOS=linux go vet ./...` checks the Linux build of each file and each test, but it runs no test. A test that fails only on Linux shows first at the release PR (D13).

**The toolchains.** CI asks `setup-go` for `1.23` and `1.27`. The host has `go1.23.12` in the module cache and `go1.27.2` on the path (plan F2.14). The tier table names the toolchain of each tier, so no tier reads it from the environment of the caller.

**The ratchet.** The package wall ratchet failed try 2 of run 46452474337 on the macOS runner. The local floor runs the same command with no change, as [ADR-0144](adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md) gates it. If it is red on the host and green on a rerun at the same tree, the flake rule of the train applies.

## 6. The main state on the local main

### Issue

The main-red stop holds two keys from GitHub CI (plan F2.5). The loop poll opens such keys every `gates.main_ci_poll_minutes` (default 10). Check-in step A6 reads `gh run list --workflow required.yml --branch main` (`go/internal/ciwatch/ghfetcher.go:36-43`).

### Gap

At `local`, GitHub main is the release mirror. A red on GitHub main tells nothing about the integration main, and a runner outage stops the local loop.

### Solution

**The design of slice S4.** [local-first-s4](local-first-s4.md) turns this section into numbered decisions and five build slices. Its section 8 lists the changes that the build makes to this section.

**The verdict record.** Each local floor run writes `.evolve/local-ci/<sha>.json`. It holds the commit, the base, the profile, each tier with its command, exit code and times, and the verdict. It also lists the red packages and tests. A green landing writes the record of its tip, so the new head of main has a record with no second run.

**The pack and the record (D22).** A record passes a commit only when it covers the current pack. Its tier names must start the pack in order, and it must be red or have a tier for each step.

An unsound record stays an error. For a sound record that does not cover the pack, `Watch` runs only the tiers that the record lacks. `LocalPeek` answers `CI pending`. `evolve integration rerun` says that the record does not cover the pack. So a new tier runs on the base once, and no old record hides it.

A commit inherits the Go verdict of its parent only if the router selects no Go and no landing suite (D16). The closeout commits of plan F2.8 change `knowledge-base/cycles/`, and the router sends that path to the Go and landing suites (`required.yml:85`). So the first batch of S1 verifies the base first. From S3, the closeout commits land as a bookkeeping unit, so each head keeps a record (D26).

**The new verb.** `evolve integration verify [--tip SHA] [--profile P] [--project-root P]` runs a profile on a tip and writes the record. The default tip is the head of the integration main, and the default profile is `boundary`. The boundary steps run it when the head has no record.

**The main-red stop at `local` (D14).**

- A red verdict record of the integration main opens the stop. The keys are the red packages and tests of the record, with the schema of `.evolve/main-red-stop.json` of today.
- A green verdict record or a landing that turns the keys green releases the stop, through the release code of today.
- The loop poll of GitHub (`main_ci_poll.go`) does not run.
- At the switch to `local`, a stop with only `origin-main-ci` keys is released by the first green verdict record of the integration main. The field `released_by` names that record.
- The gate stage `gates.main_red_stop` does not change. Only the source of the keys changes.

**Check-in step A6 at `local` (D15).** The step keeps its result values (`go/internal/wavehealth/step_ci.go:9-29`) and reads the verdict record of the head of the integration main.

| What A6 reads | Result | Action |
|---|---|---|
| green record | OK | none |
| red record | FIX-LOCAL | land the fix with `evolve integration batch --main-red-fix <unit>` |
| a run that is live | OK | start no integration batch |
| no record | FIX-LOCAL | run `evolve integration verify` |

**Other readers of GitHub state.**

| Verb or path | Today | At `local` |
|---|---|---|
| ship main-red CI source (`go/internal/phases/ship/main_red_ci.go:62`) | the `required.yml` run of the main SHA | the verdict record of the main SHA |
| `evolve ci classify` | GitHub run logs | a red verdict record: green on the rerun gives `flake-evidence`, red on the base record gives `pre-existing`, else `real` |
| loop CI gate (`go/cmd/evolve/cmd_loop_wavesync.go:33-35`) | `gh api .../check-runs` | the verdict record |
| `evolve sync-main` | fetch and merge `origin/<branch>` | no fetch and no merge; the commit of the inbox stamps stays |

The labels of `evolve ci classify` stay as they are (`go/internal/ciwatch/classify.go:24-28`).

## 7. The release push

### Issue

`evolve release` pushes the branch at once (`go/internal/phases/ship/landing/push.go:99`). It creates the GitHub release with no target (`go/internal/phases/ship/gitops.go:397`). The pipeline itself does not wait for GitHub CI (`go/internal/releasepipeline/release_run.go:261`).

### Gap

At `local`, the release is the only move of GitHub main. It must carry the GitHub CI gate, and a red release must leave GitHub main as it was.

### Solution

The release uses the GitHub adapters of the train, with a batch of one: the release commit (D17, D18).

```mermaid
sequenceDiagram
    participant C as console
    participant L as hub store
    participant G as GitHub
    C->>L: evolve release x.y.z: changelog, version, binary, release commit, no push
    C->>L: release profile on the release commit, green record
    C->>G: push the tip to release/vx.y.z, open the release PR
    G-->>C: required.yml verdict on the tip
    alt green
        C->>G: push the tip to main as a fast-forward
        C->>G: push the tag vx.y.z of the tip
        C->>G: gh release create vx.y.z --verify-tag
        G-->>C: release.yml tests the tag and runs goreleaser
        C->>G: settle: close each PR whose commits are on GitHub main
    else red
        C->>C: no tag, GitHub main stays; classify, then a local fix
    end
```

1. `evolve release <x.y.z>` at `local` writes the changelog, the version and the binary, and makes the release commit on the integration main. It pushes nothing.
2. The `release` profile runs on the release commit. The release goes on only with a green record.
3. The release PR: `GhCI.Open` pushes the tip to `release/v<x.y.z>` and opens one PR (`go/internal/integration/ghci.go:115`, `:133`).
4. `GhCI.Watch` waits for `required.yml` on the tip (`ghci.go:221`). A red verdict gets one rerun (`ghci.go:293`).
5. On green, `GitMain.FastForward` pushes the tip to GitHub main (`go/internal/integration/gitmain.go:29`). GitHub then marks the release PR merged (integration plan D11).
6. The tag `v<x.y.z>` of the tip goes up. Then `gh release create v<x.y.z> --verify-tag` runs, so GitHub cannot tag another commit.
7. `release.yml` tests the tag and runs goreleaser (`.github/workflows/release.yml:26-36`). The marketplace poll runs as today.
8. The settle closes each open PR whose commits are on GitHub main (section 9).

Today the publish skill requires that the green `required.yml` run is on `origin/main` (`skills/publish/SKILL.md:48-54`). At `local`, the release PR is that gate, and slice S5 changes the skill to match.

**The fix path on a red release (D19).** No tag goes up, and GitHub main stays at the last release.

1. Run `evolve ci classify pr:<N>` on the release PR.
2. If it exits 0, rerun the failed jobs one time.
3. Else, add the fix item `fix-release-red-<sha8>` to the inbox, and record the issue.
4. The fix lands locally, through the local landing.
5. Run the release again. `GhCI.Open` reuses the open release PR of the branch (`ghci.go:122`).

**Branch protection.** Today GitHub main has no required check (plan F2.13), so a direct fast-forward push works. The release PR works with step 2 of the protection too, because the required check then runs on the release PR before the fast-forward.

## 8. The inbox publish

### Issue

An inbox item reaches `main` through `evolve ship --class manual --paths ... --pr` and a PR (`go/cmd/evolve/cmd_ship_pr.go:96`), which is a GitHub write between releases.

### Gap

`evolve inbox add` writes only the file `.evolve/inbox/<ts>-<id>.json`. A tracked item still needs a commit on the integration main and the checks of the inbox lint.

### Solution

An inbox item is one unit of the local landing (D21).

1. The console commits the item on a console branch with `evolve ship --class manual`. At `local`, the ship pushes nothing (slice S1, the bootstrap).
2. The console records the unit by its branch with `evolve integration record --branch B (--reviewed | --class NAME)` (slice S1, the bootstrap). The record has the branch and no PR number. Its reference in the order, the ejection and the split is `BranchRef(branch)`, a stable negative number. The verb refuses a merge commit, and it refuses to run at `github`.
3. The local landing selects the tiers by path. A unit with only `.evolve/inbox/` paths runs only the inbox tiers: `evolve inbox lint` and `go test -count=1 ./internal/phasecoherence/`.
4. The window and boundary rules of ADR-0148 apply to the unit, as to a PR today.

## 9. The open PRs

On 2026-11-30, 83 console PRs had records, PR #1883 to PR #1973 (plan F2.3).

1. Slice S1 lands their commits locally, in one or more batches, at a boundary.
2. Each landed record gets `landed_local` and the main SHA. Each ejected record gets a brief and stays.
3. Each GitHub PR stays open until a release.
4. The release settle reads each record. A PR closes when GitHub main holds a composed commit with the same patch-id for each of its commits (`go/internal/integration/settle.go:76-86`).
5. A PR whose head moved after its record stays open. Its comment names the new commits, as today ([wave-operations](../operations/wave-operations.md), "The console PR train").

A unit recorded at `local` after slice S2 has no PR, so the release closes nothing for it.

## 10. The offsite copy

Between releases, the integration main and the console branches exist only in `.repo.git`. The store and `backups/` are on one volume, `/dev/disk3s5` (plan F2.17). The operator chooses the control (plan Q1).

| Option | What it does | Cost |
|---|---|---|
| O1 | Accept the risk, and release often | the age of the copy is the gap between releases |
| O2 | Push one backup branch, for example `backup/integration-main`, after each landing | a GitHub write between releases; no workflow starts on it |
| O3 | Write a `git bundle` of the hub refs to an offsite folder after each landing | an offsite folder that the operator names |
| O4 | Back up the host disk | not checked on this host |

No workflow starts on a push of a backup branch. `required.yml` starts on a push to `main` and `go-rewrite-phase-1`, `landing-pages.yml` starts on a push to `main`, and `release.yml` starts on `v*` tags.

## 11. T2b on the local landing

T2b of the 10x plan (PR #1967) is batch-and-promote through the integration stage. The plan names GitHub batch PRs. At `local`, each part of T2b maps to the local landing.

| T2b part | At `local` |
|---|---|
| A batch of four verified changes moves main once. | A local landing of up to four lane records fast-forwards the integration main one time. |
| A failed batch halves and verifies again. | The split of section 4, with the `batch` profile in place of GitHub CI. |
| BatchStop, the bisection budget, the flake tolerance | The same, on local verdict records. |
| p_int and T from T0 | Each verdict record holds its time and its outcome, so T0 reads them with no GitHub call. |
| Promote | A fast-forward of the integration main. A release is a separate promote to GitHub. |
| Shadow first, enforce on a verified green shadow record (Q1) | The same rule for lane landings (D22). The console landing goes to `local` at once (plan section 5). |

T5b of the 10x plan puts portable packages on Linux runners. At `local`, such runners are also a control for the Linux gap of section 5 (plan Q4).

## 12. Guards

| Rule | Guard | State |
|---|---|---|
| Commit and push only through `evolve ship` | the ship guard (`go/internal/guards/ship.go:19`, `:51-55`) | exists |
| At `local`, no GitHub write between releases | `TestTrainAtLocalSourceFetchesNothingFromOrigin`, `TestIntegrationBatchLocalJourney` and `TestShipManualAtLocalSourceCommitsWithoutPush` | exists (S1) |
| Main moves only by a fast-forward from the planned base | the head check (`batchpr.go:228-236`) and `TestLocalMainFastForwardRefusesMovedBase` | exists (S1) |
| No wave launches at a local main with no green strong record of the head | `TestWaveNextAtLocalLaunchNeedsAGreenStrongHeadRecord` | exists (S3f) |
| GitHub main moves only to a tip that is green on its release PR | the release tests of slice S5, named in section 8.1 of the plan | planned |
| The local floor has one home | the tier table, and `TestLocalLandingRunsPackOncePerBatch` for the pack | the test exists (S1); the tier table is planned |

## 13. Limits

- No local tier runs a Go test on Linux. A test that fails only on Linux shows at the release PR.
- Between releases, landed work has one copy on one disk, until the operator chooses a control.
- The time of the local floor depends on the load of the shared host. No local floor time is measured yet.
- A local verdict is as good as the local toolchains. A patch release of Go can differ from the one that `setup-go` picks.
- The design does not change the review rules of a record, and it does not change `release.yml`.
- A test can prove that the landing path makes no GitHub call. It cannot prove that the local floor finds each red that GitHub CI finds. Each release PR checks that.
