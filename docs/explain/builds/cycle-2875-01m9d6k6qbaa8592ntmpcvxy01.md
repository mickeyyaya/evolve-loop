# Build Explanation — Cycle 2875

## Build Binding
- Cycle: 2875
- Base SHA: 73dd4cc8f5f9977c33b6944f4fa779dce1cbb1df

## Summary
A read verb no longer creates a `.evolve` directory in the working directory or in an absent `--project-root`.

## Rationale
The creation site is the events publisher that `rootwire.Attach` opens. The caller `dispatch_gate.go` is protected, so the fix sits in the attach. The attach now publishes nothing when the evolve directory does not exist.

## Changed Areas
- `go/internal/events/rootwire/rootwire.go` — `newPublisher` returns `errNoEvolveDir` for a missing directory, and `attach` returns the flush closer with no WARN.
- `go/internal/events/rootwire/rootwire_test.go` — a test pins that an absent directory stays absent and stays silent.
- `docs/architecture/packages/internal-events-rootwire.md` — the package note states the new invariant.
- `go/acs/cycle2875/predicates_test.go` — the predicates drive the built binary for the three read verbs.
- `.evolve/evals/read-verbs-create-evolve-in-the-cwd.md` — the eval file names the cycle2875 predicates as evidence.
- `docs/private/research/archived-2026-12-09/superseded-predicate-packages/cycle2828/predicates_test.go` — the superseded predicate package of cycle 2828 is archived here.

## Design Decisions
The check follows the absolute-path check, so a relative path still gets its one WARN. A project with `.evolve` keeps its records, which predicate 004 pins.

## Verification
The cycle2875 predicates and the `TestReadVerbs_` tests of `cmd/evolve` pass. The rootwire tests pass.

## Compatibility
A first run in a new project loses the events of a Center that opens before `.evolve` exists. The violation still reaches the console.

## Limitations
The first-run event loss is accepted for read verbs. A cycle creates `.evolve` through other paths first.
