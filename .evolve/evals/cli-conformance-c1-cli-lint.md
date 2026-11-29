---
score_cap:
  - criterion: "evolve cli lint passes on the tracked tree against its tracked shrink-only baseline"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2709_001_' ./acs/cycle2709"
  - criterion: "a break missing from the baseline and a stale baseline entry both fail the lint"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2709_00[34]_' ./acs/cycle2709"
  - criterion: "reference drift in both directions is a new finding"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2709_00[56]_' ./acs/cycle2709"
  - criterion: "evolve --help lists every non-alias verb once, from the registry, with summaries of 80 characters or fewer"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2709_00[78]_' ./acs/cycle2709"
  - criterion: "evolve --help has no single-dash long flag and groups verbs by task"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2709_0(09|10)_' ./acs/cycle2709"
  - criterion: "the clilint package tests pass and the package is enrolled in the apicover gate"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2709_01[34]_' ./acs/cycle2709"
---

# Eval: CC-1 evolve cli lint, registry-backed help, reference drift check

> Pins the contract of `evolve cli lint` (rules of docs/conventions/cli-design.md section 10), the
> help of `evolve --help` generated from `go/cmd/evolve/registry.go`, and the drift check against
> docs/reference/evolve-commands.md. Source: docs/plans/cli-conformance-2026-11.md component CC-1,
> cycle 2709.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| lint-green | lint passes on the tracked tree with a tracked baseline | 4/10 | `go test -tags acs -run TestC2709_001_ ./acs/cycle2709` |
| ratchet | a new break and a stale entry fail | 5/10 | `go test -tags acs -run TestC2709_00[34]_ ./acs/cycle2709` |
| drift | the reference drifts in either direction | 6/10 | `go test -tags acs -run TestC2709_00[56]_ ./acs/cycle2709` |
| help-coverage | each verb once, registry summary, 80 characters | 5/10 | `go test -tags acs -run TestC2709_00[78]_ ./acs/cycle2709` |
| help-shape | long flags and task groups | 6/10 | `go test -tags acs -run TestC2709_0(09|10)_ ./acs/cycle2709` |
| package | clilint tests and apicover enrollment | 6/10 | `go test -tags acs -run TestC2709_01[34]_ ./acs/cycle2709` |
