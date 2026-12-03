package incidentbundle_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/redact"
)

const (
	randomTokenCount = 10000
	randomTokenFloor = 9990
	linesPerSource   = 250
	testNameFloor    = 30000
)

var unlimitedLimits = incidentbundle.Limits{BudgetBytes: 1 << 40, SourceCapBytes: 1 << 40, ArchiveCapBytes: 1 << 40}

var testFuncRE = regexp.MustCompile(`(?m)^func (Test\w+)\(`)

func goModuleDir() string {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return filepath.Dir(filepath.Dir(wd))
}

func randomTokens(n int) []string {
	rng := rand.New(rand.NewPCG(20261130, 15))
	tokens := make([]string, n)
	for i := range tokens {
		raw := make([]byte, 30)
		for j := range raw {
			raw[j] = byte(rng.UintN(256))
		}
		tokens[i] = base64.RawURLEncoding.EncodeToString(raw)
	}
	return tokens
}

func goTestNames(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	var names []string
	walk := func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for _, m := range testFuncRE.FindAllStringSubmatch(string(body), -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				names = append(names, m[1])
			}
		}
		return nil
	}
	if err := filepath.WalkDir(goModuleDir(), walk); err != nil {
		t.Fatalf("walk go module: %v", err)
	}
	if len(names) < testNameFloor {
		t.Fatalf("found %d Test names under go/, want at least %d", len(names), testNameFloor)
	}
	return names
}

func trackedPaths(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", goModuleDir(), "ls-files", "-z", "--", ".").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	paths := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	if len(paths) == 0 {
		t.Fatal("git ls-files lists no path")
	}
	return paths
}

func sumHex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

func addBatches(t *testing.T, root string, lines []string) {
	t.Helper()
	for i := 0; i < len(lines); i += linesPerSource {
		end := min(i+linesPerSource, len(lines))
		src := writeSource(t, "batch.log", strings.Join(lines[i:end], "\n")+"\n")
		if _, err := incidentbundle.Add(root, bundleID, src, unlimitedLimits, fixedNow); err != nil {
			t.Fatalf("Add batch at line %d: %v", i, err)
		}
	}
}

func TestScan_AddAndCheckAgree(t *testing.T) {
	t.Parallel()
	inputs := append(goTestNames(t), trackedPaths(t)...)
	inputs = append(inputs, randomTokens(randomTokenCount)...)
	root := t.TempDir()
	addBatches(t, root, inputs)
	problems, err := incidentbundle.Check(root, bundleID)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("Check found %d problems after Add, first: %v", len(problems), problems[:min(5, len(problems))])
	}
}

func TestScan_PassesEveryTestNameInGo(t *testing.T) {
	t.Parallel()
	var flagged []string
	for _, name := range goTestNames(t) {
		if _, findings := redact.Scan(name); len(findings) > 0 {
			flagged = append(flagged, name)
		}
	}
	if len(flagged) != 0 {
		t.Errorf("Scan flags %d Test names, first: %v", len(flagged), flagged[:min(5, len(flagged))])
	}
}

func TestScan_RandomTokensAreCaughtAtAddAndAtCheck(t *testing.T) {
	t.Parallel()
	tokens := randomTokens(randomTokenCount)
	addRoot := t.TempDir()
	escapedAtAdd := 0
	for i := 0; i < len(tokens); i += 100 {
		batch := tokens[i : i+100]
		lines := make([]string, len(batch))
		for j, token := range batch {
			lines[j] = "session " + token
		}
		res, err := incidentbundle.Add(addRoot, bundleID, writeSource(t, "tokens.log", strings.Join(lines, "\n")+"\n"), unlimitedLimits, fixedNow)
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		copied, err := os.ReadFile(filepath.Join(incidentbundle.Dir(addRoot, bundleID), res.Entry.Path))
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range batch {
			if strings.Contains(string(copied), token) {
				escapedAtAdd++
			}
		}
	}
	if caught := len(tokens) - escapedAtAdd; caught < randomTokenFloor {
		t.Errorf("Add caught %d of %d random tokens, want at least %d", caught, len(tokens), randomTokenFloor)
	}

	checkRoot := t.TempDir()
	res, err := incidentbundle.Add(checkRoot, bundleID, writeSource(t, "clean.log", "clean\n"), unlimitedLimits, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	dir := incidentbundle.Dir(checkRoot, bundleID)
	caughtAtCheck := 0
	for _, token := range tokens {
		body := []byte("session " + token + "\n")
		plantCopy(t, dir, res.Entry, body)
		problems, err := incidentbundle.Check(checkRoot, bundleID)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if len(problems) > 0 {
			caughtAtCheck++
		}
	}
	if caughtAtCheck < randomTokenFloor {
		t.Errorf("Check caught %d of %d random tokens, want at least %d", caughtAtCheck, len(tokens), randomTokenFloor)
	}
}

func plantCopy(t *testing.T, dir string, entry incidentbundle.Entry, body []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, entry.Path), body, 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, incidentbundle.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	var manifest incidentbundle.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Entries[0].SHA256 = sumHex(body)
	updated, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, incidentbundle.ManifestName), updated, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScan_RedactsTheAccountName(t *testing.T) {
	t.Parallel()
	body := "open /Users/jdoe/ai/x.log in -Users-jdoe-ai-claude-evolve-loop-runtime\nread /home/janedoe/.cache/y\n"
	for _, tc := range []struct{ name, account, dir string }{
		{"users", "jdoe", "Users"},
		{"home", "janedoe", "home"},
	} {
		src := filepath.Join(t.TempDir(), tc.dir, tc.account, "logs", "a.log")
		if err := os.MkdirAll(filepath.Dir(src), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		res, err := incidentbundle.Add(root, bundleID, src, unlimitedLimits, fixedNow)
		if err != nil {
			t.Fatalf("%s: Add: %v", tc.name, err)
		}
		entry := res.Entry
		copied, err := os.ReadFile(filepath.Join(incidentbundle.Dir(root, bundleID), entry.Path))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(copied), "jdoe") || strings.Contains(string(copied), "janedoe") || !strings.Contains(string(copied), "[ACCOUNT]") {
			t.Errorf("%s: copy %q must hold [ACCOUNT] and no account name", tc.name, copied)
		}
		if strings.Contains(entry.SourceAddress, tc.account) || !strings.Contains(entry.SourceAddress, "/"+tc.dir+"/[ACCOUNT]/") {
			t.Errorf("%s: source_address %q must hold /%s/[ACCOUNT]/ and no account name", tc.name, entry.SourceAddress, tc.dir)
		}
		if entry.SourceSHA256 != sumHex([]byte(body)) {
			t.Errorf("%s: source_sha256 %s must stay the digest of the raw source", tc.name, entry.SourceSHA256)
		}
		if entry.SHA256 != sumHex(copied) {
			t.Errorf("%s: sha256 %s must be the digest of the copy", tc.name, entry.SHA256)
		}
		if problems, err := incidentbundle.Check(root, bundleID); err != nil || len(problems) != 0 {
			t.Errorf("%s: Check after Add gave %v, %v", tc.name, problems, err)
		}
	}
}

func TestScan_KeepsTheContentOfACleanSource(t *testing.T) {
	t.Parallel()
	raw := "TestRunGCCheck_CLIModesAndErrors passed\ngo/internal/incidentbundle/bundle.go changed\nERROR step 12 failed\n" +
		"/usr/local/bin/evolve ran\n" + strings.Repeat("a", 40) + "\n"
	root := t.TempDir()
	res, err := incidentbundle.Add(root, bundleID, writeSource(t, "clean.log", raw), unlimitedLimits, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	entry := res.Entry
	copied, err := os.ReadFile(filepath.Join(incidentbundle.Dir(root, bundleID), entry.Path))
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != raw || entry.Redactions != 0 || entry.SHA256 != entry.SourceSHA256 {
		t.Errorf("copy %q entry %+v: want the source kept byte for byte with no redaction", copied, entry)
	}
}
