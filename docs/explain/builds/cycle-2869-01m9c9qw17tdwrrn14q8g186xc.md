# Build Explanation — Cycle 2869

## Build Binding
- Cycle: 2869
- Base SHA: be026a342407b84833addedc0a0aef783c09ca23

## Summary
The `signals codes` verb now takes its root from `--project-root` or from the git repo root. It no longer reads the project root from the environment.

## Rationale
The control value must come from a CLI parameter, not from the environment. The flag helper already exists in `cmdutil.TakeFlagValue`, so the change adds no new helper.

## Changed Areas
- `go/cmd/evolve/cmd_signals.go` — `signals codes` parses `--project-root` and passes it to `signalDocRoot`. That function returns the flag root, else the git repo root, else the current directory. The worktree and project root environment reads are removed.

## Design Decisions
Without the flag, the verb uses `resolveRepoRoot("")`. This choice matches the earlier fallback that ran when no environment variable was set. The flag can sit before or after the verb word.

## Verification
The five predicates TestC2869_001 to 005 pass. The ACS suite for the cycle reports green=268 red=0. Unit tests in `go/cmd/evolve/cmd_signals_root_test.go` cover the flag, a missing flag value and the current-directory fallback.

## Compatibility
Callers that set the worktree root or project root environment variable no longer change the root of this verb. They must pass `--project-root`.

## Limitations
The verb has no fallback to an environment root. A caller outside a git repo and without the flag gets the current directory.
