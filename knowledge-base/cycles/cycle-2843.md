# Cycle 2843 Dossier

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
**Run ID:** 01M98P3NEBCHEGGHFMDWH4A2MV
**Committed:** `code-index-backends-g4-default-route-gotypes`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 45s |  |
| triage | plan | PASS | 33s |  |
| tdd | plan | PASS | 36s |  |
| build | build | PASS | 14m36s |  |
| audit | evaluate | FAIL | 3m34s |  |
| tdd | plan | PASS | 1m52s |  |
| build | build | PASS | 11m15s |  |
| audit | evaluate | FAIL | 1m26s |  |
| tdd | plan | PASS | 1m21s |  |
| build | build | PASS | 19m10s |  |
| audit | evaluate | FAIL | 1m32s |  |
| retro | control | PASS | 4m20s |  |

## Timing

**Total:** 1h0m59s across 12 phases (0 retried) · **Longest:** build 19m10s

| Archetype | Wall-clock |
|-----------|------------|
| build | 45m0s |
| control | 4m20s |
| evaluate | 6m32s |
| plan | 5m7s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `audit|gate-block|c269781be5dc` · **Class:** gate-block

- EGPS: red_count=1 [acsnames/TestPredicateNamesResolveToTests] (cycle ships only when red_count==0)
- acs-durable (-tags acs) FAILED 6 check(s) — CI acs-durable gate would FAIL (flag-registry / flag-ceiling / skills-drift). Offenders: --- FAIL: TestPredicateNamesResolveToTests (2.62s); acsnames_test


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2843

