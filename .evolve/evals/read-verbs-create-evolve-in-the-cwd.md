---
score_cap:
  - criterion: "quality report, wave latency and inbox claims leave no .evolve in the working directory when the process lacks the dispatch credential"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestReadVerbs_WithoutTheDispatchCredentialLeaveNoEvolveDirectoryInTheWorkingDirectory' ./cmd/evolve"
  - criterion: "an absent --project-root stays absent after a read verb"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestReadVerbs_WithoutTheDispatchCredentialLeaveAnAbsentRootAbsent' ./cmd/evolve"
  - criterion: "the isolation violation still reaches the console and a real project record"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestReadVerbs_WithoutTheDispatchCredentialStill' ./cmd/evolve"
  - criterion: "the built binary leaves no .evolve in a temp cwd for the three read verbs"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2875_00[123]' ./acs/cycle2875"
---

# Eval: A read verb must not create .evolve in the working directory

> Pins the contract that a read verb (quality report, wave latency, inbox claims) never turns a wrong working directory or an absent --project-root into a project. Source incident: the inbox item read-verbs-create-evolve-in-the-cwd (cycles 2828 and 2875). The creation site is the dispatch violation signal of a process without the dispatch credential: emitDispatchViolation in go/cmd/evolve/dispatch_gate.go resolves the layout from the environment and the cwd, then opens a signal center whose events publisher (go/internal/events/rootwire Attach) makes `.evolve/events/ch`. The gate file is protected; the fix belongs in the publisher attach, which creates the directory only when the project already has one.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| no-cwd-project | No `.evolve` in the cwd after a read verb | 4/10 | `go test -run TestReadVerbs_WithoutTheDispatchCredentialLeaveNoEvolveDirectoryInTheWorkingDirectory ./cmd/evolve` |
| absent-root | An absent root stays absent | 5/10 | `go test -run TestReadVerbs_WithoutTheDispatchCredentialLeaveAnAbsentRootAbsent ./cmd/evolve` |
| signal-kept | The violation stays visible and recorded in a real project | 6/10 | `go test -run TestReadVerbs_WithoutTheDispatchCredentialStill ./cmd/evolve` |
| real-entry | The built binary leaves the cwd clean | 6/10 | `go test -tags acs -run TestC2875_00 ./acs/cycle2875` |
