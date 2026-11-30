---
score_cap:
  - criterion: "The enforce-lane refusal test passes while the host Sockets reaper reports a kill"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2726_001_' ./acs/cycle2726"
  - criterion: "Each runCycleRun test that compares stderr exactly calls noopCycleRunReapers"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCycleRunReapers_' ./cmd/evolve"
  - criterion: "gcOrphanSessions is unchanged and still reports kills"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2726_003_' ./acs/cycle2726"
---

# Eval: Cycle-run stderr tests inject the reapers

> Pins the three criteria of inbox item cycle-run-stderr-tests-inject-the-reapers (cycle 2726). A host orphan-socket reaper that reports a kill adds a line to the stderr that two cycle-run tests compare exactly.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| host-independent-stderr | refusal test passes under a killing Sockets reaper | 6/10 | `go test -tags acs -run ^TestC2726_001_ ./acs/cycle2726` |
| one-helper-structure | exact-stderr tests call the helper | 6/10 | `go test -run ^TestCycleRunReapers_ ./cmd/evolve` |
| no-production-change | cmd_loop_control.go unchanged | 7/10 | `go test -tags acs -run ^TestC2726_003_ ./acs/cycle2726` |
