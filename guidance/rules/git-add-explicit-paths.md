---
id: git-add-explicit-paths
statement: "Stage with explicit paths, never git add -A. Before ship, check that git status shows only your files, because ship stages the whole tree."
layer: L2
order: 5
audience: [all]
triggers:
  actions: ["git add", "evolve ship"]
enforced_by: []
source: "memory feedback_git_add_explicit_paths"
status: active
added: 2026-11-29
evidence: "on 2026-06-02 a git add -A bundled about 10 untracked files into one commit that failed CI, and ship staged unrelated work into a second commit that needed a revert PR"
---
Why: Untracked and unrelated changes ride into the commit. Explicit paths alone do not stop this, because ship stages the whole tree before it commits.

How: Move unrelated work out of the tree before the gate. Check git status --short and git diff --staged --stat. Check that git log origin/main..HEAD lists only your commits.
