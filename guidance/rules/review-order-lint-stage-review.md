---
id: review-order-lint-stage-review
statement: "Order the console ship: edit, lint, stage every new file, run the floor, run the review seats, run the gate, then ship."
layer: L2
order: 6
audience: [console]
triggers:
  actions: ["evolve agent run", "evolve commit-gate run"]
enforced_by: []
source: "memory feedback_lint_before_review, feedback_stage_new_files_before_review and feedback_stage_before_local_floor"
status: active
added: 2026-11-29
evidence: "PR 1532 ran three docs-review rounds before git add and the gate refused all three; on 2026-11-03 H9 needed two extra four-seat passes after a stray go build and an errcheck"
---
Why: A review run binds to the hash of git diff HEAD. That diff omits untracked files, so a review of unstaged new files binds to another tree. Every edit after the seats voids them.

How: Run golangci-lint, gofmt -l and the ratchets first. Check that git status shows no go/evolve. Stage with git add before the seats and the floor, because tracked-file ratchets ignore untracked files. Stage again after each fix.
