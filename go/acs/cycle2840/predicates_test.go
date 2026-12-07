//go:build acs

package cycle2840

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/acsrunner"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	secretSentinel = "cycle2840-sentinel-not-a-real-secret"
	plainMarker    = "ENVPROBE_PLAIN_MARKER"
)

var credentialNames = []string{
	"ENVPROBE_API_KEY",
	"BRAVE_API_KEY",
	"serpapi_api_key",
	"ENVPROBE_TOKEN",
	"CLAUDE_CODE_MESSAGING_TOKEN",
	"ENVPROBE_SECRET",
	"ENVPROBE_PASSWORD",
}

var keptNames = []string{
	plainMarker,
	"ENVPROBE_KEYBOARD_LAYOUT",
	"ENVPROBE_TOKENIZER_MODE",
	"ENVPROBE_SECRETARY",
}

func namesIn(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, kv := range environ {
		if name, value, ok := strings.Cut(kv, "="); ok {
			out[name] = value
		}
	}
	return out
}

func seedParentEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range credentialNames {
		t.Setenv(name, secretSentinel)
	}
	for _, name := range keptNames {
		t.Setenv(name, "kept")
	}
}

func TestC2840_001_GuardRefusesAWholeEnvironmentPrintAndAllowsOneNamedVariable(t *testing.T) {
	out, errOut, code, err := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1",
		"-run", "^(TestNoTestPrintsAWholeProcessEnvironment|TestEnvironmentPrintSites_RefusesAWholeEnvironmentAndAllowsOneNamedVariable|TestEnvironmentPrintSites_RefusesEachFormattingCallAndEachEnvironmentSource)$",
		"-v", "./test/structure")
	if err != nil || code != 0 {
		t.Fatalf("env print guard exit=%d err=%v\n%s", code, err, acsassert.OutputTail(out+errOut, 30))
	}
	for _, name := range []string{"TestNoTestPrintsAWholeProcessEnvironment", "TestEnvironmentPrintSites_RefusesAWholeEnvironmentAndAllowsOneNamedVariable", "TestEnvironmentPrintSites_RefusesEachFormattingCallAndEachEnvironmentSource"} {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("guard test %s did not run and pass", name)
		}
	}
}

func TestC2840_002_GoTestEnvDropsCredentialVariablesAndKeepsTheToolchain(t *testing.T) {
	seedParentEnvironment(t)
	t.Setenv("GOFLAGS", "-count=1")

	got := namesIn(ipcenv.GoTestEnv())

	for _, name := range credentialNames {
		if _, present := got[name]; present {
			t.Errorf("GoTestEnv passes credential variable %s to a test child", name)
		}
	}
	for _, name := range append([]string{"PATH", "HOME", "GOFLAGS"}, keptNames...) {
		if _, present := got[name]; !present {
			t.Errorf("GoTestEnv drops %s, which a test child needs", name)
		}
	}
	for name, value := range got {
		if value == secretSentinel {
			t.Errorf("GoTestEnv carries the secret value under the name %s", name)
		}
	}
}

func TestC2840_003_AcsrunnerChildReceivesNoCredentialVariable(t *testing.T) {
	seedParentEnvironment(t)
	dir := t.TempDir()
	probe := `package envprobe

import (
	"os"
	"strings"
	"testing"
)

func TestChildEnvironment(t *testing.T) {
	if os.Getenv("` + plainMarker + `") == "" {
		t.Fatalf("child lost the plain marker variable")
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(name)
		for _, suffix := range []string{"_API_KEY", "_TOKEN", "_SECRET", "_PASSWORD"} {
			if strings.HasSuffix(upper, suffix) {
				t.Errorf("child received credential variable %s", name)
			}
		}
	}
}
`
	for name, body := range map[string]string{"go.mod": "module envprobe\n\ngo 1.21\n", "probe_test.go": probe} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	verdict, err := acsrunner.RunIn(context.Background(), dir, 2840, ".")

	if err != nil {
		t.Fatalf("acsrunner.RunIn = %v", err)
	}
	if verdict.GreenCount != 1 || verdict.RedCount != 0 {
		t.Errorf("child run green=%d red=%d, want 1 green and 0 red; red ids %v", verdict.GreenCount, verdict.RedCount, verdict.RedIDs)
		for _, p := range verdict.Predicates {
			t.Logf("%s: %s", p.Name, acsassert.OutputTail(p.Output, 8))
		}
	}
}

func TestC2840_004_IntegrationHarnessEnvironmentDropsCredentialVariables(t *testing.T) {
	seedParentEnvironment(t)

	got := namesIn(ciparity.CIEnv(os.Environ()))

	for _, name := range credentialNames {
		if _, present := got[name]; present {
			t.Errorf("integration harness env passes credential variable %s", name)
		}
	}
	if _, present := got["PATH"]; !present {
		t.Errorf("integration harness env drops PATH")
	}
}
