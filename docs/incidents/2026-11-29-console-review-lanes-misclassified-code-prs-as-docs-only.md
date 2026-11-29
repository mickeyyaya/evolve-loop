---
schema: incident-record/1
id: 2026-11-29-console-review-lanes-misclassified-code-prs-as-docs-only
title: "Console review lanes misclassified 14 of 18 code PRs as docs-only because grep -v returns 1 in the console shell"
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

# Console review lanes misclassified 14 of 18 code PRs as docs-only because grep -v returns 1 in the console shell

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-11-29 the console review lanes tested `git diff --cached --name-only $MB | grep -qv '\.md$'` to find a docs-only diff. In the console shell, `grep` is a shell function that runs ugrep 7.8.4. Its `grep -v` returns exit status 1 when any input line matches the pattern, even when it prints the other lines. POSIX grep returns 0 when it selects a line. So the test said "docs-only" for a diff that held code files.

14 of 18 code PRs in two lanes were classed docs-only. They got a docs-review seat and no floor. No PR shipped from the misclass, because the commit gate does not accept a docs-review seat for a code diff. The lanes now count non-Markdown files with `/usr/bin/grep -cv` and test the count. The 14 PRs were reviewed again.

## Trigger and level

- **Trigger:** the M4 PR showed `docs=1`. Its diff held 27 code files and 3 Markdown files, so it cannot be docs-only.
- **Impact:** 14 of 18 code PRs in two lanes got the wrong review path. The review work for these PRs ran again. No wrong code landed.
- **Level:** record. A check of the console gave a wrong answer for a class of inputs. Only the commit gate stopped the effect.
- **Not verified:** the lane names, the PR numbers of the 14 PRs and the commit that changed the test. This record does not hold them.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| not recorded | The review lanes run `git diff --cached --name-only $MB \| grep -qv '\.md$'` to set the docs-only flag. | the facts given to the writer |
| not recorded | 14 of 18 code PRs in two lanes get `docs=1`, a docs-review seat and no floor. | the same |
| not recorded | The M4 PR (27 code files, 3 Markdown files) shows `docs=1`. The console sees the contradiction. | the same |
| not recorded | The console traces the flag to the exit status of `grep -v`. The lanes switch to `/usr/bin/grep -cv` and a count test. The 14 PRs get a new review. | the same |

The times are not recorded in any file that the writer can read.

## Key logs

The console reproduced the fault in its own shell on 2026-11-29. In that shell, `type grep` reports a shell function from the Claude Code shell snapshot, and `grep --version` reports ugrep 7.8.4.

```text
printf 'a.go\nb.md\n' | grep -qv '\.md$'; echo $?          # 1 (ugrep function, wrong)
printf 'a.go\nb.md\n' | /usr/bin/grep -qv '\.md$'; echo $? # 0 (POSIX grep, right)
printf 'a\nb\n' | grep -v 'a' >/dev/null; echo $?          # 1: one line matches
printf 'a\n' | grep -v 'b' >/dev/null; echo $?             # 0: no line matches
```

The output lines of `grep -v` are right in each case. Only the exit status is wrong, and only when one or more input lines match the pattern. A subagent shell does not load the snapshot function, so the same commands return 0 there.

## Root cause and contributing factors

- **Exit status of `grep -v` in the console shell:** the shell function `grep` runs ugrep 7.8.4. For `-v`, it returns 1 whenever any input line matches the pattern, even when it prints the other lines. POSIX grep returns 0 when it selects a line. `/usr/bin/grep -v` returns 0.
- **Branch on an exit status:** the lane code used `grep -q` with `-v` and branched on the status. With a mixed diff (`a.go`, `b.md`), the status was 1, so the test read "no non-Markdown line" and set `docs=1`.
- **Same cause, same flag:** the status does not depend on the number of Go files. A diff with at least one `.md` file and at least one code file gives status 1 in the console shell. A diff of code files only gives status 0, so the misclass hit mixed diffs. This is an inference from the rule above. It is not verified against the 14 PRs.
- **Barrier that held:** the commit gate does not accept a docs-review seat for a code diff. It refused the wrong seat, so no PR shipped.

## Analysis

The test was correct under POSIX grep and wrong under the console function. No test ran the lane check in the console shell. The class of the defect is a command whose exit status differs between two implementations. The fix removes the exit status from the decision. A count is the same in both implementations.

The commit gate worked as the second barrier. A lane that sets the wrong flag still costs a second review round for each PR. So the lane fix is needed, even when the gate holds.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Count non-Markdown files with `/usr/bin/grep -cv` and test the count | The decision does not depend on an exit status of `-v` | Yes |
| Branch on `grep -qv` with the shell function | Wrong for mixed diffs in the console shell | No |
| Review the 14 PRs again | Each PR gets its correct seat and floor | Yes |
| Rely on the commit gate to refuse a docs-review seat for a code diff | Stopped every shipment, but late and at a cost | Kept as a second barrier only |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The review lanes count non-Markdown files with `/usr/bin/grep -cv` and test the count.
- The 14 misclassified PRs were reviewed again.
- Open: no test runs the lane check in the console shell. No item exists for it at the time of writing.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when each code PR of the next swarm shows `docs=0`, and a mixed diff keeps its floor.

## Lessons

- Never branch on a `grep -v` exit status in console shell code. Count the lines with `/usr/bin/grep -cv` and test the count.
- Call `/usr/bin/grep` by its full path in console code that decides a gate or a review path.
- A flag that says "docs-only" needs a check against the diff: a diff that holds code files cannot be docs-only.
