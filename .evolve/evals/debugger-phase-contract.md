---
score_cap:
  - criterion: "the debugger phase has a registered JSON contract for debug-decision.json"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2824_001' ./acs/cycle2824"
  - criterion: "a debugger decision without the action key, as non-JSON, or absent fails the gate; valid and legacy-alias decisions pass"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2824_00[2-5]' ./acs/cycle2824"
  - criterion: "the reviewer blocks a bad debugger decision and verifies a good one instead of failing open"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2824_00[67]' ./acs/cycle2824"
  - criterion: "a phase with no resolvable contract is reported once at reviewer registration, through both catalog constructors, and registered phases are not"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2824_00[89]' ./acs/cycle2824"
  - criterion: "the shipped registry does not shadow the debugger recovery map, and core recoveryTarget still maps RESHIP to ship"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2824_01[01]' ./acs/cycle2824"
---

# Eval: the debugger phase registers a deliverable contract

> Pins ADR-level behavior for the debugger gate: before this cycle phasecontract had no "debugger" key, so deliverable.VerifyWithStage returned "no contract registered" and the reviewer emitted GATE_CONTRACT_FAIL_OPEN for every debugger run. The source incident is cycle 2824 (inbox item the-debugger-phase-has-a-deliverable-contract-so-its-gate-does-not-fail-open).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| registered-contract | debugger resolves a JSON contract for debug-decision.json | 4/10 | `go test -tags acs -run TestC2824_001 ./acs/cycle2824` |
| gate-verdicts | bad decisions fail, good and legacy decisions pass | 5/10 | `go test -tags acs -run TestC2824_00[2-5] ./acs/cycle2824` |
| reviewer-wiring | the reviewer blocks or verifies, never fails open | 6/10 | `go test -tags acs -run TestC2824_00[67] ./acs/cycle2824` |
| registration-report | an unregistered phase is reported once at registration | 6/10 | `go test -tags acs -run TestC2824_00[89] ./acs/cycle2824` |
| recovery-map | the registry debugger entry keeps the recovery map (audit rejection H1/H2) | 7/10 | `go test -tags acs -run TestC2824_01[01] ./acs/cycle2824` |
