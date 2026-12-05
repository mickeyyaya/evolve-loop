# Cycle 2789 Dossier

**Goal:** Wave 198.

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

Wave 197 facts (run 20261203T232248Z): 9 of 9 cycles shipped.
- Cycle 2764: final verdict PASS. It shipped.
- Cycle 2765: final verdict PASS. It shipped.
- Cycle 2766: final verdict PASS. It shipped.
- Cycle 2767: final verdict PASS. It shipped.
- Cycle 2768: final verdict PASS. It shipped.
- Cycle 2769: final verdict PASS. It shipped.
- Cycle 2770: final verdict PASS. It shipped.
- Cycle 2771: final verdict PASS. It shipped.
- Cycle 2772: final verdict PASS. It shipped.
- Pull requests merged at this boundary: none.

Earlier waves:
- Wave 194 (run 20261128T145433Z): 21 of 40 cycles shipped.
- Wave 195 (run 20261129T232209Z): 13 of 19 cycles shipped.
- Wave 196 (run 20261203T000849Z): 17 of 20 cycles shipped.
**Final verdict:** PASS
**Run ID:** 01M90WP45SPF9FTR3YD7F4QF1S
**Commit:** bbcaa471e78a3f23816fbb19f9de7bec72b052db
**Committed:** `throughput-t0-measurement-base`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 46s |  |
| triage | plan | PASS | 52s |  |
| tdd | plan | PASS | 1m27s |  |
| build | build | PASS | 3h30m46s |  |
| audit | evaluate | FAIL | 20m19s |  |
| tdd | plan | PASS | 3m27s |  |
| build | build | PASS | 18m57s |  |
| tdd | plan | PASS | 4m57s |  |
| build | build | PASS | 31m58s |  |
| audit | evaluate | WARN | 3m42s |  |
| ship | control | FAIL | 0s |  |
| ship | control | PASS | 11m1s |  |

## Timing

**Total:** 5h8m13s across 12 phases (0 retried) · **Longest:** build 3h30m46s

| Archetype | Wall-clock |
|-----------|------------|
| build | 4h21m41s |
| control | 11m2s |
| evaluate | 24m1s |
| plan | 11m29s |
