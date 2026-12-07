---
score_cap:
  - criterion: "Audit repair and evolve convergence decide each reach CONVERGENCE_REDESIGN and CONVERGENCE_TO_OPERATOR through their production callers, and a subject at three blocks reaches neither"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run TestC2841_001 ./acs/cycle2841"
  - criterion: "At shadow the audit repair flow and the verb output and exit code do not change while the signal fires, and enforce stops both"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run TestC2841_002 ./acs/cycle2841"
  - criterion: "An equality test reads the whole six-part text of each new signal for each entry"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run TestC2841_003 ./acs/cycle2841"
  - criterion: "A message with a missing cause fails the signalcenter helper and a message with all six parts passes"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run TestC2841_004 ./acs/cycle2841"
  - criterion: "signal-codes.md lists both codes and matches the registry"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2841_005 ./acs/cycle2841"
---

# Eval: Audit repair and evolve convergence decide act on redesign

> Pins components R3, R6 and P2 of `docs/plans/pipeline-blockers-2026-11.md` for two of the three entries. Before cycle 2841, `convergence.Decide` returned `ActionRedesign` and `ActionToOperator`, but no entry acted on them and no `CONVERGENCE_REDESIGN` code existed. The code-review loop entry needs `go/internal/codereview/`, a protected surface, so the console owns it. The source is the inbox item `pipeline-blockers-r3-entries-act-on-redesign`.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| wiring | Two entries reach both signals, and three blocks reach neither | 3/10 | `go test -tags acs -run TestC2841_001 ./acs/cycle2841` |
| shadow-flow | Shadow keeps the flow and fires the signal, and enforce stops | 3/10 | `go test -tags acs -run TestC2841_002 ./acs/cycle2841` |
| signal-equality | Each whole signal text equals its six-part expectation | 4/10 | `go test -tags acs -run TestC2841_003 ./acs/cycle2841` |
| helper | A missing cause fails the helper | 4/10 | `go test -tags acs -run TestC2841_004 ./acs/cycle2841` |
| doc | The generated code doc lists both codes | 6/10 | `go test -tags acs -run TestC2841_005 ./acs/cycle2841` |
