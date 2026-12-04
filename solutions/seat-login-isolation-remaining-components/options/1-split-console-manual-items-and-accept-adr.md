# Option 1: Split into Four Console-Manual Inbox Items and Accept ADR-0163

## Mechanism

Flip ADR-0163 and `docs/architecture/seat-login.md` from `Proposed` to `Accepted`, update `docs/plans/seat-login-isolation-2026-11.md` with a `## Remaining components` table, and create four separate `console-manual` inbox items (`L2`, `L7`, `L3`, `L8`) carrying verbatim acceptance lines from plan section 6 ([assumptions-and-evidence.md](assumptions-and-evidence.md#evidence)).

## Target and Causal Chain

- **For whom:** Console operators and wave dispatchers who schedule the final four seat-login isolation tasks ([E2](assumptions-and-evidence.md#evidence)).
- **Causal chain:**
  1. Accepting ADR-0163 aligns the decision record and design card with the 5 of 9 components already on `main` ([E1](assumptions-and-evidence.md#evidence), [E4](assumptions-and-evidence.md#evidence)).
  2. Splitting L2, L7, L3, and L8 into distinct `console-manual` inbox items removes single-item coupling so each component completes and closes independently ([A2](assumptions-and-evidence.md#assumptions)).
  3. Marking `go/internal/adapters/sandbox/sandbox.go` under `protected_files` on L3 prevents an autonomous lane from hitting a protected-surface floor rejection ([A3](assumptions-and-evidence.md#assumptions), [E9](assumptions-and-evidence.md#evidence)).

## Expected Effect

- **Quantified effect:** Closes 100% (2 of 2) acceptance criteria for `seat-login-isolation-remaining-components` and turns 4 untracked or bundled items into 4 independently verifiable queue items ([E2](assumptions-and-evidence.md#evidence)).
- **Traceability gain:** Reduces unrecorded status lag across 3 documents (`ADR-0163`, `seat-login.md`, plan) to 0 ([E4](assumptions-and-evidence.md#evidence)), enabling direct tracking of the 173 lane auth errors and 88 console auth errors via L8 ([E3](assumptions-and-evidence.md#evidence)).
- **Key assumption:** [A1](assumptions-and-evidence.md#assumptions) and [A3](assumptions-and-evidence.md#assumptions) hold — Option C stays selected and `console-manual` remains the safe route for operator-only and protected sandbox tasks.

## Cost and Time to Effect

- **Cost:** Low — 3 document edits and 4 small JSON inbox items; zero Go code edits and zero protected-path risk ([E9](assumptions-and-evidence.md#evidence)).
- **Time to effect:** Immediate upon cycle ship (1 cycle) for queue visibility; downstream execution takes 1 operator boundary window (~15 minutes for L7, >24 hours live wave for L2 per [E8](assumptions-and-evidence.md#evidence)) plus 2 small console PRs (L3, L8).

## Top Two Risks and Early Detection

1. **Risk 1: L8 or L3 waits indefinitely in `console-manual` queue without operator pickup.**
   - *Early detection:* `evolve inbox list --route console-manual` shows L3 and L8 unconsumed after 2 wave cycles, or L2 runs without L8 counts ([E3](assumptions-and-evidence.md#evidence)).
2. **Risk 2: Plan section 6 acceptance lines drift from inbox item JSON.**
   - *Early detection:* `evolve eval` / `seat-login-adr-accepted-and-components-split.md` checks exact red-proof terms (`mdat`, `seat-token set`, `Operation not permitted`, `F2.3`) in both places ([E7](assumptions-and-evidence.md#evidence)).
