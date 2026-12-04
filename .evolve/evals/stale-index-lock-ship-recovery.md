---
score_cap:
  - criterion: "A read-only git status of the scanners and the floor sets GIT_OPTIONAL_LOCKS=0, so a killed call leaves no index.lock"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestReadOnly_StatusLeavesTheStatDirtyIndexUntouched' ./internal/gitexec"
  - criterion: "Ship removes a stale unheld index.lock before it stages"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestStageTrackedEdits_AStaleUnheldIndexLockIsRemovedAndTheStageSucceeds' ./internal/phases/ship"
  - criterion: "Ship never removes a held index.lock"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestStageTrackedEdits_AHeldIndexLockIsKeptAndTheStageFails' ./internal/phases/ship"
---

# Eval: A killed read-only git call leaves no stale index.lock

> Pins the prevention and the recovery for the stale `index.lock` that failed the ship of cycle 2748. A read-only `git status` takes `index.lock` to refresh a stat-dirty index unless `GIT_OPTIONAL_LOCKS=0`. A scanner pack killed at its deadline then leaves the lock. The shared read-only helper in `gitexec` removes the cause. The ship stage removes a stale lock that no process holds (shipped in 6233a74c93).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| prevention | read-only git runs with GIT_OPTIONAL_LOCKS=0 | 5/10 | `go test -run TestReadOnly_StatusLeavesTheStatDirtyIndexUntouched ./internal/gitexec` |
| recovery | stale unheld lock removed before staging | 6/10 | `go test -run TestStageTrackedEdits_AStaleUnheldIndexLockIsRemovedAndTheStageSucceeds ./internal/phases/ship` |
| safety | a held lock is kept | 7/10 | `go test -run TestStageTrackedEdits_AHeldIndexLockIsKeptAndTheStageFails ./internal/phases/ship` |
