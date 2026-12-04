---
score_cap:
  - criterion: "The pre-wave probe and the failure-path query each keep the raw pane beside the reading in usage-windows.json"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2765_001|TestC2765_002' ./acs/cycle2765"
  - criterion: "The clihealth readout carries RawPane and the CLI wiring reaches usageprobe.PaneRecorder"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2765_003 ./acs/cycle2765"
  - criterion: "A reading that drops without a reset is refused with usageprobe.ErrReadingDropped and the stored reading stays"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2765_004|TestC2765_006|TestC2765_007' ./acs/cycle2765"
  - criterion: "A drop after a reset is still accepted, and the probe log names a refusal"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2765_005|TestC2765_008' ./acs/cycle2765"
  - criterion: "Claude panes at 100 and 99 percent used parse to 100 and 99"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2765_009 ./acs/cycle2765"
---

# Eval: usage probe raw capture and drop guard (the scout slug of claude-usage-probe-readings-disagree)

> Pins the raw capture and the drop guard of the usage probe. Source incident: on 2026-12-03 usage-windows.json held 98 percent for the all-models week, and `evolve clihealth usage claude` 48 minutes later printed 1 percent under the same reset. No raw pane was kept, so the parse could not be checked. The router paced on the stored 98 percent.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| raw-capture | Each probe keeps its pane beside the reading | 4/10 | `go test -tags acs -run TestC2765_001\|002 ./acs/cycle2765` |
| readout-and-wiring | The readout cites the capture and the CLI reaches the recorder | 5/10 | `go test -tags acs -run TestC2765_003 ./acs/cycle2765` |
| drop-refusal | An unreset drop is refused with a named error | 3/10 | `go test -tags acs -run TestC2765_004\|006\|007 ./acs/cycle2765` |
| reset-and-log | A drop after a reset records; the refusal is logged | 5/10 | `go test -tags acs -run TestC2765_005\|008 ./acs/cycle2765` |
| parse-edge | 100 and 99 percent panes parse | 6/10 | `go test -tags acs -run TestC2765_009 ./acs/cycle2765` |
