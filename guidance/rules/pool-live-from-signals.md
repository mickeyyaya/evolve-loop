---
id: pool-live-from-signals
statement: "Count the live lanes from the last LOOP_ORCH signal, not from wave status. When live is under the minimum and the pool is idle, brake."
layer: L1
order: 4
audience: [console]
triggers:
  actions: ["evolve wave status", "evolve wave watch"]
enforced_by: []
source: "memory feedback_pool_live_from_signals_not_status"
status: active
added: 2026-11-29
evidence: "on 2026-10-19 wave 130 ran 1 of 4 lanes for about 3 hours while wave status showed width 3 of 4"
---
Why: Wave status can count lanes that the deadline killed. A rolling pool never ends while one lane lives, so a watch for the wave end stays silent.
How: At each progress report, read fields.live of the last LOOP_ORCH signal in signals.ndjson. Engage loop-stop when live is under fleet.min_lanes with POOL_IDLE.
