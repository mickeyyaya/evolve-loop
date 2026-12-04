package ship

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/shiperr"
)

const killFixtureDeadline = 4 * time.Second

func runBackstopWith(t *testing.T, parent context.Context, timeout time.Duration, runner func(ctx context.Context, log packLog) packOutcome) error {
	t.Helper()
	repo, goDir := importerFixture(t)
	mustWrite(t, filepath.Join(goDir, "internal", "base", "base.go"), "package base\n\nconst Stop = \"new-stop\"\n")
	swapImporterBackstopTimeout(t, timeout)
	files, ok := changedpkgs.ChangedFilesChecked(repo, "HEAD")
	if !ok {
		t.Fatal("the fixture change must be discoverable")
	}
	prev := goTestJSONFn
	goTestJSONFn = func(ctx context.Context, _ string, log packLog, _ []string) packOutcome { return runner(ctx, log) }
	t.Cleanup(func() { goTestJSONFn = prev })
	return runImporterBackstop(parent, packLog{notes: io.Discard, raw: io.Discard}, repo, repocontract.ModuleDir(repo), t.TempDir(), files, nil, nil)
}

func writeKillFixtureModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "go.mod"), "module example.com/killfix\n\ngo 1.21\n")
	mustWrite(t, filepath.Join(dir, "fast", "fast_test.go"), "package fast\n\nimport \"testing\"\n\nfunc TestFailsFast(t *testing.T) { t.Fatal(\"red on its own\") }\n")
	mustWrite(t, filepath.Join(dir, "slow", "slow_test.go"), "package slow\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSleepsPastTheDeadline(t *testing.T) { time.Sleep(10 * time.Minute) }\n")
	t.Setenv("GOCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOPROXY", "off")
	warm := exec.Command("go", "test", "-count=1", "-run", "^$", "./...")
	warm.Dir = dir
	if out, err := warm.CombinedOutput(); err != nil {
		t.Fatalf("warming the fixture module failed: %v\n%s", err, out)
	}
	return dir
}

func realRunnerOn(dir string, packages ...string) func(context.Context, packLog) packOutcome {
	return func(ctx context.Context, log packLog) packOutcome {
		return runGoTestJSONArgs(ctx, dir, log, append([]string{"test", "-json", "-count=1"}, packages...))
	}
}

func backstopCode(t *testing.T, err error) (shiperr.ShipErrorCode, shiperr.ShipErrorClass) {
	t.Helper()
	se, ok := shiperr.AsShipError(err)
	if !ok {
		t.Fatalf("error = %v, want a ship error", err)
	}
	return se.Code, se.Class
}

func TestImporterBackstop_RealGoTestRun(t *testing.T) {
	dir := writeKillFixtureModule(t)

	t.Run("a real kill at the deadline after one test failed on its own is capacity", func(t *testing.T) {
		run := realRunnerOn(dir, "./fast", "./slow")
		sawFastRed := false
		err := runBackstopWith(t, context.Background(), killFixtureDeadline, func(ctx context.Context, log packLog) packOutcome {
			out := run(ctx, log)
			for _, f := range out.failures {
				sawFastRed = sawFastRed || f.Test == "TestFailsFast"
			}
			return out
		})

		if !sawFastRed {
			t.Fatalf("TestFailsFast must reach the stream before the kill, or this run proves only the infra path: %v", err)
		}
		code, class := backstopCode(t, err)
		if code != shiperr.CodeRepoContractCapacity || class != shiperr.ShipClassTransient {
			t.Fatalf("code=%s class=%s, want REPO_CONTRACT_CAPACITY transient: %v", code, class, err)
		}
	})

	t.Run("the same red without a deadline is the gate", func(t *testing.T) {
		err := runBackstopWith(t, context.Background(), 20*time.Minute, realRunnerOn(dir, "./fast"))

		if code, _ := backstopCode(t, err); code != shiperr.CodeRepoContractGate {
			t.Fatalf("code=%s, want REPO_CONTRACT_GATE: %v", code, err)
		}
	})
}

func TestImporterBackstop_AParentDeadlineKeepsTheGateCode(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := runBackstopWith(t, parent, 20*time.Minute, func(ctx context.Context, _ packLog) packOutcome {
		<-ctx.Done()
		return packOutcome{failures: []packFailure{{Package: "p", Test: "TestRed"}}, err: errors.New("signal: killed")}
	})

	if code, _ := backstopCode(t, err); code != shiperr.CodeRepoContractGate {
		t.Fatalf("code=%s, want REPO_CONTRACT_GATE: %v", code, err)
	}
}

func TestRunClassifiedPack_AnExpiredDeadlineKeepsTheGateCodeOutsideTheImporterBackstop(t *testing.T) {
	t.Parallel()
	expired, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-expired.Done()

	err := runClassifiedPack(expired, io.Discard, t.TempDir(), "added-test backstop", func() packOutcome {
		return packOutcome{failures: []packFailure{{Package: "p", Test: "TestRed"}}, err: errors.New("signal: killed")}
	})

	if code, _ := backstopCode(t, err); code != shiperr.CodeRepoContractGate {
		t.Fatalf("code=%s, want REPO_CONTRACT_GATE: %v", code, err)
	}
}
