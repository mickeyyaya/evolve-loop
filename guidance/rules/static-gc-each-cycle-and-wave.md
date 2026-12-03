---
id: static-gc-each-cycle-and-wave
statement: "Run the static gc flow at each cycle and again at wave completion. It cleans cache, temp files, merged branches and worktrees."
layer: L1
order: 14
audience: [console]
triggers:
  failures: ["disk guard pause"]
enforced_by: []
source: "memory feedback_static_gc_flow_cycle_and_wave; operator 2026-11-22"
status: active
added: 2026-11-29
evidence: "during wave 186 free disk fell to 5 GiB of 460 and the disk guard paused cycle starts 20 times"
---
Why: The Go cache held 44 GB while gc counted 20.9 GB. Gc ran only at boundaries, and nothing removed merged branches or dev worktrees.
How: Follow the plan cycle-recycle-and-gc-check-2026-11. Check df first when a failure looks strange.
