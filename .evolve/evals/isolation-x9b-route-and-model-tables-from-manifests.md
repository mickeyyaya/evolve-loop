---
score_cap:
  - criterion: "llmroute.Drivers, Binary, Family and DefaultDriverForFamily keep their values and agree with the manifest files"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2878_001|TestC2878_002' ./acs/cycle2878"
  - criterion: "llmroute.go, picker.go and effort.go name no CLI family literal"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2878_003|TestC2878_004' ./acs/cycle2878"
  - criterion: "a new manifest with a known parsers.picker format id lists its models with no Go change"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2878_005|TestC2878_006|TestC2878_007|TestC2878_008' ./acs/cycle2878"
  - criterion: "the composition root of cmd/evolve builds the picker parsers from the manifests"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2878_009' ./acs/cycle2878"
  - criterion: "the spec section 11.1 and the two package notes describe the manifest tables; PickerFormat is at 100% coverage"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2878_010|TestC2878_011' ./acs/cycle2878"
---

# Eval: LLM isolation X9b, the route and model tables read the manifests

> Pins the move of the `llmroute` driver, binary and family tables and the `modelquery` picker table from Go literals to the bridge manifests. The picker table becomes a registry of format ids (`claude-picker-v1`, `codex-picker-v1`, `agy-picker-v1`), and each manifest names its id in `parsers.picker`. Source: cycle 2878, inbox item `isolation-x9b-route-and-model-tables-from-manifests`. Acceptance 1 (the guard test over `llmroute` and `modelquery`) is deferred to the console, because `go/internal/guards/` is a protected path.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| route-values | Same values before and after; agree with the manifest files | 4/10 | `go test -tags acs -run 'TestC2878_001\|TestC2878_002' ./acs/cycle2878` |
| no-family-literal | No family literal in the three table files | 5/10 | `go test -tags acs -run 'TestC2878_003\|TestC2878_004' ./acs/cycle2878` |
| manifest-picker | A new manifest lists its models with no Go change | 5/10 | `go test -tags acs -run 'TestC2878_005..008' ./acs/cycle2878` |
| wiring | The composition root calls `bridge.PickerParsers` | 6/10 | `go test -tags acs -run TestC2878_009 ./acs/cycle2878` |
| docs-coverage | Spec, package notes, `PickerFormat` coverage | 7/10 | `go test -tags acs -run 'TestC2878_010\|TestC2878_011' ./acs/cycle2878` |
