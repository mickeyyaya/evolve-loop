# Build Explanation — Cycle 2850

## Build Binding
- Cycle: 2850
- Base SHA: c46156537065810aafa5dfe7219372f417058d28

## Summary
A recovery ship under a held ship window now reuses the earlier green package scan when the lane tree is identical. No scan runs inside the window in that case.

## Rationale
Wave 199 spent 4008.5 s of 13973.8 s of window hold on the scan. A wrapper around the existing repo-contract gate records the tree id after a green scan. It skips the scan when the window is held and the tree id matches.

## Changed Areas
- `go/internal/phases/ship/scanreuse.go` — adds ReuseScanOnSameTree and the SHIP_SCAN_REUSED signal code.
- `go/internal/phases/ship/scanreuse_test.go` — four tests. One test shows reuse only under a held window. One shows that a red scan clears the record. One shows the nil scan fallback. One shows that a failed write leaves no record.
- `go/cmd/evolve/cmd_cycle.go` — builds the cycle ship phase with the reuse as its RepoContract.
- `go/acs/cycle2850/predicates_test.go` — the TDD predicates for this task.
- `.evolve/evals/recovery-ship-scan-outside-window.md` — the eval of this task.

## Design Decisions
The record is a file in the run workspace, keyed by gate and tree id. It survives a process restart and keeps each run apart. A red scan removes the record. The existing treeID hash is reused.

## Verification
The six acs predicates of cycle 2850 pass. The four new tests in the ship package pass.

## Compatibility
A ship without a held window scans every time. The Config.RepoContract field already existed.

## Limitations
The reorder that scans a changed tree before the window grant needs the protected go/internal/core/ship_recovery.go. It stays a console follow-up.
