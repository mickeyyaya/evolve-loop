---
score_cap:
  - criterion: "Both acsassert go test runners give go test the same -timeout below the bound"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2836_001_' ./acs/cycle2836"
  - criterion: "A hung run of each runner ends at the same named bound"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2836_002_' ./acs/cycle2836"
  - criterion: "A timeout panic with no bound reached is not a bound hit, and one after the injected bound still is"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2836_003_|TestC2836_004_)' ./acs/cycle2836"
  - criterion: "The cap-fit tests still fail when subprocessCap outgrows the lane budget"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestSubprocessCapFitsGoTimeout' ./pkg/acsassert"
  - criterion: "The inboxtest package doc and its package note name the same consumers"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2836_006_' ./acs/cycle2836"
---

# Eval: Close the round-2 review notes of the ACS subprocess bound

> Pins the four acceptance items of acs-subprocess-bound-review-followups: one bound policy for both acsassert go test runners, the cap-fit relation, bound hits judged by a reached bound and not by panic text alone, and one statement of the inboxtest consumers. Source: PR 1709 round-2 review, cycle 2836.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| one-policy | same -timeout in both runners | 6/10 | `go test -tags acs -run '^TestC2836_001_' ./acs/cycle2836` |
| same-bound | hung runs name one bound | 6/10 | `go test -tags acs -run '^TestC2836_002_' ./acs/cycle2836` |
| bound-from-context | panic text alone is no hit; a reached bound is | 7/10 | `go test -tags acs -run '^(TestC2836_003_|TestC2836_004_)' ./acs/cycle2836` |
| cap-fit | cap-fit tests stay green and strict | 6/10 | `go test -run '^TestSubprocessCapFitsGoTimeout' ./pkg/acsassert` |
| doc-parity | package doc matches package note | 5/10 | `go test -tags acs -run '^TestC2836_006_' ./acs/cycle2836` |
