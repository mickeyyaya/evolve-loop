# Build Explanation — Cycle 2750

## Build Binding
- Cycle: 2750
- Base SHA: f356e0fa4948e9b12ad8432b47fdf74ab9a4732a

## Summary
`phasestream.Normalizer` now classifies `inject_applied` breadcrumbs before stdout lines in the same poll. `runClaudeSpanE2EHeld` waits on events instead of fixed sleeps or wall-clock deadlines.

## Rationale
`TestChannelE2E_RealFixtures_ClaudeSpan` flaked on a loaded host because `Normalizer.classifyNewLines` classified all stdout lines before all stderr breadcrumbs. When host load delayed the producer poll until `inject_applied`, the answer, and `idle_reached` landed together, `start_seq` missed the answer. Replacing the test's fixed sleeps and 30-second boot poll with events removes the remaining timing guesses without raising any timeout.

## Changed Areas
- `go/internal/phasestream/normalizer.go` — adds `isInjectBreadcrumb` and updates `classifyNewLines` to classify `inject_applied` breadcrumbs before stdout lines while keeping `stderr` tailed before `stdout` and `idle_reached` after stdout.
- `go/internal/phasestream/normalizer_order_test.go` — adds `TestPoll_InjectAppliedOpensBeforeStdoutInSamePoll` to pin same-poll span ordering.
- `go/internal/bridge/channel_e2e_load_test.go` — replaces fixed sleeps and the 30-second `time.Now().Add` boot poll with `readyCh`, inbox readiness checks, and `releaseProducerCh`, and adds `TestChannelE2E_RealFixtures_ClaudeSpan_ProducerStarved`.

## Design Decisions
1. Fix poll ordering in `normalizer.go` rather than pacing the test around the ticker. A test-only gate hides the live bug.
2. Keep `stderr` tailed before `stdout`. Classify only `inject_applied` before `stdout` when `outLines` is non-empty, leaving `errLines` ordered when empty.
3. Synchronize on `readyCh`, inbox line arrival, and `releaseProducerCh`. Keep the 8-second and 4-second lags and the 5-minute backstops intact.

## Verification
`go test -count=1 ./internal/phasestream`, `go test -race -count=1 -run '^TestChannelE2E_RealFixtures_' ./internal/bridge`, and `go test -tags acs -count=1 -v ./acs/cycle2750 ./acs/cycle2209` all passed after the final edit, including 20/20 runs beside CPU load (`TestC2750_005`) and `-race` beside CPU load (`TestC2750_006`).

## Compatibility
No exported API, schema, or timeout constant changed. Single-request spans across separate polls and existing `TestPoll_IdleOnStderrNeverClosesBeforeEarlierStdoutText` invariants remain unchanged.

## Limitations
Two separate requests that emit `idle_reached` and `inject_applied` plus new stdout in one poll share stdout. They cannot split stdout lines because stdout and stderr lack shared sequence numbers.
