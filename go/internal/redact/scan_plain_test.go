package redact_test

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/redact"
)

func TestScan_ParsedRunsPassAndRandomRunsInsideThemAreFlagged(t *testing.T) {
	t.Parallel()
	const random = "Zq8Xv3Lp0Rt7Ym2Kc9Wd4Hs6Jb1Nf5Ga8Ue3OiPx"
	plain := map[string]string{
		"go test name":      "TestC2138_001_ARealGhInATestSeesNoLogin",
		"benchmark name":    "BenchmarkParseTheWholeManifestOfEachBundle",
		"uuid":              "52df43eb-8bcf-499d-a2ac-f29da8e3e6e4",
		"slug":              "evolve-bridge-r01m8mtr8-c2725-build-pid55657-n7-1795996094",
		"camel identifier":  "ValidatorInitializationFailureHandler2Base64",
		"acronym word":      "ParseSHAAndCLIModesFromTheLogLines",
		"relative path":     "go/internal/incidentbundle/testdata/manifest",
		"temp path":         "/var/folders/xx/9k1lmx3x2n0gxh8gtq4s6b3c0000gn/T/work",
		"worktree path":     "/repo/.evolve/worktrees/cycle-cd3ae73e-2725/go",
		"uuid path segment": "/tmp/runs/52df43eb-8bcf-499d-a2ac-f29da8e3e6e4/out",
		"digest in path":    "/objects/3f786850e387550fdab836ed7e6dc881de23001b/pack",
	}
	for name, run := range plain {
		if out, findings := redact.Scan("x " + run + " y"); len(findings) != 0 || !strings.Contains(out, run) {
			t.Errorf("%s: Scan changed %q into %q with %v", name, run, out, findings)
		}
	}
	flagged := map[string]string{
		"random token":       random,
		"token in a path":    "/var/log/" + random + "/out",
		"std base64":         "Zq8Xv3Lp0Rt7Ym2Kc9Wd4Hs6Jb1Nf5Ga8Ue3+/Px=",
		"slug with token":    "evolve-bridge-" + random + "-build",
		"upper hash in path": "go/internal/" + random,
	}
	for name, run := range flagged {
		if out, findings := redact.Scan("x " + run + " y"); len(findings) == 0 || strings.Contains(out, random[8:30]) {
			t.Errorf("%s: Scan kept %q in %q with %v", name, run, out, findings)
		}
	}
}

func TestScan_ReportsOneFindingForEachKind(t *testing.T) {
	t.Parallel()
	const random = "Zq8Xv3Lp0Rt7Ym2Kc9Wd4Hs6Jb1Nf5Ga8Ue3OiPx"
	_, findings := redact.Scan("/Users/jdoe/x password=hunter2hunter2 " + random)
	kinds := map[string]int{}
	for _, f := range findings {
		kinds[f.Kind]++
	}
	want := map[string]int{redact.KindAccount: 1, redact.KindSecret: 1, redact.KindEntropy: 1}
	for kind, n := range want {
		if kinds[kind] != n {
			t.Errorf("kind %q: got %d findings, want %d (all: %v)", kind, kinds[kind], n, kinds)
		}
	}
	if _, findings := redact.Scan("password=[REDACTED],"); len(findings) != 1 {
		t.Errorf("a redaction that only trims the value must still report one finding, got %v", findings)
	}
}
