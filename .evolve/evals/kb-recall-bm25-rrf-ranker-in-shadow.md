---
score_cap:
  - criterion: "BM25 ranks by rarity, length and step match with a stable tie-break behind research.KB"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestBM25_' ./internal/research"
  - criterion: "RRF with k=60 fuses ranked lists and FusedKB propagates sentinel errors"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestRRF_' ./internal/research"
  - criterion: "The ranker stage is chosen by policy data and an unknown stage is refused"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestNewKB_|TestResearchConfig_RankerStage)' ./internal/research ./internal/policy"
  - criterion: "Shadow records both result lists and the plan receives the current ranker result"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run '^TestShadow_' ./internal/research"
  - criterion: "The cycle wiring builds the stage KB from policy and keeps the plan on FileKB"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run '^TestCycleKB_' ./cmd/evolve"
  - criterion: "The flip to the new ranker is a data rule over recall@5 and MRR margins"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestFlip_|TestGoldSet_)' ./internal/research"
  - criterion: "The shadow candidate fuses BM25 with the kbgraph neighbour list, not with a second FileKB"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run '^(TestGraphKB_|TestNewKB_Shadow|TestNewCandidateKB_)' ./internal/research && go test -count=1 -run '^TestCycleKB_(ShadowCandidate|ProjectGraph|DefaultStage)' ./cmd/evolve"
  - criterion: "The flip margin is recorded as data and evaluated by a production caller over the gold set"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestFlipMargin_|TestJudgeFlip_|TestFlipDecision_)' ./internal/research && go test -count=1 -run '^(TestKBRecallFlip_|TestKBUsage_)' ./cmd/evolve"
---

# Eval: native BM25 plus RRF ranker in shadow behind research.KB

> Pins the stage-1 contract of the qmd knowledge-base dossier (approach D): BM25 and RRF (k=60) run beside the current FileKB ranker, both result lists are recorded, and the plan keeps the current result. The flip is a data rule (`BeatsBaseline`) that needs a recorded margin on recall@5 and MRR. Source incident: cycle 2683 (fleet lane kb-recall-bm25-rrf-ranker-in-shadow).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| bm25 | rarity, length, step, tie-break | 6/10 | `go test -run '^TestBM25_' ./internal/research` |
| rrf | k=60 fusion and sentinel errors | 6/10 | `go test -run '^TestRRF_' ./internal/research` |
| stage-by-data | policy key and unknown-stage refusal | 7/10 | `go test -run '^(TestNewKB_\|TestResearchConfig_RankerStage)'` |
| shadow | both lists recorded, plan unchanged | 8/10 | `go test -run '^TestShadow_' ./internal/research` |
| caller | cycle wiring reaches the stage KB | 8/10 | `go test -run '^TestCycleKB_' ./cmd/evolve` |
| flip-rule | recall@5 and MRR margin as data | 6/10 | `go test -run '^(TestFlip_\|TestGoldSet_)' ./internal/research` |
| graph-source | candidate fuses BM25 with kbgraph lesson neighbours (audit H1, round 1) | 8/10 | `go test -run '^(TestGraphKB_\|TestNewKB_Shadow\|TestNewCandidateKB_)'` |
| recorded-margin | margin read from testdata/flip_margin.json by `evolve kb recall flip` (audit M1, round 1) | 7/10 | `go test -run '^(TestFlipMargin_\|TestJudgeFlip_\|TestKBRecallFlip_)'` |
