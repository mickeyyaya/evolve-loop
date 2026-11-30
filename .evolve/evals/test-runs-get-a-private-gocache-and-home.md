---
score_cap:
  - criterion: "A guard test fails a fixture test that reads the host go build cache or the host HOME, and names the test and the path"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2728_001_GuardFailsAFixtureThatReadsTheHostCacheAndHome|TestC2728_002_GuardNamesTheAxisThatLeaksAfterIsolation)$' ./acs/cycle2728"
  - criterion: "The isolation gives a private GOCACHE and HOME, keeps the module cache reachable and restores the host values"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2728_003_IsolationGivesPrivatePathsKeepsTheModuleCacheAndRestores$' ./acs/cycle2728"
  - criterion: "With a seeded large host cache and home the TestDiskFloorOneHome tests and the guard tests of cmd/evolve and gccmd pass and leave the seed untouched"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2728_004_SeededLargeHostLeavesTheFloorAndGuardTestsGreenAndUntouched$' ./acs/cycle2728"
  - criterion: "The design note scores three approaches and records the measured build time against the current floor"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2728_005_DesignNoteScoresThreeApproachesAndRecordsTheMeasuredBuildTime$' ./acs/cycle2728"
  - criterion: "No baseline row and no skip is added, and the functions of hoststate.go are at 100%"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^(TestC2728_006_NoBaselineRowAndNoSkipIsAdded|TestC2728_007_ChangedFunctionsOfTheGuardFileAreAtFullCoverage)$' ./acs/cycle2728"
---

# Eval: Each test run gets a private GOCACHE and HOME

> Pins the guard of `internal/testhost` (`IsolateHostState`, `RequirePrivateHostState`) and its wiring into the TestMain of `cmd/evolve` and `internal/cli/gccmd`. Source incident: wave 194, where `TestDiskFloorOneHome_*` read the host go build cache (58 to 67 GB) and failed under load; the gates of cycles 2707, 2717 and 2720 stopped (`docs/plans/incident-retrospective-2026-11.md`, F2.20, cause C1).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| guard-red-first | A fixture on the host cache or HOME fails the guard and the message names the test and the path | 6/10 | `TestC2728_001`, `TestC2728_002` |
| isolation | Private paths, module cache kept, host values restored | 6/10 | `TestC2728_003` |
| seeded-replay | A seeded large host cache and home leave the floor tests green and untouched | 7/10 | `TestC2728_004` |
| design-note | Three scored approaches and a measured build time | 5/10 | `TestC2728_005` |
| ratchets | No baseline row, no skip, 100% on `hoststate.go` | 6/10 | `TestC2728_006`, `TestC2728_007` |
