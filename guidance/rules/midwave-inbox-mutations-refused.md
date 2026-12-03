---
id: midwave-inbox-mutations-refused
statement: "While a lane is live, inbox edit, route and withdraw are refused, not queued. Only inbox add takes effect mid-wave."
layer: L1
order: 11
audience: [console]
triggers:
  actions: ["evolve inbox route-console", "evolve inbox edit", "evolve inbox withdraw"]
enforced_by: []
source: "memory feedback_midwave_inbox_mutations_refused"
status: active
added: 2026-11-29
evidence: "on 2026-11-15 the shadow line about the enforce stage was read as queued; items K5 and K3 were never applied and the no-work count reached 3 of 4"
---
Why: The line that says the enforce stage writes the queue only describes a later stage. Nothing is queued.
How: Run the mutation at a wave boundary. Read the first line of the output, not the last.
