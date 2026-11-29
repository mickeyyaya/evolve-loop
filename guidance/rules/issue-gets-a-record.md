---
id: issue-gets-a-record
statement: "Record each issue, alert or mistake through issue-record. Capture its evidence by code before the fix, and cite that evidence for each fact."
layer: L0
order: 23
audience: [all]
triggers:
  failures: [test-failure, ci-red, gate-refusal, warn-signal, incident-signal, selfheal-incident, wrong-claim, revert, operator-correction]
enforced_by: []
source: "operator requests 2026-11-16 and 2026-11-30; docs/plans/issue-record-skill-2026-11.md; docs/architecture/adr/0175-every-issue-goes-through-one-deterministic-evidence-process-and-its-record-matches-the-true-history.md"
status: active
added: 2026-11-16
evidence: "docs/incidents/2026-11-16-tests-leak-evolve-ledgers-under-go.md: a WARN signal cost cycle 2419 about 3 hours, and no procedure recorded it. Wave 194 (2026-11-29): a record shipped with times marked about and no evidence bundle, and the evidence store dropped copies that it reported as kept"
---
Why: A lesson that is not written is lost. A record that is written from memory drifts from what happened, and no command can check it.

Each agent must obey this rule. It applies to each phase and to each family.

ADR-0175 is the one home of this procedure. Obey its decisions by number:

- **Capture first:** decisions 2 and 3.
- **Cite each fact:** decisions 4 and 5.
- **Keep the failed tries:** decision 6.
- **Prove the cause:** decisions 7 to 10.
- **Start a wave retrospective through `issue-retro`:** decisions 11 to 15, the four triggers.
- **Restart after a brake:** decisions 16 to 19, the three conditions.
