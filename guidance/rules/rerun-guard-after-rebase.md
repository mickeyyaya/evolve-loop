---
id: rerun-guard-after-rebase
statement: "After a rebase, rerun each whole-package guard test that the change adds, before you push."
layer: L2
order: 8
audience: [console]
triggers:
  actions: ["git rebase"]
enforced_by: []
source: "memory feedback_rerun_guard_after_rebase"
status: active
added: 2026-11-29
evidence: "PR 870 went red in CI on 32 unclassified tests that landed on main after the lane base, while the floor had run before the rebase"
---
Why: Tests that landed on main after the base are unclassified. A guard that lists every test then fails in CI.
How: Rebase, run the guard test of the package, then push.
