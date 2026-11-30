package repocontract

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var deletedTreePrefixes = []string{"scripts/", "legacy/"}

var wrapperVerbs = map[string]string{
	"status":       "status",
	"health":       "cycle-health",
	"verify-chain": "ledger verify",
	"preflight":    "release-preflight",
	"check-caps":   "bridge probe",
}

var retiredWrappers = map[string]bool{"cost": true}

var execLine = regexp.MustCompile(`(?m)^exec "\$_bin" (.+?) "\$@"$`)

func binWrapperProblems(t *testing.T, binDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(binDir)
	if err != nil {
		t.Fatalf("read %s: %v", binDir, err)
	}
	var problems []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		body, err := os.ReadFile(filepath.Join(binDir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		for _, prefix := range deletedTreePrefixes {
			if strings.Contains(string(body), prefix) {
				problems = append(problems, e.Name()+" names the deleted tree "+prefix)
			}
		}
	}
	return problems
}

func readmeRow(name, verb string) *regexp.Regexp {
	return regexp.MustCompile("(?m)^\\| `\\./bin/" + regexp.QuoteMeta(name) + "[^`]*` \\| `evolve " + regexp.QuoteMeta(verb) + "` \\|")
}

func wrapperVerbProblems(t *testing.T, binDir, registry string) []string {
	t.Helper()
	readme := readFileOrFatal(t, filepath.Join(binDir, "README.md"))
	var problems []string
	for name, want := range wrapperVerbs {
		body := readFileOrFatal(t, filepath.Join(binDir, name))
		m := execLine.FindStringSubmatch(body)
		if m == nil || m[1] != want {
			problems = append(problems, name+" must exec the verb "+want)
		}
		if !strings.Contains(registry, `Name: "`+strings.Fields(want)[0]+`"`) {
			problems = append(problems, name+" runs a verb that the registry does not list: "+want)
		}
		if !readmeRow(name, want).MatchString(readme) {
			problems = append(problems, "bin/README.md does not pair "+name+" with evolve "+want)
		}
	}
	for name := range retiredWrappers {
		if execLine.MatchString(readFileOrFatal(t, filepath.Join(binDir, name))) {
			problems = append(problems, name+" is retired and must not exec a verb")
		}
	}
	return problems
}

func readFileOrFatal(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("wrapper input %s is unreadable: %v", filepath.Base(path), err)
	}
	return strings.TrimSpace(string(body)) + "\n"
}

func TestBinWrappers_NameNoDeletedScriptTree(t *testing.T) {
	t.Parallel()
	problems := binWrapperProblems(t, filepath.Join(realModuleRoot(t), "..", "bin"))
	if len(problems) > 0 {
		t.Errorf("bin/ entries point at a tree that the Go port deleted; call an evolve verb instead:\n  %s", strings.Join(problems, "\n  "))
	}
}

func TestBinWrappers_ExecRegisteredVerbs(t *testing.T) {
	t.Parallel()
	root := realModuleRoot(t)
	registry := readFileOrFatal(t, filepath.Join(root, "cmd", "evolve", "registry.go"))
	problems := wrapperVerbProblems(t, filepath.Join(root, "..", "bin"), registry)
	if len(problems) > 0 {
		t.Errorf("bin/ wrappers drifted from the evolve verbs:\n  %s", strings.Join(problems, "\n  "))
	}
}

func TestWrapperVerbProblems_FlagsEveryDrift(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"status":       "exec \"$_bin\" statusx \"$@\"\n",
		"health":       "exec \"$_bin\" cycle-health \"$@\"\n",
		"verify-chain": "exec \"$_bin\" ledger verify \"$@\"\n",
		"preflight":    "exec \"$_bin\" release-preflight \"$@\"\n",
		"check-caps":   "exec \"$_bin\" bridge probe \"$@\"\n",
		"cost":         "exec \"$_bin\" cost \"$@\"\n",
		"README.md":    "| `./bin/status` | `evolve cycle-health` | x |\n| `./bin/health <cycle>` | `evolve cycle-health` | x |\n| `./bin/verify-chain` | `evolve ledger verify` | x |\n| `./bin/preflight <v>` | `evolve release-preflight` | x |\n| `./bin/check-caps` | `evolve status` | x |\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := strings.Join(wrapperVerbProblems(t, dir, `Name: "cycle-health" Name: "ledger" Name: "release-preflight"`), "|")
	for _, want := range []string{
		"status must exec the verb status",
		"status runs a verb that the registry does not list: status",
		"bin/README.md does not pair status with evolve status",
		"check-caps runs a verb that the registry does not list: bridge probe",
		"bin/README.md does not pair check-caps with evolve bridge probe",
		"cost is retired and must not exec a verb",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing problem %q in %q", want, got)
		}
	}
	for _, clean := range []string{"health must", "verify-chain must", "preflight must"} {
		if strings.Contains(got, clean) {
			t.Errorf("unexpected problem %q in %q", clean, got)
		}
	}
}

func TestBinWrapperProblems_FlagsBothDeletedTrees(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"old":   "exec bash \"$R/scripts/observability/x.sh\"\n",
		"older": "bash legacy/utility/y.sh\n",
		"good":  "exec \"$B\" status \"$@\"\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := strings.Join(binWrapperProblems(t, dir), "|")
	if !strings.Contains(got, "old names the deleted tree scripts/") || !strings.Contains(got, "older names the deleted tree legacy/") || strings.Contains(got, "good") {
		t.Errorf("problems = %q", got)
	}
}
