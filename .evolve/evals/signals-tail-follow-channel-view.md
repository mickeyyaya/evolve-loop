---
score_cap:
  - criterion: "signals tail --follow is a view over the signals channel, arms no poll timer and replays nothing on a new arm"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestSignalsTail_FollowIsAViewOverTheSignalsChannel|TestSignalsTail_FollowOfAChannelArmsNoTimer|TestSignalsTail_FollowANewArmReplaysNothingAndNeverPrintsARecordTwice' ./cmd/evolve"
  - criterion: "signals tail --follow --cycle N ends at the cycle.sealed of that cycle"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestSignalsTail_FollowThroughTheCommandReadsTheRealSignalsChannelUpToTheSeal' ./cmd/evolve"
---

# Eval: signals tail follow as a channel view

> Scout slug of cycle 2739. The behaviors are the same as `e12-signals-tail-channel-view.md`; this file carries the scout slug name that the audit looks up. Source incident: the audit of cycle 2739 (M1), which found no eval under the slug name.
