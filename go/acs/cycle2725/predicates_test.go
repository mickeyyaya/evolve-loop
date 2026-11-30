//go:build acs

// Package cycle2725 holds the predicates of the one redaction rule, redact.Scan, for evidence add and issue check.
package cycle2725

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	modulePath   = "github.com/mickeyyaya/evolve-loop/go"
	redactPkg    = modulePath + "/internal/redact"
	bundlePkg    = modulePath + "/internal/incidentbundle"
	cmdPkg       = modulePath + "/cmd/evolve"
	redactDoc    = "docs/architecture/packages/internal-redact.md"
	fullCoverage = 100.0
)

func TestC2725_001_AddAndCheckAgreeOnTestNamesPathsAndRandomTokens(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: bundlePkg,
		Pattern: "^(TestScan_AddAndCheckAgree)$",
		Names:   []string{"TestScan_AddAndCheckAgree"},
	})
}

func TestC2725_002_ScanFlagsAtLeast9990Of10000RandomTokens(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: redactPkg,
		Pattern: "^(TestScan_FlagsRandomTokens)$",
		Names:   []string{"TestScan_FlagsRandomTokens"},
	})
}

func TestC2725_003_EverySecretPatternStillRedactsThroughScan(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: redactPkg,
		Pattern: "^(TestScan_EverySecretPatternStillRedacts)$",
		Names:   []string{"TestScan_EverySecretPatternStillRedacts"},
	})
}

func TestC2725_004_TheAccountSegmentBecomesAccountInTheCopyAndInSourceAddress(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: redactPkg,
		Pattern: "^(TestScan_ReplacesEachAccountForm)$",
		Names:   []string{"TestScan_ReplacesEachAccountForm"},
	})
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: bundlePkg,
		Pattern: "^(TestScan_RedactsTheAccountName)$",
		Names:   []string{"TestScan_RedactsTheAccountName"},
	})
}

func TestC2725_005_NoTestNameIsFlaggedAndRandomTokensAreCaughtAtAddAndAtCheck(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: bundlePkg,
		Pattern: "^(TestScan_PassesEveryTestNameInGo|TestScan_RandomTokensAreCaughtAtAddAndAtCheck)$",
		Names:   []string{"TestScan_PassesEveryTestNameInGo", "TestScan_RandomTokensAreCaughtAtAddAndAtCheck"},
	})
}

func TestC2725_006_EveryFunctionOfBothPackagesIsFullyCovered(t *testing.T) {
	for _, pkg := range []string{"./internal/redact", "./internal/incidentbundle"} {
		goDir := acsassert.GoModuleDir(t)
		profile := filepath.Join(t.TempDir(), "cover.out")
		out, errOut, code, err := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-coverprofile", profile, pkg)
		if err != nil || code != 0 {
			t.Fatalf("go test %s exited %d (err=%v)\n%s\n%s", pkg, code, err, acsassert.OutputTail(out, 30), acsassert.OutputTail(errOut, 30))
		}
		funcs, errOut, code, err := acsassert.SubprocessOutputIn(goDir, "go", "tool", "cover", "-func", profile)
		if err != nil || code != 0 {
			t.Fatalf("go tool cover %s exited %d (err=%v)\n%s", pkg, code, err, errOut)
		}
		for _, line := range strings.Split(funcs, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 || fields[0] == "total:" {
				continue
			}
			if pct, err := acsassert.FuncCoverage(funcs, fields[1]); err != nil || pct < fullCoverage {
				t.Errorf("%s: function %s is at %.1f%% (err=%v), want 100.0%%", pkg, fields[1], pct, err)
			}
		}
		if pkg == "./internal/redact" {
			if pct, err := acsassert.FuncCoverage(funcs, "Scan"); err != nil || pct < fullCoverage {
				t.Errorf("%s: Scan is at %.1f%% (err=%v), want 100.0%%", pkg, pct, err)
			}
		}
	}
}

func TestC2725_007_ThePackageNoteStatesTheOneRuleAndPassesSteLint(t *testing.T) {
	root := acsassert.RepoRoot(t)
	bin := filepath.Join(t.TempDir(), "evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", filepath.Join(root, "go"), "build", "-o", bin, "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("go build ./cmd/evolve failed (exit=%d err=%v)\n%s\n%s", code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 40))
	}
	doc := filepath.Join(root, redactDoc)
	stdout, stderr, code, err = acsassert.SubprocessOutput(bin, "docs", "ste-lint", "--strict", doc)
	if err != nil || code != 0 || !strings.Contains(stdout+stderr, "0 finding(s)") {
		t.Errorf("ste-lint --strict is not clean (exit=%d err=%v)\n%s\n%s", code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 40))
	}
	// acs-predicate: config-check
	for _, needle := range []string{"`Scan`", "[ACCOUNT]", "`add`", "`check`"} {
		if !acsassert.FileContains(t, doc, needle) {
			t.Errorf("%s must state the one rule: it lacks %s", redactDoc, needle)
		}
	}
}

func TestC2725_008_TheIssueCliReachesScanFromAddAndFromCheck(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: cmdPkg,
		Pattern: "^(TestRunIssue_AddRedactsWhatCheckFlags|TestRunIssue_CheckFlagsATokenPlantedInACopy)$",
		Names:   []string{"TestRunIssue_AddRedactsWhatCheckFlags", "TestRunIssue_CheckFlagsATokenPlantedInACopy"},
	})
}

func TestC2725_009_TheCaptureKeepsTheContentOfACleanSource(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: bundlePkg,
		Pattern: "^(TestScan_KeepsTheContentOfACleanSource)$",
		Names:   []string{"TestScan_KeepsTheContentOfACleanSource"},
	})
}
