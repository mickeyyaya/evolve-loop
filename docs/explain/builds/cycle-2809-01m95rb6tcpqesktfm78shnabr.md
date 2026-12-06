# Build Explanation — Cycle 2809

## Build Binding
- Cycle: 2809
- Base SHA: f951cab33a1e8780c28dc91696d0311af3969c84

## Summary
`evolve issue check` now enforces cause status, `ruled_out` alternatives, and proof evidence on `incident-retro/1` records. `evolve issue prove` runs a three-tree `red-first` proof or a two-run `controlled-rerun` proof under the host verification lock. It stages each run log in the evidence bundle and updates the cause status and proof block.

## Rationale
Without code enforcement, an `incident-retro/1` record can mark a cause `confirmed` with prose alone or omit ruled-out alternatives. Running intervention proofs in detached worktrees under `verifylock.AcquireProject` keeps the caller tree intact. It serializes heavy test runs one at a time and binds each confirmation to stored SHA-256 run digests.

## Changed Areas
- `go/internal/incidentkb/retro_cause.go` — adds `RetroCause`, `RetroRuledOut`, `RetroProof`, `RetroProofRun`, status and proof-kind constants, cause decoding and validation rules, and `UpdateRetroCauseProof`.
- `go/internal/incidentkb/retro_record.go` — adds `Causes` to `Retro` and wires cause decoding and validation into `ParseRetro` and `CheckRetroBytes`.
- `go/internal/incidentkb/yaml.go` — preserves relative indentation for nested blocks inside sequence items and handles escaped quotes in `splitKeyValue`.
- `go/internal/incidentkb/retro_cause_test.go` — adds `TestCheck_AConfirmedCauseWithNoProofFails`, `TestCheck_ACauseWithNoRuledOutAlternativeFails`, and coverage for validation errors and `UpdateRetroCauseProof`.
- `go/internal/incidentkb/apicover_named_test.go` — names and asserts all new exported `incidentkb` symbols for the enforced apicover gate.
- `go/internal/incidentbundle/bundle.go` — adds `AddBytes` sharing `addRaw` with `Add` so `prove` stages in-memory run logs into the bundle without temporary files.
- `go/internal/incidentbundle/apicover_named_test.go` — names and covers `AddBytes` including invalid ID and source-name paths.
- `go/cmd/evolve/cmd_issue.go` — registers `prove` in `issueUsage` and dispatches it to `runIssueProve`.
- `go/cmd/evolve/cmd_issue_prove.go` — implements `evolve issue prove` with interleaved flag parsing, `verifylock.AcquireProject` serialization, detached worktree execution, bundle staging, and `hypothesis`/`confirmed`/`refuted` status transitions.
- `go/cmd/evolve/cmd_issue_prove_test.go` — adds `TestProve_RedFirstStoresThreeRunsWithTheirDigests`, `TestProve_AGreenRunBeforeTheFixKeepsTheHypothesis`, `controlled-rerun`, `refuted`, and usage/error tests.
- `docs/architecture/packages/internal-incidentkb.md` — documents cause statuses, proof rules, `UpdateRetroCauseProof`, and the `cmd_issue_prove.go` caller.
- `docs/architecture/packages/internal-incidentbundle.md` — documents `AddBytes` and its `evolve issue prove` caller.

## Design Decisions
`AddBytes` shares `addRaw` with `Add` instead of writing temporary log files in `cmd_issue_prove.go`. This keeps bundle `source_address` clean while it preserves `redact.Scan`, archive storage, and budget eviction. `runProofStep` executes inside detached git worktrees and computes each run tree with `git write-tree` after `git revert --no-commit` on `HEAD` for run 3. That avoids mutations to the caller tree and avoids dependence on git author config. `UpdateRetroCauseProof` rewrites only the matching cause `status` and `proof` block in frontmatter so other causes and body text stay unchanged.

## Verification
`internal/incidentkb` and `internal/incidentbundle` pass at 100.0% statement coverage (all added and changed functions at 100.0%). `cmd/evolve` tests including `TestProve_RedFirstStoresThreeRunsWithTheirDigests`, `TestProve_AGreenRunBeforeTheFixKeepsTheHypothesis`, `controlled-rerun`, and `refuted` pass. All seven cycle 2809 ACS predicates (`TestC2809_001` through `TestC2809_007`) pass. `evolve docs ste-lint --strict` reports 0 findings.

## Compatibility
Existing `incident-record/1`, `incident-record/2`, and `incident-retro/1` records without `causes:` retain identical behavior. `evolve issue check` only enforces cause rules when a retrospective declares `causes`.

## Limitations
`controlled-rerun` changes one environment factor passed with `--factor` (`KEY=VALUE` or `EVOLVE_PROVE_FACTOR`). Multi-host or external daemon factors remain outside what one shell command environment change can toggle.
