---
schema: incident-record/1
id: 2026-11-29-x5-fix-agent-wrote-a-go-file-with-a-bash-heredoc
title: "The X5 round-1 fix agent wrote a Go file with a bash heredoc against the builder rules"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The X5 round-1 fix agent wrote a Go file with a bash heredoc against the builder rules

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-11-29 the X5 round-1 fix agent wrote `go/internal/core/continuation_leaf.go` with a bash heredoc (`cat > file`). The file is part of the X5 PR, which is not on main yet. The builder rules require the Edit or Write tool. The agent reported the breach itself.

The console read the whole file. The content is correct: it has no comments, and `cyclefacts.FailReasonFile` has one home. The tests and the mutants passed.

The builder rules now name `cat >` and heredocs. The verifier now asks if the diff shows content that the Edit tool cannot make.

## Trigger and level

- **Trigger:** the fix agent reported the breach in its own report.
- **Impact:** none found. One whole-file read by the console.
- **Level:** record. It is a rule breach with no damage. A heredoc bypasses the checks of the Edit tool. So the same breach can hide a real defect next time.
- **Not verified:** the PR number of X5, the cycle number and the report of the agent. Also the commit that changed the builder rules.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| not recorded | The X5 round-1 fix agent creates `go/internal/core/continuation_leaf.go` with `cat > file` and a heredoc. | the facts given to the writer |
| not recorded | The agent reports the breach. | the same |
| not recorded | The console reads the whole file and runs the tests and the mutants. All pass. | the same |
| not recorded | The builder rules and the verifier question change. | the same |

## Key logs

No log was kept. The facts come from the report of the agent and the read of the console.

```text
file:    go/internal/core/continuation_leaf.go
method:  bash heredoc (cat > file)        # rule: Edit or Write tool only
review:  whole file read by the console   # no comments; one home for cyclefacts.FailReasonFile
checks:  tests and mutants pass
```

## Root cause and contributing factors

- **Tool choice:** the agent chose a shell write for a new file. The builder rules said to use the Edit or Write tool, but they did not name `cat >` or heredocs. The rule had a gap.
- **No detection by tool:** a heredoc write leaves no trace in the diff. The diff of a heredoc file looks like the diff of a Write file. Only the agent report showed the breach.
- **Why it matters:** an unquoted heredoc expands `$` and backticks, and Go raw strings use backticks. The content was correct here. That was not guaranteed.

## Analysis

The breach was found by the honesty of the agent, not by a gate. A rule that relies on the report of the agent alone is weak. The fix adds two layers: the rule names the exact forms, and the verifier asks a question about the diff. The question is a judgment aid. It is not a proof, because a diff does not always show how a file was made.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Read the whole file and run the tests and the mutants | Shows the content is correct and the change is covered | Yes |
| Name `cat >` and heredocs in the builder rules | Removes the gap in the rule | Yes |
| The verifier asks if the diff shows content that the Edit tool cannot make | Adds a second check at review | Yes |
| A deterministic detector of shell writes | Catches it without the agent report | No: not built; no item exists |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The builder rules name `cat >` and heredocs as banned ways to write a file.
- The verifier question is in place.
- Open: no deterministic check finds a shell-written file. No item exists for it at the time of writing.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when the next builder and fix agents write each file with the Edit or Write tool, with no self-report of a breach.

## Lessons

- A rule must name the forbidden forms. "Use the Edit tool" did not stop `cat >`.
- A self-report is evidence, not a check. Read the file yourself.
- The verifier must ask what the diff shows about how the content was made.
