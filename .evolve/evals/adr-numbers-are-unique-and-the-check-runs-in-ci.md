---
score_cap:
  - criterion: "Each ADR number names exactly one file under docs/architecture/adr"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestADRNumbersAreUnique_EachNumberOnMainNamesOneFile$' ./internal/docsfloor"
  - criterion: "The duplicate-number check detects a shared number and passes a clean directory (it is not a no-op)"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestADRNumbersAreUnique_Fixture' ./internal/docsfloor"
  - criterion: "The renumbered hop-rule ADR and every reference to it resolve"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2746_003' ./acs/cycle2746"
---

# Eval: ADR numbers are unique and the check runs in CI

> Two files carried ADR-0172 on main. The only check that refused a duplicate
> number, `TestC1818_010_EveryADRNumberNamesExactlyOneFile`, sits under
> `go/acs/cycle1818` with the `acs` build tag, so CI never ran it. This eval pins
> the check in a test of the normal suite (`go/internal/docsfloor`) that
> `go test ./...` runs, and pins the renumbering of the later hop-rule ADR.
> Source incident: cycle 2746 inbox item.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| unique-numbers | one file per ADR number on the real tree | 6/10 | `go test -run TestADRNumbersAreUnique_EachNumberOnMainNamesOneFile ./internal/docsfloor` |
| detector-not-noop | a shared number is detected, a clean set passes | 7/10 | `go test -run TestADRNumbersAreUnique_Fixture ./internal/docsfloor` |
| links-resolve | renumbered ADR title, links and package-doc headings agree | 6/10 | `go test -tags acs -run TestC2746_003 ./acs/cycle2746` |
