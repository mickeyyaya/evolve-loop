//go:build acs

package cycle2770

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/opscmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/marketplacepoll"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const target = "1.2.3"

func marketplaceAt(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"name":"evo","version":%q}`, version)
	if err := os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func scrub(log, dir string) string {
	return strings.ReplaceAll(log, dir, "<marketplace-dir>")
}

func steppingClock() func() time.Time {
	at := time.Unix(0, 0)
	return func() time.Time {
		at = at.Add(2 * time.Second)
		return at
	}
}

func productionRun(t *testing.T, version string) string {
	t.Helper()
	var log bytes.Buffer
	dir := marketplaceAt(t, version)
	res, err := marketplacepoll.Run(marketplacepoll.Options{
		Target:         target,
		MarketplaceDir: dir,
		MaxWait:        time.Second,
		PollInterval:   time.Second,
		Stderr:         &log,
	})
	if err != nil || !res.Converged {
		t.Fatalf("production-seam Run did not converge: res=%+v err=%v log=%s", res, err, log.String())
	}
	return scrub(log.String(), dir)
}

func productionCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := opscmd.RunMarketplacePoll(args, nil, &stdout, &stderr)
	return code, stdout.String() + stderr.String()
}

func timeoutRun(t *testing.T, version string) string {
	t.Helper()
	var log bytes.Buffer
	dir := marketplaceAt(t, version)
	_, err := marketplacepoll.Run(marketplacepoll.Options{
		Target:         target,
		MarketplaceDir: dir,
		MaxWait:        time.Second,
		PollInterval:   time.Second,
		Stderr:         &log,
		Now:            steppingClock(),
		Sleep:          func(time.Duration) {},
		Pull:           func(string) error { return nil },
	})
	if err == nil {
		t.Fatalf("version %q never matches %s, want a timeout error", version, target)
	}
	return scrub(log.String(), dir)
}

func dryRunLog(t *testing.T) string {
	t.Helper()
	dir := marketplaceAt(t, target)
	code, out := productionCLI(t, target, "--dry-run", "--marketplace-dir", dir)
	if code != 0 {
		t.Fatalf("dry-run exit %d: %s", code, out)
	}
	return scrub(out, dir)
}

func convergedCLILog(t *testing.T) string {
	t.Helper()
	dir := marketplaceAt(t, target)
	code, out := productionCLI(t, target, "--max-wait-s", "1", "--poll-interval-s", "1", "--marketplace-dir", dir)
	if code != 0 {
		t.Fatalf("converged CLI run exit %d: %s", code, out)
	}
	return scrub(out, dir)
}

func allProductionLogs(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"Run with default seams":      productionRun(t, target),
		"CLI converged":               convergedCLILog(t),
		"CLI dry-run":                 dryRunLog(t),
		"timeout, version mismatch":   timeoutRun(t, "0.0.1"),
		"timeout, unreadable version": timeoutRun(t, ""),
	}
}

func TestC2770_001_ProductionLogClaimsNoRefreshThatDidNotHappen(t *testing.T) {
	for name, log := range allProductionLogs(t) {
		lower := strings.ToLower(log)
		for _, claim := range []string{"refreshed", "running release", "invoke release", "done: marketplace +"} {
			if strings.Contains(lower, claim) {
				t.Errorf("%s: log claims a refresh the production seams never run (%q):\n%s", name, claim, log)
			}
		}
		for _, line := range strings.Split(lower, "\n") {
			if strings.Contains(line, "refresh") && !strings.Contains(line, "not") {
				t.Errorf("%s: log line mentions a refresh without saying it is not done: %q", name, line)
			}
		}
	}
}

func TestC2770_002_NoLogLineNamesReleaseShOrLegacyScripts(t *testing.T) {
	for name, log := range allProductionLogs(t) {
		for _, banned := range []string{"release.sh", "legacy/scripts", "legacy\\scripts"} {
			if strings.Contains(log, banned) {
				t.Errorf("%s: log names %q:\n%s", name, banned, log)
			}
		}
	}
}

func TestC2770_003_NoWarnHintIsReachableOrItNamesACheckThatReadsInstalledPlugins(t *testing.T) {
	if _, has := reflect.TypeOf(marketplacepoll.Options{}).FieldByName("ReleaseSh"); has {
		t.Errorf("marketplacepoll.Options still has the ReleaseSh seam, the only way to reach the WARN hint that names release.sh")
	}
	if _, has := reflect.TypeOf(marketplacepoll.Result{}).FieldByName("ReleaseShRunOK"); has {
		t.Errorf("marketplacepoll.Result still reports ReleaseShRunOK for a step production never runs")
	}
	for name, log := range allProductionLogs(t) {
		for _, line := range strings.Split(log, "\n") {
			if strings.Contains(line, "WARN") || strings.Contains(line, "bash ") {
				t.Errorf("%s: log carries a WARN or shell hint with no check behind it: %q", name, line)
			}
		}
	}
}

func TestC2770_004_ChangedFunctionsAreAtFullCoverageAndTheRefreshStepIsGone(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	for _, tc := range []struct {
		pkg, run, file string
	}{
		{"./internal/marketplacepoll", "", "marketplacepoll.go"},
		{"./internal/cli/opscmd", "MarketplacePoll", "marketplace_poll.go"},
	} {
		profile := filepath.Join(t.TempDir(), "cover.out")
		args := []string{"test", "-count=1", "-coverprofile=" + profile}
		if tc.run != "" {
			args = append(args, "-run", tc.run)
		}
		args = append(args, tc.pkg)
		out, errOut, code, _ := acsassert.SubprocessOutputIn(mod, "go", args...)
		if code != 0 {
			t.Fatalf("go test %s exit %d:\n%s", tc.pkg, code, acsassert.OutputTail(out+errOut, 20))
		}
		report, _, code, err := acsassert.SubprocessOutputIn(mod, "go", "tool", "cover", "-func="+profile)
		if err != nil || code != 0 {
			t.Fatalf("go tool cover exit %d: %v", code, err)
		}
		seen := 0
		for _, line := range strings.Split(report, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 || !strings.Contains(fields[0], tc.file+":") {
				continue
			}
			seen++
			if fields[len(fields)-1] != "100.0%" {
				t.Errorf("%s in %s is at %s statement coverage, want 100.0%%", fields[1], tc.pkg, fields[len(fields)-1])
			}
		}
		if seen == 0 {
			t.Errorf("cover report lists no function of %s", tc.file)
		}
		for _, gone := range []string{"DefaultReleaseSh", "refreshInstalledPlugins"} {
			if _, err := acsassert.FuncCoverage(report, gone); err == nil {
				t.Errorf("%s still exists in %s: the no-op refresh step must be removed", gone, tc.pkg)
			}
		}
	}
}
