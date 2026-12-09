---
score_cap:
  - criterion: "A call by the old name cycle-health prints exactly one deprecation line on stderr and nothing on stdout, also when the call fails"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_001|TestC2872_004' ./acs/cycle2872"
  - criterion: "evolve cycle health runs the verb: the old name and the new path give the same stdout and exit code, and the new path prints no notice"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_002|TestC2872_003|TestC2872_005' ./acs/cycle2872"
  - criterion: "The old name is hidden from the verb list, the new help names it, and unknown names keep their error"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_006|TestC2872_007|TestC2872_008|TestC2872_009' ./acs/cycle2872"
  - criterion: "CHANGELOG and the command reference name the alias and the new path"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_010|TestC2872_011' ./acs/cycle2872"
  - criterion: "evolve cli lint passes with no new finding, and the baseline no longer lists cycle-health"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2872_012|TestC2872_013|TestC2872_014' ./acs/cycle2872"
  - criterion: "The parallel-default guard of cmd/evolve passes: every new top-level test calls t.Parallel()"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial$' ./cmd/evolve"
---

# Eval: CC-2 rename batch, cycle-health to cycle health

> Pins CD-80, CD-81 and CD-82 for the batch of cycle 2872: `cycle-health` moves to `cycle health` with a hidden alias for one release. `loop-stop` and `context-fill` (cycle 2835) stay covered as preservation rows. Source: inbox item `cli-conformance-c2-rename-batches`; cycle 2835 failed its build floor on the parallel-default test, so every new test calls `t.Parallel()`.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notice | One deprecation line on stderr for the old name | 3/10 | `go test -tags acs -run 'TestC2872_001\|TestC2872_004' ./acs/cycle2872` |
| alias-behavior | Old name equals new verb on stdout and exit code | 3/10 | `go test -tags acs -run 'TestC2872_002\|TestC2872_003\|TestC2872_005' ./acs/cycle2872` |
| hidden-and-shown | Hidden from the list, shown in the new help | 5/10 | `go test -tags acs -run 'TestC2872_006\|TestC2872_007\|TestC2872_008\|TestC2872_009' ./acs/cycle2872` |
| docs | CHANGELOG and reference name the alias | 6/10 | `go test -tags acs -run 'TestC2872_010\|TestC2872_011' ./acs/cycle2872` |
| lint | cli lint passes and the baseline shrinks | 5/10 | `go test -tags acs -run 'TestC2872_012\|TestC2872_013\|TestC2872_014' ./acs/cycle2872` |
| parallel-default | Every new top-level test calls t.Parallel() | 5/10 | `go test -run '^TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial$' ./cmd/evolve` |
