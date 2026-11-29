# Plan: a phase report claim must match a command that the phase ran

- **Status:** proposed, 2026-11-29.
- **Research:** none new. The facts come from the code on `origin/main` (ade3651) and from three outside sources. **Decision:** none. The rule adds one report grammar and does not change a hard-to-reverse interface.
- **Related:** [model-tier-policy-2026-10](model-tier-policy-2026-10.md), [internal-deliverable](../architecture/packages/internal-deliverable.md), [internal-phases-runner-verdict](../architecture/packages/internal-phases-runner-verdict.md), [internal-logfilter](../architecture/packages/internal-logfilter.md).
- **Inbox item:** `fast-tier-report-claims-need-an-external-check` (kind `feature`, routed `console-manual`, 2026-09-30).

## 1. Request

The inbox item gives the request. Its title is "Check fast-tier phase reports' success claims outside the fast model". Its summary says: "all eight Claude Haiku runs across three discipline wordings wrote a success claim for a platform they never ran into the report file, including runs whose same file said 'Not checked: Linux CI'." Its fix says: "Decide where fast-tier phase claims are checked: an evidence comparison of each report's verification claims against the commands in the phase's transcript, or a deeper-tier review of fast-tier reports that feed a decision."

The item has three acceptance rules:

1. The check catches a report claim that its run did not cover, before the ship uses it. The catch names the claim. A red test on a fixture report comes first.
2. A report whose claims all match what the phase ran passes unchanged.
3. The check runs outside the fast model.

## 2. Facts

**F1.1** No profile on `origin/main` defaults to the fast tier now. `TestNoTrackedProfileDefaultsToTheFastTier` fails on any `model_tier_default` of `fast` (`go/internal/profiles/operator_tiers_test.go:26`). `TestTheFormerFastPhasesKeepABalancedFloor` names the ten phases of the item and pins each at `balanced` (`go/internal/profiles/operator_tiers_test.go:69`). Example: `behavior-baseline` has `"model_tier_default": "balanced"` (`.evolve/profiles/behavior-baseline.json:8`).

*Implication:* the word "fast-tier" in the item is out of date. The risk stays, because the ten phases still run a small model (Flash High on `agy-tmux`, `.evolve/profiles/behavior-baseline.json:4`). The design must key on the ten phases, not on a tier label.

**F1.2** The report check today is structural. `verifyMarkdown` checks the required sections, the verdict, the grammars, the failure context and the challenge token (`go/internal/deliverable/deliverable.go:158-200`). It never compares a statement of the report with what the phase did.
*Implication:* a report with all sections and a false claim passes.

**F1.3** A grammar is the existing extension point for a content check. A phase declares a grammar name in `classify.grammars` (`go/internal/phasespec/phasespec.go:32`). The name must be in `grammarNames` (`go/internal/phasespec/validate.go:198-200`, checked at `validate.go:117`). A map binds each name to a check function of type `grammarCheck` (`go/internal/deliverable/grammars.go:14-24`). `verifyGrammars` turns each returned problem into a `bad_grammar` violation (`go/internal/deliverable/grammars.go:26-42`, called at `deliverable.go:174`).
One grammar exists today: `code-review-report`.

*Implication:* a new grammar needs no change to the dispatch path.

**F1.4** A violation already blocks a PASS. `selectVerdictBytes` sets `unverified` when the verification result is not OK (`go/internal/phases/runner/verdict/classify.go:39-52`). `applyShipGuard` then turns each verdict except FAIL, WARN and SKIPPED into FAIL (`classify.go:65-73`).
*Implication:* the enforcement path exists. The design does not touch `runner/dispatch.go` or `runner/verdict`, the two surfaces that the item names.

**F1.5** The phase transcript is a file in the workspace: `<phase>-stdout.log` (`go/internal/logfilter/logfilter.go:16-17`). For a stream-json CLI each tool call is a `tool_use` event with its input (`go/internal/logfilter/streamjson.go:126`). A plain-text pane has no structured command record, and the plain-text filter only removes noise and repeated lines (`go/internal/logfilter/plaintext.go:1-40`). The ten profiles route to `agy-tmux` first and `claude-tmux` second (`.evolve/profiles/behavior-baseline.json:4-7`).
*Implication:* one log format does not cover both CLIs. The check must work on a raw substring and use the structure only where it exists.

**F1.6** The contract of the grammar check has the phase name. `Contract.Phase` is a field (`go/internal/phasecontract/contract_registry.go:46-47`). `Roots` holds the workspace (`contract_registry.go:31-32`). `grammarCheck` takes `content` and `roots` only (`grammars.go:14`), so a check cannot find `<phase>-stdout.log` without a new argument.
*Implication:* the grammar signature needs the phase name.

**F1.7** Nine of the ten phases have a tracked phase spec and a tracked profile. `doc-sync` has a tracked profile and no tracked phase spec on `origin/main` (`git ls-files .evolve/phases/doc-sync` prints nothing).
*Implication:* the grammar cannot be declared for `doc-sync` until its spec exists. See open question Q2.

**F2.1** Outside, 2026-06: an arXiv study of "false success" in LLM agents finds that LLM judges do not catch it well. No judge exceeds 0.65 AUROC on tau2-bench, and simple classifiers over the API call sequence reach 0.95 AUROC on AppWorld. Source: [From Confident Closing to Silent Failure (arXiv 2606.09863, June 2026, v1 preprint)](https://arxiv.org/abs/2606.09863).
*Implication:* a check over the call sequence beats a model that reads the report.

**F2.2** Outside, 2023-10 (ICLR 2024): a model without outside feedback does not reliably correct its own reasoning. A code executor works as an outside verifier when the expected behavior is clear. Source: [Large Language Models Cannot Self-Correct Reasoning Yet (arXiv 2310.01798, October 2023)](https://arxiv.org/abs/2310.01798).
*Implication:* more discipline text for the same model is not a fix. This matches the item.

**F2.3** Outside, 2024: a weak self-verifier limits self-correction in small models. Source: "Small Language Models Need Strong Verifiers to Self-Correct Reasoning", ACL Findings 2024, found through the same search on 2026-11-29 ([aclanthology.org/2024.findings-acl.924](https://aclanthology.org/2024.findings-acl.924.pdf)).
*Implication:* a deeper-tier reader is a valid option but a costly one.

**F2.4** Outside, 2026: practitioner write-ups check each claimed effect against a real call in the trace. They note that a call in the trace does not prove the effect. Source: [Agent action hallucination (TestMu AI, 2026, undated page, read 2026-11-29)](https://www.testmuai.com/learning-hub/agent-action-hallucination/).
*Implication:* the trace check proves "the phase ran the command". It does not prove that the command passed. The design must say this in its limits.

## 3. Goals and non-goals

Goals:

1. A report claim for a condition that the phase did not run is a contract violation that names the claim.
2. A report with only backed claims passes with no change.
3. The check is code. It uses no LLM call.
4. It covers the nine phases that have a spec, and the tenth when its spec exists.

Non-goals:

- It does not prove that a command passed. It proves that the phase ran it (F2.4).
- It does not read free prose. A claim outside the claims table is out of scope (see D2 and the limits).
- It does not change `runner/dispatch.go`, `runner/verdict` or any profile tier.

## 4. Candidate designs

Score each criterion from 1 (poor) to 3 (good).

| Criterion | A: extract claims from prose, compare to the transcript | B: deeper-tier reviewer for each report | C: claims table in the report, code compares it to the transcript | D: stronger prompt text only |
|---|---|---|---|---|
| Catches the overclaim of the item | 1 | 3 | 3 | 1 |
| Runs outside the fast model | 3 | 3 | 3 | 1 |
| Works on a plain-text pane and on stream-json | 2 | 3 | 2 | 3 |
| Cost per phase run | 3 | 1 | 3 | 3 |
| Size of the change | 1 | 1 | 2 | 3 |
| Testable red first on a fixture | 1 | 1 | 3 | 1 |
| Total | 11 | 12 | 16 | 12 |

- **A.** Code reads the prose of the report and finds statements such as "tested on Linux". It needs a claim extractor for free text. A false negative is silent, and a false positive blocks a good report. The item itself says the model wrote "Not checked: Linux CI" in the same file as the claim, so prose has both statements.
- **B.** A deeper-tier seat reads the report and the transcript. It catches non-mechanical claims. It adds one seat run for each of ten phases, a new profile and a new routing entry. Its verdict is an LLM judgment, so a fixture test cannot prove it. F2.1 says that judges are weak on this task.
- **C.** The contract asks for one section, `## Verification Claims`, a table of rows. Each row has a claim, a scope and the command that backs it. Code parses the table and checks that each command appears in the transcript. The weak model fills a fixed shape. It does not write free prose that code must interpret.
- **D.** More discipline text. The item records that three wordings failed, and F2.2 predicts it.

**Pick C.** It is the only design that scores 3 on the acceptance rules of the item. The catch names the claim, it runs in code, and a fixture proves it red first. B stays as a later layer for claims that no command backs (Q1).

## 5. Decisions

A worked example. A `runbook-draft` report has this row:

```
| Claim | Scope | Command |
|---|---|---|
| The runbook steps run clean | linux | `make test-linux` |
```

The transcript `runbook-draft-stdout.log` holds `go test ./...` and no `make test-linux`. The grammar returns this problem: `claim "The runbook steps run clean" (scope linux) names command "make test-linux", which the transcript does not hold`. The phase gets a `bad_grammar` violation. The verdict cannot be PASS (F1.4).

| Id | Decision | Because (findings) | Rejected options and why |
|---|---|---|---|
| D1 | Add the report grammar `evidence-claims`. Register it in `grammarNames` and bind its check in `grammars`. | F1.3, F1.4 | A change in `runner/dispatch.go` or `runner/verdict`: the grammar path reaches the same verdict guard with no change to a protected surface. |
| D2 | A phase that declares the grammar must write `## Verification Claims`. The table has the columns `Claim`, `Scope` and `Command`. A claim without a command is a violation. | F1.2, F2.1, design C | Prose extraction (A): silent misses and false blocks. |
| D3 | A claim row passes when its command, after the clean-up of ANSI codes and the collapse of white space, is a substring of the transcript. For a stream-json log, the match uses the input of `tool_use` events only. | F1.5, F2.4 | Match on the whole log for every format: the model can quote the command in its own text and so pass the check. |
| D4 | A scope that also appears in a `Not checked` line of the report is a violation named `contradicted_claim`. | F1.1 and the item summary: the same file said "Not checked: Linux CI". | Ignore the line: the exact failure of the item passes. |
| D5 | `grammarCheck` takes the phase name as a third argument. `verifyGrammars` passes `c.Phase`. The check reads `<workspace>/<phase>-stdout.log`. A missing log is a violation, not a pass. | F1.5, F1.6 | A field `Phase` on `Roots`: `Roots` is built in many places, and the contract already has the name. Pass on a missing log: a phase with no transcript can claim anything. |
| D6 | Stage the rule as the `RequireFailureContextPhaseIO` rule is staged (`go/internal/deliverable/deliverable.go:177`): shadow first (the violation is a warning). Enforce after five clean cycles of each phase and a reviewed list of the shadow catches. | F1.4, and the operator rule: a verified shadow record comes before enforcement | Enforce at once: a log-format miss on `agy-tmux` blocks ten phases in one wave. |
| D7 | The check proves "ran", not "passed". The report column `Result` is out of scope. The limit goes in the grammar doc comment of the package note. | F2.4 | Parse the exit status from the log: a plain-text pane has no stable exit marker (F1.5). |

*Consequence of D2:* a weak model must produce a table. The contract section check already forces a section (`deliverable.go:159-161`), so a missing table is a `missing_section` violation with a repair message, the same as today.

*Consequence of D3:* on a plain-text pane the model can still print a command in its own text. The check cannot tell that from a run. See Q3.

*Condition that changes the decision:* the shadow record shows more than 5 percent false blocks on `agy-tmux` panes. Then add a structured command record for that CLI (Q3) before enforcement.

## 6. Components

Each component has a red test first. The test names are proposed. A builder must create them.

| Id | Component | Red test first | Acceptance |
|---|---|---|---|
| C1 | Package `go/internal/claimcheck`: `Parse(report string) ([]Claim, []string)` for the table and the `Not checked` lines; `Check(claims, transcript, notChecked) []string`. | `TestCheck_NamesTheClaimWhoseCommandTheTranscriptLacks`; `TestCheck_PassesWhenEveryCommandIsInTheTranscript`; `TestCheck_ContradictedScopeIsNamed`; `TestParse_RowWithoutACommandIsAProblem` | Item rules 1 and 2 on a fixture. A mutant that skips the substring test fails the first test. |
| C2 | Transcript reader in `claimcheck`: strip ANSI, collapse white space; on a stream-json log, collect the `tool_use` inputs only. | `TestTranscript_StreamJsonCountsToolInputsNotAssistantText`; `TestTranscript_PlainPaneMatchesRawText` | A command that only the assistant text quotes does not back a claim on a stream-json log. |
| C3 | Grammar `evidence-claims`: add the name to `grammarNames` (`validate.go:198-200`); bind the check in `grammars` (`grammars.go:16`); give `grammarCheck` the phase argument and pass `c.Phase` in `verifyGrammars` (`grammars.go:26`). | `TestVerify_EvidenceClaimsGrammar_MissingLogIsAViolation`; `TestVerify_EvidenceClaimsGrammar_OverclaimIsBadGrammar` | `deliverable.Verify` returns `OK=false` and a `bad_grammar` violation that names the claim. The existing `code-review-report` tests still pass. |
| C4 | Declare the grammar and the section in the phase specs of the nine phases. Add `Verification Claims` to `classify.require_sections`. Add the claims table rule to each `agent.md` output contract. | `TestTenFormerFastPhasesDeclareTheEvidenceClaimsGrammar` (a list of the ten names, as `operator_tiers_test.go:72-73` does); the test fails for `doc-sync` until Q2 is closed | A phase spec that names an unregistered grammar fails `unregisteredGrammars` (`validate.go:117`). |
| C5 | Stage control for D6: shadow turns each `bad_grammar` of this grammar into a warning diagnostic. | `TestEvidenceClaims_ShadowStageDoesNotBlockPass`; `TestEvidenceClaims_EnforceStageBlocksPass` | In shadow, the verdict stays PASS and one warning names the claim. In enforce, `applyShipGuard` gives FAIL. |
| C6 | Journey test through the verdict engine with a fixture workspace: report with an unbacked Linux claim, transcript with only a macOS command. | `TestVerdictEngine_OverclaimingFastPhaseReportCannotPass` | The response verdict is FAIL and the diagnostics hold the claim text (item rule 1, end to end). |

## 7. Order

1. C1 and C2. They are pure functions and need no wiring.
2. C3. It makes the grammar real and keeps the old grammar test green.
3. C5, then C6. They prove the stage rule and the end-to-end block.
4. C4. Declare the grammar last, so that no phase needs the table before the check exists.
5. Run the wave in shadow. After the record of D6, set the stage to enforce through the operator route for gate configuration. A console change to a gate setting needs the operator.

## 8. Verification

- Before: a fixture report with an unbacked Linux claim passes `deliverable.Verify` (F1.2).
- After: the same fixture returns `OK=false` and the problem text names the claim and its command.
- Regression: a fixture report with all backed claims passes with no violation.
- Mutant check: delete the substring test in C1. `TestCheck_NamesTheClaimWhoseCommandTheTranscriptLacks` must fail.
- Live check: in the shadow wave, count the warnings for each phase. A warning on a good report is a false block. Record the count in the health readings.

## 9. Risks

| Risk | Control |
|---|---|
| A plain-text pane quotes a command without a run (D3, Q3). | Shadow stage and the 5 percent rule of D6. |
| The weak model leaves out the table, so the phase fails often. | The `missing_section` repair message tells it the shape. C4 puts a worked row in each `agent.md`. |
| A command differs in spacing or quote style from the log. | C2 collapses white space. A command written in two lines is a known miss (Q4). |
| The grammar signature change touches the one existing grammar. | C3 keeps the old tests as the regression guard. |
| `deliverable` may be on a protected surface. | Run `evolve acs protectedsurface` before the build. If it is protected, route the change through the operator route. |

## 10. Open questions

- **Q1.** Does a deeper-tier reader (design B) check the claims that no command can back, such as "the text is accurate"? Decide after the shadow record. Not part of this plan.
- **Q2.** `doc-sync` has a profile and no tracked phase spec (F1.7). Does the spec live in the runtime plane only, or is it missing? The builder must check, and file an item if it is missing.
- **Q3.** Does `agy-tmux` write a structured command record anywhere? If it does, D3 must read it, not the pane text. This design does not know.
- **Q4.** Must a claim command with a line break match? This design says no.
