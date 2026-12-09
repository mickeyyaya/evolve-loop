---
score_cap:
  - criterion: "signals codes generate and check read and write the doc under --project-root, not under EVOLVE_PROJECT_ROOT"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2869_001|TestC2869_002|TestC2869_003' ./acs/cycle2869"
  - criterion: "without the flag the verb resolves the repo root and ignores a wrong EVOLVE_PROJECT_ROOT"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2869_004 ./acs/cycle2869"
  - criterion: "cmd_signals.go reads no EVOLVE_PROJECT_ROOT"
    max_if_missing: 7
    evidence: "! grep -q EVOLVE_PROJECT_ROOT go/cmd/evolve/cmd_signals.go"
---

# Eval: signalDocRoot takes the root from --project-root

> Pins the root of `evolve signals codes generate|check`: the verb takes `--project-root`, and a wrong `EVOLVE_PROJECT_ROOT` in the environment changes nothing. Source incident: cycle 2869 inbox item signal-doc-root-takes-the-root-from-project-root-flag.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| flag-root | the flag names the doc root; the env root stays untouched | 6/10 | `go test -tags acs -run 'TestC2869_001|TestC2869_002|TestC2869_003' ./acs/cycle2869` |
| no-flag-root | the repo root resolves with a wrong env | 6/10 | `go test -tags acs -run TestC2869_004 ./acs/cycle2869` |
| no-env-read | the verb source has no EVOLVE_PROJECT_ROOT | 7/10 | `grep` |
