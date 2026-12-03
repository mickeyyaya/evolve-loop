---
id: resume-all-paused-concurrently
statement: "Resume all paused cycles at once through the wave lanes, with cycle resume --all and wave next. Never resume one at a time."
layer: L1
order: 9
audience: [console]
triggers:
  actions: ["evolve cycle resume", "evolve wave next"]
enforced_by: []
source: "memory feedback_resume_all_paused_concurrently"
status: active
added: 2026-11-29
evidence: "on 2026-11-03 four quota-paused cycles were resumed one at a time and the operator asked for concurrent resume"
---
Why: A sequential chain wastes the fleet width. An unknown reset time makes lanes refuse a resume and start fresh cycles.
How: Run evolve cycle resume --all, then evolve wave next, so that the lanes adopt the paused cycles.
