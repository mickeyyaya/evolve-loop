---
id: inbox-handling-at-boundary
statement: "Publish console inbox adds in an inbox PR at each boundary. Never git restore an inbox item that a processing claim holds."
layer: L1
order: 12
audience: [console]
triggers:
  actions: ["evolve inbox add", "git restore"]
  failures: ["triage-empty-commitment-claimable-work"]
enforced_by: []
source: "memory feedback_publish_console_inbox_adds and feedback_inbox_restore_creates_duplicate_claim"
status: active
added: 2026-11-29
evidence: "on 2026-10-27 25 console items sat untracked for a day; on 2026-10-08 a restore made a duplicate and cycle 1838 sealed FAIL"
---
Why: An inbox add from the console is an untracked file that never reaches main. A restore of a claimed item makes a second copy that fails triage.
How: At each boundary, publish the adds and keep the consumed copy of main. Before a restore, list processing/*/ for the item.
