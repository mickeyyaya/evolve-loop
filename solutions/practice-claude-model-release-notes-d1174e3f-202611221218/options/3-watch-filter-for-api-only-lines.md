# Option 3 — filter API-only lines in the practice watch

All numbers cite `assumptions-and-evidence.md`.

## What changes, for whom

File one inbox item for the practice-watch source. The rule skips release lines about beta API events that the pipeline never uses (E1, E3). The operator owns the watch config.

## Causal chain to the goal metric

Fewer items about API-only lines means fewer cycles spent on no-change records. This saves cycle cost, not phase quality.

## Quantified expected effect

1 item of this kind in this cycle (E1). A skip rule can also hide a line that does matter, such as a model-behavior note (A3). The gain is not measured.

## Cost and time to effect

One build cycle for the rule and its test. The caller proof rule needs a production caller for each new symbol.

## Top two risks

1. The filter hides a real practice change, because the page mixes API lines with model notes (A1).
2. The rule is dead code if the watch already groups lines by topic.
