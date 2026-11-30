---
score_cap:
  - criterion: "the socket reaper of the cmd/evolve test binary reports killed=0 for a dead-owner socket in a host folder"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestTestBinarySocketReaper_SparesADeadOwnerSocketInAHostFolder$' ./cmd/evolve"
  - criterion: "a guard test refuses a test file outside go/internal/swarm that names the production tmux reapers, and passes on the tree"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestNoTestFileNamesTheHostTmuxReapers' ./internal/testmainexit"
  - criterion: "the guard runs in a package of the repo-contract pack, so every lane-scoped run selects it"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2731_005' ./acs/cycle2731"
  - criterion: "the guard exempts only the named frozen predicate files of go/acs, not the whole directory"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestNoTestFileNamesTheHostTmuxReapers_FlagsAFixtureTreeAndSparesOnlyTheNamedFrozenFiles$' ./internal/testmainexit"
  - criterion: "the enforce-fleet-lane refusal test passes with a dead-owner socket in the host folder"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestRunCycleRun_AnEnforceFleetLaneWithNoPoolRefusesAtStartupWithTheWholeTextAndShipsNothing$' ./cmd/evolve"
---

# Eval: cmd/evolve tests never reap host tmux sockets

> Pins the rule that a cmd/evolve test cannot kill a tmux server of a real run. The test binary installed the production `swarm.ExecReapOrphanSockets`, which lists the socket folder named by the environment at call time, so a test that leaves the isolated folder reaches the host folder. Source incident: inbox item cmd-evolve-tests-never-reap-host-tmux-sockets (cycle 2731, repaired after audit round 1: H1 the guard moved into the repo-contract pack, M1 per-file exemption of the frozen predicates, C1 the eval carries the scout slug); ADR-0175 decision 22 (a lesson becomes a guard).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| reaper-bound | The installed reaper kills nothing in a host folder | 4/10 | `go test -run TestTestBinarySocketReaper_SparesADeadOwnerSocketInAHostFolder ./cmd/evolve` |
| guard | The guard bites on a fixture and passes on the tree | 5/10 | `go test -run TestNoTestFileNamesTheHostTmuxReapers ./internal/testmainexit` |
| pack-home | The guard lives in a pack package | 6/10 | `go test -tags acs -run TestC2731_005 ./acs/cycle2731` |
| per-file-exemption | Only the named frozen files are exempt | 5/10 | `go test -run ..._FlagsAFixtureTreeAndSparesOnlyTheNamedFrozenFiles ./internal/testmainexit` |
| refusal-test | The fleet-lane refusal test is green beside a dead-owner socket | 6/10 | `go test -run TestRunCycleRun_AnEnforceFleetLaneWithNoPool... ./cmd/evolve` |
