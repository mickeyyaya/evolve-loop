# Build Explanation — Cycle 2765

## Build Binding
- Cycle: 2765
- Base SHA: a3848d1710f8b73a277ec76bacec64019bf95bd1

## Summary
Each usage probe now records its raw pane capture in `usage-windows.json`.
`evolve clihealth usage` cites that capture in its JSON output.
`RecordObservation` rejects unexplained quota drops within the same reset window with `usageprobe.ErrReadingDropped`.
Unit tests in `quotastate` and `clicontrol` also pin 100 percent and 99 percent Claude pane values.

## Rationale
Without raw pane captures, operators cannot tell if a drop from 98 percent to 1 percent came from a bad parse or a real reset.
An inline `raw_pane` field keeps the capture with its parsed windows in one atomic JSON record.
A guard in `RecordObservation` protects every writer of `usage-windows.json` against partial panes.
It still accepts drops after a reset or drops within the elapsed share of the window.

## Changed Areas
- `go/internal/usageprobe/usageprobe.go` — changes `Prober.Record` to accept `rawPane` alongside `cli` and `windows`.
- `go/internal/usageprobe/windows.go` — adds `Observation.RawPane`, `PaneRecorder`, `ErrReadingDropped`, and the elapsed-share drop guard in `RecordObservation`, and passes `r.pane` from `Prober.record`.
- `go/internal/usageprobe/evidence.go` — stores the captured pane in `Observation.RawPane` inside `EvidenceSource.query`.
- `go/cmd/evolve/cli_usage_probe.go` — wires `usageprobe.PaneRecorder` in `newUsageProber` and removes the local `recordUsageWindows` helper.
- `go/cmd/evolve/cmd_clihealth_usage.go` — sets `RawPane` in `readUsage` while `evolve clihealth usage` stays read-only.

## Design Decisions
Storing `RawPane` on `Observation` (`json:"raw_pane,omitempty"`) avoids sidecar files that can go stale or fail separately.
Checking drops in `RecordObservation` under the file lock covers both the pre-wave probe and the failure query in one place.
Window lengths are 7 days for `week` and 5 hours for `session` and `5h`.
Reset equality checks `ResetsAt` when both instants exist, or `ResetsText` when both are nil.

## Verification
The `usageprobe`, `quotastate`, `clicontrol`, and `cmd/evolve` unit suites pass after the final edit.
The cycle 2765 ACS predicates pass after the final edit.
Statement coverage of `usageprobe` reaches 100.0 percent across all changed and added functions.

## Compatibility
Existing `usage-windows.json` files without `raw_pane` unmarshal unchanged because `RawPane` uses `omitempty`.
The `Prober.Record` signature adds a third `rawPane` string parameter.
All callers in `cmd/evolve` and `internal/usageprobe` tests are updated.

## Limitations
The drop guard skips windows whose `Kind` is not `week`, `session`, or `5h`.
It also skips comparisons when one observation has a parsed `ResetsAt` instant and the other has nil.
The retired `go/acs/cycle2062` predicate file outside the regression suite stays unchanged per the builder role fence.
