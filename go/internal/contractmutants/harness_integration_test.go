//go:build integration

package contractmutants

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gotooltest"
)

type contractMutant struct {
	name    string
	edits   [][2]string
	message string
}

const dossierShowReturn = "\tresult, rc := readCycleDossier(root, cycle, stderr)\n"

var contractMutants = []contractMutant{
	{
		name: "same-bytes-rewrite",
		edits: [][2]string{{dossierShowReturn, dossierShowReturn +
			"\tif rc == cliExitOK {\n\t\tb, _ := os.ReadFile(result.Path)\n\t\t_ = os.WriteFile(result.Path, b, 0o644)\n\t}\n"}},
		message: "changed the tree",
	},
	{
		name: "mode-change",
		edits: [][2]string{{dossierShowReturn, dossierShowReturn +
			"\tif rc == cliExitOK {\n\t\t_ = os.Chmod(result.Path, 0o600)\n\t}\n"}},
		message: "changed the tree",
	},
	{
		name: "write-in-home",
		edits: [][2]string{{dossierShowReturn, dossierShowReturn +
			"\t_ = os.WriteFile(os.Getenv(\"HOME\")+\"/stray\", []byte(\"x\"), 0o644)\n"}},
		message: "changed the tree",
	},
	{
		name: "write-in-tmpdir",
		edits: [][2]string{{dossierShowReturn, dossierShowReturn +
			"\t_ = os.WriteFile(os.Getenv(\"TMPDIR\")+\"/stray\", []byte(\"x\"), 0o644)\n"}},
		message: "changed the tree",
	},
	{
		name: "write-cwd",
		edits: [][2]string{{dossierShowReturn, dossierShowReturn +
			"\t_ = os.WriteFile(\"stray-cwd\", []byte(\"x\"), 0o644)\n"}},
		message: "changed the tree",
	},
	{
		name: "gh-call",
		edits: [][2]string{
			{"\t\"os\"\n", "\t\"os\"\n\t\"os/exec\"\n"},
			{dossierShowReturn, dossierShowReturn + "\t_ = exec.Command(\"gh\", \"--version\").Run()\n"},
		},
		message: "ran a forbidden command",
	},
	{
		name: "git-call",
		edits: [][2]string{
			{"\t\"os\"\n", "\t\"os\"\n\t\"os/exec\"\n"},
			{dossierShowReturn, dossierShowReturn + "\t_ = exec.Command(\"git\", \"status\").Run()\n"},
		},
		message: "ran a forbidden command",
	},
}

func writeContractOverlay(t *testing.T, source string, edits [][2]string) string {
	t.Helper()
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, e := range edits {
		if strings.Count(body, e[0]) != 1 {
			t.Fatalf("the anchor %q is not in %s exactly once: the mutant no longer applies", e[0], source)
		}
		body = strings.Replace(body, e[0], e[1], 1)
	}
	dir := t.TempDir()
	mutant := filepath.Join(dir, "mutant.go")
	if err := os.WriteFile(mutant, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {source: mutant}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(path, overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLIContract_HarnessKillsEachMutantOfDossierShow(t *testing.T) {
	t.Parallel()
	source, err := filepath.Abs("../../cmd/evolve/cmd_dossier_show.go")
	if err != nil {
		t.Fatal(err)
	}
	goDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range contractMutants {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			overlay := writeContractOverlay(t, source, m.edits)
			cmd := exec.Command("go", "test", "-tags", "integration", "-count=1", "-overlay", overlay,
				"-run", `^TestCLIContract_AlwaysVerbsWriteNothing$/^dossier_show$`, "./cmd/evolve")
			cmd.Dir = goDir
			cmd.Env = gotooltest.Env(os.Environ())
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("mutant %s survived: the harness passed a verb that breaks the read-only rule\n%s", m.name, out)
			}
			if !strings.Contains(string(out), m.message) {
				t.Fatalf("mutant %s failed for another reason, want %q in the output\n%s", m.name, m.message, out)
			}
		})
	}
}
