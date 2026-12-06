---
score_cap:
  - criterion: "A gate started on a changed Go toolchain is refused as ENV naming both versions"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestToolchainPin_AGateStartedOnAChangedToolchainIsRefusedAsENVNamingBothVersions$' ./internal/core"
  - criterion: "An unchanged toolchain admits the gate with no GOTOOLCHAIN set"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestToolchainPin_AnUnchangedToolchainAdmitsTheGateAndSetsNoEnv$' ./internal/core"
  - criterion: "The toolchain version is written into the gate log header and the shadow record"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestComposedGatePin_(TheGateLogHeaderNamesTheToolchainAfterTheGOMAXPROCSLine|TheShadowRecordNamesTheToolchainOfTheGates|TheProductionRunnerLogsTheGoItRuns)$' ./cmd/evolve"
  - criterion: "A pin policy sets GOTOOLCHAIN to the recorded version and a missing toolchain is ENV, not red"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestToolchainPin_(APinPolicySetsGOTOOLCHAINToTheRecordedVersionWhileTheHostMoved|AMissingPinnedToolchainIsENVAndNotARed)$' ./internal/core"
  - criterion: "The production composed-gate runner reads the pin policy of the site project"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestComposedGatePin_ThePinPolicyOfTheSiteProjectReachesTheProductionRunner$' ./cmd/evolve"
---

# Eval: Detect a mid-wave Go toolchain change and pin or refuse

> Pins the contract of the toolchain pin for the composed-tree gates. The wave
> records `go version` once, each gate compares it before it starts, a change is
> refused as class ENV with both versions, and a `gates.toolchain_pin` policy key
> sets GOTOOLCHAIN to the recorded version. Source incident: wave 198 (cycle 2822 retry of 2803), where the
> host Go moved from 1.27.2 to 1.27.4 mid-wave and the cycle 2780 gate failed with
> no gate log recording the Go that ran it.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| refuse-on-change | A changed toolchain refuses the gate as ENV with both versions | 6/10 | `go test -run TestToolchainPin_AGateStartedOnAChangedToolchain...` |
| run-as-today | An unchanged toolchain admits the gate | 6/10 | `go test -run TestToolchainPin_AnUnchangedToolchainAdmits...` |
| log-and-shadow | The version is in the gate log header and shadow record | 7/10 | `go test -run TestComposedGatePin_...` in `./cmd/evolve` |
| pin-and-missing | The pin sets GOTOOLCHAIN and a missing toolchain is ENV | 7/10 | `go test -run TestToolchainPin_APinPolicy...` |
| production-wiring | The production runner reads the site pin policy | 7/10 | `go test -run TestComposedGatePin_ThePinPolicyOfTheSiteProject...` |
