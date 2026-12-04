# Recommendation — Seat-Login Isolation Remaining Components

## Options Compared

| Dimension | Option 1: Four `console-manual` items + Accept ADR-0163 | Option 2: Single master item + lane dispatch | Option 3: Defer ADR + inbox item for L8 only |
|---|---|---|---|
| **Mechanism** | Accept ADR-0163 and split L2, L7, L3, L8 into 4 `console-manual` items ([E2](assumptions-and-evidence.md#evidence)) | Keep ADR `Proposed` and route 1 master item to lanes ([E9](assumptions-and-evidence.md#evidence)) | Keep ADR `Proposed`; inbox item for L8 only ([E2](assumptions-and-evidence.md#evidence)) |
| **Meets Acceptance #1 (4 items)** | Yes — 4 of 4 items created ([E2](assumptions-and-evidence.md#evidence)) | No — 0 split items | No — 1 of 4 items |
| **Meets Acceptance #2 (ADR Accepted)** | Yes — ADR-0163 and `seat-login.md` read `Accepted` ([E4](assumptions-and-evidence.md#evidence)) | No — stays `Proposed` | No — stays `Proposed` |
| **Protected-surface safety** | High — L3 carries `protected_files` and operator decision ([A3](assumptions-and-evidence.md#assumptions)) | Low — hits build floor on `sandbox.go` ([E9](assumptions-and-evidence.md#evidence)) | Medium — omits L3 from inbox ([E7](assumptions-and-evidence.md#evidence)) |
| **Queue traceability** | 100% (4 of 4 components tracked) | Bundled, blocks partial closeout | 25% (1 of 4 tracked) |
| **Cost & Time-to-effect** | 1 cycle (docs + JSON only) | Blocked by repeated floor failures | 1 cycle, leaves 75% untracked |

## Recommendation

**Winner: Option 1 (Split into four `console-manual` inbox items and accept ADR-0163).**

Option 1 is the only strategy that satisfies both acceptance criteria (4 of 4 components tracked with plan section 6 acceptance lines, and ADR-0163 moved to `Accepted`) while respecting the kernel boundary that forbids lane edits to `go/internal/adapters/sandbox/` and agent execution of `evolve auth seat-token set` ([A3](assumptions-and-evidence.md#assumptions), [E9](assumptions-and-evidence.md#evidence)). With 5 of 9 components already on `main` ([E1](assumptions-and-evidence.md#evidence)) and the master item already marked consumed ([A2](assumptions-and-evidence.md#assumptions)), unbundling L2, L7, L3, and L8 ensures each remaining milestone closes independently once verified ([E8](assumptions-and-evidence.md#evidence)).

**Runner-up: Option 3 (Defer ADR acceptance and split only L8).**

Option 3 avoids protected-surface collisions and unblocks L8 observability (counting the 173 lane vs 88 console auth errors per [E3](assumptions-and-evidence.md#evidence)), making it cleaner than Option 2's guaranteed lane-failure loop. It loses to Option 1 because leaving L2, L3, and L7 out of `.evolve/inbox/` drops 75% of remaining security and live-proof work from the queue ([E2](assumptions-and-evidence.md#evidence), [E7](assumptions-and-evidence.md#evidence)).

**Evidence that would flip the choice:**
- If L2 live proof across an expiry ([E8](assumptions-and-evidence.md#evidence)) shows a seat with an empty seat directory still rotates the host Keychain `mdat`, Option C itself is refuted (`docs/architecture/adr/0163-a-seat-holds-a-narrow-token-in-its-own-directory-and-the-token-file-is-the-stage.md:73`), flipping the recommendation to a credential gateway (plan design D) or API keys instead of accepting ADR-0163.
- If the operator explicitly authorizes lane edits to `go/internal/adapters/sandbox/` and unprotects L3, L3 and L8 could route to `lane` rather than `console-manual`, though 4 separate items still beat 1 bundled item ([A2](assumptions-and-evidence.md#assumptions)).
