---
score_cap:
  - criterion: "Three distinct items with one cause inside the window park nothing and raise exactly one brake signal"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2830_001_' ./acs/cycle2830"
  - criterion: "Two items, one item three times, three causes and failures older than the window never fire the brake"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2830_002_' ./acs/cycle2830"
  - criterion: "The real closeout fires the brake with state.json as finalizeCycle leaves it, and with a stale state.json"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2830_003_' ./acs/cycle2830"
  - criterion: "The two policy keys reach the real closeout"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2830_004_' ./acs/cycle2830"
  - criterion: "The policy and cycleoutcome packages stay vetted and formatted"
    max_if_missing: 7
    evidence: "cd go && go vet ./internal/policy/ ./internal/cycleoutcome/ && test -z \"$(gofmt -l internal/policy internal/cycleoutcome)\""
---

# Eval: The brake for a shared pre-build fault parks no item and raises one signal

> Pins the brake of plan queue-authority-from-host-facts (decision D12). One shared
> fault, such as a bad host state, fails many items before build. Each item
> then reaches its retry ceiling and parks for a fault that is not its own. The
> brake counts distinct items with one cause inside a window of cycles (3 items,
> 15 cycles at first), parks none of them and raises one signal. The first brake
> of PR 1290 read dead inputs and gave brakeSignals=0 breakerSignals=3 on the
> real closeout, so the journey drives the real closeout with a state.json of each
> shape. Source: inbox item queue-authority-b2-prebuild-brake (cycle 2830).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| shared-fault-journey | 3 distinct items, one cause: nothing parks, one signal, the continuation stays | 4/10 | `go test -tags acs -run TestC2830_001_ ./acs/cycle2830` |
| quiet-negatives | 2 items, 1 item 3 times, 3 causes, stale failures: no brake | 5/10 | `go test -tags acs -run TestC2830_002_ ./acs/cycle2830` |
| real-closeout | the brake fires with state.json as finalizeCycle leaves it | 4/10 | `go test -tags acs -run TestC2830_003_ ./acs/cycle2830` |
| policy-wiring | both keys change the behavior of the closeout | 6/10 | `go test -tags acs -run TestC2830_004_ ./acs/cycle2830` |
| hygiene | vet and gofmt of the two packages | 7/10 | `go vet` and `gofmt -l` |
