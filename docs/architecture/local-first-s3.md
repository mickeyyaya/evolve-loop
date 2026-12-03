# Local-first slice S3: lanes land on the local main with no push

> [ADR-0177](adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md) · plan: [local-first-integration-2026-12](../plans/local-first-integration-2026-12.md), slice S3 · parent spec: [local-first-integration](local-first-integration.md) · research: plan section 2 and section 3 below.
>
> This file is the spec of record for slice S3. S3 has four parts: the resolver in each reader, the lane landing at `local`, the closeout unit and the T2b shadow at `local`. The parent spec holds the integration main, the local landing, the local floor and the release push. Slice S4 holds the main state at `local`, and its design is in the worktree `cl-local-first-s4`. The T2b spec is `docs/architecture/throughput-t2b.md` in the worktree `cl-10x-t2b-batch-promote`, not yet on `main`.
>
> **Status:** slice S3a is built, 2026-12-01. It is the safety slice of section 9.1. It adds `internal/mainsource`, the verb `evolve integration main-source set` and the censuses. It also refuses each push-only run and each cycle door at `local`. Slice S3b is built, 2026-12-02, with `HubTarget` and the plane lock. Slice S3e is built, 2026-12-02, and so is slice S3f.
>
> **Slice S3c:** built, 2026-12-02. At `local`, the sync readers, the recovery readers, the curate step and the branch sweep run no remote command. `Main.Refresh` has its first caller. S3-T9 covers the proof step only (`TestMovedMainAtLocalRunsNoProofAgainstOrigin`). Slice S3g owns its open ship half (push and mainsync fetch at `local`).
>
> **Slice S3d:** built, 2026-12-02. It adds the closeout unit, the ratchet unit and the refusal of `evolve checkpoint save --push` at `local`. Two parts of S3d wait for the operator: the entry `bookkeeping` in `reviewClasses`, and the destination `DossierPending` in `internal/core/cycle_closeout.go`.
>
> **Slice S3g:** open for the console. It owns the ship half of S3-T9 (TestMovedMainAtLocalRebasesWithoutFetch and any fetch guard on the protected `landing/push.go`).
>
> S3 builds on the local S1b commit `2269acae41` (branch `cl/local-first-s1b`), which holds the S1 commit `4c7b5fe4b0` and S1b. Neither commit is on `origin/main`. The worktree `cl-local-first-s3` starts at `4c7b5fe4b0`, so slice S3a starts from `2269acae41`. Section 13 gives the fix of each finding of the round-1 review.
>
> **Terms used throughout:**
> - **Integration main, plane, main source, local landing, verdict record:** as in the parent spec.
> - **Resolver:** the one function that gives a reader the main ref of the main source, and the refresh of that ref.
> - **Reader:** a code path that reads, fetches, pushes or compares with GitHub main or with the remote `origin`.
> - **Lane landing:** the last step of the cycle ship of one fleet lane. It moves the integration main to the lane commit.
> - **Target:** the strategy that a lane landing uses to publish its commit. `RemoteTarget` pushes to GitHub. `HubTarget` fast-forwards the plane. Both are design names.
> - **Unit:** one record of the local landing. A branch unit has a branch and no PR number (plan section 6.1, the bootstrap).
> - **Closeout unit:** a branch unit that carries the dossier files and the retrospective files of finished cycles (plan D26).
> - **Strong record:** a verdict record of the profile `batch`, `boundary` or `release` (T2b spec, terms).
> - **Lane record:** a verdict record of the profile `lane`, which a lane landing writes. It is not a strong record.
> - **Door:** a code path that builds the ship phase or calls `ship.Run`. Section 5.9 lists each door.
> - **Writer:** a code path that writes to GitHub or calls it: a `git push` or a `gh` command.
> - **Census:** a table of the files that hold a reader, a writer or a door, each with its disposition. A source scan test keeps each table true.

## Table of contents

1. [Request and goals](#1-request-and-goals)
2. [How a lane lands, today and at local](#2-how-a-lane-lands-today-and-at-local)
3. [The problem, with evidence](#3-the-problem-with-evidence)
4. [Options, scored](#4-options-scored)
5. [The design](#5-the-design)
6. [Safety invariants](#6-safety-invariants)
7. [Dependencies on slice S4](#7-dependencies-on-slice-s4)
8. [Red-first acceptance tests](#8-red-first-acceptance-tests)
9. [Build slices](#9-build-slices)
10. [The gate to the 10x measures](#10-the-gate-to-the-10x-measures)
11. [Limits](#11-limits)
12. [Open questions](#12-open-questions)
13. [Round-1 review](#13-round-1-review)

## 1. Request and goals

The operator ruled on 2026-11-30 that GitHub receives a change "Only when official release" (ADR-0177, Context). The plan gives slice S3 this scope: "Lanes on the local main: the resolver in each reader, a lane landing with no push, the closeout unit (D26), the T2b shadow at `local`" (plan section 6.1). S3 needs S4, because each lane ship reads the main-red stop (plan section 7).

S3 is the gate to the waves. The policy of the plane holds `integration.main_source: local`, so `evolve wave next` refuses each wave (section 3, S3-E1). No lane lands, and no T2b pool forms. So each shadow measure of the 10x plan waits for S3.

| Goal | Measure | Target |
|---|---|---|
| G1 of ADR-0177: no GitHub write between releases | `git push`, `git fetch` or `git ls-remote` with a remote, and `gh` calls, in one wave at `local`: the lanes and the boundary chain | 0, in the journey test S3-T18 |
| S3-G2: one resolver | reader rows of the census with the disposition of an S3 slice | 25 at the start, 0 after slice S3e |
| S3-G3: one way to move main | moves of the integration main by a lane that are not a fast-forward in the plane under the ship lock of the plane | 0 |
| S3-G4: no direct commit on main | commits on the integration main that no landing made: closeout, ratchet list, trivial ship, FAIL dossier | 0 from slice S3d |
| S3-G5: waves run | `evolve wave next` at `local` with the stage `shadow` | runs after slice S3f |
| S3-G6: each door reads the source | doors of the ship (section 5.9) that reach a git command of the ship at `local` with no resolve | 0 from slice S3a |
| S3-G7: each writer has an owner | writer rows of the census with the disposition of an S3 slice | 11 at the start, 0 after slice S3f |

G1, S3-G3, S3-G4 and S3-G6 are safety goals. They hold from the slice that wires them. S3-G5 is the gain, and it shows only after the last slice.

## 2. How a lane lands, today and at local

The table follows one lane from its start to its landing. The left column is the code of the S1b commit `2269acae41`. The right column is the design of this spec. At `github`, each step keeps the code of today.

| Step | Today, at `github` | At `local`, after S3 |
|---|---|---|
| Start | `laneStartRef` fetches `origin main` and bases the lane on `origin/main` (`go/internal/core/worktree.go:88-99`). | The lane bases on the SHA of `refs/heads/main`, from the source that the cycle read at its start. Nothing is fetched. |
| Verify | The ship floor runs inside the ship window (`go/internal/phases/ship/native.go:280-288`). | No change. |
| Check | `CheckFastForward` checks that `main` is an ancestor of the lane commit (`go/internal/phases/ship/landing/integrate.go:20-26`). | No change. |
| Catch-up | If `main` is behind `origin/main`, ship fast-forwards it first (`go/internal/phases/ship/landing_intent.go:91-121`). | No step. `refs/heads/main` is the integration main. |
| Publish | `push origin <commit>:refs/heads/main` (`go/internal/phases/ship/landing/push.go:95-100`). | `merge --ff-only <commit>` in the plane, under the ship lock of the plane. |
| Settle | `Integrate` fast-forwards the plane and logs a WARN on a failure, because origin holds the commit (`integrate.go:28-44`). | The fast-forward was the publish. A failure is a ship error, and main does not move. |
| Moved main | Ship fetches, syncs the plane, and the lane rebases onto `main` (`go/internal/phases/ship/shipwindow_sync.go:30-55`, `go/internal/core/ship_recovery.go:290-311`). | The lane rebases onto `main`. Nothing is fetched, and nothing syncs. |
| Record | none | A lane record of the commit (T2b R-LF.4). |

**A worked example: one closeout.** The head of the integration main is `7e3fd9f188`, "dossier: cycle-2741 closeout" (`git log` in `runtime`, 2026-12-01). It adds two files under `knowledge-base/cycles/` (plan F2.8). The publish of the loop made it with a `git commit` in the plane (`go/internal/dossier/write.go:73`). No landing verified it. Its one verdict record came later, from a run of the `batch` profile (S3-E1).

With slice S3d, the same pair goes into a commit on a branch `bookkeeping/closeout-<UTC time>`. The commit is built in a scratch index, so the plane does not change. The publish then writes a branch record with the review class `bookkeeping`. At the next boundary, the local landing composes the unit onto `refs/heads/main`, verifies it and fast-forwards the plane. The new head then has a strong record of its own.

## 3. The problem, with evidence

Each item has a source. The code reads are of the S1b commit `2269acae41`. The reads of `runtime` ran on 2026-12-01 at about 03:07Z (UTC) and again at 03:50Z. Each scan runs from the root of the repository.

**S3-E1** The policy of `runtime` holds `integration.main_source: local` (`.evolve/policy.json`, read at 03:07Z). `evolve wave next` refuses each wave at `local` (`go/cmd/evolve/cmd_wave_next.go:227-236`). `git rev-list --left-right --count main...origin/main` in `runtime` gave `18 1` at 03:07Z and at 03:50Z. The head `7e3fd9f188` has one green `batch` record, which ended at 03:06:36Z with six tiers.
*Implication:* no wave runs now, so each lane measure and each T2b measure waits for S3.

**S3-E2** The lane refusal of S1 keys on `Options.MainSource`, and it reads an empty source as not `local` (`go/internal/phases/ship/gitops.go:36-43`, `:39`). Only `evolve ship` sets the source (`go/cmd/evolve/cmd_ship.go:85`, `:163-170`). Two constructions build the ship phase with no source: the cycle wiring (`go/cmd/evolve/cmd_cycle.go:603`) and the registry factory (`go/internal/phases/ship/ship.go:220-224`). They serve five doors: `evolve cycle run` and `evolve loop` (`cmd_cycle.go:368`, `go/cmd/evolve/cmd_loop.go:162`), and `evolve phase`, `evolve compose`, `evolve serve-phase` and `evolve plan-and-execute` (section 5.9).
*Implication:* at `local`, each of these doors reaches the push of GitHub main (`push.go:97`), and only `wave next` refuses. The S1 tests miss this, because they set the source by hand (`go/internal/phases/ship/local_source_test.go:16`, `:110`).

**S3-E3** The resolver of S1, `mainSourceOf`, is in package `main` (`go/cmd/evolve/cmd_integration_local.go:24-52`). S1b adds a second caller of its two helpers: `evolve integration rerun` calls `hubRootOf` and `policyMainSource` (`go/cmd/evolve/cmd_integration_rerun.go:39`, `:43`). S1b also pins `MainPlane` on a bare hub (`go/internal/integration/localmain_test.go:90`, `:105`). The lane readers are in `internal/core`, `internal/phases/ship`, `internal/mainsync`, `internal/inboxmover` and `internal/integration`, and no Go package can import package `main`.
*Implication:* the resolver needs a home in an internal package that does not import `integration`, because `integration` reads main too. S3a moves the two helpers, their S1b caller and their tests in one change.

**S3-E4** The parent spec lists 16 readers (parent spec, section 3). The scan below counts 44 non-test Go files that read, fetch or compare with GitHub main. It leaves out `internal/gitexec/`, which defines the helpers, and the test fixtures of `shiptest/`. The writers have their own scan (S3-E16).

```
grep -rln --include='*.go' -E 'gitexec\.RemoteMain|FetchOriginBranch\(|FetchMainArgs\(|"origin/|refs/remotes/origin|OriginMainRef|originMainRef\(|ls-remote|"fetch"|"pull"' go \
  | grep -v '_test.go$' | grep -v '/internal/gitexec/' | grep -v '/shiptest/' | wc -l
```

These lane-path readers are not in the list of 16:

- `go/internal/phases/ship/landing/resume.go:60`, `:77`: a resume reads and fetches `origin/<branch>`.
- `go/internal/phases/ship/worktree_ship.go:191` and `go/internal/phases/ship/postship.go:258`, `:261`: they compare with `origin/<branch>`.
- `go/internal/core/resume_base.go:65` and `go/internal/core/ship_recovery.go:299`: they compare with `origin/main`.
- `go/internal/landed/landed.go:108`, `:148`, `:201` and `go/internal/landed/untracked.go:47`: they read `plane.OriginMainRef`.
- `go/cmd/evolve/cmd_loop_dossiers.go:140` and `go/cmd/evolve/cmd_loop_wavesync.go:150`, `:196`: they compare with `origin/main`.
- `go/internal/looppreflight/basedivergence.go:50`: it fetches the branch from `origin`.

The boundary chain of each wave also writes to GitHub. The step `ratchet-tighten` is in the chain (`go/cmd/evolve/cmd_boundary.go:233`, `go/cmd/evolve/cmd_wave_compose.go:123`). It pushes a branch and opens a PR (`go/cmd/evolve/cmd_boundary_ratchet.go:251`, `:166`).
*Implication:* a list in a document goes out of date. The census needs a test that runs on each change.

**S3-E5** The lane landing pushes, then moves the plane. `pushLanding` pushes the commit to GitHub main (`landing_intent.go:243-249`). `settleLanding` then calls `Integrate` (`landing_intent.go:251-252`), which runs `merge --ff-only` in the plane. On a failure, `Integrate` logs a WARN and returns nothing (`integrate.go:36-41`).
*Implication:* at `local`, the fast-forward is the landing. Its failure must stop the ship.

**S3-E6** `LocalMain.FastForward` runs `merge --ff-only` in the plane and takes no lock (`go/internal/integration/localmain.go:27-39`). The lane ship holds the ship lock for its run (`worktree_ship.go:47`), and so does the dossier publish (`cmd_loop_dossiers.go:21-23`). The lock file is `<root>/.evolve/ship.lock` for each project root (`go/internal/adapters/flock/flock.go:15-17`), so two roots take two locks. The landing runs each git command in the project root of the ship (`go/internal/phases/ship/runner.go:28-33`), so `Integrate` runs its `merge --ff-only` there.
*Implication:* when lanes land at `local`, the local landing and a lane can move the integration main at the same time. A lock or a fast-forward that keys on the project root does not guard the plane.

**S3-E7** In fleet mode, a lane writes its dossier to the pending directory (`go/internal/core/cycle_closeout.go:116-127`). After the lanes, `publishPendingDossiers` commits each pair on the plane main (`cmd_loop_dossiers.go:31-53`, `write.go:57-87`). These commits are the 18 local commits of S3-E1. The CI router sends `knowledge-base/cycles/` to the Go suite and the landing suite (`.github/workflows/required.yml:85`).
*Implication:* each closeout commit leaves a head with no verdict record. Plan D26 asks for a unit instead.

**S3-E8** The shadow actor reads its base and its "landed" fact from `refs/evolve/integration-main` (`go/internal/integration/shadow_actor.go:17`, `:137`). Its refresh fetches GitHub main into that ref (`go/cmd/evolve/cmd_loop_driver.go:111`, `:182-189`). After a failed fetch, `heldBase` reads `refs/remotes/origin/main` (`cmd_loop_driver.go:191-203`).
*Implication:* at `local`, lanes land on `refs/heads/main`, so each shadow member reads "not landed", and the shadow base is the release mirror.

**S3-E9** The enforce merger uses `GhCI` and `GitMain` at each source (`go/cmd/evolve/cmd_integration_batch.go:49-59`).
*Implication:* the stage `enforce` at `local` opens PRs and pushes GitHub main.

**S3-E10** `VerdictRecord.sound` checks the schema, the commit, the verdict and the tiers, but not the profile (`go/internal/integration/localci.go:135-140`). `LocalCI.Watch` returns a stored verdict of each profile (`localci.go:79-93`). T2b asks S3 for a lane record (T2b R-LF.4).
*Implication:* if a lane record shares the file of a commit, the local landing reads it as the verdict of a base.

**S3-E11** At `shadow`, a lane lands itself (`go/internal/phases/ship/deliverable.go:76-78`). T2b BP17 keeps this at `local`. Plan D24 says that code landings at `local` stay at a boundary until T2b enforces. The T2b review left this conflict to the owner of the plan (`throughput-t2b.md:660`).
*Implication:* S3 must state which rule holds for lanes.

**S3-E12** A trivial ship runs from the project root (`gitops.go:81-89`). It commits on the current branch (`gitops.go:304`) and then pushes (`gitops.go:312`).
*Implication:* at `local`, a trivial ship in the plane commits on the integration main with no landing.

**S3-E13** The value `local` of S3-E1 is a staged edit. In `runtime`, `git status --short -- .evolve/policy.json` gave `M  .evolve/policy.json`, and the policy file of `HEAD` has no key `main_source` (03:50Z). The file is tracked: `.gitignore:91` holds `!.evolve/policy.json`. `policy.Load` gives an empty policy, so `github`, for a file that does not exist (`go/internal/policy/core.go:111-115`).
*Implication:* the plane holds the one copy of `local`. Each lane, dev and unit worktree holds a tracked copy with no key, so a reader that reads one of them reads `github`.

**S3-E14** When no worktree holds `main`, `hubRootOf` reads the policy of the project root (`cmd_integration_local.go:40-41`). The S1 test TestHubMainSource_UsesTheOwnPolicyWhenNoWorktreeHoldsMain pins this case. The hub declares `local` and is detached, and a unit reads `github` (`go/cmd/evolve/cmd_ship_mainsource_test.go:195-205`).
*Implication:* a detached plane turns `local` into `github` for each unit, and a ship from that unit pushes GitHub main.

**S3-E15** The cycle wiring loads the policy of the project root. On an error, it logs a WARN and continues with an empty policy (`go/cmd/evolve/cmd_cycle.go:554-557`). A `RoutingErr` of the wiring stops `evolve cycle run` and `evolve loop` with `exitRoutingRefused` (`cmd_cycle.go:259-262`, `cmd_loop.go:164-166`). A cycle that fails after its start commits a FAIL dossier, and outside the fleet it commits in the plane (`go/internal/core/cyclerun_epilogue.go:51`, `go/internal/core/cycle_closeout.go:116-127`, `write.go:73`).
*Implication:* a source read that copies the WARN leaves the source empty. A cycle that refuses only at ship spends its phases, and it commits on the integration main.

**S3-E16** The scan below finds 29 non-test Go files with 41 hits of `"push"`, `"gh"` or `GHIn(`. The boundary chain runs `inbox curate --apply` and `gc` (`go/cmd/evolve/cmd_boundary.go:236`, `:241`). The curate step runs `gh pr list` (`go/internal/cli/inboxcmd/cmd_inbox_curator.go:191`). The remote sweep of `gc` deletes GitHub branches at the stage `enforce` (`go/internal/gc/remotesweep.go:294`, `:301`). The verb `evolve checkpoint --push` pushes to `origin refs/checkpoints/*` (`go/internal/wtcheckpoint/push.go:13`, `go/cmd/evolve/cmd_checkpoint_verbs.go:98`).
*Implication:* the reader census does not see these writers, and the chain of a wave at `local` runs a `gh` command.

```
grep -rln --include='*.go' -E '"push"|"gh"|GHIn\(' go | grep -v '_test.go$' | grep -v '/shiptest/' | wc -l
```

**S3-E17** `git worktree list --porcelain` still lists a worktree whose directory is gone. We used a scratch bare hub with git 2.54.0 on 2026-12-01. The plane `runtime` held `main` and declared `local`, and a unit `console` held a branch. The list from `console` gave these results:

- After `rm -rf runtime`: three lines for `runtime`, `worktree .../runtime`, `branch refs/heads/main` and `prunable gitdir file points to non-existent location`.
- After a move of `runtime` to a new path: the same three lines.
- After the removal of a detached worktree: the line `detached` and the `prunable` line.
- After `git worktree lock` and the removal: the line `locked rebuild` and no `prunable` line.

The S1 parser `MainPlane` returns the path of the first entry with the line `branch refs/heads/main`, and it reads no other line (`go/internal/integration/localmain.go:41-56`). `policy.Load` gives an empty policy for a file that does not exist (`go/internal/policy/core.go:111-115`). `IntegrationMainSource` gives `github` for an empty value (`go/internal/policy/integration_main_source.go:20-21`).
*Implication:* when the directory of the plane is removed or moved, for example during a rebuild of `runtime`, a hub at `local` resolves to `github`. The `prunable` line alone does not find each missing plane, because a locked worktree does not get it.

**S3-E18** A `git worktree prune` removes the list entry of a plane whose directory is gone. Evolve runs it in these places:

- after a gc removal (`go/internal/gc/worktrees.go:624-627`);
- at each dispose of a scratch worktree (`go/internal/baseattr/attribute.go:144`);
- in the regen checkout (`go/cmd/evolve/cmd_integration_regen.go:52`);
- in the verb `evolve worktree prune` (`go/cmd/evolve/cmd_worktree.go:181-182`).

We used a new scratch bare hub with git 2.54.0 on 2026-12-01, with the layout of S3-E17. The plane declared `local` in a staged edit, as `runtime` does (S3-E13). We got these results from the unit `console`:

- After `rm -rf runtime` and `git worktree prune`, the list had 0 entries with `branch refs/heads/main`. The S1 resolver of the runtime binary, through `evolve integration rerun`, printed "integration.main_source is github" and exited 1.
- After `git worktree add runtime main`, the policy of the plane was `{}`, and the same verb printed the same line.
- After `git worktree remove --force runtime`, which is the standard rebuild, the list had 0 entries with `branch refs/heads/main`.
- Before these steps, `git config --local --replace-all evolve.mainSource local` from `console` wrote the key into the config file of the common dir (`hub.git/config:9-10`). After each step, `git config --local --get-all evolve.mainSource` from `console` gave `local`, with exit status 0.
- A worktree config with the value `github` made `git config --get` give `github`, and `git config --local --get-all` still gave `local`. With two values, `git config --get` gave only the last value, with exit status 0. A key that does not exist gave exit status 1. A config file with a bad line gave exit status 128 for `git config` and for `git worktree list`.
- The tracked `go/evolve` is the build of v23.3.0. Its blob `8ac21c1448` is the same on `378204b3ec` and on the tag `v23.3.0`. On a policy with the key, `go/evolve cli-routing show` stopped with `unknown policy key "integration"`, because its loader refuses each unknown key (`go/internal/policy/strict_keys.go:23-33` on the tag). Each guard hook uses `go/evolve` when `go/bin/evolve` is missing (`.claude/settings.json:10`, `:20`, `:30`, `:40`). The last change of `go/evolve` is the release commit `8d6c40178a`, and 7 of the last 8 commits that change it are release commits. No Go file of `v23.3.0` reads a key `mainSource`.

*Implication:* before the next official release, the key `integration.main_source` cannot be on `main`. After a prune or a re-add, a resolver that reads only the files of the worktrees or only the committed policy of `main` gives `github`. A value in the config file of the common dir stays through a prune, a removal and a re-add, and no released binary reads it.

**S3-E19** `evolve ship --push-only` reaches the remote at `local`. `validate` does not check the class of a push-only run (`go/internal/phases/ship/native.go:185`). `refusesLaneAtLocalSource` lets `manual` and `release` through (`gitops.go:39`). `runPushOnly` runs `diff --cached`, `fetch origin` and `rev-list`, and then `pushWithRepair` (`go/internal/phases/ship/pushonly.go:64-101`), which runs `push origin <branch>` (`landing/push.go:99`). `keepsBranchLocal` guards only `pushDirectBranch` (`gitops.go:32-34`, `:45-49`).

A ship that makes a commit writes it to the ship journal of its project root (`native.go:387-392`). Push-only accepts a commit of the journal as provenance (`pushonly.go:86-95`). The release runs `evolve ship --class release` with no `--push-only` (`releasepipeline.go:389`).

In the scratch hub of S3-E18, the plane declared `local`. The branch `cl/unit` was on `origin`, and `console` held one commit after it. The runtime binary of S1 ran `evolve ship --push-only --dry-run` from `console`, with `GIT_TRACE=2`:

- With the default class `cycle`, it exited 1. It ran 0 of the git commands `diff`, `fetch`, `rev-list` and `push`, and it wrote no text.
- With `--class manual` and with `--class release`, it ran `git diff --cached --quiet` and `git fetch origin +refs/heads/main:refs/remotes/origin/main +refs/heads/cl/unit:refs/remotes/origin/cl/unit`. Only the provenance check stopped it, because the commit was not in the journal (`pushonly.go:92-94`). The refs of `origin` did not change.

*Implication:* at `local`, a push-only run of the class `manual` or `release` fetches from `origin`, and a journaled commit gets to the push. A manual ship at `local` journals its commit and keeps it local. So the next push-only run sends that commit to GitHub between releases.

## 4. Options, scored

| Option | What it does |
|---|---|
| O1. A self-landing lane with a hub target | The lane ship keeps its gates and its intent. The push becomes `merge --ff-only` in the plane under the ship lock. Each reader asks one resolver. |
| O2. Lanes deliver, and the local landing lands them | At `local`, each lane writes a record and stops before main, as at `enforce`. The console lands the records at a boundary. This is a literal reading of plan D24. |
| O3. The hub store as a git remote | Add a remote that points at `.repo.git`. The lane pushes to it with no other change. |
| O4. Lanes stay on GitHub | Run the waves at `github` and the console at `local`. This is option (b) of plan Q3. |

Each score is from 1 (bad) to 5 (good). The scores are our judgment, and the reasons follow the table.

| Criterion | O1 | O2 | O3 | O4 |
|---|---|---|---|---|
| C1 Fit with ADR-0177: no GitHub write | 5 | 5 | 4 | 1 |
| C2 Safety: one writer, fail closed, no red main | 4 | 5 | 1 | 2 |
| C3 The T2b shadow measures true values | 5 | 1 | 4 | 2 |
| C4 Size of change | 3 | 2 | 4 | 5 |
| C5 Time from a green lane to main | 5 | 1 | 5 | 2 |
| **Total** | **22** | **14** | **18** | **12** |

- **O1.** C2 is 4, not 5: a lane lands with its own floor, not with the `batch` profile (T2b BP9). The boundary run and the release PR find a red that only the full profile shows. C4 is 3, because 25 files of the census move to the resolver.
- **O2.** C3 is 1. The shadow scores a decision against the landing of each lane (T2b BP21). If no lane lands itself, no score exists, and the bar of T2b cannot pass. C5 is 1: each lane waits for a boundary, and the next lane bases on an old main.
- **O3.** C2 is 1. A push into the store moves the ref of `main` and leaves the files of the plane old, as `update-ref` does (plan D5). The remote is host state outside the repository (plan section 4, design B).
- **O4.** C1 is 1: each lane push writes GitHub main. C2 is 2: two mains diverge (plan D23).

**Why O1 wins.** It is the only option that keeps both safety and the T2b shadow. The lane path of today stays, with one change at the publish. O2 is safer by one point, but it stops the shadow that the operator gated the 10x landing on (T2b section 1).

**What changes our mind.** If a lane landing turns the integration main red on a key that its own floor ran, O1 lets a red through. Then the lanes deliver as in O2 until T2b enforces.

## 5. The design

### 5.1 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| S3-D1 | A leaf package `go/internal/mainsource` holds the resolver. `Resolve(ctx, projectRoot)` returns a `Main` with the source, the ref and the short name. `mainSourceOf` calls it. | S3-E3, plan D2 | Keep it in package `main`: no internal reader can import it. Put it in `plane`: the resolver reads `policy`, and `plane` imports no package of this module today. |
| S3-D2 | `MainPlane` and `ErrNoPlane` move from `integration` into `mainsource`. `mainsource` parses `git worktree list --porcelain` in a pure function, which keeps the path, the branch and the `prunable` flag of each entry. `Plane` takes a git port and applies rule R7 (section 5.2). `LocalMain` passes its own `Repo.Git` to it, so `LocalMain.FastForward` also refuses a missing plane. | `localmain.go:12`, `:41-56`; `integration` reads main, so the resolver cannot import it; S3-E17 | A second copy in `mainsource`: two homes for one lookup. A `Plane` with its own git runner: `LocalMain` then bypasses its injected `Repo.Git`. |
| S3-D3 | `Resolve` reads the policy of the plane and of no other worktree, by the one rule of section 5.2. It returns an error for a policy that does not load, an unknown value and a failed worktree list. It returns `ErrPlaneMissing`, and reads no policy, for a plane that is prunable or whose path is not an existing directory. It returns `ErrNoPlane` for a store with no plane where a durable declaration or a worktree declares `local`, or a worktree has an unknown declaration. At `local`, no reader falls back to `github`, to `HEAD` or to an old ref. At `github`, `laneStartRef` keeps the code of today. | Invariant I2; S3-E13, S3-E14, S3-E17; round-2 review, the HIGH finding; `worktree.go:90-93` returns `HEAD`; `cmd_loop_driver.go:196` reads `origin/main` after a failed fetch | The policy of the project root when no worktree holds `main`, as S1 does: a detached plane then reads `github` (S3-E14). The main working tree of a store with no plane (round 1): a detached linked worktree can declare `local` while that tree reads `github`. An error for each store with no plane: each repository whose default branch is not `main` then stops at `github`. |
| S3-D4 | Slice S3c adds `Main.Refresh` with its first caller. `Main.Refresh` fetches `origin main` at `github`, with the retry of today. At `local`, it runs no git command. | Plan D2 | A fetch at `local` too: it reads the release mirror, and it fails with no network. |
| S3-D5 | A source scan test holds the census. It lists each non-test Go file that names the remote `origin` or GitHub main, with a disposition. An unlisted file fails the test, and so does a row with no hit. | S3-E4; the scan of `go/internal/phases/ship/landing/sourcescan_test.go` is the model | A table in this spec only: it was out of date before a slice ran (S3-E4). |
| S3-D6 | The ship resolves the source itself. `resumeFirst` calls `resolveMainSource`, which calls `mainsource.Resolve` on `ProjectRoot` for each run, whatever door built the phase (`native.go:159-182`, `:217-227`), and `refuseAtResolvedSource` refuses at `local`. A resolve error refuses the ship before any git command of the ship. `Options.MainSource` and a new `Config.MainSource` hold the source that the caller read at its start. When that value is not empty and differs from the resolved source, the ship refuses with `ErrMainSourceChanged`. | S3-E2; round-1 review, the CRITICAL finding | Set the source at each door: a new door that forgets it pushes, and the round-1 design missed five doors. Read an empty source as `github`, as S1 does (`gitops.go:39`): the registry factory then pushes. |
| S3-D7 | `laneStartRef` takes the `Main` of the cycle wiring (S3-D24). With no `Main`, it asks the resolver. At `local`, it returns the SHA of `refs/heads/main` and fetches nothing. At `github`, it keeps the code of today: the default branch of `origin/HEAD`, `HEAD` when `origin` has no URL, and `integrationHead` (`worktree.go:88-150`). | Plan test `TestLaneStartRefIsIntegrationMainAtLocal` | The ref name `main`: the base can move between the read and `git worktree add`. |
| S3-D8 | The `landing` package gets a target port with `RemoteTarget` and `HubTarget`. `RemoteTarget` holds the code of today. `HubTarget` publishes by `merge --ff-only` in the plane and has no push. | Option O1, S3-E5 | A source check inside `Push`: each new caller must repeat it. A wrapper that refuses `push` in the git runner: the code has more than one runner (section 11). |
| S3-D9 | At `local`, a failed fast-forward is a transient ship error, and main does not move. The intent unwinds as after a failed push (`unwindUnlessResumable`, `landing_intent.go:286-298`). | Invariant I3, S3-E5 | A WARN, as `Integrate` logs today: the ship then reports a landing that did not occur. |
| S3-D10 | Each writer of `refs/heads/main` at `local` holds the ship lock of the plane, `flock.ShipLockPath(plane)`: the lane landing, `LocalMain.FastForward` and the release commit of S5. `HubTarget` runs `merge --ff-only` in the plane, after it checks that the `HEAD` of the plane is `refs/heads/main`. A lane whose project root is the plane holds that lock already (`worktree_ship.go:47`), so it does not take it again. Else the order is the lock of the project root, then the lock of the plane. | Invariant I5, S3-E6 | A new lock file: two locks for one ref can deadlock. The lock of the project root: two roots take two locks (S3-E6). |
| S3-D11 | At `local`, the moved-main path runs no sync. The lane rebases onto `main` (`ship_recovery.go:407`), and `refuseUnprovenAhead` does not run. Each commit of the integration main is landed. | Plan test TestMovedMainAtLocalRebasesWithoutFetch | A proof against GitHub main: GitHub main is the release mirror, so each commit reads as unproven. |
| S3-D12 | `ErrLanesNeedSliceS3` stays for the class `cycle` until slice S3f. Then it stops for `cycle` when the target is `HubTarget`. The class `trivial` stays refused at `local`, under a new reason `ErrTrivialAtLocalSource` (S3b). | S3-E12, invariant I6; round-1 review, finding 9: the main-red stop of the ship reads GitHub CI until R-S4.3 | A lift in S3b: until S3f, `evolve cycle run` then lands on a local main that the stop cannot see as red, and it calls `gh`. A trivial ship through `HubTarget`: it commits in the plane, so main moves with no lane check. |
| S3-D13 | At `local`, the dossier and retrospective publish writes no file in the plane and moves no ref of `main`. It builds one commit for each pair in a scratch index. At `local`, `dossierDestination` gives `DossierPending` for each cycle, so one publish path builds each unit. | Plan D26, S3-E7; a cycle outside the fleet commits its dossier at once (`cycle_closeout.go:126`) | A direct commit and then a verify: each publish costs a full floor run outside the queue. |
| S3-D14 | The publish appends to the open closeout unit, or starts one on `refs/heads/main`. It moves the unit branch, writes the branch record, then removes the pending copy. | Plan D26; `RecordBranch` (`go/internal/integration/branchrecord.go:89-111`) | A unit for each cycle: one landing step and one prefix test for each closeout. |
| S3-D15 | A new review class `bookkeeping` covers a change only when each path is under `dossier.Home` or `recoveryretro.DocsHome`. It joins `reviewClasses`. | `go/internal/dossier/sweep.go:18`, `go/internal/recoveryretro/lesson.go:9`, `cmd_integration_batch.go:38-40` | `core.BoundaryOwned`: it also covers `.evolve/inbox/`, so an inbox item can land with no review. |
| S3-D16 | At `local`, `ratchet-tighten` commits its lists on its branch and records the branch with the class `ratchet-lists`. It runs no `gh` and no push. | S3-E4; `RatchetListsClass` (`go/internal/integration/consolepr.go:19`) | A refusal of the step at `local`: the size ratchet then stops at each boundary. |
| S3-D17 | At `local`, the held base copies `refs/heads/main` to `refs/evolve/integration-main` with `update-ref`. It fetches nothing. | S3-E8 | Read `refs/heads/main` in place of `PrivateMainRef`: the shadow then sees each lane landing in the middle of a flush, and its base moves under it. |
| S3-D18 | `LaneBatcher.cut` and `PlaneOf` read the `Main` that the pool injects (S3-D30). At `local`, they cut from `refs/heads/main` and sync nothing. | Parent spec, row 11; `lanebatcher.go:45`, `go/internal/integration/record.go:230`, `go/internal/integration/sync.go:22` | Leave them to T2b slice S5: the change is one ref for each, and the census stays one table. |
| S3-D19 | At `local`, `wave next` and the loop driver refuse the stage `enforce` until T2b slice S5 wires `LocalCI` and `LocalMain` into the enforce merger. | S3-E9, invariant I7 | Accept `enforce`: the merger pushes GitHub main (S3-E9). |
| S3-D20 | Each reader that judges the integration main treats a record that is not strong as absent. This covers `LocalCI.Watch`, `LocalPeek.Watch`, the stop of S4 and A6. | S3-E10, T2b BP9 | A separate directory for lane records: two paths for one fact. |
| S3-D21 | After a lane lands at `local`, ship writes a lane record of the commit: the tiers of its floor, and the verdict `green`. It never replaces a record. | T2b R-LF.4 | No lane record: the T2b score then cannot tell a lane landing from a commit with no run (T2b AT24). |
| S3-D22 | At `local`, `wave next` refuses only for `enforce`, for PR operands in the chain, and for a head with no green strong record. | Plan D23 ends; invariant I4; the step `pr merge` is a GitHub write (`cmd_boundary.go:230-232`) | Keep the refusal until S5: lanes wait for the release work, with no reason. |
| S3-D23 | Plan D24 holds for console units. At `local` and `shadow`, lanes land themselves inside the ship window, as they do at `github` today. | S3-E11, T2b BP17 | Lanes at a boundary only: that is option O2 (section 4). |
| S3-D24 | The cycle wiring resolves the source once, in `wireOrchestratorDeps`. A resolve error returns `RoutingErr`, with no WARN and no default. Until slice S3f, `evolve cycle run` and `evolve loop` refuse a run at `local` with `ErrLanesNeedSliceS3`, after the wiring and before any phase. `evolve cycle reaudit` uses the same wiring but runs no ship, so only a resolve error stops it. The wiring gives the resolved `Main` to the ship (`Config.MainSource`) and to core, through an option that `laneStartRef` reads. | S3-E15; round-1 review, findings 4, 5 and 6 | A WARN and an empty policy, as for the routing policy (`cmd_cycle.go:555-557`): the source stays empty until ship. A refusal at ship only: the phases spend their budget, and the FAIL dossier commits on main (S3-E15). A second resolve in `laneStartRef`: one cycle can then see two sources. |
| S3-D25 | Two more source scan tests join the reader census. The writer census lists each file with `"push"`, `"gh"` or `GHIn(`. The door census lists each file that builds the ship phase or looks it up by name. An entry table lists each exported function of package `ship`. Each row holds its hit count and one disposition. | S3-E2, S3-E16; round-1 review, findings 1 and 8 | A guard in the process runner: the code has more than one runner (section 11). One census for readers and writers: a push then hides under a reader disposition, as the checkpoint push did in round 1. |
| S3-D26 | After the next official release, the key `integration.main_source: local` lands on `main` as a policy unit, through the local landing. Then the committed key is the long-term home of the source, and the hub declaration of S3-D28 must agree with it. | S3-E13, S3-E18; round-1 review, finding 11; round-3 review, HIGH finding 1 | Keep the staged edit only: a worktree that checks out `main` while the plane is detached becomes the plane, and it reads `github`. Land the key before the release: each guard hook that uses the tracked `go/evolve` of v23.3.0 then stops on an unknown key (S3-E18). |
| S3-D28 | From S3a, the resolver reads two durable declarations of the source, as well as the policy of the plane. The hub declaration is the key `evolve.mainSource` in the config file of the git common dir. Only the new verb `evolve integration main-source set` writes it, with `git config --local --replace-all`. The committed declaration is the key `integration.main_source` in `refs/heads/main:.evolve/policy.json`. Section 5.2 gives the order and the rules: each disagreement and each declaration that does not read is an error, never `github`. Before the local landing lands S3a, the console runs the verb with `local` on the hub. | S3-E18, S3-E13; round-3 review, HIGH finding 1 | Read only the committed policy of `main`: before the release it has no key, so a prune or a re-add still gives `github` (S3-E18). A new file in the common dir: it needs its own atomic write and parser, and git already locks and parses its config. A second tracked file that the strict loader does not read: a landing can change it, and one setting gets two committed homes. `git config --get`: a worktree config or a second value then decides (S3-E18). |
| S3-D29 | At `local`, `validate` refuses each push-only run with `ErrPushOnlyAtLocalSource` ("no push target"), for each class and for a class that is not valid. The check comes after the resolve and before `refusesLaneAtLocalSource`, so the run makes no git command of the ship. No slice lifts it. The release does not use push-only (`releasepipeline.go:389`). | S3-E19; parent spec, row 4; round-3 review, HIGH finding 2 | A check in `runPushOnly`: the stages of `runStages` and `diff --cached` run first (`native.go:233-248`, `pushonly.go:65`). Let `keepsBranchLocal` cover push-only: the ship then reports success for a run that did nothing. Leave it to S2: no S2 test covers it (plan section 8.1), and S3a changes this check already (`gitops.go:32-43`). |
| S3-D27 | At `local`, `inbox curate` runs no `gh` command, and the gc remote sweep does not run (S3c). `evolve checkpoint --push` refuses (S3d). The `pr` verbs of `landcmd` refuse (S3f). | S3-E16, invariant I1 | Leave them to the journey test: S3-T18 then fails with no owner of the fix. Run the remote sweep at `local`: it deletes GitHub branches between releases. |
| S3-D30 | The loop driver resolves the source once for each pool, in `productionDriver`. It gives the resolved `Main` to the held base (the start and each `Refresh`), to `LaneBatcher.Main` and to `PlaneOf`. No consumer of the pool resolves the source again. An operator change of the declaration takes effect at the next pool. This is the rule of S3-D24, stated for the pool. | S3-D24; round-1 review, finding 2; `TestPoolAdmittedAtGithubKeepsGithubWhenTheDeclarationFlipsToLocal` | A resolve in each cut and each sync. A pool that starts at `github` can then cut from local main after an operator change. It still pushes to GitHub main. |

S3-D20 must land with S3-D21 or before it. Else a lane record reads as the verdict of a base (S3-E10).

### 5.2 The resolver

The resolver reads the policy of the plane, and of no other worktree. It also reads the two durable declarations of S3-D28, which a prune, a removal or a re-add of the plane does not change (S3-E18).

One rule finds the plane. `Resolve` parses `git worktree list --porcelain`, which it runs in the project root, and it takes the first row of R1 to R5 that matches. R8 and R9 apply to the durable declarations before R2 to R4. For the plane of R2, R7 applies first. R6 then applies to the plane of R1 or R2, and R9 and R10 apply to the plane of R2.

| Row | Case | Plane | Result |
|---|---|---|---|
| R1 | The project root and each parent directory have no `.git` entry | the project root | the source of its policy. No git store exists, so no git command can reach a remote. |
| R2 | A worktree holds `refs/heads/main` | that worktree | the value of the declarations (below), or `github` when no declaration has a value |
| R3 | No worktree holds `main`, no durable declaration gives `local`, and each worktree has a known declaration that is not `local` | none | `github` |
| R4 | No worktree holds `main`, and a durable declaration gives `local`, or a worktree declares `local` or has an unknown declaration | none | `ErrNoPlane` |
| R5 | `git worktree list` fails | none | the error |
| R6 | The policy of the plane does not load, or it holds an unknown value | the plane | the error |
| R7 | The list marks the worktree of R2 `prunable`, or its path is not an existing directory, and the durable declarations do not agree on `github` | that worktree | `ErrPlaneMissing`. `Resolve` does not read its policy. When the hub declaration or the committed policy of `main` resolves to `github`, `Resolve` returns `github` with no plane and does not read the plane. |
| R8 | A durable declaration does not read or does not parse, or its value is not `github` or `local` | none | the error |
| R9 | Two declarations give different values, or the hub declaration has more than one value | the plane of R2, or none | `ErrMainSourceConflict` |
| R10 | The plane declares `local`, and no durable declaration has a value | that worktree | `ErrMainSourceNotDurable` |

A worktree has an unknown declaration when one of these is true:

- its policy does not load;
- the list marks it `prunable`;
- its path is not an existing directory.

R3 keeps `github` for each repository whose default branch is not `main`, and for a clone on a feature branch. R4 holds the case of S3-E14: a detached plane that declares `local` stops each reader. Only R1 reads the policy of a project root that is not the plane, and only when no git store exists. S1 reads the project root on each `ErrNoPlane` (`cmd_integration_local.go:32-44`), so R3 and R4 replace that fallback.

R7 holds the case of S3-E17: the plane directory was removed or moved after `git worktree add`. `policy.Load` reads a missing file as an empty policy, so a read of the missing plane gives `github`. R7 stops each reader before that read. R7 has one exception: a durable declaration that resolves to `github`. That answer does not need the plane. So a stale entry of the plane does not block a ship, a cycle or a lane start at `github`.

A durable `local`, and no durable declaration, still give `ErrPlaneMissing`. R7 checks the directory and the `prunable` flag, because a locked worktree with no directory has no `prunable` line. R4 holds the same case for a worktree that does not hold `main`. A removed worktree that declared `local` has an unknown declaration, so the result is `ErrNoPlane`, not `github`.

**The declarations.** A prune removes the list entry of the plane, and a re-add from `main` gives a plane policy with no key (S3-E18). So the plane declaration alone cannot hold `local`. The resolver reads three declarations in this order:

| Order | Declaration | Home, and how `Resolve` reads it | Writer | After a prune, a removal or a re-add of the plane |
|---|---|---|---|---|
| 1 | Hub | the key `evolve.mainSource` in the config file of the git common dir, read with `git config --local --get-all` | the verb `evolve integration main-source set` | stays |
| 2 | Committed | the key `integration.main_source` in the blob `refs/heads/main:.evolve/policy.json`, found with `git rev-parse --verify --quiet`, read with `git cat-file blob` and parsed by `policy.Parse` | a policy unit after the next official release (S3-D26) | stays |
| 3 | Plane | the key `integration.main_source` in the working `.evolve/policy.json` of the plane of R2 | an edit in the plane | goes with the plane |

The order is the precedence. The first declaration with a value gives the source. Each other declaration with a value must give the same value, else the result is `ErrMainSourceConflict` (R9). A declaration with no key has no value, so it does not disagree.

Exit status 1 of `git config` means no hub value, and each other exit status except 0 is an error (R8). A store with no `refs/heads/main`, or a `main` with no policy file, has no committed value. A declaration that does not read is an error (R6, R8). No row gives `github` for a disagreement or for a declaration that does not read.

The plane declaration alone cannot give `local` (R10), because a prune or a re-add removes it. So a hub at `local` needs the hub declaration until S3-D26 lands, and the committed key after it. `--local` reads only the config file of the common dir, from each worktree. `git config --get` also reads the worktree config and gives only the last of two values (S3-E18), so the resolver does not use it.

| Field or method of `Main` | `github` | `local` |
|---|---|---|
| `Source` | `policy.MainSourceGitHub` | `policy.MainSourceLocal` |
| `Ref` | `refs/remotes/origin/main` | `refs/heads/main` |
| `Name`, for a message or a range | `origin/main` | `main` |
| `Refresh(ctx, git)`, added by S3c | `FetchOriginBranch` of `main`, with its retry (`go/internal/gitexec/fetch.go:42`) | no git command |
| `Plane` | the plane of R1 or R2, or empty (R3) | the plane of R1 or R2 |

These names are design names. The package imports `policy`, `paths` and `gitexec` only. It exports a pure parser of the worktree list, which keeps the `prunable` flag, and `Plane(ctx, git)`, which takes a git port and applies R7 (S3-D2). An import-graph test keeps `integration` out of it.

### 5.3 The census

The census tests live in `mainsource`. Each test scans the non-test Go files under `go/`, and each file with a hit needs one row. A row holds the file, its hit count and one disposition. A new hit in a listed file changes the count, so the test fails until the row changes. A row with no hit fails as stale.

**Readers.** The patterns are those of S3-E4.

| Disposition | Meaning | Files on `2269acae41` |
|---|---|---|
| `S3a` to `S3e` | The slice of this spec that moves the file to the resolver | 25 (section 5.5) |
| `github-path` | Each hit runs only when the resolver gives `github`. The row names the test that proves that the `local` path runs no remote command. | 0 |
| `resolver` | The package `mainsource`, the one home of the spelling of GitHub main | 0; S3a adds 1 |
| `S1` | A GitHub adapter of the train, which `github` still uses (`gitmain.go`, `mainsync.go` of `integration`) | 2 |
| `S2` | The dev worktree and the push-only ship (parent spec, rows 3 and 4). S3a refuses the push-only ship at `local` (S3-D29), so the row of `pushonly.go` becomes `github-path` in S3a, with S3-T2 as its test. | 2 |
| `S4` | The loop poll of GitHub CI (`go/cmd/evolve/main_ci_poll.go`) | 1 |
| `release` | The release path of S5: `rollback.go`, `marketplacepoll.go` | 2 |
| `gc` | A gc reader that compares work with GitHub main. At `local` it keeps more, because GitHub main is behind. The GitHub deletes of the remote sweep are in the writer census. | 10 |
| `constant` | The definition of `plane.OriginMainRef` | 1 |
| `not-main` | A hit that is not a read of main: the cloud launch reads the upstream of a branch | 1 |

When a slice moves a file to the resolver, the file either loses each hit, or it keeps only the hits of its `github` path. In the first case, the slice deletes the row. In the second case, the row becomes `github-path`. So the count of rows with an S3 disposition is the progress of S3, and it is 0 after slice S3e.

**Writers.** The pattern is that of S3-E16. Each disposition says what holds at `local`, and the slice that makes it hold.

| Disposition | Files | Count |
|---|---|---|
| `S3b` | `landing/push.go`: `HubTarget` does not call the push. The push-only caller (`pushonly.go:100`) has the owner S3a: `validate` refuses each push-only run at `local` (S3-D29). | 1 |
| `S3c` | `cmd_inbox_curator.go` and `gc/remotegh.go`: no `gh` command at `local` (S3-D27). `Main.Refresh` with its first caller (S3-D4) | 2 |
| `S3d` | `cmd_boundary_ratchet.go` (S3-D16) and `wtcheckpoint/push.go`: no push and no `gh` command at `local` | 2 |
| `S3e` | `integration/ghci.go`, `gitmain.go` and `record.go`: the enforce merger refuses at `local` (S3-D19) | 3 |
| `S3f` | `landcmd/cmd_pr.go`, `cmd_pr_boundary.go` and `cmd_pr_window.go`: the `pr` verbs refuse at `local` | 3 |
| `port` | `cmdutil/gh.go`: the `gh` port, whose callers have rows | 1 |
| `S1` | `cmd_ship_pr.go`: `--pr` refuses at `local` (`cmd_ship.go:124-131`) | 1 |
| `S4` | `cmd_loop_wavesync.go`, `ciwatch/classify_source.go` and `ciwatch/ghfetcher.go` (R-S4.2 to R-S4.4) | 3 |
| `S2` | `cmd_worktree_dev.go` and `gccmd/cmd_gc_devwt.go`: the dev worktree | 2 |
| `release` | `cmd_release_promote.go`, `gh release create` in `phases/ship/gitops.go`, `releasepreflight.go` and `rollback.go` | 4 |
| `operator-read` | `cmd_branches.go` and `cmd_status.go`: a read of an operator verb that is not in the chain | 2 |
| `not-a-call` | a flag text (`cmd_checkpoint_verbs.go`), `stash push` (`core/boot_preflight.go`), a guard parse (`guards/ship.go`), a step label (`landing/landing.go`) and a fake `gh` for tests (`gctest/gctest.go`) | 5 |

The 11 rows with an S3 disposition keep their hits for the `github` path, so each one becomes `github-path` when its slice lands.

**Doors.** The pattern finds each file that builds the ship phase or looks up a phase by name. It finds 10 files on `2269acae41`: 7 with the disposition `door` and 3 with `name-check` (section 5.9).

```
grep -rln --include='*.go' -E 'ship\.New\(|ship\.Run\b|NewWithDefaultRunner|registry\.Register\(string\(core\.PhaseShip\)|registry\.For\(|ResolveRunner\(' go \
  | grep -v '_test.go$' | wc -l
```

**Entries.** A fourth table lists each exported function and each exported method of package `ship`. The disposition `entry` marks a function that runs a ship: `Run` (`native.go:151`) and `(*Phase).Run` (`ship.go:93`). A new exported function fails the test until it has a row. S3a reads each other function and gives it the disposition `no-ship`.

### 5.4 The lane landing at local

```mermaid
flowchart TD
    S["lane start: base on the SHA of refs/heads/main, no fetch"] --> K{"main-red stop holds (S4 source)"}
    K -- "yes" --> R["refuse the landing, as today"]
    K -- "no" --> V["ship floor in the ship window"]
    V --> F{"main is an ancestor of the lane commit"}
    F -- "no" --> M["moved main: rebase onto main, no fetch, verify again"]
    M --> V
    F -- "yes" --> J["journal the commit and write the landing intent"]
    J --> L["hold the ship lock of the plane; HubTarget: merge --ff-only in the plane"]
    L -- "fails" --> U["ship error; main stays; unwind the intent"]
    L -- "moves" --> W["write the lane record; mark the intent complete"]
```

`HubTarget` reuses the body of `Integrate`, which resets `go/evolve` and then runs the fast-forward. It runs both in the plane, not in the project root, after it checks that the `HEAD` of the plane is `refs/heads/main` (S3-D10). The reset stays, because a dirty `go/evolve` in the plane can block the fast-forward (`integrate.go:29-33`). `HubTarget` returns the error that `Integrate` logs today. `Integrate` keeps its WARN for `RemoteTarget`, and both call one function for the fast-forward.

At `local`, these steps change:

- `Admit` of a resume (`resume.go:57-75`): "on origin" means that `refs/heads/main` holds the commit. Nothing is fetched.
- `requireLaneOnOrigin` (`worktree_ship.go:190-204`) and `isLanded` (`postship.go:247-261`) compare with `refs/heads/main`.
- The catch-up of `landing_intent.go:91-121` has nothing to do, so it returns at once.
- `syncMainAfterMovedMain` (`shipwindow_sync.go:30-55`) returns at once.

### 5.5 The readers of S3

| Slice | File | Line | At `local` |
|---|---|---|---|
| S3a | `go/internal/core/worktree.go` | 95, 98 | the SHA of `refs/heads/main`, no fetch |
| S3b | `go/internal/phases/ship/landing/push.go` | 97, 99, 233, 236 | not called: `HubTarget` has no push and no repair |
| S3b | `go/internal/phases/ship/landing/resume.go` | 60, 77 | `refs/heads/main` holds the commit; no fetch |
| S3b | `go/internal/phases/ship/landing_intent.go` | 92, 118 | no catch-up |
| S3b | `go/internal/phases/ship/worktree_ship.go` | 191 | compare with `refs/heads/main` |
| S3b | `go/internal/phases/ship/postship.go` | 258, 261 | compare with `refs/heads/main` |
| S3c | `go/internal/mainsync/mainsync.go` | 40, 63 | the outcome `current`, with no fetch |
| S3c | `go/internal/core/ship_recovery.go` | 299 | no proof against origin (S3-D11) |
| S3c | `go/internal/core/landed_main.go` | 14-19 | the resolver gives the ref |
| S3c | `go/internal/core/resume_base.go` | 65 | count against `refs/heads/main` |
| S3c | `go/cmd/evolve/cmd_syncmain.go` | 149, 162 | no fetch and no merge; the stamp commits stay (parent spec, row 15) |
| S3c | `go/cmd/evolve/cmd_loop_boot_refresh.go` | 92, 95 | ancestor of `refs/heads/main`; the boot refresh reads the main source without a strict policy parse (`mainsource.DeclaredSource`), because it runs before the policy parse |
| S3c | `go/internal/inboxmover/curate.go` | 50 | `main^{commit}` |
| S3c | `go/internal/landed/landed.go` | 108, 148, 201 | the resolver gives the ref |
| S3c | `go/internal/landed/untracked.go` | 47 | the resolver gives the ref |
| S3c | `go/internal/looppreflight/basedivergence.go` | 50 | compare with `refs/heads/main`, no fetch |
| S3c | `go/cmd/evolve/cmd_loop_wavesync.go` | 150, 196 | plan the stamps against `main` |
| S3c | `go/cmd/evolve/cmd_code_refresh.go` | 26, 77 | index `refs/heads/main`, no fetch |
| S3d | `go/cmd/evolve/cmd_loop_dossiers.go` | 140 | the hold reads the plane only; the publish writes a closeout unit |
| S3d | `go/cmd/evolve/cmd_boundary_ratchet.go` | 59, 166, 205, 230, 246, 251 | a worktree at `main`; a branch unit; no `gh`, no fetch, no push |
| S3d | `go/cmd/evolve/cmd_boundary_ratchet_record.go` | 77 | the range starts at `main` |
| S3e | `go/cmd/evolve/cmd_loop_driver.go` | 23, 185, 196 | copy `refs/heads/main` (S3-D17) |
| S3e | `go/internal/integration/lanebatcher.go` | 45 | no fetch (S3-D18) |
| S3e | `go/internal/integration/record.go` | 16-17, 230 | cut from `refs/heads/main` (S3-D18) |
| S3e | `go/internal/integration/sync.go` | 22 | `PlaneOf` returns the outcome `current`, with no fetch (S3-D18) |

The table has 25 files, and S3a builds the same rows into the census test. Where the two differ, the test is right.

### 5.6 The closeout unit

The publish runs after the lanes of one fleet pass, in the plane, under the ship lock (`cmd_loop_dossiers.go:25-53`). The verb `evolve dossier publish` runs the same code (`go/cmd/evolve/cmd_dossier.go:148`). At `local`, one pass does these steps:

1. Find the open closeout unit: the newest closeout branch whose record is not `landed_local`.
2. If none is open, start the branch `bookkeeping/closeout-<UTC time>` at the SHA of `refs/heads/main`. If that name is taken, add the smallest free suffix (`-2`, `-3`). Two units that start in one second then get two names (`TestCloseoutUnitBranchesStayDistinctWithinOneSecond`).
3. Write each pending file as a blob with `git hash-object -w`.
4. For each pair, build a tree in a scratch index with `gitexec.Git.TreeOfIndexCopy` (`go/internal/gitexec/scratchindex.go:40-62`).
5. In that index, run `read-tree` on the unit tip, then `update-index --add --cacheinfo` for each file of the pair.
6. Make one commit for each pair with `commit-tree`, and keep the subject "dossier: cycle-N closeout".
7. Move the unit branch to the last commit with `update-ref`, with the old tip as the expected value.
8. Write the branch record with `RecordBranch` and the class `bookkeeping`.
9. Remove the pending copy of each pair in the record.

The subject stays, because `go/internal/dossier/pair.go:20` reads it back. If a step fails, the pass stops, and the pending copy stays for the next pass. A pair that the integration main or the open unit already holds is not added again, and its pending copy is removed.

The local landing lands the unit at the next boundary, through the order, the compose and the floor of S1. The prefix layer tests the packages that the unit affects. The `batch` profile then runs on the batch tip, so the new head has a strong record (plan D26).

### 5.7 The T2b shadow at local

T2b slice S2 needs LF slices S1, S3 and S4 (`throughput-t2b.md:502`). S3 gives T2b these parts:

| T2b need | What S3 gives | Decision |
|---|---|---|
| R-LF.3: lanes run at `local`, so `wave next` runs there | the lift of the refusal, with the stage `shadow` only | S3-D19, S3-D22 |
| BP17: at shadow, each lane lands itself at `local` by `merge --ff-only` in the plane | `HubTarget` | S3-D8 |
| R-LF.4: a lane landing writes the record of its commit with the profile of its floor | the lane record, and strong-only reads | S3-D20, S3-D21 |
| BP18 and the "landed" fact of the shadow actor read the integration main | the held base copies `refs/heads/main` | S3-D17 |
| The enforce path at `local` (T2b S5, AT10) | `LaneBatcher` and `PlaneOf` read the resolver; `enforce` stays refused until AT10 is green | S3-D18, S3-D19 |

S3 does not build the T2b verify, the decider or the bar. With S3 alone, the shadow actor composes as today, against a held base that is now true. The T2b slices S2 to S4 add the verifies.

### 5.8 The lift of the refusal

The refusal of S1 has two homes: `checkWaveMainSource` (`cmd_wave_next.go:227-236`) and `ErrLanesNeedSliceS3` (`gitops.go:36-43`). S3a adds a third home, the cycle start of `evolve cycle run` and `evolve loop` (S3-D24). S3 lifts the three homes in slice S3f only, so that no step opens a door before the path behind it is local.

| Slice | `ErrLanesNeedSliceS3` in the ship | the cycle start | `checkWaveMainSource` |
|---|---|---|---|
| S3a | fires on each door (S3-D6) | refuses each run at `local` before any phase (S3-D24) | no change |
| S3b | no change for `cycle`; `trivial` gets its own refusal (S3-D12) | no change | no change |
| S3f | stops for `cycle` with `HubTarget` | the refusal goes; the resolve and the error stay | refuses only for `enforce`, PR operands and a head with no green strong record (S3-D22) |

No door opens before slice S3f. So the main-red stop of the ship reads local verdict records (R-S4.1, R-S4.3) before the first lane lands at `local`. The push-only refusal of S3a (S3-D29) is not one of these homes, and no slice lifts it.

**What S3f built (2026-12-02).** Each of the three homes changed in this way:

- `refusesLaneAtLocalSource` in `gitops.go` refuses only the class `trivial` (`ErrTrivialAtLocalSource`). The class `cycle` lands through `HubTarget`. `ErrLanesNeedSliceS3` stays as an exported error, and nothing returns it.
- `orchDeps.refusal` returns the wiring error only. `wireOrchestratorDeps` refuses the stage `enforce` at `local` with `integration.ErrEnforceAtLocal`. It reads the policy of the plane (`main.Plane`), because a lane worktree holds a tracked policy with no key (S3-E13).
- `checkWaveMainSource` refuses at `local` in three cases only (S3-D22): the stage `enforce`, a `--merge` operand, and a head with no green strong verdict record. All three use the code `main_source_local` (exit 3). It resolves the source once, and `refuseEnforceAtLocal`, the one home of the stage read, uses the policy of `main.Plane`. The head check reads the same state as the check-in A6 (`mainCI`, `statusLocalMainCI`). One rule, `CIState.GreenLocalRecord`, decides green for the launch gate and for A6. A lane record never counts.
- `Driver.admitStage` is not a second home of the read. It receives the stage that the loop driver read, and it refuses `enforce` when `Driver.Source` is `local`. The pool resolves the source once (S3-D30), so the stage and the source come from the same plane.
- The `pr` verbs `merge`, `window` and `boundary` refuse at `local` (S3-D27): exit 1 with `ErrPRAtLocalSource`, or exit 2 when the source does not resolve. `pr refresh` runs no `gh` command and stays.
- At `local`, `dossierDestination` gives `DossierPending` for each cycle (S3-D13). The class `bookkeeping` joins `reviewClasses` (S3-D15).

**The rollback.** The operator re-engages the refusal with no GitHub write and no code change. The step is configuration data. Set `fleet.integration.stage` to `enforce` in `.evolve/policy.json` of the plane. That file is tracked policy, not a flag and not an environment variable. With that value at `local`:

| Door | Result |
|---|---|
| `evolve wave next` | refuses with `main_source_local` and runs no step |
| `evolve cycle run` and `evolve loop` | refuse with `integration.ErrEnforceAtLocal` at the cycle wiring, before any phase |
| the loop driver | refuses the stage, as since S3e (`Driver.Source`) |

A lane that is already running finishes its landing. To stop it, run `evolve loop-stop --wait`. Set the stage back to `shadow` to lift the refusal. The direct ship doors (`evolve ship`, `evolve phase ship`) are not a launch door and do not read the stage. Pins: `TestRollbackToTheStageEnforceReEngagesEachLaunchDoorAtLocal`, `TestWaveNextAtLocalRefusesTheStageEnforce` and `TestEvolveCycleRunAtLocalWithTheStageEnforceRefusesAtTheEntryBeforeAnyPhase`.

**Limit of the journey S3-T18.** `TestWaveAtLocalLandsTwoLanesWithNoRemoteCall` lands two lanes through the real `Landing` and `HubTarget` with a spy on each git argument list. It does not run the gates of the ship phase, and it runs the boundary chain through fake verbs. The remote-free proof of each chain verb stays with `TestEachSyncReaderAtLocalRunsNoRemoteCommand` (S3-T10) and `TestRatchetAndCheckpointAtLocalWriteNothingToGitHub` (S3-T13).

### 5.9 The doors of the ship

Each door ends in one of two entries of package `ship`: `Run` (`native.go:151`) or `(*Phase).Run` (`ship.go:93-107`). Both call `resumeFirst` first, and `resumeFirst` calls `resolveMainSource` before any git command (`native.go:159-182`). So `resumeFirst` is the one place where the ship resolves the source (S3-D6). The table lists each door on `2269acae41`.

| Door | Verbs | Where it builds or runs the ship | Source today |
|---|---|---|---|
| D-ship | `evolve ship`; the release, which runs `evolve ship --class release` (`go/internal/releasepipeline/releasepipeline.go:389`) | `shipRunFn = ship.Run` (`go/cmd/evolve/cmd_ship.go:20`, `:77-95`) | set (`cmd_ship.go:85`) |
| D-cycle | `evolve cycle run`, `evolve loop` | `ship.New` in `wireOrchestratorDeps` (`go/cmd/evolve/cmd_cycle.go:603`) | none |
| D-phase | `evolve phase ship` | `ResolveRunner` runs the registry factory (`go/internal/cli/phasecmd/phase.go:87`, `spec_phase.go:17-20`, `ship.go:220-224`) | none |
| D-compose | `evolve compose --phases ship` | `ResolveRunner` (`go/cmd/evolve/cmd_compose.go:61`) | none |
| D-serve | `evolve serve-phase ship` | the registry factory (`go/internal/cli/phasecmd/serve_phase.go:24`, `:34`) | none |
| D-plan | `evolve plan-and-execute ship` | the door D-phase (`go/cmd/evolve/cmd_plan_and_execute.go:84-91`) | none |

Three more files look up a phase by name and build no phase: `cmd_plan_and_execute.go:32`, `go/internal/cli/agentcmd/profiles.go:50` and `go/internal/looppreflight/looppreflight.go:231`. The door census gives each of them the disposition `name-check`.

## 6. Safety invariants

| Id | Invariant | How S3 holds it | Proof |
|---|---|---|---|
| I1 | No push between releases | `HubTarget` has no push. The closeout and the ratchet become branch units. A PR operand refuses at `local`. Each door of the ship resolves the source. `validate` refuses each push-only run at `local`. The censuses keep each reader, writer and door in view. | S3-T2, S3-T3, S3-T5, S3-T13, S3-T18, S3-T20 |
| I2 | Fail closed on a policy error | `Resolve` returns each error, and it reads no worktree that is not the plane. It reads no policy of a missing plane. The hub declaration keeps `local` through a prune and a re-add of the plane. A disagreement or a declaration that does not read is an error. Each door resolves in `validate`. A cycle with a resolve error does not start. | S3-T2, S3-T4, S3-T21, S3-T24, S3-T26, S3-T27, S3-T28 |
| I3 | Fail closed on a git error | A failed fast-forward is a ship error, and main does not move. `LocalMain` returns each git error, as S1 does. | S3-T6 |
| I4 | Never land on a red main | The lane landing reads the main-red stop, which S4 feeds from verdict records. No lane lands at `local` before S3f, which needs R-S4.1 and R-S4.3. The launch needs a green strong record of the head. A lane record never counts as the verdict of a base. | S3-T15, S3-T19; S4 tests (section 7) |
| I5 | One writer at a time | Each writer of `refs/heads/main` holds the ship lock of the plane. The move is `merge --ff-only` in the plane, never `update-ref` of `main`. | S3-T7 |
| I6 | No direct commit on the integration main | The closeout and the ratchet land as units. A trivial ship refuses at `local`. Until S3f, a cycle at `local` refuses before any phase, so it commits no FAIL dossier. | S3-T8, S3-T11, S3-T12, S3-T22 |
| I7 | No `enforce` at `local` before T2b slice S5 | `wave next` and the driver refuse it. | S3-T17 |
| I8 | One cycle sees one source | The cycle wiring resolves once and gives the `Main` to core and to the ship. The ship resolves again and refuses on a difference. | S3-T23 |

**The journey is the authentic check of I1.** In S3-T18, the remote `origin` of the temporary hub points at a path that does not exist. So each fetch and each push fails, and the wave must still land. A spy runner also records each argument list, and the `gh` fake records each call.

## 7. Dependencies on slice S4

S4 is designed in parallel. Its spec is not written yet, so this table names each API with the name that the plan and the parent spec give it. The S4 spec is the home of each one.

| Id | S4 API | S3 uses it for | S4 test (plan section 8.1) |
|---|---|---|---|
| R-S4.1 | The main-red stop at `local` opens from a red verdict record, with package and test keys (plan D14) | I4: a lane landing refuses on a red main | TestMainVerifyRedOpensStopWithPackageKeys |
| R-S4.2 | The loop poll of GitHub CI is off at `local` (`main_ci_poll.go:46-49`) | I1 and I4: no GitHub key stops a local wave | TestMainCIPollIsOffAtLocalSource |
| R-S4.3 | The `MainCI` port of the ship reads the verdict record of the main SHA at `local`. Today `cmd_cycle.go:603` passes `landcmd.MainCIFetcher`, which reads GitHub. | I4: the stop of a lane ship reads local state | the row "ship main-red CI source" of parent spec section 6 |
| R-S4.4 | The loop CI gate reads the verdict record (`cmd_loop_wavesync.go:33-35` calls `gh api`) | I1: no `gh` call in a local wave | the row "loop CI gate" of parent spec section 6 |
| R-S4.5 | `evolve integration verify [--tip SHA] [--profile P]` writes a strong record of the head, and a boundary step runs it | S3-D22: the launch needs a green strong record of the head | parent spec section 6, "The new verb" |
| R-S4.6 | A6 reads the verdict record of the head (plan D15) | the check-in before `wave next` at `local` | TestCheckinA6ReadsLocalVerdictAtLocalSource |
| R-S4.7 | One reader of strong records only. S4 and S3-D20 use the same function. | I4 and S3-D20 | S3-T15; S4 names its own test |

If S4 builds the strong-only reader first, S3e uses it. If S3e comes first, S3e adds it to `localci.go`, and S4 uses it. In both cases, the reader has one home.

Slice S3f needs R-S4.1 to R-S4.6 and the hub declaration `local` of S3-D28. It does not need the policy unit of S3-D26, which waits for the next official release. Slices S3a to S3e need no part of S4, because no lane lands at `local` before S3f (S3-D12).

## 8. Red-first acceptance tests

Each `behavior` test must fail on the S1b commit `2269acae41` and pass after its slice. A `pin` test passes today, and it guards a behavior across the lift.

| Id | Test | Package | Slice | Kind | Red today because |
|---|---|---|---|---|---|
| S3-T1 | `TestLaneStartRefIsIntegrationMainAtLocal` | `core` | S3a | behavior | `laneStartRef` fetches `origin` and returns `origin/main` (`worktree.go:94-98`). The test asks for a 40-hex SHA equal to `refs/heads/main`, so the ref name `main` fails it too. |
| S3-T2 | `TestEveryShipDoorAtLocalRefusesBeforeAnyGitCallOfTheShip` | `phases/ship`, `cmd/evolve` | S3a | behavior | Five of six doors build the phase with no source (S3-E2), and `validate` reads an empty source as not `local` (`gitops.go:39`). A push-only run of the class `manual` or `release` passes `validate` and runs `fetch origin` (S3-E19). |
| S3-T3 | `TestEveryOriginReaderHasADisposition` | `mainsource` | S3a | behavior | No census exists. A new reader passes with no notice. |
| S3-T4 | `TestResolveFollowsThePlaneRule` | `mainsource` | S3a | behavior | The package does not exist. S1b reads the unit on a detached plane (S3-E14). Today `laneStartRef` returns `HEAD` when origin has no URL (`worktree.go:90-93`). |
| S3-T5 | `TestLaneShipAtLocalFastForwardsPlaneWithoutPush` | `phases/ship` | S3b | behavior | `push.go:97` pushes to `origin`. |
| S3-T6 | `TestLaneShipAtLocalFailedFastForwardIsAnErrorAndMainStays` | `phases/ship` | S3b | behavior | `Integrate` logs a WARN and returns nothing (`integrate.go:36-41`). |
| S3-T7 | `TestLocalMainFastForwardWaitsForTheShipLockOfThePlane` | `integration`, `phases/ship` | S3b | behavior | `LocalMain.FastForward` takes no lock (`localmain.go:27-39`). The lock of the ship keys on the project root (`flock.go:15-17`). |
| S3-T8 | `TestTrivialShipAtLocalStaysRefused` | `phases/ship` | S3b | pin | It passes today with `ErrLanesNeedSliceS3`. It guards the lift of S3-D12. S3b gives the class `trivial` its own reason, `ErrTrivialAtLocalSource`, and the test asserts it. |
| S3-T9 | TestMovedMainAtLocalRebasesWithoutFetch | `phases/ship`, `core` | S3c, S3g | behavior | `push.go:233` and `mainsync.go:40` fetch. |
| S3-T10 | TestEachSyncReaderAtLocalRunsNoRemoteCommand | `cmd/evolve` | S3c | behavior | Each reader of the S3c rows fetches or reads `origin` (section 5.5). The curate step runs `gh pr list` (S3-E16). |
| S3-T11 | `TestCloseoutCommitLandsAsBookkeepingUnit` | `cmd/evolve` | S3d | behavior | The 18 closeout commits of S3-E1 are on main with no landing. |
| S3-T12 | `TestCloseoutPublishAtLocalLeavesThePlaneUntouched` | `cmd/evolve` | S3d | behavior | `commitPairGit` commits in the plane (`write.go:73`). A cycle outside the fleet commits its dossier at once (`cycle_closeout.go:126`). |
| S3-T13 | `TestRatchetAndCheckpointAtLocalWriteNothingToGitHub` | `cmd/evolve` | S3d | behavior | `pushTighten` runs `gh pr create` (`cmd_boundary_ratchet.go:166`). `checkpoint --push` pushes (`wtcheckpoint/push.go:13`). |
| S3-T14 | TestHeldBaseAtLocalCopiesTheIntegrationMain | `cmd/evolve` | S3e | behavior | `fetchHeldBase` fetches from `origin` (`cmd_loop_driver.go:185`). |
| S3-T15 | TestLocalCIReadsOnlyStrongRecordsAsAVerdict | `integration` | S3e | behavior | `VerdictRecord.sound` does not check the profile (`localci.go:135-140`). |
| S3-T16 | TestLaneLandingAtLocalWritesALaneRecord | `phases/ship` | S3e | behavior | No writer of a lane record exists. |
| S3-T17 | TestEnforceStageAtLocalIsRefused | `cmd/evolve` | S3e | behavior | Today one refusal covers each local wave. No test holds `enforce` apart. |
| S3-T18 | TestWaveAtLocalLandsTwoLanesWithNoRemoteCall | `cmd/evolve` | S3f | behavior | `wave next` refuses at `local` (`cmd_wave_next.go:232-233`). |
| S3-T19 | TestWaveNextAtLocalLaunchNeedsAGreenStrongHeadRecord | `cmd/evolve` | S3f | behavior | No such check exists. |
| S3-T20 | `TestEveryWriterAndDoorHasADisposition` | `mainsource`, `phases/ship` | S3a | behavior | No writer census, door census or entry table exists. The round-1 census gave the checkpoint push the disposition `not-main`. |
| S3-T21 | `TestCycleWiringStopsOnAMainSourceResolveError` | `cmd/evolve` | S3a | behavior | The wiring reads only the policy of the project root, and it logs a WARN on an error (`cmd_cycle.go:554-557`). |
| S3-T22 | `TestCycleRunAtLocalRefusesOnlyForAWiringError` | `cmd/evolve` | S3a | behavior | The wiring does not read the source, so a cycle at `local` runs its phases (S3-E15). |
| S3-T23 | `TestShipRefusesWhenTheMainSourceChangedSinceTheCycleStart` | `phases/ship` | S3a | behavior | `ship.Config` has no source (`ship.go:25-39`), so the ship cannot compare. |
| S3-T24 | `TestIntegrationRerunOnADetachedLocalHubFailsClosed` | `cmd/evolve` | S3a | behavior | `rerunVerb` reads the policy of the unit through `hubRootOf` and prints the `github` advice (`cmd_integration_rerun.go:39-50`). |
| S3-T25 | TestPrVerbsRefuseAtLocal | `landcmd` | S3f | behavior | The `pr` verbs call `gh` through `cmdutil.GHIn` at each source (`go/internal/cli/landcmd/cmd_pr.go:161`). |
| S3-T26 | `TestResolveRefusesAPlaneWhoseDirectoryIsGone` | `mainsource`, `integration`, `cmd/evolve` | S3a | behavior | After the removal of the plane, `mainSourceOf` from the unit gives `github` and no error. `MainPlane` returns the removed path (`localmain.go:41-56`), and the missing policy reads as `github` (S3-E17). |
| S3-T27 | `TestResolveKeepsTheHubDeclarationAcrossAPruneAndAReAdd` | `mainsource`, `cmd/evolve` | S3a | behavior | After a prune, and after a re-add from `main`, the S1 resolver gives `github` with no error (S3-E18). The verb `evolve integration main-source` does not exist (`go/cmd/evolve/cmd_integration.go:46-53`). |
| S3-T28 | `TestResolveFailsClosedWhenTheDeclarationsDisagreeOrDoNotRead` | `mainsource`, `cmd/evolve` | S3a | behavior | The S1 resolver reads no hub declaration and no committed policy (`cmd_integration_local.go:24-52`). So a hub declaration `local` beside a plane policy `github` gives `github` with no error. |

S3-T2 builds a temporary hub with the policy `local`, a plane on `main` and a bare `origin`. It runs each door of section 5.9. For the door D-ship, it also runs `evolve ship --push-only --class manual` and `evolve ship --push-only --class release` from a unit whose branch is on `origin`, with a journaled commit after it. It checks these facts for each run:

- the run refuses with `ErrLanesNeedSliceS3`, from `validate` or from the cycle start, and each push-only run refuses with `ErrPushOnlyAtLocalSource`, from `validate`;
- the refs of `origin` are the same before and after the run, and `refs/heads/main` of the plane does not move;
- where the test can inject the runner of the ship, the runner records no command. The git commands before the refusal are the read-only commands of the resolver: `git worktree list --porcelain`, `git config --local --get-all evolve.mainSource`, `git rev-parse --verify --quiet` and `git cat-file blob`.

In this section, each fixture of a hub at `local` writes the hub declaration with the verb of S3-D28. A plane declaration alone gives `ErrMainSourceNotDurable` (R10).

After slice S3f, the refusal of the cycle doors becomes a landing by `HubTarget`, and the check of `origin` stays.

S3-T4 has one case for each row of section 5.2, R1 to R6. S3-T26 holds R7. S3-T27 and S3-T28 hold R8 to R10 and the order of the declarations. S3-T4 adds a case from a lane worktree whose tracked policy has no key, on a hub that declares `local`: the result is `local` (S3-E13). In each case of R3 and R4, a unit with the opposite value checks that no worktree other than the plane decides the result.

S3-T26 builds a scratch bare hub with `git clone --bare`. The plane `runtime` holds `main` and declares `local`. A unit worktree holds a branch, and its policy has no key. Each case resolves from the unit:

- `rm -rf` removes the plane after `git worktree add`, so the list marks it `prunable`;
- the plane moves to a new path, so the list marks it `prunable`;
- `git worktree lock` locks the plane, and then `rm -rf` removes it, so the list has no `prunable` line;
- no worktree holds `main`, and `rm -rf` removes the one detached worktree that declares `local`.

In the first three cases, `Resolve` returns `ErrPlaneMissing`, and `LocalMain.FastForward` returns it and runs no `merge`. In the last case, `Resolve` returns `ErrNoPlane` by rule R4. No case gives `github`. In `cmd/evolve`, the test checks only an error and an empty source through `mainSourceOf`, so it compiles on `2269acae41` and fails there.

S3-T27 builds the hub of S3-T26, with the plane policy `{}` committed on `main`. The verb `evolve integration main-source set local` writes the hub declaration from the unit. Then the test checks that the key is in the config file of the common dir, and that no worktree config holds it. Each case resolves from the unit:

- `rm -rf` removes the plane, and then `git worktree prune` runs: `ErrNoPlane`, by rule R4;
- `git worktree remove --force` removes the plane: `ErrNoPlane`;
- the plane is removed, pruned and added again from `main`, so its policy has no key: `local`, by rule R2;
- the same three steps on a hub with no hub declaration and a staged plane edit `local`: before the prune, `ErrMainSourceNotDurable` (R10); after it, `github`. This case pins the reason for the verb.

S3-T28 has one case for each way to disagree or to fail to read, and one case for the scope of the read. Each case of a disagreement or a failed read expects an error and an empty source. No case gives `github`:

- the hub declaration `local` and a plane policy `github`, and the reverse: `ErrMainSourceConflict`;
- the hub declaration `local` and a committed policy `github` on `main`: `ErrMainSourceConflict`;
- two values of `evolve.mainSource` in the config file of the common dir: `ErrMainSourceConflict`;
- a hub value that is not `github` or `local`, and a committed policy that does not parse: the error of R8;
- a worktree config of the unit with `github` beside the hub declaration `local`: `local`, because `--local` does not read it;
- the verb with a value that is not `github` or `local`: it exits non-zero and writes nothing.

In `cmd/evolve`, S3-T27 and S3-T28 run the verb through `runIntegrationEnv` and resolve through `mainSourceOf`. So they compile on `2269acae41` and fail there.

S3-T21 uses a hub whose plane policy does not parse, holds an unknown `main_source`, or matches R4. The policy of the project root is valid. `wireOrchestratorDeps` must return a `RoutingErr` that wraps the resolve error, build no ship runner and write no `[policy] WARN` for the source.

S3-T22 runs `evolve cycle run` and `evolve loop` on a hub at `local`. Each must exit with `exitRoutingRefused`, run no phase and create no lane worktree. `refs/heads/main` of the plane must not move, so no FAIL dossier lands on it.

S3-T18 is the journey. It builds a temporary hub with the policy `local` and the stage `shadow`. Two lanes ship through the real ship phase with stub gates. Then it checks these facts:

- `refs/heads/main` moved two times, each time by a fast-forward, and `git status --porcelain` in the plane is empty.
- The path of `origin` does not exist after the wave.
- The spy runner holds no `push`, `fetch`, `ls-remote` or `pull`, and the `gh` fake holds 0 calls.
- Each landed commit has a lane record, and no lane record reads as a verdict of the base.

Each test must kill its mutation:

| Mutation | Test |
|---|---|
| `HubTarget` runs `push` | S3-T5, S3-T18 |
| A failed fast-forward logs a WARN and returns nil | S3-T6 |
| `Resolve` returns `github` on a policy error | S3-T4 |
| `Resolve` reads the policy of the project root when no worktree holds `main` | S3-T4, S3-T24 |
| A prunable plane is read through `policy.Load` | S3-T26 |
| `Resolve` checks the `prunable` flag and not the directory, so a locked plane with no directory gives `github` | S3-T26 |
| R3 reads a removed worktree as a worktree that does not declare `local` | S3-T26 |
| `Resolve` reads only the files of the worktrees, so a pruned or a re-added plane gives `github` | S3-T27 |
| A plane declaration `local` with no durable declaration gives `local` | S3-T27, S3-T28 |
| `Resolve` reads the hub declaration with `git config --get`, so a worktree config or the last of two values decides | S3-T28 |
| A disagreement of two declarations takes the first value and returns no error | S3-T28 |
| A declaration that does not read gives `github` | S3-T28 |
| A door builds the ship with no resolve, or `validate` reads an empty source as `github` | S3-T2 |
| `validate` lets a push-only run of the class `manual` or `release` pass at `local` | S3-T2 |
| The registry factory drops the source | S3-T2 |
| The cycle wiring logs a WARN on a resolve error and continues | S3-T21 |
| The cycle at `local` runs a phase before the refusal | S3-T22 |
| The ship ignores the source of the cycle start | S3-T23 |
| `laneStartRef` returns the ref name `main`, not the SHA | S3-T1 |
| A new door, a new writer or a new hit in a listed file has no census row | S3-T3, S3-T20 |
| `LocalMain.FastForward` skips the lock | S3-T7 |
| The fast-forward takes the lock of the project root, not the lock of the plane | S3-T7 |
| The closeout publish commits in the plane | S3-T12 |
| A lane record counts as the verdict of a base | S3-T15, S3-T18 |
| `enforce` passes at `local` | S3-T17 |
| The held base fetches | S3-T14 |
| A new reader of `origin` has no census row | S3-T3 |
| The `bookkeeping` class covers an inbox path | S3-T11, with an inbox path in its table |

Each changed function is at 100% coverage under `make cover-changed` (parent spec section 5, the `batch` profile).

## 9. Build slices

| Slice | Content | Tests | Needs | Effect at `local` |
|---|---|---|---|---|
| **S3a** | The resolver, its plane rule, the durable declarations, the verb `evolve integration main-source set` and the resolve in `validate`. The refusal of push-only at `local`, the refusal of the cycle wiring, the lane start ref, the censuses and the entry table. | S3-T1 to S3-T4, S3-T20 to S3-T24, S3-T26 to S3-T28 | S1 and S1b (`2269acae41`) | S3a lands no lane. It lands first, before slice S4a, the first slice of S4 (console decision, 2026-12-01). Each door of the ship resolves the source before any git command of the ship. At `local`, a manual ship commits and pushes nothing, each push-only run refuses for each class, and no class pushes except the release. A cycle refuses before any phase, and a prune or a re-add of the plane does not change the source. At `github`, a plane policy that does not load now stops the cycle and the ship, where today the cycle logs a WARN (S3-E15). |
| **S3b** | The target port, `HubTarget` in the plane, the error on a failed fast-forward, the lock of the plane, the refusal of `trivial` | S3-T5 to S3-T8 | S3a | `HubTarget` exists, and its tests call the landing step directly. `ErrLanesNeedSliceS3` still refuses the class `cycle`, and `wave next` still refuses. The class `trivial` refuses with `ErrTrivialAtLocalSource`. The five reader rows of S3b are `github-path` or gone, so the census counted 19 S3 rows after S3b. It counted 7 after S3c, and it counts 4 after S3d. |
| S3c | The sync readers and the recovery readers of section 5.5, the curate step and the remote sweep (S3-D27) | S3-T9, S3-T10 | S3a | No reader of the lane path fetches, and the chain runs no `gh` command. Built 2026-12-02. `S3-T9` covers the proof half only; S3g owns the ship half. `ship_recovery.go` is a protected file, so `originMainRef` in `landed_main.go` gives no proof ref at `local`, and the file stays as it is. `cmd_loop_wavesync.go` stays a `github-path` row: the stamp plan runs only after a fast-forward, and `mainsync.Run` returns `current` first at `local`. The gc sweep stops in `PlanBranchSweep`. |
| S3d | The closeout unit, the class `bookkeeping`, the ratchet unit and the refusal of `checkpoint --push`. Built, 2026-12-02: the unit and the ratchet branch go through `RecordBranch`. Five census rows move to `github-path`. Not built: the entry `bookkeeping` in `reviewClasses` (protected file), and the destination `DossierPending` at `local` (no cycle runs at `local` before S3f). | S3-T11 to S3-T13 | S3a; the S1 verb `record --branch` | The publish and the ratchet stop moving main and stop writing to GitHub. |
| S3e | The held base, the cut, `PlaneOf`, the refusal of `enforce`, the strong-only read and the lane record | S3-T14 to S3-T17 | S3b; R-S4.7 | The T2b shadow reads the integration main. Built 2026-12-02. The strong-only reader is `VerdictRecord.strong` in `localci.go`, and S4 uses it. The lane record has one tier, `ship-floor`, because the ship keeps no result for each tier of its floor. `Driver.Source` refuses `enforce` at `local`. The reader census leaves 0 rows with an S3 disposition. |
| S3f | The lift of the three refusals (section 5.8), the refusal of the `pr` verbs and the journey | S3-T18, S3-T19, S3-T25 | S3b to S3e; R-S4.1 to R-S4.6; the hub declaration `local` (S3-D28) | Waves run at `local` with the stage `shadow`. Built 2026-12-02, with the carry-ins S3-D13 (`DossierPending` at `local`) and S3-D15 (the class `bookkeeping` in `reviewClasses`), and with the rollback of section 5.8. The writer census leaves 0 rows with an S3 disposition (S3-G7). |
| S3g | The ship half of S3-T9: the push and mainsync fetch guard at `local` (`push.go:236`) and TestMovedMainAtLocalRebasesWithoutFetch (`phases/ship`) | S3-T9 | S3b, S3c | Open for the console. A lane cannot edit the protected path `landing/push.go`. The console adds TestMovedMainAtLocalRebasesWithoutFetch and any fetch guard in `push.go` (`mainsync.go:47-49` returns `current` at `local` from S3c). |

S3c, S3d and S3e can run beside each other after S3a. S3e and S3f need S3b. S3g needs S3b and S3c.

S3c covers the proof half of S3-T9 with fake-based tests in `core` (`TestMovedMainAtLocalRunsNoProofAgainstOrigin`). Slice S3g owns the ship half and the real-git check (TestMovedMainAtLocalRebasesWithoutFetch in `phases/ship`). A real-git test in `core` passes the git-starts ceiling of `core`, and `landing/push.go` is protected.

### 9.1 The first slice in detail

S3a is the smallest change that closes the live hazards. Today five doors of the ship push GitHub main at `local` (S3-E2), and a detached plane reads `github` (S3-E14). S3a also builds the resolver and the censuses, so each later slice has a home and a measure. Build it on `2269acae41`.

- **Files:**
  - the new package `go/internal/mainsource`: `Resolve`, `Main`, the worktree parser, `Plane` and the reader of the declarations. It also holds `ErrNoPlane`, `ErrPlaneMissing`, `ErrMainSourceConflict` and `ErrMainSourceNotDurable`, the package doc comment for docgo, and the apicover enrollment;
  - `go/cmd/evolve/cmd_integration.go:46-53` and a new file for the verb `evolve integration main-source set <github|local> [--project-root P]`. The verb writes the hub declaration with `git config --local --replace-all`, refuses each other value, and then prints the result of `Resolve` (S3-D28);
  - `go/internal/integration/localmain.go`: `MainPlane` and `ErrNoPlane` move out, and `LocalMain.FastForward` calls `mainsource.Plane` with its own `Repo.Git`, so it refuses a missing plane (R7);
  - `go/cmd/evolve/cmd_integration_local.go`: `mainSourceOf` calls `mainsource.Resolve`, and `hubRootOf` and `policyMainSource` go away in the same change;
  - `go/cmd/evolve/cmd_integration_rerun.go:39-46`: the verb calls `mainsource.Resolve` and takes the hub from `Main.Plane`;
  - `go/internal/phases/ship/native.go:159-227`: `resumeFirst` resolves the source through `resolveMainSource`, keeps it in an unexported field, and refuses on a resolve error or with `ErrMainSourceChanged`. At `local`, `refuseAtResolvedSource` then refuses each push-only run with `ErrPushOnlyAtLocalSource`, before `refusesLaneAtLocalSource` (S3-D29);
  - `go/internal/phases/ship/gitops.go:32-43`: `keepsBranchLocal` and `refusesLaneAtLocalSource` read the resolved source;
  - `go/internal/phases/ship/ship.go`: `Config.MainSource`, which `shipOptions` copies to `Options.MainSource`;
  - `go/cmd/evolve/cmd_cycle.go`: `wireOrchestratorDeps` resolves the source once, returns `RoutingErr` on an error, and gives the `Main` to the ship and to core (S3-D24);
  - `go/cmd/evolve/cmd_cycle.go:259-262` and `go/cmd/evolve/cmd_loop.go:164-166`: `evolve cycle run` and `evolve loop` refuse at `local` before any phase (S3-D24);
  - `go/internal/core/worktree.go:88-99`: `laneStartRef` takes the `Main` of the option, or asks the resolver;
  - the new test `go/internal/mainsource/census_test.go`, with the 44 reader rows, 29 writer rows and 10 door rows of `2269acae41`, and the entry table of package `ship`.
- **Red tests first:** S3-T1 to S3-T4, S3-T20 to S3-T24 and S3-T26 to S3-T28.
- **Tests that change:**
  - The `MainPlane` tests move to `mainsource`: `localmain_test.go:49` of S1, and `:90` and `:105` of S1b. The `ErrNoPlane` checks of the `LocalMain` tests (`:181-189`) use `mainsource.ErrNoPlane`.
  - TestHubMainSource_UsesTheOwnPolicyWhenNoWorktreeHoldsMain (`cmd_ship_mainsource_test.go:195-205`) pins the hazard of S3-E14. Its new result is `ErrNoPlane`, by rule R4.
  - The ship tests that set `Options.MainSource` by hand (`local_source_test.go:16`, `:110`, `:154`, `:163`, `:179`, `:190`) set the resolved field or write a plane policy. The cases of an empty source (`:78`, `:91`, `:188`) go away, because the ship never reads an empty source.
  - `TestEveryMainSourceReaderRunFromAUnitWorktreeTakesTheLocalSourceOfTheHub` (`go/cmd/evolve/cmd_mainsource_readers_test.go:32`) keeps each case. It runs against `mainsource.Resolve` through `mainSourceOf`.
  - The cases of a project root with no git store (`cmd_ship_mainsource_test.go:116-153`) keep their results, by rules R1 and R6.
  - Each fixture that declares `local` only in the policy of the plane also writes the hub declaration, because rule R10 refuses a plane declaration alone.
- **What S3a does not do:** it lands no lane, lifts no refusal and changes no reader other than the lane start.
- **Order of the rollout:** before the local landing lands S3a, the console runs `evolve integration main-source set local` on the hub, from the S3a build. No released binary reads the key (S3-E18), so the step changes nothing before S3a runs. After S3a lands, a rebuild of `runtime` keeps the source `local`.
- **Exit:** the reader census has 24 rows with an S3 disposition, because the row of `worktree.go` becomes `github-path` with S3-T1 as its test. The row of `pushonly.go` becomes `github-path` with S3-T2 as its test. At `local`, each door resolves the source before any git command of the ship. A manual ship commits and pushes nothing, each push-only run refuses, and the release is the one class that pushes. A cycle refuses before any phase. The hub holds the hub declaration `local`.

## 10. The gate to the 10x measures

| Item | State on 2026-12-01 | Source |
|---|---|---|
| LF slice S1 | built, at the commit `4c7b5fe4b0`; S1b at the commit `2269acae41` | parent spec, status line; `git log` of the worktree `cl-local-first-s1b` |
| LF slices S2 to S6 | not built | parent spec, status line |
| LF slice S4 | in design, in the worktree `cl-local-first-s4` | the task of this design |
| Waves at `local` | refused | S3-E1 |
| T2b slice S2, the first shadow verify | needs LF slices S1, S3 and S4 | `throughput-t2b.md:502` |
| T2b bar | needs n ≥ 20 decided members over at least two pools | T2b section 6, item 3 |
| S3 | 6 slices, 28 tests, 25 reader rows and 11 writer rows with an S3 disposition; none built | this spec |

So the first T2b measure needs S3a to S3f, the S4 APIs of section 7, the hub declaration of S3-D28 and T2b slice S2. Only then can a wave start and a shadow pool count toward the bar.

## 11. Limits

- A lane lands with its own floor, not the `batch` profile (T2b BP9). So a red that only the full profile finds shows at the boundary run of S4 or at the release PR. This is the same as at `github` today, where a lane does not wait for the CI of main.
- The census scans the source text. A reader that builds the remote name from data at run time is not in the scan. The journey catches such a reader on the lane path only.
- The door census and the entry table scan the source text too. A door that reaches package `ship` through a new exported function fails the entry table. A door that reaches it through reflection is outside each test.
- Rule R3 reads the policy of each worktree when no worktree holds `main`. In a repository whose default branch is not `main`, each resolve reads each worktree. Then one unknown declaration (section 5.2), in any worktree, stops each ship until an operator fixes the policy or removes the stale worktree entry.
- Until S3-D26 lands after the next official release, the hub declaration is the one durable copy of `local` (S3-D28). It is in the git config of the hub, not in a tracked `policy.json`, which plan D3 names as the home of an operator setting. A new clone of the hub store does not copy it, so the operator runs the verb again. A hub that never had it, and that loses the staged plane edit in a prune, reads `github` (S3-T27 pins this case).
- A guard in the process runner cannot replace the census. The code has more than one runner: `gitRunner` in `core` (`worktree.go:46`), `opts.run` in ship, `ratchetRun` (`cmd_boundary_ratchet.go:256-260`) and `sysexec.Command` (`cmd_loop_boot_refresh.go:85`).
- When lanes land at `local`, more unreleased work stays on one disk each day. Plan Q1, the offsite copy, then weighs more.
- A closeout unit lands only when the local landing runs. Between two boundaries, the corpus of `knowledge-base/cycles/` on main is behind.
- The gc readers keep judging work against GitHub main. At `local` they keep more and delete nothing new (Q-S3b).
- S3 does not change the review rules, the lane floor, the T2b decider or the T2b bar.

## 12. Open questions

| Id | Question | Recommendation |
|---|---|---|
| Q-S3a | Does plan D24 bind lanes at `shadow`? D24 says that code landings at `local` stay at a boundary until T2b enforces. T2b BP17 says that each shadow lane lands itself. | Accept S3-D23: D24 binds console units, and lanes keep the rule of today. The owner of the plan records the answer in D24 and closes T2b review 2, finding 7. |
| Q-S3b | Does the gc remote sweep run at `local`? At the stage `enforce`, it deletes branches on GitHub (`go/internal/gc/remotesweep.go:294`, `:301`), which is a GitHub write. | Decided in round 2 by S3-D27: skip the remote sweep at `local`, and run it after each release. No new branch reaches GitHub between releases, so the sweep has little to do. |
| Q-S3c | Does the wave chain run the local landing at each boundary at `local`, so that closeout and ratchet units land with no console step? | Not in S3. It changes when console units land, so the operator decides. S1 keeps the landing as a console step (plan section 6.2). |
| Q-S3d | Do the inbox stamp commits stay on the plane main at `local`? The parent spec keeps them (row 15). | Keep them. The router selects only the inbox suite for `.evolve/inbox/` (`required.yml:84`), and plan D16 in S4 gives them the Go verdict of the parent. |
| Q-S3e | Does a trivial ship land at `local`? | Keep it refused (S3-D12). A search of the non-test Go files finds `ClassTrivial` only in the ship package (`go/internal/phases/ship/native.go:33`, `:38`, `go/internal/phases/ship/verify.go:163`). So no loop code starts it. |
| Q-S3f | Does GitHub main carry the key `integration.main_source: local` after the next release (S3-D26)? A clone of GitHub main then reads `local`, and its own main becomes its integration main. | Let the release slice S5 decide. S3 needs only the hub declaration (S3-D28). S3-D26 puts the key on the local main after the next release. |
| Q-S3g | Does the hub declaration stay after S3-D26 lands? | Keep it. It costs one `git config` read. A landing that changes the committed key to `github` then gives `ErrMainSourceConflict`, not a silent change of the source. |

## 13. Round-1 review

The round-1 review of 2026-12-01 gave the verdict FAIL with 13 findings: one CRITICAL, three HIGH, seven MEDIUM and two LOW. Round 2 fixes each finding, and it rejects none. Each fix of a CRITICAL or a HIGH finding has a red-first test.

| # | Severity | Finding | Fix | Red-first test |
|---|---|---|---|---|
| 1 | CRITICAL | The registry factory and the cycle wiring build the ship with no source, so these doors push at `local` | S3-E2, S3-D6, S3-D25, section 5.9 | S3-T2, S3-T20 |
| 2 | HIGH | The no-plane rule contradicts itself, and it reads the policy of the project root | S3-E14, S3-D3, rules R1 to R6 | S3-T4, S3-T24 |
| 3 | HIGH | S3a does not build on S1b | status line, S3-E3, section 9.1 | S3-T24 |
| 4 | HIGH | No test proves that a resolve error stops the cycle | S3-E15, S3-D24 | S3-T21 |
| 5 | MEDIUM | One cycle can see two sources | S3-D6, S3-D7, S3-D24, invariant I8 | S3-T23 |
| 6 | MEDIUM | A cycle at `local` spends its phases and commits a dossier | S3-D24, invariant I6 | S3-T22 |
| 7 | MEDIUM | The census cannot reach 0, and it fails on `mainsource` | section 5.3: hit counts, `resolver`, `github-path` | S3-T3 |
| 8 | MEDIUM | The census does not see the writers | S3-E16, S3-D25, S3-D27 | S3-T10, S3-T13, S3-T20, S3-T25 |
| 9 | MEDIUM | S3b lands a cycle while the stop reads GitHub CI | S3-D12, section 5.8 | S3-T2 holds the refusal until S3f |
| 10 | MEDIUM | Each project root has its own lock | S3-E6, S3-D10 | S3-T7 |
| 11 | MEDIUM | The local source is a staged edit | S3-E13, S3-D26, Q-S3f | S3-T4 |
| 12 | LOW | `mainsource` has no port for the plane lookup | S3-D2, section 5.2 | S3-T4 |
| 13 | LOW | "No change at `github`" is not exact | S3-D3, S3-D7, section 9 | S3-T1 |

Two fixes take a path that differs from the proposal of the review:

- Finding 2 proposed to read the main working tree of a non-bare store with no plane. Rules R3 and R4 read each worktree. A linked worktree that declares `local` can be detached while the main working tree reads `github` (S3-D3).
- Finding 9 offered two fixes. Round 2 keeps the refusal of `cycle` until S3f, and it does not make S3b wait for S4. So slices S3b to S3e stay free of S4 (section 7).
