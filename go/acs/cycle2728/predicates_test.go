//go:build acs

package cycle2728

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/testhost"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	fixtureModeEnv  = "C2728_FIXTURE_MODE"
	fixtureTestName = "TestC2728_FixtureReadsHost"
	guardTestPrefix = "TestHostStateGuard_"
	seedFileBytes   = int64(4) << 30
)

func goEnvValue(t *testing.T, key string) string {
	t.Helper()
	out, _, code, _ := acsassert.SubprocessOutput("go", "env", key)
	if code != 0 {
		t.Fatalf("go env %s exit %d", key, code)
	}
	return strings.TrimSpace(out)
}

func TestC2728_FixtureReadsHost(t *testing.T) {
	mode := os.Getenv(fixtureModeEnv)
	if mode == "" {
		return
	}
	if mode == "host" {
		testhost.RequirePrivateHostState(t)
		return
	}
	hostModCache := goEnvValue(t, "GOMODCACHE")
	hostCache, hostHome := os.Getenv("GOCACHE"), os.Getenv("HOME")
	restore, err := testhost.IsolateHostState()
	if err != nil {
		t.Fatal(err)
	}
	privateCache, privateHome := os.Getenv("GOCACHE"), os.Getenv("HOME")
	switch mode {
	case "leak-cache":
		t.Setenv("GOCACHE", hostCache)
	case "leak-home":
		t.Setenv("HOME", hostHome)
	}
	testhost.RequirePrivateHostState(t)
	modCacheKept := goEnvValue(t, "GOMODCACHE") == hostModCache
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	restored := os.Getenv("GOCACHE") == hostCache && os.Getenv("HOME") == hostHome
	fmt.Printf("FIXTURE private_cache=%s private_home=%s modcache_kept=%v restored=%v\n", privateCache, privateHome, modCacheKept, restored)
}

type standIn struct {
	cache, home string
}

func newStandIn(t *testing.T) standIn {
	t.Helper()
	root := t.TempDir()
	s := standIn{cache: filepath.Join(root, "host-go-build"), home: filepath.Join(root, "host-home")}
	for _, d := range []string{s.cache, s.home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func runFixture(t *testing.T, mode string, host standIn) (string, error) {
	t.Helper()
	cmd := testhost.Command("^"+fixtureTestName+"$", fixtureModeEnv+"="+mode, "GOCACHE="+host.cache, "HOME="+host.home)
	cmd.Dir = t.TempDir()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestC2728_001_GuardFailsAFixtureThatReadsTheHostCacheAndHome(t *testing.T) {
	host := newStandIn(t)
	out, err := runFixture(t, "host", host)
	if err == nil {
		t.Fatalf("the guard passed a test that runs on the host GOCACHE and HOME:\n%s", out)
	}
	if strings.Count(out, fixtureTestName) < 2 {
		t.Errorf("the guard message does not name the test %s:\n%s", fixtureTestName, out)
	}
	for _, path := range []string{host.cache, host.home} {
		if !strings.Contains(out, path) {
			t.Errorf("the guard message does not name the host path %s:\n%s", path, out)
		}
	}
}

func TestC2728_002_GuardNamesTheAxisThatLeaksAfterIsolation(t *testing.T) {
	leaks := map[string]func(standIn) (leaked, clean string){
		"leak-cache": func(h standIn) (string, string) { return h.cache, h.home },
		"leak-home":  func(h standIn) (string, string) { return h.home, h.cache },
	}
	for mode, paths := range leaks {
		host := newStandIn(t)
		leaked, clean := paths(host)
		out, err := runFixture(t, mode, host)
		if err == nil {
			t.Errorf("%s: the guard passed a test whose path points at the host:\n%s", mode, out)
			continue
		}
		if !strings.Contains(out, leaked) {
			t.Errorf("%s: the guard message does not name the leaked path %s:\n%s", mode, leaked, out)
		}
		if strings.Contains(out, clean) {
			t.Errorf("%s: the guard message names %s, which is private after the isolation:\n%s", mode, clean, out)
		}
		if strings.Count(out, fixtureTestName) < 2 {
			t.Errorf("%s: the guard message does not name the test %s:\n%s", mode, fixtureTestName, out)
		}
	}
}

func TestC2728_003_IsolationGivesPrivatePathsKeepsTheModuleCacheAndRestores(t *testing.T) {
	host := newStandIn(t)
	out, err := runFixture(t, "isolated", host)
	if err != nil {
		t.Fatalf("an isolated fixture failed the guard: %v\n%s", err, out)
	}
	m := regexp.MustCompile(`FIXTURE private_cache=(\S+) private_home=(\S+) modcache_kept=(\w+) restored=(\w+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("the isolated fixture printed no result line:\n%s", out)
	}
	if m[1] == host.cache || m[2] == host.home {
		t.Errorf("the isolation kept the host paths: cache %s home %s", m[1], m[2])
	}
	if strings.HasPrefix(m[1], host.cache) || strings.HasPrefix(m[2], host.home) {
		t.Errorf("the private paths lie inside the host paths: cache %s home %s", m[1], m[2])
	}
	if m[3] != "true" {
		t.Errorf("the module cache moved with HOME, so a test that runs go offline cannot find its modules")
	}
	if m[4] != "true" {
		t.Errorf("restore did not put the host GOCACHE and HOME back")
	}
}

type seededHost struct {
	files map[string]os.FileInfo
	cache string
	home  string
}

func seedLargeHost(t *testing.T) seededHost {
	t.Helper()
	root := t.TempDir()
	s := seededHost{files: map[string]os.FileInfo{}, cache: filepath.Join(root, "go-build"), home: filepath.Join(root, "home")}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	paths := []string{
		filepath.Join(s.cache, "00", "a-d"), filepath.Join(s.cache, "01", "b-d"),
		filepath.Join(s.cache, "02", "c-d"), filepath.Join(s.cache, "03", "d-d"),
		filepath.Join(s.home, ".claude", "projects", "p", "transcript.jsonl"),
	}
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(seedFileBytes); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		s.files[p] = info
	}
	return s
}

func (s seededHost) assertUntouched(t *testing.T, label string) {
	t.Helper()
	for p, before := range s.files {
		after, err := os.Stat(p)
		if err != nil || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
			t.Errorf("%s changed the seeded host file %s (%v)", label, p, err)
		}
	}
}

func testBinary(t *testing.T, pkg string) (bin, dir string) {
	t.Helper()
	mod := acsassert.GoModuleDir(t)
	bin = filepath.Join(t.TempDir(), filepath.Base(pkg)+".test")
	stdout, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", mod, "test", "-c", "-o", bin, "./"+pkg)
	if code != 0 {
		t.Fatalf("go test -c ./%s exit %d\n%s", pkg, code, acsassert.OutputTail(stdout+stderr, 40))
	}
	return bin, filepath.Join(mod, filepath.FromSlash(pkg))
}

func runSeeded(t *testing.T, bin, dir string, seed seededHost, args ...string) (string, int) {
	t.Helper()
	full := append([]string{"GOCACHE=" + seed.cache, "HOME=" + seed.home, bin}, args...)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(dir, "env", full...)
	return stdout + stderr, code
}

func listedGuards(t *testing.T, bin string) []string {
	t.Helper()
	out, _, code, _ := acsassert.SubprocessOutput(bin, "-test.list", "^"+guardTestPrefix)
	if code != 0 {
		t.Fatalf("%s -test.list exit %d", bin, code)
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, guardTestPrefix) {
			names = append(names, line)
		}
	}
	return names
}

func TestC2728_004_SeededLargeHostLeavesTheFloorAndGuardTestsGreenAndUntouched(t *testing.T) {
	cases := []struct {
		pkg string
		run string
	}{
		{"cmd/evolve", "^(TestDiskFloorOneHome_|" + guardTestPrefix + ")"},
		{"internal/cli/gccmd", "^" + guardTestPrefix},
	}
	for _, c := range cases {
		bin, dir := testBinary(t, c.pkg)
		if len(listedGuards(t, bin)) == 0 {
			t.Errorf("%s has no %s test: nothing fails a test that reads the host cache", c.pkg, guardTestPrefix)
			continue
		}
		seed := seedLargeHost(t)
		out, code := runSeeded(t, bin, dir, seed, "-test.run="+c.run, "-test.count=1")
		if code != 0 {
			t.Errorf("%s: with a seeded %d GiB host cache and home the tests exit %d:\n%s", c.pkg, 4*int(seedFileBytes>>30), code, acsassert.OutputTail(out, 40))
		}
		seed.assertUntouched(t, c.pkg)
	}
}

func TestC2728_005_DesignNoteScoresThreeApproachesAndRecordsTheMeasuredBuildTime(t *testing.T) {
	root := acsassert.RepoRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "docs", "architecture", "test-system.md"))
	if err != nil {
		t.Fatal(err)
	}
	var section []string
	in := false
	for _, line := range strings.Split(string(body), "\n") {
		isHeading := strings.HasPrefix(line, "#")
		switch {
		case isHeading && strings.Contains(line, "GOCACHE and HOME"):
			in = true
		case isHeading && in:
			in = false
		}
		if in {
			section = append(section, line)
		}
	}
	if len(section) == 0 {
		t.Fatal("test-system.md has no heading that names GOCACHE and HOME")
	}
	text := strings.Join(section, "\n")
	scored := 0
	hasHeader := false
	for _, line := range section {
		if strings.HasPrefix(line, "|") && strings.Contains(line, "Approach") && strings.Contains(line, "Score") {
			hasHeader = true
			continue
		}
		if hasHeader && regexp.MustCompile(`^\|[^|]+\|.*\b\d+(\.\d+)?\s*(/\s*\d+)?\s*\|`).MatchString(line) && !strings.Contains(line, "---") {
			scored++
		}
	}
	if !hasHeader || scored < 3 {
		t.Errorf("the design note scores %d approaches in an Approach/Score table, want at least 3", scored)
	}
	for _, name := range []string{"IsolateHostState", "RequirePrivateHostState"} {
		if !strings.Contains(text, name) {
			t.Errorf("the design note does not name the chosen mechanism %s", name)
		}
	}
	seconds := regexp.MustCompile(`\b\d+(\.\d+)?\s*s\b`)
	var measured, floor bool
	for _, line := range section {
		l := strings.ToLower(line)
		measured = measured || (strings.Contains(l, "measured") && seconds.MatchString(line))
		floor = floor || (strings.Contains(l, "floor") && seconds.MatchString(line))
	}
	if !measured {
		t.Error("the design note records no measured build time in seconds")
	}
	if !floor {
		t.Error("the design note records no current floor build time in seconds to compare with")
	}
}

func baseRef(t *testing.T, root string) string {
	t.Helper()
	stdout, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "merge-base", "HEAD", "origin/main")
	if code != 0 {
		t.Fatalf("git merge-base HEAD origin/main exit %d", code)
	}
	return strings.TrimSpace(stdout)
}

func addedLines(diff string) []string {
	var added []string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			added = append(added, line)
		}
	}
	return added
}

func TestC2728_006_NoBaselineRowAndNoSkipIsAdded(t *testing.T) {
	root := acsassert.RepoRoot(t)
	base := baseRef(t, root)
	baselines, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "diff", "-U0", base, "--",
		"go/**/testaudit-baseline.json", "go/internal/testaudit/unwritable-baselines.json", "go/test/latency-baseline.md")
	if code != 0 {
		t.Fatalf("git diff of the baselines exit %d", code)
	}
	if added := addedLines(baselines); len(added) > 0 {
		t.Errorf("%d line(s) added to a baseline:\n%s", len(added), strings.Join(added, "\n"))
	}
	tests, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "diff", "-U0", base, "--", "go/*_test.go", ":(exclude)go/acs")
	if code != 0 {
		t.Fatalf("git diff of the tests exit %d", code)
	}
	skip := regexp.MustCompile(`\b(t|tb|b)\.Skip(f|Now)?\(`)
	for _, line := range addedLines(tests) {
		if skip.MatchString(line) {
			t.Errorf("a test skip is added: %s", strings.TrimSpace(line))
		}
	}
}

func TestC2728_007_ChangedFunctionsOfTheGuardFileAreAtFullCoverage(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	profile := filepath.Join(t.TempDir(), "cover.out")
	stdout, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", mod, "test", "-count=1", "-coverprofile="+profile, "./internal/testhost")
	if code != 0 {
		t.Fatalf("go test ./internal/testhost exit %d\n%s", code, acsassert.OutputTail(stdout+stderr, 40))
	}
	funcs, _, code, _ := acsassert.SubprocessOutput("go", "-C", mod, "tool", "cover", "-func="+profile)
	if code != 0 {
		t.Fatalf("go tool cover -func exit %d", code)
	}
	seen := 0
	for _, line := range strings.Split(funcs, "\n") {
		if !strings.Contains(line, "testhost/hoststate.go:") {
			continue
		}
		seen++
		if !strings.HasSuffix(strings.TrimSpace(line), "100.0%") {
			t.Errorf("a function of hoststate.go is below 100%%: %s", strings.TrimSpace(line))
		}
	}
	if seen < 2 {
		t.Errorf("hoststate.go has %d function(s) in the profile, want IsolateHostState and RequirePrivateHostState at least", seen)
	}
}
