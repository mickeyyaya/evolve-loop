---
id: reset-sha-after-rebase-ship
statement: "After a rebase, rebuild the binary and run evolve reset-sha before you ship again in the same worktree."
layer: L2
order: 7
audience: [console]
triggers:
  actions: ["evolve ship"]
  failures: ["SELF_SHA_TAMPERED"]
enforced_by: []
source: "memory feedback_reship_after_rebase_resets_sha"
status: active
added: 2026-11-29
evidence: "on 2026-10-01 ship refused with SELF_SHA_TAMPERED in three worktrees, and a chained force push closed PRs 758, 759 and 760 as empty"
---
Why: The state file pins the expected ship hash of the earlier build. Ship refuses a binary that differs from the pin.
How: Run make -C go build, then reset-sha with the project root, then ship. Never chain a force push after ship with a semicolon.
