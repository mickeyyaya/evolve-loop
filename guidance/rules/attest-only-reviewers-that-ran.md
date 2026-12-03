---
id: attest-only-reviewers-that-ran
statement: "Attest only the reviewers that ran. A lane cannot start sub-agents, so it stages and does not commit; the console runs the reviews."
layer: L2
order: 4
audience: [console]
triggers:
  actions: ["evolve commit-gate run"]
enforced_by: []
source: "memory feedback_attest_only_reviewers_that_ran"
status: active
added: 2026-11-29
evidence: "on 2026-10-12 the console told lane A to commit with a reviewer list that never ran; LQ-12 had the same fault on 2026-10-09"
---
Why: The attestation is integrity evidence. A false reviewer list makes the gate a formality.
How: A fix brief to a lane says stage, do not commit. The console runs the real reviews on the delta, then the gate.
