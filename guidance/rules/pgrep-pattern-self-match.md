---
id: pgrep-pattern-self-match
statement: "Target a process by its exact binary argv. Never match a pattern that your own chain command line contains."
layer: L1
order: 3
audience: [console]
triggers:
  actions: ["pgrep -f"]
enforced_by: []
source: "memory feedback_merge_only_all_green_and_loop_pid and feedback_pgrep_wait_self_match_deadlock"
status: active
added: 2026-11-29
evidence: "on 2026-09-28 a SIGINT went to an unrelated shell found by pgrep -f; on 2026-11-23 two chains waited on each other for 2h40m"
---
Why: pgrep -f matches the full command line, including the parent shells of waiting chains. Two such chains wait on each other for ever.
How: Run the gates in one chain, one after the other. When a wait is needed, wait on the host load.
