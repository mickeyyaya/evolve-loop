//go:build acs

package cycle2771

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	foregroundTest      = "^TestRun_DisplayMessageNamesTheForegroundProgramOfThePane$"
	foregroundSignature = "func foreground(table []proctree.Process, root int) string {"
	settledSignature    = "func foregroundSettled(table []proctree.Process, root int) string {"
	stressRuns          = 200
	stressRounds        = 3
	redTailLines        = 12
	firstReadBash       = `
var firstReadSeen sync.Map

func foreground(table []proctree.Process, root int) string {
	if _, seen := firstReadSeen.LoadOrStore(root, true); !seen {
		return "bash"
	}
	return foregroundSettled(table, root)
}
`
)

func faketmuxDir(t *testing.T) (goDir, pkgDir string) {
	t.Helper()
	goDir = filepath.Join(acsassert.RepoRoot(t), "go")
	return goDir, filepath.Join(goDir, "internal", "faketmux")
}

func firstReadBashOverlay(t *testing.T, pkgDir string) string {
	t.Helper()
	formatFile := filepath.Join(pkgDir, "format.go")
	raw, err := os.ReadFile(formatFile)
	if err != nil {
		t.Fatalf("cannot read the pane format source: %v", err)
	}
	src := string(raw)
	if strings.Count(src, foregroundSignature) != 1 || !strings.Contains(src, "import (\n") {
		t.Fatalf("format.go has no single %q to wrap: the pane fault cannot be injected", foregroundSignature)
	}
	src = strings.Replace(src, foregroundSignature, settledSignature, 1)
	src = strings.Replace(src, "import (\n", "import (\n\t\"sync\"\n", 1)
	dir := t.TempDir()
	faulted := filepath.Join(dir, "format.go")
	if err := os.WriteFile(faulted, []byte(src+firstReadBash), 0o600); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]map[string]string{"Replace": {formatFile: faulted}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return overlay
}

func spinUnderLoad(t *testing.T) {
	t.Helper()
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	for i := 0; i < 2*runtime.NumCPU(); i++ {
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
}

func runForegroundTest(t *testing.T, goDir string, runs int, extra ...string) (string, int) {
	t.Helper()
	args := append([]string{"-C", goDir, "test", "-count=" + strconv.Itoa(runs)}, extra...)
	args = append(args, "-run", foregroundTest, "./internal/faketmux")
	stdout, stderr, code, _ := acsassert.SubprocessOutput("go", args...)
	return stdout + stderr, code
}

func TestC2771_001_AFirstReadOfAnUnsettledPaneIsRetriedNotAsserted(t *testing.T) {
	goDir, pkgDir := faketmuxDir(t)
	overlay := firstReadBashOverlay(t, pkgDir)

	out, code := runForegroundTest(t, goDir, 1, "-overlay", overlay)

	if code != 0 {
		t.Errorf("the idle-pane assertion read the pane once while it showed bash (exit %d); red message:\n%s", code, acsassert.OutputTail(out, redTailLines))
	}
}

func TestC2771_002_TheTestPassesTwoHundredOfTwoHundredInACoverStrictRunUnderLoad(t *testing.T) {
	goDir, _ := faketmuxDir(t)
	spinUnderLoad(t)

	for round := 1; round <= stressRounds; round++ {
		out, code := runForegroundTest(t, goDir, stressRuns, "-cover", "-covermode=atomic")
		if code != 0 {
			t.Fatalf("round %d of %d: the foreground test did not pass %d of %d in a cover run under load (exit %d); red message:\n%s", round, stressRounds, stressRuns, stressRuns, code, acsassert.OutputTail(out, redTailLines))
		}
	}
}
