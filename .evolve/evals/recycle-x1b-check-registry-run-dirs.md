---
score_cap:
  - criterion: "A run dir of a continuation-bound cycle stays past delete_after_days and archive_after_days"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 ./internal/gc -run 'TestRunDirsCheck_ARunDirOfAContinuationBoundCycleStaysPastTheLadder' && go test -count=1 ./cmd/evolve -run 'TestX1b_RunGCKeepsTheRunDirOfAContinuationBoundCycleOnBothBranches'"
  - criterion: "An archived run older than the retention goes and the rest of .evolve/archive stays"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 ./internal/gc -run 'TestRunDirsCheck_AnArchivedRunOlderThanTheRetentionGoes|TestRunDirsCheck_TheArchiveRetentionHasANinetyDayDefault'"
  - criterion: "The gc check report lists each run dir with its rule"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/gc -run 'TestRunDirsCheck_TheReportListsEachRunDirWithItsRule' && go test -count=1 ./cmd/evolve -run 'TestX1b_GCCheckOnlyRunDirsListsEachRunDirWithItsRule'"
---

# Eval: gc check registry covers the run-dir ladder

> Pins the run-dir check of the gc registry (plan PR #1585, X1b): a continuation-bound cycle keeps its run dir on the archive and the delete branch, an archived run past `runs.archive_retention_days` is deleted by a dedicated path, and the check report lists each run dir with its rule. Source incident: the run ladder had no continuation guard and `.evolve/archive/runs` had no retention.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| bound-cycle-kept | bound run dir survives both ladder branches, in the check and in `evolve gc` | 4/10 | `go test ./internal/gc -run TestRunDirsCheck_ARunDirOfAContinuationBoundCycleStaysPastTheLadder` |
| archive-retention | expired archived run goes, sibling archive dirs stay, default 90 days | 5/10 | `go test ./internal/gc -run TestRunDirsCheck_AnArchivedRunOlderThanTheRetentionGoes` |
| report-rules | each run dir has one item with its rule | 6/10 | `go test ./internal/gc -run TestRunDirsCheck_TheReportListsEachRunDirWithItsRule` |
