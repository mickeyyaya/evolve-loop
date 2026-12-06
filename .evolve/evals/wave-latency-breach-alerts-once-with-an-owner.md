---
score_cap:
  - criterion: "A replay of waves 159 to 183 gives one open alert and one inbox item, not one item for each wave"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestLatencyBreach_AReplayOfWaves159To183GivesOneOpenAlertAndNotAnItemForEachWave$' ./cmd/evolve"
  - criterion: "The alert names the cause fields of the breach and the next action"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestLatencyBreach_TheAlertNamesTheCauseFieldsOfTheBreachAndTheNextAction$' ./cmd/evolve"
  - criterion: "A new breach in an open alert files no item and a rerun changes nothing"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestLatencyBreach_ANewBreachInAnOpenAlertFilesNoItemAndARerunChangesNothing$' ./cmd/evolve"
  - criterion: "A recovery closes the alert and a later run of breaches opens a new one"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestLatencyBreach_ARecoveryClosesTheAlertAndALaterRunOfBreachesOpensANewOne$' ./cmd/evolve"
---

# Eval: The wave latency breach raises one alert with an owner

> Pins the alert contract of `evolve wave latency --check`. The inbox item ID moved with the first wave of the trailing breach run, and each consumed item let a new one in, so waves 159 to 183 filed 22 items for one cause. The tests keep one open alert with a stable ID, a count, the cause fields and the next action, and they close the alert on the first wave that is not a breach. Source incident: inbox item wave-latency-breach-alerts-once-with-an-owner, cycle 2821.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| one-alert | The replay of waves 159 to 183 files one item | 7/10 | `go test -run TestLatencyBreach_AReplayOfWaves159To183GivesOneOpenAlertAndNotAnItemForEachWave ./cmd/evolve` |
| cause-and-action | The alert and its item name the reasons, the shares and the next action | 7/10 | `go test -run TestLatencyBreach_TheAlertNamesTheCauseFieldsOfTheBreachAndTheNextAction ./cmd/evolve` |
| no-item-on-repeat | A breach in an open alert files no item | 7/10 | `go test -run TestLatencyBreach_ANewBreachInAnOpenAlertFilesNoItemAndARerunChangesNothing ./cmd/evolve` |
| close-and-reopen | A recovery closes the alert, a new run reopens it | 6/10 | `go test -run TestLatencyBreach_ARecoveryClosesTheAlertAndALaterRunOfBreachesOpensANewOne ./cmd/evolve` |
