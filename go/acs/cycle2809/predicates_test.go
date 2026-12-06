//go:build acs

package cycle2809

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	retroID     = "2026-11-29-wave-194-retrospective"
	causeID     = "C1"
	probeOutput = "probe-output\n"
	probeCmd    = "sh probe.sh"
	redProbe    = "echo probe-output\ntest -f fix.txt\n"
	greenProbe  = "echo probe-output\ntrue\n"
)

var (
	probeSum    = sha256.Sum256([]byte(probeOutput))
	probeDigest = hex.EncodeToString(probeSum[:])
	hexDigestRE = regexp.MustCompile(`[0-9a-f]{64}`)
	treeLineRE  = regexp.MustCompile(`tree:\s*"?[0-9a-f]{7,40}`)

	buildOnce   sync.Once
	builtDir    string
	builtBinary string
	buildOutput string
	buildCode   int
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-cycle2809-")
		if err != nil {
			buildCode = -1
			buildOutput = err.Error()
			return
		}
		builtDir = dir
		builtBinary = filepath.Join(dir, "evolve")
		stdout, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", builtBinary, "./cmd/evolve")
		buildCode = code
		buildOutput = stdout + stderr
	})
	if buildCode != 0 {
		t.Fatalf("go build ./cmd/evolve exit %d\n%s", buildCode, acsassert.OutputTail(buildOutput, 40))
	}
	return builtBinary
}

func evolve(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(t.TempDir(), evolveBinary(t), args...)
	if code < 0 {
		t.Fatalf("evolve %s did not run: %v", strings.Join(args, " "), err)
	}
	return stdout, stderr, code
}

type run struct {
	exit   int
	digest string
}

func runYAML(i int, r run) string {
	return fmt.Sprintf("{tree: %040x, cmd: \"%s\", exit: %d, out_sha256: %s, ev: src-03}", i+1, probeCmd, r.exit, r.digest)
}

func proofYAML(kind string, runs []run) string {
	rows := make([]string, len(runs))
	for i, r := range runs {
		rows[i] = runYAML(i, r)
	}
	return fmt.Sprintf("    proof: {kind: %s, runs: [%s]}\n", kind, strings.Join(rows, ", "))
}

type causeSpec struct {
	status   string
	ruledOut bool
	proof    string
}

func (c causeSpec) yaml() string {
	var b strings.Builder
	fmt.Fprintf(&b, "  - id: %s\n    class: host-state-test\n    claim: \"the build floor reads the host cache\"\n    status: %s\n", causeID, c.status)
	b.WriteString("    deciding_step: \"plan review\"\n    executing_step: \"build floor\"\n")
	if c.ruledOut {
		b.WriteString("    ruled_out: [{alt: \"the disk was full\", ev: src-02}]\n")
	} else {
		b.WriteString("    ruled_out: []\n")
	}
	b.WriteString(c.proof)
	return b.String()
}

func retroDoc(c causeSpec) string {
	return "---\nschema: incident-retro/1\nid: " + retroID + "\n" +
		"title: wave 194 stopped on a shared verify-lock fault\nwave: 194\n" +
		"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
		"trigger: {kind: brake, step: A4, ev: src-01}\nstatus: scoped\nrecords: []\n" +
		"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\n" +
		"causes:\n" + c.yaml() +
		"---\n\n# wave 194 stopped on a shared verify-lock fault\n"
}

func checkRetro(t *testing.T, c causeSpec) (stdout, stderr string, code int) {
	t.Helper()
	root := t.TempDir()
	docPath := filepath.Join(root, "docs", "incidents", retroID+".md")
	if err := os.MkdirAll(filepath.Dir(docPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(retroDoc(c)), 0o644); err != nil {
		t.Fatal(err)
	}
	return evolve(t, "issue", "check", "--project-root", root, retroID)
}

var (
	redGreenRed = []run{{1, probeDigest}, {0, probeDigest}, {1, probeDigest}}
	neverGreen  = []run{{1, probeDigest}, {1, probeDigest}, {1, probeDigest}}
)

func TestC2809_001_AConfirmedCauseWithNoProofFails(t *testing.T) {
	noProof := causeSpec{status: "confirmed", ruledOut: true}
	_, stderr, code := checkRetro(t, noProof)
	if code != 1 || !failNames(stderr, causeID, "proof") {
		t.Errorf("a confirmed cause with no proof: exit %d, stderr %q; want exit 1 and a FAIL line that names %s and proof", code, stderr, causeID)
	}

	neverTurnedGreen := causeSpec{status: "confirmed", ruledOut: true, proof: proofYAML("red-first", neverGreen)}
	_, stderr, code = checkRetro(t, neverTurnedGreen)
	if code != 1 || !failNames(stderr, causeID) {
		t.Errorf("a confirmed cause whose red-first runs never turn green: exit %d, stderr %q; want exit 1 and a FAIL line that names %s", code, stderr, causeID)
	}

	proven := causeSpec{status: "confirmed", ruledOut: true, proof: proofYAML("red-first", redGreenRed)}
	stdout, stderr, code := checkRetro(t, proven)
	if code != 0 || !strings.Contains(stdout, "ok "+retroID) {
		t.Errorf("a confirmed cause with a red, green, red proof: exit %d, stdout %q, stderr %q; want exit 0 and ok", code, stdout, stderr)
	}
}

func TestC2809_004_ACauseWithNoRuledOutAlternativeFails(t *testing.T) {
	for _, status := range []string{"hypothesis", "inconclusive"} {
		bare := causeSpec{status: status}
		_, stderr, code := checkRetro(t, bare)
		if code != 1 || !failNames(stderr, causeID, "ruled_out") {
			t.Errorf("a %s cause with no ruled-out alternative: exit %d, stderr %q; want exit 1 and a FAIL line that names %s and ruled_out", status, code, stderr, causeID)
		}
	}
	withAlternative := causeSpec{status: "hypothesis", ruledOut: true}
	stdout, stderr, code := checkRetro(t, withAlternative)
	if code != 0 || !strings.Contains(stdout, "ok "+retroID) {
		t.Errorf("a hypothesis cause with a ruled-out alternative: exit %d, stdout %q, stderr %q; want exit 0 and ok", code, stdout, stderr)
	}
}

type proveProject struct {
	root     string
	fix      string
	marker   string
	retroDoc string
}

func newProveProject(t *testing.T, probe string) proveProject {
	t.Helper()
	repo := gittest.Fixture(t)
	root := repo.Dir
	hypothesis := causeSpec{status: "hypothesis", ruledOut: true}
	docPath := filepath.Join(root, "docs", "incidents", retroID+".md")
	repo.Write("probe.sh", probe)
	repo.Write("docs/incidents/"+retroID+".md", retroDoc(hypothesis))
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "the red-first set")
	repo.Write("fix.txt", "the fix\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "the fix")
	fix := repo.Git("rev-parse", "HEAD")
	repo.Write("other.txt", "later work\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "later work")
	return proveProject{root: root, fix: fix, marker: filepath.Join(t.TempDir(), "ran.marker"), retroDoc: docPath}
}

func (p proveProject) args() []string {
	cmd := "touch " + p.marker + " && " + probeCmd
	return []string{"issue", "prove", "--project-root", p.root, retroID, "--cause", causeID, "--kind", "red-first", "--fix", p.fix, "--cmd", cmd}
}

func (p proveProject) record(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(p.retroDoc)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestC2809_002_RedFirstStoresThreeRunsWithTheirDigests(t *testing.T) {
	p := newProveProject(t, redProbe)
	stdout, stderr, code := evolve(t, p.args()...)
	if code != 0 {
		t.Fatalf("evolve issue prove exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	want := probeDigest
	if !strings.Contains(stdout, "confirmed") {
		t.Errorf("stdout %q does not print confirmed", stdout)
	}
	if got := hexDigestRE.FindAllString(stdout, -1); len(got) < 3 || !slices.Contains(got, want) {
		t.Errorf("stdout %q prints the digests %v; want at least three run digests that include the output digest %s", stdout, got, want)
	}
	record := p.record(t)
	if !strings.Contains(record, "status: confirmed") || !strings.Contains(record, "kind: red-first") {
		t.Errorf("the record does not hold status confirmed and kind red-first:\n%s", record)
	}
	if n := strings.Count(record, want); n < 3 {
		t.Errorf("the record holds the output digest %d times, want one for each of three runs", n)
	}
	if n := len(treeLineRE.FindAllString(record, -1)); n < 3 {
		t.Errorf("the record holds %d tree entries, want one for each of three runs", n)
	}
	if n := bundleEntries(t, p.root); n < 3 {
		t.Errorf("the evidence bundle of %s holds %d entries, want at least one for each of three runs", retroID, n)
	}
	if checkOut, checkErr, checkCode := evolve(t, "issue", "check", "--project-root", p.root, retroID); checkCode != 0 {
		t.Errorf("evolve issue check after the proof: exit %d\nstdout: %s\nstderr: %s", checkCode, checkOut, checkErr)
	}
}

func TestC2809_003_AGreenRunBeforeTheFixKeepsTheHypothesis(t *testing.T) {
	p := newProveProject(t, greenProbe)
	stdout, stderr, code := evolve(t, p.args()...)
	if code != 1 {
		t.Errorf("evolve issue prove with a test that is green before the fix: exit %d, want 1\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if !acsassert.PathExists(p.marker) {
		t.Errorf("the test command never ran: the verb did not run the tree before the fix")
	}
	record := p.record(t)
	if !strings.Contains(record, "status: hypothesis") || strings.Contains(record, "status: confirmed") {
		t.Errorf("the record must keep status hypothesis after a green run before the fix:\n%s", record)
	}
}

func TestC2809_005_TheProveVerbStartsNoRunUntilItHoldsTheVerificationLock(t *testing.T) {
	p := newProveProject(t, redProbe)
	bin := evolveBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	held, err := verifylock.AcquireProject(ctx, p.root, nil, verifylock.Claim{Source: "acs-cycle-2809"})
	if err != nil {
		t.Fatalf("take the verification lock: %v", err)
	}
	released := false
	release := func() {
		if !released {
			released = true
			held.Release()
		}
	}
	defer release()

	type outcome struct {
		stdout, stderr string
		code           int
		err            error
	}
	exited := make(chan outcome, 1)
	childDir := t.TempDir()
	go func() {
		stdout, stderr, code, err := acsassert.SubprocessOutputIn(childDir, bin, p.args()...)
		exited <- outcome{stdout, stderr, code, err}
	}()

	lockPath, _ := verifylock.LockPath(p.root)
	queueDir := verifylock.QueueDir(lockPath)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	queued := false
	for !queued {
		select {
		case got := <-exited:
			release()
			t.Fatalf("evolve issue prove ended while the lock was held (exit %d, %v) with stdout %q and stderr %q; want it to wait in the queue", got.code, got.err, got.stdout, got.stderr)
		case <-ctx.Done():
			t.Fatalf("evolve issue prove never joined the queue of %s", queueDir)
		case <-tick.C:
			queued = queueHasTicket(queueDir)
		}
	}
	if acsassert.PathExists(p.marker) {
		t.Errorf("a test run started while another holder owned the verification lock")
	}

	release()
	select {
	case got := <-exited:
		if got.code != 0 {
			t.Errorf("evolve issue prove after the lock was released: exit %d, %v\nstdout: %s\nstderr: %s", got.code, got.err, got.stdout, got.stderr)
		}
		if !strings.Contains(got.stdout, "confirmed") {
			t.Errorf("stdout %q does not print confirmed", got.stdout)
		}
	case <-ctx.Done():
		t.Fatalf("evolve issue prove did not finish after the lock was released")
	}
	if !acsassert.PathExists(p.marker) {
		t.Errorf("no test run started after the lock was released")
	}
}

func TestC2809_006_NoConfirmedCauseOfTheRepositoryLacksAStoredProof(t *testing.T) {
	root := acsassert.RepoRoot(t)
	_, stderr, _ := evolve(t, "issue", "check", "--project-root", root)
	for _, line := range strings.Split(stderr, "\n") {
		if strings.Contains(line, "confirmed") && strings.Contains(line, "proof") {
			t.Errorf("a record of the repository holds a confirmed cause with no stored proof: %s", line)
		}
	}
}

func TestC2809_007_TheNamedTestsExistAndPass(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	names := []string{
		"TestCheck_AConfirmedCauseWithNoProofFails",
		"TestProve_RedFirstStoresThreeRunsWithTheirDigests",
		"TestProve_AGreenRunBeforeTheFixKeepsTheHypothesis",
		"TestCheck_ACauseWithNoRuledOutAlternativeFails",
	}
	files, err := acsassert.WalkModule(moduleDir, func(rel string) bool {
		return strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, "acs/")
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		dir := packageDefining(t, moduleDir, files, name)
		if dir == "" {
			t.Errorf("%s is not defined in any test file of the module", name)
			continue
		}
		stdout, stderr, code, runErr := acsassert.SubprocessOutputIn(moduleDir, "go", "test", "-count=1", "-run", "^"+name+"$", "-v", "./"+dir)
		if runErr != nil || code != 0 || !strings.Contains(stdout, "--- PASS: "+name) {
			t.Errorf("go test -run ^%s$ ./%s: exit %d\n%s", name, dir, code, acsassert.OutputTail(stdout+stderr, 30))
		}
	}
}

func packageDefining(t *testing.T, moduleDir string, files []string, name string) string {
	t.Helper()
	declaration := "func " + name + "("
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(moduleDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), declaration) {
			return filepath.ToSlash(filepath.Dir(filepath.FromSlash(rel)))
		}
	}
	return ""
}

func failNames(stderr string, needles ...string) bool {
	for _, line := range strings.Split(stderr, "\n") {
		if !strings.HasPrefix(line, "FAIL "+retroID+":") {
			continue
		}
		named := true
		for _, n := range needles {
			named = named && strings.Contains(line, n)
		}
		if named {
			return true
		}
	}
	return false
}

func queueHasTicket(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return true
		}
	}
	return false
}

func bundleEntries(t *testing.T, root string) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "knowledge-base", "incidents", retroID, "manifest.json"))
	if err != nil {
		t.Errorf("the evidence bundle of %s has no manifest: %v", retroID, err)
		return 0
	}
	var manifest struct {
		Entries []json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Errorf("manifest.json is not JSON: %v", err)
		return 0
	}
	return len(manifest.Entries)
}
