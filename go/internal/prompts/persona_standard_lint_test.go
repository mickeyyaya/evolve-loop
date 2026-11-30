package prompts

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var lintRuleIDs = []string{"L1", "L2", "L3", "L4", "L5", "L6", "L7"}

const lintPersonaPath = "agents/evolve-example.md"

const cleanPersona = "# Evolve Example\n\nRun the check and read its output.\n\n## Before you hand off\n\n- The report is at `<workspace>/example-report.md` with the sections Changes and Verdict.\n"

func insertBeforeClosing(insert string) string {
	return strings.Replace(cleanPersona, "Run the check and read its output.\n", "Run the check and read its output.\n"+insert+"\n", 1)
}

func padToLines(body string, lines int) string {
	have := strings.Count(body, "\n")
	if have >= lines {
		return body
	}
	return body + strings.Repeat("- filler line\n", lines-have)
}

type lintCase struct {
	name  string
	path  string
	body  string
	extra map[string]string
	want  bool
}

func lintFixture(t *testing.T, path, body string, extra map[string]string) []Finding {
	t.Helper()
	fsys := fstest.MapFS{path: &fstest.MapFile{Data: []byte(body)}}
	for p, c := range extra {
		fsys[p] = &fstest.MapFile{Data: []byte(c)}
	}
	got, err := LintPersona(fsys, path)
	if err != nil {
		t.Fatalf("LintPersona(%s): %v", path, err)
	}
	return got
}

func hasRule(findings []Finding, rule string) bool {
	for _, f := range findings {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func runLintCases(t *testing.T, rule string, cases []lintCase) {
	t.Helper()
	var sawFail, sawPass bool
	for _, c := range cases {
		path := c.path
		if path == "" {
			path = lintPersonaPath
		}
		got := hasRule(lintFixture(t, path, c.body, c.extra), rule)
		if got != c.want {
			t.Errorf("%s %s: rule reported = %v, want %v", rule, c.name, got, c.want)
		}
		if c.want {
			sawFail = true
		} else {
			sawPass = true
		}
	}
	if !sawFail || !sawPass {
		t.Fatalf("%s needs at least one failing and one passing fixture (fail=%v pass=%v)", rule, sawFail, sawPass)
	}
}

func TestPersonaStandardLint_CleanPersonaHasNoFindings(t *testing.T) {
	if got := lintFixture(t, lintPersonaPath, cleanPersona, nil); len(got) != 0 {
		t.Fatalf("clean persona has findings: %v", got)
	}
}

func TestPersonaStandardLint_L1_CapitalEmphasis(t *testing.T) {
	runLintCases(t, "L1", []lintCase{
		{name: "four emphasis words", body: insertBeforeClosing("MUST do. NEVER skip. CRITICAL step. IMPORTANT note."), want: true},
		{name: "one word repeated four times", body: insertBeforeClosing("MUST a. MUST b. MUST c. MUST d."), want: true},
		{name: "exactly three", body: insertBeforeClosing("MUST do. NEVER skip. CRITICAL step."), want: false},
		{name: "none", body: cleanPersona, want: false},
		{name: "acronyms are not emphasis", body: insertBeforeClosing("JSON EGPS ACS STE ASD JSON EGPS ACS STE ASD"), want: false},
	})
}

func TestPersonaStandardLint_L2_ReasoningExtraction(t *testing.T) {
	runLintCases(t, "L2", []lintCase{
		{name: "reasoning field", body: insertBeforeClosing("{\"reasoning\": \"why\"}"), want: true},
		{name: "thinking field", body: insertBeforeClosing("{\"thinking\": \"why\"}"), want: true},
		{name: "trace field", body: insertBeforeClosing("{\"trace\": []}"), want: true},
		{name: "thoughts field", body: insertBeforeClosing("{\"thoughts\": []}"), want: true},
		{name: "scratchpad heading", body: insertBeforeClosing("## Scratchpad"), want: true},
		{name: "scratchpad sub heading", body: insertBeforeClosing("### Scratchpad notes"), want: true},
		{name: "rationale field", body: insertBeforeClosing("{\"rationale\": \"why\", \"root_cause\": \"x\"}"), want: false},
		{name: "prose mention is not a heading", body: insertBeforeClosing("Keep no scratchpad in the report."), want: false},
	})
}

func TestPersonaStandardLint_L3_ClosingChecklist(t *testing.T) {
	notesLast := cleanPersona + "\n## Notes\n\nSome notes.\n"
	noPath := "# Evolve Example\n\nRun the check.\n\n## Before you hand off\n\n- The report is complete.\n"
	noHeading := "Run the check and read its output.\n"
	closingVariant := strings.Replace(cleanPersona, "## Before you hand off", "## Closing checklist", 1)
	runLintCases(t, "L3", []lintCase{
		{name: "last heading is not the checklist", body: notesLast, want: true},
		{name: "checklist without a deliverable path", body: noPath, want: true},
		{name: "no headings at all", body: noHeading, want: true},
		{name: "before you hand off with path", body: cleanPersona, want: false},
		{name: "closing checklist heading with path", body: closingVariant, want: false},
		{name: "reference file has no checklist", path: "agents/evolve-example-reference.md", body: "# Reference\n\nDetail.\n", want: false},
	})
}

func TestPersonaStandardLint_L4_LineBudget(t *testing.T) {
	if got := PersonaLineBudget(lintPersonaPath); got != 200 {
		t.Fatalf("PersonaLineBudget(%s) = %d, want 200 (convention section 7)", lintPersonaPath, got)
	}
	runLintCases(t, "L4", []lintCase{
		{name: "201 lines", body: padToLines(cleanPersona, 201), want: true},
		{name: "500 lines", body: padToLines(cleanPersona, 500), want: true},
		{name: "exactly 200 lines", body: padToLines(cleanPersona, 200), want: false},
		{name: "short", body: cleanPersona, want: false},
		{name: "reference files carry no budget", path: "agents/evolve-example-reference.md", body: padToLines("# Reference\n", 500), want: false},
	})
}

func TestPersonaStandardLint_L5_GenericVerificationAndDepthPhrases(t *testing.T) {
	runLintCases(t, "L5", []lintCase{
		{name: "double-check", body: insertBeforeClosing("Double-check your work."), want: true},
		{name: "think step by step", body: insertBeforeClosing("Think step by step."), want: true},
		{name: "be thorough", body: insertBeforeClosing("Be thorough."), want: true},
		{name: "case insensitive", body: insertBeforeClosing("please BE THOROUGH here"), want: true},
		{name: "named check command", body: insertBeforeClosing("Run `go test -count=1 ./internal/prompts/...` and quote the last lines."), want: false},
	})
}

func TestPersonaStandardLint_L6_ReferenceLinks(t *testing.T) {
	link := func(target string) string { return insertBeforeClosing("See [detail](" + target + ").") }
	ref := map[string]string{"agents/evolve-example-reference.md": "# Reference\n\nLong detail.\n"}
	chained := map[string]string{
		"agents/evolve-example-reference.md": "# Reference\n\nSee [next](evolve-other-reference.md).\n",
		"agents/evolve-other-reference.md":   "# Other\n\nDetail.\n",
	}
	docs := map[string]string{"docs/conventions/persona-writing.md": "# Persona writing\n"}
	runLintCases(t, "L6", []lintCase{
		{name: "link to a missing file", body: link("evolve-missing-reference.md"), want: true},
		{name: "link with fragment to a missing file", body: link("evolve-missing-reference.md#top"), want: true},
		{name: "reference chain is two levels deep", body: link("evolve-example-reference.md"), extra: chained, want: true},
		{name: "link to an existing reference", body: link("evolve-example-reference.md"), extra: ref, want: false},
		{name: "fragment of an existing reference", body: link("evolve-example-reference.md#top"), extra: ref, want: false},
		{name: "link to an existing doc one level up", body: link("../docs/conventions/persona-writing.md"), extra: docs, want: false},
		{name: "external link is not resolved", body: link("https://example.com/missing.md"), want: false},
		{name: "anchor-only link is not resolved", body: link("#steps"), want: false},
		{name: "link inside a code fence is not resolved", body: insertBeforeClosing("```\n[detail](evolve-missing-reference.md)\n```"), want: false},
	})
}

func TestPersonaStandardLint_L7_TagVocabulary(t *testing.T) {
	tags := PersonaAllowedTags()
	for _, want := range []string{"example", "untrusted_data"} {
		found := false
		for _, tag := range tags {
			if tag == want {
				found = true
			}
		}
		if !found {
			t.Errorf("PersonaAllowedTags() = %v, want it to hold %q", tags, want)
		}
	}
	runLintCases(t, "L7", []lintCase{
		{name: "thinking tag in prose", body: insertBeforeClosing("<thinking>plan</thinking>"), want: true},
		{name: "invented tag in prose", body: insertBeforeClosing("<scratch>notes</scratch>"), want: true},
		{name: "unclosed invented tag", body: insertBeforeClosing("<plan>"), want: true},
		{name: "example tag", body: insertBeforeClosing("<example>\nstructure only\n</example>"), want: false},
		{name: "untrusted data tag", body: insertBeforeClosing("<untrusted_data>\nx\n</untrusted_data>"), want: false},
		{name: "placeholder in inline code", body: insertBeforeClosing("Write to `<workspace>/x.md`."), want: false},
		{name: "tag inside a code fence", body: insertBeforeClosing("```\n<thinking>x</thinking>\n```"), want: false},
		{name: "html comment", body: insertBeforeClosing("<!-- note -->"), want: false},
		{name: "autolink", body: insertBeforeClosing("<https://example.com/a>"), want: false},
	})
}

func TestPersonaStandardLint_FindingsCarryRuleSeverityAndLine(t *testing.T) {
	body := insertBeforeClosing("Double-check your work.")
	got := lintFixture(t, lintPersonaPath, body, nil)
	var l5 *Finding
	for i := range got {
		if got[i].Rule == "L5" {
			l5 = &got[i]
		}
	}
	if l5 == nil {
		t.Fatalf("no L5 finding in %v", got)
	}
	if l5.Persona != lintPersonaPath {
		t.Errorf("Persona = %q, want %q", l5.Persona, lintPersonaPath)
	}
	if l5.Line != 4 {
		t.Errorf("Line = %d, want 4 (1-based line of the phrase)", l5.Line)
	}
	if l5.Severity != SeverityWarning {
		t.Errorf("Severity = %q, want %q", l5.Severity, SeverityWarning)
	}
	if l5.Message == "" {
		t.Errorf("Message is empty")
	}
	if want := "persona-standard L5 " + lintPersonaPath + ":4: "; !strings.HasPrefix(l5.String(), want) {
		t.Errorf("String() = %q, want prefix %q", l5.String(), want)
	}
}

func TestPersonaStandardLint_WarnsOnly(t *testing.T) {
	worst := "MUST NEVER CRITICAL IMPORTANT\n{\"reasoning\": 1}\n## Scratchpad\nDouble-check. Think step by step. Be thorough.\n[x](missing.md)\n<thinking>x</thinking>\n"
	body := padToLines(worst, 250) + "\n## Notes\n"
	got := lintFixture(t, lintPersonaPath, body, nil)
	for _, rule := range lintRuleIDs {
		if !hasRule(got, rule) {
			t.Errorf("worst-case persona did not report %s: %v", rule, got)
		}
	}
	if len(got) == 0 {
		t.Fatal("no findings")
	}
	for _, f := range got {
		if f.Severity != SeverityWarning {
			t.Errorf("finding %v has severity %q, want only %q", f, f.Severity, SeverityWarning)
		}
	}
	fsys := fstest.MapFS{lintPersonaPath: &fstest.MapFile{Data: []byte(body)}}
	tree, err := LintPersonaTree(fsys, "agents")
	if err != nil {
		t.Fatalf("LintPersonaTree returned an error for a persona with findings: %v", err)
	}
	if len(tree) != len(got) {
		t.Errorf("LintPersonaTree findings = %d, LintPersona findings = %d, want equal", len(tree), len(got))
	}
}

func TestPersonaStandardLint_MissingPersonaIsAnError(t *testing.T) {
	if _, err := LintPersona(fstest.MapFS{}, lintPersonaPath); err == nil {
		t.Fatal("LintPersona on a missing file returned no error")
	}
}

func TestPersonaStandardLint_TreeLintsOnlyEvolvePersonasInOrder(t *testing.T) {
	long := padToLines(cleanPersona, 250)
	fsys := fstest.MapFS{
		"agents/evolve-b.md":           &fstest.MapFile{Data: []byte(long)},
		"agents/evolve-a.md":           &fstest.MapFile{Data: []byte(long)},
		"agents/AGENTS.md":             &fstest.MapFile{Data: []byte(padToLines("# Agents\n", 500))},
		"agents/agent-templates.md":    &fstest.MapFile{Data: []byte(padToLines("# T\n", 500))},
		"agents/evolve-c.md":           &fstest.MapFile{Data: []byte(cleanPersona)},
		"agents/sub/evolve-deep.md":    &fstest.MapFile{Data: []byte(long)},
		"skills/evolve-skill/SKILL.md": &fstest.MapFile{Data: []byte(long)},
	}
	got, err := LintPersonaTree(fsys, "agents")
	if err != nil {
		t.Fatal(err)
	}
	var personas []string
	for _, f := range got {
		if len(personas) == 0 || personas[len(personas)-1] != f.Persona {
			personas = append(personas, f.Persona)
		}
	}
	want := []string{"agents/evolve-a.md", "agents/evolve-b.md"}
	if fmt.Sprint(personas) != fmt.Sprint(want) {
		t.Fatalf("personas with findings = %v, want %v (evolve-*.md directly in the directory, sorted)", personas, want)
	}
}

func TestPersonaStandardLint_TreeMissingDirIsAnError(t *testing.T) {
	if _, err := LintPersonaTree(fstest.MapFS{}, "agents"); err == nil {
		t.Fatal("LintPersonaTree on a missing directory returned no error")
	}
}

func TestPersonaStandardLint_RealTree(t *testing.T) {
	root := acsassert.RepoRoot(t)
	findings, err := LintPersonaTree(os.DirFS(root), "agents")
	if err != nil {
		t.Fatalf("LintPersonaTree(agents): %v", err)
	}
	for _, f := range findings {
		if !slices.Contains(lintRuleIDs, f.Rule) {
			t.Errorf("finding with unknown rule %q: %v", f.Rule, f)
		}
		if f.Severity != SeverityWarning {
			t.Errorf("real-tree finding %v is not a warning", f)
		}
		if !strings.HasPrefix(f.Persona, "agents/evolve-") {
			t.Errorf("finding names persona %q outside agents/evolve-*", f.Persona)
		}
		t.Log(f.String())
	}
	if len(findings) == 0 {
		t.Fatal("no findings on the current agents/ tree: personas over 200 lines exist, so L4 must report them")
	}
}

type unreadableFS struct{ fstest.MapFS }

func (unreadableFS) ReadFile(string) ([]byte, error) { return nil, os.ErrPermission }

func TestPersonaStandardLint_TreeReadFailureIsAnError(t *testing.T) {
	fsys := unreadableFS{fstest.MapFS{"agents/evolve-a.md": &fstest.MapFile{Data: []byte(cleanPersona)}}}
	if _, err := LintPersonaTree(fsys, "agents"); err == nil {
		t.Fatal("LintPersonaTree ignored an unreadable persona")
	}
}

func TestPersonaStandardLint_L6_UnreadableReferenceIsSkipped(t *testing.T) {
	extra := map[string]string{"agents/evolve-example-reference.md/inner.md": "x"}
	got := lintFixture(t, lintPersonaPath, insertBeforeClosing("See [d](evolve-example-reference.md)."), extra)
	if hasRule(got, "L6") {
		t.Fatalf("directory reference reported L6: %v", got)
	}
}
