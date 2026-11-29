---
score_cap:
  - criterion: "the gc check report lists each finished-cycle orphan and each dispatch process with its pid, its rule and its cwd or comm, and spares live and attached processes"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2706_00[1236]_' ./acs/cycle2706"
  - criterion: "each kill goes through the injected sender, a failed signal wraps the sender error, a check report signals nothing, and a missing sender refuses"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2706_00[4568]_' ./acs/cycle2706"
  - criterion: "the check selects exactly what ReapFinishedCycleOrphans and PlanDispatchProcesses select, with the same rule names"
    max_if_missing: 8
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2706_007_' ./acs/cycle2706"
---

# Eval: The gc check registry covers the process reaps

> Pins the processes check of `evolve gc check`: each orphan and each stale dispatch process appears with its pid, rule and evidence. Each kill uses the injected sender and no test signals a real process. The reap rules stay the ones that `ReapFinishedCycleOrphans` and `PlanDispatchProcesses` apply. Source: inbox item recycle-x1e-check-registry-processes (plan PR #1585 D10, X1e); retry of cycle 2617, whose build failed the test-audit ratchet on an error-text match.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| report-shape | each process listed with pid, rule and evidence; live and attached spared | 8/10 | `go test -tags acs -run 'TestC2706_00[1236]_' ./acs/cycle2706` |
| injected-sender | kills through the sender only; failure wraps the sentinel | 8/10 | `go test -tags acs -run 'TestC2706_00[4568]_' ./acs/cycle2706` |
| preservation | same selection and rule names as the existing reaps | 8/10 | `go test -tags acs -run 'TestC2706_007_' ./acs/cycle2706` |
