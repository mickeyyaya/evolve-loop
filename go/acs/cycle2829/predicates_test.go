//go:build acs

package cycle2829

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	goldenTest   = "TestHelpOutputIsUnchangedWhenVerbsRegisterThemselves"
	probeVerb    = "zz-acs-probe"
	probeSummary = "ACS probe verb that registers itself"
)

const probeVerbSource = `package main

import (
	"fmt"
	"io"
)

func init() {
	registerVerb(subcommand{
		Name:    "zz-acs-probe",
		Summary: "ACS probe verb that registers itself",
		Group:   "setup",
		Run: func(_ []string, _ io.Reader, stdout, _ io.Writer) int {
			fmt.Fprintln(stdout, "zz-acs-probe ran")
			return 0
		},
	})
}
`

const probeTestSource = `package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestZZAcsProbeVerbIsRegisteredWithoutEditingTheRegistry(t *testing.T) {
	cmd := lookupCommand("zz-acs-probe")
	if cmd == nil {
		t.Fatal("zz-acs-probe is not resolvable by lookupCommand")
	}
	var run bytes.Buffer
	if rc := cmd.Run(nil, strings.NewReader(""), &run, &run); rc != 0 || !strings.Contains(run.String(), "zz-acs-probe ran") {
		t.Fatalf("probe run rc=%d out=%q", rc, run.String())
	}
	var verbHelp bytes.Buffer
	if rc := cmd.Run([]string{"--help"}, strings.NewReader(""), &verbHelp, &verbHelp); rc != 0 || !strings.HasPrefix(verbHelp.String(), "evolve zz-acs-probe") {
		t.Fatalf("probe --help rc=%d out=%q", rc, verbHelp.String())
	}
	var top bytes.Buffer
	runHelp(nil, strings.NewReader(""), &top, &top)
	_, setupRows, found := strings.Cut(top.String(), "Set up and maintain:\n")
	if !found {
		t.Fatalf("help has no setup group:\n%s", top.String())
	}
	setupRows, _, _ = strings.Cut(setupRows, "\nGuards:")
	if !strings.Contains(setupRows, "zz-acs-probe") || !strings.Contains(setupRows, "ACS probe verb that registers itself") {
		t.Fatalf("the top-level help does not list the probe in the setup group:\n%s", setupRows)
	}
	if got := strings.Count(top.String(), "zz-acs-probe"); got != 1 {
		t.Fatalf("help lists the probe %d times, want 1", got)
	}
}
`

func writeOverlay(t *testing.T, cmdDir string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	replace := map[string]string{}
	for name, source := range files {
		backing := filepath.Join(dir, name)
		if err := os.WriteFile(backing, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		replace[filepath.Join(cmdDir, name)] = backing
	}
	raw, err := json.Marshal(map[string]map[string]string{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return overlay
}

func goTestCmdEvolve(t *testing.T, extra ...string) (output string, code int) {
	t.Helper()
	args := append([]string{"test", "-count=1", "-v"}, extra...)
	args = append(args, "./cmd/evolve")
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	return stdout + stderr, code
}

func TestC2829_001_TheHelpGoldenTestPassesAndItsGoldenIsTracked(t *testing.T) {
	root := acsassert.GoModuleDir(t)
	output, code := goTestCmdEvolve(t, "-run", "^"+goldenTest+"$")
	if code != 0 || !strings.Contains(output, "--- PASS: "+goldenTest) {
		t.Fatalf("%s did not run and pass (exit %d):\n%s", goldenTest, code, acsassert.OutputTail(output, 30))
	}
	for _, rel := range []string{"cmd/evolve/testdata/help_golden.txt", "cmd/evolve/help_golden_test.go"} {
		if _, _, rc, _ := acsassert.SubprocessOutputIn(root, "git", "check-ignore", "-q", rel); rc == 0 {
			t.Errorf("%s is gitignored: it would be dropped at ship", rel)
		}
	}
	golden, err := os.ReadFile(filepath.Join(root, "cmd", "evolve", "testdata", "help_golden.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Run waves and cycles:", "Guards:", "=== verb cycle ===", "alias release-pipeline -> release", "alias cli-health -> clihealth"} {
		if !strings.Contains(string(golden), want) {
			t.Errorf("the golden lost %q: the help surface it pins shrank", want)
		}
	}
}

func TestC2829_002_ANewVerbRegistersFromItsOwnFileAndTheRegistryHoldsNoVerbRows(t *testing.T) {
	root := acsassert.GoModuleDir(t)
	cmdDir := filepath.Join(root, "cmd", "evolve")
	overlay := writeOverlay(t, cmdDir, map[string]string{
		"zz_acs_probe_verb.go":      probeVerbSource,
		"zz_acs_probe_verb_test.go": probeTestSource,
	})
	output, code := goTestCmdEvolve(t, "-overlay", overlay, "-run", "^TestZZAcsProbeVerbIsRegisteredWithoutEditingTheRegistry$")
	if code != 0 || !strings.Contains(output, "--- PASS: TestZZAcsProbeVerbIsRegisteredWithoutEditingTheRegistry") {
		t.Fatalf("a verb registered from its own file is not served (exit %d):\n%s", code, acsassert.OutputTail(output, 30))
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(cmdDir, "registry.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		switch typ := lit.Type.(type) {
		case *ast.Ident:
			if typ.Name == "subcommand" {
				rows++
			}
		case *ast.ArrayType:
			if elt, ok := typ.Elt.(*ast.Ident); ok && elt.Name == "subcommand" {
				rows += len(lit.Elts)
			}
		}
		return true
	})
	if rows != 0 {
		t.Errorf("registry.go still holds %d subcommand rows: a new verb would edit it", rows)
	}
}

func TestC2829_003_TheHelpGoldenFailsWhenAVerbIsAddedWithoutRefreshingIt(t *testing.T) {
	cmdDir := filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
	overlay := writeOverlay(t, cmdDir, map[string]string{"zz_acs_probe_verb.go": probeVerbSource})
	output, code := goTestCmdEvolve(t, "-overlay", overlay, "-run", "^"+goldenTest+"$")
	if code == 0 {
		t.Fatalf("the golden passed with an unlisted verb: it pins nothing:\n%s", acsassert.OutputTail(output, 20))
	}
	if !strings.Contains(output, "--- FAIL: "+goldenTest) || !strings.Contains(output, "differs from testdata/help_golden.txt") {
		t.Errorf("the golden failed for another reason than the drift:\n%s", acsassert.OutputTail(output, 30))
	}
}

func TestC2829_004_TheRegistryConsumersAndTheGoFloorStayGreen(t *testing.T) {
	root := acsassert.GoModuleDir(t)
	if out, _, code, _ := acsassert.SubprocessOutputIn(root, "gofmt", "-l", "cmd/evolve", "acs/cycle2829"); code != 0 || strings.TrimSpace(out) != "" {
		t.Errorf("gofmt -l lists unformatted files (exit %d): %q", code, out)
	}
	consumers := []string{
		"TestReachabilitySubcommandRegistered", "TestCarryoverSubcommandRegistered",
		"TestAuthStoreTimes_TheVerbIsClassAAndRegistered", "TestRegistry_TheCodeVerbIsRegistered", goldenTest,
	}
	output, code := goTestCmdEvolve(t, "-run", "^("+strings.Join(consumers, "|")+")$")
	if code != 0 {
		t.Fatalf("registry consumers failed (exit %d):\n%s", code, acsassert.OutputTail(output, 30))
	}
	for _, name := range consumers {
		if !strings.Contains(output, "--- PASS: "+name) {
			t.Errorf("%s did not run and pass", name)
		}
	}
	stdout, stderr, vetCode, _ := acsassert.SubprocessOutputIn(root, "go", "vet", "./cmd/evolve")
	if vetCode != 0 {
		t.Errorf("go vet ./cmd/evolve exit=%d:\n%s", vetCode, acsassert.OutputTail(stdout+stderr, 30))
	}
}
