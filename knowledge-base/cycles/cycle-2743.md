# Cycle 2743 Dossier

**Goal:** Wave 196.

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

Wave 195 facts (run 20261129T232209Z): 13 of 19 cycles shipped.
- Cycle 2723: final verdict PASS. It shipped.
- Cycle 2724: final verdict PASS. It shipped.
- Cycle 2725: final verdict PASS. It shipped.
- Cycle 2726: final verdict PASS. It shipped.
- Cycle 2727: final verdict PASS. It shipped.
- Cycle 2728: final verdict PASS. It shipped.
- Cycle 2729: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…n_AFencedVerdictOnlyReportEmitsOneParseDefect — pushing would red main; land the green fix or use an explicit t.Skip for an intentionally red-first reproducer. Last phase: aborted. It did not ship.
- Cycle 2730: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=phase audit: worktree-leak recovery failed (main tree left unsafe for review and audit). Last phase: aborted. It did not ship.
- Cycle 2731: final verdict PASS. It shipped.
- Cycle 2732: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…cycle-N/ [inbox-mover] claimed: 2026-11-02T00-00-00Z-item-a.json → processing/cycle-N/ FAIL FAIL github.com/mickeyyaya/evolve-loop/go/cmd/evolve 399.089s FAIL. Last phase: aborted. It did not ship.
- Cycle 2733: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2734: final verdict PASS. It shipped.
- Cycle 2735: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…— a lane builder can never change them, so the predicate is unsatisfiable (cycle-N); give each such AC the console-followup disposition and drop its predicate. Last phase: aborted. It did not ship.
- Cycle 2736: no final verdict. Last phase: build. It did not ship.
- Cycle 2737: final verdict PASS. It shipped.
- Cycle 2738: final verdict PASS. It shipped.
- Cycle 2739: final verdict PASS. It shipped.
- Cycle 2740: final verdict PASS. It shipped.
- Cycle 2741: final verdict PASS. It shipped.
- Pull requests merged at this boundary: none.

Operator notes for wave 196:
- first lane wave at the local main source after slice S3f; stage shadow (default); rollback: fleet.integration.stage=enforce in the plane policy; the S1 plane key removed (operator 2026-12-03), the hub declaration gives local

Earlier waves:
- Wave 192 (run 20261127T055022Z): 5 of 5 cycles shipped.
- Wave 193 (run 20261128T010655Z): 10 of 20 cycles shipped.
- Wave 194 (run 20261128T145433Z): 21 of 40 cycles shipped.
**Final verdict:** PASS
**Run ID:** 01M8WMK6Y7YWPFPXTWCF4CVSPD
**Commit:** d27b15aec4c9906782915eaaaafbce4978908389
**Committed:** `integration-withdraw-a-superseded-record`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 46s |  |
| triage | plan | PASS | 49s |  |
| tdd | plan | PASS | 1m51s |  |
| build | build | PASS | 28m46s |  |
| audit | evaluate | WARN | 1m35s |  |
| build | build | PASS | 34m58s |  |
| audit | evaluate | WARN | 1m58s |  |
| ship | control | FAIL | 0s |  |
| build | build | PASS | 41m51s |  |
| audit | evaluate | WARN | 1m21s |  |
| ship | control | FAIL | 0s |  |
| ship | control | PASS | 19m48s |  |
| memo | control | PASS | 25s |  |

## Timing

**Total:** 2h14m10s across 13 phases (0 retried) · **Longest:** build 41m51s

| Archetype | Wall-clock |
|-----------|------------|
| build | 1h45m36s |
| control | 20m14s |
| evaluate | 4m54s |
| plan | 3m26s |
