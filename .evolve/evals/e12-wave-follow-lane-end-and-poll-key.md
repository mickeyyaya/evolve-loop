---
score_cap:
  - criterion: "a wave signals tail --follow ends when every live lane has sealed"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestSignalsTail_AWaveFollowEndsWhenEveryLiveLaneHasSealed' ./cmd/evolve"
  - criterion: "the observer.watchdog_poll_s key is retired and an old policy file still loads"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestObserverPolicy_TheWatchdogPollKeyIsRetiredWithItsReader|TestObserverConfig_APolicyFileThatStillNamesTheRetiredKeyLoadsAndKeepsEveryOtherSetting' ./internal/policy"
  - criterion: "the phase watchdog help names no retired poll key"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestPhaseWatchdogHelp_NamesTheSettingsTheWatchdogReadsAndNoRetiredPollKey' ./internal/cli/phasecmd"
---

# Eval: E12 repair of audit findings M1 and M2

> Source incident: the audit of cycle 2717. M1: a wave follow ran until cancel. M2: the key `watchdog_poll_s` had no reader. Preservation: an operator policy file that still names the key loads and keeps every other setting.
