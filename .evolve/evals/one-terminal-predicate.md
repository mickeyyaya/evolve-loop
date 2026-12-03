---
score_cap:
  - criterion: "No ModeCharDevice terminal predicate remains in non-test code outside internal/term"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2761_001_' ./acs/cycle2761"
  - criterion: "The terminal stand-in tests open a real pty and never /dev/null"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2761_002_' ./acs/cycle2761"
  - criterion: "TestAgentRun_InputErrors and the ship manual-confirm test pass on a real pty"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2761_003_' ./acs/cycle2761"
  - criterion: "primaryInput, stdinCarriesRequest and every termtest function are at 100% statement coverage"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2761_00[456]_' ./acs/cycle2761"
  - criterion: ".cover-split and the repo contract register the termtest package and the tree-reading guard test"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2761_00[789]_' ./acs/cycle2761"
---

# Eval: One terminal predicate

> Three callers (agentcmd/input.go, ship/verify.go, phasecmd/phase_cycle.go) read the ModeCharDevice
> mode bit as "is a terminal", so /dev/null counted as a terminal. internal/term.IsTerminal asks the
> kernel with an ioctl. This eval pins the move to that one predicate, the pty stand-in in the tests,
> and the coverage and registration gates that failed the continuation of cycle 2718.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| guard | no mode-bit predicate outside term | 4/10 | `TestC2761_001_NoModeCharDevicePredicateOutsideTerm` |
| pty-seam | named tests leave /dev/null | 5/10 | `TestC2761_002_TerminalStandInTestsOpenAPtyNotDevNull` |
| behavior | named tests pass on a pty | 5/10 | `TestC2761_003_TheTwoNamedTestsPassOnARealPty` |
| coverage | changed functions at 100% | 6/10 | `TestC2761_004_`, `_005_`, `_006_` |
| registration | cover-split and repocontract entries | 6/10 | `TestC2761_007_`, `_008_`, `_009_` |
