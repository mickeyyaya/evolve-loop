---
score_cap:
  - criterion: "A reader maps a log run id to the RunIDs of the run leases that carry it"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestRunsForLog_|TestBindLogRun_|TestLease_TheLogRunIDRoundTrips' ./internal/runlease"
  - criterion: "The log run id derives from the loop log path through one gcpolicy helper"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestLogRunIDOfLoopLog_' ./internal/gcpolicy"
  - criterion: "The detached launch hands the log run id to the child loop through the --log-run-id parameter, and a malformed id is a usage error"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestParseLoopArgs_A(Detached|Log|Malformed)|TestLoopConfig_BindLogRun|TestDetachedLaunch_TheLogRunID' ./cmd/evolve"
  - criterion: "The log run id bound by the loop reaches the lease file on disk, on a fresh start and on a resume"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags integration -run 'TestRunCycle_(TheBound|ALogRunBound)|TestRunCycleFromPhase_TheBound' ./internal/core"
  - criterion: "The reader has a production caller: evolve logs runs lists the linked RunIDs"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestLogsRuns_' ./cmd/evolve"
---

# Eval: link a log run dir to its run lease RunID

> Pins the link between a log run dir (`logs/<run-id>`) and the run leases written in cycle workspaces. The launcher already passes `--log <logs/<run-id>/loop.log>` to the detached loop, but the child argv drops it, so the loop process knew no log run id. The change adds the named carrier `--log-run-id`, binds it per runs dir (`runlease.BindLogRun`, read by `startRunLease`) and writes it into `Lease.LogRunID`, and adds the reader `runlease.RunsForLog` with its first production caller, `evolve logs runs`. Source: inbox item `log-run-id-links-to-run-leases-with-h3`, cycle 2866.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| reader | `RunsForLog` maps a log run to lease RunIDs; unlinked, corrupt and empty-id cases map to nothing | 5/10 | `go test -run 'TestRunsForLog_' ./internal/runlease` |
| derive | one gcpolicy helper takes the id from the loop log path; paths outside the layout give none | 6/10 | `go test -run 'TestLogRunIDOfLoopLog_' ./internal/gcpolicy` |
| carrier | the child argv carries `--log-run-id`; a malformed id exits 10 | 6/10 | `go test -run 'TestParseLoopArgs_' ./cmd/evolve` |
| lease file | the bound log run id reaches the lease on a fresh start and on a resume | 6/10 | `go test -tags integration -run 'TestRunCycle' ./internal/core` |
| caller | `evolve logs runs --log-run ID` is the production caller of the reader | 6/10 | `go test -run 'TestLogsRuns_' ./cmd/evolve` |
