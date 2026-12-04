# Build Explanation — Cycle 2790

## Build Binding
- Cycle: 2790
- Base SHA: ef23e39c0ac424e2546d19ff71bce2e7759edbca

## Summary
The four pull-request lookups of the dev worktree route take the injected runner. The gccmd test harness no longer needs a wrapper that refuses the host gh.

## Rationale
Each lookup searched for gh and ran it through the process-wide runner. A test cannot inject a runner, so the harness wrapped each lookup in a refusal. A runner parameter removes the cause, and the wrapper is deleted.

## Changed Areas
- `go/internal/cli/gccmd/cmd_gc_devwt.go` — each lookup takes a runner. One adapter turns a start failure of gh into the unavailable sentinel. A new binder sets the four lookups on the options.
- `go/cmd/evolve/cmd_loop_outcome.go` — the production options call the binder with the real runner.
- `go/internal/cli/gccmd/host_test.go` — the refusal wrapper is deleted. The test options call the binder with the refusing runner.
- `go/internal/cli/gccmd/ghlookups_test.go` — new tests inject a recording runner for each lookup, for success, non-zero exit and start failure.
- `go/internal/cli/gccmd/cmd_gc_devwt_test.go` — tests of the old PATH-based lookups are removed.
- `go/internal/cli/gccmd/apicover_named_test.go` — the changed exports are named in a real assertion.

## Design Decisions
A runner-level adapter marks only a start failure as unavailable. A non-zero exit stays a plain failure of a gh that ran. The binder is the single home of the wiring for production and tests.

## Verification
The gccmd package passes, with the changed functions of cmd_gc_devwt.go at 100% coverage. The cmd/evolve option tests pass through the real runner.

## Compatibility
Production behavior is unchanged: the real runner still runs gh. A missing gh is still the unavailable sentinel.

## Limitations
The error of a failing gh no longer is an exec.ExitError. It carries the exit code and stderr as text.
