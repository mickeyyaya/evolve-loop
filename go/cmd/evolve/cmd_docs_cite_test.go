package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/docrefs"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

const citeBaselinePath = "go/" + docrefs.BaselineRelPath

func citeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeSteFiles(t, root, files)
	return root
}

func TestParseCiteCheckArgs_ReadsEveryFlag(t *testing.T) {
	t.Parallel()
	got, err := parseCiteCheckArgs([]string{"--json", "--changed", "origin/main", "--project-root", "/p", "--help"})
	if err != nil {
		t.Fatal(err)
	}
	want := citeCheckArgs{asJSON: true, help: true, changed: "origin/main", projectRoot: "/p"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if short, err := parseCiteCheckArgs([]string{"-h"}); err != nil || !short.help {
		t.Errorf("-h: %+v %v", short, err)
	}
}

func TestDocsCiteCheck_BadFlagsExitTen(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"an unknown flag":         {"--bogus"},
		"--changed with no value": {"--changed"},
		"--changed with a flag":   {"--changed", "--json"},
		"a stray operand":         {"docs/a.md"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, _, stderr := runDocsCLI(append([]string{"cite-check"}, args...)...)
			if code != exitUsage || !strings.Contains(stderr, "usage: evolve docs cite-check") {
				t.Fatalf("code %d, stderr %q; want %d with the usage", code, stderr, exitUsage)
			}
		})
	}
}

func TestDocsCiteCheck_HelpAndTheVerbListNameTheVerb(t *testing.T) {
	t.Parallel()
	code, stdout, _ := runDocsCLI("cite-check", "--help")
	if code != 0 || !strings.Contains(stdout, "--changed") || !strings.Contains(stdout, "--project-root") || !strings.Contains(stdout, "--json") {
		t.Errorf("help: code %d, stdout %q", code, stdout)
	}
	if _, listing, _ := runDocsCLI("--help"); !strings.Contains(listing, "cite-check") {
		t.Errorf("the verb list must name cite-check: %q", listing)
	}
}

func TestDocsCiteCheck_AMissOutsideTheBaselineExitsOneAndNamesIt(t *testing.T) {
	t.Parallel()
	root := citeFixture(t, map[string]string{
		"docs/architecture/a.md": "x\n`go/gone.go:3` and `go/old.go:1` and [t](nope.md)\n",
		citeBaselinePath:         `{"docs/architecture/a.md":["go/old.go:1","go/was.go:1"]}`,
	})

	code, stdout, stderr := runDocsCLI("cite-check", "--project-root", root)

	want := "docs/architecture/a.md:2 file-missing go/gone.go:3: no such file\n" +
		"docs/architecture/a.md:2 link-missing nope.md: the link target does not exist\n" +
		"docs/architecture/a.md: baseline row go/was.go:1 is stale; remove it from " + docrefs.BaselineRelPath + "\n" +
		"cite-check: 2 miss(es) outside the baseline; 1 stale baseline row(s); 1 baselined; 1 doc(s) checked\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Fatalf("code %d, stdout:\n%s\nstderr %q\nwant code 1, stdout:\n%s", code, stdout, stderr, want)
	}
}

func TestDocsCiteCheck_ACleanTreeExitsZero(t *testing.T) {
	t.Parallel()
	root := citeFixture(t, map[string]string{"docs/architecture/a.md": "x\n", citeBaselinePath: "{}"})

	code, stdout, _ := runDocsCLI("cite-check", "--project-root", root)

	if code != 0 || stdout != "cite-check: 0 miss(es) outside the baseline; 0 stale baseline row(s); 0 baselined; 1 doc(s) checked\n" {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestDocsCiteCheck_JSONCarriesTheRowsAndTheCounts(t *testing.T) {
	t.Parallel()
	root := citeFixture(t, map[string]string{"docs/architecture/a.md": "`go/gone.go:3`\n", citeBaselinePath: "{}"})

	code, stdout, _ := runDocsCLI("cite-check", "--json", "--project-root", root)

	var envelope struct {
		Data citeCheckReport `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil || code != 1 {
		t.Fatalf("code %d, err %v, stdout %q", code, err, stdout)
	}
	got := envelope.Data
	want := citeCheckReport{Docs: 1, Misses: []citeMissRow{{Doc: "docs/architecture/a.md", Line: 1, Kind: docrefs.KindFileMissing, Cite: "go/gone.go:3", Reason: "no such file"}}, Stale: []citeStaleRow{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	stale := citeFixture(t, map[string]string{"docs/architecture/a.md": "x\n", citeBaselinePath: `{"docs/architecture/a.md":["go/was.go:1"]}`})
	code, stdout, _ = runDocsCLI("cite-check", "--json", "--project-root", stale)
	if code != 1 || !strings.Contains(stdout, `"stale_baseline_rows":[{"doc":"docs/architecture/a.md","cite":"go/was.go:1"}]`) {
		t.Errorf("a stale row must fail and be listed: code %d, stdout %q", code, stdout)
	}
	clean := citeFixture(t, map[string]string{citeBaselinePath: "{}"})
	_, stdout, _ = runDocsCLI("cite-check", "--json", "--project-root", clean)
	if !strings.Contains(stdout, `"misses":[]`) {
		t.Errorf("a clean run must print an empty list, not null: %q", stdout)
	}
}

func TestDocsCiteCheck_ChangedJudgesOnlyTheDocsThatChanged(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	writeSteFiles(t, repo.Dir, map[string]string{
		"docs/architecture/old.md": "`go/old-gone.go:1`\n",
		"docs/architecture/b.md":   "x\n",
		citeBaselinePath:           `{"docs/architecture/old.md":["go/old-gone.go:1","go/old-was.go:1"],"docs/architecture/b.md":["go/b-was.go:1"]}`,
	})
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "base")
	base := repo.Git("rev-parse", "HEAD")
	writeSteFiles(t, repo.Dir, map[string]string{
		"docs/architecture/b.md":   "`go/b-gone.go:1`\n",
		"docs/architecture/new.md": "`go/new-gone.go:1`\n",
		"go/other.go":              "package p\n",
	})

	code, stdout, _ := runDocsCLI("cite-check", "--changed", base, "--project-root", repo.Dir)

	want := "docs/architecture/b.md:1 file-missing go/b-gone.go:1: no such file\n" +
		"docs/architecture/new.md:1 file-missing go/new-gone.go:1: no such file\n" +
		"docs/architecture/b.md: baseline row go/b-was.go:1 is stale; remove it from " + docrefs.BaselineRelPath + "\n" +
		"cite-check: 2 miss(es) outside the baseline; 1 stale baseline row(s); 0 baselined; 2 doc(s) checked\n"
	if code != 1 || stdout != want {
		t.Fatalf("code %d, stdout:\n%s\nwant code 1, stdout:\n%s", code, stdout, want)
	}
}

func TestDocsCiteCheck_ReportsEachUnreadableInputAsAnIOError(t *testing.T) {
	t.Parallel()
	noBaseline := citeFixture(t, map[string]string{"docs/architecture/a.md": "x\n"})
	if code, _, stderr := runDocsCLI("cite-check", "--project-root", noBaseline); code != exitIO || !strings.HasPrefix(stderr, "evolve docs cite-check: ") {
		t.Errorf("a missing baseline: code %d, stderr %q", code, stderr)
	}
	if code, _, stderr := runDocsCLI("cite-check"); code != exitIO || !strings.Contains(stderr, "evolve docs cite-check: ") {
		t.Errorf("the working directory has no baseline: code %d, stderr %q", code, stderr)
	}
	repo := gittest.Fixture(t)
	writeSteFiles(t, repo.Dir, map[string]string{citeBaselinePath: "{}"})
	if code, _, stderr := runDocsCLI("cite-check", "--changed", "no-such-ref", "--project-root", repo.Dir); code != exitIO || !strings.Contains(stderr, "git diff") {
		t.Errorf("an unknown base: code %d, stderr %q", code, stderr)
	}
	if os.Geteuid() == 0 {
		return
	}
	root := citeFixture(t, map[string]string{"docs/architecture/a.md": "x\n", citeBaselinePath: "{}"})
	doc := filepath.Join(root, "docs", "architecture", "a.md")
	if err := os.Chmod(doc, 0); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runDocsCLI("cite-check", "--project-root", root); code != exitIO || !strings.Contains(stderr, "evolve docs cite-check: ") {
		t.Errorf("an unreadable doc: code %d, stderr %q", code, stderr)
	}
}

func TestDocsCiteCheck_TheCheckedInTreeIsGreen(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runDocsCLI("cite-check", "--project-root", findRepoRoot(t))
	if code != 0 {
		t.Fatalf("code %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

type citeFailingWriter struct{ err error }

func (w citeFailingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestDocsCiteCheck_AFailedWriteOfTheReportIsAnIOError(t *testing.T) {
	t.Parallel()
	root := citeFixture(t, map[string]string{citeBaselinePath: "{}"})
	boom := errors.New("closed pipe")
	for _, args := range [][]string{{"--project-root", root}, {"--json", "--project-root", root}} {
		var stderr bytes.Buffer
		if code := runCiteCheck(args, citeFailingWriter{boom}, &stderr); code != exitIO || !strings.Contains(stderr.String(), citeCheckPrefix) {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr.String())
		}
	}
}

func TestDocs_RoutesTheIndexVerbToItsOwnUsage(t *testing.T) {
	t.Parallel()
	code, _, stderr := runDocsCLI("index")
	if code != exitUsage || !strings.Contains(stderr, docsIndexUsage) {
		t.Errorf("code %d, stderr %q; want %d with the index usage", code, stderr, exitUsage)
	}
}
