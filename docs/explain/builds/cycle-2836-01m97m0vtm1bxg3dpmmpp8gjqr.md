# Build Explanation — Cycle 2836

## Build Binding
- Cycle: 2836
- Base SHA: 9256c9d46fd7c33f2fb15570bfdb121a1a675abc

## Summary
Both go test runners of acsassert now use one bound policy. A timeout panic counts as a bound hit only when the injected timeout elapsed.

## Rationale
The bound hit used to match the panic text alone. A test that printed that text early was reported as a bound hit. The new check also needs the injected `-timeout` and the elapsed time. One helper builds the arguments for both runners.

## Changed Areas
- `go/pkg/acsassert/subprocess_bound.go` — adds `goTestArgs`, and `boundHit` now needs the injected timeout and the elapsed time.
- `go/pkg/acsassert/assertions.go` — `SubprocessOutputIn` calls `goTestArgs` and passes the start time to `boundHit`.
- `go/pkg/acsassert/go_tests.go` — `GoTests` injects the same timeout and names the bound through `boundNote`.
- `go/internal/inboxtest/inboxtest.go` — the package doc names the ACS predicates as a consumer, as the package note does.
- `go/pkg/acsassert/subprocess_bound_test.go` — the inner timeout case waits for the injected bound, and a new case covers an early panic.

## Design Decisions
`goTestArgs` returns a zero timeout when the arguments already carry `-timeout`, so a caller timeout is never judged as a bound hit.

## Verification
The cycle 2836 predicates and the acsassert and inboxtest packages pass.

## Compatibility
Exported signatures are unchanged.

## Limitations
The elapsed-time check trusts the process clock of the runner.
