---
id: linear-prs-for-the-train
statement: "Never merge main into a console PR branch. Rebuild a conflicting PR as a new branch from origin/main."
layer: L1
order: 10
audience: [console]
triggers:
  actions: ["evolve integration record-pr"]
enforced_by: []
source: "memory feedback_train_needs_linear_prs"
status: active
added: 2026-11-29
evidence: "on 2026-11-11 record-pr refused PR 1390 after main was merged into it, and about an hour was lost"
---
Why: The integration train composes only linear PRs. A merge commit in the head is refused.
How: Make a worktree with a new branch at origin/main. Restore the old tree into it. Review the whole diff with seats bound to that worktree.
