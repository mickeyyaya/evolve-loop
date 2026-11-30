---
score_cap:
  - criterion: "bridge watch --follow prints a line appended to an existing feed, woken by the kernel and not by a ticker (real binary, real kernel wake)"
    max_if_missing: 3
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2739_013_BridgeWatchFollowPrintsALineAppendedToAnExistingFeedThroughTheKernelWake' ./acs/cycle2739"
  - criterion: "a burst of lines appended after the arm prints once each and in order"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2739_014_BridgeWatchFollowPrintsEveryLineOfABurstAppendedAfterTheArmOnceAndInOrder' ./acs/cycle2739"
  - criterion: "a feed that appears later prints from its first line, and the lines appended after its creation are printed"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2739_015_BridgeWatchFollowOfAFeedThatAppearsLaterPrintsTheCreatingLineAndTheLinesAppendedAfterIt' ./acs/cycle2739"
  - criterion: "the fake-waiter unit tests of the follow keep passing"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestBridgeWatch_' ./cmd/evolve"
---

# Eval: bridge watch follow wakes on the feed

> Scout slug of cycle 2739. Source incident: the audit of cycle 2739 (H1). `runBridgeWatchFollow` arms only the workspace directory. On darwin a directory watch wakes on an entry change and not on an append to a file in it, so an append to the existing feed never wakes the follow. The fake waiter of the unit tests hides this. The predicates 013 to 015 drive the real `evolve bridge watch --follow` binary over a real feed. The fix arms the feed as a Files target and keeps the Dirs target for a feed that appears later.
