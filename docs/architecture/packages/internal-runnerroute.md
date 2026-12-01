# internal/runnerroute

> Spec: [throughput-t5b.md](../throughput-t5b.md), section 5.2 and slice S1. Plan: [pipeline-throughput-10x-2026-11.md](../../plans/pipeline-throughput-10x-2026-11.md), component T5b. Caller: `evolve ci runner-share` (`go/internal/cli/landcmd/cmd_ci_runner_share.go`).

## Purpose

`internal/runnerroute` decides which host class runs each test package: the Mac or a Linux host. It also sums a rusage stream by route. The sum gives the Linux-portable share of the test CPU, which the operator needs for decision Q2 of 2026-12-01.

The package reads no file and starts no process. It imports only the standard library, and `TestPackageImportsOnlyTheStandardLibrary` pins this rule. Thus each runner of a floor can call it.

## Design

- **Routes.** `Route` has two values: `mac` and `linux`. `Routes()` returns a new list of them. `Summarize` and the verb `evolve ci runner-share` both read this list, so a new route has one home.
- **Rules.** `Classify(pkg, sets)` checks the rules in order, and the first rule that matches decides.
  - `darwin_set`: the directory is in the darwin set. The route is `mac`.
  - `split_of_mac`: the directory is a cover split, and its target is in the darwin set. The route is `mac`. A split thus runs on the host of its target, and the two coverage profiles come from one host.
  - `portable`: each other case. The route is `linux`.
- **Directory names.** Each directory is module-relative with no `./` prefix. The caller removes the prefix that `go/.cover-split` keeps.
- **Summary.** `Summarize(decisions, runs, sets)` counts these values for each route:
  - the packages that have a run;
  - the runs;
  - the CPU, which is user time plus system time;
  - the wall time;
  - the lines that carry the note `rusage: unavailable`.

  A package with two lines is one package and two runs, and its CPU is the sum of both. `Absent` lists the darwin-set directories with no run. `CPUShare(route)` divides the CPU of a route by the CPU of both routes.

## Invariants

- A directory of the darwin set never routes to `linux`.
- The package has 100% statement coverage, and a test names each export (`go/.apicover-enforce`).

## Limits

- Slice S1 has no pin list and no proof rule. The rules `pinned` and `unproven` come with slices S4 and S5 of the spec.
- A split follows its target only when the target is in the darwin set. S4 widens this to a pinned target.
