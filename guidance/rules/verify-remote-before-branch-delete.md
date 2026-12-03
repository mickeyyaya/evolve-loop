---
id: verify-remote-before-branch-delete
statement: "Before you delete a branch or worktree, check the remote branch, the open PRs and uncommitted files, not only the local ref."
layer: L1
order: 16
audience: [console]
triggers:
  actions: ["git branch -D", "git worktree remove"]
enforced_by: []
source: "memory feedback_verify_remote_pr_before_branch_delete"
status: active
added: 2026-11-29
evidence: "on 2026-06-24 a cleanup removed a worktree whose branch had open PR 253 from another session, and an uncommitted file was lost"
---
Why: Other sessions create branches and PRs during a task. The local ref can show no PR while a PR is open.
How: Check git status of the worktree and the remote state first. Delete only from an allow-list.
