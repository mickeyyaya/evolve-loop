---
score_cap:
  - criterion: "The run-id shape is derived from the Go time layout in gcpolicy"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2833_002_' ./acs/cycle2833"
  - criterion: "The run-id glob, regex, parser and formatter still agree and reject near misses"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2833_001_' ./acs/cycle2833"
  - criterion: "One shared helper holds the os.SameFile test and both internal/gc and cmd/evolve call it"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2833_004_' ./acs/cycle2833"
  - criterion: "The log-retention planner keeps the current run dir whatever path names it"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2833_003_' ./acs/cycle2833"
  - criterion: "The gcpolicy package note says LogsTTLDays prunes every log category"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2833_005_' ./acs/cycle2833"
---

# Eval: The small log-retention leftovers

> Pins the three leftovers of the log-retention work (inbox item log-retention-small-leftovers, cycle 2833): one home for the run-id layout and its shape, one home for the same-file test, and a gcpolicy note that matches what LogsTTLDays prunes now.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| layout-derived-shape | Shape derived from the time layout | 7/10 | `go test -tags acs -run TestC2833_002_ ./acs/cycle2833` |
| run-id-agreement | Glob, regex, parser and formatter agree | 8/10 | `go test -tags acs -run TestC2833_001_ ./acs/cycle2833` |
| one-same-file-home | One shared os.SameFile helper | 7/10 | `go test -tags acs -run TestC2833_004_ ./acs/cycle2833` |
| same-file-behaviour | Planner keeps current run dir | 8/10 | `go test -tags acs -run TestC2833_003_ ./acs/cycle2833` |
| current-note | Note names every log category | 6/10 | `go test -tags acs -run TestC2833_005_ ./acs/cycle2833` |
