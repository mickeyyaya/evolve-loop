---
score_cap:
  - criterion: "Protect keeps the cursor segment and every later one, and a group uses its oldest PEL cursor"
    max_if_missing: 3
    evidence: "cd go && go test -count=1 -run '^(TestPlan_ProtectKeepsTheCursorSegmentAndEveryLaterOne|TestPlan_ProtectUsesTheOldestPELCursorOfAGroup|TestPlan_NeverDeletesTheTailSegment)$' ./internal/gc"
  - criterion: "a corrupt cursor or PEL file keeps the whole channel and warns"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestPlan_ProtectKeepsTheWholeChannelAndWarnsWhenACursorFileIsCorrupt|TestPlan_ProtectKeepsTheWholeChannelAndWarnsWhenAPELFileIsCorrupt)$' ./internal/gc"
  - criterion: "the evolve gc plan reaches Protect through its production caller"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestPlanRunDirGC_KeepsTheSegmentsThatAnEventSubscriptionStillNeeds$' ./cmd/evolve"
  - criterion: "the events config and the channel catalog tests keep passing"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestEventsConfig_CompiledDefaultsMatchTheChannelTable|TestEventsConfig_AnUnknownKeyFails|TestEventsConfig_ARouteMustParse)$' ./internal/policy && go test -count=1 -run '^TestLogCatalog_HasOneCategoryForEachChannel$' ./internal/gcpolicy"
---

# Eval: Event channels E7, Protect keeps the cursor segments

> Pins the retention hook of docs/architecture/event-channels.md section 12 for cycle 2823. The loader of `policy.json` (`EventsConfig`) and the channel categories were already landed by PR 967. The open gap was `Protect`: gc deleted a segment that a subscription still had to read. The plan docs/plans/event-notification-protocol-2026-10.md E7 and E8 give the rule.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| cursor-pin | Protect keeps the cursor segment and later ones, with the oldest PEL cursor of a group | 3/10 | `go test -run TestPlan_Protect... ./internal/gc` |
| fail-safe | a corrupt cursor or PEL file keeps the channel and warns | 6/10 | `go test -run TestPlan_ProtectKeepsTheWholeChannel... ./internal/gc` |
| wiring | the production gc plan reaches Protect | 4/10 | `go test -run TestPlanRunDirGC_KeepsTheSegments... ./cmd/evolve` |
| preservation | the events config and catalog tests stay green | 6/10 | `go test -run TestEventsConfig_... ./internal/policy` |
