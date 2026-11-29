//go:build acs

package cycle2702

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const policyFile = "policy.json"

var (
	writingSubverbs = []string{"init", "set", "unset", "migrate"}
	registryTests   = []string{
		"TestRegistry_CLIRoutingSummaryNamesWriters",
		"TestRegistry_NoReadOnlyClaimOverVerbWithWritingSubverbs",
		"TestCLIRouting_HelpNamesSubverbsThatWritePolicy",
	}
	buildOnce sync.Once
	builtPath string
	buildDir  string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(acsassert.RepoRoot(t), "go")
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "cycle2702-evolve-")
		if buildErr != nil {
			return
		}
		builtPath = filepath.Join(buildDir, "evolve")
		_, stderr, _, err := acsassert.SubprocessOutputIn(dir, "go", "build", "-o", builtPath, "./cmd/evolve")
		if err != nil {
			buildErr = err
			t.Logf("go build output tail: %s", acsassert.OutputTail(stderr, 30))
		}
	})
	if buildErr != nil {
		t.Fatalf("cannot build the production binary: %v", buildErr)
	}
	return builtPath
}

func TestC2702_001_CLIRoutingHelpNamesTheSubverbsThatWritePolicy(t *testing.T) {
	stdout, stderr, _, err := acsassert.SubprocessOutputIn(t.TempDir(), evolveBinary(t), "cli-routing", "--help")
	if err != nil {
		t.Fatalf("cli-routing --help failed: %v\n%s", err, stderr)
	}
	for _, line := range strings.Split(stdout+"\n"+stderr, "\n") {
		if !strings.Contains(line, policyFile) {
			continue
		}
		complete := true
		for _, w := range writingSubverbs {
			if !strings.Contains(line, w) {
				complete = false
			}
		}
		if complete {
			return
		}
	}
	t.Errorf("RED: no help line names %s together with every writing subverb %v:\n%s", policyFile, writingSubverbs, stdout)
}

func TestC2702_002_NoRegistrySummaryClaimsReadOnlyForAVerbWithWritingSubverbs(t *testing.T) {
	out, stderr, _, _ := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-v",
		"-run", "^("+strings.Join(registryTests, "|")+")$", "./cmd/evolve")
	out += stderr
	for _, name := range registryTests {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not pass\n%s", name, acsassert.OutputTail(out, 20))
		}
	}
}
