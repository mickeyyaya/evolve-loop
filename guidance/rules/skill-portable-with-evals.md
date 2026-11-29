---
id: skill-portable-with-evals
statement: "Each skill of this project runs unchanged on every LLM CLI, takes its scope as parameters, and carries its eval set and its verification section."
layer: L0
order: 24
audience: [all]
enforced_by: []
source: "operator request 2026-11-30; docs/architecture/adr/0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md; docs/conventions/skill-portability-and-evals.md"
status: active
added: 2026-11-30
evidence: "On origin/main 0dfd8180b, 0 of 37 skills have an eval set, and 3 have a verification or eval section. The routing table selects a family for each phase, so a skill that runs on one CLI only breaks the phases on the other families"
---
Why: A skill that runs on one CLI only fails when the routing table selects another family. A skill without an eval set has no measure, so its deliverables can get worse with no signal.

Each agent must obey this rule when it writes or changes a skill.

ADR-0174 is the one home of these rules (its decision 19). Obey its decisions by number:

- **Portable:** decisions 1 to 4, 17 and 18.
- **General:** decisions 5 and 6.
- **Measured:** decisions 8 to 13 and 16.
- **Written to the docs policy:** decision 7.
- **Enforced:** decisions 14 and 15. The checklist of each decision is in `docs/conventions/skill-portability-and-evals.md`.
