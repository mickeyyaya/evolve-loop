# internal/gittest

## Purpose

`internal/gittest` owns git-backed test fixtures: their creation and their teardown.

## Design

- Every repo the fixture builds persists a config that turns git's automatic maintenance off.
- From git 2.47 a commit or fetch detaches a `git maintenance run --auto` child that keeps writing into `.git/objects`. So `maintenance.auto=false` is set as well as `gc.auto=0`.
- `gc.auto=0` alone does not stop the detached child. It covers gits older than 2.47, whose commit runs `gc --auto` directly.
- The same config carries a test identity, so commits work on a runner with no global identity. Production code that runs a raw git inside a fixture inherits the maintenance guarantee.
- Teardown retries removal with a doubling backoff, bounded by `teardownAttempts`. The backoff waits about 1.3 seconds in total. Then the test fails.
- The failure names the processes that hold the tree. They come from `lsof` on `PATH`, looked up at failure time.
- `lsof` exits 1 even when it prints holders. So `holders` judges its output, not its status. No test pins this rule, because it needs a real holder.
- When `lsof` is absent, the failure text says "diagnostic unavailable". Pinned by `TestRemoveWithRetry_ExhaustionFailsWithPathAndDiagnostic`.

## Invariants

- Removal of a fixture tree is registered with `tb.Cleanup`, which runs LIFO. So the retried removal runs before the single `RemoveAll` of `TempDir`, which then finds nothing left to race. Pinned by `TestRemoveWithRetry_OutlastsATransientHold` and `TestRemoveWithRetry_ExhaustionFailsWithPathAndDiagnostic`.
- A fixture commits with no ambient git identity, and its own config keeps auto-maintenance off for any git run inside it. Pinned by `TestFixture_CommitsWithNoAmbientIdentity` and `TestMaintenanceConfig_TurnsBackgroundMaintenanceOff`.
- `Clone` persists the fixture config in its own repo, because production fetches inside a clone never pass through `Repo.Git`. A clone of a bare origin tracks its `main`. Pinned by `TestBareAndClone_CarryTheFixtureConfig`.
- `At` runs the `Fixture` init in a directory that already exists, with the same identity and maintenance config. A test that needs a repo at a path that another fixture made uses it instead of a raw `git init`. Pinned by `TestAt_InitsAWorkTreeInTheGivenDirectory`.
- `Repo.CloneBare` makes a bare clone that carries the same config as `Bare`, so a commit in it works on a runner with no identity. A test must not run a raw `git clone --bare`. Pinned by `TestCloneBare_CarriesTheFixtureIdentityAndMaintenanceConfig` and `TestNoTestRunsARawBareClone`.
- `BareFromTemplate` copies a bare origin from a template that the test binary builds once. The copy carries the same config as `Bare`, and a later copy runs no git. A caller with many bare origins uses it to cut process starts. Its `TestMain` calls `RemoveTemplates`. Pinned by `TestBareFromTemplate_CopiesAnIndependentBareOriginBuiltOnce`.
- `IsolateHostCredentials` projects `ipcenv.CredentialIsolation(dir, os.DevNull)` onto the process environment (`os.Setenv` for `Set`, `os.Unsetenv` for `Unset`), so a test and a cell share one set. A `Fixture` keeps its repo-local identity, because the set holds no identity variable. Pinned by `TestCredentialIsolation_IsTheOneSet` and `TestIsolateHostCredentials_AFixtureKeepsItsRepoLocalIdentity`.
- `IsolateHostCredentials` sets `GH_CONFIG_DIR` to an empty directory and unsets the GitHub token variables. Pinned by `TestIsolateHostCredentials_ARealGhInATestSeesNoLogin`.
- `NewLocalHub` builds a hub in a temporary directory: a bare store, a plane worktree that holds `main`, and a unit worktree on the branch `console`. It writes the hub declaration `evolve.mainSource local`, so `mainsource.Resolve` gives `local` for each path of the hub. The store keeps its `origin` remote, so a reader that fetches can try. Pinned by `TestNewLocalHub_DeclaresLocalInTheHubAndHoldsMainInThePlane` and `TestLocalHub_HoldsTheBareStoreAndTwoDistinctWorktrees`.
- `GuardRemote` writes a `git` shim and a `gh` shim. The git shim records and fails `fetch`, `pull`, `push`, `ls-remote` and `clone`, and it passes each other verb to the real git. The gh shim records and fails each call.
- `RemoteGuard.Path` returns the `PATH` value with the shims first. The test sets it with `t.Setenv("PATH", guard.Path())`, so the test cannot call `t.Parallel`. `RemoteGuard.Calls` returns the recorded lines, so a test proves that a code path ran no remote command at `local`. `GuardRemote` is pinned by `TestGuardRemote_RecordsAndFailsEachRemoteGitVerbAndEachGhCall`, `TestGuardRemote_PassesLocalGitThroughAndRecordsNothing` and `TestRemoteGuard_CallsIsEmptyBeforeAnyRemoteCommand`.
- `StartCosts` returns a fresh clone of the package cost map (`Fixture`, `Bare`, `At` = 5; `NewLocalHub` = 11; `Clone`, `Repo.CloneBare`, `BranchExists`, `Repo.Git` = 1; `FromTemplate`, `BareFromTemplate` = 0). `TestEveryGitMethodHasCost` calls `gitstarts.MissingCosts` so no exported git starter lacks a cost entry.
- Test binaries that run `git` or `gh` follow [hermetic-driver-tests.md](../../conventions/hermetic-driver-tests.md).

## Findings

- None open.
