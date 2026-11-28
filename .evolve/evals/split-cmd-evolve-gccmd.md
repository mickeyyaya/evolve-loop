---
score_cap:
  - criterion: "TestGcCmdRun passes in internal/cli/gccmd"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestGcCmdRun$' ./internal/cli/gccmd"
  - criterion: "Only the cmd_gc.go shim remains among the non-test cmd_gc files of go/cmd/evolve"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_002' ./acs/cycle2688"
  - criterion: "The gc registry verb reaches gccmd through the shim with a wired Deps value that sets every field"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_003|TestC2688_010' ./acs/cycle2688"
  - criterion: "gc behaves the same through the production binary after the move"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_004' ./acs/cycle2688"
  - criterion: "gccmd is enrolled in go/.apicover-enforce, names every export and has a package note"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_005' ./acs/cycle2688"
  - criterion: "Every inbox writer of the moved code is enrolled in the known-class contract (the cycle 2628 failure)"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_011' ./acs/cycle2688"
  - criterion: "No flow code of the moved group names a CLI family (the cycle 2628 failure)"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_012' ./acs/cycle2688"
  - criterion: "The four tests that the first build dropped exist, drive the mid-wave wiring and pass (audit H1, M1)"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_007|TestC2688_013' ./acs/cycle2688"
  - criterion: "No CLI package stores Deps in a process global, and two overlapping gc runs each use their own Deps (audit round 4 H1)"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2688_014|TestC2688_015|TestC2688_016' ./acs/cycle2688"
---

# Eval: Move the gc verb group into go/internal/cli/gccmd behind a shim

> Pins step 3 of docs/plans/split-cmd-evolve-2026-11.md. The gc verb group (the
> sweep, its check subcommand and the scope, claim, continuation, dev worktree,
> disk, dispatch, ledger seal, remote and test cache sweeps) leaves `package main`
> for `internal/cli/gccmd`. One shim, `cmd_gc.go`, stays in `go/cmd/evolve` and
> passes a `Deps` value for the helpers that `main` owns. The pattern is the one of
> cycle 2503 (inboxcmd) and cycle 2564 (landcmd). Source incident: cycle 2628 built
> the move, then failed on an unenrolled inbox writer
> (`TestInboxWriters_EveryAutofiledItemCarriesAKnownClass`) and on a `"claude"`
> literal in `internal/gctest/gctest.go` (`TestFlowCodeNamesNoFamily`). Predicates
> 011 and 012 pin both causes.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| red-test | TestGcCmdRun passes in the new package | 4/10 | `go test -run '^TestGcCmdRun$' ./internal/cli/gccmd` |
| shim-only | only cmd_gc.go remains | 5/10 | `TestC2688_002` |
| wiring | registry verb reaches gccmd with every Deps field set | 5/10 | `TestC2688_003`, `TestC2688_010` |
| behavior | same exit codes and messages through the binary | 6/10 | `TestC2688_004` |
| apicover | enrolled, every export named, package note present | 6/10 | `TestC2688_005` |
| inbox-enrolment | moved inbox writers enrolled in the known-class test | 6/10 | `TestC2688_011` |
| family-name | no CLI family literal in the moved flow code | 6/10 | `TestC2688_012` |
| dropped-tests | the four tests of the audit H1 exist, reach `midWaveRunOver` and pass | 6/10 | `TestC2688_007`, `TestC2688_013` |
| no-deps-global | no package-level Deps variable in gccmd, landcmd guard green, overlapping runs isolated | 4/10 | `TestC2688_014`, `TestC2688_015`, `TestC2688_016` |
