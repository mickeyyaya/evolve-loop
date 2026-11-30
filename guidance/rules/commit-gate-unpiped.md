---
id: commit-gate-unpiped
statement: "Run the commit gate and each verdict verb with no pipe, and chain the commit with && only. Read all output and the exit code."
layer: L2
order: 1
audience: [console]
triggers:
  actions: ["evolve commit-gate run", "evolve ship"]
enforced_by: []
source: "memory feedback_gate_exit_code_through_pipe, feedback_never_tail_a_verdict_verb and feedback_gate_and_commit_chained"
status: active
added: 2026-11-29
evidence: "on 2026-10-16 the gate printed REJECTED, tail exited 0 and the commit ran; on 2026-11-05 tail -1 hid a refusal and a false bug was filed"
---
Why: A pipeline returns the exit status of its last stage. A gate in front of tail, head or grep protects nothing.

How: Send the output to a log file and print the exit code on its own line. Commit in a separate call, after you see exit code 0 and PASS. Trim the output only after the first full read.

Chain: Join the gate and the commit with &&, never with a semicolon. On 2026-10-09 a semicolon let a commit land after the gate refused it. A semicolon also let a force push run after ship refused (2026-10-01).
