# Build Explanation — Cycle 2677

## Build Binding
- Cycle: 2677
- Base SHA: ee1fdbaf54b878d6a4508c669198ba789d219db9

## Summary
The audited-change carry now holds across up to three moved mains. Before this change, a second moved main sent a passed cycle to a full audit again. The wave report now counts the carries and the audits that a moved main caused.

## Rationale
After the first rebind, the lane HEAD was the new main. The check in `pendingAuditedChange` compared that HEAD with the base of the audit row, and that base never moves. The fix keeps the base of the audit as the one proof anchor. Each hop proves the change against the audited change, not against the previous hop. This is the smallest change that keeps the byte-for-byte proof of ADR-0105.

A record of each hop in the ledger was the alternative. It was rejected, because the cycle tests inject the ledger writer. A resumed cycle must also need no extra read.

## Changed Areas
- `go/internal/core/head_moved_rebind.go` — `carriedPendingChange` accepts a lane on a later main. The audited base must be an ancestor of HEAD, and the pended change must be identical. It declines at the fourth hop. `recordCarryHop`, `carriedFromBase`, `heldAuditedTree` and `heldChangeIsAudited` hold the chain rules. The new `RecoveryPathRebind` names the path that the wave report counts.
- `go/internal/core/identity_carry_forward.go` — `identityCarryForward` proves the carry from the audited base and stores the carried tree in the chain.
- `go/internal/core/ship_recovery_unwind.go` — the unwind reads the tree of the chain, and `AuditedChange` names the audited base.
- `go/internal/core/audit_round_artifacts.go` — a new audit round clears the chain.
- `go/internal/cyclestate/state.go` — `CycleState.Carry` and the `CarryChain` type hold the hops, the audited base and the tree.
- `go/internal/wave/facts.go` — `moved_main_carries` counts the `rebind` path, next to `moved_main_reaudits`.
- `go/internal/core/bytestability_test.go` — the golden list of additive cycle-state keys gets `carry_chain`.
- `docs/architecture/adr/0172-the-audited-change-carries-over-up-to-three-moved-mains.md` — the decision record of the hop rule.
- `docs/architecture/packages/internal-core.md` — the hop rule of the core package.
- `docs/architecture/packages/internal-phases-ship.md` — the hop rule as ship sees it. The same edit also rewrites the older paragraphs of this page into STE, so that the whole file passes the strict check.

## Design Decisions
The cap is three hops, set by `maxCarryHops`. Ship keeps no counter, because each carry record names the audited base and the new main, and ship reads the latest record. The chain state lives in `CycleState`, so a resumed cycle keeps it. A new audit round clears it.

## Verification
The cycle tests drive the real orchestrator loop on real git. A second moved main takes the rebind path with no audit dispatch. A fourth moved main audits again. A hop that touches a lane file audits again. The ship tests prove that the binding accepts the latest carry and refuses the earlier one. The wave test proves the two counters.

## Compatibility
`carry_chain` is a new additive key with `omitempty`. No existing key, signal code or CLI verb changes. `recoveryPathRebind` keeps its name as an alias of the new exported constant.

## Limitations
The no-contract path (`scopedMergeCarryForward`) keeps its old behavior and does not extend the chain. The ste-lint of predicate 007 reads whole files. For this reason this change rewrote the older text of the ship package note, and that note now passes the strict check.
