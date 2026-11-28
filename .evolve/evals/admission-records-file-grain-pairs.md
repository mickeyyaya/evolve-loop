---
score_cap:
  - criterion: "A file-grain admission records its pair and cells through Admitter.OnFileGrain"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run FileGrain ./internal/admission/"
  - criterion: "The pool launch emits the file-grain signal and carries the holder to the lane"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run FileGrain ./internal/orchestrator/"
  - criterion: "The wave counts file-grain admissions and failures apart from optimistic ones"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run FileGrain ./internal/wave/ ./internal/wavemeasure/"
  - criterion: "evolve wave status shows the file-grain fail rate"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run FileGrain ./cmd/evolve/"
---

# Eval: Admission records file-grain pairs and their outcomes

> Pins the file-grain signal chain of cycle 2694: a lane admitted beside another file of one leaf package (file_cells) records its pair and cells, reports its later outcome through the existing lane failure watcher, and the wave shows the fail rate. The admit decision never changes.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| detection | pair and cells recorded; none for same file, other package, empty file_cells, reach-optimistic pair | 5/10 | `go test -run FileGrain ./internal/admission/` |
| launch | signal with todo, held_by, cells; holder env set | 6/10 | `go test -run FileGrain ./internal/orchestrator/` |
| measure | counts and rate, disjoint from optimistic | 6/10 | `go test -run FileGrain ./internal/wave/ ./internal/wavemeasure/` |
| report | wave status JSON and text | 6/10 | `go test -run FileGrain ./cmd/evolve/` |
