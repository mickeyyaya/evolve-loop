---
score_cap:
  - criterion: "faketmux_test.go has no fixed time.Sleep, time.After, time.Tick or time.AfterFunc wait and keeps its 18 tests"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2751_001 ./acs/cycle2751"
  - criterion: "the faketmux package passes 20 of 20 runs under CPU load above 30"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2751_002 ./acs/cycle2751"
---

# Eval: faketmux tests wait on state, not on fixed sleeps

> Pins the removal of the fixed 20 ms sleeps in `go/internal/faketmux/faketmux_test.go`
> (awaitScreen, awaitGone, the exited-pane wait and the foreground-program wait). A
> fixed wait with a wall-clock deadline turned a local batch red when the load rose
> (inbox item faketmux-tests-wait-with-fixed-sleeps, cycle 2751).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| no-fixed-wait | no fixed time wait in faketmux_test.go, no test deleted | 5/10 | `go test -tags acs -run TestC2751_001 ./acs/cycle2751` |
| load-20-of-20 | package passes 20/20 under 32+ CPU spinners | 6/10 | `go test -tags acs -run TestC2751_002 ./acs/cycle2751` |
