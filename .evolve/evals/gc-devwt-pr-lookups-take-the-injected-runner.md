---
score_cap:
  - criterion: "each of the four pull-request lookups runs gh through the injected runner"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2790_00[123]' ./acs/cycle2790"
  - criterion: "refuseRealGhLookup is gone and the gccmd run refuses no host gh call"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2790_004' ./acs/cycle2790"
  - criterion: "the hermetic route test of testDeps still passes"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestTestDeps_TheGCRoutesRefuseTheHostGhAndRunEveryOtherCommand$' ./internal/cli/gccmd"
---

# Eval: the dev worktree pull-request lookups take the injected runner

> Pins the move of GhOpenPRUpdates, GhPullRequestHeads, GhMergedPullRequestTips and GhClosedPullRequestTips onto the runner that Deps.Exec carries, so the gccmd test harness needs no host gh refusal wrapper for them. Source: inbox item gc-devwt-pr-lookups-take-the-injected-runner (cycle 2790), follow-up of PR #1940.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| runner-routing | each lookup calls the injected runner | 6/10 | `go test -tags acs -run TestC2790_00[123] ./acs/cycle2790` |
| harness-cleanup | refuseRealGhLookup removed, 0 host gh refusals | 7/10 | `go test -tags acs -run TestC2790_004 ./acs/cycle2790` |
| route-test | hermetic route test passes | 6/10 | `go test -run TestTestDeps_ ./internal/cli/gccmd` |
