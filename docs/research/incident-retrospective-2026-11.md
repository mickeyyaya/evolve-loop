# Incident retrospective: practice for one incident and for a wave, restart rules and the limits of LLM analysis (research, 2026-11)

- **Status:** research, 2026-11-30. It does not decide. The plan decides.
- **Plan:** not written yet. Its home is `docs/plans/incident-retrospective-2026-11.md`.
- **Earlier work:** [the issue-record research](issue-record-skills-2026-11.md), [the issue-record plan](../plans/issue-record-skill-2026-11.md), [the incident knowledge-base research](incident-knowledge-base-2026-11.md) and [its plan](../plans/incident-knowledge-base-2026-11.md). This dossier extends them and does not repeat them.
- **Skills that change:** [retro](../../skills/retro/SKILL.md), [issue-analyze](../../skills/issue-analyze/SKILL.md) and [issue-record](../../skills/issue-record/SKILL.md).
- **Sources:** the source report and its research notes, verbatim, are in [sources/2026-11-30-incident-retrospective-and-sop-practice/](sources/2026-11-30-incident-retrospective-and-sop-practice/). Section 11 adds the facts of that report that this dossier lacked on 2026-12-02.

Date: 2026-11-30. Method: we read one synthesized report and its four research notes of 2026-11-30, which come from live web searches and page reads. We also read the three skills that change and the `evolve issue` code. Each local claim names its file and line. Each outside claim has its link, as the notes cite it.

| Evidence label | Meaning |
|---|---|
| *Measured* | a number from a stated evaluation |
| *Vendor claim* | a statement of a vendor about its own product, with no independent check |
| *Preprint* | a paper that is not peer reviewed |
| *Search excerpt* | a fact seen only in a search summary, not on the primary page |
| *Secondary* | a fact from a third-party copy |
| *Synthesis* | our own inference |

## Table of contents

1. [Request and local evidence](#1-request-and-local-evidence)
2. [Practice for one incident](#2-practice-for-one-incident)
3. [Analysis across incidents](#3-analysis-across-incidents)
4. [Stop-the-line and restart rules](#4-stop-the-line-and-restart-rules)
5. [Action strength and effectiveness](#5-action-strength-and-effectiveness)
6. [Limits of LLM and agent root-cause analysis](#6-limits-of-llm-and-agent-root-cause-analysis)
7. [CI and test-host failure classes](#7-ci-and-test-host-failure-classes)
8. [Gaps](#8-gaps)
9. [Adopt or reject](#9-adopt-or-reject)
10. [Implications for evolve-loop](#10-implications-for-evolve-loop)
11. [Facts added from the source report](#11-facts-added-from-the-source-report)

## 1. Request and local evidence

The operator wrote on 2026-11-30:

> "I want to make sure all issues are going through the same static investigation and recovery process that recording all the traces and logs that justify and support our logics to fix the issue, it has to 100% reflect to the true and history."

The operator also asked for a retrospective at the wave level, with research, and for its first use on wave 194.

**Terms used throughout.**

- **Wave retrospective:** one review of all the records, signals and log rows of one wave, or of the window around one brake.
- **Mechanism class:** the cause of a failure, stated as a mechanism, for example "a test reads the host cache state".
- **Rhyme:** two incidents that differ in detail and share a mechanism class.
- **Intervention:** a controlled change that tests a claimed cause: a red-first test, a controlled rerun or a replay.
- **Red-first test:** a test that fails before the fix, passes after the fix, and fails again when the fix is reverted.
- **Brake:** the stop-the-line event that halts a wave.

| Id | Finding | Source |
|---|---|---|
| F1.1 | `issue-record` captures the evidence before a fix, because "The evidence goes away with the fix." | `skills/issue-record/SKILL.md:53`, `:99` |
| F1.2 | A small mistake that passes five tests gets one session-log row. A second row of one cause promotes it to a record. | `skills/issue-record/SKILL.md:30-38` |
| F1.3 | `issue-record` leaves a cycle FAIL to `retro`, and `retro` does not name a wave. The phase `incident-postmortem` runs inside one cycle. | `skills/issue-record/SKILL.md:26`; `grep -n -i wave skills/retro/SKILL.md` prints nothing; [issue-record research F1.3](issue-record-skills-2026-11.md#1-local-evidence) |
| F1.4 | `issue-analyze` uses Five Whys only as a first probe, and follows two chains when two causes act together. Step 7 proves the test red without the fix. The output has no field for rejected alternatives, the green and revert runs, or the step that decided the error. | `skills/issue-analyze/SKILL.md:27`, `:29`, `:35-44` |
| F1.5 | `retro` merges the lessons of its three workers by title, and can write each lesson to `.evolve/instincts/lessons/<slug>.yaml`. It names no provenance field and no step that demotes a lesson. | `skills/retro/SKILL.md:8`, `:26-27`; `grep -c -i 'provenance\|demote' skills/retro/SKILL.md` prints `0` |
| F1.6 | `evolve issue` has four verbs: `evidence add`, `check`, `render` and `list`. The bundle manifest keeps a `source_sha256` for each source. A record status is `open`, `fixed`, `verified`, `reopened` or `unverifiable`. | `go/cmd/evolve/cmd_issue.go:21-25`; `go/internal/incidentbundle/bundle.go:41`; `go/internal/incidentkb/check.go:186` |
| F1.7 | The effectiveness check of one record (`issue verify`, `issue due`) is designed and not started. | [incident knowledge-base plan](../plans/incident-knowledge-base-2026-11.md): D8, D9, §6.4, and the I9 row at line 264 |
| F1.8 | The synthesized report lists five observations of wave 194 ([§7 worked example](#worked-example-the-wave-194-observations)). Neither the report nor this dossier read the signals of the wave, so each observation is a claim to verify. | the synthesized report |

*Implication (synthesis):* the half for one incident exists: capture, a cause method, a hashed bundle and a status set. Three parts are absent: aggregation across a wave, fixed fields for it, and the check that a fix worked.

## 2. Practice for one incident

| Id | Finding | Source |
|---|---|---|
| P2.1 | Google defines five triggers before any incident: user-visible degradation over a threshold, any data loss, an on-call intervention, a long resolution and a monitoring failure. Any stakeholder can ask for a postmortem. | [SRE book](https://sre.google/sre-book/postmortem-culture/) |
| P2.2 | PagerDuty and Atlassian require a postmortem for each SEV-1 and SEV-2. PagerDuty holds the review meeting within 3 calendar days for SEV-1 and 5 business days for SEV-2. A three-tier scheme (full review, light review, log row) has one source only, a vendor blog. | [PagerDuty](https://docs.pagerduty.com/ops-guides/postmortem-best-practices/step-by-step); [Atlassian handbook](https://pages.eml.atlassian.com/rs/594-ATC-127/images/Atlassian-incident-management-handbook-.pdf); [OneUptime](https://oneuptime.com/blog/post/2026-07-30-postmortem-trigger-criteria/view) |
| P2.3 | Google checks each draft against five questions. Atlassian adds a Recurrence field: "Has this incident (with the same root cause) occurred before?" PagerDuty moves a postmortem through Draft, In Review, Reviewed and Closed. It fills the timeline before the analysis and the tickets. | [SRE book](https://sre.google/sre-book/postmortem-culture/); [Atlassian handbook](https://pages.eml.atlassian.com/rs/594-ATC-127/images/Atlassian-incident-management-handbook-.pdf); [PagerDuty](https://docs.pagerduty.com/ops-guides/postmortem-best-practices/step-by-step) |
| P2.4 | The timeline is evidence. PagerDuty requires a metric or a third-party source for each row, starts before the incident, and marks the facts found later. Google writes UTC times with milestone markers. | [PagerDuty](https://docs.pagerduty.com/ops-guides/postmortem-best-practices/step-by-step); [SRE book example](https://sre.google/sre-book/example-postmortem/) |
| P2.5 | Etsy spends 35–40 minutes of a 60-minute debrief on the timeline, and accepts only data without "conjecture, conclusion or opinion". It parks fixes until the room agrees on the timeline. A small group decides the fixes about two work days later ("soak time"). | [Etsy guide](https://extfiles.etsy.com/DebriefingFacilitationGuide.pdf) |
| P2.6 | Microsoft calls the incident chat "your best source of learning". Some activity logs flow only "from that point in time forward" and cannot be queried later. | [Microsoft Learn](https://learn.microsoft.com/en-us/training/modules/improve-reliability-failure/5-process) |
| P2.7 | PagerDuty says "there is no single root cause of major failure in complex systems". Allspaw argues that Five Whys forces a linear chain onto a sociotechnical system (search excerpt). Microsoft names four traps: "human error", counterfactual phrases, normative adverbs and mechanistic reasoning. | [PagerDuty](https://docs.pagerduty.com/ops-guides/postmortem-best-practices/step-by-step); [Allspaw](https://www.kitchensoap.com/2014/11/14/the-infinite-hows-or-the-dangers-of-the-five-whys/); [Microsoft Learn](https://learn.microsoft.com/en-us/training/modules/improve-reliability-failure/6-traps) |
| P2.8 | Atlassian puts a root cause "at the optimal place in the chain of events where making a change will prevent this entire class of incident". That is a choice of where to act. Only about 25% of over 1,800 VOID reports used RCA or named a root cause. | [Atlassian handbook](https://pages.eml.atlassian.com/rs/594-ATC-127/images/Atlassian-incident-management-handbook-.pdf); [VOID through InfoQ](https://www.infoq.com/articles/analyzing-incident-data/) |
| P2.9 | Actions follow the classes of Lueder and Beyer, and each is actionable, specific and bounded. Google requires one or more P0 or P1 bugs for each user-affecting outage. Atlassian gives "Priority Actions" an 8-week completion SLO in most cases. | [Atlassian handbook](https://pages.eml.atlassian.com/rs/594-ATC-127/images/Atlassian-incident-management-handbook-.pdf); [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf); [SRE Workbook](https://sre.google/workbook/postmortem-culture/) |
| P2.10 | incident.io gives a median of 7 days to close an action, over about 14,000 actions (vendor data). Google found that "outstanding P1 AIs have been open almost as long as outstanding P3 AIs", and calls lack of follow-up "the most common shortcoming". Google, Atlassian, PagerDuty and Etsy prescribe no later scheduled check that a fix stopped the recurrence. | [incident.io](https://incident.io/blog/where-does-the-time-go-after-you-resolve-an-incident); [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf) |

*Implication (synthesis):* the steps for one incident map onto `issue-record` and `issue-analyze` (F1.1 to F1.4). The weak links are follow-through and proof of effect, not the analysis method.

## 3. Analysis across incidents

| Id | Finding | Source |
|---|---|---|
| P3.1 | Google's fixed template "enables trend analysis": from 2010 to 2017, binary pushes started 37% of outages and configuration pushes 31%. Machine-readable fields let teams find "their most vulnerable systems". | [SRE Workbook, appendix C](https://sre.google/workbook/postmortem-analysis/); [SRE Workbook](https://sre.google/workbook/postmortem-culture/) |
| P3.2 | "We rarely repeat incidents, but we sometimes have incidents that rhyme." A review of one incident at a time overfits fixes and duplicates actions. The checklist asks if "'Rhyming' incidents and their action plans have been reviewed". | [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf) |
| P3.3 | Honeycomb held a meta-review after five incidents in ten days. By origin: 2 from a provider, 3 from its own changes, 0 from customers. The bad changes sat "at seams between different layers". The output was automated deploy checks with automatic rollback. | [Honeycomb](https://www.honeycomb.io/blog/incident-review-meta-review-august-2020) |
| P3.4 | Zalando ran a "map-fold" LLM pipeline over thousands of postmortems: five fixed fields, a short digest, then one pattern pass. Small models hallucinated with up to 40% probability, cut below 15% by strict prompts and curation. "Surface attribution error" stayed near 10%. Humans reviewed 100% of the first batches, then a 10–20% sample. | [Zalando](https://engineering.zalando.com/posts/2025/09/dead-ends-or-data-goldmines-ai-powered-postmortem-analysis.html) |
| P3.5 | Exact repeats are rare, so recurrence is counted by mechanism class. Google's sample policy plans a P0 item when one class of outage takes more than 20% of the error budget in a quarter. No source defines a standard recurrence window. | [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf); [Error Budget Policy](https://sre.google/workbook/error-budget-policy/) |
| P3.6 | VOID calls duration and severity "gray data". Most incidents resolve in under two hours, and duration does not correlate with severity, so MTTR is unreliable. VOID recommends SLOs, near-miss studies and the "costs of coordination". | [VOID through InfoQ](https://www.infoq.com/articles/incident-metrics-void/) |
| P3.7 | CAST defines the cause of a loss as "a safety control structure that did not prevent the loss". It asks each controller why its action made sense at the time. A controller fails when its process model "becomes inconsistent with the actual state of the process". | [CAST Handbook](https://psas.mit.edu/get_file.php?name=CAST_handbook.pdf) |
| P3.8 | CAST rejects "root cause seduction", names hindsight bias as a trap, and looks for "migration to states of higher risk". Its known cost is too many recommendations, which Leveson answers with priorities. No peer-reviewed comparison of CAST and Five Whys in software was found. | [CAST Handbook](https://psas.mit.edu/get_file.php?name=CAST_handbook.pdf) |
| P3.9 | Safety-II studies "how things usually go right": at a failure rate of 1 in 10,000, things go right 9,999 times. It asks reviewers to "focus on events based on their frequency rather than their severity". | [Hollnagel and others](https://www.england.nhs.uk/signuptosafety/wp-content/uploads/sites/16/2015/10/safety-1-safety-2-whte-papr.pdf) |
| P3.10 | Hochstein calls action items "a legible outcome", and argues that "more learning up-front will improve the quality of action items". | [Hochstein](https://surfingcomplexity.blog/2024/09/28/why-i-dont-like-discussing-action-items-during-incident-reviews/) |

*Implication (synthesis):* a wave fits two passes. A Safety-II breadth pass covers every event, weighted by frequency. A CAST depth pass covers the one to three dominant mechanisms. CAST fits a cause in a control loop, for example a retry policy that reruns a failure that is not transient.

## 4. Stop-the-line and restart rules

| Id | Finding | Source |
|---|---|---|
| P4.1 | Under Toyota's jidoka, the machine stops itself, or "the operator can stop the line by pulling the stop cord". The goal is "clearly detecting abnormalities and preventing them from recurring". | [Toyota](https://global.toyota/en/company/vision-and-philosophy/production-system/); [LEI](https://www.lean.org/lexicon-terms/andon/) |
| P4.2 | Google's sample policy halts "all changes and releases other than P0 issues or security fixes" until the service is back within its SLO. An incident that takes more than 20% of the four-week budget needs a postmortem with a P0 action. | [Error Budget Policy](https://sre.google/workbook/error-budget-policy/) |
| P4.3 | Cloudflare's "Code Orange: Fail Small" followed outages on 2025-11-18 and 2025-12-05 from configuration "deployed globally in seconds". It ended on 2026-05-01 with staged rollout, automatic rollback and a drill of more than 200 people. The claim that this "would have avoided" the outages is reasoned, not measured. | [Cloudflare plan](https://blog.cloudflare.com/fail-small-resilience-plan/); [Cloudflare completion](https://blog.cloudflare.com/code-orange-fail-small-complete/) |

*Implication (synthesis):* the three models agree. Work restarts when the outcome is back within its target, or when an engineered countermeasure is in place and exercised. No model restarts on "a fix PR merged".

## 5. Action strength and effectiveness

| Id | Finding | Source |
|---|---|---|
| P5.1 | NIOSH ranks controls: elimination, substitution, engineering, administrative, then PPE. The top three work "without significant human interaction". Administrative controls "require significant and ongoing effort". (Search excerpt.) | [NIOSH](https://www.cdc.gov/niosh/hierarchy-of-controls/about) |
| P5.2 | RCA² ranks actions in three tiers. Stronger: architectural changes and forcing functions. Weaker: training, new policies, warnings and double checks, because they "rely heavily on human memory". It requires one or more stronger or intermediate actions for each root cause. (Search excerpt.) | [IHI RCA²](https://www.ihi.org/library/tools/rca2-improving-root-cause-analyses-and-actions-prevent-harm) |
| P5.3 | Kellogg and others reviewed 302 RCAs with 731 proposed solutions at one medical center. Training (20%), process change (19.6%) and policy reinforcement (15.2%) led, and "multiple event types were repeated". It is one site, and the link to recurrence is the authors' interpretation. | [BMJ Quality & Safety](https://qualitysafety.bmj.com/content/early/2017/02/02/bmjqs-2016-005991) |
| P5.4 | Google avoids actions "that rely on changing human behavior rather than systems", and fixes the cause "as early as possible". | [SRE Workbook](https://sre.google/workbook/postmortem-culture/); [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf) |
| P5.5 | Cloudflare turned lessons into guards: staged configuration rollout with automatic rollback, and "Codex" rules that "are enforced via AI code reviews". Zalando credits automated IaC validation with a shield against 25% of later datastore incidents. | [Cloudflare completion](https://blog.cloudflare.com/code-orange-fail-small-complete/); [Zalando](https://engineering.zalando.com/posts/2025/09/dead-ends-or-data-goldmines-ai-powered-postmortem-analysis.html) |
| P5.6 | CAST requires feedback "to determine whether they were effective", and asks four questions after a later loss. The A3 "check" asks if the countermeasure reached the target "by how much and by when". | [CAST Handbook](https://psas.mit.edu/get_file.php?name=CAST_handbook.pdf); [LEI A3](https://www.lean.org/the-lean-post/articles/test-your-pdca-thinking-by-reading-your-a3-backwards/) |
| P5.7 | Google charts actions created against actions closed. In one burn-down, 20 actions were planned over 21 days, and the last closed on day 25. | [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf) |

| Strength tier | Software form (synthesis) | Example from the sources |
|---|---|---|
| Eliminate | Remove the hazardous path or dependency | Cloudflare removed circular dependencies |
| Substitute | Replace it with a safer mechanism | The last known good configuration, not a crash (Cloudflare) |
| Engineer | Presubmit check, merge gate, staged rollout, red-first test | Honeycomb deploy checks; Zalando IaC validation |
| Administrative | Runbook, checklist, freeze policy; an AI-review rule sits on the boundary | Cloudflare "Codex" rules |
| Weakest | Documentation, reminders, training | "Make sure engineer checks…" (Google anti-example) |

*Implication (synthesis):* an AI-review rule needs sampled audits, because Zalando measured about 10% attribution error in its own pipeline (P3.4). Two effectiveness signals follow. The guard fires on a replayed or seeded copy of the first trigger. The mechanism class does not recur in later batches.

## 6. Limits of LLM and agent root-cause analysis

| Id | Finding | Source |
|---|---|---|
| P6.1 | RCACopilot predicts a root-cause category, not a specific cause. On one year of Microsoft incidents it scored Micro-F1 0.766 and Macro-F1 0.533. *Measured.* | [Microsoft Research](https://www.microsoft.com/en-us/research/publication/automatic-root-cause-analysis-via-large-language-models-for-cloud-incidents); [ar5iv](https://ar5iv.labs.arxiv.org/html/2305.15778) |
| P6.2 | Meta's ranker put the true change in its top five for 42% of web-monorepo investigations. Meta withholds low-confidence answers, "sacrificing reach in favor of precision". *Measured.* | [Meta Engineering](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/) |
| P6.3 | On OpenRCA (335 failures, 68 GB of telemetry), the best agent of the paper solved 11.34%. *Measured.* | [OpenRCA, ICLR 2025](https://proceedings.iclr.cc/paper_files/paper/2025/file/d29b8d53678015079e1d245c023e49d2-Paper-Conference.pdf) |
| P6.4 | Datadog reports two failure modes of its own agent. In salience capture, loud upstream errors misled the summary. In a premature stop, the agent stopped at "a pod ran out of memory", which Datadog calls "superficially correct". *Vendor claim.* | [Datadog](https://www.datadoghq.com/blog/building-bits-ai-sre/) |
| P6.5 | incident.io grades an investigation only after closure, and marks the rest "Not scored". Rootly warns that "a tool that never says 'inconclusive' is guessing some of the time". | [incident.io docs](https://docs.incident.io/investigations/measuring-accuracy); [Rootly](https://rootly.com/ai-sre-guide/evaluate-ai-incident-management.md) |
| P6.6 | MAST defines 14 failure modes in three categories, applied to 1,642 traces. An o1-based judge matched the human labels with 94% accuracy (kappa 0.77). *Measured.* | [MAST](https://arxiv.org/html/2503.13657v3) |
| P6.7 | On Who&When, the best method found the responsible agent 53.5% of the time, and the decisive error step only 14.2% of the time. Full traces with their inputs improve attribution by up to 76%. *Measured.* | [Who&When, ICML 2025](https://arxiv.org/abs/2505.00212); [TraceElephant, ACL 2026](https://arxiv.org/abs/2604.22708) |
| P6.8 | ReplayRCA restores the state before the blamed step, puts in the proposed fix, and subtracts a placebo replay. Blame forced onto the last step cost a strong model 17.1 points. Causal Agent Replay notes that the step that executes a harmful action is usually not the step that decided on it. *Preprints.* | [ReplayRCA](https://arxiv.org/abs/2610.41025); [arXiv 2606.08275](https://arxiv.org/abs/2606.08275) |
| P6.9 | Reflexion improves results when external feedback drives the reflection (HumanEval pass@1 91% against 80%). Self-correction without external feedback can make accuracy worse. *Measured.* | [Reflexion](https://arxiv.org/abs/2303.11366); [Huang and others, ICLR 2024](https://arxiv.org/abs/2310.01798) |
| P6.10 | Claude Code loads the first 200 lines or 25 KB of its memory index. Its documentation says that memory and CLAUDE.md "aren't enforced configuration", and points to a PreToolUse hook to block an action. | [Claude Code docs](https://code.claude.com/docs/en/memory) |
| P6.11 | When a new task resembles a stored record, the agent copies it, and a wrong record makes it "replicate and even amplify these errors". MINJA injected memory records through queries alone, with 98.2% success; a 2026 follow-up calls its settings idealized. *Measured.* | [arXiv 2505.16067](https://arxiv.org/abs/2505.16067); [MINJA](https://arxiv.org/html/2503.03704v5); [arXiv 2601.05504](https://arxiv.org/html/2601.05504) |

*Implication (synthesis):* an LLM labels and folds failures near human agreement (P3.4, P6.6). A causal claim of an LLM stays a hypothesis until an intervention confirms it (P6.7, P6.8). In a code pipeline, the cheapest intervention is the red-first test. No source tests this exact protocol for retrospectives.

## 7. CI and test-host failure classes

| Id | Finding | Source |
|---|---|---|
| P7.1 | Google reported that about 1.5% of test runs were flaky, and that 84% of pass-to-fail transitions involved a flaky test (search excerpt). "Rerunning a test is only delaying the need to address the root cause of flakiness." Reruns cost an estimated 2–16% of CI compute (secondary). | [Google Testing Blog](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html); [SWE at Google](https://abseil.io/resources/swe-book/html/ch11.html); [GTAC transcript](https://rosetta.to/u/googletechtalks/gtac-2016-how-flaky-tests-in-continuous-integration) |
| P7.2 | A test is flaky when it passes and fails on the same code, and broken when it fails on every rerun. GitHub found 90% of flaky failures, up from about 25%, with three reruns: the same host, a clock moved forward, and another host. | [GitHub](https://github.blog/engineering/reducing-flaky-builds-by-18x/) |
| P7.3 | Slack cut test-job failures from 56.76% to 3.85%. Each mature system pairs quarantine with an owner and a deadline. | [Slack](https://slack.engineering/handling-flaky-tests-at-scale-auto-detection-suppression); [Uber](https://www.uber.com/blog/flaky-tests-overhaul/) |
| P7.4 | 46.5% of flaky tests are resource-affected (RAFT): their failure rate changes when CPU or memory is throttled. Flaky failures also cluster in the same runs ("systemic flakiness"). *Measured.* | [Silva and others](https://arxiv.org/pdf/2310.12132); [arXiv 2504.16777](https://arxiv.org/html/2504.16777) |
| P7.5 | Hermetic harnesses redirect HOME. Bazel sets HOME to a private `$TEST_TMPDIR`. Go's `cmd/go` script tests run with `HOME=/no-home`, a directory that does not exist, and a private GOPATH and TMPDIR. Git sets `GIT_CONFIG_NOSYSTEM=1`. | [Bazel test encyclopedia](https://bazel.build/reference/test-encyclopedia); [Go script README](https://go.dev/src/cmd/go/testdata/script/README); [git test-lib](https://opensource.apple.com/source/Git/Git-37/src/git/t/test-lib.sh.auto.html) |
| P7.6 | Go trims its build cache only by age: entries unused for 5 days, at most one scan in 24 hours. Nothing limits the total size. Processes on one machine share a cache safely through OS file locks. | [cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go) |
| P7.7 | golang/go#29561 asks for a size cap, after a 2.2 GB cache filled a 9.0 GB volume. It moved to the Go 1.28 milestone on 2026-11-25. In golang/go#76314, `DiskCache.Trim` blocked the go command for more than 20 minutes on macOS. The fix landed on the go1.25 branch on 2026-03-20. | [golang/go#29561](https://github.com/golang/go/issues/29561); [golang/go#76314](https://github.com/golang/go/issues/76314) |
| P7.8 | Go documents no behavior for a build in progress during `go clean -cache`. Third-party `GOCACHEPROG` programs offer a size cap. Two Gradle builds that share one user home fail with "Timeout waiting to lock". | [cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go); [gocacheprog](https://pkg.go.dev/github.com/vearutop/gocacheprog@v0.0.7); [gradle#8375](https://github.com/gradle/gradle/issues/8375) |
| P7.9 | Each `go test` sets `-p` and `-parallel` to GOMAXPROCS by default, so N concurrent runs oversubscribe the CPUs about N times. Three retries at each of three layers give 64 tries. Five layers of three retries multiply the load 243-fold. | [Go cmd docs](https://pkg.go.dev/cmd/go); [Google SRE](https://sre.google/sre-book/addressing-cascading-failures/); [AWS Builders' Library](https://builder.aws.com/content/3EumjoZascWd1oZiEgL8ORlv3qE/timeouts-retries-and-backoff-with-jitter) |
| P7.10 | Google retries only while the retry ratio stays below 10%, which cuts worst-case growth from nearly 3x to 1.1x. When "a large subset of backend tasks is overloaded, requests should not be retried". Admission control rejects work when active threads exceed the processors, and batch work is sheddable. | [Google SRE, Handling Overload](https://sre.google/sre-book/handling-overload/) |
| P7.11 | Go panics a test binary after 10 minutes by default. Go's builders scale the timeout for each environment, and a commit warns that scaled builders "may stop reporting tests that time out at the default value". No mainstream tool warns when a package nears its limit. | [Go cmd docs](https://pkg.go.dev/cmd/go); [x/build commit](https://go.googlesource.com/build/+/a3014a8eb681c5ac65e949ab4f91a1eb9785d41c%5E%21/); synthesis from the notes |

*Implication (synthesis):* many jobs that fail at once on one host show overload, not flakiness, and a retry feeds the overload (P7.4, P7.10). A test that fails only with this host's state is broken under that state, not flaky (P7.2).

### Worked example: the wave 194 observations

The table maps the observations of F1.8 onto the classes above, as the synthesized report does. No diagnostic has run yet. Each countermeasure is in the engineered tier (§5).

| Observation | Documented class | Deterministic diagnostic | Strongest countermeasure |
|---|---|---|---|
| A non-hermetic test failed across cycles on host cache state | Broken under this host state, not flaky (P7.2, P7.5) | Rerun with a private GOCACHE and HOME, and in a second worktree | A private GOCACHE and TMPDIR for each run, and an absent HOME |
| The shared cache grew between cleanups | Trim by age only, no size cap (P7.6, P7.7) | Free space on the GOCACHE volume for each cycle | One size-bounded trim before the wave, or a capped `GOCACHEPROG` (P7.8) |
| Retried floors caused verify-lock contention | Retry amplification (P7.9, P7.10) | Retries for each job against a 10% budget | Classify before a retry; one retry layer; no retry when many jobs fail |
| Console load added to the host overload | No admission control (P7.9, P7.10) | Runnable work against the core count | An admission check; console suites as sheddable work |
| The brake engaged | Stop-the-line (§4) | not applicable | Restart only on the conditions of R9 |

Read through CAST, the observations tell one story, and it is a hypothesis (synthesis). The harness treated the build cache as a pure function of the declared inputs. The floor-retry controller treated a failure that repeated under one host state as transient. No admission controller counted the work that each retry and each console suite added. The retrospective must prove or refute each link with an intervention. If the chain holds, the class fix is in the harness and the retry policy, not in more frequent cache cleanup.

## 8. Gaps

- No software dataset gives action completion rates, or recurrence by strength tier (P2.10, P5.3).
- No source defines a standard recurrence window or check window (P3.5).
- No peer-reviewed comparison of CAST and Five Whys in software was found (P3.8).
- No independent benchmark checks a commercial AI SRE product (P6.4, P6.5).
- No source evaluates the red-first protocol as a check on a claimed cause (§6).
- Go documents no behavior for a build in progress during `go clean -cache` (P7.8).
- No published guidance covers admission control for CI runs on one host (P7.10).
- This dossier did not read the signals of wave 194 (F1.8).

## 9. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| Five Whys as the method | reject | It follows one chain (P2.7); `issue-analyze` uses it only as a probe (F1.4). |
| Contributing factors, then a chosen point to act | adopt | P2.8 |
| Counterfactual prompts as findings | reject; keep them as design questions | P2.7 |
| A batch review of rhyming incidents | adopt | P3.2, P3.3 |
| MTTR as the success metric | reject | P3.6 |
| Full CAST on each incident | reject; CAST on the dominant mechanisms of a wave | P3.8; D6 of [the issue-record plan](../plans/issue-record-skill-2026-11.md) |
| Documentation or training as the only action | reject | P5.2, P5.3 |
| Lessons as memory text only | reject; each lesson points at its guard | P6.10, P6.11 |
| Retry until green | reject | P7.1, P7.10 |
| A full `go clean -cache` while builds run | reject; one scheduled trim between waves | P7.8 |

## 10. Implications for evolve-loop

This section restates the design table of the synthesized report as refinements R1 to R11. Code does each step that has a deterministic answer. The LLM proposes, and code checks each proposal for evidence and completeness.

| Id | Step | Code must | The LLM is allowed to | Fidelity check | Evidence |
|---|---|---|---|---|---|
| R1 | Start a wave retrospective. | Start on a brake. Start when one mechanism class has two or more records in a wave. Start when one class takes 20% or more of the cycles of the wave. | Nothing. | Log the trigger decision with its inputs. | [Google SRE](https://sre.google/workbook/error-budget-policy/); [Honeycomb](https://www.honeycomb.io/blog/incident-review-meta-review-august-2020); the "second row promotes" rule (`skills/issue-record/SKILL.md:38`) |
| R2 | Scope the batch completely. | List each WARN or INCIDENT signal, gate refusal, retry, brake and record in the window. Map each to a record, a log row, or an exclusion with a reason. | Nothing. | The event count equals the mapped count plus the excluded count. | [SRE book](https://sre.google/sre-book/postmortem-culture/); [Honeycomb](https://www.honeycomb.io/blog/incident-review-meta-review-august-2020) |
| R3 | Build one timeline from evidence only, with full traces. | Assemble UTC rows from the event logs, each with a manifest hash and a "known at the time" flag. At signal time, capture prompts, tool results, host load, free disk and lock waits. Append rows only. | Annotate rows. Propose an absent event, which enters only with its evidence. | Each row resolves to a sha256 in a bundle manifest. No row is edited or deleted. | [PagerDuty](https://docs.pagerduty.com/ops-guides/postmortem-best-practices/step-by-step); [Microsoft Learn](https://learn.microsoft.com/en-us/training/modules/improve-reliability-failure/5-process); [TraceElephant](https://arxiv.org/abs/2604.22708) |
| R4 | Put each record into fixed fields. | Enforce the trigger, mechanism class, origin, detection method and escaped control. Also enforce the MAST mode of an agent failure, the action type and the strength tier. Refuse an empty field. | Propose field values. | Schema validation, with flags for absent data. | [SRE Workbook](https://sre.google/workbook/postmortem-culture/); [Zalando](https://engineering.zalando.com/posts/2025/09/dead-ends-or-data-goldmines-ai-powered-postmortem-analysis.html); [MAST](https://arxiv.org/html/2503.13657v3) |
| R5 | Classify CI failures by rule, not by a read of the logs. | Rerun on the same host, with a fresh cache and HOME, and in another worktree. Compute the load, the fraction of the timeout, the retry ratio and the simultaneous failures. | Nothing. | Store the verdict with its inputs. | [GitHub](https://github.blog/engineering/reducing-flaky-builds-by-18x/); [RAFT](https://arxiv.org/pdf/2310.12132); [Google SRE](https://sre.google/sre-book/handling-overload/) |
| R6 | Fold incidents into themes as hypotheses. | Require each theme to cite two or more record ids and their rows. Verify that each cited id and test exists. | Write the digests and the pattern pass, the CAST control structure and the Safety-II "what went right" section. | An independent verifier seat reviews all themes at first, then a sample. | [Zalando](https://engineering.zalando.com/posts/2025/09/dead-ends-or-data-goldmines-ai-powered-postmortem-analysis.html); [CAST](https://psas.mit.edu/get_file.php?name=CAST_handbook.pdf) |
| R7 | Accept a cause only after an intervention, and record the rejected alternatives. | Run the red-first test before the fix, after the fix and on revert. For an environment cause, run the controlled rerun. Require the ruled-out alternatives with evidence. | Propose causal links, alternatives and the step that decided the error. | A cause is "confirmed" only with the hashes of the intervention output; else "hypothesis" or "inconclusive". | [ReplayRCA](https://arxiv.org/abs/2610.41025); [Datadog](https://www.datadoghq.com/blog/building-bits-ai-sre/); [incident.io](https://docs.incident.io/investigations/measuring-accuracy) |
| R8 | Rank actions by strength. | Validate an owner, a tracker item, a priority, a bounded end state, a type and a tier. Require an engineered or stronger action for each mechanism. Allow documentation only with an expiry and a stronger action. | Propose and word the actions. | Refuse a mechanism with only administrative or weaker actions. | [RCA²](https://www.ihi.org/library/tools/rca2-improving-root-cause-analyses-and-actions-prevent-harm); [Kellogg 2017](https://qualitysafety.bmj.com/content/early/2017/02/02/bmjqs-2016-005991); [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf) |
| R9 | Gate the restart after a brake. | Compute three conditions. Containment is in place. The countermeasure is merged, and its red-first test or drill passed. The recurrence monitor runs. | Nothing. | Refuse the restart while a condition is false. | [Toyota](https://global.toyota/en/company/vision-and-philosophy/production-system/); [Google SRE](https://sre.google/workbook/error-budget-policy/); [Cloudflare](https://blog.cloudflare.com/code-orange-fail-small-complete/) |
| R10 | Schedule the effectiveness check. | Query the recurrence of each mechanism class N waves later. Count the guard fires. Track the age of open actions, and actions created against actions closed. | Answer the four CAST questions when a class recurs. | "Effective" only after a window with zero recurrences and one or more guard fires or seeded replays. | [CAST](https://psas.mit.edu/get_file.php?name=CAST_handbook.pdf); [LEI A3](https://www.lean.org/the-lean-post/articles/test-your-pdca-thinking-by-reading-your-a3-backwards/); [Lunney, Lueder and Beyer](https://sre.google/static/pdf/login_spring17_09_lunney.pdf) |
| R11 | Promote a lesson only as enforcement. | Store the lesson with its record id, evidence hash and verifying test. Point the memory entry at the guard. Demote the lesson when a later failure contradicts it. | Draft the lesson text. | Refuse a lesson without a linked guard and a passed intervention. | [Claude Code docs](https://code.claude.com/docs/en/memory); [experience-following](https://arxiv.org/abs/2505.16067); [MINJA](https://arxiv.org/html/2503.03704v5) |

R10 extends the check of one record (F1.7) to a mechanism class. R3 and R7 use the `source_sha256` of the bundle manifest (F1.6).

### Two process rules

- **R12. A staged status workflow.** The wave retrospective moves through seven states: scoped, timeline frozen, analyzed, actions filed, restart gated, effectiveness verified and closed. It is a stricter form of the PagerDuty workflow (P2.3). Each transition is a deterministic check, as `evolve issue check` is for one record (F1.6). The actions state opens only after the timeline and the analysis are frozen, as in the "soak time" of Etsy (P2.5) and Hochstein (P3.10).
- **R13. Recurrence metrics, not MTTR.** Report four numbers for each wave: the recurrence of each mechanism class, the retry amplification, the age of open actions and the guard catches. Do not use MTTR, because VOID shows that it is unreliable (P3.6).

### Fidelity by construction

The requirement that a record reflect the true history 100% can hold only by construction (synthesis). Code captures the evidence when the signal fires, because some logs cannot be back-filled (P2.6, F1.1). The timeline is append-only and hash-linked, so a correction is a visible amendment, not a rewrite. A "known at the time" flag separates what responders saw from what they learned later, against hindsight bias (P3.8). Prose that paraphrases evidence cannot be 100% faithful. So the guarantee attaches to the hashed rows, and a check makes sure that each factual sentence cites a row.

### Three skill changes

| Id | Skill | Today | Change | Because |
|---|---|---|---|---|
| R14 | `retro` | It merges lessons by title, and writes lesson YAML with no provenance and no demotion (F1.5). | Merge by mechanism class. Give each lesson its record id, evidence hash, verifying test and guard. Let a later failure that contradicts it demote it. | Rhymes share a mechanism, not a title (P3.2). Lessons without provenance let errors spread (P6.11). |
| R15 | `issue-analyze` | It uses Five Whys only as a probe, follows two chains, and proves the test red without the fix (F1.4). | Add three output fields: the rejected alternatives with evidence; the intervention proof (red, green, red on revert, with hashes); the step that decided the error. | P6.4, P6.8. The intervention protocol is synthesis (§6). |
| R16 | `issue-record` | It has the five-test level and the "second row promotes" rule (F1.2). | Keep them as the severity tier and the recurrence trigger. The wave retrospective reads the session-log rows as Safety-II frequency data. | P2.2, P3.9 |

The plan must decide two questions that the sources leave open. How do the seven states of R12 join the record statuses of F1.6? How long is the check window of R10, when no source gives a standard length?

## 11. Facts added from the source report

On 2026-12-02 we compared this dossier with its source report, link by link and number by number. The facts below were in the report and not in this dossier. They do not change a refinement of section 10. Each one keeps the evidence label of the report, and the section number shows the topic that it extends.

| Id | Finding | Source |
|---|---|---|
| P11.1 | §2. Microsoft Azure publishes a first public review within about 72 hours of mitigation, and a final review within about 14 days. | [Microsoft Learn](https://learn.microsoft.com/en-us/training/modules/intro-to-azure-incident-readiness/5-after-an-incident) |
| P11.2 | §2. The learning-from-incidents camp adds a second axis: depth follows learning value. A large near miss gets the full toolkit, also with no customer impact. | [Howie guide](https://docs.pagerduty.com/ops-guides/howie-guide); [VOID through InfoQ](https://www.infoq.com/articles/analyzing-incident-data/) |
| P11.3 | §2. AWS keeps the Five Whys, but recommends a remediation for each answer in the chain, not only for the last answer. | [AWS Well-Architected OPS07-BP01](https://docs.aws.amazon.com/wellarchitected/latest/framework/ops07-bp01.html) |
| P11.4 | §2. Atlassian asks "how would you have cut the time in half?". The report keeps such counterfactual prompts only as design questions for the future, never as findings about responders. | [Atlassian handbook](https://pages.eml.atlassian.com/rs/594-ATC-127/images/Atlassian-incident-management-handbook-.pdf) |
| P11.5 | §2. A non-peer-reviewed analysis of 200 postmortems found follow-up data in 94 cases. In 63 of them, a third or more of the action items were never completed. Treat the figure as a signal, not a measurement. | [aws.plainenglish.io](https://aws.plainenglish.io/we-analyzed-200-production-incident-postmortems-heres-what-we-found-12d7b7f324b7) |
| P11.6 | §3. In the root-cause categories of Google from 2010 to 2017, software (41%) and development-process failure (20%) led. | [SRE Workbook, appendix C](https://sre.google/workbook/postmortem-analysis/) |
| P11.7 | §3. The postmortem repository of Google parses metadata: services affected, root-cause services, severity, detection mechanism and action-item type. Teams chart incidents for each month from these fields. | [SRE Workbook](https://sre.google/workbook/postmortem-culture/) |
| P11.8 | §3. The resilience team of Enova does the cross-incident work by hand. It slices "a universe of incidents" by quarter, product and technology. It notes that a deep investigation of single incidents is "difficult to scale". | [SREcon25](https://www.usenix.org/conference/srecon25americas/presentation/granda) |
| P11.9 | §4. The Cloudflare outage of 2025-11-18 lasted about 2h10m. The outage of 2025-12-05 lasted about 25 minutes and hit 28% of applications. The remediation work was "prioritized above all else". The break-glass drill was on 2026-04-07. | [Cloudflare plan](https://blog.cloudflare.com/fail-small-resilience-plan/); [Cloudflare completion](https://blog.cloudflare.com/code-orange-fail-small-complete/) |
| P11.10 | §6. AIOpsLab found agents good at detection and localization, but weak at root-cause diagnosis and mitigation. | [AIOpsLab](https://arxiv.org/html/2501.06706v1) |
| P11.11 | §6. A 2026 preprint audited RCA traces with a separate reverse-reasoning agent. It found a failure class "where a grounded chain existed but was not followed". *Preprint.* | [arXiv 2607.13548](https://arxiv.org/abs/2607.13548) |
| P11.12 | §6. Rules mined from those audits raised the Full Score from 14.10 to 35.90, against 24.36 for hand-written rules. The result covers one benchmark only. *Preprint.* | [arXiv 2607.13548](https://arxiv.org/abs/2607.13548) |
| P11.13 | §6. Commercial agents (Datadog Bits AI SRE, PagerDuty Paige, incident.io, Rootly) share one design. They make hypotheses, test each against telemetry, rank them by confidence and show what they ruled out. | [Datadog](https://www.datadoghq.com/blog/building-bits-ai-sre/); [PagerDuty](https://www.pagerduty.com/blog/ai/meet-paige-sre-agent/) |
| P11.14 | §6. None of these commercial agents has an accuracy that an independent party validated. *Vendor claim.* | [PagerDuty](https://www.pagerduty.com/blog/ai/meet-paige-sre-agent/) |
| P11.15 | §6. MAST experts built the taxonomy with an inter-annotator Cohen's kappa of 0.88. The 1,642 traces come from seven frameworks. *Measured.* | [MAST](https://arxiv.org/html/2503.13657v3) |
| P11.16 | §6. The most frequent MAST modes are step repetition (15.7%), reasoning-action mismatch (13.2%), unawareness of termination conditions (12.4%) and disobeying the task specification (11.8%). *Measured.* | [MAST](https://arxiv.org/html/2503.13657v3) |
| P11.17 | §6. The three verification modes of MAST together hold about a quarter of the failures. A high-level check against the task objective raised success by 15.6% on ProgramDev. *Measured.* | [MAST](https://arxiv.org/html/2503.13657v3) |
| P11.18 | §6. The MAST authors conclude that "sole reliance on final-stage, low-level checks is inadequate". | [MAST](https://arxiv.org/html/2503.13657v3) |
| P11.19 | §6. Devin proposes knowledge updates that a user edits or dismisses. | [Devin docs](https://docs.devin.ai/product-guides/knowledge) |
| P11.20 | §6. PagerDuty plans to push incident data to coding agents. *Vendor claim.* | [PagerDuty release](https://www.nasdaq.com/press-release/pagerduty-unveils-next-generation-operations-cloud-platform-spring-2026-release-2026) |
| P11.21 | §7. Google reported that 16% of its tests showed some flakiness. | [Google Testing Blog](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html) |
| P11.22 | §7. When a stable test turned flaky after a traceable code change, the cause was a production bug about one time in six. | [Google Testing Blog 2017](https://testing.googleblog.com/2017/04/where-do-our-flaky-tests-come-from.html) |
| P11.23 | §7. GitHub cut flaky red builds from about 1 commit in 11 to fewer than 1 in 200. | [GitHub](https://github.blog/engineering/reducing-flaky-builds-by-18x/) |
| P11.24 | §7. Slack learned that a filter on results hides failures. So it disables a test in code, through an automated PR that carries a ticket. | [Slack](https://slack.engineering/handling-flaky-tests-at-scale-auto-detection-suppression) |
| P11.25 | §7. The quarantine systems with an owner and a deadline of P7.3 also include the probabilistic flakiness score of Meta and Testopedia of Uber. | [Meta](https://engineering.fb.com/2020/12/10/developer-tools/probabilistic-flakiness/); [Uber](https://www.uber.com/blog/flaky-tests-overhaul/) |
| P11.26 | §7. Bazel forbids a test to depend on environment variables that are not listed. It makes the filesystem read-only outside the sandbox. | [Bazel test encyclopedia](https://bazel.build/reference/test-encyclopedia) |
| P11.27 | §7. Bazel warns that it "automatically falls back" to weaker sandboxes, unless a strict strategy is set. | [Bazel sandboxing](https://bazel.build/docs/sandboxing) |
| P11.28 | §7. The test infrastructure of Google fails any small test that touches the network or the disk. | [SWE at Google](https://abseil.io/resources/swe-book/html/ch11.html) |
| P11.29 | §7. The file locks of the Go cache make it safe for several processes on one machine, but not across machines. | [cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go) |
| P11.30 | §7. The Gitaly cache of GitLab grew to 10 GB and added more than 100 MB for each incremental build. GitLab then added a cleanup above a size threshold. | [gitaly#4392](https://gitlab.com/gitlab-org/gitaly/-/issues/4392); [MR 4765](https://gitlab.com/gitlab-org/gitaly/-/merge_requests/4765) |
| P11.31 | §7. The Go builders scale the test timeout with a multiplier for each environment (`GO_TEST_TIMEOUT_SCALE`), not with a global raise. | [Go commit](https://go.googlesource.com/go/+/7579867fece7e42b38d69eca202182f5de786390) |
| P11.32 | §7. Bazel maps test sizes to timeouts of 60, 300, 900 and 3,600 seconds. | [Bazel test encyclopedia](https://bazel.build/reference/test-encyclopedia) |
| P11.33 | §7. AWS sizes a timeout from observed latency. It chooses an acceptable rate of false timeouts, for example 0.1%, and uses the matching latency percentile. | [AWS Builders' Library](https://builder.aws.com/content/3EumjoZascWd1oZiEgL8ORlv3qE/timeouts-retries-and-backoff-with-jitter) |

*Implication (synthesis):* P11.12 and P11.17 support R7: a check from outside the analysis improves the result. P11.30 and P11.32 support a size cap on the shared cache and a timeout set from recorded durations, beside P7.6 and P7.11.
