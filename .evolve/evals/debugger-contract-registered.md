---
score_cap:
  - criterion: "the debugger phase resolves a registered JSON contract for debug-decision.json, so its gate decides instead of failing open"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2852_00[1-7]' ./acs/cycle2852"
  - criterion: "a catalog phase with no resolvable contract is reported once at registration as a config warning, never as a gate pass"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2852_00[89]' ./acs/cycle2852"
---

# Eval: the debugger phase has a deliverable contract so its gate does not fail open

> Pins two behaviors of the contract gate. The debugger phase resolves a registered contract, so a debugger deliverable that lacks its required key fails the gate. A phase that has no contract is reported once when the reviewer is built, not as a runtime pass. Source incident: the debugger phase had no registry key, so every run ended in GATE_CONTRACT_FAIL_OPEN (cycle 2824, continued in cycle 2852).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| registered-contract | the debugger gate decides and blocks a decision without `action` | 4/10 | `go test -tags acs -run 'TestC2852_00[1-7]' ./acs/cycle2852` |
| registration-report | one config-warning report per contract-less catalog phase, at registration | 6/10 | `go test -tags acs -run 'TestC2852_00[89]' ./acs/cycle2852` |
