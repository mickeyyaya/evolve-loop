---
score_cap:
  - criterion: "withdraw removes the record from the next batch order and keeps it readable with its reason"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestWithdrawRemovesTheRecordFromTheNextBatchAndKeepsItReadableWithItsReason|TestWithdrawRefusesWhatItCannotMoveAndLeavesTheOrderAlone)$' ./cmd/evolve"
---

# Eval: withdraw a superseded record

> Pins the `evolve integration withdraw` verb. The landed-on-main settle needs a protected path, so the console makes that change. Source incident: batch 14 of 2026-12-02 ejected cl/latency-policy-m1 on a textual conflict, because its content had landed inside cl/eval-docs-m2 as another commit. The console then moved the record by hand into the superseded store. Cycle 2743 closes that gap.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| withdraw-journey | the withdrawn record leaves the batch and stays readable with reason and landing | 4/10 | `go test -run TestWithdraw... ./cmd/evolve` |
