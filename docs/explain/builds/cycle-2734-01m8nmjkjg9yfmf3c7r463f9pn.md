# Build Explanation — Cycle 2734

## Build Binding
- Cycle: 2734
- Base SHA: 1457e30792c4fe0f1798a3330b0282d693cb9487

## Summary
Three follow-ups of the inbox claims work are closed. An escalation of a claimed id now ignores parked and processed copies. The per-run resumable-reason rule has one home in core. `evolve inbox claims` lists parked origin conflicts.

## Rationale
Each defect was a second reading of one fact. The recurrence walk counted every `.json` under the inbox as an open copy. The holder judge held its own copy of the per-run reason rule. The claims survey never read the `origin-conflicts` tree. Each fix moves the reading to the one owner of the fact.

## Changed Areas
- `go/internal/recurrence/apply.go` — `findItem` treats a copy under `origin-conflicts` or `processed` as absent. A claim under `processing` still wins over a parked copy.
- `go/internal/core/resume.go` — adds `PerRunCheckpointResumable`, which applies `IsResumableReason` after `CheckpointResumable` and refuses with `ErrNoCheckpoint`.
- `go/internal/inboxmover/holder.go` — the judge calls `PerRunCheckpointResumable` for a per-run state and keeps `CheckpointResumable` for the shared cycle state.
- `go/internal/inboxmover/lifecycle/release_claim.go` — adds `ListParkedConflicts` and `ParkedItem`.
- `go/internal/inboxmover/lifecycle/absorb.go` — names the `origin-conflicts` directory once for the writer and the lister.
- `go/internal/inboxmover/claims.go` — `ClaimSurvey` carries `Parked`, a list of `ParkedConflict`.
- `go/internal/cli/inboxcmd/cmd_inbox_claims.go` — prints one line per parked conflict and a count line.
- `docs/private/research/archived-2026-11-30/superseded-predicate-packages/cycle2711/predicates_test.go` — the archived copy of that package.

## Design Decisions
The core function is a wrapper over `CheckpointResumable`. The shared cycle state keeps the loose rule because `loop --resume` never applied the reason rule to it. Parked listing is a separate lister, so `ListClaims` and the stale-release path do not change.

## Verification
The cycle predicates, the unit tests of each package and the ACS suite pass. The suite reports green=283 red=0.

## Compatibility
The `inbox claims --json` output gains the key `parked_origin_conflicts`; the existing keys stay. No exit code changes.

## Limitations
The command lists parked conflicts and does not resolve them.
