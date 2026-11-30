---
id: ci-floor-before-console-ship
statement: "Before a console ship, run the CI checks that the commit gate skips, on the composed tree, and run them before the review seats."
layer: L2
order: 10
audience: [console]
triggers:
  actions: ["evolve ship"]
  tasks: ["console ship"]
enforced_by: []
source: "memory feedback_console_ship_runs_ci_floor, feedback_whole_tree_ratchets_before_ship and feedback_local_floor_includes_integration_tier"
status: active
added: 2026-11-29
evidence: "on 2026-11-24 the wave 188 dry run ejected 22 of 36 console PRs for red CI; on 2026-11-11 three changes passed their own packages and failed whole-tree suites"
---
Why: A PR that is green locally and red in CI cannot land at the boundary. Whole-tree ratchets see only the composed tree.
How: Run make apicover-check, the STE lint as the CI job runs it, the race tests with the integration tag, and each CI tag set. Run the ratchets, the guards and the profile suites of the whole tree. Run the ACS durable suite when acs/ changes.
