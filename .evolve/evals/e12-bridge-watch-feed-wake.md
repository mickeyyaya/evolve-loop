---
score_cap:
  - criterion: "bridge watch --follow wakes on a write to the feed and arms no ticker"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestBridgeWatch_FollowWakesOnTheFeedWithoutATicker' ./cmd/evolve"
  - criterion: "a feed that appears later prints from its start, and an arm or wait failure exits 2"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestBridgeWatch_FollowOfAFeedThatAppearsLaterPrintsItFromTheStart|TestBridgeWatch_FollowFailuresExitTwoAndNameTheCommand' ./cmd/evolve"
---

# Eval: E12 bridge watch feed wake

> Source incident: the audit of cycle 2717 (H1). `runBridgeWatchFollow` still ticks every 500 ms. The existing `TestRunBridgeWatchFollow_*` tests set `watchFollowInterval`; the build replaces them with fake-waiter tests of the same behaviors.
