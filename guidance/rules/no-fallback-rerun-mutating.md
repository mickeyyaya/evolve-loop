---
id: no-fallback-rerun-mutating
statement: "Never put a state-changing command on both sides of ||. A parse failure of the first side runs the command a second time."
layer: L2
order: 3
audience: [all]
triggers:
  actions: ["evolve wave next", "evolve inbox add"]
enforced_by: []
source: "memory feedback_no_fallback_rerun_of_mutating_command"
status: active
added: 2026-11-29
evidence: "on 2026-10-27 a jq fallback ran evolve wave next twice for wave 142; on 2026-11-22 the same shape ran evolve inbox add twice"
---
Why: A fallback after a pipe to jq runs when jq fails to parse, not when the command fails.
How: Run the command once and save its output to a file. Then parse the file with as many tries as you need.
