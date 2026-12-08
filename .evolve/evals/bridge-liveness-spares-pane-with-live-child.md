---
score_cap:
  - criterion: "A busy silent pane with a live child shell is never judged hung on the production claude profile"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2848_001|TestC2848_004' ./acs/cycle2848"
  - criterion: "A busy silent pane with no child still goes hung on the same interval, and the sparing ends when the child exits"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2848_002|TestC2848_003|TestC2848_006' ./acs/cycle2848"
  - criterion: "The stop review of the production wait path does not pause a silent pane with a live child"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2848_005' ./acs/cycle2848"
  - criterion: "A panestream regression test named TestDefaultDetector_ASilentPaneWithALiveShellIsNeverHung and TestDefaultDetector_ASilentPaneWithNoShellIsHungOnItsThirdSilentInterval covers both outcomes"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestDefaultDetector_ASilentPaneWithALiveShellIsNeverHung|TestDefaultDetector_ASilentPaneWithNoShellIsHungOnItsThirdSilentInterval)$' ./internal/bridge/panestream"
---

# Eval: The bridge liveness detector spares a silent pane with a live child

> Pins the fix for the exit 81 of four console builder runs on 2026-12-07. A builder that ran a silent test command was judged hung after 3 busy intervals with no new lines, and the stop review paused the run. The detector must read the live shell count of the pane footer (`panestream.RunningShells`) as work. The 3-interval rule stays for a pane with no child. Source: inbox item bridge-liveness-detector-spares-silent-test-heavy-builders, cycle 2848.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| live-child-spared | A silent busy pane with a live shell is never hung | 4/10 | `go test -tags acs -run 'TestC2848_001\|TestC2848_004' ./acs/cycle2848` |
| no-child-still-hung | A silent busy pane with no child is hung on the same interval | 6/10 | `go test -tags acs -run 'TestC2848_002\|TestC2848_003\|TestC2848_006' ./acs/cycle2848` |
| review-path | The stop review does not pause a pane with a live child | 5/10 | `go test -tags acs -run 'TestC2848_005' ./acs/cycle2848` |
| regression-test | Builder regression test covers both outcomes | 7/10 | `TestC2848_007` runs the two named panestream tests |
