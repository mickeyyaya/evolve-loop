# Cycle 2674 Dossier

**Goal:** Wave 193.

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

Wave 192 facts (run 20261127T055022Z): 5 of 5 cycles shipped.
- Cycle 2660: final verdict PASS. It shipped.
- Cycle 2661: final verdict PASS. It shipped.
- Cycle 2662: final verdict PASS. It shipped.
- Cycle 2663: final verdict PASS. It shipped.
- Cycle 2664: final verdict PASS. It shipped.
- Pull requests merged at this boundary: none.

Focus items for wave 193: persona-diet-c1-debugger-reasoning-field, queue-authority-b1-breaker-charges-prebuild-failures, dashboard-queue-counts-delivered-items, split-cmd-evolve-gccmd, code-index-second-independent-truth-set. These items take the first lanes; other items fill each free lane.

Operator notes for wave 193:
- Boundary 192: batch landed 1850-1853 1855-1858 1860; #1862 ejected for rebuild (stale baseline rows after K4).

Earlier waves:
- Wave 189 (run 20261125T020616Z): 15 of 20 cycles shipped.
- Wave 190 (run 20261126T115446Z): 2 of 4 cycles shipped.
- Wave 191 (run 20261126T214239Z): 3 of 3 cycles shipped.
**Final verdict:** PASS
**Run ID:** 01M8G5M6E1S2VZFX4ZFNB7ZSW6
**Commit:** d9e11a5ff3e8a71d3d61d070f29f79b8022f8731
**Committed:** `persona-diet-c3-agents-md-size-for-agy`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 34s |  |
| triage | plan | PASS | 31s |  |
| tdd | plan | PASS | 3m37s |  |
| build | build | PASS | 20m33s |  |
| audit | evaluate | PASS | 2m22s |  |
| ship | control | FAIL | 42m0s |  |
| ship | control | FAIL | 12m20s |  |
| audit | evaluate | PASS | 1m34s |  |
| ship | control | FAIL | 0s |  |
| build | build | PASS | 3m36s |  |
| audit | evaluate | PASS | 2m0s |  |
| ship | control | FAIL | 0s |  |
| ship | control | PASS | 10m37s |  |

## Timing

**Total:** 1h39m44s across 13 phases (0 retried) · **Longest:** ship 42m0s

| Archetype | Wall-clock |
|-----------|------------|
| build | 24m9s |
| control | 1h4m58s |
| evaluate | 5m56s |
| plan | 4m42s |
