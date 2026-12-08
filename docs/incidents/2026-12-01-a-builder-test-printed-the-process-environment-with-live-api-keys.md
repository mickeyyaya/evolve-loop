---
schema: incident-record/1
id: 2026-12-01-a-builder-test-printed-the-process-environment-with-live-api-keys
title: "A builder test printed the process environment, and the session transcript received live API keys"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: [test-output-never-prints-the-process-environment]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A builder test printed the process environment, and the session transcript received live API keys

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-12-01, during the build of the 10x slice T1a, a test failure message printed the whole environment of a child command. The environment held the live API keys of the user shell. So the values of the keys went into the tool output of the builder, and into the session transcript. No file in the repository holds them. The console asked the operator to rotate the keys.

The incident is mitigated. A guard test now refuses a test message that formats a whole environment, and it landed on local main in `c9914bd2ee`. Each of the 22 briefs that the console wrote after the incident (file times from 03:51Z) forbids an environment print.

The operator rotated every named key, and confirmed it on 2026-12-07. The rotation reason of the status is closed. The status stays `open` for one reason: the class fix, an allowlist environment for test children, is an open item (acceptance 2 of the item). The schema `incident-record/1` has no status word for "mitigated".

This record names each variable by its name only. It holds no value.

## Trigger and level

- **Trigger:** a test of the T1a builder (workflow `wf_53eb321b-23c`) printed the environment into the tool output. The console recorded a security incident at 03:49:05Z.
- **Impact:** the values of live API keys went into a session transcript. The console names the keys with these names only: BRAVE, GEMINI, GOOGLE, three HUNTER variables, three SERPAPI variables, SERPER and TAVILY.
- **Other names in the environment:** the decision row also names `CLAUDE_CODE_MESSAGING_TOKEN`. The operator rotated it too, and confirmed it on 2026-12-07.
- **Rotation:** the operator rotated BRAVE, GEMINI, GOOGLE, the three HUNTER variables, the three SERPAPI variables, SERPER, TAVILY and `CLAUDE_CODE_MESSAGING_TOKEN`. The operator gave no date of the rotation. The confirmation is dated 2026-12-07.
- **Level:** record. A secret left the process, and the operator must act.

## Timeline

The times are UTC on 2026-12-01. `fix.launched`, `decisions.tsv` and `items-pending/` are files in `scratchpad/console-queue/`, the work folder of the console. They are not in the repository.

| Time | Event | Evidence |
|---|---|---|
| 03:20 | The console starts the T1a build in `dev/cl-10x-t1a-local-floor-cap` from `2269acae41`. | `fix.launched`, row of 03:20:19Z |
| 03:20 to 03:49 | An `acsrunner` test of the builder fails. Its message prints the whole environment of a child command into the tool output. The exact time is not kept. | `decisions.tsv`, row of 03:49:05Z; the item summary |
| before 03:49 | The builder removes the print before the verifier runs. | the item summary |
| 03:49 | The console records the security incident and asks the operator to rotate the keys. | `decisions.tsv`, row of 03:49:05Z |
| 03:49 | The T1a build ends with PASS 5/5. | `fix.launched`, row of 03:49:13Z |
| 03:51 | The console writes the first build brief that forbids an environment print, `brief-10x-build-T3c.md`. | the file time of the brief |
| 04:10 | The console writes the item `test-output-never-prints-the-process-environment`. | `created_at` of `items-pending/test-output-never-prints-env.json` |
| 04:53 | The console starts the build of the guard (workflow `wf_ff383194-662`). | `fix.launched`, row of 04:53:47Z |
| 05:32 | The guard build ends with PASS 4/4. | `fix.launched`, row of 05:32:05Z |
| 08:23 | The console ships the unit `test-env-guard` locally as `278ef1e3c2`. | `fix.launched`, row of 08:23:06Z |
| 12:36 | Local batch 7 lands the unit with 12 other units. Local main is `c9914bd2ee`. | `decisions.tsv`, row of 12:36:13Z; `git log` |
| 2026-12-07 | The operator confirms that each named key and `CLAUDE_CODE_MESSAGING_TOKEN` is rotated. The date of the rotation is not given. | `decisions.tsv`, row of 2026-12-07 |

## Key logs

The output that held the keys is not copied here, because it holds the values.

```text
2026-12-01T03:49:05Z  SECURITY INCIDENT  T1a builder (wf_53eb321b-23c): an acsrunner test failure
message printed the full process environment into the subagent tool output (transcript). Inherited
env holds API keys: BRAVE, GEMINI, GOOGLE, HUNTER x3, SERPAPI x3, SERPER, TAVILY
(+ CLAUDE_CODE_MESSAGING_TOKEN). Not written to any file under W (builder). Operator asked to rotate.
```

Source: `decisions.tsv`, row of 03:49:05Z, trimmed and wrapped. It holds names only.

```text
2026-12-01T05:32:05Z  wf_ff383194-662 DONE  test env guard PASS 4/4: AST guard
TestNoTestPrintsAWholeProcessEnvironment; found 22 real sites, fixed 13 (9 indexed reads exempt)
```

Source: `fix.launched`, row of 05:32:05Z, trimmed.

```diff
-		t.Errorf("env missing K=v: %v", cmd.Env)
+		t.Errorf("env missing K=v among %d entries", len(cmd.Env))
```

Source: `git show c9914bd2ee -- go/pkg/phaseproto/subprocess_runner_test.go`. It is one of the 12 changed message lines.

## Root cause and contributing factors

- **Root cause 1, an assertion printed a whole environment:** the failure message of an `acsrunner` test in the T1a tree formatted `cmd.Env` whole. The item and the decision row both say this.
- **Root cause 2, test children inherit the full user environment:** a `go test` child gets each variable of the shell that started it. The keys were in that shell. This is the same class as gap G1 of the LLM isolation research, [finding F1.1](../research/llm-isolation-2026-10.md). That finding covers LLM children. Test children are not in that finding.
- **Contributing factor, no guard:** before `c9914bd2ee`, 12 message lines in 11 test files on main also formatted a whole environment. `git show --numstat c9914bd2ee` lists the 11 files.
- **Contributing factor, no rule in the brief:** the T1a brief, `brief-10x-build-T1a.md`, does not hold the words `os.Environ` or `printenv`. The first brief that holds the rule has the file time 03:51Z.
- **Not verified:** the name and the line of the test that printed. The builder removed the print before the verifier ran.
- **Not verified:** the count of fixed sites. The guard report says 13. The landed diff changes 12 message lines. The evidence does not explain the difference of one.

## Analysis

- No gate reads the transcript of a seat. So no gate can see a secret in a tool output.
- The guard reads the code of the tests. It stops a new print before a landing. It does not stop the first run of a new test inside a builder, because the output goes to the transcript at that run.
- So the guard and the brief rule lower the risk, but they do not remove it. Only an environment with no secret in it removes the risk. That is the allowlist environment of the item.
- A rule in a prompt is weak alone. On the same day, builders broke the "no `sed`" rule of their briefs six times (`decisions.tsv`, row of 08:38:13Z).

## Approaches taken

1. Rotate the keys of the named variables. This is an operator action. It is done: the operator rotated each named key and `CLAUDE_CODE_MESSAGING_TOKEN`, and confirmed it on 2026-12-07.
2. Forbid an environment print in each build brief. It is chosen, and it is in effect from 03:51Z.
3. Add an AST guard test over each `*_test.go` file. It is chosen, and it landed in `c9914bd2ee`.
4. Build the environment of each test child from an allowlist. It is the chosen class fix, and it is open in the item.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- `TestNoTestPrintsAWholeProcessEnvironment` in `go/test/structure/env_print_guard_test.go` parses each `*_test.go` file. It refuses a call of `t.Errorf`, `t.Fatalf`, `t.Logf`, `t.Error`, `t.Fatal`, `t.Log`, `fmt.Sprintf` or `fmt.Printf` whose arguments hold a whole environment.
- A whole environment is `os.Environ()`, `syscall.Environ()` or an `<x>.Env` selector. One indexed entry (`step.Env["K"]`) and a count (`len(cmd.Env)`) stay allowed.
- Its fixture tests are `TestEnvironmentPrintSites_RefusesAWholeEnvironmentAndAllowsOneNamedVariable` and `TestEnvironmentPrintSites_RefusesEachFormattingCallAndEachEnvironmentSource`.
- `treeReadingSelections` in `go/internal/repocontract/repocontract.go` lists the guard, so the scanner pack of each gate runs it.
- 12 message lines in 11 test files now print a count or one named entry.
- `docs/architecture/packages/test-structure.md` states the invariant and the reason.
- The unit landed as the empty commit `4b51c3bb01` and the change `c9914bd2ee`, both with the subject `evolve-branch cl/test-env-guard: integrate`.
- `ipcenv.GoTestEnv` drops each variable whose name ends in `_API_KEY`, `_TOKEN`, `_SECRET` or `_PASSWORD`, in any case. `acsrunner.RunIn` starts its `go test` child with it, so the child receives no credential variable.
- `ciparity.CIEnv` keeps only the names of `tierreuse.CIEnvAllowlist`, so the integration harness already passes no credential variable. a predicate in `go/acs/cycle2840/predicates_test.go` pins it.
- The predicates in `go/acs/cycle2840/predicates_test.go` prove the projection and the child of `acsrunner`.
- Closed: the operator rotated the keys, and confirmed it on 2026-12-07.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- No metric can count a secret in a transcript, because no gate reads the transcripts.
- The proxy is the guard. On 2026-12-02 on main `7bee2c019d`, the guard and its two fixture tests passed: 3/3 PASS.
- The effect is complete only when a test child receives no variable like `*_API_KEY`. Acceptance 2 of the item gives that test.

## Open follow-up

- The rotation is done and this record names it, as acceptance 3 of the item asks.
- Acceptance 1 of the item, the guard, is on main. Acceptance 2, the credential-free child of `acsrunner` and the integration harness, is done in cycle 2840.
- The guard follows one level only. It does not see an environment that a test assigns to a local variable and prints later. The guard report lists this as open.

## Lessons

- A rule in a prompt does not stop a leak. A code guard and an environment with no secret stop it. The guard is `TestNoTestPrintsAWholeProcessEnvironment`; the environment is the open item.
- A test message prints a count or one named value, never a whole environment. This is now an invariant of `docs/architecture/packages/test-structure.md`.
- A record of a leak names each variable, never its value.
