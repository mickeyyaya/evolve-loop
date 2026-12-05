---
score_cap:
  - criterion: "the wave base report gives p_int as red over green plus red, with the time of each composed verify, and null when none ran"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_00[234]' ./acs/cycle2789"
  - criterion: "the wave base report gives the CPU-seconds and peak RSS of the build floor, and keeps the scan and unavailable usage out of them"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_00[56]' ./acs/cycle2789"
  - criterion: "the wave base report stores the cache-miss reasons of the floor and the ship scan apart"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_007' ./acs/cycle2789"
  - criterion: "the three new signal codes are registered and each production caller emits the composed verify and the cache tally"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_(008|009|011)' ./acs/cycle2789"
  - criterion: "the rusage reader measures a real child; each rusage seam has a production caller or is removed with its reader; the explanation Limitations name HOST_TEST_RUSAGE while nothing emits it"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_01[0345]' ./acs/cycle2789"
  - criterion: "no gate, admission or ship decision reads the new signals"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_012' ./acs/cycle2789"
  - criterion: "the ship-window grant and release signals carry a UTC time and the cycle, and the wave wait totals them"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2789_001' ./acs/cycle2789"
---

# Eval: Throughput T0 measurement base

> Pins the shadow measures of component T0 of the pipeline-throughput plan: the composed-verify time and p_int, the CPU-seconds and peak RSS of each floor, and the cache-miss reasons of each floor. The spec of record is `docs/architecture/throughput-t0.md`. The ship-window signal already landed (slice S1), so its criterion is a regression guard. Source: inbox item `throughput-t0-measurement-base`, cycle 2789.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| p-int-reader | p_int and T come from the composed-verify signals | 5/10 | `go test -tags acs -run 'TestC2789_00[234]' ./acs/cycle2789` |
| floor-cpu-reader | floor CPU and RSS come from the rusage signals | 5/10 | `go test -tags acs -run 'TestC2789_00[56]' ./acs/cycle2789` |
| cache-reason-reader | cache-miss reasons are split by gate | 5/10 | `go test -tags acs -run 'TestC2789_007' ./acs/cycle2789` |
| emitters-wired | the composed verify and the cache tally have a production caller | 6/10 | `go test -tags acs -run 'TestC2789_(008\|009\|011)' ./acs/cycle2789` |
| no-dead-seam | rusage.WithScope and rusage.Emit have a production caller, or are gone with rusage.ScopeFrom; the reader measures a real child; the explanation Limitations name HOST_TEST_RUSAGE while nothing emits it (cycle 2789 audit H1, M1; the wiring needs protected paths) | 6/10 | `go test -tags acs -run 'TestC2789_01[0345]' ./acs/cycle2789` |
| shadow-only | no decision reads the new signals | 7/10 | `go test -tags acs -run 'TestC2789_012' ./acs/cycle2789` |
| ship-window-guard | grant and release keep their UTC time and cycle | 6/10 | `go test -tags acs -run 'TestC2789_001' ./acs/cycle2789` |
