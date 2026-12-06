# Option 3 — Add bridge parser and flag guards in a follow-up cycle

All quantified claims cite `assumptions-and-evidence.md`.

## What changes, for whom

File a follow-up inbox item for the Go bridge (`go/internal/bridge/`) instead of touching personas (E4, E8).
The item adds a fixture test for `∷` warning prefixes in pane output.
It also adds a check for deprecated tool names in `--tools` profile flags (E4, E6).

## Causal chain to the goal metric

Deterministic Go checks in the bridge catch CLI output or flag drift before a phase launches, costing zero prompt tokens (E4).
Here the live impact is near zero because 2.1.337 already fixed the `--allowedTools`/`--tools` regression and no pane parser fails on `∷` (E5, E6).

## Quantified expected effect

0 persona edits (E8).
0 prompt bytes added (E4).
0 live failures prevented today because the 2.1.333 flag regression is already fixed in 2.1.337 and the loop never uses `auto` mode (E4, E6).

## Cost and time to effect

Cost: one Go build cycle plus tests and caller proof (E9).
Time to effect: deferred to a later cycle after triage.

## Top two risks

1. Building guards for already-fixed CLI bugs or unused `auto` mode produces dead code rejected by the build floor (E4, E6). Early detection: caller-proof and reachability checks at build handoff.
2. False positives on `∷` prefix lines in pane transcripts stall healthy dispatches. Early detection: `go test ./internal/bridge/...` replay fixtures.
