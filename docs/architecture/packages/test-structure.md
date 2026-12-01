# test/structure

## Purpose

`test/structure` holds `CheckLimits`, which package tests call to enforce the size limits of the coding rules.

## Design

- `CheckLimits` checks the non-test Go files directly in a directory, whatever their build constraints, because the scanner checks source and ignores build selection.

## Invariants

- **The limits.** A function has at most 50 lines (`sizeratchet.MaxLines`, the one cap that the module-wide ratchet reads too) and at most four nested control statements. A file has fewer than 800 newline bytes.
- **No test prints a whole process environment.** `TestNoTestPrintsAWholeProcessEnvironment` parses each `*_test.go` file. It refuses a call of `t.Errorf`, `t.Fatalf`, `t.Logf`, `t.Error`, `t.Fatal`, `t.Log`, `fmt.Sprintf` or `fmt.Printf`. The call is refused when its arguments include `os.Environ()`, `syscall.Environ()` or an `<x>.Env` selector. The guard names each `file:line`. A message may print one entry (`step.Env["K"]`, `os.Getenv("K")`) or a count (`len(cmd.Env)`).
- **Why that guard exists.** On 2026-12-01 a failure message printed the shell environment into a session transcript. It held the API keys named BRAVE, GEMINI, GOOGLE, HUNTER, SERPAPI, SERPER and TAVILY.
- **Follow-up, not built here:** test children get an allowlist environment (gap G1 of `docs/architecture/llm-isolation.md`) in the acsrunner, sysexec and integration harnesses.
- **Function doc comments are excluded** from a function's size; comments inside the function count.
