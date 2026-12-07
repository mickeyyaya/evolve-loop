//go:build acs

package cycle2836

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/acsverdict"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const hangingGo = "if [ \"$1\" = list ]; then echo example.com/x; exit 0; fi\nexec sleep 30"

const earlyPanicGo = "if [ \"$1\" = list ]; then echo example.com/x; exit 0; fi\necho 'panic: test timed out after 1s'\nexit 2"

const honoringGo = `if [ "$1" = list ]; then echo example.com/x; exit 0; fi
v=""
prev=""
for a in "$@"; do
  if [ "$prev" = -timeout ]; then v="$a"; fi
  prev="$a"
done
sleep "${v%s}"
echo "panic: test timed out after $v"
exit 2`

const recordingGo = "if [ \"$1\" = list ]; then echo example.com/x; exit 0; fi\necho \"$@\" > \"$(dirname \"$0\")/args\"\nexit 1"

const fixtureTestName = "TestSubprocessCapFitsGoTimeout"

var timeoutArg = regexp.MustCompile(`-timeout (\S+)`)

type messageLog struct{ lines []string }

func (m *messageLog) Errorf(format string, args ...any) {
	m.lines = append(m.lines, fmt.Sprintf(format, args...))
}

func (m *messageLog) Helper() {}

func (m *messageLog) text() string { return strings.Join(m.lines, "\n") }

func fakeGoDir(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func putOnPath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir+":/bin:/usr/bin")
}

func endLaneIn(t *testing.T, d time.Duration) {
	t.Helper()
	laneStart := time.Now()
	t.Setenv(ipcenv.ACSLaneEndKey, laneStart.Add(d).Format(time.RFC3339Nano))
}

type subprocessReturn struct {
	stderr string
	code   int
	err    error
}

func runSubprocess(t *testing.T, args ...string) subprocessReturn {
	t.Helper()
	done := make(chan subprocessReturn, 1)
	go func() {
		_, stderr, code, err := acsassert.SubprocessOutput("go", args...)
		done <- subprocessReturn{stderr, code, err}
	}()
	select {
	case r := <-done:
		return r
	case <-time.After(20 * time.Second):
		t.Fatalf("SubprocessOutput(go %v) did not return: no bound ends the call", args)
		return subprocessReturn{}
	}
}

func runGoTests(t *testing.T) (bool, string) {
	t.Helper()
	log := &messageLog{}
	done := make(chan bool, 1)
	go func() {
		spec := acsassert.GoTestSpec{Dir: t.TempDir(), Package: "./x", Pattern: "^" + fixtureTestName + "$", Names: []string{fixtureTestName}}
		done <- acsassert.GoTests(log, spec)
	}()
	select {
	case ok := <-done:
		return ok, log.text()
	case <-time.After(20 * time.Second):
		t.Fatal("GoTests did not return: no bound ends the call")
		return false, ""
	}
}

func boundClause(output string) string {
	_, after, found := strings.Cut(output, acsverdict.SubprocessBoundMarker)
	if !found {
		return ""
	}
	line, _, _ := strings.Cut(after, "\n")
	return line
}

func injectedTimeout(t *testing.T, bin string) time.Duration {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(bin, "args"))
	if err != nil {
		t.Fatalf("the fake go recorded no go test arguments: %v", err)
	}
	match := timeoutArg.FindStringSubmatch(string(raw))
	if match == nil {
		t.Fatalf("go test ran without -timeout, so nothing ends it before the kill: %q", strings.TrimSpace(string(raw)))
	}
	d, err := time.ParseDuration(match[1])
	if err != nil {
		t.Fatalf("-timeout value %q: %v", match[1], err)
	}
	return d
}

func TestC2836_001_BothRunnersGiveGoTestTheSameTimeoutBelowTheBound(t *testing.T) {
	endLaneIn(t, 100*time.Second)

	subprocessBin := fakeGoDir(t, recordingGo)
	putOnPath(t, subprocessBin)
	runSubprocess(t, "test", "-count=1", "./x")
	fromSubprocess := injectedTimeout(t, subprocessBin)

	runnerBin := fakeGoDir(t, recordingGo)
	putOnPath(t, runnerBin)
	runGoTests(t)
	fromRunner := injectedTimeout(t, runnerBin)

	if fromRunner < 85*time.Second || fromRunner > 91*time.Second {
		t.Errorf("GoTests passes -timeout %s, want about 0.9 of the 100s bound", fromRunner)
	}
	if diff := fromRunner - fromSubprocess; diff < -2*time.Second || diff > 2*time.Second {
		t.Errorf("GoTests -timeout %s differs from SubprocessOutput -timeout %s: two bound policies", fromRunner, fromSubprocess)
	}
}

func TestC2836_002_AHungRunOfEachRunnerEndsAtTheSameBound(t *testing.T) {
	putOnPath(t, fakeGoDir(t, hangingGo))
	endLaneIn(t, 2*time.Second)

	fromSubprocess := runSubprocess(t, "test", "./x")
	ok, fromRunner := runGoTests(t)

	if ok {
		t.Error("GoTests reported success for a hung go test")
	}
	if !errors.Is(fromSubprocess.err, acsassert.ErrSubprocessBound) {
		t.Errorf("SubprocessOutput err = %v, want ErrSubprocessBound", fromSubprocess.err)
	}
	subprocessClause := boundClause(fromSubprocess.stderr)
	runnerClause := boundClause(fromRunner)
	if subprocessClause == "" || runnerClause == "" {
		t.Fatalf("a runner did not name the bound: subprocess=%q runner=%q", subprocessClause, runnerClause)
	}
	if subprocessClause != runnerClause {
		t.Errorf("the runners name different bounds: subprocess %q, GoTests %q", subprocessClause, runnerClause)
	}
}

func TestC2836_003_ATimeoutPanicBeforeAnyBoundIsNotABoundHit(t *testing.T) {
	putOnPath(t, fakeGoDir(t, earlyPanicGo))
	endLaneIn(t, time.Minute)

	fromSubprocess := runSubprocess(t, "test", "./x")
	ok, fromRunner := runGoTests(t)

	if fromSubprocess.code != 2 {
		t.Errorf("SubprocessOutput code = %d, want the go test exit 2 kept", fromSubprocess.code)
	}
	if errors.Is(fromSubprocess.err, acsassert.ErrSubprocessBound) || strings.Contains(fromSubprocess.stderr, acsverdict.SubprocessBoundMarker) {
		t.Errorf("err=%v stderr=%q: panic text alone, with no bound reached, was reported as a bound hit", fromSubprocess.err, fromSubprocess.stderr)
	}
	if ok || strings.Contains(fromRunner, acsverdict.SubprocessBoundMarker) {
		t.Errorf("GoTests ok=%v messages=%q: want a plain failure with no bound marker", ok, fromRunner)
	}
}

func TestC2836_004_ATimeoutPanicAfterTheInjectedBoundIsStillABoundHit(t *testing.T) {
	putOnPath(t, fakeGoDir(t, honoringGo))
	endLaneIn(t, 3*time.Second)

	fromSubprocess := runSubprocess(t, "test", "./x")
	_, fromRunner := runGoTests(t)

	if fromSubprocess.code != 2 || !errors.Is(fromSubprocess.err, acsassert.ErrSubprocessBound) {
		t.Errorf("SubprocessOutput code=%d err=%v, want exit 2 kept and ErrSubprocessBound", fromSubprocess.code, fromSubprocess.err)
	}
	if !strings.Contains(fromSubprocess.stderr, acsverdict.SubprocessBoundMarker) {
		t.Errorf("SubprocessOutput stderr %q lacks the marker line a lane reads", fromSubprocess.stderr)
	}
	if !strings.Contains(fromRunner, acsverdict.SubprocessBoundMarker) {
		t.Errorf("GoTests messages %q lack the marker: a go test that ran into the injected -timeout must name the bound", fromRunner)
	}
}

func TestC2836_005_TheCapFitTestsStillPinSubprocessCapBelowTheLaneBudget(t *testing.T) {
	spec := acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./pkg/acsassert",
		Pattern: "^(TestSubprocessCapFitsGoTimeout|TestSubprocessCapFitsGoTimeout_RejectsATightPolicy)$",
		Names:   []string{"TestSubprocessCapFitsGoTimeout", "TestSubprocessCapFitsGoTimeout_RejectsATightPolicy"},
	}
	if !acsassert.GoTests(t, spec) {
		t.Error("the cap-fit tests no longer pass: nothing fails when subprocessCap outgrows the lane budget")
	}
}

var consumers = []string{"cmd/evolve", "internal/cli/inboxcmd", "ACS predicates"}

func purposeParagraph(t *testing.T, note string) string {
	t.Helper()
	_, after, found := strings.Cut(note, "## Purpose")
	if !found {
		t.Fatal("the package note has no Purpose section")
	}
	body, _, _ := strings.Cut(after, "\n## ")
	return strings.TrimSpace(body)
}

// acs-predicate: config-check
func TestC2836_006_TheInboxtestPackageDocAndNoteNameTheSameConsumers(t *testing.T) {
	root := acsassert.RepoRoot(t)
	source := filepath.Join(root, "go", "internal", "inboxtest", "inboxtest.go")
	file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ParseComments|parser.PackageClauseOnly)
	if err != nil || file.Doc == nil {
		t.Fatalf("parse package doc of %s: doc=%v err=%v", source, file != nil && file.Doc != nil, err)
	}
	noteRaw, err := os.ReadFile(filepath.Join(root, "docs", "architecture", "packages", "internal-inboxtest.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := file.Doc.Text()
	purpose := strings.ReplaceAll(purposeParagraph(t, string(noteRaw)), "`", "")
	for _, consumer := range consumers {
		inDoc := strings.Contains(doc, consumer)
		inNote := strings.Contains(purpose, consumer)
		if !inNote {
			t.Errorf("the package note no longer names the consumer %q", consumer)
		}
		if inDoc != inNote {
			t.Errorf("consumer %q: named in package doc=%s, in package note=%s", consumer, strconv.FormatBool(inDoc), strconv.FormatBool(inNote))
		}
	}
}
