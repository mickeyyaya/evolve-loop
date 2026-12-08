# Build Explanation — Cycle 2848

## Build Binding
- Cycle: 2848
- Base SHA: f8277854b266e88423a3f036ed2d6846f5ee19e1

## Summary
The default pane detector no longer counts a busy pane as stalled while the pane footer shows a live shell. A silent test command now keeps its builder alive. A busy pane with no shell still goes hung on the third silent interval.

## Rationale
The footer shell count (`RunningShells`) is already read by the pane watcher. It is the pane's own proof that a child process lives. Reusing it in the detector is the smallest change and adds no new setting.

## Changed Areas
- `go/internal/bridge/panestream/liveness.go` — resets the stall counter when the pane is busy and the footer shows at least one shell.
- `go/internal/bridge/panestream/toolrun_test.go` — adds two regression tests that feed a silent test-run pane to the detector and check both outcomes.
- `go/acs/cycle2848/predicates_test.go` — the seven acceptance predicates of the cycle.
- `.evolve/evals/bridge-liveness-spares-pane-with-live-child.md` — the eval for the task.

## Design Decisions
The check sits in `DefaultDetector.Assess`, which the Claude, Ollama and Agy detectors wrap. One edit covers each family whose manifest has a shell count regex. The stop review reads the same detector state, so the production wait path needs no change.

## Verification
The cycle 2848 ACS package passes. The two new panestream tests pass, and the full panestream package passes.

## Compatibility
A pane without a shell count regex returns zero shells, so its behavior is unchanged.

## Limitations
A child that hangs while its shell stays alive is never judged hung by this rule. The wall-clock limits of the stop review still apply.
