---
id: merge-only-all-green-checks
statement: "Merge a PR yourself at the boundary, and only when every check has the result pass. Not pending is not green."
layer: L1
order: 2
audience: [console]
triggers:
  actions: ["gh pr merge"]
enforced_by: []
source: "memory feedback_merge_only_all_green_and_loop_pid and feedback_merge_yourself"
status: active
added: 2026-11-29
evidence: "on 2026-09-28 a merge script took a PR with a red acs-durable check and main went red until the next PR; on 2026-10-12 the operator said the console must merge itself"
---
Why: Data-only PRs still run the durable regressions. The console owns its merges and never hands one back to the operator.
How: Gate each merge on every bucket of gh pr checks being pass. Before you land inbox or doc text, check it for legacy tokens.
