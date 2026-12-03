---
id: boundary-never-blocks-the-wave
statement: "When main is green at the boundary, start the next wave at once. Batch only a few ready PRs and defer the rest."
layer: L1
order: 5
audience: [console]
triggers:
  actions: ["evolve wave next"]
enforced_by: []
source: "memory feedback_boundary_never_blocks_the_wave"
status: active
added: 2026-11-29
evidence: "on 2026-11-15 wave 174 waited two days behind long-tail cycles and a 15-PR batch while main was green and lanes sat idle"
---
Why: A long batch idles every lane. Each sub-batch waits about 50 minutes for CI.
How: Land the main-green fix first, then a few ready PRs. Defer ejected PRs and fix-ups to the next boundary. A known blocker overrides this rule (see brake-on-consistent-failure).
