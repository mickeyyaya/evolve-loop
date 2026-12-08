package repocontract

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/agentclass"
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
		if !verbRegistered(registry, strings.Fields(want)) {
			problems = append(problems, name+" runs a verb that the registry does not list: "+want)
		}
		if !readmeRow(name, want).MatchString(readme) {
			problems = append(problems, "bin/README.md does not pair "+name+" with evolve "+want)
		}
	}
	problems = append(problems, readOnlyClaimProblems(readme)...)
	for name := range retiredWrappers {
		if execLine.MatchString(readFileOrFatal(t, filepath.Join(binDir, name))) {
			problems = append(problems, name+" is retired and must not exec a verb")
		}
	}
	return problems
}

func verbRegistered(registry string, path []string) bool {
	decl := `registerVerb(subcommand{Name: "` + path[0] + `"`
	for _, block := range strings.Split(registry, "\f") {
		if !strings.Contains(block, decl) {
			continue
		}
		for _, sub := range path[1:] {
			listed := regexp.MustCompile(`registerVerb\(subcommand\{Name: "` + regexp.QuoteMeta(path[0]) + `"[^\n]*Subverbs: \[\]string\{[^}]*"` + regexp.QuoteMeta(sub) + `"`)
			if !listed.MatchString(block) && !strings.Contains(block, `case "`+sub+`":`) {
				return false
			}
		}
		return true
	}
	return false
}

var readOnlyClaim = regexp.MustCompile("(?m)^Read-only wrappers: (.+)\\.$")

var backticked = regexp.MustCompile("`([^`]+)`")

func readOnlyClaimProblems(readme string) []string {
	m := readOnlyClaim.FindStringSubmatch(readme)
	if m == nil {
		return []string{"bin/README.md has no line that starts with Read-only wrappers:"}
	}
	claimed := map[string]bool{}
	for _, b := range backticked.FindAllStringSubmatch(m[1], -1) {
		claimed[b[1]] = true
	}
	var problems []string
	for name, verb := range wrapperVerbs {
		readOnly := agentclass.Of(strings.Fields(verb)).Class == agentclass.Allowed
		switch {
		case claimed[name] && !readOnly:
			problems = append(problems, "bin/README.md lists "+name+" as read-only but evolve "+verb+" is not class A")
		case !claimed[name] && readOnly:
			problems = append(problems, "bin/README.md omits "+name+" from the read-only wrappers but evolve "+verb+" is class A")
		}
		delete(claimed, name)
	}
	for name := range claimed {
		problems = append(problems, "bin/README.md lists "+name+" as read-only but it is no wrapper")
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

func registeredVerbSource(t *testing.T, cmdDir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(cmdDir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no verb source in %s: %v", cmdDir, err)
	}
	var all strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		all.WriteString(readFileOrFatal(t, f))
		all.WriteByte('\f')
	}
	return all.String()
}

func TestRegisteredVerbSource_SkipsTestFilesAndReadsVerbFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{"a.go": `registerVerb(subcommand{Name: "alpha"})`, "b_test.go": `Name: "beta"`}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := registeredVerbSource(t, dir)
	if !strings.Contains(got, `Name: "alpha"`) || strings.Contains(got, "beta") {
		t.Errorf("source = %q", got)
	}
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
	registry := registeredVerbSource(t, filepath.Join(root, "cmd", "evolve"))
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
		"README.md":    "| `./bin/status` | `evolve cycle-health` | x |\n| `./bin/health <cycle>` | `evolve cycle-health` | x |\n| `./bin/verify-chain` | `evolve ledger verify` | x |\n| `./bin/preflight <v>` | `evolve release-preflight` | x |\n| `./bin/check-caps` | `evolve status` | x |\nRead-only wrappers: `status`, `health`, `ghost`.\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := strings.Join(wrapperVerbProblems(t, dir, `registerVerb(subcommand{Name: "cycle-health"}) registerVerb(subcommand{Name: "ledger", Subverbs: []string{"tail"}}) registerVerb(subcommand{Name: "release-preflight"}) registerVerb(subcommand{Name: "bridge"})`), "|")
	for _, want := range []string{
		"status must exec the verb status",
		"status runs a verb that the registry does not list: status",
		"bin/README.md does not pair status with evolve status",
		"check-caps runs a verb that the registry does not list: bridge probe",
		"verify-chain runs a verb that the registry does not list: ledger verify",
		"bin/README.md lists health as read-only but evolve cycle-health is not class A",
		"bin/README.md omits verify-chain from the read-only wrappers but evolve ledger verify is class A",
		"bin/README.md omits preflight from the read-only wrappers but evolve release-preflight is class A",
		"bin/README.md lists ghost as read-only but it is no wrapper",
		"bin/README.md does not pair check-caps with evolve bridge probe",
		"cost is retired and must not exec a verb",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing problem %q in %q", want, got)
		}
	}
	for _, clean := range []string{"health must", "verify-chain must", "preflight must", "lists status as", "omits status"} {
		if strings.Contains(got, clean) {
			t.Errorf("unexpected problem %q in %q", clean, got)
		}
	}
}

func TestVerbRegistered_PinsEveryTokenOfTheVerbPath(t *testing.T) {
	t.Parallel()
	registry := "registerVerb(subcommand{Name: \"ledger\", Group: \"inspect\", Subverbs: []string{\"tail\", \"verify\"}})\nregisterVerb(subcommand{Name: \"bridge\"})\ncase \"probe\":\nflag{Name: \"flagonly\"}\n\fregisterVerb(subcommand{Name: \"other\", Subverbs: []string{\"zed\"}})\n"
	cases := map[string]struct {
		path []string
		want bool
	}{
		"a verb":                        {[]string{"bridge"}, true},
		"a listed sub-verb":             {[]string{"ledger", "verify"}, true},
		"a sub-verb of a case arm":      {[]string{"bridge", "probe"}, true},
		"an unregistered verb":          {[]string{"nope"}, false},
		"a flag Name is not a verb":     {[]string{"flagonly"}, false},
		"a sub-verb that is not listed": {[]string{"ledger", "rewrite"}, false},
		"a sub-verb of another verb":    {[]string{"ledger", "zed"}, false},
		"a case arm in another file":    {[]string{"other", "probe"}, false},
	}
	for name, tc := range cases {
		if got := verbRegistered(registry, tc.path); got != tc.want {
			t.Errorf("%s: verbRegistered = %v, want %v", name, got, tc.want)
		}
	}
}

func TestBinWrappers_MissingBinaryPrintsRebuildHint(t *testing.T) {
	t.Parallel()
	binDir := filepath.Join(realModuleRoot(t), "..", "bin")
	dir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name := range wrapperVerbs {
		body := readFileOrFatal(t, filepath.Join(binDir, name))
		dst := filepath.Join(dir, name)
		if err := os.WriteFile(dst, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		cmd := exec.Command("bash", dst)
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil || !strings.Contains(stderr.String(), "evolve rebuild") || strings.Contains(stderr.String(), "cannot execute") {
			t.Errorf("%s: err = %v, stderr = %q, want exit error with evolve rebuild hint before exec", name, err, stderr.String())
		}
	}
}

func TestReadOnlyClaimProblems_NeedsTheLine(t *testing.T) {
	t.Parallel()
	if got := readOnlyClaimProblems("none here\n"); len(got) != 1 {
		t.Errorf("problems = %v, want the one missing-line problem", got)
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
