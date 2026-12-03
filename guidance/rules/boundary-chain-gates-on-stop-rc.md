---
id: boundary-chain-gates-on-stop-rc
statement: "A boundary chain goes on only when evolve wave stop exits 0. Check the exit code of each later step too."
layer: L1
order: 7
audience: [console]
triggers:
  actions: ["evolve wave stop"]
enforced_by: []
source: "memory feedback_boundary_chain_gates_on_stop_rc"
status: active
added: 2026-11-29
evidence: "on 2026-11-14 a chain waited only for the rc line, but the stop had timed out with rc 1 and three cycles were still live"
---
Why: A timeout means cycles are live. A merge and a relaunch then run in the middle of a wave.
How: Write evolve wave stop --wait D; rc=$?, and exit when rc is not 0. Do the same after the batch and the release.
