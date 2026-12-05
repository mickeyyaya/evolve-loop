---
score_cap:
  - criterion: "Section 5.2 of the command reference holds one caller-audit row for each of the 36 dead-verb candidates, with real citations and a decision that follows from the callers"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 ./acs/cycle2797 -run '^(TestC2797_001_|TestC2797_002_|TestC2797_003_|TestC2797_004_)'"
  - criterion: "The eight zero-caller verbs with a gone or replaced target leave the registry, the binary, the reference page and the lint baseline"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 ./acs/cycle2797 -run '^(TestC2797_005_|TestC2797_006_|TestC2797_007_)'"
  - criterion: "No verb outside the candidate list moves in the registry, and each kept candidate still answers --help"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 ./acs/cycle2797 -run '^(TestC2797_008_|TestC2797_009_)'"
  - criterion: "evolve cli lint reports no new finding, and the registry, help and lint test suites pass"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 ./acs/cycle2797 -run '^(TestC2797_010_|TestC2797_011_)'"
---

# Eval: CC-5 retire dead verbs after a caller check

> Pins the three criteria of inbox item cli-conformance-c5-retire-dead-verbs. Section 5.2 of docs/reference/evolve-commands.md lists 14 strong and 22 weak dead-verb candidates. The eval requires a recorded caller audit, the retirement of each verb with no caller, and a green registry, help and lint suite. Source: cycle 2797.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| audit-recorded | one audited row per candidate, citations real, columns match an independent scan | 5/10 | `go test -tags acs ./acs/cycle2797 -run 'TestC2797_00[1-4]_'` |
| retired-gone | the eight zero-caller verbs are absent from registry, binary, page and baseline | 5/10 | `go test -tags acs ./acs/cycle2797 -run 'TestC2797_00[5-7]_'` |
| no-collateral | non-candidate verbs unchanged, kept candidates still answer help | 6/10 | `go test -tags acs ./acs/cycle2797 -run 'TestC2797_00[89]_'` |
| suites-green | cli lint has no new finding, registry, help and lint tests pass | 6/10 | `go test -tags acs ./acs/cycle2797 -run 'TestC2797_01[01]_'` |
