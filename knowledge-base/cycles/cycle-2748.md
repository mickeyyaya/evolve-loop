# Cycle 2748 Dossier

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
**Final verdict:** FAIL
**Run ID:** 01M8WNW5A66S5YMY3VF2T48XS0
**Committed:** `marketplace-poll-claims-a-refresh-that-production-never-runs`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 51s |  |
| triage | plan | PASS | 1m4s |  |
| tdd | plan | PASS | 2m27s |  |
| build | build | PASS | 30m43s |  |
| audit | evaluate | PASS | 2m9s |  |
| ship | control | FAIL | 50m14s |  |
| build | build | PASS | 4m23s |  |
| audit | evaluate | PASS | 1m53s |  |
| ship | control | FAIL | 9m38s |  |
| ship | control | FAIL | 10m44s |  |
| retro | control | PASS | 5m48s |  |

## Timing

**Total:** 1h59m54s across 11 phases (0 retried) · **Longest:** ship 50m14s

| Archetype | Wall-clock |
|-----------|------------|
| build | 35m6s |
| control | 1h16m24s |
| evaluate | 4m2s |
| plan | 4m23s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `ship|unknown|fe016463fefd` · **Class:** unknown

- phase ship: ship: native: [GIT_STAGE_FAILED/transient @atomic-ship] ship: git add failed (rc=128): <nil>: add -u: fatal: Unable to create '/Users/danleemh/ai/claude/evolve-loop/.repo.git/worktrees/cyc


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2748

