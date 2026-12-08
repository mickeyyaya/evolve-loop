# Cycle 2824 Dossier

**Goal:** Wave 200.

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

Wave 199 facts (run 20261205T045136Z): 7 of 11 cycles shipped.
- Cycle 2793: final verdict PASS. It shipped.
- Cycle 2794: final verdict PASS. It shipped.
- Cycle 2795: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…— a lane builder can never change them, so the predicate is unsatisfiable (cycle-N); give each such AC the console-followup disposition and drop its predicate. Last phase: aborted. It did not ship.
- Cycle 2796: final verdict PASS. It shipped.
- Cycle 2797: final verdict PASS. It shipped.
- Cycle 2798: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=… an importer can still break it; add it to TreeReadingTests() or put the package in Packages() --- FAIL: TestPackages_HoldEveryTestThatReadsTheWholeTree (3.59s). Last phase: aborted. It did not ship.
- Cycle 2799: final verdict PASS. It shipped.
- Cycle 2800: final verdict PASS. It shipped.
- Cycle 2801: final verdict PASS. It shipped.
- Cycle 2802: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…ow contract and are not in stage_contract_ratchet.json:         boundary.ratchet_merge.stage no-emit-site --- FAIL: TestEverySignalCodeHasNonTestEmitter (0.30s). Last phase: aborted. It did not ship.
- Cycle 2803: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…ecks:         internal/core/toolchain_pin_test.go:123         internal/core/toolchain_pin_test.go:158 --- FAIL: TestNoTestPrintsAWholeProcessEnvironment (4.67s). Last phase: aborted. It did not ship.
- Pull requests merged at this boundary: none.

Operator notes for wave 200:
- wave 200: P0 (cmd/evolve out of fleet.orchestrator.file_cells) is the one measured change; baseline wave 199 light lock wait median 704 s, p90 1443 s, all-class lock wait share 49.65%

Earlier waves:
- Wave 196 (run 20261203T000849Z): 17 of 20 cycles shipped.
- Wave 197 (run 20261203T232248Z): 9 of 9 cycles shipped.
- Wave 198 (run 20261204T095427Z): 14 of 18 cycles shipped.
**Final verdict:** FAIL
**Run ID:** 01M96K3P78Z0591HRJGFEAXGZS
**Committed:** `the-debugger-phase-has-a-deliverable-contract-so-its-gate-does-not-fail-open`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 39s |  |
| triage | plan | PASS | 39s |  |
| tdd | plan | PASS | 36s |  |
| build | build | PASS | 34m55s |  |
| audit | evaluate | PASS | 17m35s |  |
| build | build | PASS | 15m0s |  |
| audit | evaluate | PASS | 1m38s |  |
| ship | control | FAIL | 0s |  |
| audit | evaluate | FAIL | 20m28s |  |
| tdd | plan | PASS | 1m23s |  |
| build | build | PASS | 25m23s |  |
| audit | evaluate | PASS | 7m51s |  |
| ship | control | FAIL | 0s |  |
| audit | evaluate | PASS | 7m34s |  |
| ship | control | FAIL | 0s |  |
| build | build | PASS | 20m9s |  |
| audit | evaluate | PASS | 2m55s |  |
| ship | control | FAIL | 0s |  |
| audit | evaluate | PASS | 15m55s |  |
| ship | control | FAIL |  |  |
| retro | control | PASS | 5m16s |  |

## Timing

**Total:** 2h57m57s across 21 phases (0 retried) · **Longest:** build 34m55s

| Archetype | Wall-clock |
|-----------|------------|
| build | 1h35m27s |
| control | 5m18s |
| evaluate | 1h13m55s |
| plan | 3m17s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `ship|gate-block|1afd94b20e02` · **Class:** gate-block

- phase ship: ship repo-contract gate: [REPO_CONTRACT_GATE/precondition @atomic-ship] repo-contract importer backstop (the packages that import what this ship changes) RED in the lane worktree (github.c


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2824

