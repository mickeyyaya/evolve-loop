---
score_cap:
  - criterion: "A cause whose actions are all administrative or weakest, or that has no action, fails the check once the retrospective reaches actions-filed"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestCheck_ACauseWithOnlyAdministrativeActionsFails$' ./internal/incidentkb"
  - criterion: "An engineer or stronger action names a guard: a test name must resolve through Resolver.Test, and an empty guard fails"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestCheck_AnEngineerActionNamesAGuardThatExists$' ./internal/incidentkb"
  - criterion: "An administrative or weakest action needs a dated expiry and a pair with a stronger action of the same retrospective"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestCheck_AnAdministrativeActionNeedsAnExpiryAndAPair$' ./internal/incidentkb"
  - criterion: "evolve issue check reaches the rule from the CLI (the production caller)"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestRunIssue_CheckRefusesARetroCauseWithOnlyAWeakAction|TestRunIssue_CheckResolvesTheGuardOfAnEngineerAction)$' ./cmd/evolve"
  - criterion: "No record has status fixed and actions: []"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2817_004_' ./acs/cycle2817"
---

# Eval: action strength of a retrospective cause (plan D33, I19)

> Pins the rule that each cause of an `incident-retro/1` retrospective has an action at engineer tier or stronger that names a guard that exists, and that a weak action has an expiry and a pair. Source: plan docs/plans/incident-retrospective-2026-11.md D33 and I19, cycle 2817.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| weak-cause | only weak actions fail | 7/10 | `go test -run TestCheck_ACauseWithOnlyAdministrativeActionsFails` |
| guard-exists | the guard resolves | 7/10 | `go test -run TestCheck_AnEngineerActionNamesAGuardThatExists` |
| bounded-weak | expiry and pair | 7/10 | `go test -run TestCheck_AnAdministrativeActionNeedsAnExpiryAndAPair` |
| caller | CLI reaches the rule | 7/10 | `go test -run TestRunIssue_CheckRefusesARetroCauseWithOnlyAWeakAction ./cmd/evolve` |
| fixed-with-action | no fixed record with empty actions | 6/10 | `go test -tags acs -run TestC2817_004_ ./acs/cycle2817` |
