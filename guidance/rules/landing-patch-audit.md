---
id: landing-patch-audit
statement: "After a landing by git apply --3way, compare per-file numstat with the lane and place each changelog entry at the top."
layer: L2
order: 9
audience: [console]
triggers:
  actions: ["git apply --3way"]
enforced_by: []
source: "memory feedback_landing_patch_audit"
status: active
added: 2026-11-29
evidence: "on 2026-10-06 three landings by git apply --3way put changelog entries below the train entries or kept an old paragraph, with no conflict reported"
---
Why: A 3-way apply puts a hunk where its context matches. When the base moved, a hunk can apply cleanly in the wrong place.
How: Compare numstat of each file with the lane. Check the top of each changelog and each moved paragraph.
