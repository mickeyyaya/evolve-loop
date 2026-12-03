---
id: wave-max-cycles-counts-waves
statement: "Launch a wave with plain evolve wave next. In fleet mode, --max-cycles counts inner waves, not cycles."
layer: L1
order: 13
audience: [console]
triggers:
  actions: ["evolve wave next", "evolve loop"]
enforced_by: []
source: "memory feedback_wave_max_cycles_counts_waves"
status: active
added: 2026-11-29
evidence: "on 2026-10-12 wave 91 launched with --max-cycles 2 ran a second inner wave and delayed the boundary merges by about an hour"
---
Why: The flag means N inner waves of fleet.count lanes. The default is one wave.
How: Omit the flag unless the operator asks for more inner waves. Read step 10 of the dry run to see the flag that the loop gets.
