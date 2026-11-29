# Cycle 2675 Dossier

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
**Final verdict:** FAIL
**Run ID:** 01M8G7CRCN26FHBB0AZ91VMVE4
**Committed:** `pipeline-blockers-r4-failure-events-feed-the-count`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 40s |  |
| triage | plan | PASS | 35s |  |
| tdd | plan | PASS | 2m24s |  |
| build | build | PASS | 10m46s |  |
| audit | evaluate | WARN | 2m12s |  |
| build | build | PASS | 3m23s |  |
| audit | evaluate | WARN | 1m59s |  |
| ship | control | FAIL | 0s |  |
| audit | evaluate | WARN | 1m47s |  |
| ship | control | FAIL |  |  |
| audit | evaluate | FAIL | 2m6s |  |
| tdd | plan | PASS | 2m4s |  |
| build | build | PASS | 20m39s |  |
| audit | evaluate | PASS | 4m13s |  |
| ship | control | FAIL | 0s |  |
| ship | control | FAIL |  |  |
| audit | evaluate | PASS | 3m54s |  |
| ship | control | FAIL | 0s |  |
| retro | control | PASS | 1m49s |  |

## Timing

**Total:** 58m31s across 19 phases (0 retried) · **Longest:** build 20m39s

| Archetype | Wall-clock |
|-----------|------------|
| build | 34m48s |
| control | 1m50s |
| evaluate | 16m10s |
| plan | 5m42s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `ship|unknown|64ed90dec2ed` · **Class:** unknown

- phase ship: ship: native: [GIT_FLEET_REBASE_NEEDED/transient @atomic-ship] ship: fleet ff-merge cycle-cd3ae73e-2675 into main diverged (a peer cycle moved main mid-pipeline); rebase + re-verify the me


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2675

