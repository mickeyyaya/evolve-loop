---
score_cap:
  - criterion: "A call by an old verb name prints exactly one deprecation line on stderr and nothing on stdout"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_001|TestC2872_004' ./acs/cycle2872"
  - criterion: "The old name behaves as the new verb: same stdout and exit code, and the new path prints no notice"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_002|TestC2872_003' ./acs/cycle2872"
  - criterion: "Old names are hidden from the top-level verb list and shown in the help of the new verb"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_006|TestC2872_007' ./acs/cycle2872"
  - criterion: "Unknown and unrenamed names are untouched: no prefix match, no notice"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_008' ./acs/cycle2872"
  - criterion: "The CHANGELOG and the command reference name each alias and its new path"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_010|TestC2872_011' ./acs/cycle2872"
  - criterion: "evolve cli lint passes with no new finding and drops the renamed verbs from its findings"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_012|TestC2872_015' ./acs/cycle2872"
---

# Eval: Deprecation notice and the first noun-verb rename batch (CC-2)

> Pins CD-80, CD-81 and CD-82 of the CLI design policy for the first batch of CC-2: `loop-stop` moves to `loop stop`, and `context-fill` moves to `context fill`. Each old name stays as a hidden alias for one release and prints one deprecation line on stderr. Source: inbox item `cli-conformance-c2-rename-batches`, plan `docs/plans/cli-conformance-2026-11.md` (D3), cycle 2835.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notice | One deprecation line on stderr for an old name | 3/10 | `go test -tags acs -run 'TestC2872_001\|TestC2872_004' ./acs/cycle2872` |
| alias-behavior | Old name equals new verb on stdout and exit code | 3/10 | `go test -tags acs -run 'TestC2872_002\|TestC2872_003' ./acs/cycle2872` |
| hidden-and-shown | Hidden from the list, shown in the new help | 5/10 | `go test -tags acs -run 'TestC2872_006\|TestC2872_007' ./acs/cycle2872` |
| no-fuzzy | Unknown names stay unknown | 6/10 | `go test -tags acs -run TestC2872_008 ./acs/cycle2872` |
| docs | CHANGELOG and reference name each alias | 6/10 | `go test -tags acs -run 'TestC2872_010\|TestC2872_011' ./acs/cycle2872` |
| lint | cli lint passes and the baseline shrinks | 5/10 | `go test -tags acs -run 'TestC2872_012\|TestC2872_015' ./acs/cycle2872` |
