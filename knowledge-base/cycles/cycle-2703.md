# Cycle 2703 Dossier

**Goal:** Wave 194.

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

Wave 193 facts (run 20261128T010655Z): 10 of 20 cycles shipped.
- Cycle 2666: final verdict PASS. It shipped.
- Cycle 2667: final verdict PASS. It shipped.
- Cycle 2668: no final verdict. Last phase: ship. It did not ship.
- Cycle 2669: final verdict FAIL. Last phase: debugger. It did not ship.
- Cycle 2670: final verdict PASS. It shipped.
- Cycle 2671: final verdict PASS. It shipped.
- Cycle 2672: final verdict PASS. It shipped.
- Cycle 2673: final verdict PASS. It shipped.
- Cycle 2674: no final verdict. Last phase: ship. It did not ship.
- Cycle 2675: no final verdict. Last phase: ship. It did not ship.
- Cycle 2676: no final verdict. Last phase: ship. It did not ship.
- Cycle 2677: no final verdict. Last phase: ship. It did not ship.
- Cycle 2678: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…ar/folders/11/n1_42bt961s29wjcr9qxj45m0000gn/T/evolve-acs-2678-3940955497/evolve exited 2 FAIL FAIL github.com/mickeyyaya/evolve-loop/go/acs/cycle-N 1.597s FAIL. Last phase: aborted. It did not ship.
- Cycle 2679: final verdict PASS. It shipped.
- Cycle 2680: final verdict PASS. It shipped.
- Cycle 2681: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2682: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…per in another package cannot be imported: write the statements inside the test function and define no helper function, because a renamed helper is still a copy. Last phase: aborted. It did not ship.
- Cycle 2683: no final verdict. Last phase: ship. It did not ship.
- Cycle 2684: final verdict PASS. It shipped.
- Cycle 2685: final verdict PASS. It shipped.
- Pull requests merged at this boundary: none.

Focus items for wave 194: split-cmd-evolve-gccmd, in-wave-brake-trips-on-a-shared-fault, cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout, fleet-width-increase-needs-a-capacity-check. These items take the first lanes; other items fill each free lane.

Earlier waves:
- Wave 190 (run 20261126T115446Z): 2 of 4 cycles shipped.
- Wave 191 (run 20261126T214239Z): 3 of 3 cycles shipped.
- Wave 192 (run 20261127T055022Z): 5 of 5 cycles shipped.
**Final verdict:** FAIL
**Run ID:** 01M8JCX7W727VTP7F4ZFKMVV5T
**Committed:** `resumed-build-reroutes-a-tdd-owned-finding`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 42s |  |
| triage | plan | PASS | 40s |  |
| fault-localization | plan | PASS | 45s |  |
| tdd | plan | PASS | 3m24s |  |
| build | build | PASS | 30m55s |  |
| audit | evaluate | FAIL | 1m58s |  |
| tdd | plan | PASS | 2m57s |  |
| build | build | PASS | 22m57s |  |
| audit | evaluate | FAIL | 4m57s |  |
| tdd | plan | PASS | 2m29s |  |
| build | build | PASS | 10m9s |  |
| audit | evaluate | FAIL | 1m42s |  |
| retro | control | PASS | 1m28s |  |

## Timing

**Total:** 1h25m4s across 13 phases (0 retried) · **Longest:** build 30m55s

| Archetype | Wall-clock |
|-----------|------------|
| build | 1h4m2s |
| control | 1m28s |
| evaluate | 8m37s |
| plan | 10m57s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `audit|verdict-fail|4ef0070ef1c7` · **Class:** verdict-fail

- phase audit verdict FAIL routed to retro (agent-graded; see the audit report artifact) defect=H1 acceptance 1 undelivered: go/internal/core/resume.go:511 returns tddHandback but go/internal/core/resum


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2703

