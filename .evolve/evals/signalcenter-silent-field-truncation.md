---
score_cap:
  - criterion: "A guard names every registered code that declares more than MaxFields fields"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestFieldLimit_FieldOverflowsNamesEachCodeThatDeclaresMoreThanMaxFields$' ./internal/signalcenter"
  - criterion: "Emitting more than MaxFields fields also emits one drift WARN naming the dropped keys"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestEmit_MoreThanMaxFieldsAlsoEmitsOneDriftWarnNamingTheDroppedKeys$' ./internal/signalcenter"
  - criterion: "No code registered in the binary declares more than MaxFields fields"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestSignals_NoCodeRegisteredInTheBinaryDeclaresMoreThanMaxFields$' ./cmd/evolve"
---

# Eval: signalcenter field truncation is no longer silent

> Pins the field limit of the signal center. `Normalize` keeps at most `MaxFields` (12) fields and drops the rest. Before this unit the drop was silent, and LATENCY_SPAN declared 14 or more fields. Source: inbox item signalcenter-silent-field-truncation, cycle 2781.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| guard-names-code | the guard names each over-limit code | 6/10 | `TestFieldLimit_FieldOverflowsNamesEachCodeThatDeclaresMoreThanMaxFields` |
| drift-on-truncation | one drift WARN names the dropped keys | 7/10 | `TestEmit_MoreThanMaxFieldsAlsoEmitsOneDriftWarnNamingTheDroppedKeys` |
| no-code-over-limit | no registered code exceeds the limit | 6/10 | `TestSignals_NoCodeRegisteredInTheBinaryDeclaresMoreThanMaxFields` |
