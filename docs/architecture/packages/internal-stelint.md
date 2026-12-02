# internal/stelint

> The rules it checks: [the ASD-STE100 house rules](../../conventions/ste100-writing.md). The plan it serves: [the STE rewrite plan](../../plans/ste100-docs-rewrite-2026-10.md). Its command: `evolve docs ste-lint`.

## Purpose

`stelint` checks text against the measurable ASD-STE100 rules. It checks Markdown documents and the log and error text in Go code. It reports findings and never blocks: the verb exits 0 without `--strict`, and the build floor prints one WARN line.

## Rules

| Rule | What it finds |
|---|---|
| `STE-SENTENCE` | a sentence of more than 25 words, or more than 20 words in a numbered item |
| `STE-PARAGRAPH` | a paragraph of more than six sentences |
| `STE-WORD` | a phrase from the house list of words to replace, matched as whole words without regard to case |
| `STE-SKIPPED-GENERATED` | a notice, not a finding: a generator writes this file or region, so the lint does not check it |

## Design

- **The scope of the documents.** `InDocsScope` takes each `.md` file under `docs/` and the four root files `README.md`, `CLAUDE.md`, `AGENTS.md` and `CHANGELOG.md`. It leaves out each path under a sub-folder of `docs/research/sources/` (`docs/research/sources/<x>/...`) and no other path, with the approval of the operator on 2026-12-02. Pinned by `TestInDocsScope_LeavesOutOnlyTheSubFoldersOfTheSourcesFolder`.
- **Why the source folders are out of the scope.** Each sub-folder holds the raw research sources of one report byte for byte as evidence, and an STE rewrite changes the evidence. The STE research dossier of each source under `docs/research/` carries its facts, and the lint checks that dossier. A file directly in `docs/research/sources/`, such as its authored `README.md`, stays in the scope. `isVerbatimSource` cleans the path first, so a `..` step cannot move a path in or out of the exemption.
- **One reader of the generated-region markers.** `RegionEdge` returns 1 for a line that begins a `GENERATED:` region, -1 for a line that ends one, and 0 for any other line. Other packages call it, so the marker grammar has one home. Pinned by `TestRegionEdge_ReadsABeginAnEndAndNeitherOfAGeneratedRegion`.
- **One home for the word list.** `ParseWordTable` reads the table under the heading "House list of words to replace" in `docs/conventions/ste100-writing.md`. The Go code has no copy of the list. A standard without the table, or with a row that has no replacement, is an error.
- **Blocks first.** `Check` splits a document into paragraphs. A paragraph is a block of text lines between blank lines. A list item is a paragraph, and each table cell is a paragraph.
- **Three kinds of paragraph.** A numbered list item has the limit of 20 words. The standard calls it a numbered item: a step, or a rule or a decision that other text cites by its number. Other prose has the limit of 25 words. A heading (ATX or setext) is checked against the house list only, with no length rule. Only a prose paragraph becomes a setext heading. A `---` line after a list item is a rule, so the item keeps its length rule.
- **Blockquotes.** A blockquote is prose. The splitter removes the `>` marks and reads the text as usual. If the first text of a blockquote starts with a quotation mark, the blockquote is a quoted passage, and the lint does not read it. The end of a blockquote closes a fence or an HTML comment that the blockquote opened. Thus an unclosed fence in a blockquote does not hide the text after it.
- **What the lint does not read.** It does not read YAML frontmatter, fenced code, HTML comments, HTML blocks or table separator rows. An HTML block starts with a block tag (`details`, `div`, `table` and the others in `blockTags`). An inline tag (`a`, `b`, `code`, `span` and the others in `inlineTags`) at the start of a line does not start a block.
- **The standard's own word table.** In `docs/conventions/ste100-writing.md` only, the lint does not read the table under the house-list heading. `LintFile` sets `Options.IsStandard` from the path.
- **A scanner removes the markup.** A code span is one technical word. A link keeps its text and loses its URL: the link text counts for length, but `STE-WORD` does not match it. An autolink and a bare URL are one technical word each. An inline HTML tag is removed.
- **Quotations.** A pair of straight double quotes or of curly double quotes is a quotation. A quotation is one word, the same as a code span, and `STE-WORD` does not match it. A quotation mark without a pair in its paragraph is plain text.
- **Sentences.** A sentence ends at `.`, `?` or `!` at the end of a token. Closing marks after the stop (`)`, `*`) do not change this, and a quotation that ends with a stop ends the sentence. A dot inside a token (`1.5`, `docs/a.md`) does not end a sentence. The last word of a house-list phrase that ends with a dot (`e.g.`, `etc.`, `vs.`, `et al.`, `incl.`) does not end a sentence.
- **Words.** A word is a token with a letter, a digit, a code span or a quotation in it.
- **Technical words.** A token with `=` (`key=value`), with `://`, or a bracket tag (`[runner]`) is one technical word. Technical words count for length, but `STE-WORD` does not match them. A word with `_` (an UPPER_SNAKE code) never matches, because no house-list word has `_`.
- **Generated text.** A file is generated when an HTML comment before its first text line holds `GENERATED`, `DO NOT EDIT` or `Code generated`. A region between `<!-- GENERATED:<name> BEGIN -->` and `<!-- GENERATED:<name> END -->` is generated too. The lint reports each file once, at the first marker, with `STE-SKIPPED-GENERATED`.
- **Go text.** `CheckGo` parses one file with `go/parser`. It checks the message argument of `fmt.Errorf`, `errors.New`, each `log` function, and each method named `Infof`, `Warnf`, `Errorf`, `Printf` or `Logf`. It also checks `fmt.Fprint`, `fmt.Fprintf` and `fmt.Fprintln` to a stream. A stream is an identifier or a field named `stderr`, `Stderr`, `stdout` or `Stdout`: `os.Stderr`, an injected `stderr`, or `opts.Stdout`.
- **What a Go message can be.** The argument can be a string literal, a concatenation of literals, or a constant of the same file with one definition. The lint does not check any other argument. A format verb (`%s`, `%-10s`, `%[1]d`) is one technical word, and `%%` is a percent sign. One message is one paragraph for `STE-SENTENCE` and `STE-WORD`.
- **Determinism.** The findings are sorted by line and then by rule. The same input gives the same output.
- **One home for each limit.** The limits 20, 25 and 6 are constants in `text.go`. `TestTheLimitsMatchTheStandard` reads the section "The lint" of the standard and fails when a number there is different.
- **The standard library only.** The package imports no package of this repository, like `docsfloor`, so every layer can use it.

## Limits

- An indented code block (four spaces, no fence) is read as text. The house documents use fences.
- A table without a leading `|` is read as text.
- Two straight double quotes that are not a pair (for example, two inch marks) make a false quotation. The lint does not check the words between them.
- A Go constant in another file of the package is not resolved, so the lint does not check that message.
- A writer with another name (`w`, `out`) is not a stream, so the lint does not check its text.
- The exemption of the sub-folders of `docs/research/sources/` is a scope rule. A path that you give by name to `evolve docs ste-lint` gets the check, also in such a sub-folder (`explicitSteTargets` in `cmd/evolve/cmd_docs.go`).

## Consumers

| Consumer | What it does |
|---|---|
| `evolve docs ste-lint` (`cmd/evolve/cmd_docs.go`, `cmd_docs_report.go`) | checks the scope, the named paths, or the files that changed since a base ref, and prints `path:line RULE message` lines and a summary line, or JSON. It finds the root in this order: `--project-root`, `EVOLVE_WORKTREE_ROOT`, the git top level of the current directory, then `EVOLVE_PROJECT_ROOT`. Thus a check in a cycle worktree lints that worktree, not the main checkout. |
| the build handoff floor (`steLintFloor` in `internal/core/ste_floor.go`, from `docsFloorChecks`) | checks the changed documents in scope. At `shadow` it prints `[ste-lint] WARN: <n> finding(s) in <m> file(s) (first: path:line RULE)`. At `enforce` it returns a floor failure |

`steLintFloorLines` returns the lines and the finding, and `steLintFloor` prints the lines. A changed document that the floor cannot read gets its own `[ste-lint] WARN: <path> was not checked` line. At the stage `shadow`, the floor counts every finding in a changed document, not only the findings that the change adds.

The floor reads the standard from the cycle worktree, and only when a document in scope changed. A worktree without the standard has no STE rule, so the floor prints nothing. A standard that does not parse gives a WARN that the lint did not run. The policy key `docs_floor.ste_stage` (`off`, `shadow` or `enforce`; the compiled default is `shadow`) controls the floor.

The stages of the floor (2026-10-21):

- At `shadow` the floor only WARNs. A lint that did not run is a WARN too.
- At `enforce` a finding on an added line of a changed document is a floor failure, so the build gets the document back (`steLintFloor`).
- The floor scopes the findings with `KeepAdded`, the same scope as `evolve docs ste-lint --changed <base> --added`, which CI runs. A document new at the base counts whole, and so does a document whose added lines git cannot report.
- `KeepAdded` keeps a finding when its block holds an added line (`blockSpan`). A list item starts a new block, and so does a list item in a blockquote. A blank line and a bare `>` line end a block. Thus an edit of one quoted list item does not report the other items (`TestBlockSpan_AQuotedListItemStandsAlone`).
- At `enforce` a standard that does not load is a floor failure, because a lane can break the standard in its worktree.
- A document that the lint cannot read stays a WARN at every stage, so such a document can still land at `enforce`.

## Tests

| Behaviour | Tests |
|---|---|
| the three rules and their limits (25, 20 and 6 pass; 26, 21 and 7 fail) | `TestCheck_SentenceLengthIsTwentyFiveWordsInText`, `TestCheck_ANumberedStepHasTwentyWords`, `TestCheck_ParagraphHasSixSentences`, `TestCheck_HouseWords` |
| the limits agree with the standard | `TestTheLimitsMatchTheStandard` |
| sentence splitting | `TestCheck_SentenceSplitting`, `TestCheck_ACodeSpanIsOneWord`, `TestCheck_AQuotationIsOneWord` |
| headings, blockquotes and each exemption | `TestCheck_AHeadingIsCheckedForWordsOnly`, `TestCheck_ABlockquoteIsProse`, `TestCheck_AnEmptyFirstBlockquoteLineDoesNotDecideTheQuotation`, `TestCheck_EachBlockquoteDecidesItsOwnQuotation`, `TestCheck_ABlockquoteEndClosesItsFenceAndComment`, `TestCheck_RuleLinesAndSetextUnderlines`, `TestCheck_Exemptions`, `TestCheck_LinkTextCountsAndTheURLDoesNot`, `TestCheck_OnlyTheStandardExemptsItsOwnWordTable`, `TestLintFile_ExemptsTheWordTableOnlyInTheStandard`, `TestCheck_GeneratedText` |
| the word table | `TestParseWordTable_*` (one reads the real standard) and `TestLoadStandard_*` |
| Go extraction: each call form, constants, concatenations, a variable argument | `TestCheckGo_*` |
| the scopes and the file reader | `TestInDocsScope_*`, `TestInGoScope_*`, `TestLintFile_*` |
| determinism, 20 runs | `TestCheck_IsDeterministic`, `TestCheckGo_IsDeterministic` |
| the verb | `TestDocs_*` and `TestDocsSteLint_*` in `cmd/evolve/cmd_docs_test.go` |
| the floor and the dial | `TestDefaultBuildFloorChecks_WarnsOnSteFindingsInTheChangedDocs`, `TestDocsFloorWarn_*` in `internal/core/ste_floor_test.go`, and `TestDocsFloor*` in `internal/policy` |

## History

- **2026-12-02:** the scope leaves out the sub-folders of `docs/research/sources/`, which hold the verbatim research sources. The `README.md` of that folder stays in the scope. The operator approved this change of the gate.
- **2026-10-26:** X17a found that an edit of one item of a quoted list reported the whole blockquote. `blockSpan` now reads a quoted line without its `>` marks.
- **2026-10-17:** the review follow-ups of cycle 1927. The end of a blockquote closes its fence and its HTML comment. A `---` line after a list item is a rule, not a setext underline. Named tests kill three mutants of the quotation rules.
- **2026-10-08:** fix round 1 after the J_0 review. A quotation is one word, and the lint checks link text and headings for words only. A blockquote is prose. The word-table exemption is for the standard only, and an inline tag does not start an HTML block. The `--go` mode knows injected streams, and three abbreviations join the house list.
- **2026-10-07:** the first version: batch S0 of the STE plan, and the `--go` mode of batch S10.
