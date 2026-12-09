//go:build acs

package cycle2877

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const cmdPkg = "github.com/mickeyyaya/evolve-loop/go/cmd/evolve"

func assertNamedTestsPass(t *testing.T, names ...string) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-run", pattern, "-v", "-count=1", cmdPkg)
	if code == -1 {
		t.Fatalf("go test failed to launch: %v\n%s", err, stderr)
	}
	out := stdout + stderr
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not pass:\n%s", name, acsassert.OutputTail(out, 40))
		}
	}
}

func TestC2877_001_CIStateOfReadsTheTypedSourceNeverTheLabel(t *testing.T) {
	assertNamedTestsPass(t,
		"TestCIStateOf_ReadsTheTypedSourceAndNeverTheWorkflowLabel",
		"TestCIStateOf_AnUnavailableReadingKeepsItsSourceTable",
		"TestStatusLocalMainCI_CarriesTheLocalSourceOnEveryPath",
		"TestCIStateOf",
	)
}

func TestC2877_002_ARenamedWorkflowLabelDoesNotChangeTheA6Table(t *testing.T) {
	assertNamedTestsPass(t,
		"TestA6Table_ARenamedWorkflowLabelDoesNotChangeIt",
		"TestA6Table_AGithubReadingUnderTheLocalLabelStaysOnTheGithubTable",
		"TestCheckinA6ReadsLocalVerdictAtLocalSource",
		"TestStatusMainCIAtLocalSourceNamesAnUnreadableHead",
	)
}
