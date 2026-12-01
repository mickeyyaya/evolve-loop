---
score_cap:
  - criterion: "The scanner reports a key for each site of equal helper bodies and the ratchet fails on a fixture tree with a new site"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestScan_CountsTheExtraCopiesOfEqualHelperBodies|TestRatchet_FailsOnAFixtureTreeWithANewCopyOfAHelperBody|TestCheck_FailsWhenTheCopiesAreAboveTheBaseline|TestCheck_NamesEveryNewSiteOfOneGroup' ./internal/testdup/"
  - criterion: "The repocontract structure test passes on the real tree against the keys in go/.test-dup-baseline"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestTestDuplicates_TheCountOfCopiesEqualsTheBaseline' ./internal/repocontract/"
  - criterion: "A key that left the tree is slack for the boundary prune and passes, so a lane that removes a copy does not edit the baseline"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestCheck_AKeyThatLeftTheTreeIsSlackForTheBoundaryPruneAndPasses|TestRatchet_PassesAgainAfterTheNewCopyIsRemoved' ./internal/testdup/"
  - criterion: "An acs cycle directory older than the baseline date is not scanned, and its age comes from its commit"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestScan_SkipsAnAcsCycleDirectoryOlderThanTheBaselineDate|TestScan_ScansAnAcsCycleDirectoryNewerThanTheBaselineDate|TestScan_DatesAnAcsCycleDirectoryByItsCommitNotByTheMtimeOfAFreshCheckout' ./internal/testdup/"
---

# Eval: A duplicate ratchet for test helpers (test-system plan T5, gate contract G6)

> Pins the ratchet of docs/architecture/test-system.md section 6.4 (decision D12). A scanner reports a key for each site of equal non-test function bodies in the runtime test files. `go/.test-dup-baseline` holds the date and one key line for each baseline site. A structure test in `internal/repocontract` fails when a key of the tree is not in the baseline. A key in the baseline and not in the tree is slack: only the boundary prune removes it. The baseline is an authority input, so a lane never edits it. Source: cycle 2231, inbox item test-system-efficiency-t5-duplicate-ratchet, and inbox item gate-contract-g6-key-baseline.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| fixture-red | A new site in a fixture tree fails the ratchet and the red names the site | 4/10 | `go test -run TestRatchet_FailsOnAFixtureTreeWithANewCopyOfAHelperBody ./internal/testdup/` |
| real-tree-green | The real tree passes against the baseline keys | 5/10 | `go test -run TestTestDuplicates_TheCountOfCopiesEqualsTheBaseline ./internal/repocontract/` |
| stale-key-slack | A removed copy passes without a baseline edit | 6/10 | `go test -run TestCheck_AKeyThatLeftTheTreeIsSlackForTheBoundaryPruneAndPasses ./internal/testdup/` |
| acs-history | Old acs directories are history | 6/10 | `go test -run TestScan_SkipsAnAcsCycleDirectoryOlderThanTheBaselineDate ./internal/testdup/` |
