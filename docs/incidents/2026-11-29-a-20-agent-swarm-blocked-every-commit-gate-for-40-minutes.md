---
schema: incident-record/1
id: 2026-11-29-a-20-agent-swarm-blocked-every-commit-gate-for-40-minutes
title: "A 20-agent console swarm drove the host load to 112 and blocked every commit gate for over 40 minutes"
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

# A 20-agent console swarm drove the host load to 112 and blocked every commit gate for over 40 minutes

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-11-29 the operator asked for at least 10 and at most 20 parallel agents on the console. The swarm drove the host load average to 112. Each commit gate waited for a load below 28, so every gate waited for more than 40 minutes. The console fixed both parts. Builders and verifiers stay at 4 or fewer. A gate now waits for a load limit that depends on what it runs.

## Trigger and level

- **Trigger:** the operator message at 08:27Z ("at least 10 subagents ... maximum 20") and the later fleet request ("fleet set to at least 20 subagents"). The load readings come from the console tracker notes.
- **Impact:** ships waited. The serial gate chain `be4s10uwq` waited for a load below 28. Round 3 ran at load 110 to 127 (tracker notes of 09:50Z and 11:10Z).
- **Level:** record. One policy (a fixed load limit) and one load (the swarm) together stopped all ships for more than 40 minutes.
- **Not verified:** the start and end time of the 40 minutes, and the gate log. The figures come from the console note `feedback_console_ship_runs_ci_floor`. The gate code that waits for the load is console-side and is not in `origin/main`. I found no load wait in `go/` outside `go/internal/hostpressure/reader.go`, which only reads load, memory and swap.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 08:27 | The operator asks for a swarm of 10 to 20 agents. Workflow `w7d5v75qj` starts with a limiter of 20. | the tracker note of 08:27Z |
| 09:50 | Round 3 (`w6osc6unc`) starts with a limit of 10 and 4 heavy agents. The serial gate chain `be4s10uwq` waits for load below 28. | the tracker note of 09:50Z |
| 11:10 | Round 3 of the next workflow (`w8lnzndv6`, limit 24, 14 heavy) runs at load 110 to 127. | the tracker note of 11:10Z |
| during the swarm | The load peak is 112. Each gate waits more than 40 minutes. | the console note `feedback_console_ship_runs_ci_floor` |

## Key logs

Source: the console notes. The gate log itself was not kept.

```text
swarm round 3 (limit 24, heavy 14): load 110-127
gate wait: load < 28 required; observed 40-110 for 40+ minutes
cmd/evolve suite: 10m timeout at load 44
```

## Root cause and contributing factors

- **Root cause:** the agent limit (20 and more) was above what the host can run when many of the agents build and test Go. Each builder runs a test suite, and the suites multiply with the agent count.
- **Contributing factor:** the gate used one fixed limit, 28. The limit protects the suites that time out under load (`go/cmd/evolve` timed out at load 44, with a 10 minute limit). A gate whose staged diff does not touch these packages does not need it.
- **Contributing factor:** the swarm had no split between heavy agents (builders, verifiers) and light agents (triage, docs, readers). All of them counted the same against the limiter.

## Analysis

Two controls disagreed: the operator raised the number of agents, and the gate protected the host with a fixed limit. Nothing connected them, so the swarm filled the host and the gate never opened. The gate protects the right thing but at the wrong grain. The suites that fail under load are few; a gate that runs other suites can run earlier.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Keep 20 agents and wait for the load to fall | Gates wait without end while the swarm refills the pool | No |
| Raise the fixed gate limit | Risks timeouts of `cmd/evolve` and `core` under load | No |
| Cap builders and verifiers at 4 with an inner limiter; fill the rest of the pool with triage, docs and reading agents | Keeps the load low and the pool large | Yes |
| Wait by tier: a gate whose staged diff touches `go/cmd/evolve` or `go/internal/core` waits for load below 28; any other gate runs at load below 60 | Gates for light changes pass during a swarm | Yes |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- The tiered wait and the cap of 4 heavy agents are in the console note `feedback_console_ship_runs_ci_floor` and in the swarm workflow. The gate code is outside the repository, so I cannot cite a path:line.
- Regression test: none that I found. Mark the coverage row as no test yet.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- Not measured. A check will compare the gate wait time of a swarm round before and after the tiers.

## Lessons

- A limit on agents and a limit on the host load need one owner. State the heavy agent limit next to the gate limit.
- Set a protective limit by what the gate runs, not by one number for all gates.
- Count heavy and light agents apart in a swarm limiter.
