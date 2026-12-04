# Build Explanation — Cycle 2775

## Build Binding
- Cycle: 2775
- Base SHA: c58b204c8b4a867f0b25d9f659415c84e451aac7

## Summary
ADR-0163 and `docs/architecture/seat-login.md` now read `Accepted`. The plan lists L2, L7, L3, and L8 under `## Remaining components`. Four `console-manual` inbox items track those components, and `solutions/` compares three routing options.

## Rationale
The operator selected option C, and 5 of 9 components already landed on `main`. The master item was consumed. Splitting L2, L7, L3, and L8 into `console-manual` items protects `go/internal/adapters/sandbox/` and operator boundary verbs from lane dispatch.

## Changed Areas
- `docs/architecture/adr/0163-a-seat-holds-a-narrow-token-in-its-own-directory-and-the-token-file-is-the-stage.md` — updates the Status line from `Proposed` to `Accepted (2026-12-04)`.
- `docs/architecture/seat-login.md` — updates line 3 status from `proposed` to `Accepted`.
- `docs/plans/seat-login-isolation-2026-11.md` — updates status lines, replaces stale references in Delivery status, and adds `## Remaining components` mapping L2, L7, L3, and L8 to their new inbox item IDs.
- `.evolve/inbox/2026-12-04T10-25-00Z-seat-login-l2-live-proof-across-an-expiry.json` — adds `console-manual` inbox item for L2 live expiry proof with `mdat` acceptance checks.
- `.evolve/inbox/2026-12-04T10-25-00Z-seat-login-l7-set-the-holder-at-a-boundary.json` — adds `console-manual` inbox item for L7 parameter seat and boundary `seat-token set` rollout.
- `.evolve/inbox/2026-12-04T10-25-00Z-seat-login-l3-contract-row-for-the-stored-login.json` — adds `console-manual` inbox item for L3 sandbox contract row with `protected_files` and operator-decision fix.
- `.evolve/inbox/2026-12-04T10-25-00Z-seat-login-l8-auth-errors-by-place.json` — adds `console-manual` inbox item for L8 read-only auth-error place counter matching F2.3 fixture counts.
- `solutions/seat-login-isolation-remaining-components/assumptions-and-evidence.md` — records numbered assumptions (`A1`–`A4`) and cited repository evidence (`E1`–`E9`) for the document cycle.
- `solutions/seat-login-isolation-remaining-components/options/1-split-console-manual-items-and-accept-adr.md` — details the recommended split into four `console-manual` inbox items and ADR acceptance.
- `solutions/seat-login-isolation-remaining-components/options/2-single-master-item-and-lane-dispatch.md` — evaluates the rejected single-item lane-dispatch option.
- `solutions/seat-login-isolation-remaining-components/options/3-defer-adr-and-split-only-unprotected-l8.md` — evaluates the runner-up option that splits only L8 and defers ADR acceptance.
- `solutions/seat-login-isolation-remaining-components/recommendation.md` — compares all three candidate strategies and documents the choice of Option 1 and reversal conditions.

## Design Decisions
Each remaining component gets its own `console-manual` item rather than a `lane` route. L2 and L7 need live operator runs and `Class D` boundary verbs. L3 touches protected `go/internal/adapters/sandbox/`, and L8 follows plan section 6.

## Verification
All 8 graders of `.evolve/evals/seat-login-adr-accepted-and-components-split.md`, `evolve solution check`, `evolve docs ste-lint --strict`, and `evolve phase verify build` verify this deliverable.

## Compatibility
Existing inbox items, shipped seat-login code (`L0`, `L1`, `L4`, `L5`, `L6`), and `go/` packages remain untouched.

## Limitations
The four inbox items record acceptance contracts and routes only. Follow-up console sessions must execute the live L2 wave, L7 rollout, protected L3 sandbox test, and L8 CLI verb.
