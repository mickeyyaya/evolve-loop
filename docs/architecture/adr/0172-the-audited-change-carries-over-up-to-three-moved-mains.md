# ADR-0172: The audited change carries over up to three moved mains

- **Status:** Accepted (2026-11-28, cycle 2677).
- **Relates to:** [ADR-0105](0105-identity-preserving-fleet-rebase.md) B3 is the carry. This record extends it from one moved main to three.
- **Evidence:** wave 184, cycles 2563 and 2575. A second moved main sent a passed cycle to a deep-tier audit again.

## Context

The carry of B3 held for one moved main only. After the first rebind, the lane HEAD was the new main. `pendingAuditedChange` still compared that HEAD with the base of the audit row. The base of the audit row never moves. So the second moved main found a change that was "not pending on the audited base", and the cycle paid a full audit.

## Decision

1. One hop is one moved main that the lane carries. `CycleState.Carry` records three facts: the hops, the audited base and the tree of the lane.
2. The lane carries at most three hops. At the fourth moved main, `carriedPendingChange` declines and the cycle audits again. The audit round clears `Carry`.
3. Each hop is proven against the audited change, not against the previous hop:
   - Before the hop, `carriedPendingChange` checks that the audited base is an ancestor of the lane HEAD. It also checks that the pended change is byte for byte the audited change.
   - After the rebase, `identityCarryForward` proves the change again from the audited base. `carriedFromBase` gives it that base.
   - The ship unwind reads the tree of the chain (`heldAuditedTree`), not the audited tree.
4. Ship needs no hop counter. Each carry record names the audited base and the new main. Ship reads the latest record of the audit, so it accepts the latest hop and refuses an earlier one.
5. A hop whose change is not identical audits again. A peer that touched a lane file is the usual cause.
6. The wave report counts `moved_main_carries` (path `rebind`) and `moved_main_reaudits` (path `reaudit`) for each cycle.

## Consequences

- A cycle that passed its audit ships after up to three moved mains with no second audit.
- The limit keeps a lane on a busy main from carrying a change for an unbounded time.
- `CycleState` has one new key, `carry_chain`. It is additive and has `omitempty`.

## Tests

- `TestRunCycleFromPhase_ASecondMovedMainAfterARebindRebindsAgainWithoutAnAuditRound`
- `TestRunCycleFromPhase_AFourthMovedMainAuditsAgainAfterThreeCarries`
- `TestRecoverFromShipError_ASecondHopThatTouchesALaneFileDoesNotCarry`
- `TestVerifyAuditBinding_ASecondMovedMainShipsOnTheLatestCarryOfTheSameAudit`
- `TestVerifyAuditBinding_ASecondMovedMainRefusesTheEarlierCarryThatNamesTheFirstMain`
- `TestReadCycles_ACycleCountsTheCarriesAndTheReauditsThatAMovedMainCaused`
