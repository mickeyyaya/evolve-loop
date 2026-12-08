---
score_cap:
  - criterion: "gc stops by pid a cat reader of ppid 1 whose seat lease is finished, and spares the reader of a live lease"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestPlanSeatPipeReaders_|TestReapSeatPipeReaders_' ./internal/gc"
  - criterion: "gc never selects an unrelated cat or a process by a name near cat"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestPlanSeatPipeReaders_AnUnrelatedCat|TestPlanSeatPipeReaders_ANameCloseToCat' ./internal/gc"
  - criterion: "the evolve gc verb runs the sweep, previews it in dry-run and prints the count of stopped readers"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestGCSeatPipeReaders_|TestRunGC_TheGCVerbRunsTheSeatPipeReaderSweep' ./internal/cli/gccmd"
---

# Eval: evolve gc reaps orphaned seat pipe readers of finished seats

> Pins the contract of the seat pipe reader sweep of `evolve gc`. On the host, 132 idle cat processes of ppid 1, two to four days old, remained from old tmux seat pipes. The sweep selects a reader by its recorded lease and its pid, never by a command pattern. Source incident: wave 201 boundary checklist.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| finished-lease-orphan | A cat of ppid 1 with a finished lease is stopped by pid | 4/10 | `go test -run 'TestPlanSeatPipeReaders_\|TestReapSeatPipeReaders_' ./internal/gc` |
| no-name-pattern | An unrelated cat and a near name are never selected | 5/10 | `go test -run 'TestPlanSeatPipeReaders_AnUnrelatedCat' ./internal/gc` |
| verb-wiring | The gc verb previews, stops and counts the readers | 5/10 | `go test -run 'TestGCSeatPipeReaders_' ./internal/cli/gccmd` |
