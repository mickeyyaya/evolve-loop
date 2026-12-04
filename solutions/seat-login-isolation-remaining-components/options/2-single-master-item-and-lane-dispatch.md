# Option 2: Keep One Master Item and Dispatch L3/L8 to Autonomous Lanes

## Mechanism

Keep ADR-0163 as `Proposed` until all 9 components ship, and keep the remaining 4 components (`L2`, `L7`, `L3`, `L8`) inside one consolidated inbox item routed to autonomous lanes (`route: "lane"`) ([assumptions-and-evidence.md](assumptions-and-evidence.md#evidence)).

## Target and Causal Chain

- **For whom:** Autonomous pipeline lanes (`build` / `tdd`) attempting to close L3 and L8 without console intervention ([E2](assumptions-and-evidence.md#evidence)).
- **Causal chain:**
  1. Routing one item to a lane triggers automated dispatch without operator scheduling ([E9](assumptions-and-evidence.md#evidence)).
  2. However, L3 touches `go/internal/adapters/sandbox/sandbox.go` and L7 requires `evolve auth seat-token set` (`Denied` to agents), causing deterministic guard and floor rejections ([A3](assumptions-and-evidence.md#assumptions), [E9](assumptions-and-evidence.md#evidence)).
  3. Bundling L2 (>24h live run) with code tasks prevents item closure until all 4 finish simultaneously ([E8](assumptions-and-evidence.md#evidence)).

## Expected Effect

- **Quantified effect:** Fails both cycle acceptance criteria (0 of 2 met: ADR-0163 stays `Proposed`, and 0 of 4 components get separate inbox items) ([E4](assumptions-and-evidence.md#evidence)).
- **Waste impact:** Causes guaranteed failed lane dispatches on L3 (`protected_files`) and L7 (`Class D` verb denial), wasting 100% of lane cycles assigned to it ([E9](assumptions-and-evidence.md#evidence)).
- **Key assumption:** Assumes autonomous lanes can touch sandbox and credential stages, which [A3](assumptions-and-evidence.md#assumptions) refutes.

## Cost and Time to Effect

- **Cost:** High — repeated failed cycle retries and manual escalation after build-floor rejections ([E9](assumptions-and-evidence.md#evidence)).
- **Time to effect:** Blocked — cannot close in 1 cycle or autonomously over any number of cycles ([A4](assumptions-and-evidence.md#assumptions)).

## Top Two Risks and Early Detection

1. **Risk 1: Repeated `protected-surface` rejections stall the wave.**
   - *Early detection:* `build-floor` prints `protected control-plane path changed: go/internal/adapters/sandbox/sandbox.go` on the first build attempt ([E9](assumptions-and-evidence.md#evidence)).
2. **Risk 2: Partial progress on L8 stays blocked behind L2's >24-hour wait.**
   - *Early detection:* Single master item remains open across multiple waves despite L8 code completion ([E2](assumptions-and-evidence.md#evidence), [E8](assumptions-and-evidence.md#evidence)).
