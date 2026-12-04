# Build Explanation — Cycle 2766

## Build Binding
- Cycle: 2766
- Base SHA: a3848d1710f8b73a277ec76bacec64019bf95bd1

## Summary
`gitexec.ReadOnly(dir)` and `gitexec.Git.DirtyPaths` now run read-only `git status` calls with `GIT_OPTIONAL_LOCKS=0`, so killed read-only scans do not leave a stale `.git/index.lock` that blocks later staging.

## Rationale
Without `GIT_OPTIONAL_LOCKS=0`, `git status` refreshes stat-dirty index entries and takes `index.lock`. Moving the `cmd_worktree_dev_landed.go` wrapper into `gitexec` gives only `gitexec.DirtyPaths` callers and the dev-cleanup reads that shared read-only seam.

## Changed Areas
- `go/internal/gitexec/readonly.go` — add `gitexec.ReadOnly(dir)` and `withOptionalLocksOff`, which injects `GIT_OPTIONAL_LOCKS=0` while keeping the caller environment and replacing any inherited `GIT_OPTIONAL_LOCKS=` value.
- `go/internal/gitexec/gitexec.go` — update `Git.DirtyPaths` to run `git status --porcelain -uall` through `withOptionalLocksOff` and track `isolated` state on `Git` so isolated runners keep filtering ambient git variables.
- `go/internal/gitexec/scratchindex.go` — mark `Git` values returned by `gitexec.Isolated(dir)` with `isolated: true` and share `isolatedEnviron` so `Isolated(dir).DirtyPaths` drops `AmbientGitVars` before `withOptionalLocksOff` materializes the environment.
- `go/cmd/evolve/cmd_worktree_dev_landed.go` — remove the duplicate `withGitEnv` and `devReadGit` helpers so `cmd/evolve` shares `gitexec.ReadOnly` as the single home.
- `go/cmd/evolve/cmd_worktree_dev_cleanup.go` — switch `devCleaner.judge` and `devCleaner.remove` from `devReadGit(dir)` to `gitexec.ReadOnly(dir)`.
- `docs/architecture/packages/internal-gitexec.md` — document the `GIT_OPTIONAL_LOCKS=0` read-only invariant for `ReadOnly(dir)` and `DirtyPaths`.

## Design Decisions
Kept `Git.Capture` unchanged because callers also invoke write commands through it. Rejected using `sysexec.WithEnv` directly because it drops the caller environment; `withOptionalLocksOff` keeps the caller environment and strips any prior `GIT_OPTIONAL_LOCKS=` entry instead.

## Verification
`gofmt -l .`, `go vet ./internal/gitexec ./cmd/evolve`, `go vet -tags acs ./acs/cycle2766`, `go test -count=1 ./internal/gitexec`, and `go test -tags acs -count=1 ./acs/cycle2766` all passed.

## Compatibility
Existing `Git` struct literals, `Default(dir)`, `Isolated(dir)`, and `DirtyPaths` outputs remain unchanged; only `GIT_OPTIONAL_LOCKS=0` is added to `DirtyPaths` and `ReadOnly(dir)`.

## Limitations
Protected `go/internal/core/git_porcelain.go` (`gitCapture` / `defaultGitDirtyPaths`) lies outside a lane's write surface and remains unchanged for console follow-up.
