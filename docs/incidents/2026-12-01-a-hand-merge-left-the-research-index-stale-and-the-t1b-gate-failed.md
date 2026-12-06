---
schema: incident-record/1
id: 2026-12-01-a-hand-merge-left-the-research-index-stale-and-the-t1b-gate-failed
title: "A hand merge left the research index stale, and the commit gate of T1b failed"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: []
commits: [f522773689]
items: [patch-rebuild-runs-no-generator-for-derived-files]
actions:
  - {id: A1, type: mitigate, owner: console, item: patch-rebuild-runs-no-generator-for-derived-files, commit: f522773689, done: "docs/research-index.md regenerated with evolve docs index generate", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A hand merge left the research index stale, and the commit gate of T1b failed

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-12-01 the console built the 10x unit T1b from local main `198cdf1545`, with the reviewed T1 spec. The spec adds an entry to the research index, and the generated file `docs/research-index.md` had an append conflict. The console resolved it by hand with "keep-both". That put the new T1 section after the T5b section, but the generator orders the sections by the name of the entry file. So the index was stale, and the commit gate of T1b failed. The console ran `evolve docs index generate`, and the index was in sync again.

The text of the failure named the whole set of derived files, not the one stale file. That made the cause look wider than it was.

## Trigger and level

- **Trigger:** the commit gate of T1b exited 1. `TestPRRefresh_TheRealGeneratorsOfACloneCommitOnlyTheStaleIndex` (tag `integration`) failed its precondition at `go/cmd/evolve/cmd_pr_refresh_integration_test.go:95`: `docs/research-index.md` was stale.
- **Impact:** one gate run and its time. The unit did not land with a stale index.
- **Level:** record. The error reached a gate, and the fix changed a file.

## Timeline

The times are UTC on 2026-12-01; at +08:00 the last events fall on 2026-12-02. `fix.launched` is in `scratchpad/console-queue/`, the work folder of the console. The home path is shortened to `~`.

| Time | Event | Evidence |
|---|---|---|
| 15:32 | The console starts the T1b build in `dev/cl-10x-t1b-wave-suite-cap` from `198cdf1545`, with the T1 spec. It resolves the append conflict in the research index "keep-both". | `fix.launched`, row of 15:32:35Z |
| 15:52 | The T1b build ends. The verifier gives PASS 5/5, and `ste-lint` reports 0 findings. | `fix.launched`, row of 15:52:33Z |
| before 21:03 | The commit gate of T1b exits 1 on the precondition of the PR refresh test. | `fix.launched`, row of 21:03:22Z |
| 21:03 | The console runs `evolve docs index generate` with the T1b scratch binary. The signal codes and the darwin set are in sync. Main passes the test. | `fix.launched`, row of 21:03:22Z |
| 21:14 | The second gate run of T1b fails for a different reason, the drift of the scanner pack. It writes over `gate.txt`. | `~/ai/claude/evolve-loop/dev/cl-10x-t1b-wave-suite-cap/.evolve/evidence/gate.txt` |

The output of the first gate run is not kept. The second run wrote over `gate.txt`, so the lines near line 1275 of the first run are lost. The [record of the gate pack drift](2026-12-01-the-commit-gate-refused-units-whose-base-lacked-a-newer-package.md) tells the second failure.

## Key logs

```text
2026-12-01T21:03:22Z  T1b gate FAIL -> fixed  gate rc=1:
TestPRRefresh_TheRealGeneratorsOfACloneCommitOnlyTheStaleIndex (integration tag) precondition:
docs/research-index.md stale. Cause: my keep-both hand merge put the T1 entry after T5b; the
generator orders by entry file name. Fixed with `evolve docs index generate` (T1b scratch binary);
signals codes and darwin-set were in sync. Main passes the test.
```

Source: `fix.launched`, row of 21:03:22Z, trimmed and wrapped.

```go
t.Fatalf("precondition: the derived files of HEAD must be in sync before the test adds an entry: %d %q %q", code, stdout, stderr)
```

Source: `go/cmd/evolve/cmd_pr_refresh_integration_test.go:95`. The message prints the output of the refresh verb, and the precondition covers three derived files.

## Root cause and contributing factors

- **Root cause, a hand merge of a generated file (verified):** the console resolved an append conflict in `docs/research-index.md` by hand. The generator sorts the entry file names (`slices.Sort` at `go/internal/researchindex/researchindex.go:90`). The T1 entry is `2026-12-01-08-throughput-t1-cpu-tokens.md`, and the T5b entry is `2026-12-01-09-throughput-t5b.md`. So the T1 section must come first.
- **Contributing factor, the rebuild step runs no generator:** the integration train regenerates a derived file when only derived files conflict (`regenerate` in `go/internal/integration/compose.go`). The console resolves the conflicts of a unit rebuild by hand, and no step runs the generator there.
- **Contributing factor, a numstat check passed:** the console checked "numstat equal" after the merge. A section in the wrong place has the same counts.
- **Contributing factor, the failure text is wide:** the fixture copies three derived outputs from the tree: `docs/architecture/signal-codes.md`, `docs/research-index.md` and `go/.darwin-set` (`cmd_pr_refresh_integration_test.go:38`). The precondition does not say which file is stale.
- **Verified from the code:** the refresh message names each derived output, not only the stale one. `prRefreshEntries` lists the three entries (`go/internal/cli/landcmd/cmd_pr_refresh.go:23`). `refreshEntries` appends the paths of each entry (:72), and `landRefreshed` prints all of them in its "committed" line (:100) when one is stale. The failed precondition prints that output. The console found the other two files in sync: "signals codes and darwin-set were in sync". Their check verbs are `evolve signals codes check` and `evolve ci darwin-set check`.

## Analysis

- The research index is generated by design. Its test `TestTwoEntryPRs_MergeInEitherOrderToOneIndexWithNoHandMerge` states the intent: no hand merge. A conflict in it is a signal to run the generator, not to edit.
- The [record of 2026-11-18](2026-11-18-the-train-ejected-four-console-prs-on-the-research-index.md) tells how the research index blocked the train, and why the train got its regenerate step. This incident is the same class in the console rebuild path.
- The build verifier ran `ste-lint`, which does not check the order of the index. `evolve docs index check` checks the order, and no step of the rebuild ran it.
- The commit gate caught the error through an integration test. That catch is correct but late: it cost one gate run, after the seats.
- A failure message that names a set of files makes a reader check each file. Two of the three files were in sync.

## Approaches taken

1. Resolve the append conflict by hand with "keep-both". This made the error.
2. Run `evolve docs index generate` in the unit tree. It is chosen, and the index was in sync again.
3. Check the other two derived files with their check verbs. It is chosen as a diagnosis, and both were in sync.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | mitigate | console | patch-rebuild-runs-no-generator-for-derived-files | f522773689 | docs/research-index.md regenerated with evolve docs index generate | done |
<!-- GENERATED:actions END -->

- The console regenerated `docs/research-index.md` in `dev/cl-10x-t1b-wave-suite-cap` with `evolve docs index generate`.
- On 2026-12-02, `evolve docs index check` printed `docs/research-index.md is in sync` for `dev/cl-10x-t1b-wave-suite-cap` and for its rebuild `dev/cl-10x-t1b-wave-suite-cap-m1`.
- On 2026-12-02, `TestPRRefresh_TheRealGeneratorsOfACloneCommitOnlyTheStaleIndex` passed on main `7bee2c019d`: `ok` in 1.551 s.
- T1b is not landed yet. Its rebuild on main `7bee2c019d` waits for its seats and its gate.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when the console resolves each conflict in a derived file with its generator. No metric counts that yet.
- The check is the exit code of `evolve docs index check` after each rebuild.

## Open follow-up

- Run the generator of each derived file in the unit rebuild, as the train does. The derived catalog in `go/internal/derived/derived.go` lists each generator. The item `patch-rebuild-runs-no-generator-for-derived-files` tracks this.
- Make the precondition of the PR refresh test name each stale file. No item tracks this yet.

## Lessons

- Resolve a conflict in a generated file by running its generator. Never merge a generated file by hand.
- A numstat compare does not check order. After a merge in a derived file, run its check verb.
- A failure message must name the one file that failed, not the set that the check covers.
