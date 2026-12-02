# Internal time budget of waves 193 and 194 (where the lane-hours went)

## Q1. Ship phase: span time, rebase/rebind attempts, and the split into test runs, rebase work and waiting

### Method and source key
- Scope: "wave 194" means cycles 2687 to 2721 (34 run folders, cycle-2701 is absent). This matches the 107.76 h lane total of `evolve wave latency --wave 194 --json` (first_cycle 2687, last_cycle 2721, cycles 34, lane 387936323080000 ns). The 6 resumed cycles (2668, 2674, 2675, 2676, 2677, 2683) are NOT in that 107.76 h. Their wave-194 work is counted separately (+16.63 h). — [evolve wave latency --wave 194 --json](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve)
- Definitions in the latency tool: a span runs from `phase.dispatched` to `phase.outcome`/`phase.aborted`. "Model" time is the wall time of the LLM calls in `llm-calls.ndjson` inside a span. "Gates" are the host time after each call until the next call or the span end. Lane time runs from the first span start to the last span end of a cycle. — [lanetime/phases.go:78-119](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/lanetime/phases.go); [lanetime/read.go:77-103](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/lanetime/read.go); [lanetime/cycle.go Lane()](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/lanetime/cycle.go)
- I rebuilt the spans with jq from each `runs/cycle-N/signals.ndjson` using the same pairing rules. The totals match the tool: build 53.03 h / 48 spans, ship 29.12 h / 52, audit 20.18 h / 60, sum of spans 106.59 h. — [runs/cycle-N/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- The ship flow is: (1) the integrate step tries a fleet fast-forward merge. When main moved since the audit, it fails at once with `SHIP_GIT_FLEET_REBASE_NEEDED`, or later at verify-class with `SHIP_AUDIT_BINDING_HEAD_MOVED`. (2) Recovery backs off, then waits for the serialized ship-window lease (`holdShipWindow`). (3) It unwinds, rebases, and re-runs the composed-tree gate set (compile, test, acs, apicover) on the rebased tree. (4) On a byte-identical carry it routes to ship again. The next ship attempt then runs the repo-contract test scan ("scan shadow: N package result(s)") and pushes. — [core/ship_recovery.go:38-45](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/core/ship_recovery.go); [core/identity_carry_forward.go:41-64](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/core/identity_carry_forward.go); [core/composition_carryforward.go:34-38](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/core/composition_carryforward.go)
- The ship-window lease has a hard cap of 60 min (`DefaultMaxHold = 60 * time.Minute`). — [shipwindow/heartbeat.go:13,74-76](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/shipwindow/heartbeat.go)
- Split method. "test" = ship dispatch to the scan-shadow signal. "queue wait" = scan to ship.error, plus ship.error to the "unwound its ship commit" log line. "rebase+re-check" = the unwind line to the carry decision ("rebase is byte-identical", "identity carry … not green", "not proven identical"). The unwind and decision lines in loop.log have no timestamp. Each one gets the ts of the nearest earlier signal line (cycle=, seq=) in the same log. The true time is between that ts and the next signal line: median gap 28 s, p90 9.4 min, max 17 min (n=38 events). — [logs/20261128T145433Z/loop.log](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log)

### Takeaway
Ship took 29.12 h (27.0%) of the 107.76 h. Only 3.15 h (16 spans) were the final ship attempts that landed. The 36 failed ship attempts took 25.98 h (89% of ship time), and 25.09 h of that was in attempts that the lane then repeated. Of all ship time, the serialized ship-window queue took 11.90 h (41%), rebase plus the composed-tree re-check took 8.03 h (28%), and repo-contract test scans took 8.25 h (28%).

### Cited Findings
- Wave 194 ship phase: 52 spans, 29.12 h, model 0 h, gates 0 (all host). — [evolve wave latency --wave 194 --json, phases[ship]](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve)
- The ship split (2687–2721, 52 spans): test scans 8.25 h; queue wait 11.90 h (3.27 h after the scan and before the push, 8.63 h before the rebase); rebase + composed re-check 8.03 h; other (push, land, backoff) 0.97 h. — [derived from runs/cycle-N/signals.ndjson + loop.log carry lines](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log)
- PASS spans: 16 spans, 3.15 h (2.98 h scan, 0.18 h push/land). FAIL spans: 36 spans, 25.98 h (5.28 h scan, 11.90 h wait, 8.03 h re-check, 0.80 h other). Of the failed spans, 22 spans / 19.55 h were in cycles that later shipped, and 14 spans / 6.43 h were in cycles that never shipped. — [same derivation](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- After a failed span, the next phase was audit 15 times, ship 14, build 3, debugger 1, and end-of-cycle 3. The 3 terminal spans (2710, 2716, 2721) took 0.89 h, so 25.09 h of ship time was in attempts that a lane later repeated. — [phase.aborted abort_reason "recovering via X (attempt n/6)"](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Distinct ship errors in 2687–2721: 21 SHIP_GIT_FLEET_REBASE_NEEDED (11.77 h of spans), 7 SHIP_AUDIT_BINDING_HEAD_MOVED (10.61 h), 7 SHIP_REPO_CONTRACT_GATE (repo-contract tests RED, 3.22 h), and 1 SHIP_REPO_CONTRACT_CAPACITY (20-min deadline on 85 targets, 0.38 h). Recovery paths (ORCHESTRATOR_SHIP_RECOVERY_PATH): rebind 13, reaudit 10, rebuild 3, debugger 1, end 1. There were 4 ship-window lease breaks, 4 composed-gate declines and 1 fleet-rebase conflict. — [runs/cycle-N/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Check of the "75 GIT_FLEET_REBASE_NEEDED signals": 75 is the count of signal lines that contain the string (ship.error, recovery-path and phase.aborted lines each repeat it). The number of distinct main-moved ship failures is 28 (21 + 7). — [/usr/bin/grep -c over cycle-2687..2721/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Cycle 2702 check: ship.error at 04:01:06 (3 s after dispatch); unwind and rebase at once (no queue); "rebase is byte-identical" at about 04:20:26; recovery at 04:20:40, so the re-check took about 19.3 min. The second attempt's scan ended at 04:33:22 (12.7 min, 83 packages, 82 uncacheable, 0 skipped), with landing at 04:34:12. — [runs/cycle-2702/signals.ndjson seq 145-164](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2702/signals.ndjson); [loop.log lines 5701-5797, 5944](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log)
- Queue example, cycle 2708: ship.error at 05:43:19. The unwind waited until 06:42:55, the moment 2707's lease hit the 60-min hard cap ("lease lost: the hold passed the hard cap"), so the wait was 59.6 min. The gate set ran until 07:00:51 (about 18 min), and the next attempt landed at 07:18:25. — [loop.log lines 6793-6794, 7266-7267, 7324](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log); [runs/cycle-2707/signals.ndjson ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN 06:42:55](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2707/signals.ndjson)
- Queue example, cycle 2714: its scan was green at 06:30:44 (2.9 min). It waited 47.4 min until the error at 07:18:27 (when 2708 landed), and 60.1 min more until the unwind at 08:18:30 (2707's second hard-cap break at 08:18:27). The composed gates were then skipped ("no package of the change needs it"), and it landed at 08:19:31. Of its 115 ship minutes, 108 were queue. — [loop.log lines 7234, 7388, 7605-7611](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log)
- Cycle 2707 lost the lease mid-scan 3 times (the 261-package scans take 24–28 min after a 50-min re-check). This forced more rebases: 5 ship spans, 427 min, of which 410 min were in failed attempts. — [runs/cycle-2707/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2707/signals.ndjson)
- Resumed cycles (2668, 2674, 2675, 2676, 2677, 2683) inside wave 194: 21 ship spans, 11.46 h (10.10 h failed attempts; scan 3.57, queue 4.32, re-check 2.50, other 1.08). Each first attempt after the resume failed with AUDIT_BINDING_HEAD_MOVED. — [ORCHESTRATOR_LANE_RESUMED, .evolve/signals.ndjson lines 15122-15280](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)

Per-cycle ship table. Columns: cycle | final | ship spans | ship min | main-moved errors | repo-contract RED | scan min | queue min | rebase+re-check min | other min | min in failed attempts | recovery routes.

| cycle | final | spans | ship | moved | rcRED | scan | queue | recheck | other | failed | routes |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 2687 | PASS | 1 | 12 | 0 | 0 | 12 | 0 | 0 | 0 | 0 | – |
| 2688 | PASS | 4 | 107 | 2 | 1 | 33 | 28 | 33 | 13 | 92 | reaudit 2, rebind 1 |
| 2690 | PASS | 2 | 77 | 1 | 0 | 16 | 23 | 36 | 2 | 61 | rebind 1 |
| 2694 | PASS | 2 | 61 | 1 | 0 | 13 | 29 | 10 | 10 | 47 | rebind 1 |
| 2695 | PASS | 2 | 25 | 1 | 0 | 15 | 0 | 0 | 10 | 10 | debugger 1 (conflict) |
| 2696 | PASS | 2 | 36 | 1 | 0 | 5 | 29 | 0 | 2 | 32 | rebind 1 |
| 2697 | PASS | 2 | 3 | 1 | 0 | 2 | 0 | 0 | 1 | 1 | rebind 1 |
| 2698 | PASS | 2 | 5 | 1 | 0 | 4 | 0 | 0 | 1 | 3 | rebind 1 |
| 2699 | PASS | 2 | 26 | 1 | 0 | 2 | 22 | 0 | 2 | 22 | rebind 1 |
| 2700 | FAIL | 1 | 15 | 1 | 0 | 2 | 13 | 0 | 0 | 15 | rebuild 1 |
| 2702 | PASS | 2 | 33 | 1 | 0 | 13 | 0 | 19 | 1 | 20 | rebind 1 |
| 2706 | PASS | 1 | 16 | 0 | 0 | 16 | 0 | 0 | 0 | 0 | – |
| 2707 | PASS | 5 | 427 | 4 | 0 | 69 | 124 | 227 | 7 | 410 | rebind 2, reaudit 2 |
| 2708 | PASS | 2 | 95 | 1 | 0 | 13 | 60 | 18 | 5 | 82 | rebind 1 |
| 2709 | PASS | 4 | 221 | 3 | 0 | 27 | 110 | 83 | 1 | 213 | rebind 1, rebuild 2 |
| 2710 | FAIL | 3 | 248 | 1 | 2 | 66 | 127 | 55 | 0 | 248 | reaudit 1, ship 1, end |
| 2714 | PASS | 2 | 115 | 1 | 0 | 6 | 108 | 0 | 2 | 111 | rebind 1 |
| 2716 | FAIL | 7 | 45 | 7 | 0 | 2 | 42 | 0 | 1 | 45 | reaudit 6, end |
| 2720 | PASS | 3 | 103 | 0 | 2 | 103 | 0 | 0 | 1 | 71 | reaudit 2 |
| 2721 | FAIL | 3 | 78 | 0 | 3 | 78 | 0 | 0 | 0 | 78 | reaudit 2, end |
| 2668r | PASS | 3 | 70 | 2 | 0 | 35 | 0 | 20 | 16 | 52 | reaudit 1, rebind 1 |
| 2674r | PASS | 4 | 91 | 3 | 0 | 22 | 51 | 16 | 1 | 80 | reaudit 1, rebuild 1, rebind 1 |
| 2675r | FAIL | 2 | 60 | 1 | 1 | 23 | 0 | 0 | 37 | 60 | reaudit 1, debugger 1 |
| 2676r | PASS | 3 | 105 | 2 | 0 | 40 | 30 | 33 | 2 | 84 | reaudit 1, rebind 1 |
| 2677r | PASS | 5 | 190 | 4 | 0 | 33 | 103 | 53 | 2 | 177 | reaudit 2, rebuild 1, rebind 1 |
| 2683r | PASS | 4 | 173 | 3 | 0 | 61 | 75 | 28 | 8 | 153 | reaudit 1, rebuild 1, rebind 1 |

("r" = a resumed cycle; only its spans after 2026-11-28T15:06:48Z are counted. The 14 cycles not listed had no ship span.) — [derived; source runs/cycle-N/signals.ndjson + loop.log](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)

### Inferences
- Most ship time does not come from slow tests. It comes from one serialized ship window. Inside it, the lane rebases, re-runs a full composed-tree gate set, then runs the repo-contract scan, and only then pushes. Every other lane that needs to ship waits. A long holder (2707: 50-min re-check plus a 24-min scan) hits the 60-min cap, loses the lease, and has to start over. This stacks queue time onto every other lane.
- The 3.15 h of PASS ship spans (11.8 min per landed cycle) is the real "cost to ship". The other 89% is retry machinery that a merge queue (test the composed tree once, in order) would replace.

### Gaps
- The ship-window acquisition has no signal of its own. The queue wait comes from untimestamped loop.log lines, so its error is up to 17 min per event (median 28 s).
- Wave 193's ship split (queue vs re-check) was not captured. I parsed only the wave 194 loop.log, so the wave 193 carry events were not timed.
- Whether the composed re-check and the following scan tested the same package set: not captured. The scoped-recheck shadow lists the packages a scoped re-check would have run (for example 2702: 26 packages vs 83 in the scan). It has no durations. — [scoped-recheck-shadow.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/scoped-recheck-shadow.ndjson)

## Q2. Go test runs per cycle: count, duration, and re-runs on the same or nearly the same tree

### Takeaway
The orchestrator ran 183 Go test runs in wave 194, plus 15 serialized retakes: 77 build floors, 60 audit tiers, 33 ship repo-contract scans and 13 ship composed re-checks. They took 59.1 h, or 55% of all lane time. About three quarters of that is re-runs: floor 20.0 h after the first floor of each cycle, audit tier 11.4 h after the first audit, 4.0 h of repeat scans, and 8.0 h of re-checks followed at once by a scan of the same tree. The test-result cache skipped nothing: 97.8% of the ship scan package results and 98.4% of the floor package results are "uncacheable".

### Cited Findings
- Build floor (host time after each build LLM call): 77 runs, 26.62 h, median 18.8 min. The first floor of each cycle took 6.58 h and later floors 20.04 h (75%). In shipped cycles: 5.08 h first, 13.21 h later. — [evolve wave latency --wave 194 (build gates 77, gate_median 1127558288000 ns)](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve); [per-call derivation from runs/cycle-N/llm-calls.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Serialized floor retakes (same package, same tree): 14 BUILD_FLOOR_RETAKE_RED and 1 BUILD_FLOOR_RETAKE_GREEN, plus 2 BUILD_FLOOR_FLAKY_NEW_TEST. Their durations are inside the floor time and are not logged separately. Example: 2702 ./cmd/evolve RED, then retake RED twice (02:25:28, 02:41:46). — [runs/cycle-2702/signals.ndjson seq 76-77](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2702/signals.ndjson)
- The repo-contract scanner pack in the build floor missed its 2-min deadline 86 times in the wave 194 log. 77 of those can be attributed to cycles 2687–2721 by lane slug. The 86 packs ran 155.3 min in total, and each produced "no test result … ship's gate runs the pack again before it pushes". — [loop.log, 86 lines "scanner pack did not finish inside the 2m0s deadline"](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log); [core/repo_contract_floor.go:113](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/core/repo_contract_floor.go)
- Floor verdict store in the wave 194 log: 115 records; 88 green packages recorded and 5,444 uncacheable package results. — [loop.log "verdict store: recorded … under gate build-floor"](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log)
- Audit tier (host time after the audit LLM call: ACS suite plus CI-parity tier): 60 runs, 16.15 h, median 16.3 min. First audit 4.73 h, later audits 11.43 h (71%). The acs-suite lock was taken 60 times. — [evolve wave latency --wave 194, phases[audit]](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve)
- ACS predicates themselves are small. For example, 2702 had 318 predicates totalling 45.1 s, max 6.0 s. Most of the 16-min audit host time is therefore the CI-parity tier and lock waits, not the predicates. — [runs/cycle-2702/acs-verdict.json](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2702/acs-verdict.json)
- Ship repo-contract scans: 33 scans in 20 cycles, 8.28 h. The first scan of each cycle took 4.26 h, and 13 repeat scans of the same lane change took 4.00 h (1,732 package results). Scan shadow totals: 4,052 package results, 3,961 uncacheable (97.8%), 31 hits, 0 skipped. — [ship.warning "scan shadow" fields in runs/cycle-N/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Why the cache skips nothing: a package is cacheable only if it has no build tags, is not hand-listed in the repo-contract selections, and is "pure". — [phases/ship/scanshadow.go:220-239](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/phases/ship/scanshadow.go)
- Ship composed re-checks (compile, test, acs, apicover on the rebased tree; ledger `composition-verdict`, method identical-rebase): 13 in 2687–2721, 8.02 h. Each byte-identical carry routes to a new ship attempt, which runs the repo-contract scan on the same rebased tree. — [.evolve/ledger.jsonl kind=composition-verdict](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/ledger.jsonl)
- Re-audits after a main move (audit tier re-run on the same lane change): 10 (7 from rebase-needed, 3 from binding-moved). Cycle 2716 looped through 7 one-minute audits and 7 ship spans before CYCLE_SPEND_LIMIT max_audit_rounds. — [ORCHESTRATOR_SHIP_RECOVERY_PATH](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2716/signals.ndjson)
- Builders also run verification inside their own pane, inside "model" time. 29 distinct 15-min host-lock timeouts happened inside build LLM calls (see Q5). — [runs/cycle-N/abnormal-events.jsonl verify-single-flight-unavailable](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)

Per-cycle test runs. Columns: floor runs/min | retake RED | pack timeouts | audit tier runs/min | ship scans/min | re-checks/min | all runs | all test min.

| cycle | floor | retake | packTO | audit | scans | recheck | runs | min |
|---|---|---|---|---|---|---|---|---|
| 2687 | 1/3 | 0 | 1 | 1/1 | 1/12 | 0/0 | 3 | 16 |
| 2688 | 4/117 | 0 | 5 | 5/105 | 2/33 | 2/33 | 13 | 288 |
| 2690 | 1/8 | 0 | 1 | 1/5 | 1/16 | 1/36 | 4 | 65 |
| 2691 | 2/6 | 2 | 0 | 0/0 | 0/0 | 0/0 | 4 | 6 |
| 2694 | 1/20 | 0 | 1 | 1/24 | 1/13 | 1/10 | 4 | 67 |
| 2695 | 5/124 | 2 | 6 | 3/54 | 1/15 | 0/0 | 11 | 193 |
| 2696 | 1/2 | 0 | 1 | 1/1 | 2/5 | 0/0 | 4 | 8 |
| 2697 | 1/2 | 0 | 1 | 1/3 | 1/2 | 0/0 | 3 | 7 |
| 2698 | 1/2 | 0 | 1 | 1/6 | 2/4 | 1/0 | 5 | 12 |
| 2699 | 1/2 | 0 | 1 | 1/5 | 1/2 | 0/0 | 3 | 9 |
| 2700 | 3/6 | 2 | 1 | 1/5 | 1/2 | 0/0 | 7 | 13 |
| 2702 | 2/91 | 2 | 3 | 1/17 | 1/13 | 1/19 | 7 | 140 |
| 2703 | 4/105 | 0 | 6 | 3/72 | 0/0 | 0/0 | 7 | 177 |
| 2705 | 5/92 | 0 | 8 | 3/33 | 0/0 | 0/0 | 8 | 125 |
| 2706 | 3/47 | 0 | 4 | 1/22 | 1/16 | 0/0 | 5 | 85 |
| 2707 | 7/273 | 2 | 8 | 6/182 | 3/69 | 4/227 | 22 | 751 |
| 2708 | 2/42 | 0 | 3 | 1/20 | 1/13 | 1/18 | 5 | 93 |
| 2709 | 13/324 | 2 | 10 | 6/164 | 2/27 | 1/83 | 24 | 598 |
| 2710 | 4/23 | 0 | 5 | 5/11 | 3/66 | 1/55 | 13 | 155 |
| 2714 | 2/5 | 0 | 0* | 2/2 | 2/6 | 0/0 | 6 | 13 |
| 2716 | 3/3 | 0 | 0* | 7/5 | 1/2 | 0/0 | 11 | 10 |
| 2717 | 4/253 | 2 | 6 | 2/76 | 0/0 | 0/0 | 9 | 329 |
| 2718 | 2/8 | 0 | 1 | 0/0 | 0/0 | 0/0 | 2 | 8 |
| 2720 | 2/35 | 0 | 3 | 4/144 | 3/103 | 0/0 | 9 | 282 |
| 2721 | 3/4 | 0 | 1 | 3/13 | 3/78 | 0/0 | 9 | 95 |
| total (34 cycles) | 77/1597 | 14 | 77 | 60/970 | 33/497 | 13/481 | 198 | 3545 (59.1 h) |

(*2714 and 2716 share their lane slugs with 2691 and 2692, so their 3 and 2 pack timeouts were not attributed. 2689, 2692, 2693, 2704, 2711, 2712, 2713, 2715 and 2719 made no orchestrator test runs. The "runs" column counts floor runs, retakes (RED+GREEN), audit tiers, scans and re-checks.) — [derived from llm-calls, signals, loop.log](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)

### Inferences
- Re-runs on the same or nearly the same tree: 15 floor retakes (same tree); 77 floor repo-contract packs that ship ran again; 13 composed re-checks, each followed at once by a scan of the same rebased tree; 13 repeat scans of the same change; and 10 re-audits of an unchanged lane change after main moved. The bulk of the 59.1 h is rounds 2..n of the same change: floor 20.0 h, audit 11.4 h, ship re-check 8.0 h, repeat scans 4.0 h, about 43 h in total.
- Each landed change is verified at least four times on near-identical trees: build floor, audit tier, composed re-check and ship scan. A content-addressed result cache would turn most of these into lookups, but the cache does not work now (97–98% uncacheable).

### Gaps
- Per-package overlap between the build floor, the audit CI-parity tier and the ship scan: not captured. No record lists the packages of each floor or audit run with timings.
- The duration of a floor retake on its own, and of the builder's in-pane test runs (other than its lock timeouts): not captured.
- Go `test -json` elapsed times exist only for the 5 failed ships that kept `ship-repocontract-scan.log` (2675, 2700, 2710, 2716, 2721). I did not parse them (one is 433 MB).

## Q3. Waste in failed cycles, and repeated rounds of cycles that shipped

### Takeaway
Cycles that did not ship took 30.92 h (28.7% of 107.76 h). Most of it was 3 audit-fail-defer cycles (17.62 h) and 3 failed-ship cycles (10.27 h). In the 16 shipped cycles (76.88 h), only 19.76 h (18.3% of the wave) was the first pass. 56.40 h (52.3%) were repeated rounds: failed ship attempts 19.55 h, extra build spans 18.91 h, extra audit spans 10.65 h, in-span build retries 7.15 h and extra tdd 0.14 h.

### Cited Findings
- Final verdicts in 2687–2721: 16 PASS, 12 FAIL, 6 SKIPPED_UNKNOWN. With the 5 of 6 resumed cycles that shipped, this gives "wave 194 ended: 21 of 40 cycles shipped". — [.evolve/signals.ndjson line 16302](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson); [waves/wave-194.json](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/waves/wave-194.json)
- Lane time by class (from `cycle.sealed` / ORCHESTRATOR_CYCLE_FAILED fields): — [runs/cycle-N/signals.ndjson cycle.sealed](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
  - audit-fail-defer: 2703, 2705 (code-audit-fail) and 2717 (intent-malformed); 17.62 h (16.4%); 3 + 3 + 2 audit FAIL rounds; 2717 alone is 538 min (410 min build, 4 build calls, floors 35/105/69/45 min).
  - failed-ship: 2710, 2716, 2721; 10.27 h (9.5%). 2710 had 248 ship min (AUDIT_BINDING_HEAD_MOVED, then CAPACITY, then REPO_CONTRACT_GATE RED). 2721 had 3 REPO_CONTRACT_GATE RED scans. 2716 had 7 rebase-needed and reaudit loops.
  - failed-build: 2691, 2718; 1.53 h (build handoff floor rejects: ACS RED; changed functions below 100% coverage).
  - failed-tdd: 2700, 2711, 2719; 1.27 h. 2700 reached ship and then failed on "refresh Build explanation after tdd".
  - triage-empty (2692): 0.03 h. SKIPPED_UNKNOWN (2689, 2693, 2704, 2712, 2713, 2715): 0.20 h.
- Audit rounds in wave 194: 60 audits, of which 26 PASS (7.97 h), 17 FAIL (9.24 h) and 17 WARN (2.98 h). Repair granted 14 times and declined 3 times. CYCLE_SPEND_LIMIT (shadow, would stop) fired 11 times (max_llm_minutes up to 188.9 of 90; max_audit_rounds 3 of 2). — [phase.outcome codes in runs/cycle-N/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Shipped-cycle split. "First pass" means the first span of each phase, up to the second LLM call of the first build span, plus the final PASS ship span. "Repeats" are everything else. First 19.76 h; in-span build retries 7.15 h; extra build spans 18.91 h (14 spans); extra audit spans 10.65 h (20); failed ship spans 19.55 h (22); extra tdd 0.14 h. — [derived from spans + llm-calls](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- By attempt, across all 34 cycles: build model time was 8.02 h on first calls and 18.37 h on later calls; floors 6.58 / 20.04 h; audit model 1.24 / 2.73 h; audit tier 4.73 / 11.43 h; ship 3.15 h landing spans and 25.98 h failed spans. Rounds 2..n add up to 78.55 h (72.9% of lane time). — [same derivation](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- The 6 resumed cycles added 16.63 h of lane time in wave 194, all of it rework after a main-red park: ship 11.46 h, plus re-audits and rebuilds. — [spans of 2668/2674/2675/2676/2677/2683 after 2026-11-28T15:06:48Z](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)

### Inferences
- If every change converged on its first round, and the pipeline dropped no admitted work, the lane time of the 16 ships would be about 19.8 h instead of 107.8 h, a 5.5x gain. Repeats and non-shipping cycles are therefore the largest single lever. A further about 2x must come from a cheaper first pass.
- Per shipped cycle: 107.76 h / 16 = 6.7 lane-h. With the resumed cycles: 124.4 h / 21 = 5.9 lane-h. The first pass costs about 1.24 lane-h per ship.

### Gaps
- Why each audit failed (finding class per FAIL round) was not tallied. Only the cycle-level defer category was read.
- For SKIPPED_UNKNOWN cycles the skip reason was not read (they cost only 0.20 h).

## Q4. LLM (model) time per phase, the longest model spans, and the critical path

### Takeaway
Model time was 35.5 h of the 107.76 h (33%). Build calls were 26.39 h (74% of all model time); audit 3.97 h; tdd 2.79 h; router 1.27 h (173 calls, in the gaps between phases); scout plus triage 0.65 h. At least 7.25 h of build "model" time was the agent waiting at the host verification lock inside its pane. The real inference share is therefore at most about 26%. 18 build calls of more than 30 min took 12.38 h, and most were repeat attempts.

### Cited Findings
- Model hours (calls) by phase in 2687–2721: build 26.39 (77), audit 3.98 (60), tdd 2.80 (46), scout 0.36 (34), triage 0.29 (34), debugger 0.09, retro 0.09 (4), behavior-baseline 0.08, behavior-compare 0.06, and under 0.03 for each other phase; ship 0. Router: 173 calls, 1.27 h. — [runs/cycle-N/llm-calls.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/); [evolve wave latency --wave 194](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve)
- All calls: 447 calls, 35.9 h. claude-tmux had 414 calls / 29.21 h, agy-tmux 30 / 6.67 h and agy-claude-tmux 3 / 0.02 h. — [llm-calls.ndjson cli field](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Longest single calls (all build, model tier "balanced"): 2707 attempt 5, 98.9 min; 2717 att 2, 59.8; 2709 att 7, 49.2; 2709 att 9, 44.8; 2709 att 6, 43.7; 2717 att 3, 42.1; 2688 att 1 (agy), 37.2; 2688 att 3 (agy), 36.8; 2709 att 1, 36.0; 2702 att 1, 35.1; 2695 att 1 (agy), 34.8; 2707 att 7, 33.7; 2721 att 1, 32.9; 2709 att 5, 32.4; 2706 att 1, 32.2. 18 calls exceeded 30 min (12.38 h). — [llm-calls.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Model minutes per cycle (build / audit / tdd / other incl. router): 2707: 242/11/5/7 of a 1,149-min lane; 2709: 295/41/11/7 of 1,063; 2717: 157/19/25/6 of 538; 2688: 130/26/6/10 of 499; 2695: 121/11/6/9 of 350; 2705: 90/9/13/7; 2702: 67/2/3/3; 2703: 66/8/14/6; 2706: 58/4/8/3; 2708: 50/6/4/3; 2720: 48/20/2/5; 2710: 41/30/12/6; 2718: 37/0/3/2; 2721: 34/25/5/5; 2690: 27/3/4/4; 2691: 25/0/9/2; 2700: 25/2/4/3; 2714: 15/5/7/8; 2697: 13/1/2/3; 2698: 10/1/1/3; 2687: 9/2/3/3; 2694: 8/3/5/5; 2696: 7/2/4/3; 2699: 7/1/2/3; 2716: 6/10/2/5; skipped and TDD-failed cycles 0–8 min. — [derived from llm-calls](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- In-pane lock waits: 29 distinct `verify-single-flight-unavailable` events (each one is a 15-min wait with no turn) fell inside build LLM calls, in 10 cycles. 5 were in first build calls and 24 in repeat calls. Only timeouts are recorded; shorter in-pane waits are not. — [runs/cycle-N/abnormal-events.jsonl](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/); [cycle-2702 abnormal events at 01:33:41 inside the 01:03–01:38 build call](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2702/abnormal-events.jsonl)
- The wave ran from 2026-11-28T15:06:48Z to 2026-11-29T22:18:25Z (31.2 h wall). From 17:22 to 22:18 on 11-29, only 1–2 lanes were live (2.79 h at 2 lanes, 2.14 h at 1 lane). Those were 2707 (landed 20:09) and 2709 (landed 22:18). — [.evolve/signals.ndjson lines 15123, 16302; LOOP_ORCH live samples](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson); [waves/wave-194.json ended_at](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/waves/wave-194.json)

### Inferences
- Within a lane, the phases run one after another, so all model time is on that lane's critical path. Build model time dominates it (74% of model time). The cross-lane bottleneck (the serialized ship window) has 0 model time, so a faster model would not help it.
- The wave's own critical path is the tail lanes 2707 and 2709. Their repeat build calls (2707 attempts 5 and 7; 2709 attempts 5–9), the re-audits after them and the ship-window churn kept the wave open about 5 h at low occupancy. Model time that falls in repeat rounds (18.4 h build, 2.7 h audit) therefore sits on the wave's critical path.
- Of the 26.39 h of build "model" time, at least 7.25 h are lock waits inside the pane. These belong to the host-contention bucket, not to inference.

### Gaps
- Pure inference time (token generation) versus the agent's in-pane tool and test execution: not captured. llm-calls.ndjson records only the wall-clock window of each call. The pane transcripts (`*-final-pane.txt`) were not parsed.
- The latency tool's `families` block prints the same numbers for `--wave 193` and `--wave 194`, so it does not seem to be scoped to the wave. I did not use it.

## Q5. Idle and queue time (host lock, admission, quota pauses, gaps between phases)

### Takeaway
Waiting inside lane time adds up to at least 27.7 h: ship-window queue 11.90 h, orchestrator-side host verification lock 8.57 h, and lock timeouts inside build panes ≥7.25 h. Gaps between phases (router calls) add 1.21 h. Outside lane time, the pool left 30.67 slot-hours unused (19.7% of capacity), mainly in a boundary drain and in the wave tail. There were no quota pauses. In wave 193, 45.95 h of its 108.2 lane-hours were main-red parks.

### Cited Findings
- Orchestrator-side HOST_VERIFY_LOCK_WAIT in 2687–2721: 168 waits, 8.57 h. build-floor: 96 acquired (2.98 h) and 12 that hit the 15-min bound and ran unserialized (3.00 h). acs-suite: 59 acquired (2.34 h) and 1 unserialized (0.25 h). Longest acquired wait 14.3 min. The latency tool attributes 5.98 h to build and 2.59 h to audit. — [runs/cycle-N/signals.ndjson code HOST_VERIFY_LOCK_WAIT](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/); [evolve wave latency --wave 194 lock_wait](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve)
- In-pane lock timeouts: 44 verify-single-flight-unavailable events in the cycle abnormal-events files. 30 (29 distinct) fell inside build LLM calls and 14 outside, which matches the 13 unserialized signals. The loop log has 928 "single-flight: waiting" progress lines. — [runs/cycle-N/abnormal-events.jsonl](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/); [loop.log](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/logs/20261128T145433Z/loop.log)
- Ship-window queue: 11.90 h in 2687–2721 and 4.32 h in the resumed cycles (Q1 method). The lease is broken only at the 60-min hard cap (4 breaks in wave 194). — [shipwindow/heartbeat.go:13](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/shipwindow/heartbeat.go)
- Gaps between phase spans: 1.21 h (gap_share 1.1%). This matches the router's 173 LLM calls (1.27 h), which run between phases. — [evolve wave latency --wave 194 phases.gap](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve); [llm-calls.ndjson phase=router](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Slots: capacity 155.97 slot-h, used 125.29 slot-h, average live 4.02 of 5, utilization 80.3%. From the LOOP_ORCH samples: unused 30.67 slot-h, 5 lanes live for 19.64 h, 4 for 2.01 h, 3 for 2.00 h, 2 for 3.33 h, 1 for 3.60 h. — [evolve wave latency --wave 194 slots](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve); [.evolve/signals.ndjson LOOP_ORCH_* fields.live/target](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)
- Boundary drain: LOOP_ORCH_POOL_UNDERFILLED went from 4/5 at 2026-11-28T22:03 to 0/5 at 2026-11-29T00:54:39. LOOP_ESCALATION_BOUNDARY fired at 00:54:42, and new cycles 2702–2706 started at 00:58. Tail: 2 lanes from 17:22 and 1 lane from 20:09 until 22:18. — [.evolve/signals.ndjson line 15606 and LOOP_ORCH_POOL_* lines](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)
- Admission: 18 LOOP_ORCH_ADMISSION_OPTIMISTIC, 5 OPTIMISTIC_ADMISSION_FAILED, 5 ADMISSION_FILE_GRAIN, 18 LANE_STALLED, 10 POOL_IDLE, 13 POOL_RESUPPLIED in the wave window. Their durations are not signalled. — [.evolve/signals.ndjson 2026-11-28T15:06:48Z..2026-11-29T22:18:25Z](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)
- Quota: 0 ORCHESTRATOR_QUOTA_PAUSED in 2664–2728. 9 BRIDGE_EXIT_QUOTA_WALL relaunches in wave 194, in pairs about 40 s apart (for example 2709 at 15:59:10 and 15:59:48). One usage query ruled out quota (claude week window 61% used). — [runs/cycle-2709/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2709/signals.ndjson); [runs/cycle-2702/signals.ndjson seq 73](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/cycle-2702/signals.ndjson)
- Pane stalls: 17 LIVENESS_PHASE_STALLED (no new transcript for 10 min), all in build; 6 LIVENESS_PANE_STAGNANT. — [runs/cycle-N/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Main-red stop in wave 194: main was red from 2026-11-29T13:48:09Z to 15:55:10Z (escalated past its 2-h bound, then released). For lanes it ran only in shadow ("GATE_REPO_MAIN_RED_STOP_WOULD_REFUSE"). — [.evolve/signals.ndjson GATE_REPO_MAIN_RED_STOP_ESCALATED/RELEASED](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)
- Wave 193 (cycles 2666–2685, 20 cycles): lane 108.23 h, of which gap 45.95 h. The gap equals the main-red parks of the 6 cycles that were later resumed (park to resume: 2668 10.40 h, 2674 9.02, 2675 8.82, 2676 6.66, 2677 7.82, 2683 2.75; sum 45.47 h), after LOOP_HALT main_ci_red_halt at 2026-11-28T12:22:13Z. The phase spans of wave 193 total 62.31 h, and 16.63 h of them ran inside wave 194. Wave 193's own spans: 45.68 h (build 25.01, ship 11.44 with 9.49 in 16 failed attempts, audit 6.88). — [evolve wave latency --wave 193 --json](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve); [.evolve/signals.ndjson lines 15079, 15122-15280](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson); [GATE_REPO_MAIN_RED_PARKED in runs/cycle-26xx/signals.ndjson](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- A standing latency alarm already exists: "host gate share 46.5% (lock wait 4.5%), above the ceiling of 25.0%" for waves 173–192. — [.evolve/signals.ndjson line 15112](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)

### Inferences
- The host lock, the ship window and the 15-min lock bound together form a contention spiral. A lane that times out at the lock runs unserialized, which slows every other test on the host and lengthens the floors and scans that hold the ship window.
- In wave 193, the "lane time" mostly measures parking, not work. Any per-wave target must exclude parks, or it will look 1.7x worse than the work.

### Gaps
- No per-run lockwait.jsonl exists in these run folders. The task named it as optional; none was found.
- Admission queue time per item (time from inbox ready to lane launch): not captured.
- The idle slot-hours are not split by cause (boundary drain, supply short, tail). Only the timeline was read.

## Q6. Cost buckets: lane-hours, share of 107.76 h, and the avoidable part

### Takeaway
About 73% of wave 194 lane time is rounds 2..n of the same change, and 29% is cycles that never shipped (the two views overlap). Host test runs plus the waits around them (floor, audit tier, ship scan, re-check, queue) are about 71 h, while LLM inference is at most about 28 h. The largest avoidable items: repeat floors (20 h), repeat build calls (18.4 h), the ship-window queue (11.9 h), repeat audit tiers (11.4 h), ship re-checks (8.0 h) and lock waits (8.6 h orchestrator-side plus ≥7.25 h in the pane, partly inside the items above).

### Cited Findings
Mutually exclusive buckets (sum 107.76 h). Sources: [evolve wave latency --wave 194 --json](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve) and the derivations in Q1–Q5.

| rank | bucket | lane-h | share | first attempt / repeats | best estimate avoidable |
|---|---|---|---|---|---|
| 1 | Build floor host time (77 runs; incl. 5.98 h lock wait, about 2.6 h timed-out repo-contract packs, 15 retakes) | 26.62 | 24.7% | 6.58 / 20.04 | about 21 h: the 20.0 h of repeats, plus lock wait and the pack timeouts in first floors |
| 2 | Build LLM calls ("model"; incl. ≥7.25 h in-pane lock timeouts) | 26.39 | 24.5% | 8.02 / 18.37 | about 19.6 h: the 18.4 h of repeat calls, plus the 1.25 h of in-pane lock timeouts in first calls |
| 3 | Audit tier host time (60 runs; incl. 2.59 h lock wait) | 16.15 | 15.0% | 4.73 / 11.43 | about 12 h: the repeats, plus lock wait in first audits |
| 4 | Ship-window queue wait | 11.90 | 11.0% | 0 / 11.90 | about 11.9 h (≈100%; it arises only on failed attempts) |
| 5 | Ship repo-contract scans (33) | 8.25 | 7.7% | 4.26 / 4.00 | about 4–6 h: the repeat scans, plus part of the first scans if the cache or a scoped set worked (0 of 4,052 results skipped today) |
| 6 | Ship rebase + composed-tree re-check (13 gate sets) | 8.03 | 7.5% | 0 / 8.03 | about 8 h (each is followed by a scan of the same tree) |
| 7 | Audit LLM calls | 3.97 | 3.7% | 1.24 / 2.73 | about 2.7 h |
| 8 | TDD phase (model 2.79 h; 39 spans / 46 calls for 34 cycles) | 2.99 | 2.8% | ~2.8 / ~0.2 | about 0.5 h |
| 9 | Inter-phase gaps (router: 173 calls, 1.27 h) | 1.21 | 1.1% | n/a | small; part of it could overlap with phase work (not measured) |
| 10 | Ship push / land / backoff (other) | 0.97 | 0.9% | 0.18 / 0.80 | about 0.8 h |
| 11 | Scout + triage | 0.85 | 0.8% | 0.85 / 0 | about 0 |
| 12 | Optional phases (retro, debugger, behavior-*, spec-verify, fault-localization, bug-reproduction, test-amplification) | 0.42 | 0.4% | n/a | not assessed |
| | Total | 107.76 | 100% | | about 81–84 h (75–78%) if every change converged in one round and the ship path were a single verified merge |

Cross-cutting view (the same 107.76 h). — [derived, Q3](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)

| view | lane-h | share |
|---|---|---|
| Cycles that did not ship (18 of 34) | 30.92 | 28.7% |
| — audit-fail-defer (2703, 2705, 2717) | 17.62 | 16.4% |
| — failed-ship (2710, 2716, 2721) | 10.27 | 9.5% |
| — failed-build / failed-tdd / triage-empty / skipped | 3.03 | 2.8% |
| Repeated rounds in shipped cycles | 56.40 | 52.3% |
| First pass of shipped cycles | 19.76 | 18.3% |
| Router gaps in shipped cycles | ~0.72 | 0.7% |

Not in the 107.76 h, but relevant to throughput:
- Resumed-cycle rework inside wave 194: +16.63 h (ship 11.46 h, of which 10.10 h failed). — [Q1, Q3](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)
- Unused lane capacity: 30.67 slot-h (19.7%). — [Q5](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/signals.ndjson)
- Wave 193 main-red parks: 45.95 h of gap. — [Q5](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/bin/evolve)

### Inferences
- A 10x gain (about 0.67 lane-h per ship, against 6.7 now) needs two things together. (1) Remove almost all rounds 2..n and non-shipping work. That is about 88 h of 107.8 and gives 5.5x alone. Its main levers: a merge queue in place of the rebase / re-check / scan loop in a 60-min serialized window; making the build converge before the floor; and dropping the audit re-runs that follow only a main move. (2) Halve the first pass (about 1.24 lane-h per ship). Its main levers: verify each tree once with a working result cache (today 97.8% uncacheable), end the 15-min lock-wait spiral, and keep in-pane test runs out of the builder's model time.
- Which is larger: host time (test runs plus waits) is at least 2.5x the inference time. A faster model alone would not give 10x.
- "Avoidable" numbers are best estimates. They assume that a round avoided removes all of its time, and they do not model any added cost of the replacement design.

### Gaps
- The in-pane lock waits (≥7.25 h) overlap the build-model bucket and partly the repeat-call estimate. The split above counts the 24 repeat-call timeouts inside the 18.4 h, not on top of it.
- The share of first-pass floor and audit time that a result cache could remove is not captured (no per-package timing).
- Scratch derivations, for re-runs: `spans.ndjson`, `shipfull.ndjson`, `cyclecalls.ndjson`, `testruns.json` and `carry_events.tsv` in /private/tmp/claude-501/-Users-danleemh-ai-claude-evolve-loop/f0748469-0221-4c12-b329-91782f1f5e57/scratchpad/ (temporary). The jq filters there are `spans.jq`, `ship.jq` and `calls.jq`.
