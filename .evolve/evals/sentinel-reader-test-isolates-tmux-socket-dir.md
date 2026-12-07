---
score_cap:
  - criterion: "The sentinel reader test counts only the owner-dead socket it created when an owner-dead socket sits in the process tmux dir"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestProductionSentinelReader_ASocketAnotherTestLeakedIntoTheProcessTmuxDirIsNotCounted$' ./cmd/evolve"
  - criterion: "The sentinel reader test counts only its own socket when another test binary registered a dir that holds an owner-dead socket"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestProductionSentinelReader_ASocketOfAnotherTestBinaryInTheSharedRegistryIsNotCounted$' ./cmd/evolve"
  - criterion: "The sentinel reader tests pass three shuffled runs"
    max_if_missing: 6
    evidence: "cd go && go test -count=3 -shuffle=on -run '^(TestProductionSentinelReader_|TestParallelDefault_)' ./cmd/evolve"
---

# Eval: the sentinel reader test counts only the sockets it created

> Pins the isolation of `TestProductionSentinelReader_CountsOwnerDeadServersAndFinishedCycleOrphansWithoutKilling`.
> `swarm.ExecListBridgeSockets` lists the own tmux dir and every dir that a test binary registered under `os.TempDir()`,
> so an owner-dead `evolve-bridge-p*` socket of any other test binary raised the count from 1 to 2.
> Source incident: cycle 2825 inbox item of the sentinel reader flake.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| process-dir-seed | A seeded dead socket in the process tmux dir is not counted | 6/10 | `go test -run TestProductionSentinelReader_ASocketAnotherTestLeakedIntoTheProcessTmuxDirIsNotCounted ./cmd/evolve` |
| registry-seed | A dead socket in another binary's registered dir is not counted | 7/10 | `go test -run TestProductionSentinelReader_ASocketOfAnotherTestBinaryInTheSharedRegistryIsNotCounted ./cmd/evolve` |
| shuffled-repeat | Three shuffled runs pass | 6/10 | `go test -count=3 -shuffle=on ./cmd/evolve` |
