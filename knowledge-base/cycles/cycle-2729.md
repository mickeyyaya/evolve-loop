# Cycle 2729 Dossier

**Goal:** Wave 195.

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

Wave 194 facts (run 20261128T145433Z): 21 of 40 cycles shipped.
- 20 older cycles are not shown.
- Cycle 2702: final verdict PASS. It shipped.
- Cycle 2703: final verdict FAIL. Last phase: retro. It did not ship.
- Cycle 2704: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2705: final verdict FAIL. Last phase: retro. It did not ship.
- Cycle 2706: final verdict PASS. It shipped.
- Cycle 2707: final verdict PASS. It shipped.
- Cycle 2708: final verdict PASS. It shipped.
- Cycle 2709: final verdict PASS. It shipped.
- Cycle 2710: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…orOneHome_EqualOldAndNewValuesAreNotAConflict — pushing would red main; land the green fix or use an explicit t.Skip for an intentionally red-first reproducer. Last phase: aborted. It did not ship.
- Cycle 2711: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…nly greps source text proves nothing about behaviour; rewrite it to run the code before build dispatch. BLOCKING at enforce: 1 of the 1 finding(s), listed first. Last phase: aborted. It did not ship.
- Cycle 2712: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2713: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2714: final verdict PASS. It shipped.
- Cycle 2715: final verdict SKIPPED_UNKNOWN. Termination: triage-empty-commitment. Last phase: triage. It did not ship.
- Cycle 2716: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…tomic-ship] ship: fleet ff-merge cycle-cd3ae73e-2716 into main diverged (a peer cycle moved main mid-pipeline); rebase + re-verify the merged tree, then re-ship. Last phase: aborted. It did not ship.
- Cycle 2717: final verdict FAIL. Last phase: retro. It did not ship.
- Cycle 2718: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…rmtest tests ./internal/term but .cover-split has no `./internal/term/termtest ./internal/term` line --- FAIL: TestEverySplitTestPackageHasItsCoverEntry (1.31s). Last phase: aborted. It did not ship.
- Cycle 2719: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…nly greps source text proves nothing about behaviour; rewrite it to run the code before build dispatch. BLOCKING at enforce: 1 of the 1 finding(s), listed first. Last phase: aborted. It did not ship.
- Cycle 2720: final verdict PASS. It shipped.
- Cycle 2721: final verdict FAIL. Termination: cycle aborted in phase retro (abnormal-exit epilogue) cause=…a/evolve-loop/go/test/fixtures [build failed] — pushing would red main; land the green fix or use an explicit t.Skip for an intentionally red-first reproducer. Last phase: aborted. It did not ship.
- Pull requests merged at this boundary: none.

Focus items for wave 195: cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout, fleet-width-increase-needs-a-capacity-check, incident-retro-i15-one-redaction-rule, cmd-evolve-tests-never-reap-host-tmux-sockets, wave-checkin-abnormal-step-counts-only-events-of-the-wave. These items take the first lanes; other items fill each free lane.

Earlier waves:
- Wave 191 (run 20261126T214239Z): 3 of 3 cycles shipped.
- Wave 192 (run 20261127T055022Z): 5 of 5 cycles shipped.
- Wave 193 (run 20261128T010655Z): 10 of 20 cycles shipped.
**Final verdict:** FAIL
**Run ID:** 01M8N3DBWE6NFDZZ71C7HGRZ4A
**Committed:** `latency-wave-breach-from-wave-167`

## Phases

| Phase | Archetype | Verdict | Duration | Key Findings |
|-------|-----------|---------|----------|--------------|
| scout | plan | PASS | 36s |  |
| triage | plan | PASS | 31s |  |
| tdd | plan | PASS | 6m55s |  |
| build | build | PASS | 7m2s |  |
| audit | evaluate | WARN | 2m40s |  |
| ship | control | FAIL | 2h33m14s |  |
| ship | control | FAIL | 22m24s |  |
| ship | control | FAIL | 20m7s |  |
| build | build | PASS | 8m8s |  |
| audit | evaluate | WARN | 2m8s |  |
| ship | control | FAIL | 12m19s |  |
| ship | control | FAIL |  |  |
| retro | control | PASS | 2m56s |  |

## Timing

**Total:** 3h59m0s across 13 phases (0 retried) · **Longest:** ship 2h33m14s

| Archetype | Wall-clock |
|-----------|------------|
| build | 15m10s |
| control | 3h31m0s |
| evaluate | 4m49s |
| plan | 8m2s |

## Defects

- **audit-fail** (HIGH): cycle did not pass audit; see audit-report.md + acs-verdict.json — fix: address the audit findings recorded for this cycle


## Failure

**Fingerprint:** `ship|gate-block|10c25820ff6c` · **Class:** gate-block

- phase ship: ship repo-contract gate: [REPO_CONTRACT_GATE/precondition @atomic-ship] repo-contract fixed scanner pack (phasespec, profiles, phasecoherence, routingtest, rawgitratchet, sizeratchet, test


## Carryover

- **address-audit-findings** (high): resolve the audit findings that failed cycle 2729

