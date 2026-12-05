# Cycle 2803 Dossier

**Goal:** Wave 199.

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

Wave 198 facts (run 20261204T095427Z): 14 of 18 cycles shipped.
- Cycle 2774: final verdict PASS. It shipped.
- Cycle 2775: final verdict PASS. It shipped.
- Cycle 2776: final verdict PASS. It shipped.
- Cycle 2777: final verdict PASS. It shipped.
- Cycle 2778: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2779: final verdict PASS. It shipped.
- Cycle 2780: final verdict PASS. It shipped.
- Cycle 2781: final verdict PASS. It shipped.
- Cycle 2782: final verdict PASS. It shipped.
- Cycle 2783: final verdict PASS. It shipped.
- Cycle 2784: final verdict FAIL. Last phase: debugger. It did not ship.
- Cycle 2785: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=refresh Build explanation after tdd: host explanation snapshot does not match the active cycle/run contract. Last phase: aborted. It did not ship.
- Cycle 2786: final verdict PASS. It shipped.
- Cycle 2787: final verdict PASS. It shipped.
- Cycle 2788: final verdict PASS. It shipped.
- Cycle 2789: final verdict PASS. It shipped.
- Cycle 2790: final verdict PASS. It shipped.
- Cycle 2791: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…: the rule no-emit-site no longer holds         boundary.ratchet_merge.stage: the rule would-field-missing no longer holds --- FAIL: TestRegistryRatchet (3.36s). Last phase: aborted. It did not ship.
- Pull requests merged at this boundary: none.

Earlier waves:
- Wave 195 (run 20261129T232209Z): 13 of 19 cycles shipped.
- Wave 196 (run 20261203T000849Z): 17 of 20 cycles shipped.
- Wave 197 (run 20261203T232248Z): 9 of 9 cycles shipped.
**Final verdict:** FAIL
**Run ID:** 01M92AB6V9R47YXK3M61YWMWHV
**Committed:** `a-toolchain-change-in-the-middle-of-a-wave-is-detected-and-pinned-or-the-gate-refuses-to-start`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 41s |  |
| triage | plan | PASS | 38s |  |
| tdd | plan | PASS | 7m29s |  |
| build | build | FAIL | 27m49s |  |
| retro | control | PASS | 1m33s |  |

## Timing

**Total:** 38m11s across 5 phases (0 retried) · **Longest:** build 27m49s

| Archetype | Wall-clock |
|-----------|------------|
| build | 27m49s |
| control | 1m33s |
| plan | 8m48s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `build|gate-block|173eb966fb4d` · **Class:** gate-block

- review gate: phase "build" deliverable rejected after 2 correction(s): build handoff floor: 4 deterministic check failure(s) — fix these exactly before handoff: the tests of the changed packages fai


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2803

