---
id: one-builder-seat-per-worktree
statement: "Never run two console-builder seats in one worktree at once, even with disjoint writable files."
layer: L1
order: 17
audience: [console]
triggers:
  actions: ["evolve agent run console-builder"]
enforced_by: []
source: "memory feedback_one_builder_seat_per_worktree"
status: active
added: 2026-11-29
evidence: "on 2026-11-15 the fence of one seat reverted the reviewed spec patch of another seat in dev/cl-shc"
---
Why: When a seat ends, its fence reverts each change outside its grant, including the work of the other seat.
How: Serialize the seats, or give each seat its own worktree. After a seat ends, read fence-reverted.patch of its run.
