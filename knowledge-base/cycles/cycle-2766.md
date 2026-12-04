# Cycle 2766 Dossier

**Goal:** Wave 197.

Work the highest-weight lane-eligible inbox items from start to end: claim, tdd, build, audit and ship. Keep full phase integrity.

Every cycle must:
- commit to a claimed inbox item (an empty top_n must not run the spine);
- bind its audit to the changes tree that it ships;
- disposition its own defect ledger and the inherited ids;
- record a terminal outcome on every exit;
- never change a protected control-plane file with a tool;
- leave no stale worktree.

Routing:
- An item whose declared fix surface is a protected file is console work. A pipeline-integrity item that the operator did not route to the lanes is also console work.
- An item that has `route: lane` is lane work. ADR-0099 document deliverables are lane work.
- A card on a protected surface is a route, not a verdict. The cycle ends as planned no-work, and the item goes to the console.

Craft:
- New and changed code has no comments. Names, types and tests give the intent.
- Write each new document and each new log text in ASD-STE100.
- A git-backed test fixture uses internal/gittest. It never uses a raw `git init`.
- A lane never changes go/internal/sizeratchet/offenders.json or the deadline of a gate.

Evidence:
- To know what a cycle did, read the cycle state and the signals (`evolve wave status`). Do not read the text log.

The measure of this wave is the number of shipped cycles. Keep each cycle shipping.

Wave 196 facts (run 20261203T000849Z): 17 of 20 cycles shipped.
- Cycle 2743: final verdict PASS. It shipped.
- Cycle 2744: final verdict PASS. It shipped.
- Cycle 2745: final verdict PASS. It shipped.
- Cycle 2746: final verdict PASS. It shipped.
- Cycle 2747: final verdict PASS. It shipped.
- Cycle 2748: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…oop/.repo.git/worktrees/cycle-cd3ae73e-2748/index.lock': File exists.  Another git process seems to be running in this repository, or the lock file may be stale. Last phase: aborted. It did not ship.
- Cycle 2749: final verdict PASS. It shipped.
- Cycle 2750: final verdict PASS. It shipped.
- Cycle 2751: final verdict PASS. It shipped.
- Cycle 2752: final verdict PASS. It shipped.
- Cycle 2753: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…cycle-N/ [inbox-mover] claimed: 2026-11-02T00-00-00Z-item-a.json → processing/cycle-N/ FAIL FAIL github.com/mickeyyaya/evolve-loop/go/cmd/evolve 394.031s FAIL. Last phase: aborted. It did not ship.
- Cycle 2754: final verdict PASS. It shipped.
- Cycle 2755: final verdict PASS. It shipped.
- Cycle 2756: final verdict PASS. It shipped.
- Cycle 2757: final verdict PASS. It shipped.
- Cycle 2758: final verdict PASS. It shipped.
- Cycle 2759: final verdict PASS. It shipped.
- Cycle 2760: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2761: final verdict PASS. It shipped.
- Cycle 2762: final verdict PASS. It shipped.
- Pull requests merged at this boundary: none.

Earlier waves:
- Wave 193 (run 20261128T010655Z): 10 of 20 cycles shipped.
- Wave 194 (run 20261128T145433Z): 21 of 40 cycles shipped.
- Wave 195 (run 20261129T232209Z): 13 of 19 cycles shipped.
**Final verdict:** PASS
**Run ID:** 01M8Z43PQMSJEWVKS1G7KVNCBE
**Commit:** 7642378b6262a5bded5460813d5d4a6d0ff479e4
**Committed:** `killed-pack-leaves-a-stale-index-lock-that-fails-ship`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 52s |  |
| triage | plan | PASS | 44s |  |
| tdd | plan | PASS | 3m39s |  |
| build | build | PASS | 16m1s |  |
| audit | evaluate | WARN | 16m31s |  |
| build | build | PASS | 23m19s |  |
| audit | evaluate | WARN | 1m29s |  |
| ship | control | FAIL | 0s |  |
| ship | control | PASS | 17m33s |  |

## Timing

**Total:** 1h20m9s across 9 phases (0 retried) · **Longest:** build 23m19s

| Archetype | Wall-clock |
|-----------|------------|
| build | 39m20s |
| control | 17m33s |
| evaluate | 18m0s |
| plan | 5m16s |
