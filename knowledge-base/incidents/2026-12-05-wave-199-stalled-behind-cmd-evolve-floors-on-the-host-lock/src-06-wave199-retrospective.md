# Wave 199 running retrospective (10 lanes)
Run 20261205T045136Z, loop pid 92978, first cycle 2793 (cycles 2793-2802), main 48d25934ed, launched about 04:52Z. Notes: wave199-10x-notes.md; evidence: wave199/rNN/.

## Prediction (copied from the brief, recorded before launch)
H lowers the re-check duration under load and S2 lowers the idle slot-hours; together X rises above the wave-198 0.911 but stays below the ship-window ceiling of about 1.81. Pass test: X above 0.911 AND idle slot-hours share below 59.7%. Say at the end which parts held, with evidence.
Baseline (wave 198 final): X 0.911 (14 of 18, 15.36 h); window wait share 25.28%; all-class lock wait share 11.08%; idle slot-hours 91.57 of 153.27 (59.7%); 14 holds over 60 s, median 30.5 min; recovery re-check 22.7 min quiet vs 36.7-45.3 min under load.

## Timeline
- 05:06Z reading 01 (t0): loop live, pid 92978 alive, pool_live 10 of 10, 10 cycles all in scout, 0 shipped (wave199/r01/status.json).

- 05:27Z reading 02: load 26-30, disk 63 GiB (30.6 GiB/h), 3 lanes in cmd/evolve floors, cycle 2795 aborted (cause open), lock_wait_gate_ms 0 (wave199/r02/).
- 05:42Z: 4 HOST_VERIFY_LOCK_LONG_WAIT (15 min) behind build-floor holders 2793 and 2798; queue 8-10; 05:46:29Z DEGRADED w199-lockwaits-on (wave199/r03/lwl.json).
- 05:46Z reading 03: lock waits 7744.2 s total (seat 3512.9, gate 2340.2, before-close 1891.1); disk 59 GiB; load 17.6 / 28.3 / 30.6.
- 06:07Z reading 04: load 4.8, disk 56 GiB; lock waits 11745.8 s (gate 3956.5 s); waits stay 13-20 min after the burst (the reading-03 hypothesis refuted); queue 11; no ship-window activity, 0 ships after about 62 min.
- 06:27Z reading 05: lock waits 21728.4 s (gate 8203.6 s); HELD table: busy 3511.5 s (gate 1074.8, seat 1978.8, before-close 457.9); switch rule (a) 69.4% met, (b) 13.0% known (not met, lower bound); holder cpu/held median 1.35 vs share 5; 11 of 26 holds silent; 0 ships at 82 min; disk 53 GiB; load 23.1.
- 06:35Z: cycle 2794 audit PASS, ship dispatched; a 13 min+ ship repo-contract scan (cmd/evolve go test) runs before any ship-window request; ship-window queue empty. 06:48Z reading 06: lock waits 33267.5 s (gate 16530.3 s), HELD busy 4551.8 s: (a) 55.0%, (b) 10.1% known; silent 13 of 34; disk 50 GiB.
- 06:52:14Z watcher BRAKE w199-checkin-A2-BRAKE (age 2h, 0 of 11 shipped, 10 live, STALL). About 06:53Z the console ran the SOP BRAKE procedure: loop-stop engaged (rc 0, nothing killed), evidence in wave199/brake-0652/, blocker filed 2026-12-05T06-54-09Z-wave-199-stalls-with-ten-lanes-serialized-on-the-host-verification-lock (console-manual). Wave 199 DRAINS: the 10 running cycles finish, no new cycle launches (console report, not measured by the monitor).
- 07:00:50Z first ship: cycle 2794 landed 85926b317c; ship scan about 25.6 min outside the window, window hold about 6 s, no re-check. 07:06Z reading 07: CORRECTION (see What went wrong); 1 of 11 shipped; X about 0.48 ships/h provisional.

## What went well
- (none yet)

## What went wrong
- WRONG IN READINGS 05-06 (monitor error, corrected at reading 07): the silent-hold counts (42%, 38%) and "before-close holds never emit HELD" are WRONG. Reason: I counted outcome=abandoned (never held) and outcome=unserialized (no lock) WAIT events as holds. Truth: 28 acquired, 23 HELD, 5 without (in-flight and retakes). The G2 unit started on that premise was stopped.
- DOMINANT CAUSE (MEASURED, found by the console, numbers confirmed at r07): FLOOR SCOPE. Cover floors with ./cmd/evolve: 7 = 4493 s, mean 642 s; without: 4 = 84 s, mean 21 s. S2 let five cmd/evolve items run at once where wave 198 admitted one at a time behind the whole-package cell; light floors queued 10-40 min behind heavy holds. The reading-03 start-burst hypothesis was refuted at reading 04; the real cause is the scope of the floor.
- Disk loss 30.6 GiB/h, 2.4x wave 197 (HYPOTHESIS: temp output of concurrent floors; see notes reading 02).
- Cycle 2795 aborted: TDD rejected AC 4 because it needs the protected go/internal/treeidentity/classify.go (console fact; decision retry-with-fix). MEASURED: the item is still `ready` in the inbox at 05:46Z, not re-taken. ROOT CAUSE: the console routed a drafted item to the lanes without checking each AC's code surface against the protected list.
- MEASURED (r04): the lock queue is not only a start burst: 4 new waits of 13.3-20.1 min and 12 LONG_WAIT lines between 05:47 and 06:07, queue up to 11, while host load fell to 4.8 (idle CPU, serial lock). ROOT CAUSE (HYPOTHESIS): every floor takes a 5-token claim whatever the queue length; this is what C must change.
- Host lock burst: 13 waits, 7744.2 s, queue 10 by 05:46Z.
- Load 26-30 at 10 lanes with 3 concurrent cmd/evolve floors (MEASURED: ps-top.txt).

## Alerts and brakes
- 06:52:14Z BRAKE w199-checkin-A2-BRAKE: age 2h, 0 of 11 shipped, 10 live, STALL. Monitor label: a real STALL by the A2 rule (0 ships at 2 h), root cause MEASURED in readings 03-06: ten lanes serialized on the host verification lock (waits 33267.5 s at reading 06, gate 49.7%), not a dead lane. Action: loop-stop (rc 0), evidence saved, blocker filed, drain.
- 05:46:29Z DEGRADED w199-lockwaits-on: 4 LONG_WAIT events. MEASURED cause: serial host lock turns of the build floors in an 8-lane start burst (r03/waits.tsv). Action: none (a wave-start burst; watch the next reading).
- 05:06:00Z wave-health-watch start (readings/wave-health-alerts.log). No wave-199 alert yet. Last BRAKE (w198-loop-not-live 01:32:51Z) was the expected wave-198 close.

## Console actions
- 06:53Z SOP BRAKE procedure: loop-stop engaged (rc 0, no wait, nothing killed); evidence to readings/wave199/brake-0652/; blocker filed 2026-12-05T06-54-09Z-wave-199-stalls-with-ten-lanes-serialized-on-the-host-verification-lock (console-manual); wave 199 drains.
- In progress: G2 (every acquired host-lock claim emits HELD, unit cl/10x-g2-held-coverage) and the wave-200 lever (C or F-a1) chosen on data at the 200 boundary.
- Wave-end reading owes: switch-rule inputs, X from the drained cycles, every ship-window hold, H's re-check numbers.
- (none recorded by the monitor yet)

## Lessons and items to file
- Count holds from outcome=acquired, never from all WAIT events (abandoned and unserialized are not holds).
- Name hold durations by floor scope (with or without ./cmd/evolve), not only by caller class.
- The reading-06 lesson line about before-close HELD is WRONG (see What went wrong); disregard it.
- (r06) before-close holds never emit HOST_VERIFY_LOCK_HELD (1 of 8 has one; the other 7 ended with no event) and retake claims have no caller class: MEASURED silent share 13 of 34 (38%) is not shrinking. The switch rule (b) cannot be settled until they emit; the known lower bound is 10.1%.
- SWITCH-RULE DATA (r05): holds are not CPU-bound (14 of 15 holds under 2.1 CPUs against a share of 5), which weakens C; seat + before-close is 69.4% of the busy span; repeat claims are at least 13.0%. 11 of 26 holds emit no HELD event (before-close claims mostly): candidate NEW item: emit HOST_VERIFY_LOCK_HELD for every hold.
- ROUTING LESSON (2795): before routing a drafted item to lanes, check every acceptance criterion's code surface against the protected list; an AC that needs a protected file aborts the cycle at TDD (cost: one lane cycle). Candidate NEW item: an admission or inbox-add check that refuses a lane route when an AC names a protected path.
- 10 lanes still burst the host lock at the start (8 floors queued within 10 min).

## Action items (NEW vs COVERED)
| Item | Status | Evidence |
|---|---|---|
| (none yet) | | |
Drafts: readings/wave199-inbox-drafts.jsonl (no "route" key).

## Open decisions for the operator
- C landing at 200 (what wave 199 says C must beat); cycle spend limit (shadow, 90 LLM min); lane count for wave 200; T2a (shadow, 0 of 70 decisions so far).
