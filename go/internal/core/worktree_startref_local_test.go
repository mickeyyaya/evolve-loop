package core

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

const localMainSHAValue = "0b5808a370e9e5d4c2094449b3d1114511994fc8"

type recordedExec struct {
	mu    sync.Mutex
	calls []string
}

func (r *recordedExec) run(_ context.Context, _, _ string, args, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, strings.Join(args, " "))
	_, err := io.WriteString(stdout, localMainSHAValue+"\n")
	return 0, err
}

func localMain() mainsource.Main {
	return mainsource.Main{Source: "local", Ref: "refs/heads/main", Name: "main"}
}

func writeRootPolicy(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, ".evolve", "policy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLaneStartRefIsIntegrationMainAtLocal(t *testing.T) {
	t.Parallel()
	rec := &recordedExec{}

	ref, err := laneStartRefOf(context.Background(), gitexec.Git{Dir: t.TempDir(), Exec: rec.run}, localMain())

	if err != nil || !fullSHA.MatchString(ref) || ref != localMainSHAValue {
		t.Fatalf("laneStartRefOf = %q, %v; want the 40-hex SHA of refs/heads/main, never the ref name", ref, err)
	}
	if len(rec.calls) != 1 || rec.calls[0] != "rev-parse --verify refs/heads/main^{commit}" {
		t.Fatalf("git calls = %v; want the one read of refs/heads/main and no fetch", rec.calls)
	}
}

func TestLaneStartRefAtLocalRefusesAnUnreadableMainAndNeverFallsBackToHEAD(t *testing.T) {
	t.Parallel()
	for name, root := range map[string]string{
		"a local root with no repository":  writeRootPolicy(t, `{"integration":{"main_source":"local"}}`),
		"a policy that does not load":      writeRootPolicy(t, `{"integration":`),
		"an unknown main source in policy": writeRootPolicy(t, `{"integration":{"main_source":"origin"}}`),
	} {
		ref, err := laneStartRef(context.Background(), root)

		if err == nil || ref != "" {
			t.Errorf("%s: laneStartRef = %q, %v; want an error, never HEAD or an old ref", name, ref, err)
		}
	}
}

func TestGitWorktreeStartsTheLaneOnTheMainThatTheCycleResolved(t *testing.T) {
	t.Parallel()
	rec := &recordedExec{}
	main := localMain()
	provisioner := gitWorktree{main: &main, exec: rec.run}

	ref, err := provisioner.startRef(context.Background(), t.TempDir())

	if err != nil || ref != localMainSHAValue || len(rec.calls) != 1 {
		t.Fatalf("startRef = %q, %v, calls = %v; want the SHA that the resolved main gives, with one read and no second resolve", ref, err, rec.calls)
	}
}

func TestGitWorktreeAsksTheResolverWhenTheCycleGaveNoMain(t *testing.T) {
	t.Parallel()
	root := writeRootPolicy(t, `{"integration":`)

	ref, err := gitWorktree{}.startRef(context.Background(), root)

	if err == nil || ref != "" {
		t.Fatalf("startRef = %q, %v; want the resolve error", ref, err)
	}
}

func TestGitWorktreeUsesTheProcessGitRunnerWhenNoSeamIsSet(t *testing.T) {
	t.Parallel()
	main := localMain()

	ref, err := gitWorktree{main: &main}.startRef(context.Background(), t.TempDir())

	if err == nil || ref != "" {
		t.Fatalf("startRef = %q, %v; want the read of a directory with no repository to fail", ref, err)
	}
}

func TestWithMainSourceSurvivesWithWorktreeBaseInEitherOrder(t *testing.T) {
	t.Parallel()
	main := localMain()
	for name, opts := range map[string][]Option{
		"source then base": {WithMainSource(main), WithWorktreeBase("/base")},
		"base then source": {WithWorktreeBase("/base"), WithMainSource(main)},
	} {
		o := &Orchestrator{worktree: gitWorktree{}}
		for _, opt := range opts {
			opt(o)
		}

		provisioner, ok := o.worktree.(gitWorktree)

		if !ok || provisioner.baseOverride != "/base" || provisioner.main == nil || provisioner.main.Source != "local" {
			t.Errorf("%s: provisioner = %+v; want both the base and the resolved main", name, o.worktree)
		}
	}
}

func TestWithMainSourceLeavesACustomProvisionerAlone(t *testing.T) {
	t.Parallel()
	o := &Orchestrator{worktree: fakeProvisioner{}}

	WithMainSource(localMain())(o)

	if _, ok := o.worktree.(fakeProvisioner); !ok {
		t.Fatalf("provisioner = %T; want the injected one untouched", o.worktree)
	}
}

func TestMainSourceProbeReportsTheMainThatTheCycleResolvedAndNothingElse(t *testing.T) {
	t.Parallel()
	wired := &Orchestrator{worktree: gitWorktree{}}
	WithMainSource(localMain())(wired)
	bare := &Orchestrator{worktree: gitWorktree{}}
	custom := &Orchestrator{worktree: fakeProvisioner{}}
	WithMainSource(localMain())(custom)

	got, ok := wired.MainSourceProbe()
	_, bareOK := bare.MainSourceProbe()
	_, customOK := custom.MainSourceProbe()

	if !ok || got != localMain() {
		t.Errorf("wired probe = %+v, %v; want the resolved local main", got, ok)
	}
	if bareOK || customOK {
		t.Errorf("probe of a provisioner with no main = %v, custom = %v; want false for both", bareOK, customOK)
	}
}

type fakeProvisioner struct{}

func (fakeProvisioner) Create(string, int) (string, error) { return "", nil }
func (fakeProvisioner) Cleanup(string, string) error       { return nil }
