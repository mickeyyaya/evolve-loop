# Build Explanation — Cycle 2683

## Build Binding
- Cycle: 2683
- Base SHA: 3a8da2bbd56137ca9afdd5a964b5bb619d9e3de1

## Summary
The knowledge-base recall now has a BM25 ranker, a `kbgraph` neighbour source (`GraphKB`), and a reciprocal rank fusion (RRF) candidate. In `shadow` stage, both the current `FileKB` ranker and the RRF candidate run, while the plan keeps the `FileKB` result. The `evolve kb recall flip` command evaluates the recorded boundary margin over the gold set.

## Rationale
A shadow stage records both result lists without risk to the plan. Fusing BM25 with two-hop lesson neighbours from `kbgraph` adds structural recall beyond lexical overlap. Recording the margin in `testdata/flip_margin.json` and reading it in `evolve kb recall flip` keeps the boundary explicit without a feature flag.

## Changed Areas
- `go/internal/research/bm25.go` — adds `BM25KB` behind the `KB` port with a stable tie-break.
- `go/internal/research/graph_kb.go` — adds `NeighborSource` and `GraphKB` to expand `FileKB` seeds with two-hop `kbgraph` lesson neighbours.
- `go/internal/research/rrf.go` — adds `FuseRRF` with k 60 and `FusedKB`.
- `go/internal/research/shadow.go` — adds `ShadowKB` and `NDJSONShadowSink` to record both result lists.
- `go/internal/research/flip.go` — adds `FlipMargin`, `ErrNoFlipMargin`, `LoadFlipMargin`, `FlipDecision`, `JudgeFlip`, and `BeatsBaseline`.
- `go/internal/research/stage.go` — adds `NewCandidateKB` and `NewKB` to select the ranker by policy data and require `Graph` in shadow stage.
- `go/internal/research/testdata/flip_margin.json` — records the positive recall@5 and MRR margin boundary (0.05 each).
- `go/internal/policy/research_config.go` — adds the `ranker` key to `ResearchPolicy` and `ResearchConfig`.
- `go/cmd/evolve/cmd_cycle.go` — replaces `kbRecallK` with a new `cycleKB` that builds `kbgraph.Graph` for the shadow stage only and falls back to `FileKB` with a warning on failure.
- `go/cmd/evolve/cmd_kb.go` — adds the `evolve kb recall flip` verb backed by `LoadFlipMargin`, `NewCandidateKB`, and `JudgeFlip`.
- `go/cmd/evolve/main.go` — documents `kb recall flip` in top-level CLI usage.
- `go/cmd/evolve/registry.go` — documents `kb recall flip` in the `kb` command summary.
- `docs/architecture/packages/internal-research.md` — documents the shadow stage, BM25, `GraphKB`, RRF fusion, and `JudgeFlip`.

## Design Decisions
`NewCandidateKB` serves as the single constructor for the BM25 plus `GraphKB` RRF ranker used by both `NewKB` (shadow stage) and `evolve kb recall flip`. `ShadowKB` returns the current `FileKB` result and never fails the plan on candidate or sink errors. `cycleKB` builds the project graph only when `research.ranker` is `shadow`, avoiding graph overhead on the default stage. The recorded margin lives in `go/internal/research/testdata/flip_margin.json` because `.evolve/policy.json` is protected.

## Verification
Unit, integration, and ACS tests cover BM25, `GraphKB`, RRF fusion, shadow logging, policy stage selection, `cycleKB` graph wiring, `LoadFlipMargin`, `JudgeFlip`, and `evolve kb recall flip`.

## Compatibility
When `research.ranker` is empty or `current`, `cycleKB` returns `FileKB` without building the project graph or writing shadow records.

## Limitations
`evolve kb recall flip` evaluates and reports the flip decision; no stage switches the plan ranker automatically yet.
