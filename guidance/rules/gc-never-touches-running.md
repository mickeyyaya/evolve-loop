---
id: gc-never-touches-running
statement: "Gc and the host sentinel recycle only completed or orphaned targets. Spare any target whose liveness you cannot prove."
layer: L1
order: 15
audience: [all]
triggers:
  actions: ["evolve gc"]
enforced_by: []
source: "memory feedback_gc_never_touches_running; operator 2026-11-04"
status: active
added: 2026-11-29
evidence: "operator rule of 2026-11-04, when the host sentinel design moved gc into live waves"
---
Why: A running tmux session or worktree holds live work. Removal cannot be undone.
How: Fail closed on doubt. Give each gc scope a test that a live target survives.
