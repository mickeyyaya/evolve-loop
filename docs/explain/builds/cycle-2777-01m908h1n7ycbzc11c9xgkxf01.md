# Build Explanation — Cycle 2777

## Build Binding
- Cycle: 2777
- Base SHA: c58b204c8b4a867f0b25d9f659415c84e451aac7

## Summary
`scanBashCommands` now follows CommonMark fence rules, and `LintFlakyPredicates` skips package-constant resolution when a local declaration shadows the identifier.

## Rationale
`scanBashCommands` previously used `strings.Contains(trimmed, "bash")` and a boolean toggle, which misclassified `bashful` fences and allowed nested triple backticks to close four-backtick blocks. `LintFlakyPredicates` read `consts[v.Name]` directly without lexical scope checks, so local variables shadowed package constants. Reusing the package's existing `walkScoped` walker solves scope resolution without duplicate AST scope code.

## Changed Areas
- `go/internal/evalqualitycheck/evalqualitycheck.go` — added `parseFenceLine` and tracked fence character, fence length, and exact first info-string token (`bash`) in `scanBashCommands`.
- `go/internal/evalqualitycheck/unsatisfiable_scope.go` — added `walkScopedBody` so helper function bodies can walk lexical block scopes without treating bound parameters as shadows.
- `go/internal/evalqualitycheck/flakylint.go` — switched `lintFuncFlaky` to `walkScoped` and passed `constScope` to `lintExecCall` so shadowed identifiers do not resolve to package constants.
- `go/internal/evalqualitycheck/flakylint_exec.go` — introduced `constScope.resolve`, updated `indexExecPatterns`, `execArgv`, `resolveStringExpr`, and `argsContainStringLit` to use it, and cleared overwritten or variadic parameters in `bindParams`.
- `go/internal/evalqualitycheck/unsatisfiable_gorun.go` — updated `goRunBinding` to pass an empty `constScope{}` to `execArgv`.
- `go/internal/evalqualitycheck/evalqualitycheck_test.go` — guarded `r.Commands[0]` access in `TestCheck_CommitPresenceRange_HALT` and added `TestCheck_FenceInfoStringAndLengthRules`.
- `go/internal/evalqualitycheck/flakylint_test.go` — added `TestLintFlaky_ConstShadowing` covering short declarations, block scopes, helper parameter shadows, and git `-C` constant shadows.

## Design Decisions
1. Reuse `walkScoped` instead of `ast.Ident.Obj` or `go/types`: `walkScoped` handles multi-file predicate scopes without full type-checking.
2. Parse backtick and tilde fences in `parseFenceLine` with CommonMark rules: prevents backtick-in-info-string openers and keeps closes exact.

## Verification
`go vet ./internal/evalqualitycheck`, `go vet -tags acs ./acs/cycle2777`, `go test -count=1 ./internal/evalqualitycheck`, `go test -count=1 ./internal/evalgate ./internal/cli/guardcmd`, and `go test -tags acs -count=1 ./acs/cycle2777` all pass.

## Compatibility
Public function signatures and report types in `internal/evalqualitycheck` remain unchanged; only internal AST/fence helpers changed signatures.

## Limitations
`constScope` tracks lexical declarations rather than local constant propagation. A local variable initialized with a known-slow package path literal is outside this scope.
