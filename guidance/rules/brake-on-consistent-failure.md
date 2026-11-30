---
id: brake-on-consistent-failure
statement: "On a consistent failure or a wave-wide stall, run loop-stop at once and fix the blocker before the next wave."
layer: L1
order: 8
audience: [console]
triggers:
  actions: ["evolve loop-stop", "evolve wave next"]
  failures: ["the same failure fingerprint in 2 cycles", "0 ships with many lanes"]
enforced_by: []
source: "memory feedback_brake_on_consistent_failure; operator 2026-11-21"
status: active
added: 2026-11-29
evidence: "wave 185 ran 5.5 hours at 8 lanes with 0 of 9 shipped; the host verification lock timed out 73 times and no breaker fired"
---
Why: The breakers count only finished outcomes. A stall that finishes nothing is invisible to them.
How: Brake when one abnormal event kind recurs in several lanes. Fix the blocker console-first. The next wave waits until the fix merges. Compare ships with wave age, not only FAIL seals.
