---
score_cap:
  - criterion: "Each rule L1 to L7 rejects a failing fixture and accepts a passing fixture"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestPersonaStandardLint' ./internal/prompts"
  - criterion: "The lint reports findings as warnings and does not fail the run"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestPersonaStandardLint_WarnsOnly' ./internal/prompts"
  - criterion: "The lint runs on the current agents/ tree without a panic"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestPersonaStandardLint_RealTree' ./internal/prompts"
---

# Eval: A persona-standard lint checks rules L1 to L7 as a warning

> Source: inbox item persona-diet-c4-persona-standard-lint, docs/conventions/persona-writing.md section 9.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| fixtures | L1-L7 each have a fail and a pass fixture | 6/10 | go test -run TestPersonaStandardLint |
| warn-only | findings never fail the run | 7/10 | TestPersonaStandardLint_WarnsOnly |
| real-tree | lint runs over agents/ | 7/10 | TestPersonaStandardLint_RealTree |
