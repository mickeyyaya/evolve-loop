---
score_cap:
  - criterion: "The router header pin still passes with the rewritten scout persona"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run TestPersonaTemplates_CarryTheHeaderLines ./internal/router"
  - criterion: "The scout persona keeps the scout report contract sections and header lines"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run 'TestC2714_01[2-6]' ./acs/cycle2714"
  - criterion: "The scout-reading pins of cycle412 and cycle419 match the new persona"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run 'TestC2714_00[67]' ./acs/cycle2714"
  - criterion: "The plan records the before reading and the before and after counts"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run 'TestC2714_(008|009|010|011)' ./acs/cycle2714"
---

# Eval: Scout persona diet, step P2

> Pins the scout persona rewrite of step P2 of `docs/plans/persona-diet-2026-11.md`.
> Source incident: cycle 2691 built the rewrite, then lost the build to a whole-package
> run of `go/acs/cycle1647` inside a cycle predicate. Every grader below runs one named
> package or one named test, never `acs/cycle1647`, `acs/cycle1769` or `./...`.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| router-pin | Header lines stay in the three scout files | 6/10 | `go test -run TestPersonaTemplates_CarryTheHeaderLines ./internal/router` |
| contract-survives | Report sections, headers, gates and frontmatter stay | 6/10 | `go test -tags acs -run 'TestC2714_01[2-6]' ./acs/cycle2714` |
| stale-pins-updated | Old scout pins in cycle412 and cycle419 pass | 7/10 | `go test -tags acs -run 'TestC2714_00[67]' ./acs/cycle2714` |
| plan-readings | Before reading and counts recorded in the plan | 7/10 | `go test -tags acs -run 'TestC2714_(008|009|010|011)' ./acs/cycle2714` |

## Graders

- [code] `cd go && go test -count=1 ./internal/prompts ./internal/router ./internal/phasecoherence` exits 0
- [code] `cd go && go test -count=1 -run TestExplanationPersonaAndSchemaContract_NoDrift ./internal/explanationdocs` exits 0
- [code] `cd go && go test -count=1 -tags acs ./acs/cycle2714` exits 0
- [code] negative: `cd go && go test -count=1 -tags acs -run TestC2714_017 ./acs/cycle2714` exits 0, so a persona with no Selected Tasks section is rejected by the contract check
