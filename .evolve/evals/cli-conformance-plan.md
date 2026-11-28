---
score_cap:
  - criterion: "every row of the policy deviation table maps to a defined component with its count copied verbatim"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2696_001|TestC2696_002)' ./acs/cycle2696"
  - criterion: "the plan defines the five components: cli lint, renames with aliases, exit codes, inspect verbs, dead-verb retirement"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2696_003' ./acs/cycle2696"
  - criterion: "each component has exactly one complete inbox item that names the component and the plan, and no orphan item exists"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2696_004|TestC2696_005)' ./acs/cycle2696"
  - criterion: "the plan passes ste-lint strict and the component items pass inbox lint"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2696_006|TestC2696_007)' ./acs/cycle2696"
  - criterion: "the plan records open questions O1 and O2 and its links resolve"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2696_008|TestC2696_009)' ./acs/cycle2696"
---

# Eval: plan the move of evolve to the CLI design policy

> Pins the two acceptance criteria of inbox item cli-conformance-plan. The plan at
> docs/plans/cli-conformance-2026-11.md maps each row of section 11 of
> docs/conventions/cli-design.md to a component, and each component has an inbox
> item. Source: cycle 2696.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| deviation-map | each policy row maps to a component, no invented row | 4/10 | `go test -tags acs -run '^(TestC2696_001\|TestC2696_002)' ./acs/cycle2696` |
| components | the five required components exist | 5/10 | `go test -tags acs -run '^TestC2696_003' ./acs/cycle2696` |
| inbox-items | one complete item for each component, no orphan | 4/10 | `go test -tags acs -run '^(TestC2696_004\|TestC2696_005)' ./acs/cycle2696` |
| lint | ste-lint strict and inbox lint are clean | 6/10 | `go test -tags acs -run '^(TestC2696_006\|TestC2696_007)' ./acs/cycle2696` |
| open-questions | O1 and O2 recorded, links resolve | 7/10 | `go test -tags acs -run '^(TestC2696_008\|TestC2696_009)' ./acs/cycle2696` |
