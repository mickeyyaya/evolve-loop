# Build Explanation — Cycle 2817

## Build Binding
- Cycle: 2817
- Base SHA: a7bb5c7e1bcc680490b7777341f137932cbbd1c7

## Summary
`internal/incidentkb` now enforces plan D33 action-strength rules on `incident-retro/1` retrospectives from status `actions-filed` onward, wired through `checkRecordWith` and `evolve issue check`. All ten `fixed` `incident-record/1` records with empty action lists now carry their landed actions and rendered tables.

## Rationale
Without D33 enforcement, a retrospective can advance with only administrative actions, missing guards, or unverified test guards. Checking action strength inside `checkRecordWith` reuses `Resolver.Test` and `testNameRE` so `evolve issue check` resolves guards offline without a second Go test scanner.

## Changed Areas
- `go/internal/incidentkb/types.go` — adds exported constants `CodeWeakCause`, `CodeNoGuard`, and `CodeUnboundedWeakAction`.
- `go/internal/incidentkb/retro_action.go` — implements `checkRetroActions`, action decoding, tier classification, guard validation through `Resolver.Test`, and expiry/pairing checks for weak actions.
- `go/internal/incidentkb/check_v2.go` — wires `checkRetroActions(raw, r)` into `checkRecordWith` on retrospective documents.
- `docs/architecture/packages/internal-incidentkb.md` — documents plan D33, I19, and the three action-strength problem codes.
- `docs/incidents/2026-11-27-inboxcmd-empty-deps-leak-panics-a-parallel-test.md` — records the landed action `A1` from commit `ae3a35b30` and updates its rendered Actions table.
- `docs/incidents/2026-11-28-focus-pool-test-read-the-launch-order-from-goroutine-sends.md` — records the landed action `A1` from PR #1873 and updates its rendered Actions table.
- `docs/incidents/2026-11-29-a-design-doc-cited-a-test-that-was-not-on-main.md` — records the landed action `A1` from PR #1946 and updates its rendered Actions table.
- `docs/incidents/2026-11-29-a-gc-check-test-called-the-real-github.md` — records the landed action `A1` from PR #1940 and updates its rendered Actions table.
- `docs/incidents/2026-11-29-a-gc-floor-test-read-the-host-go-build-cache.md` — records the landed action `A1` from PR #1929 and updates its rendered Actions table.
- `docs/incidents/2026-12-01-a-hand-merge-left-the-research-index-stale-and-the-t1b-gate-failed.md` — records the landed action `A1` from commit `f522773689` and updates its rendered Actions table.
- `docs/incidents/2026-12-01-local-batches-4-and-5-failed-to-land-s1c-1-on-a-loaded-host.md` — records the landed action `A1` from commit `198cdf1545` and updates its rendered Actions table.
- `docs/incidents/2026-12-01-the-first-local-batch-refused-on-a-flaky-base.md` — records the landed action `A1` from commit `378204b3ec` and updates its rendered Actions table.
- `docs/incidents/2026-12-01-the-local-batch-tested-each-record-as-a-layer.md` — records the landed action `A1` from commit `9b5a74829c` and updates its rendered Actions table.
- `docs/incidents/2026-12-02-the-boot-refresh-parsed-the-policy-before-the-rebuild.md` — records the landed action `A1` from commit `0c71f30de5` and updates its rendered Actions table.

## Design Decisions
Action-strength checks live in `retro_action.go` and run from `checkRecordWith` when a retrospective reaches `actions-filed` or later. The `incident-record/1` `Action` struct in `types.go` stays unchanged because causes exist only on `incident-retro/1`. Guards matching `testNameRE` resolve through `Resolver.Test` with `resolveStrings`, while rule-name guards pass without test lookup.

## Verification
`go test -count=1 -coverprofile=... ./internal/incidentkb` reaches 100.0% statement coverage, `go test -count=1 ./cmd/evolve` exercises `evolve issue check`, `go test -tags acs -count=1 ./acs/cycle2817 ./acs/cycle2764` passes all predicates, and `evolve docs ste-lint --strict` reports zero findings on the updated package doc.

## Compatibility
Retrospectives in `scoped`, `timeline-frozen`, and `analyzed` remain unaffected, and `incident-record/1` records keep their existing `Action` schema and renderer.

## Limitations
Rule-name guards on strong actions are accepted by shape and not resolved against an external rule list inside `internal/incidentkb` to preserve its stdlib-only leaf constraint.
