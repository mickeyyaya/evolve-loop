---
id: batch-needs-green-main
statement: "Start an integration batch only when required CI at the base of main is complete and green. Watch the integration CI runs."
layer: L1
order: 6
audience: [console]
triggers:
  actions: ["evolve integration batch"]
enforced_by: []
source: "memory feedback_batch_needs_green_complete_main"
status: active
added: 2026-11-29
evidence: "on 2026-11-16 a 13-PR batch started one minute after main CI began; main went red on a flake, and one PR landed after 6 CI runs in 3h16m"
---
Why: The train does not compare a red batch with main. Each bisect step costs about 50 minutes, and the verb prints nothing per step.
How: Run gh run list for main and require completed and success at the sha of origin/main. Wait or fix main when it is not.
