---
id: no-pr-merges-mid-wave
statement: "Merge PRs and write tracked files into the main tree only at a wave boundary. When green PRs wait and the pool is idle, brake."
layer: L1
order: 1
audience: [console]
triggers:
  actions: ["gh pr merge", "evolve integration batch", "evolve wave next"]
enforced_by: []
source: "memory feedback_no_pr_merges_mid_wave and feedback_boundary_only_main_tree_writes"
status: active
added: 2026-11-29
evidence: "on 2026-09-14 a docs merge stranded lane 1678 with SHIP_GIT_PUSH_REJECTED; on 2026-11-07 a batch started before wave next failed cycle 2195 at ship"
---
Why: A mid-wave merge moves origin/main. A lane ship that is rejected has no auto-rebase, so the lane strands until a boundary. A new tracked file in the main tree can look like a phase leak to the tree-diff guard.
How: Finish each batch before wave next, whatever the diff size. Recover a stranded lane at the boundary with evolve sync-main and evolve ship --push-only.
