---
score_cap:
  - criterion: "evolve gc removes a read-only stale directory under the temp root"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2782_001_ReadOnlyStaleDirUnderTempRootIsRemoved ./acs/cycle2782"
  - criterion: "evolve gc gives a WARN with the path and exits 0 for an entry it cannot remove"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2782_002_UnremovableEntryGivesWarnWithPathAndExitsZero ./acs/cycle2782"
  - criterion: "evolve gc exits 0 when the temp sweep itself errors"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2782_003_BoundaryGCNeverFailsOnATempSweepError ./acs/cycle2782"
---

# Eval: gc temp sweep tolerates read-only leftovers

> Pins the gc pipeline-temp sweep contract. A read-only leftover of a killed test made `evolve gc` exit 1, and the wave boundary stopped at the gc step. Source incident: cycle 2782 inbox item gc-temp-sweep-fails-the-boundary-on-a-read-only-test-leftover.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| read-only-reap | A read-only stale dir is removed | 6/10 | `go test -tags acs -run TestC2782_001 ./acs/cycle2782` |
| warn-not-fail | An unremovable entry gives WARN and rc 0 | 7/10 | `go test -tags acs -run TestC2782_002 ./acs/cycle2782` |
| sweep-error-rc0 | A sweep error never fails the boundary gc | 7/10 | `go test -tags acs -run TestC2782_003 ./acs/cycle2782` |
