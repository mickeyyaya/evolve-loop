# Option 3: Defer ADR Acceptance and Split Only Unprotected L8

## Mechanism

Leave ADR-0163 as `Proposed` until L2's >24-hour live proof passes, create a lane inbox item only for unprotected L8 (`go/cmd/evolve/cmd_auth.go`), and leave L2, L3, and L7 tracked only as prose rows in `docs/plans/seat-login-isolation-2026-11.md` ([assumptions-and-evidence.md](assumptions-and-evidence.md#evidence)).

## Target and Causal Chain

- **For whom:** Autonomous lanes for L8 observability, while deferring L2, L3, and L7 tracking to ad-hoc operator memory ([E2](assumptions-and-evidence.md#evidence)).
- **Causal chain:**
  1. Splitting L8 alone unblocks automated implementation of the place-based auth error counter (173 lane vs 88 console counts) ([E3](assumptions-and-evidence.md#evidence)).
  2. Leaving L2, L3, and L7 out of `.evolve/inbox/` avoids `console-manual` queue clutter ([E2](assumptions-and-evidence.md#evidence)).
  3. However, because `2026-11-05T07-27-07Z-sandboxed-seats-cannot-save-a-refreshed-login.json` is already consumed ([A2](assumptions-and-evidence.md#assumptions)), L2, L3, and L7 lose all inbox tracking.

## Expected Effect

- **Quantified effect:** Meets 0 of 2 acceptance criteria for this cycle: only 1 of 4 components receives an inbox item, and ADR-0163 stays `Proposed` ([E4](assumptions-and-evidence.md#evidence)).
- **Tracking gap:** Leaves 3 of 4 remaining security/proof components (75% of remaining scope) invisible to `evolve inbox list` ([A2](assumptions-and-evidence.md#assumptions), [E7](assumptions-and-evidence.md#evidence)).
- **Key assumption:** Assumes operators inspect `docs/plans/seat-login-isolation-2026-11.md` manually between waves rather than reading `.evolve/inbox/` ([A4](assumptions-and-evidence.md#assumptions)).

## Cost and Time to Effect

- **Cost:** Low initial diff (1 inbox item + 1 plan note), but high long-term omission risk for L3 sandbox contract proof ([E7](assumptions-and-evidence.md#evidence)).
- **Time to effect:** L8 can ship in 1–2 lane cycles; L2, L3, and L7 have no scheduled trigger and slip indefinitely ([E8](assumptions-and-evidence.md#evidence)).

## Top Two Risks and Early Detection

1. **Risk 1: L3 stored-login deny contract row is forgotten because no inbox item exists.**
   - *Early detection:* `evolve inbox list` returns zero L3 items while `go/internal/adapters/sandbox/` lacks an `Operation not permitted` cell test ([E7](assumptions-and-evidence.md#evidence)).
2. **Risk 2: ADR-0163 stays `Proposed` indefinitely after 5 of 9 components shipped.**
   - *Early detection:* `grep Status docs/architecture/adr/0163-*.md` continues showing `Proposed` after production rollout ([E1](assumptions-and-evidence.md#evidence), [E4](assumptions-and-evidence.md#evidence)).
