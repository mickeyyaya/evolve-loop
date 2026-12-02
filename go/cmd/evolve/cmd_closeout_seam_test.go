package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/recoveryretro"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

var errInjectedGit = errors.New("injected git failure")

type gitFault struct {
	mu     sync.Mutex
	fail   func(call int, args []string) bool
	calls  int
	remote []string
	hit    [][]string
}

func (f *gitFault) wrap(inner sysexec.RunFunc) sysexec.RunFunc {
	return func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		f.mu.Lock()
		f.calls++
		call := f.calls
		if name != "git" || (len(args) > 0 && slices.Contains([]string{"fetch", "push", "pull", "ls-remote", "remote"}, args[0])) {
			f.remote = append(f.remote, name+" "+strings.Join(args, " "))
		}
		f.mu.Unlock()
		if f.fail != nil && name == "git" && f.fail(call, args) {
			f.mu.Lock()
			f.hit = append(f.hit, slices.Clone(args))
			f.mu.Unlock()
			return -1, errInjectedGit
		}
		return inner(ctx, name, dir, args, env, stdin, stdout, stderr)
	}
}

func onGit(verb string, rest ...string) func(int, []string) bool {
	want := append([]string{verb}, rest...)
	return func(_ int, args []string) bool {
		return len(args) >= len(want) && slices.Equal(args[:len(want)], want)
	}
}

func onGitCall(verb string, nth int) func(int, []string) bool {
	seen := 0
	return func(_ int, args []string) bool {
		if len(args) == 0 || args[0] != verb {
			return false
		}
		seen++
		return seen == nth
	}
}

func onGitLast(verb, part string) func(int, []string) bool {
	return func(_ int, args []string) bool {
		return len(args) > 0 && args[0] == verb && strings.Contains(args[len(args)-1], part)
	}
}

type scratchWatch struct {
	mu   sync.Mutex
	dirs []string
}

func (s *scratchWatch) mkTemp(dir, pattern string) (string, error) {
	made, err := os.MkdirTemp(dir, pattern)
	s.mu.Lock()
	s.dirs = append(s.dirs, made)
	s.mu.Unlock()
	return made, err
}

func (p localPlane) faultEnv(fault *gitFault, scratch *scratchWatch) integrationEnv {
	env := productionIntegrationEnv(p.Dir, time.Now())
	env.CloseoutGit.Exec = fault.wrap(env.CloseoutGit.Exec)
	env.MkTemp = scratch.mkTemp
	return env
}

type planeShape struct {
	branches map[string]string
	records  int
	pending  int
}

func (p localPlane) shape(t *testing.T) planeShape {
	t.Helper()
	s := planeShape{branches: map[string]string{}, records: len(integration.ListRecords(p.Dir).Listed), pending: p.pendingCount(t)}
	for _, b := range p.unitBranches() {
		s.branches[b] = strings.TrimSpace(p.Git("rev-parse", "refs/heads/"+b))
	}
	return s
}

func (p localPlane) openUnit(t *testing.T) string {
	t.Helper()
	p.pendDossier(t, 6)
	p.publishAt(t, time.Now())
	return p.onlyUnit(t)
}

type closeoutFault struct {
	name  string
	setup func(t *testing.T, p localPlane) string
	fail  func(p localPlane, unit string) func(int, []string) bool
	step  string
}

func freshUnit(*testing.T, localPlane) string { return "" }

func (c closeoutFault) run(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	unit := c.setup(t, p)
	p.pendDossier(t, 7)
	before := p.shape(t)
	fault, scratch := &gitFault{fail: c.fail(p, unit)}, &scratchWatch{}

	pass, err := publishCloseoutUnit(p.faultEnv(fault, scratch), p.mainOf(t), io.Discard)

	if !errors.Is(err, errInjectedGit) || len(fault.hit) != 1 || fault.hit[0][0] != c.step {
		t.Fatalf("err = %v, hit = %v, want the failure of one %s call to reach the caller", err, fault.hit, c.step)
	}
	if pass.published != 0 {
		t.Errorf("published = %d, want 0 after a failed pass", pass.published)
	}
	if after := p.shape(t); after.records != before.records || after.pending != before.pending || !mapsEqual(after.branches, before.branches) {
		t.Errorf("the plane changed after a failed pass: before %+v, after %+v", before, after)
	}
	if len(fault.remote) != 0 {
		t.Errorf("remote commands ran at local: %q", fault.remote)
	}
	for _, dir := range scratch.dirs {
		if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
			t.Errorf("the scratch directory %s remains", dir)
		}
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestCloseoutPublishFailsLoudlyWhenAGitCallFails(t *testing.T) {
	t.Parallel()
	cases := []closeoutFault{
		{"for-each-ref", freshUnit, func(localPlane, string) func(int, []string) bool { return onGit("for-each-ref") }, "for-each-ref"},
		{"main tip", freshUnit, func(p localPlane, _ string) func(int, []string) bool {
			return onGit("rev-parse", "--verify", "refs/heads/main")
		}, "rev-parse"},
		{"free branch name", freshUnit, func(localPlane, string) func(int, []string) bool {
			return onGitLast("rev-parse", "refs/heads/"+closeoutBranchPrefix)
		}, "rev-parse"},
		{"hash-object", freshUnit, func(localPlane, string) func(int, []string) bool { return onGit("hash-object") }, "hash-object"},
		{"held check", freshUnit, func(localPlane, string) func(int, []string) bool {
			return onGitLast("rev-parse", ":"+dossier.Home)
		}, "rev-parse"},
		{"read-tree", freshUnit, func(localPlane, string) func(int, []string) bool { return onGit("read-tree") }, "read-tree"},
		{"commit-tree", freshUnit, func(localPlane, string) func(int, []string) bool { return onGit("commit-tree") }, "commit-tree"},
		{"update-ref of a new unit", freshUnit, func(localPlane, string) func(int, []string) bool { return onGit("update-ref") }, "update-ref"},
		{"open unit tip", func(t *testing.T, p localPlane) string { return p.openUnit(t) }, func(_ localPlane, unit string) func(int, []string) bool {
			return onGit("rev-parse", "--verify", "refs/heads/"+unit)
		}, "rev-parse"},
		{"open unit merge-base", func(t *testing.T, p localPlane) string { return p.openUnit(t) }, func(localPlane, string) func(int, []string) bool {
			return onGit("merge-base")
		}, "merge-base"},
		{"update-ref of an open unit", func(t *testing.T, p localPlane) string { return p.openUnit(t) }, func(localPlane, string) func(int, []string) bool {
			return onGit("update-ref")
		}, "update-ref"},
	}
	for _, c := range cases {
		t.Run(c.name, c.run)
	}
}

func TestCloseoutPublishStopsWhenAPairCannotBeWrittenToTheScratchDirectory(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	env := productionIntegrationEnv(p.Dir, time.Now())
	scratch := &scratchWatch{}
	env.MkTemp = func(string, string) (string, error) {
		made, err := scratch.mkTemp("", "evolve-closeout-")
		if err != nil {
			return "", err
		}
		return filepath.Join(made, "missing"), nil
	}

	_, err := publishCloseoutUnit(env, p.mainOf(t), io.Discard)

	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want the missing scratch directory", err)
	}
	if got := p.unitBranches(); len(got) != 0 {
		t.Errorf("unit branches = %v, want none: no blob could be written", got)
	}
	if n := p.pendingCount(t); n == 0 {
		t.Error("the pair must stay pending")
	}
}

func TestCloseoutPublishStopsAtTheScratchDirectoryAndRunsNoGit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	fault := &gitFault{}
	env := productionIntegrationEnv(p.Dir, time.Now())
	env.CloseoutGit.Exec = fault.wrap(env.CloseoutGit.Exec)
	env.MkTemp = func(string, string) (string, error) { return "", errInjectedGit }

	_, err := publishCloseoutUnit(env, p.mainOf(t), io.Discard)

	if !errors.Is(err, errInjectedGit) {
		t.Fatalf("err = %v, want the scratch directory failure", err)
	}
	if fault.calls != 0 || len(p.unitBranches()) != 0 || p.pendingCount(t) == 0 {
		t.Errorf("git calls %d, branches %v, pending %d: want no git call, no branch and the pair pending", fault.calls, p.unitBranches(), p.pendingCount(t))
	}
}

func TestCloseoutPublishStopsWhenAPendingDirectoryCannotBeListed(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"dossiers":       dossier.PendingDir("."),
		"retrospectives": recoveryretro.PendingDir("."),
	}
	for name, rel := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newLocalPlane(t)
			p.pendDossier(t, 7)
			blocked := filepath.Join(p.Dir, rel)
			if name == "dossiers" {
				if err := os.RemoveAll(blocked); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(blocked, []byte("not a directory"), 0o644); err != nil {
				t.Fatal(err)
			}
			fault := &gitFault{}
			env := productionIntegrationEnv(p.Dir, time.Now())
			env.CloseoutGit.Exec = fault.wrap(env.CloseoutGit.Exec)

			_, err := publishCloseoutUnit(env, p.mainOf(t), io.Discard)

			if !errors.Is(err, syscall.ENOTDIR) {
				t.Fatalf("err = %v, want the failed listing of the pending directory", err)
			}
			if fault.calls != 0 || len(p.unitBranches()) != 0 {
				t.Errorf("git calls %d, branches %v: want a stop before any git call", fault.calls, p.unitBranches())
			}
			if name == "retrospectives" {
				if _, statErr := os.Stat(filepath.Join(dossier.PendingDir(p.Dir), "cycle-7.json")); statErr != nil {
					t.Errorf("the dossier pair left pending: %v", statErr)
				}
			}
		})
	}
}

func TestCloseoutPublishKeepsEarlierPairsWhenALaterPairFails(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.pendDossier(t, 8)
	fault, scratch := &gitFault{fail: onGitCall("commit-tree", 2)}, &scratchWatch{}

	pass, err := publishCloseoutUnit(p.faultEnv(fault, scratch), p.mainOf(t), io.Discard)

	if !errors.Is(err, errInjectedGit) || pass.published != 1 {
		t.Fatalf("pass %+v, err %v: want cycle-7 published and the failure of cycle 8 reported", pass, err)
	}
	unit := p.onlyUnit(t)
	if got := strings.TrimSpace(p.Git("rev-list", "--count", p.base+".."+unit)); got != "1" {
		t.Errorf("the unit holds %s commits, want only the pair of cycle 7", got)
	}
	if _, found := p.unitRecord(unit); !found {
		t.Error("the unit that holds cycle 7 has no record")
	}
	if _, statErr := os.Stat(filepath.Join(dossier.PendingDir(p.Dir), "cycle-7.json")); !os.IsNotExist(statErr) {
		t.Errorf("cycle 7 is published, so its pending copy must be gone: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dossier.PendingDir(p.Dir), "cycle-8.json")); statErr != nil {
		t.Errorf("cycle 8 failed, so its pending copy must stay: %v", statErr)
	}
}

func TestCloseoutPublishReportsAPendingCopyThatCannotBeCleared(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	pending := dossier.PendingDir(p.Dir)
	if err := os.Chmod(pending, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(pending, 0o755) })

	pass, err := publishCloseoutUnit(productionIntegrationEnv(p.Dir, time.Now()), p.mainOf(t), io.Discard)

	if !errors.Is(err, fs.ErrPermission) || pass.published != 1 {
		t.Fatalf("pass %+v, err %v: want the published pair reported with the failed clear", pass, err)
	}
	if _, found := p.unitRecord(p.onlyUnit(t)); !found {
		t.Error("the published unit has no record")
	}
}

func TestCloseoutPublishIgnoresABranchUnderTheBookkeepingNamespaceThatIsNoUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.Git("branch", "bookkeeping/misc")
	p.pendDossier(t, 7)

	p.publishAt(t, time.Now())

	units := p.unitBranches()
	if len(units) != 2 || !slices.Contains(units, "bookkeeping/misc") {
		t.Fatalf("branches = %v, want bookkeeping/misc kept and one closeout unit", units)
	}
	if got := strings.TrimSpace(p.Git("rev-parse", "refs/heads/bookkeeping/misc")); got != p.base {
		t.Errorf("bookkeeping/misc moved to %s, want it untouched at %s", got, p.base)
	}
}

func TestDossierPublishVerbAtLocalExitsNonZeroAndNamesTheFailedGitStep(t *testing.T) {
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	fault := &gitFault{fail: onGit("commit-tree")}
	prev := localCloseoutEnv
	t.Cleanup(func() { localCloseoutEnv = prev })
	localCloseoutEnv = func(root string, now time.Time) integrationEnv {
		env := prev(root, now)
		env.CloseoutGit.Exec = fault.wrap(env.CloseoutGit.Exec)
		return env
	}

	rc, stdout, stderr := p.publishVerb(t)
	warn := p.publish(t)

	if rc != 2 || !strings.Contains(stderr, "dossier publish:") || !strings.Contains(stderr, "commit-tree") || stdout != "" {
		t.Errorf("rc=%d stdout=%q stderr=%q, want exit 2 that names commit-tree", rc, stdout, stderr)
	}
	if !strings.Contains(warn, "closeout unit:") || !strings.Contains(warn, "commit-tree") {
		t.Errorf("boundary warn = %q, want the failed step named", warn)
	}
	if got := p.unitBranches(); len(got) != 0 || p.pendingCount(t) == 0 {
		t.Errorf("branches %v, pending %d: want no unit and the pair pending", got, p.pendingCount(t))
	}
	if len(fault.remote) != 0 {
		t.Errorf("remote commands ran at local: %q", fault.remote)
	}
}

func TestCheckpointSaveExitsOneAndSavesNothingWhenTheRootIsNoHub(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	code, out, errOut := runCheckpointCLI("save", "--push", "--project-root", root)

	if code != 1 || out != "" || !strings.Contains(errOut, "save") {
		t.Errorf("exit %d stdout %q stderr %q, want exit 1 with the hub failure named and no output", code, out, errOut)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("the root holds %v (%v), want it untouched", entries, err)
	}
}

func TestCheckpointPushAndPublishHoldReportAnUnreadablePolicy(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	if err := os.WriteFile(filepath.Join(p.Dir, ".evolve", "policy.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := refuseCheckpointPush(p.Dir)
	hold := publishHold(p.Dir)

	if err == nil || errors.Is(err, errCheckpointPushAtLocal) {
		t.Errorf("refuseCheckpointPush = %v, want the policy failure and not the local refusal", err)
	}
	if hold == "" {
		t.Error("publishHold = \"\", want it to hold the publish when the source is unknown")
	}
}
