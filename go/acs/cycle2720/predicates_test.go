//go:build acs

package cycle2720

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runCoreTests(t *testing.T, runPattern string) (string, int) {
	t.Helper()
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", runPattern, "./internal/core")
	if code < 0 {
		t.Fatalf("go test did not run: %v", err)
	}
	return out + errOut, code
}

func TestC2720_001_DifferentCommittedContentNeverSharesATemplate(t *testing.T) {
	out, code := runCoreTests(t, "^(TestHistoryTemplateName_|TestNewCommittedHistoryLane_)")
	if code != 0 {
		t.Fatalf("template-key tests not green (exit %d):\n%s", code, acsassert.OutputTail(out, 25))
	}
	for _, name := range []string{
		"TestHistoryTemplateName_DifferentCommittedContentNeverSharesAName",
		"TestHistoryTemplateName_TheSameContentKeepsOneNameWhateverTheMapOrder",
		"TestNewCommittedHistoryLane_EachCommittedContentKeepsItsOwnRepo",
	} {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("%s did not run and pass", name)
		}
	}
}

func TestC2720_002_HistoryFloorTestsAndGitStartsCeilingStayGreen(t *testing.T) {
	out, code := runCoreTests(t, "^(TestStaticBuildFloorChecks_|TestCoreTestGitStartsStayInsideTheRecordedCount$)")
	if code != 0 {
		t.Fatalf("history-floor or git-starts ceiling not green (exit %d):\n%s", code, acsassert.OutputTail(out, 25))
	}
	for _, name := range []string{
		"TestStaticBuildFloorChecks_ARenamedFileThatDropsItsHistoryCommentIsNamed",
		"TestStaticBuildFloorChecks_ShadowCountsEveryUnrecordedGroup",
		"TestCoreTestGitStartsStayInsideTheRecordedCount",
	} {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("%s did not run and pass", name)
		}
	}
}
