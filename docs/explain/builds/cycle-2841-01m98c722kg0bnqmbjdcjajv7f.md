# Build Explanation — Cycle 2841

## Build Binding
- Cycle: 2841
- Base SHA: 7c10d1a3aa237865d5651e0f2814191fe321ec4a

## Summary
Audit repair and `evolve convergence decide` now act on `ActionRedesign` and `ActionToOperator`, emitting `CONVERGENCE_REDESIGN` and `CONVERGENCE_TO_OPERATOR` with six-part reasons. At `shadow`, flow and exit codes stay unchanged while signals fire; at `enforce`, audit repair stops and `evolve convergence decide` exits 11.

## Rationale
`convergence.Decide` already returned `ActionRedesign` and `ActionToOperator`, but neither entry wired subject block counts or handled those actions. Sharing `ConvergenceEscalationSignal` in `core` and `SixParts` in `signalcenter` gives both entries one signal format and lets `signalcenter.CompareSixParts` verify whole six-part messages.

## Changed Areas
- `go/internal/signalcenter/sixparts.go` — adds `SixParts`, `PartError`, and `CompareSixParts` so callers and tests format and validate whole six-part messages.
- `go/internal/signalcenter/normalize.go` — adds `sanitizeReason` without the 512-rune field cap so multi-part `Event.Reason` strings stay whole up to `MaxLineBytes`.
- `go/internal/core/convergence_escalation.go` — registers `CONVERGENCE_REDESIGN` and `CONVERGENCE_TO_OPERATOR` and provides `ConvergenceEscalationSignal` to build their six-part payloads.
- `go/internal/core/audit_repair_convergence.go` — reads the pinned subject and `BlockCounts`, emits the escalation signal, and stops repair on `Redesign` or `ToOperator` at `enforce`.
- `go/cmd/evolve/cmd_convergence.go` — prints the escalation signal line on stderr for `Redesign` or `ToOperator` and exits 11 at `enforce` while preserving stdout.
- `docs/architecture/signal-codes.md` — regenerated from the code registry to include `CONVERGENCE_REDESIGN` and `CONVERGENCE_TO_OPERATOR`.
- `docs/architecture/packages/internal-signalcenter.md` — records the `Reason` sanitization rule and the `SixParts` helper contract.
- `docs/architecture/packages/internal-core.md` — updates the audit-repair convergence notes for subject counts and escalation signals.

## Design Decisions
Both entries share `core.ConvergenceEscalationSignal` rather than duplicating cause and next-step templates in `cmd/evolve`. `auditRepairSubjectCounts` reads the single pinned subject from `LaneScopeIDs` and its `BlockCounts` from `Storage.ReadState` instead of extending `CycleState`. `sanitizeReason` strips control runes without truncating at `MaxDiagnosticRunes` because `capLine` already bounds the full JSON line at `MaxLineBytes`.

## Verification
Package suites for `internal/signalcenter`, `internal/core`, and `cmd/evolve` pass, including `TestSignalsCodes_RepoDocIsInSyncWithTheLinkedRegistry`. Cycle predicates `TestC2841_001` through `TestC2841_005` confirm wiring, shadow preservation, enforce stops, six-part equality, missing-cause errors, and doc sync.

## Compatibility
At `shadow`, `decideAfterAuditFail` and `evolve convergence decide` preserve existing transitions, exit codes, and stdout payloads while emitting the new warning signals.

## Limitations
The code-review loop entry sits under the protected `go/internal/codereview/` path and stays a console follow-up.
