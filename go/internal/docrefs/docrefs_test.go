package docrefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		if err == nil {
			err = os.WriteFile(path, []byte(body), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func describe(misses []Miss) []string {
	out := []string{}
	for _, m := range misses {
		out = append(out, fmt.Sprintf("%s:%d %s %s", m.Doc, m.Line, m.Kind, m.Cite))
	}
	return out
}

const doc = "docs/architecture/a.md"

func TestCollect_JudgesEachCitationKind(t *testing.T) {
	t.Parallel()
	three := "one\ntwo\nthree\n"
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"a cite on the last line holds", map[string]string{"go/x.go": three, doc: "`go/x.go:3`\n"}, []string{}},
		{"a cite one line past the end fails", map[string]string{"go/x.go": three, doc: "`go/x.go:4`\n"}, []string{doc + ":1 line-past-end go/x.go:4"}},
		{"a range that ends on the last line holds", map[string]string{"go/x.go": three, doc: "go/x.go:2-3\n"}, []string{}},
		{"a range end past the end fails", map[string]string{"go/x.go": three, doc: "go/x.go:2-4\n"}, []string{doc + ":1 line-past-end go/x.go:2-4"}},
		{"a reversed range fails", map[string]string{"go/x.go": three, doc: "go/x.go:3-2 go/x.go:2-2\n"}, []string{doc + ":1 line-past-end go/x.go:3-2"}},
		{"a cite that climbs out of the repository fails", map[string]string{doc: "go/../../x.go:1 go/../go/x.go:1 internal/../../../x.go:1\n", "go/x.go": three}, []string{doc + ":1 cite-outside go/../../x.go:1", doc + ":1 cite-outside internal/../../../x.go:1"}},
		{"line zero fails", map[string]string{"go/x.go": three, doc: "go/x.go:0\n"}, []string{doc + ":1 line-past-end go/x.go:0"}},
		{"a file without a final newline counts its last line", map[string]string{"go/x.go": "a\nb", doc: "go/x.go:2 go/x.go:3\n"}, []string{doc + ":1 line-past-end go/x.go:3"}},
		{"an empty file has no line", map[string]string{"go/x.go": "", doc: "go/x.go:1\n"}, []string{doc + ":1 line-past-end go/x.go:1"}},
		{"a missing file fails", map[string]string{doc: "x\n\n`go/gone.go:1`\n"}, []string{doc + ":3 file-missing go/gone.go:1"}},
		{"a directory is not a file", map[string]string{"go/d.d/f": "x", doc: "go/d.d:1\n"}, []string{doc + ":1 file-missing go/d.d:1"}},
		{"a root file is checked", map[string]string{"README.md": three, doc: "README.md:3 README.md:9\n"}, []string{doc + ":1 line-past-end README.md:9"}},
		{"a bare name that is no root file is no cite", map[string]string{doc: "run.go:179 and e.g. v1.2:3\n"}, []string{}},
		{"a letter after the line number is no cite", map[string]string{doc: "go/gone.go:3abc\n"}, []string{}},
		{"a relative or nested path is no cite", map[string]string{doc: "../go/gone.go:1 x/go/gone.go:1 ./go/gone.go:1\n"}, []string{}},
		{"an unknown top directory is no cite", map[string]string{doc: "legacy/a.sh:1 .claude/settings.json:2\n"}, []string{}},
		{"two cites on one line are both read", map[string]string{"go/x.go": three, doc: "go/x.go:1 go/y.go:1,go/z.go:2.\n"}, []string{doc + ":1 file-missing go/y.go:1", doc + ":1 file-missing go/z.go:2"}},
		{"a module path is read under go", map[string]string{"go/internal/p/a.go": three, doc: "internal/p/a.go:3 internal/p/a.go:4 cmd/gone.go:1 pkg/x:1 acs/a.go:1\n"}, []string{doc + ":1 file-missing acs/a.go:1", doc + ":1 file-missing cmd/gone.go:1", doc + ":1 line-past-end internal/p/a.go:4"}},
		{"a url is no cite", map[string]string{doc: "https://github.com/a/b/blob/main/go/gone.go:12\n"}, []string{}},
		{"an other top directory is read", map[string]string{doc: ".github/workflows/ci.yml:2 scripts/a.sh:1 guidance/a.md:1 skills/a/SKILL.md:1 agents/a.md:1\n"}, []string{
			doc + ":1 file-missing .github/workflows/ci.yml:2", doc + ":1 file-missing agents/a.md:1", doc + ":1 file-missing guidance/a.md:1",
			doc + ":1 file-missing scripts/a.sh:1", doc + ":1 file-missing skills/a/SKILL.md:1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := tree(t, tc.files)
			got, err := Collect(root, []string{doc})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(describe(got), tc.want) {
				t.Errorf("got %v\nwant %v", describe(got), tc.want)
			}
		})
	}
}

func TestCollect_JudgesEachLinkAndAnchor(t *testing.T) {
	t.Parallel()
	b := "# Top\n\n## Sec One\n\n## Sec One\n\n```\n# Fenced\n```\n"
	cases := []struct {
		name string
		body string
		want []string
	}{
		{"a link to a file holds", "[t](b.md)", []string{}},
		{"a link to a missing file fails", "[t](nope.md)", []string{doc + ":1 link-missing nope.md"}},
		{"a link with a heading anchor holds", "[t](b.md#sec-one) [t](b.md#sec-one-1)", []string{}},
		{"an anchor case is not compared", "[t](b.md#SEC-One)", []string{}},
		{"a missing anchor fails", "[t](b.md#nope)", []string{doc + ":1 anchor-missing b.md#nope"}},
		{"a third duplicate fails", "[t](b.md#sec-one-2)", []string{doc + ":1 anchor-missing b.md#sec-one-2"}},
		{"a heading in a fence is no anchor", "[t](b.md#fenced)", []string{doc + ":1 anchor-missing b.md#fenced"}},
		{"a same-file anchor holds", "[t](#own)\n\n## Own", []string{}},
		{"a same-file anchor can fail", "[t](#nope)\n\n## Own", []string{doc + ":1 anchor-missing #nope"}},
		{"an html anchor holds", "[t](#here)\n<a id=\"here\"></a>", []string{}},
		{"a link to a directory holds", "[t](../a/) [t](../a#frag)", []string{}},
		{"a fragment of a non-markdown target is not read", "[t](../../go/x.go#L10)", []string{}},
		{"a scheme link is skipped", "[t](https://x.y/z.md) [t](mailto:a@b.c) [t](//x.y/z)", []string{}},
		{"a placeholder link is skipped", "[t](<x>.md) [t]({a}.md) [t]($v.md) [t](*.md)", []string{}},
		{"a link that leaves the repository fails", "[t](../../../x.md)", []string{doc + ":1 link-missing ../../../x.md"}},
		{"a link to the parent of the root fails", "[t](../../..)", []string{doc + ":1 link-missing ../../.."}},
		{"a root-relative link is read from the root", "[t](/docs/architecture/b.md) [t](/gone.md)", []string{doc + ":1 link-missing /gone.md"}},
		{"a percent-encoded link is decoded", "[t](c%20d.md) [t](e%zz.md)", []string{doc + ":1 link-missing e%zz.md"}},
		{"a link title is read", "[t](b.md \"title\")", []string{}},
		{"an image link is read", "![i](pic.png)", []string{doc + ":1 link-missing pic.png"}},
		{"a link in a code span is skipped", "`[t](nope.md)` and [t](nope2.md)", []string{doc + ":1 link-missing nope2.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := tree(t, map[string]string{doc: tc.body + "\n", "docs/architecture/b.md": b, "docs/architecture/c d.md": "x", "go/x.go": "a\n", "docs/a/f.md": "x"})
			got, err := Collect(root, []string{doc})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(describe(got), tc.want) {
				t.Errorf("got %v\nwant %v", describe(got), tc.want)
			}
		})
	}
}

func TestCollect_SkipsFencesAndGeneratedRegions(t *testing.T) {
	t.Parallel()
	body := strings.Join([]string{
		"```",
		"go/gone.go:1 [t](nope.md)",
		"```",
		"~~~~",
		"go/gone.go:2",
		"~~~",
		"go/gone.go:3",
		"~~~~",
		"```x```",
		"go/gone.go:4",
		"<!-- GENERATED:x BEGIN from y -->",
		"go/gone.go:5",
		"```",
		"<!-- GENERATED:x END -->",
		"go/gone.go:6",
		"```",
		"go/gone.go:7",
		"<!-- GENERATED:x END -->",
		"go/gone.go:8",
		"<!-- GENERATED:odd -->",
		"<!-- plain END -->",
		"go/gone.go:9",
	}, "\n") + "\n"
	got, err := Collect(tree(t, map[string]string{doc: body}), []string{doc})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{doc + ":10 file-missing go/gone.go:4", doc + ":19 file-missing go/gone.go:8", doc + ":22 file-missing go/gone.go:9"}
	if !reflect.DeepEqual(describe(got), want) {
		t.Errorf("got %v\nwant %v", describe(got), want)
	}
}

func TestCollect_ReadsOnlyTheFenceAndRegionEdgesOfTheMarkdownRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
		want []string
	}{
		{"a backtick fence ignores a line that holds a longer info string", "```\n```go\ngo/gone.go:1\n```\ngo/gone.go:2\n", []string{doc + ":5 file-missing go/gone.go:2"}},
		{"a three tilde fence opens", "~~~\ngo/gone.go:1\n~~~\ngo/gone.go:2\n", []string{doc + ":4 file-missing go/gone.go:2"}},
		{"a two tilde line opens nothing", "~~\ngo/gone.go:1\n", []string{doc + ":2 file-missing go/gone.go:1"}},
		{"a comment with BEGIN and no GENERATED is no region", "<!-- plain BEGIN -->\ngo/gone.go:1\n", []string{doc + ":2 file-missing go/gone.go:1"}},
		{"an unclosed region is reported and hides the rest", "go/gone.go:1\n<!-- GENERATED:x BEGIN -->\ngo/gone.go:2\n", []string{doc + ":1 file-missing go/gone.go:1", doc + ":2 region-unclosed GENERATED BEGIN without END"}},
		{"a closed region is not reported", "<!-- GENERATED:x BEGIN -->\ngo/gone.go:2\n<!-- GENERATED:x END -->\n", []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := Collect(tree(t, map[string]string{doc: tc.body}), []string{doc})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(describe(got), tc.want) {
				t.Errorf("got %v\nwant %v", describe(got), tc.want)
			}
		})
	}
}

func TestCollect_DecodesAPercentEncodedAnchor(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{doc: "[t](b.md#caf%C3%A9) [t](b.md#caf%zz)\n", "docs/architecture/b.md": "## Café\n"})
	got, err := Collect(root, []string{doc})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{doc + ":1 anchor-missing b.md#caf%zz"}; !reflect.DeepEqual(describe(got), want) {
		t.Errorf("got %v, want %v", describe(got), want)
	}
}

func TestCollect_ReturnsMissesInSortedOrder(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"docs/architecture/b.md": "go/z.go:1\n",
		doc:                      "go/b.go:1 go/a.go:1\n\ngo/c.go:1\n",
	}
	root := tree(t, files)
	got, err := Collect(root, []string{"docs/architecture/b.md", doc})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{doc + ":1 file-missing go/a.go:1", doc + ":1 file-missing go/b.go:1", doc + ":3 file-missing go/c.go:1", "docs/architecture/b.md:1 file-missing go/z.go:1"}
	if !reflect.DeepEqual(describe(got), want) {
		t.Errorf("got %v\nwant %v", describe(got), want)
	}
	if got[0].Reason == "" {
		t.Error("a miss must carry its reason")
	}
}

func TestCollect_ReportsUnreadableInputs(t *testing.T) {
	t.Parallel()
	if _, err := Collect(t.TempDir(), []string{doc}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing doc: %v", err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads each file")
	}
	root := tree(t, map[string]string{doc: "go/x.go:1 [t](b.md#a)\n", "go/x.go": "a\n", "docs/architecture/b.md": "# A\n"})
	for _, rel := range []string{"go/x.go", "docs/architecture/b.md"} {
		path := filepath.Join(root, rel)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := Collect(root, []string{doc}); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("an unreadable %s: %v", rel, err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnchorsOf_FollowsTheGitHubSlugRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, body string
		want       []string
	}{
		{"punctuation is dropped", "# Hello, World!", []string{"hello-world"}},
		{"each space is a hyphen", "# A  B", []string{"a--b"}},
		{"hyphen and underscore stay", "## Under_score-dash", []string{"under_score-dash"}},
		{"code marks are dropped", "## `code` Thing", []string{"code-thing"}},
		{"letters keep their case folded", "## Café ÉCOLE", []string{"café-école"}},
		{"a closing run of hashes is dropped", "## Title ##", []string{"title"}},
		{"a hash inside a word stays out of the slug", "## C#", []string{"c"}},
		{"link text is kept and the target dropped", "## See [the doc](x.md) now", []string{"see-the-doc-now"}},
		{"a tag is dropped", "## A <b>bold</b> word", []string{"a-bold-word"}},
		{"a number stays", "### 1. Step", []string{"1-step"}},
		{"an emoji leaves its space", "## ✅ Done", []string{"-done"}},
		{"duplicates take a counter", "# A\n# A\n# A", []string{"a", "a-1", "a-2"}},
		{"a heading of seven hashes is text", "####### no", nil},
		{"a heading needs a space", "#no", nil},
		{"a fenced heading is skipped", "```\n# in\n```\n# out", []string{"out"}},
		{"an id and a name are anchors", "<a id=\"X1\"></a><a name='y2'></a>", []string{"x1", "y2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := anchorsOf(tc.body + "\n")
			for _, w := range tc.want {
				if !got[w] {
					t.Errorf("anchor %q is missing from %v", w, got)
				}
			}
			if len(got) != len(tc.want) {
				t.Errorf("got %v, want exactly %v", got, tc.want)
			}
		})
	}
}

func TestInScope_NamesTheDocsOfRecordAndPlansAndResearch(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"docs/architecture/a.md":          true,
		"docs/architecture/adr/0001-x.md": true,
		"docs/incidents/a.md":             true,
		"docs/conventions/a.md":           true,
		"docs/operations/a.md":            true,
		"docs/plans/a.md":                 true,
		"docs/research/deep/a.md":         true,
		"skills/loop/reference/a.md":      true,
		"agents/a.md":                     true,
		"agents/sub/a.md":                 false,
		"docs/private/a.md":               false,
		"docs/architecture/a.txt":         false,
		"docs/history/a.md":               false,
		"docs/architecturex/a.md":         false,
		"README.md":                       false,
		"go/internal/docrefs/baseline.md": false,
	}
	for rel, want := range cases {
		if got := InScope(rel); got != want {
			t.Errorf("InScope(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestDocs_ListsEachDocInScopeSorted(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"docs/research/z.md": "x", "docs/architecture/a/b.md": "x", "agents/a.md": "x", "agents/sub/x.md": "x",
		"docs/private/p.md": "x", "skills/s/SKILL.md": "x", "docs/plans/p.txt": "x",
	})
	got, err := Docs(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"agents/a.md", "docs/architecture/a/b.md", "docs/research/z.md", "skills/s/SKILL.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, err := Docs(t.TempDir()); err != nil || len(got) != 0 {
		t.Errorf("a root with no scope: %v %v", got, err)
	}
}

func TestDocs_ReportsAnUnreadableScopeDirectory(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads each directory")
	}
	root := tree(t, map[string]string{"docs/architecture/sub/a.md": "x"})
	dir := filepath.Join(root, "docs", "architecture", "sub")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := Docs(root); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v", err)
	}
}

func TestMisses_ScansTheWholeScope(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{doc: "go/gone.go:1\n", "docs/private/p.md": "go/gone.go:1\n"})
	got, err := Misses(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{doc + ":1 file-missing go/gone.go:1"}; !reflect.DeepEqual(describe(got), want) {
		t.Errorf("got %v, want %v", describe(got), want)
	}
}

func TestKinds_AreTheSixStableNames(t *testing.T) {
	t.Parallel()
	got := []string{KindFileMissing, KindLinePastEnd, KindLinkMissing, KindAnchorMissing, KindRegionUnclosed, KindCiteOutside}
	if want := []string{"file-missing", "line-past-end", "link-missing", "anchor-missing", "region-unclosed", "cite-outside"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCheck_ANewMissFailsAndAStaleRowFailsAndListedRowsPass(t *testing.T) {
	t.Parallel()
	misses := []Miss{
		{Doc: "a.md", Line: 3, Kind: KindFileMissing, Cite: "go/new.go:1", Reason: "no such file"},
		{Doc: "a.md", Line: 4, Kind: KindFileMissing, Cite: "go/old.go:1", Reason: "no such file"},
	}
	baseline := map[string][]string{"a.md": {"go/old.go:1", "go/fixed.go:1"}, "gone.md": {"x"}}
	got := Check(misses, baseline)
	want := []string{
		"a.md: baseline row go/fixed.go:1 is stale; remove it from " + BaselineRelPath,
		"a.md:3 file-missing go/new.go:1: no such file; fix the cite, never add a baseline row",
		"gone.md: baseline row x is stale; remove it from " + BaselineRelPath,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if got := Check(misses, map[string][]string{"a.md": {"go/new.go:1", "go/old.go:1"}}); got != nil {
		t.Errorf("a baseline equal to the misses is green: %v", got)
	}
}

func TestLoadBaseline_ReadsTheCheckedInFileOrReportsWhyNot(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{"go/" + BaselineRelPath: `{"a.md":["x"]}`})
	got, err := LoadBaseline(root)
	if err != nil || !reflect.DeepEqual(got, map[string][]string{"a.md": {"x"}}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := LoadBaseline(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing baseline: %v", err)
	}
	if _, err := LoadBaseline(tree(t, map[string]string{"go/" + BaselineRelPath: "["})); err == nil {
		t.Error("an unparsable baseline must fail")
	}
}

func TestScan_JudgesTheTreeAgainstItsBaseline(t *testing.T) {
	t.Parallel()
	files := map[string]string{doc: "go/gone.go:1 go/new.go:1\n", "go/" + BaselineRelPath: `{"` + doc + `":["go/gone.go:1","go/was.go:1"]}`}
	got, err := Scan(tree(t, files))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		doc + ": baseline row go/was.go:1 is stale; remove it from " + BaselineRelPath,
		doc + ":1 file-missing go/new.go:1: no such file; fix the cite, never add a baseline row",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if _, err := Scan(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a root with no baseline: %v", err)
	}
	if _, err := Scan(tree(t, map[string]string{"docs/architecture/sub/a.md": "x", "go/" + BaselineRelPath: "{}"})); err != nil {
		t.Errorf("a clean tree: %v", err)
	}
}

func TestScan_ReportsAnUnreadableDoc(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads each file")
	}
	root := tree(t, map[string]string{doc: "x\n", "go/" + BaselineRelPath: "{}"})
	if err := os.Chmod(filepath.Join(root, doc), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(root); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v", err)
	}
	if err := os.Chmod(filepath.Join(root, "docs", "architecture"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "docs", "architecture"), 0o755) })
	if _, err := Scan(root); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("an unreadable scope: %v", err)
	}
}

func TestJudge_SplitsTheMissesIntoOutsideBaselinedAndStale(t *testing.T) {
	t.Parallel()
	misses := []Miss{{Doc: "a.md", Line: 1, Cite: "x"}, {Doc: "a.md", Line: 2, Cite: "new"}}
	baseline := map[string][]string{"a.md": {"x", "gone"}, "b.md": {"y"}, "c.md": {"a", "z"}}
	var got Verdict = Judge(misses, baseline)
	if want := []StaleRow{{"a.md", "gone"}, {"b.md", "y"}, {"c.md", "a"}, {"c.md", "z"}}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("Stale = %v, want %v", got.Stale, want)
	}
	if len(got.Outside) != 1 || got.Outside[0].Cite != "new" || got.Baselined != 1 {
		t.Errorf("Outside = %v, Baselined = %d, want only new and 1", got.Outside, got.Baselined)
	}
}

func TestVerdict_WithinKeepsTheStaleRowsOfTheNamedDocsOnly(t *testing.T) {
	t.Parallel()
	v := Judge(nil, map[string][]string{"a.md": {"x"}, "b.md": {"y"}})
	got := v.Within([]string{"b.md"})
	if want := []StaleRow{{"b.md", "y"}}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("Stale = %v, want %v", got.Stale, want)
	}
	if none := v.Within(nil); none.Stale != nil || none.Outside != nil {
		t.Errorf("Within(nil) = %+v, want clean", none)
	}
}

func TestVerdict_ProblemsAreSortedAndNameTheFix(t *testing.T) {
	t.Parallel()
	v := Judge([]Miss{{Doc: "b.md", Line: 3, Kind: KindFileMissing, Cite: "go/n.go:1", Reason: "no such file"}}, map[string][]string{"a.md": {"old"}})
	want := []string{
		"a.md: baseline row old is stale; remove it from " + BaselineRelPath,
		"b.md:3 file-missing go/n.go:1: no such file; fix the cite, never add a baseline row",
	}
	if got := v.Problems(); !reflect.DeepEqual(got, want) {
		t.Errorf("Problems = %v, want %v", got, want)
	}
}
