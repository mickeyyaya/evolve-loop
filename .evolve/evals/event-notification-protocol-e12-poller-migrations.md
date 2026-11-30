---
score_cap:
  - criterion: "the E12 tests of plan section 11 pass, with the live watch over the loop and cycle channels replaying nothing and printing no duplicate"
    max_if_missing: 3
    evidence: "cd go && go test -count=1 -tags acs ./acs/cycle2739"
  - criterion: "no poll timer in the migrated signals tail and phase watchdog sources"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestNoPollTimerInTheEventChannelSources' ./test/structure"
---

# Eval: E12 poller migrations (item level)

> Item-level grader of cycle 2739, the continuation of cycle 2717. The predicates 001 to 012 of `go/acs/cycle2739` bind the three acceptance criteria: the named E12 tests, the live `events watch --channel loop,cycle` watch with no replay and no duplicate, and full coverage of each changed function. The guard list edit and the E14 pollers need the protected `go/test/structure/nopoll_guard_test.go` and stay console work.
