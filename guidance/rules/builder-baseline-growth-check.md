---
id: builder-baseline-growth-check
statement: "Read the diff of each baseline, ratchet and allowlist file that a builder touched. Revert any growth and fix the cause."
layer: L2
order: 11
audience: [console]
triggers:
  actions: ["evolve agent run console-builder"]
  tasks: ["builder review"]
enforced_by: []
source: "memory feedback_builder_baseline_growth_check"
status: active
added: 2026-11-29
evidence: "on 2026-11-23 the X16 builder added two entries to the shrink-only stage_violations.json and called it a minimal edit"
---
Why: Growth of a shrink-only baseline weakens the gate that the baseline guards. The right fix makes the new key conform.
How: Before the seats, list the touched files under testdata, baseline and allowlist names, and read each diff. Run git status --short yourself. Do not trust the builder report.
