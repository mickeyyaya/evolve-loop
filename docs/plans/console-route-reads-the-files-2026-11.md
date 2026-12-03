# Plan: the console route reads the declared files, not the kind or the free text

- **Status:** proposed, 2026-11-29.
- **Research:** the review of the console backlog (finding ids F7.3 and F7.6) is in `docs/research/console-backlog-review-2026-11.md` on the branch `origin/docs/console-backlog-review` (commit `f6626a70a`). That file is not on `origin/main` yet, so this plan restates each fact that it needs. **Decision:** no ADR. The change is a rule inside one function, and a later commit can undo it with no data change.
- **Related:** [console work: build only what a lane cannot build](console-build-or-route-2026-11.md) (this plan fixes one cause of its "console route with no checked fact" count) and [the inbox classifier tiers](inbox-classifier-room-2026-11.md).
- **Inbox item:** `console-route-derivation-reads-the-files-not-the-kind-or-free-text`.

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Verification](#8-verification)
9. [Risks](#9-risks)
10. [Open questions](#10-open-questions)

## 1. Request

The console filed the item on 2026-11-19 with this title: "the console route holds unprotected pipeline-kind items and free-text matches off the lanes". Its fix text says: "Design first (design review before build)."

A worked example. The item `ci-macos-fixed-parallelism` has `kind:pipeline-repair` and edits only CI files. No file of the item is on the protected surface, and a lane can build it. Today `ConsoleRouted` holds it on the console, because of its kind. The lanes starve while the console queue grows.

Terms used throughout:

- **Console route.** The state of an item that only the operator console builds. `inboxbatch.ConsoleRouted` decides it.
- **Declared surface.** The paths in the `files[]` field of an item, after `declaredTokens` reads them.
- **Mentioned path.** A path that the scanner finds in the free text of an item.
- **Untrusted-text item.** An item whose text comes from an outside source, such as a fetched changelog.

## 2. Facts

| Id | Fact | Source |
|---|---|---|
| F2.1 | Each item with a kind that starts with `pipeline-` is console-owned. No file check runs first. | `go/internal/inboxbatch/consoleroute.go:57-61` |
| F2.2 | The kind rule runs before the file rule. A kind match skips the protected-file check for the route. | `go/internal/inboxbatch/consoleroute.go:31-35` |
| F2.3 | When `files[]` is empty, the scan of the free text decides the route. One match of a protected path routes the item to the console. | `go/internal/inboxbatch/consoleroute.go:77-84` |
| F2.4 | A protected path in `files[]` or `protected_files[]` is a binding fact. `route:lane` cannot relax it. | `go/internal/inboxbatch/consoleroute.go:72-75`, `:41-42` |
| F2.5 | `HasDeclaredSurface` counts a console-owned kind as a declared surface. `retrofile` and `inbox lint` read it. | `go/internal/inboxbatch/item.go:112-115`, `go/internal/retrofile/retrofile.go:120`, `go/internal/cli/inboxcmd/cmd_inbox.go:276` |
| F2.6 | The practice watch writes `kind:research`, `origin:cycle` and `injected_by:practice-watch:<id>`. Its text holds a fetched outside source. It declares `files[]`. | `go/internal/practicewatch/item.go:23`, `:84-86`, `:76-77` |
| F2.7 | The loop halt writes `kind:pipeline-repair` with `connects_to` and no `files[]`. `retrofile` sets the same kind when an item has no declared surface. | `go/cmd/evolve/cmd_loop_escalation.go:165-169`, `go/internal/retrofile/retrofile.go:120-122` |
| F2.8 | One caller passes a nil protected predicate to `PartitionConsole`. | `go/internal/core/triage_lane_menu.go:20-23` |
| F2.9 | A test row fixes today's rule. A `pipeline-repair` item with no files must console-route. Another row fixes `HasDeclaredSurface` for that kind. | `go/internal/inboxbatch/consoleroute_test.go:110-118`, `:169-178` |
| F2.10 | On 2026-11-19 the review of 280 console items found 35 that a lane can build. The review names F7.3 (kind) and F7.6 (free text) as causes. | `origin/docs/console-backlog-review`, section 7 (not on `origin/main`) |

*Implication of F2.1 and F2.2:* the kind is a proxy for the real question, "does a lane have the authority to edit these files?". The protected manifest answers that question with a fact. The proxy over-routes.

*Implication of F2.6:* the text of an outside source reaches the route decision through F2.3. A pasted changelog that names `.claude/settings.json` routes the item to the console. The text came from outside, so it must not decide the route.

*Implication of F2.5 and F2.9:* a change to `consoleKindDerivation` alone also changes `HasDeclaredSurface`, and so changes `retrofile` and `inbox lint`. The design must keep those two readers apart.

## 3. Goals and non-goals

Goals:

1. A `pipeline-*` item whose declared files are all unprotected is lane-routable.
2. An untrusted-text item with empty `files[]` is not console-owned by the text scan. `inbox lint` reports the missing `files[]`.
3. Each existing refusal holds: a protected path in `files[]`, and a console route in the `route` field.

Non-goals:

- This plan does not change the protected manifest or the breaker in triage that refuses a protected write.
- It does not change the scan of free text for an item that is not an untrusted-text item.
- It adds no policy file. Section 4 gives the reason.

## 4. Candidate designs

Outside practice agrees on one point. Authority comes from structured, verified attributes. Free text informs a decision but does not grant authority.

The sources: [Authorization Architectures for Tool-Using AI Agents](https://arxiv.org/pdf/2609.15906) treats indirect injection as a confused-deputy escalation (search result, 2026-11-29). [NetInjectBench](https://arxiv.org/pdf/2607.10490) says that authority for a high-impact tool must come from a separate policy channel (search result, 2026-11-29). For code paths, [CODEOWNERS for the Fleet](https://tianpan.co/blog/2026/07/02/codeowners-for-the-fleet) says that a label is a signal. It says that a path rule is the gate (blog, 2026-07-02, read through a search summary on 2026-11-29).

Here the kind is the label, and the protected manifest is the path rule. These sources are preprints and blog posts. Treat them as support for the direction, not as proof.

| Design | What it does |
|---|---|
| A. Files only | A `pipeline-*` kind routes to the console only when `files[]` is empty or holds a protected path. No kind list. |
| B. Files plus a code list | Design A, plus a list of console kinds in Go code. The list starts with `pipeline-*` and `ref-state`. |
| C. Files plus a policy list | Design A, plus a list of console kinds in policy data, as the inbox item suggests. |
| D. Leave the kind rule, add a route override | Keep the kind rule. Let an operator set `route:lane` on each item. |

Score each design from 1 (poor) to 5 (good).

| Criterion | A | B | C | D |
|---|---|---|---|---|
| Removes the F7.3 over-route with no manual step | 5 | 5 | 5 | 1 |
| Keeps a console-only capability reachable (git refs) | 4 | 5 | 5 | 5 |
| Smallest change and fewest new surfaces (YAGNI) | 5 | 4 | 2 | 5 |
| A protected file stays binding | 5 | 5 | 5 | 5 |
| Fail closed for an item that declares nothing | 5 | 5 | 5 | 5 |
| Total | 24 | 24 | 22 | 21 |

Design D fails the goal: `consoleroute.go:43-44` lets only an operator item use `route:lane`, so an agent-filed item stays on the console. Design C adds a policy file and a loader for a list that has one member today (`ref-state`, `consoleroute.go:62`). The loop that edits policy data is a gate-config change, which needs the operator. Designs A and B tie on score. Design A wins on the tie-break: `ref-state` is already a separate case in the same switch, so the "list" already exists as one `case` line.

*What changes our mind:* a second non-file console capability appears (a new kind that needs a git ref or a credential, not a protected file). Then add the list of design B as a data table in Go code. Move it to policy data only when an operator must change it without a build.

For the text scan, three options.

| Option | What it does | Verdict |
|---|---|---|
| T1. Drop the scan for all items | An item with empty `files[]` is lane work. | Rejected: a console-filed fix that names a protected path in prose and declares nothing reaches a lane. The breaker refuses the write, but the lane wastes a cycle. |
| T2. Skip the scan for an untrusted-text item only | Other items keep the scan. | Chosen. |
| T3. Keep the scan and sanitize the text | Strip paths that come from a quoted block. | Rejected: the fenced block of the practice item is one case of many, and a parser for each outside format has no end. |

## 5. Decisions

| Id | Decision | Because (facts) | Rejected options and why |
|---|---|---|---|
| D1 | A `pipeline-*` kind makes an item console-owned only when `files[]` is empty. A protected path in `files[]` already routes it through the file rule. | F2.1, F2.2, F2.4, F2.7 | Design D: an agent-filed item cannot use `route:lane`. |
| D2 | An empty `files[]` on a `pipeline-*` item stays console-owned. This is the fail-closed case. | F2.7, F2.9 | Dropping this case: the loop halt item has no files, and no fact says that a lane can fix it. |
| D3 | With a nil protected predicate, a `pipeline-*` item stays console-owned, because the manifest is unknown. | F2.8 | Treating nil as "nothing is protected": this opens the lane menu to every pipeline item at the caller in F2.8. |
| D4 | `ref-state` keeps its own case. Its owner is the capability, not a file. | F2.1 | Design C: one member does not justify a policy file. |
| D5 | The text scan does not run for an untrusted-text item. A function `UntrustedText` on `Item` says which items: `kind:research`, or `injected_by` starting with `practice-watch:`. | F2.3, F2.6 | Option T1 and T3 (section 4). |
| D6 | `HasDeclaredSurface` keeps its answer for a console-owned kind. It reads a new predicate `consoleOwnedKind`, not the new route rule. | F2.5, F2.9 | Letting the change flow into `retrofile` and `inbox lint`: a pipeline item with no files then counts as undeclared, and `retrofile` re-files it. |
| D7 | The lint rule needs no new code path. An untrusted-text item with empty `files[]` is not routed and has no declared surface, so `runInboxLint` already reports it. A test pins that. | F2.5 | A new lint verb: it duplicates the existing report. |
| D8 | The prefix `practice-watch:` moves to `inboxbatch` as an exported constant, and `practicewatch` reads it from there. | F2.6 | A copy of the string in both packages: the two copies drift. `inboxbatch` cannot import `practicewatch`, because `practicewatch` imports `inboxbatch`. |

Consequence of D1 and D5: a lane can now draw an item that a console rule held back before. The breaker in triage still refuses a protected write (`consoleroute.go:42` names it), so the worst case is a wasted lane cycle, not a protected write. Consequence of D5: a practice item that declares no files and names a protected path in prose reaches a lane. The lane reads the item as data, as the item text already tells it.

## 6. Components

Each component has a red test that fails on today's `origin/main` for the stated reason.

| Id | Component | Red test first | Acceptance |
|---|---|---|---|
| R1 | `consoleKindDerivation` takes the item and the predicate. A `pipeline-*` kind returns console-owned only for empty declared files or a nil predicate. `consoleOwnedKind(kind)` keeps the old kind-only answer. | In `consoleroute_test.go`: `TestConsoleRouted_PipelineKindWithOnlyUnprotectedFilesIsLaneWork`. An item `kind:pipeline-repair`, `files:["ci/macos.yml"]`, a predicate that protects only `go/internal/guards/` must return `routed=false`. Fails today: the kind rule returns `true`. | The three acceptance rows of the inbox item pass. |
| R2 | The fail-closed rows. | `TestConsoleRouted_PipelineKindWithNoFilesStaysConsole` and `TestConsoleRouted_PipelineKindWithNilPredicateStaysConsole`. They pass today and must pass after R1. A mutant that returns `false` for an empty `files[]` must make the first one fail. | Both pass. The mutant dies. |
| R3 | A protected file on a `pipeline-*` item still binds. | `TestConsoleRouted_PipelineKindWithAProtectedFileKeepsTheFileReason`: the reason starts with `protected fix surface:`, and `route:lane` does not relax it. | The reason names the path, not the kind. |
| R4 | `Item.UntrustedText()` and the guard in `protectedDerivation`. | `TestConsoleRouted_ResearchItemWithNoFilesIsNotRoutedByItsText`: `kind:research`, no files, a summary that names `.claude/settings.json`, a predicate that protects it. Must return `routed=false`. Fails today: line 80 routes it. A second row uses `injected_by:practice-watch:x` with another kind. A third row, a `kind:bug` item with the same text, must still route to the console. | Rows one and two pass after the change. Row three stays console-routed. |
| R5 | `HasDeclaredSurface` reads `consoleOwnedKind`. | The existing row `TestItem_AConsoleOwnedKindIsADeclaredSurfaceForEveryOwnedKind` (`consoleroute_test.go:169`) stays green. A new row asserts `retrofile` still marks a no-file item `pipeline-repair` (`retrofile.go:120`). | No change in `retrofile` output for the existing fixtures. |
| R6 | `inbox lint` reports the untrusted-text item with empty `files[]`. | A test in `inboxcmd`: one pending practice item with no files and a protected path in the text. `evolve inbox lint --json` lists it under `undeclared` with `protected_basenames`, and exits 1. | The id is in `undeclared`. |
| R7 | The exported prefix. | `TestPracticeItemUsesTheExportedInjectedByPrefix`: the id of a built practice item starts with `inboxbatch.InjectedByPracticeWatch`. | `practicewatch` has no own copy of the string. |
| R8 | The nil-predicate caller. | A decision, not a test: leave `go/internal/core/triage_lane_menu.go:21` as is (D3). The fallback keeps its old result. | See section 10, question 1. |

These rows of `consoleroute_test.go` keep their result. Lines 18-29 cover the route prefix. Lines 30-47 cover protected files. Lines 49-62 cover `route:lane` against a protected path. Lines 64-70 cover the nil predicate. Lines 110-132 cover a pipeline kind with no files.

## 7. Order

1. R7 and R4 first. They are small and independent, and they fix the free-text half (F7.6).
2. R1, R2, R3 and R5 in one change. They share one function. Run the whole `inboxbatch` package after it.
3. R6 last. It needs R4.

Build in one worktree by one builder, in one change list. All components touch `internal/inboxbatch`, so the cell is one and parallel lanes conflict.

## 8. Verification

| Check | Command | Before | After |
|---|---|---|---|
| Items held by kind only | `evolve inbox batches --json`, then count `console_routed` entries whose reason starts with `kind:pipeline-` and whose `files[]` has no protected path | the review counts 35 lane-buildable items of 280 (F2.10) | 0 |
| Refusals unchanged | `go test -count=1 ./internal/inboxbatch/...` | pass | pass, with no changed row |
| Mutant | change `len(files)==0` to `false` in R1 | n/a | R2 fails |
| Lint | `evolve inbox lint --json` on the R6 fixture | n/a | exit 1, id listed |

The "before" count is a number that the review measured. Re-measure it on the live inbox at the start of the build. Do not copy it.

## 9. Risks

| Risk | Control |
|---|---|
| A lane draws an item that needs a console capability that is not a protected file. | D4 keeps `ref-state`. Section 4 gives the condition for a list. The breaker refuses a protected write. |
| An agent files a `pipeline-*` item with a false `files[]` list to reach a lane. | A protected path in the list still binds (R3). The declared list is the same trust level as for every other kind. |
| `HasDeclaredSurface` drifts from the route rule. | D6 and R5 pin the two readers apart. |
| The nil-predicate caller hides the gain. | Section 10, question 1. |

## 10. Open questions

1. `go/internal/core/triage_lane_menu.go:21` passes a nil predicate, so its fallback menu still holds every `pipeline-*` item (D3). Does the fallback run in a real wave, or only in a test? A builder must check with `evolve code` before R1, and file a follow-up item if the fallback runs.
2. Do old practice items exist with no `kind:research` and no `injected_by` prefix? The item `practice-claude-code-changelog-1bd0f3ce-202611140548` is the example. Read its stored fields. If it has neither marker, D5 needs a third marker, and the id prefix `practice-` is the candidate.
3. The research file of the review is on a branch only. The console must merge it, or this plan must cite a copy of the facts, before the build. This plan restates F2.10 for that reason.
